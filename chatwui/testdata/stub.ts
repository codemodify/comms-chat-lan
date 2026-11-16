// The page's generated stub (web/src/chatapi.ts) against a real
// comms-chat-lan-clientd, through goframework's TypeScript client, in Node:
// run by TestThePagesStubAgainstClientd with CHAT_URL, CHAT_TOKEN and
// CHAT_CLIENT (app-client-typescript's index.ts) set. Prints "ok" and
// exits 0 when every call answered as the Go client's does.

const { connect, RemoteError } = await import(process.env.CHAT_CLIENT!);
const { newChat, chatEvents } = await import(new URL("../web/src/chatapi.ts", import.meta.url).href);

function check(ok: unknown, what: string): void {
	if (!ok) {
		console.error("FAIL:", what);
		process.exit(1);
	}
}

const heard: string[] = [];
const connection = await connect({
	url: process.env.CHAT_URL!,
	name: "page-test",
	token: process.env.CHAT_TOKEN!,
	events: chatEvents({ "chat.message": (ev: { conv?: string; msg?: { body: string } }) => { heard.push(ev.msg?.body ?? ""); } }),
	report: (problem: string) => console.error("report:", problem),
});
const chat = newChat(connection);

const status = await chat.Status();
check(status.self.id && status.clients >= 1 && !status.connected, "Status " + JSON.stringify(status));
const room = await chat.JoinRoom("  General ");
check(room.room === "general" && room.changed, "JoinRoom " + JSON.stringify(room));
const sent = await chat.Send({ conv: "room:general", body: "hello from the page" });
check(sent.mine && sent.body === "hello from the page", "Send " + JSON.stringify(sent));
const messages = await chat.Messages({ conv: "room:general", limit: 10 });
check(messages?.length === 1 && messages[0].id === sent.id, "Messages " + JSON.stringify(messages));
const view = await chat.Conversation("room:general");
check(view.conv.title === "#general", "Conversation " + JSON.stringify(view));
const prefs = await chat.SetNotifyPrefs({ enabled: true, directOnly: true, desktop: false, mentions: true });
check(prefs.directOnly && !(await chat.NotifyPrefs()).desktop, "NotifyPrefs");
const me = await chat.Identity();
check(!("presence" in me) && !!me.nick, "Identity " + JSON.stringify(me));
try {
	await chat.Block({ id: "nobody", blocked: true });
	check(false, "Block of nobody answered");
} catch (error) {
	check(error instanceof RemoteError && String((error as Error).message).endsWith("no such peer"), "Block's error " + error);
}
const left = await chat.LeaveRoom("general");
const after = (await chat.Rooms()) ?? [];
check(left.changed && after.length === 1 && after[0].room === "default", "LeaveRoom: #default alone left " + JSON.stringify(after));
try {
	await chat.DeleteRoom("default");
	check(false, "DeleteRoom of #default answered");
} catch (error) {
	check(error instanceof RemoteError && String((error as Error).message).includes("cannot be deleted"), "DeleteRoom's error " + error);
}
for (let i = 0; i < 100 && !heard.includes("hello from the page"); i++) await new Promise((done) => setTimeout(done, 20));
check(heard.includes("hello from the page"), "the chat.message event, heard " + JSON.stringify(heard));
connection.close();
console.log("ok");
