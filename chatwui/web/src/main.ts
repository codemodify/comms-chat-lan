// comms-chat-lan's web UI: the chat comms-chat-lan-clientd owns, in a
// browser, the same one the desktop and terminal UIs show. The page
// connects to clientd through the server that serves it (/clients, which
// presents clientd's token: the page holds none), reads what it shows with
// clientd's calls, follows clientd's events, and passes on what is done.
// Nothing is kept here beyond what is on screen.

import { connect, NotConnectedError, RefusedError, RemoteError, type Connection, type Status } from "app-client-typescript";
import { chatEvents, newChat } from "./chatapi.ts";
import type { Chat, Conversation, DaemonStatus, Event, Identity, KeyChange, Message, NotifyPrefs, Peer, Transfer } from "./chatapi.ts";

const $ = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;

// --- the model on screen -------------------------------------------------------

let chat: Chat | undefined;
let self: Identity | undefined;
let status: DaemonStatus | undefined;
let peers: Peer[] = [];
let convs: Conversation[] = [];
let current = ""; // the conversation shown
let messages: Message[] = [];
const transfers = new Map<string, Transfer>();
const typing = new Map<string, Set<string>>(); // conversation → peers typing
let prefs: NotifyPrefs = { enabled: true, desktop: true, mentions: true };
let note = ""; // clientd's last status line
// how the connection stands: "" once connected, and whether that is a
// problem (the words chatclient's Go front ends use)
let link = { text: "connecting…", problem: false };
let up = false;
// the session's end (the server restarted, the session idle or past its
// lifetime): the page stops connecting for good
let ended = false;
// whether sign-in is on (GET /sign-in says; off by default): off, there is
// no session, and nothing ends the page (no Sign out in either mode: the
// owner, 2026-11-14)
let signIn = false;
const stopping = new AbortController();
let connection: Connection | undefined;

// The avatar colours: chat.AvatarColors, named as the GUI names them.
const colours: [string, string][] = [
	["#2f6fd0", "Blue"], ["#0f8f6f", "Green"], ["#b5651d", "Amber"], ["#8b4fbf", "Violet"], ["#c0392b", "Red"],
	["#1f8fa8", "Teal"], ["#7a8b1f", "Olive"], ["#d0507f", "Pink"], ["#4f5f8f", "Slate"], ["#a07000", "Bronze"],
];

// The icons: GoFramework Glyphs' characters (graphics-fonts/goframeworkglyphs),
// drawn in the font the page's server serves beside its faces.
const icons = {
	check: "\u{F002F}", close: "\u{F0004}", lock: "\u{F003A}", unlock: "\u{F003B}", chat: "\u{F006E}",
	leave: "\u{F0000}", trash: "\u{F002C}",
} as const;

// iconButton is a button that is an icon alone: its title and its
// accessible name say what it does.
function iconButton(icon: string, label: string, onClick: () => void, primary = false, tip = label): HTMLButtonElement {
	const b = document.createElement("button");
	b.type = "button";
	b.className = primary ? "primary icon-btn" : "icon-btn";
	b.title = tip;
	b.setAttribute("aria-label", label);
	const glyph = document.createElement("span");
	glyph.className = "icon";
	glyph.setAttribute("aria-hidden", "true");
	glyph.textContent = icon;
	b.append(glyph);
	b.addEventListener("click", onClick);
	return b;
}

// The random nicknames: chat/nickname.go's words, the same two lists, so
// "Pick another random name" here gives a name of the kind clientd gives a
// new identity ("wobbly-otter").
const nickAdjectives = [
	"bouncy", "brave", "breezy", "bubbly", "chirpy", "clever", "cosmic", "cozy",
	"crispy", "curious", "dapper", "dizzy", "dreamy", "fluffy", "frosty", "fuzzy",
	"gentle", "giggly", "glossy", "groovy", "grumpy", "happy", "humble", "jazzy",
	"jolly", "jumpy", "lucky", "mellow", "merry", "mighty", "misty", "nimble",
	"noble", "peppy", "perky", "plucky", "polite", "quirky", "rumbly", "rusty",
	"shiny", "silly", "sleepy", "snappy", "snazzy", "soggy", "sparkly", "speedy",
	"spiffy", "squeaky", "steady", "sturdy", "sunny", "swift", "tidy", "tiny",
	"toasty", "twirly", "velvet", "wiggly", "wise", "witty", "wobbly", "zippy",
];
const nickNouns = [
	"acorn", "alpaca", "badger", "banjo", "beaver", "biscuit", "bison", "capybara",
	"comet", "compass", "crayon", "crumpet", "dumpling", "flamingo", "gecko", "gopher",
	"hamster", "hedgehog", "heron", "kazoo", "kettle", "kitten", "koala", "lantern",
	"lemur", "llama", "marble", "marmot", "meerkat", "mitten", "moose", "muffin",
	"narwhal", "newt", "noodle", "octopus", "otter", "owl", "pancake", "panda",
	"parrot", "pebble", "pelican", "penguin", "pinecone", "platypus", "pretzel", "puffin",
	"pumpkin", "raccoon", "radish", "rocket", "teacup", "teapot", "toucan", "trombone",
	"tuba", "turnip", "turtle", "ukulele", "waffle", "walnut", "walrus", "wombat",
];

function randomNick(): string {
	const pick = (words: string[]) => words[Math.floor(Math.random() * words.length)];
	return pick(nickAdjectives) + "-" + pick(nickNouns);
}

// The page's own theme (Settings > Appearance): "light" (the default: the
// owner's light default for every app, 2026-11-15) and "dark" are
// data-theme on <html>, "system" follows the browser's light or dark.
// Kept in this browser (localStorage, which may be refused: then the page
// is light and keeps nothing).
const themeKey = "comms-chat-lan-client-wui.theme";

function savedTheme(): string {
	try {
		const kept = localStorage.getItem(themeKey);
		return kept === "system" || kept === "dark" ? kept : "light";
	} catch {
		return "light";
	}
}

function applyTheme(theme: string): void {
	if (theme === "light" || theme === "dark") document.documentElement.dataset.theme = theme;
	else delete document.documentElement.dataset.theme;
}

function setTheme(theme: string): void {
	applyTheme(theme);
	try {
		if (theme === "system" || theme === "dark") localStorage.setItem(themeKey, theme);
		else localStorage.removeItem(themeKey);
	} catch {
		/* kept for this visit only */
	}
}

applyTheme(savedTheme());

// --- calls ---------------------------------------------------------------------

// words is an error as a person reads it: clientd's own words, without the
// API's name the protocol puts before them.
function words(error: unknown): string {
	if (error instanceof NotConnectedError) return "not connected to comms-chat-lan-clientd";
	if (error instanceof RemoteError) {
		const prefix = error.function ? error.function + ": " : "";
		return error.message.startsWith(prefix) ? error.message.slice(prefix.length) : error.message;
	}
	return error instanceof Error ? error.message : String(error);
}

// run makes one call, telling the person what went wrong in what.
async function run<T>(what: string, work: (c: Chat) => Promise<T>): Promise<T | undefined> {
	if (!chat) {
		toast(`${what}: not connected to comms-chat-lan-clientd`);
		return undefined;
	}
	try {
		return await work(chat);
	} catch (error) {
		toast(`${what}: ${words(error)}`);
		return undefined;
	}
}

// --- names and helpers -----------------------------------------------------------

const isRoom = (conv: string) => conv.startsWith("room:");
const roomOf = (conv: string) => conv.slice("room:".length);
const peerOfConv = (conv: string) => (conv.startsWith("peer:") ? conv.slice("peer:".length) : "");
const shortID = (id: string) => (id.length > 8 ? id.slice(0, 8) : id);

function peer(id: string): Peer | undefined {
	return peers.find((p) => p.id === id);
}

function displayName(p: Peer | undefined, id = ""): string {
	if (!p) return shortID(id);
	return p.nick?.trim() || shortID(p.id);
}

function peerName(id: string): string {
	if (self && id === self.id) return self.nick;
	return displayName(peer(id), id);
}

// colourFor is chat.ColorForID: the colour of a peer that chose none, the
// same on every machine.
function colourFor(id: string): string {
	let sum = 0;
	for (const byte of new TextEncoder().encode(id)) sum = (Math.imul(sum, 31) + byte) >>> 0;
	return colours[sum % colours.length][0];
}

function peerColour(id: string): string {
	const chosen = self && id === self.id ? self.color : peer(id)?.color;
	return chosen && /^#[0-9a-fA-F]{6}$/.test(chosen) ? chosen : colourFor(id);
}

function initials(name: string): string {
	const fields = name.trim().split(/\s+/).filter(Boolean);
	if (fields.length === 0) return "?";
	let out = [...fields[0]][0].toUpperCase();
	if (fields.length > 1) out += [...fields[1]][0].toUpperCase();
	return out;
}

function avatar(element: HTMLElement, name: string, colour: string): void {
	element.textContent = initials(name);
	element.style.background = colour;
}

function humanSize(n: number): string {
	if (n >= 2 ** 30) return (n / 2 ** 30).toFixed(1) + " GiB";
	if (n >= 2 ** 20) return (n / 2 ** 20).toFixed(1) + " MiB";
	if (n >= 2 ** 10) return (n / 2 ** 10).toFixed(1) + " KiB";
	return n + " B";
}

// hereWord says whether a peer is connected to the server now: "here" as
// against known (online / away / busy went on 2026-11-14).
function hereWord(connected: boolean | undefined): string {
	return connected ? "here" : "not here";
}

// anyoneHere: another peer is connected to the server, so a file has
// somewhere to go.
function anyoneHere(): boolean {
	return peers.some((p) => p.connected && p.id !== self?.id);
}

const nobodyForFiles = "Nobody else is connected to the server, so there is no one to send a file to";

// drawAttach disables Attach while nobody else is connected, and says why.
function drawAttach(): void {
	const attach = $<HTMLButtonElement>("attach");
	const ok = anyoneHere();
	attach.disabled = !ok;
	attach.title = ok ? "Send a file to the peer in this conversation (Ctrl+O)" : nobodyForFiles;
	if (ok) attach.removeAttribute("aria-description");
	else attach.setAttribute("aria-description", nobodyForFiles);
}

function time(at: string): string {
	const date = new Date(at);
	return isNaN(date.getTime()) ? "" : date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

// whereTo is chat.WhereTo: where this daemon's messages go, in the words
// every front end uses.
function whereTo(): string {
	if (!up) return "clientd is not answering";
	if (status?.connected && status.server) return "on " + status.server;
	if (status?.connected) return "connected";
	if (status?.server && status.server !== "not set") return "offline — cached";
	return "no server set";
}

// joinedAt is chat.Title past the nickname (the owner, 2026-11-15):
// "@192.168.1.20:47772/lobby", the address and port the daemon's
// connection reached and the open conversation (a channel's name or a
// person's nickname), "@192.168.1.20:47772" with none open; else " · " and
// where the messages go.
function joinedAt(): string {
	if (up && status?.connected && status.serverAddr) {
		const where = current.startsWith("room:") ? "#" + current.slice(5)
			: current ? (peer(peerOfConv(current))?.nick || "") : "";
		return "@" + status.serverAddr + (where ? "/" + where : "");
	}
	return " · " + whereTo();
}

function deliveryNote(m: Message): string {
	if (!m.mine) return "";
	switch (m.state) {
		case "queued": return "waiting for them";
		case "sending": return "sending";
		case "delivered": return "delivered";
		case "failed": return "not delivered";
	}
	return "";
}

// fileLine is the GUI's displayBody for a message announcing a file.
function fileLine(m: Message): string {
	if (!m.transfer) return m.body;
	const line = `${m.transfer.name}  (${humanSize(m.transfer.size)})`;
	const t = transfers.get(m.transfer.id);
	if (!t) return line;
	switch (t.state) {
		case "incoming": return line + "  — offered, waiting for you";
		case "offered": return line + "  — offered, waiting for them";
		case "running": return `${line}  — ${t.size > 0 ? Math.floor((t.done * 100) / t.size) : 0}%`;
		case "done": return t.incoming && t.path ? line + "  — saved to " + t.path : line + "  — sent";
		case "declined": return line + "  — declined";
		case "cancelled": return line + "  — cancelled";
		case "failed": return line + "  — failed: " + (t.error ?? "");
	}
	return line;
}

// --- loading -----------------------------------------------------------------------

async function reloadAll(): Promise<void> {
	if (!chat) return;
	const c = chat;
	try {
		[self, status, peers, prefs] = await Promise.all([c.Identity(), c.Status(), c.Peers().then((p) => p ?? []), c.NotifyPrefs()]);
		transfers.clear();
		for (const t of (await c.Transfers()) ?? []) transfers.set(t.id, t);
	} catch (error) {
		toast(words(error));
	}
	await reloadConvs();
	await reloadMessages();
	drawMe();
	drawStatus();
	drawHeader();
}

async function reloadPeers(): Promise<void> {
	if (!chat) return;
	try {
		peers = (await chat.Peers()) ?? [];
		status = await chat.Status();
		self = await chat.Identity();
	} catch {
		/* the next event reads them again */
	}
}

async function reloadConvs(): Promise<void> {
	if (!chat) return;
	try {
		convs = (await chat.Conversations()) ?? [];
	} catch {
		return;
	}
	drawConvs();
	drawTitle();
}

async function reloadMessages(): Promise<void> {
	const conv = current;
	if (!chat || !conv) {
		messages = [];
		drawMessages(true);
		drawOffer();
		return;
	}
	try {
		const got = (await chat.Messages({ conv, limit: 500 })) ?? [];
		if (conv !== current) return; // another was chosen meanwhile
		const switched = messages.length === 0 || messages[0]?.conv !== conv;
		messages = got;
		drawMessages(switched);
	} catch {
		/* kept as shown */
	}
	drawOffer();
}

async function reloadTransfers(): Promise<void> {
	if (!chat) return;
	try {
		transfers.clear();
		for (const t of (await chat.Transfers()) ?? []) transfers.set(t.id, t);
	} catch {
		return;
	}
	drawOffer();
	drawMessages(false);
}

// --- drawing -----------------------------------------------------------------------

// drawMe is the bar on top: the avatar and "wobbly-otter @ 192.168.1.20"
// (where the person sees they have joined), nothing more (the owner,
// 2026-11-14: no counts there).
function drawMe(): void {
	const nick = self?.nick || "comms-chat-lan";
	$("my-nick").textContent = nick;
	$("my-at").textContent = joinedAt();
	avatar($("my-avatar"), nick, self ? peerColour(self.id) : "#5e5e66");
	drawTitle();
	drawAttach();
}

// drawTitle names the tab after whose window it is, and the unread count:
// two of these side by side, or a tab in the background, say which.
function drawTitle(): void {
	const unread = convs.reduce((sum, c) => sum + (c.unread || 0), 0);
	const name = self?.nick ? self.nick + joinedAt() : "comms-chat-lan";
	document.title = unread > 0 ? `(${unread}) ${name}` : name;
}

function convTitle(c: Conversation): string {
	if (c.room) return "# " + c.room;
	return c.title;
}

// userStatus is a user's mark (the owner, 2026-11-16): "here" (connected
// now: a green dot), "history" (not, but a conversation here: a gray
// ring), "" (neither: no dot).
function userStatus(c: Conversation): string {
	if (c.room) return "";
	if (c.connected) return "here";
	return c.last ? "history" : "";
}

function convSubtitle(c: Conversation): string {
	if (c.room) return c.last ?? "";
	const parts = [hereWord(c.connected)];
	if (c.last) parts.push(c.last);
	return parts.join(" · ");
}

// users are the Users list's rows: every peer clientd knows, connected
// first, then by name; their conversation's unread count and last line
// where there is one (the owner, 2026-11-15: Channels over Users).
function users(): Conversation[] {
	const byPeer = new Map<string, Conversation>();
	for (const c of convs) if (!c.room) byPeer.set(peerOfConv(c.id), c);
	return peers
		.filter((p) => p.id !== self?.id)
		.map((p) => {
			const c = byPeer.get(p.id);
			return { id: "peer:" + p.id, title: displayName(p), peer: p.id, unread: c?.unread ?? 0, last: c?.last, connected: !!p.connected, color: p.color };
		})
		// a stranger, neither connected nor with a conversation here, is
		// not listed (the owner, 2026-11-16)
		.filter((c) => c.connected || !!c.last)
		.sort((a, b) => (a.connected === b.connected ? a.title.localeCompare(b.title) : a.connected ? -1 : 1));
}

// channels are the Channels list's rows.
function channels(): Conversation[] {
	return convs.filter((c) => c.room);
}

// walk is every row the keyboard walks, the channels then the users.
function walk(): Conversation[] {
	return [...channels(), ...users()];
}

function drawConvs(): void {
	drawList($("channels"), channels());
	drawList($("users"), users());
}

function drawList(list: HTMLElement, rows: Conversation[]): void {
	const focused = list.contains(document.activeElement);
	list.replaceChildren(
		...rows.map((c) => {
			const item = document.createElement("li");
			item.role = "option";
			item.id = "conv-" + cssID(c.id);
			item.dataset.conv = c.id;
			item.setAttribute("aria-selected", String(c.id === current));
			const title = document.createElement("span");
			title.className = "title";
			title.textContent = convTitle(c);
			const status = userStatus(c);
			if (status) {
				const dot = document.createElement("span");
				dot.className = "dot " + status;
				dot.setAttribute("role", "img");
				dot.setAttribute("aria-label", status === "here" ? "connected" : "not connected");
				dot.title = status === "here" ? "Connected now" : "Not connected; you have a conversation";
				title.prepend(dot);
			}
			item.append(title);
			// the row's end: a channel's member count, the unread count, and
			// the row's own buttons (on hover, and on the selected row)
			const end = document.createElement("span");
			end.className = "end";
			if (c.room) {
				const count = document.createElement("span");
				count.className = "count";
				const n = c.members ?? 0;
				count.textContent = String(n);
				count.title = `${n} in #${c.room}`;
				count.setAttribute("aria-label", `${n} ${n === 1 ? "member" : "members"}`);
				end.append(count);
			}
			if (c.unread > 0) {
				const badge = document.createElement("span");
				badge.className = "unread";
				badge.textContent = String(c.unread);
				badge.setAttribute("aria-label", `${c.unread} unread`);
				end.append(badge);
			}
			end.append(rowActions(c));
			item.append(end);
			const sub = document.createElement("span");
			sub.className = "sub";
			sub.textContent = convSubtitle(c);
			item.append(sub);
			item.addEventListener("click", () => select(c.id));
			return item;
		}),
	);
	const selected = current ? list.querySelector<HTMLElement>(`[data-conv="${CSS.escape(current)}"]`) : null;
	if (selected) list.setAttribute("aria-activedescendant", selected.id);
	else list.removeAttribute("aria-activedescendant");
	if (focused) list.focus();
}

// rowActions are a row's own buttons: Leave and Delete for a channel
// (no Delete on #default), Block or Unblock for a peer. A click on one
// does not select the row.
function rowActions(c: Conversation): HTMLElement {
	const box = document.createElement("span");
	box.className = "row-actions";
	const add = (cls: string, icon: string, label: string, act: () => void, tip = label) => {
		const b = iconButton(icon, label, act, false, tip);
		b.classList.add("quiet", cls);
		// After the button's own: stopped in the capture phase, the event
		// never reached the button's bubble-phase listener (the DOM skips a
		// target's bubble listeners once propagation is stopped).
		b.addEventListener("click", (event) => event.stopPropagation());
		box.append(b);
	};
	if (c.room) {
		const room = c.room;
		add("row-leave", icons.leave, `Leave #${room}`, () => leaveRoom(room), `Leave #${room}: you stop getting its messages; the others stay (Alt+L)`);
		if (room !== "default") add("row-delete", icons.trash, `Delete #${room}`, () => deleteRoom(room), `Delete #${room}: everyone in it moves to #default`);
	} else {
		const id = peerOfConv(c.id);
		const blocked = !!peer(id)?.blocked;
		const name = c.title;
		add("row-block", blocked ? icons.unlock : icons.lock, blocked ? `Unblock ${name}` : `Block ${name}`,
			() => void setBlocked(id, !blocked),
			blocked ? `Unblock ${name}: their messages and files reach you again (Alt+B)` : `Block ${name}: nothing of theirs reaches you (Alt+B)`);
	}
	return box;
}

function cssID(id: string): string {
	return id.replace(/[^A-Za-z0-9_-]/g, "_");
}

// drawHeader draws what stands for the header there no longer is (the
// owner, 2026-11-15: no header over the conversation): the attach button's
// state and who is typing, in a line over the message box.
function drawHeader(): void {
	drawAttach();
	drawTyping();
}

// drawTyping shows who is typing in the conversation open, over the
// message box, only while somebody is.
function drawTyping(): void {
	const line = $("typing-line");
	const who = current ? [...(typing.get(current) ?? [])].map(peerName).sort() : [];
	line.textContent = who.length ? `${who.join(", ")} ${who.length > 1 ? "are" : "is"} typing…` : "";
	line.hidden = who.length === 0;
}

function drawMessages(toEnd: boolean): void {
	const list = $("messages");
	const atEnd = list.scrollHeight - list.scrollTop - list.clientHeight < 40;
	if (!current) {
		list.replaceChildren();
		return;
	}
	if (messages.length === 0) {
		const empty = document.createElement("li");
		empty.className = "system";
		empty.textContent = "No messages yet.";
		list.replaceChildren(empty);
		return;
	}
	if (toEnd) {
		list.replaceChildren(...messages.map(messageItem));
	} else {
		// in place: a screen reader reads out the messages added (the log's
		// additions), not the whole conversation again at each change
		const wanted = new Set(messages.map((m) => m.id));
		const shown = new Map<string, HTMLLIElement>();
		for (const item of [...list.children] as HTMLLIElement[]) {
			if (item.dataset.id && wanted.has(item.dataset.id)) shown.set(item.dataset.id, item);
			else item.remove();
		}
		let next = list.firstElementChild;
		for (const m of messages) {
			const item = shown.get(m.id);
			if (item) {
				updateItem(item, m);
				if (item !== next) list.insertBefore(item, next);
				next = item.nextElementSibling;
			} else {
				list.insertBefore(messageItem(m), next);
			}
		}
	}
	markRuns(list);
	if (toEnd || atEnd) list.scrollTop = list.scrollHeight;
}

// markRuns marks a message that continues its author's run (the same
// author within five minutes, neither a line of the app's own): its name
// and picture are not shown again (the owner, 2026-11-16).
function markRuns(list: HTMLElement): void {
	let prev: Message | undefined;
	for (const item of [...list.children] as HTMLLIElement[]) {
		const m = messages.find((x) => x.id === item.dataset.id);
		const cont = !!m && !!prev && !m.system && !prev.system && m.from === prev.from && !!m.mine === !!prev.mine &&
			Date.parse(m.sent) - Date.parse(prev.sent) < 5 * 60 * 1000;
		item.classList.toggle("cont", cont);
		prev = m;
	}
}

// updateItem brings a message shown up to date: its delivery, a file's
// progress, the answer an offer waits for.
function updateItem(item: HTMLLIElement, m: Message): void {
	if (m.system) {
		item.textContent = fileLine(m);
		return;
	}
	const meta = item.querySelector<HTMLElement>(".meta");
	if (meta) {
		const text = [time(m.sent), deliveryNote(m)].filter(Boolean).join("  ·  ");
		if (meta.textContent !== text) meta.textContent = text;
		meta.classList.toggle("failed", !!m.mine && m.state === "failed");
	}
	const body = item.querySelector<HTMLElement>(".body");
	if (body && body.textContent !== fileLine(m)) body.textContent = fileLine(m);
	const t = m.transfer ? transfers.get(m.transfer.id) : undefined;
	const actions = item.querySelector(".file-actions");
	if (t?.state === "incoming" && !actions) item.lastElementChild?.append(fileActions(t));
	else if (t?.state !== "incoming") actions?.remove();
}

function fileActions(t: Transfer): HTMLElement {
	const actions = document.createElement("div");
	actions.className = "file-actions";
	actions.append(
		iconButton(icons.check, `Accept ${t.name}`, () => void answer(t, true), true),
		iconButton(icons.close, `Decline ${t.name}`, () => void answer(t, false)),
	);
	return actions;
}

function messageItem(m: Message): HTMLLIElement {
	const item = document.createElement("li");
	item.dataset.id = m.id;
	if (m.system) {
		item.className = "system";
		item.textContent = fileLine(m);
		return item;
	}
	if (m.mine) item.className = "mine";
	const name = m.fromNick || peerName(m.from);
	const face = document.createElement("span");
	face.className = "avatar";
	face.setAttribute("aria-hidden", "true");
	avatar(face, name, peerColour(m.from));
	const column = document.createElement("div");
	const head = document.createElement("div");
	head.className = "head";
	const who = document.createElement("span");
	who.className = "name";
	who.textContent = name;
	const meta = document.createElement("span");
	meta.className = "meta";
	const delivery = deliveryNote(m);
	meta.textContent = [time(m.sent), delivery].filter(Boolean).join("  ·  ");
	if (m.mine && m.state === "failed") meta.classList.add("failed");
	head.append(who, meta);
	const body = document.createElement("div");
	body.className = m.transfer ? "body file" : "body";
	body.textContent = fileLine(m);
	column.append(head, body);
	const t = m.transfer ? transfers.get(m.transfer.id) : undefined;
	if (t?.state === "incoming") column.append(fileActions(t));
	item.append(face, column);
	return item;
}

function button(text: string, onClick: () => void, primary = false, label = ""): HTMLButtonElement {
	const b = document.createElement("button");
	b.type = "button";
	b.textContent = text;
	if (primary) b.className = "primary";
	if (label) b.setAttribute("aria-label", label);
	b.addEventListener("click", onClick);
	return b;
}

// pendingOffer is the oldest file offered to us in the conversation
// shown: the strip above the composer answers it.
function pendingOffer(): Transfer | undefined {
	let best: Transfer | undefined;
	for (const t of transfers.values()) {
		if (t.state !== "incoming" || (current && t.conv !== current)) continue;
		if (!best || t.at < best.at) best = t;
	}
	return best;
}

function drawOffer(): void {
	const t = current ? pendingOffer() : undefined;
	$("offer").hidden = !t;
	if (t) $("offer-text").textContent = `${peerName(t.peer)} offers ${t.name} (${humanSize(t.size)})`;
}

// problemText is what is wrong with the connection, "" while nothing is:
// clientd not answering (the connection's own words, or why clientd could
// not be started), the server unreachable or not found, with the reason
// clientd gave. A held key change has its own strip.
function problemText(): string {
	if (!up) return link.text || "comms-chat-lan-clientd is not answering — reconnecting…";
	if (!status || status.connected || status.keyChange) return "";
	const reason = note.startsWith("server: ") ? note.slice("server: ".length) : "";
	if (!status.serverSet) return "No server set: type its address in Settings › Me (Ctrl+,).";
	const base = "The server is unreachable — showing what this machine already has.";
	return reason ? `${base} (${reason})` : base;
}

// drawStatus draws what the status bar used to: the bar on top, the
// problem banner (only while there is one) and the key strip.
function drawStatus(): void {
	const text = problemText();
	const banner = $("problem");
	banner.hidden = !text;
	banner.classList.toggle("problem", !!text && (up || link.problem));
	$("problem-text").textContent = text;
	drawMe();
	drawKeyChange();
	if ($<HTMLDialogElement>("dlg-settings").open && page === "you" && !connecting) drawServerState();
	askForServer();
}

// --- the keys: the server refused for its key, and both fingerprints (the GUI's
// and the terminal's words, chat/keytext.go) ---------------------------------------

function keyChangeHeadline(change: KeyChange): string {
	return change.previous ? "Warning: another server answered in place of yours." : "Warning: the server's key changed.";
}

function keyChangeText(change: KeyChange): string {
	const short = (id: string) => id.slice(0, 8);
	let text = change.previous
		? `A server this machine has never met (${short(change.server)}) answered at ${change.address}, in place of the one it was with (${short(change.previous)}).\n\n` +
			`Your server's key:\n  ${change.pinned}\nThe key that answered:\n  ${change.presented}\n\n`
		: `The server ${short(change.server)} answered at ${change.address} with another key than the one this machine pinned the first time it met it.\n\n` +
			`Pinned key:\n  ${change.pinned}\nKey it presented now:\n  ${change.presented}\n\n`;
	text += "This is someone else pretending to be the server, or the server's key really changed (it was reinstalled, or moved to another machine). " +
		"Ask whoever runs the server for its key (comms-chat-lan-server prints it when it starts) and compare it with the key that answered, by phone or in person, not through this chat. " +
		"Accept it only if they are the same. Until then nothing is sent to it.";
	return text;
}

function drawKeyChange(): void {
	const change = up ? status?.keyChange : undefined;
	$("keychange").hidden = !change;
	if (change) $("keychange-text").textContent = `${keyChangeHeadline(change)} Nothing is sent to it until you accept its key.`;
}

function showKeyChange(): void {
	const change = status?.keyChange;
	if (!change) return;
	$("key-title").textContent = keyChangeHeadline(change);
	$("key-body").textContent = keyChangeText(change);
	$("key-accept").dataset.server = change.server;
	$("key-accept").dataset.key = change.presented;
	open("dlg-key", "key-later");
}

async function acceptKey(): Promise<void> {
	const accept = $("key-accept");
	($("dlg-key") as HTMLDialogElement).close();
	if (!chat) return;
	try {
		await chat.AcceptServerKey({ server: accept.dataset.server ?? "", key: accept.dataset.key ?? "" });
		toast("Accepted the server's new key.");
	} catch (error) {
		toast(`The key was not accepted: ${words(error)}`);
	}
	await reloadStatus();
}

async function reloadStatus(): Promise<void> {
	if (!chat) return;
	try {
		status = await chat.Status();
	} catch {
		/* the next event reads it again */
	}
	drawStatus();
}

// --- the server, typed (TCP only, no discovery: the owner, 2026-11-16) ------------

let connecting = false;
let askedServer = false;

// askForServer opens Settings › Me, its Server field first, once a page,
// when clientd has no server set: nothing is automatic.
function askForServer(): void {
	if (askedServer || !up || !status || status.serverSet) return;
	if (document.querySelector("dialog[open]")) return;
	askedServer = true;
	showSettings("you");
}

// serverState is Me's line under the server, and whether it is good news.
function serverState(st: DaemonStatus | undefined): { text: string; tone: "" | "ok" | "bad" } {
	if (!st) return { text: "", tone: "" };
	if (st.keyChange) return { text: `${keyChangeHeadline(st.keyChange)} Compare the keys before accepting.`, tone: "bad" };
	if (st.connected) return { text: `Connected to ${st.serverAddr || st.serverSet}.`, tone: "ok" };
	if (!st.serverSet) return { text: "No server set: type its address (host, or host:port; the port is 47772 unless the server says otherwise) and Connect.", tone: "" };
	const why = capital(st.note || "not connected") + ".";
	if (st.serverFrom && st.serverFrom !== "settings") return { text: `Given with ${st.serverFrom} for this run. ${why}`, tone: "bad" };
	return { text: why, tone: "bad" };
}

function capital(text: string): string {
	return text ? text[0].toUpperCase() + text.slice(1) : text;
}

function drawServerState(state = serverState(status)): void {
	const line = $("pf-server-state");
	line.textContent = state.text;
	line.className = state.tone;
	$("pf-server-compare").hidden = !status?.keyChange;
}

// connectServer is Me's Connect (and Save's, for a server typed and not
// connected yet): clientd checks the address, keeps it, dials it and says
// what came of it.
async function connectServer(): Promise<void> {
	const field = $<HTMLInputElement>("pf-server");
	if (!chat || connecting) return;
	connecting = true;
	drawServerState({ text: `Connecting to ${field.value.trim()}…`, tone: "" });
	try {
		const result = await chat.SetServer({ server: field.value });
		field.value = result.server;
		await reloadStatus();
		drawServerState(result.connected ? { text: `Connected to ${result.server}.`, tone: "ok" } : { text: capital(result.problem ?? "not connected") + ".", tone: "bad" });
	} catch (error) {
		drawServerState({ text: words(error), tone: "bad" });
	} finally {
		connecting = false;
	}
}

$("pf-connect").addEventListener("click", () => void connectServer());
$("pf-server").addEventListener("keydown", (event) => {
	if (event.key === "Enter") {
		event.preventDefault();
		void connectServer();
	}
});
$("pf-server-compare").addEventListener("click", () => {
	$<HTMLDialogElement>("dlg-settings").close();
	showKeyChange();
});

let toastTimer = 0;
function toast(text: string): void {
	const element = $("toast");
	element.textContent = text;
	element.classList.add("shown");
	clearTimeout(toastTimer);
	toastTimer = window.setTimeout(() => element.classList.remove("shown"), 4000);
}

// --- actions -----------------------------------------------------------------------

function select(conv: string): void {
	if (conv === current) {
		$("composer").focus();
		return;
	}
	current = conv;
	messages = [];
	drawConvs();
	drawHeader();
	drawMe();
	void reloadMessages();
	void markRead(conv);
}

function move(delta: number): void {
	const rows = walk();
	if (rows.length === 0) return;
	let index = rows.findIndex((c) => c.id === current);
	index = index < 0 ? 0 : (index + delta + rows.length) % rows.length;
	select(rows[index].id);
	document.querySelector<HTMLElement>(`.convlist [data-conv="${CSS.escape(rows[index].id)}"]`)?.scrollIntoView({ block: "nearest" });
}

async function markRead(conv: string): Promise<void> {
	if (!chat || !conv || document.hidden) return;
	try {
		if ((await chat.MarkRead(conv)) > 0) await reloadConvs();
	} catch {
		/* the badge stays */
	}
}

async function send(): Promise<void> {
	const box = $<HTMLTextAreaElement>("composer");
	const text = box.value.trim();
	if (!text) return;
	if (!current) {
		toast("Nowhere to send it: pick a conversation on the left, or press Alt+N to join a channel.");
		return;
	}
	const conv = current;
	box.value = "";
	grow();
	noteTyping(false);
	const sent = await run("The message was not sent", (c) => c.Send({ conv, body: text }));
	if (sent === undefined) {
		box.value = text; // given back, not lost
		grow();
		return;
	}
	await reloadMessages();
	await reloadConvs();
}

let lastTyping = 0;
let typingOn = false;
function noteTyping(on: boolean): void {
	if (!chat || !current) return;
	const now = Date.now();
	if (on && typingOn && now - lastTyping < 500) return;
	if (!on && !typingOn) return;
	lastTyping = now;
	typingOn = on;
	const conv = current;
	chat.SetTyping({ conv, typing: on }).catch(() => {});
}

function grow(): void {
	const box = $<HTMLTextAreaElement>("composer");
	box.style.height = "auto";
	box.style.height = Math.min(box.scrollHeight + 2, 160) + "px";
}

async function answer(t: Transfer, accept: boolean): Promise<void> {
	if (accept) await run("The file was not accepted", (c) => c.AcceptFile(t.id));
	else await run("The file was not declined", (c) => c.DeclineFile({ transfer: t.id, reason: "declined" }));
	await reloadTransfers();
}

async function setBlocked(id: string, blocked: boolean): Promise<void> {
	await run(blocked ? "The peer was not blocked" : "The peer was not unblocked", (c) => c.Block({ id, blocked }));
	await reloadPeers();
	await reloadConvs();
	drawHeader();
	drawStatus();
}

// --- dialogs -----------------------------------------------------------------------

function open(id: string, focus?: string): HTMLDialogElement {
	for (const shown of document.querySelectorAll<HTMLDialogElement>("dialog[open]")) shown.close();
	const dialog = $<HTMLDialogElement>(id);
	dialog.showModal();
	if (focus) $(focus).focus();
	return dialog;
}

for (const closer of document.querySelectorAll<HTMLElement>("dialog [data-close]")) {
	closer.addEventListener("click", () => closer.closest("dialog")?.close());
}
// a dialog closed gives the keyboard back to the composer, where it lives
for (const dialog of document.querySelectorAll<HTMLDialogElement>("dialog")) {
	dialog.addEventListener("close", () => {
		if (!document.querySelector("dialog[open]")) $("composer").focus();
	});
}

// Settings: one dialog, its pages behind tabs. You, Notifications and the
// files' size are saved with Save, as Preferences were; the theme applies
// at once; Files, Keyboard and About are read as they are.
const pages = ["you", "notify", "look", "files", "keys", "about"] as const;
type Page = (typeof pages)[number];
let page: Page = "you";

function showPage(next: Page): void {
	page = next;
	for (const each of pages) {
		const tab = $(`tab-${each}`);
		// every tab is a stop of its own (no arrow keys: no key is added
		// without the owner)
		tab.setAttribute("aria-selected", String(each === next));
		$(`pane-${each}`).hidden = each !== next;
	}
	switch (next) {
		case "files": void fillFiles(); break;
		case "keys": $("keys-body").textContent = keysText; break;
		case "about": void fillAbout(); break;
	}
}

for (const each of pages) {
	$(`tab-${each}`).addEventListener("click", () => showPage(each));
}

function showSettings(at: Page = "you"): void {
	$<HTMLInputElement>("pf-nick").value = self?.nick ?? "";
	$<HTMLInputElement>("pf-server").value = status?.serverSet ?? "";
	drawServerState();
	const colour = $<HTMLSelectElement>("pf-color");
	colour.replaceChildren(
		...colours.map(([hex, name]) => {
			const option = document.createElement("option");
			option.value = hex;
			option.textContent = name;
			return option;
		}),
	);
	colour.value = colours.some(([hex]) => hex === self?.color) ? self!.color : colours[0][0];
	$<HTMLInputElement>("pf-auto").value = String(Math.floor((self?.autoAcceptFiles ?? 0) / 1024));
	$<HTMLInputElement>("pf-enabled").checked = prefs.enabled;
	$<HTMLInputElement>("pf-desktop").checked = !!prefs.desktop;
	$<HTMLInputElement>("pf-direct").checked = !!prefs.directOnly;
	$<HTMLInputElement>("pf-mentions").checked = !!prefs.mentions;
	$<HTMLInputElement>(`theme-${savedTheme()}`).checked = true;
	drawBrowserNotifications();
	open("dlg-settings");
	showPage(at);
	// no server yet: the first thing to type (nothing is automatic)
	$(at === "you" ? (status?.serverSet ? "pf-nick" : "pf-server") : `tab-${at}`).focus();
}

$("pf-random").addEventListener("click", () => {
	const field = $<HTMLInputElement>("pf-nick");
	field.value = randomNick();
	field.focus();
});

for (const radio of document.querySelectorAll<HTMLInputElement>('input[name="theme"]')) {
	radio.addEventListener("change", () => {
		if (radio.checked) setTheme(radio.value);
	});
}

function drawBrowserNotifications(): void {
	const note = $("pf-browser-note"), ask = $("pf-browser");
	if (!("Notification" in window)) {
		note.textContent = "This browser shows no notifications: new messages ring in the tab's title instead.";
		ask.hidden = true;
		return;
	}
	const permission = Notification.permission;
	note.textContent =
		permission === "granted" ? "This browser shows them while the page is in the background." :
		permission === "denied" ? "This browser was told not to show them: the tab's title counts new messages instead." :
		"This browser asks before it shows them.";
	ask.hidden = permission !== "default";
}

$("pf-browser").addEventListener("click", async () => {
	try {
		await Notification.requestPermission();
	} catch {
		/* an old browser's callback form: the note says how it stands */
	}
	drawBrowserNotifications();
});

$("settings-form").addEventListener("submit", async (event) => {
	const submitter = (event as SubmitEvent).submitter as HTMLButtonElement | null;
	if (submitter?.value !== "save" || !self) return;
	const next: Identity = { ...self, nick: $<HTMLInputElement>("pf-nick").value.trim(), color: $<HTMLSelectElement>("pf-color").value };
	const kib = Number.parseInt($<HTMLInputElement>("pf-auto").value, 10);
	if (Number.isFinite(kib) && kib >= 0) next.autoAcceptFiles = kib * 1024;
	const nextPrefs: NotifyPrefs = {
		enabled: $<HTMLInputElement>("pf-enabled").checked, desktop: $<HTMLInputElement>("pf-desktop").checked,
		directOnly: $<HTMLInputElement>("pf-direct").checked, mentions: $<HTMLInputElement>("pf-mentions").checked,
	};
	const saved = await run("Settings were not saved", async (c) => {
		prefs = await c.SetNotifyPrefs(nextPrefs);
		return c.SetIdentity(next);
	});
	if (saved) self = saved;
	const typed = $<HTMLInputElement>("pf-server").value.trim();
	if (typed && typed !== status?.serverSet) await connectServer();
	drawStatus();
	drawMessages(false);
});

function showJoin(): void {
	$<HTMLInputElement>("join-name").value = "";
	open("dlg-join", "join-name");
}

$("join-form").addEventListener("submit", async (event) => {
	const submitter = (event as SubmitEvent).submitter as HTMLButtonElement | null;
	if (submitter && !submitter.classList.contains("primary")) return;
	const name = $<HTMLInputElement>("join-name").value.trim();
	if (!name) return;
	const room = await run("The channel was not joined", (c) => c.JoinRoom(name));
	if (!room) return;
	await reloadConvs();
	select("room:" + room.room);
});

function showOffer(): void {
	if (!anyoneHere()) {
		toast(nobodyForFiles + ".");
		return;
	}
	if (!current || isRoom(current)) {
		showText("Files go to one person",
			"A file is offered to a single peer, who accepts or declines it. Pick a peer on the left rather than a channel.");
		return;
	}
	$("file-lead").textContent =
		`The file is offered to ${peerName(peerOfConv(current))}, who accepts or declines it. ` +
		"comms-chat-lan-clientd reads it on this machine, as you: give its full path (a browser does not tell a page where a file is).";
	$<HTMLInputElement>("file-path").value = "";
	open("dlg-file", "file-path");
}

$("file-form").addEventListener("submit", async (event) => {
	const submitter = (event as SubmitEvent).submitter as HTMLButtonElement | null;
	if (submitter && !submitter.classList.contains("primary")) return;
	const path = $<HTMLInputElement>("file-path").value.trim();
	const conv = current;
	if (!path || !conv) return;
	toast("Offering " + path + "…");
	const offered = await run("The file was not offered", (c) => c.OfferFile({ conv, path }));
	if (offered) toast(`${offered.name} offered: waiting for them`);
	await reloadTransfers();
	await reloadMessages();
});

async function fillFiles(): Promise<void> {
	await reloadTransfers();
	const table = $("files-table");
	const list = [...transfers.values()].sort((a, b) => (a.at < b.at ? 1 : -1));
	$("files-lead").textContent = list.length
		? "A file nobody agreed to is never written to disk. Accepted files go to your Downloads folder."
		: "No file offered or received yet. Send one with Ctrl+O in a conversation with one peer.";
	if (!list.length) {
		table.replaceChildren();
		return;
	}
	const head = document.createElement("tr");
	for (const title of ["File", "With", "State", ""]) {
		const th = document.createElement("th");
		th.scope = "col";
		th.textContent = title;
		head.append(th);
	}
	const rows = list.map((t) => {
		const row = document.createElement("tr");
		const state = t.state === "running" ? `${t.size > 0 ? Math.floor((t.done * 100) / t.size) : 0}%` :
			t.state === "done" && t.incoming && t.path ? "saved to " + t.path : t.state === "failed" ? "failed: " + (t.error ?? "") : t.state;
		for (const text of [`${t.name} (${humanSize(t.size)})`, (t.incoming ? "from " : "to ") + peerName(t.peer), state]) {
			const td = document.createElement("td");
			td.textContent = text;
			row.append(td);
		}
		const actions = document.createElement("td");
		if (t.state === "incoming") {
			actions.append(
				iconButton(icons.check, `Accept ${t.name}`, async () => { await answer(t, true); await fillFiles(); }, true),
				document.createTextNode(" "),
				iconButton(icons.close, `Decline ${t.name}`, async () => { await answer(t, false); await fillFiles(); }),
			);
		} else if (t.state === "offered" || t.state === "running") {
			actions.append(iconButton(icons.close, `Cancel ${t.name}`, async () => {
				await run("The transfer was not cancelled", (c) => c.DeclineFile({ transfer: t.id, reason: "cancelled" }));
				await fillFiles();
			}));
		}
		row.append(actions);
		return row;
	});
	table.replaceChildren(head, ...rows);
}

function showText(title: string, body: string): void {
	$("text-title").textContent = title;
	$("text-body").textContent = body;
	open("dlg-text", "text-body");
}

const keysText = `Enter         send (Shift+Enter: a new line)
Ctrl+,        Settings
Alt+N         a new channel, or join one (Ctrl+N is the browser's own)
Alt+W         hide or show the list (channels and users)
Ctrl+O        send a file to the peer in this conversation
Ctrl+R        mark this conversation read (opening one marks it read)
Alt+Up/Down   previous / next conversation
Alt+B         block or unblock the peer in this conversation
Alt+T         Settings, at Files: files offered and received
Alt+L         leave this channel
Page Up/Down  scroll the conversation
Escape        put the cursor back in the message box
F1 or ?       Settings, at Keyboard: this list (? outside the message box)
Tab           move between the buttons, the conversations and the messages;
              in the conversations, Up/Down/Home/End choose one

The buttons on the page do the same: the list shown or hidden and Settings
at the top right, a new channel by the Channels header, leave and delete on
a channel's row, block or unblock on a user's, attach and send by the
message box. Nothing on this page can only be reached with the mouse.`;

// fillAbout is Settings › About: where the data lives, the server's id,
// this machine's id, its key and the server's key, and nothing else (the
// owner, 2026-11-16; chat.AboutItems), each in a field to select and copy.
async function fillAbout(): Promise<void> {
	let st: DaemonStatus | undefined = status;
	try {
		if (chat) st = status = await chat.Status();
	} catch {
		/* what the page already has */
	}
	const items: [string, string][] = [
		["Storage", st?.dataDir || "memory (nothing is written to disk)"],
		["Server's id", st?.serverID || "no server met yet"],
		["Your id", st?.self.id || "not known yet"],
		["Your key", st?.fingerprint || "not loaded yet"],
		["Server's key", st?.serverKey || "no server met yet"],
	];
	$("about-list").replaceChildren(...items.map(([label, value], i) => {
		const row = document.createElement("div");
		row.className = "row";
		const name = document.createElement("label");
		name.htmlFor = `about-${i}`;
		name.textContent = label;
		const field = document.createElement("input");
		field.type = "text";
		field.id = `about-${i}`;
		field.readOnly = true;
		field.value = value;
		field.addEventListener("focus", () => field.select());
		row.append(name, field);
		return row;
	}));
}

// --- events --------------------------------------------------------------------------

function onEvent(ev: Event): void {
	switch (ev.kind) {
		case "chat.message":
		case "chat.state":
			void (async () => {
				await reloadConvs();
				if (ev.conv === current) {
					await reloadMessages();
					void markRead(current);
				}
			})();
			break;
		case "chat.peers":
			void (async () => {
				await reloadPeers();
				await reloadConvs();
				drawHeader();
				drawStatus();
			})();
			break;
		case "chat.typing": {
			if (!ev.conv || !ev.peer) break;
			const who = typing.get(ev.conv) ?? new Set<string>();
			if (ev.typing) who.add(ev.peer);
			else who.delete(ev.peer);
			typing.set(ev.conv, who);
			if (ev.conv === current) drawTyping();
			break;
		}
		case "chat.transfer":
			if (ev.transfer) transfers.set(ev.transfer.id, ev.transfer);
			drawOffer();
			drawMessages(false);
			if ($<HTMLDialogElement>("dlg-settings").open && page === "files") void fillFiles();
			break;
		case "chat.notify":
			notify(ev.title ?? "comms-chat-lan", ev.body ?? "", ev.conv ?? "");
			break;
		case "chat.status":
			note = ev.text ?? "";
			void reloadStatus();
			break;
	}
}

// notify is clientd's word that a message deserves the person's attention
// (its preferences already applied): a notification from the browser
// while the page is in the background and the person asked for them, else
// a line on the page.
function notify(title: string, body: string, conv: string): void {
	if (document.hidden && prefs.desktop && "Notification" in window && Notification.permission === "granted") {
		const shown = new Notification(title, { body, tag: conv || undefined });
		shown.addEventListener("click", () => {
			window.focus();
			if (conv) select(conv);
			shown.close();
		});
		return;
	}
	if (conv !== current || document.hidden) toast(`${title}: ${body}`);
}

document.addEventListener("visibilitychange", () => {
	if (!document.hidden && current) void markRead(current);
});

// --- the keyboard ----------------------------------------------------------------------

// altLetter runs Alt+<letter>, read by the key's place (event.code), so
// that it works where Alt makes a letter of its own (macOS's Option).
function altLetter(code: string): boolean {
	switch (code) {
		case "KeyN": showJoin(); return true;
		case "KeyW": setPaneHidden(!document.body.classList.contains("pane-hidden"), true); return true; // the list hidden or shown (2026-11-16)
		case "KeyT": showSettings("files"); return true;
		case "KeyB": {
			const p = peerOfConv(current);
			if (p) void setBlocked(p, !peer(p)?.blocked);
			else toast("Blocking applies to one peer: pick somebody on the left first.");
			return true;
		}
		case "KeyL": leaveRoom(); return true; // the channel open
	}
	return false;
}

function inText(target: EventTarget | null): boolean {
	return target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement ||
		(target instanceof HTMLInputElement && !["checkbox", "radio", "button", "submit"].includes(target.type));
}

document.addEventListener("keydown", (event) => {
	if (document.querySelector("dialog[open]")) return; // a dialog keeps its keys (Escape closes it)
	const key = event.key;
	const ctrl = event.ctrlKey || event.metaKey;
	let handled = true;
	if (event.altKey && !ctrl && !event.shiftKey) {
		switch (key) {
			case "ArrowUp": move(-1); break;
			case "ArrowDown": move(1); break;
			default: handled = altLetter(event.code); break;
		}
	} else if (ctrl && !event.altKey && !event.shiftKey) {
		switch (key) {
			case "o": case "O": showOffer(); break;
			case ",": showSettings("you"); break; // Settings (the owner, 2026-11-15)
			case "r": case "R": void markRead(current).then(() => reloadConvs()); break;
			default: handled = false;
		}
	} else if (!ctrl && !event.altKey) {
		switch (key) {
			case "Escape": $("composer").focus(); break;
			case "PageUp": $("messages").scrollBy({ top: -$("messages").clientHeight * 0.8 }); break;
			case "PageDown": $("messages").scrollBy({ top: $("messages").clientHeight * 0.8 }); break;
			case "F1": showSettings("keys"); break;
			case "?":
				if (inText(event.target)) handled = false;
				else showSettings("keys");
				break;
			default: handled = false;
		}
	} else {
		handled = false;
	}
	if (handled) event.preventDefault();
});

// each list: one tab stop, Up/Down/Home/End choose, Enter to the message box
for (const [id, rowsOf] of [["channels", channels], ["users", users]] as const) {
	const list = $(id);
	list.addEventListener("keydown", (event) => {
		if (event.altKey || event.ctrlKey || event.metaKey) return;
		const rows = rowsOf();
		const index = rows.findIndex((c) => c.id === current);
		let next = -1;
		if (event.key === "ArrowDown") next = Math.min(index + 1, rows.length - 1);
		else if (event.key === "ArrowUp") next = Math.max(index - 1, 0);
		else if (event.key === "Home") next = 0;
		else if (event.key === "End") next = rows.length - 1;
		else if (event.key === "Enter" && current) {
			event.preventDefault();
			$("composer").focus();
			return;
		}
		if (next < 0 || !rows[next]) return;
		event.preventDefault();
		select(rows[next].id);
		list.focus();
		list.querySelector<HTMLElement>(`[data-conv="${CSS.escape(rows[next].id)}"]`)?.scrollIntoView({ block: "nearest" });
	});
}

// The left pane hidden or shown (the top bar's first button), remembered
// in this browser (localStorage, which may be refused: then for the visit).
const paneKey = "comms-chat-lan-client-wui.pane";

function setPaneHidden(hidden: boolean, keep: boolean): void {
	document.body.classList.toggle("pane-hidden", hidden);
	const button = $("act-pane");
	const label = hidden ? "Show the list (Alt+W)" : "Hide the list (Alt+W)";
	button.title = label;
	button.setAttribute("aria-label", label);
	// pressed while the list shows: the sidebar icon's column filled
	button.setAttribute("aria-pressed", String(!hidden));
	if (!keep) return;
	try {
		if (hidden) localStorage.setItem(paneKey, "hidden");
		else localStorage.removeItem(paneKey);
	} catch {
		/* for this visit only */
	}
}

$("act-pane").addEventListener("click", () => setPaneHidden(!document.body.classList.contains("pane-hidden"), true));
try {
	if (localStorage.getItem(paneKey) === "hidden") setPaneHidden(true, false);
} catch {
	/* shown */
}

const composer = $<HTMLTextAreaElement>("composer");
composer.addEventListener("keydown", (event) => {
	if (event.key === "Enter" && !event.shiftKey && !event.altKey && !event.ctrlKey && !event.metaKey && !event.isComposing) {
		event.preventDefault();
		void send();
	}
});
composer.addEventListener("input", () => {
	grow();
	noteTyping(composer.value.trim() !== "");
});
$("composer-form").addEventListener("submit", (event) => {
	event.preventDefault();
	void send();
});

// leaveRoom leaves a channel (the one open when none is named): this
// person alone; everyone else stays in it.
function leaveRoom(name = ""): void {
	if (!name && !isRoom(current)) {
		toast("Leaving applies to a channel: pick one on the left first.");
		return;
	}
	const room = name || roomOf(current);
	$("text-title").textContent = `Leave #${room}?`;
	$("text-body").textContent = "You will stop getting messages sent to this channel; everyone else stays in it. What has already been said stays in your history.";
	const buttons = $("text-buttons");
	const leave = button("Leave", async () => {
		$<HTMLDialogElement>("dlg-text").close();
		await run("The channel was not left", (c) => c.LeaveRoom(room));
		if (current === "room:" + room) current = "";
		await reloadConvs();
		await reloadMessages();
		drawHeader();
	}, true);
	leave.id = "leave-confirm";
	const cancel = button("Cancel", () => $<HTMLDialogElement>("dlg-text").close());
	buttons.replaceChildren(cancel, leave);
	const dialog = open("dlg-text");
	cancel.focus();
	dialog.addEventListener("close", () => {
		const close = button("Close", () => $<HTMLDialogElement>("dlg-text").close());
		buttons.replaceChildren(close);
	}, { once: true });
}

// deleteRoom deletes a channel for everybody, once confirmed: the server
// moves everyone in it into #default. #default itself cannot be deleted.
let deleting = "";
function deleteRoom(room: string): void {
	if (room === "default") {
		toast("#default cannot be deleted.");
		return;
	}
	deleting = room;
	$("delete-title").textContent = `Delete #${room}?`;
	open("dlg-delete", "delete-cancel");
}

$("delete-confirm").addEventListener("click", async () => {
	const room = deleting;
	$<HTMLDialogElement>("dlg-delete").close();
	if (!room) return;
	await run("The channel was not deleted", (c) => c.DeleteRoom(room));
	await reloadConvs();
	select("room:default");
});

$("act-settings").addEventListener("click", () => showSettings());
$("act-join").addEventListener("click", showJoin);
$("attach").addEventListener("click", showOffer);
$("keychange-compare").addEventListener("click", showKeyChange);
$("key-accept").addEventListener("click", () => void acceptKey());
$("offer-accept").addEventListener("click", () => { const t = pendingOffer(); if (t) void answer(t, true); });
$("offer-decline").addEventListener("click", () => { const t = pendingOffer(); if (t) void answer(t, false); });

// --- the connection ----------------------------------------------------------------------

function statusText(s: Status): { text: string; problem: boolean } {
	switch (s.phase) {
		case "connecting":
			return s.attempt > 1 ? { text: "can't reach comms-chat-lan-clientd, retrying…", problem: true } : { text: "connecting…", problem: false };
		case "waiting": {
			const retry = `retrying in ${Math.ceil((s.retryIn ?? 0) / 1000)}s`;
			return s.attempt === 0 ? { text: "lost comms-chat-lan-clientd, " + retry, problem: true } : { text: "can't reach comms-chat-lan-clientd, " + retry, problem: true };
		}
		case "closed":
			return { text: "not connected to comms-chat-lan-clientd", problem: true };
	}
	return { text: "", problem: false };
}

// checkDaemon asks the server whether it could start clientd (GET
// /daemon, goframework R115) and, when it is being started or could not
// be, says so in place of "can't reach": the reason in the daemon's own
// words ("comms-chat-lan-clientd not found next to this program or on
// PATH"). Asked after a failure, the server tries again.
async function checkDaemon(): Promise<void> {
	try {
		const answer = await fetch("/daemon", { cache: "no-store" });
		if (answer.status === 401 || answer.status === 403) return endSession();
		if (!answer.ok) return;
		const daemon = (await answer.json()) as { state: string; error?: string };
		if (up) return;
		if (daemon.state === "starting") link = { text: "starting comms-chat-lan-clientd…", problem: false };
		else if (daemon.state === "failed") link = { text: (daemon.error ?? "comms-chat-lan-clientd could not be started") + " — trying again", problem: true };
		else return;
		drawStatus();
	} catch {
		// the server itself is away: the connection's own words stay
	}
}

// sessionOver asks the server for the page itself: 401 or 403 (or a
// redirect, to a sign-in) means this page's session is over; any other
// answer, or none (the server away), means the connection is merely down,
// and reconnecting goes on.
async function sessionOver(): Promise<boolean> {
	if (!signIn) return false; // no session to be over
	try {
		const answer = await fetch("/", { cache: "no-store", redirect: "manual", credentials: "same-origin" });
		return answer.status === 401 || answer.status === 403 || answer.type === "opaqueredirect";
	} catch {
		return false;
	}
}

// endSession puts the page down for good: no more dialling, no more
// asking, and the notice that says how to get a new session in place of
// the chat (and of any "connecting…").
function endSession(): void {
	if (ended || !signIn) return;
	ended = true;
	up = false;
	stopping.abort();
	void connection?.close().catch(() => undefined);
	clearTimeout(toastTimer);
	document.querySelectorAll<HTMLDialogElement>("dialog[open]").forEach((dialog) => dialog.close());
	for (const child of Array.from(document.body.children)) {
		if (child instanceof HTMLElement && child.id !== "session-ended" && child.tagName !== "SCRIPT") child.hidden = true;
	}
	link = { text: "session ended", problem: true };
	$("my-at").textContent = " · " + link.text;
	document.body.classList.add("ended");
	$("session-ended").hidden = false;
	document.title = "Session ended — comms-chat-lan";
}

// askSignIn asks the server whether sign-in is on, so that the page's end
// is noticed only then; a 401 is a session already over.
async function askSignIn(): Promise<void> {
	try {
		const answer = await fetch("/sign-in", { cache: "no-store", redirect: "manual", credentials: "same-origin" });
		if (answer.status === 401 || answer.type === "opaqueredirect") {
			signIn = true;
			endSession();
			return;
		}
		if (!answer.ok) return;
		signIn = ((await answer.json()) as { on: boolean }).on === true;
	} catch {
		// the server itself is away: sign-in taken as off
	}
}
void askSignIn();

function start(): void {
	drawStatus();
	drawHeader();
	const url = `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/clients`;
	connect({
		url,
		name: "web",
		reconnect: true,
		signal: stopping.signal,
		onConnected: (made: Connection) => {
			connection = made;
			chat ??= newChat(made);
		},
		onStatus: (s) => {
			if (ended) return;
			const was = up;
			link = statusText(s);
			up = s.phase === "connected";
			if (was !== up) $("announce").textContent = up ? "Connected to comms-chat-lan-clientd." : link.text;
			drawStatus();
			// the connection down: the session's end, or only clientd's (or
			// the server's) absence, which reconnecting deals with
			if (!up && s.phase !== "connecting") {
				void sessionOver().then((over) => (over ? endSession() : checkDaemon()));
			}
		},
		// clientd keeps no events for a client away: at each connection the
		// page reads everything again
		onReload: (connection: Connection) => {
			chat ??= newChat(connection);
			return reloadAll();
		},
		events: chatEvents({
			"chat.message": onEvent,
			"chat.state": onEvent,
			"chat.peers": onEvent,
			"chat.typing": onEvent,
			"chat.transfer": onEvent,
			"chat.notify": onEvent,
			"chat.status": onEvent,
		}),
	}).catch((error) => {
		if (ended) return;
		link = {
			text: error instanceof RefusedError
				? "comms-chat-lan-clientd refused this page: is its token the one this server presents?"
				: words(error),
			problem: true,
		};
		drawStatus();
	});
	$("composer").focus();
}

start();
