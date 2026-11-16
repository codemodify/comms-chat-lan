package chat

// WhereTo is the one-line answer to "where are this daemon's messages
// going": the server it is enrolled with, or why there is none. Both front
// ends show it beside the nickname, and they should not word it
// differently — a person running the window and the terminal at once is
// looking at one daemon.
//
// It is short on purpose: it lands in a sidebar and a status line, either
// of which can be dragged narrow, and a truncated warning warns nobody.
func WhereTo(st DaemonStatus, daemonUp bool) string {
	switch {
	case !daemonUp:
		return "clientd is not answering"
	case st.Connected && st.Server != "":
		return "on " + st.Server
	case st.Connected:
		return "connected"
	case st.Server != "" && st.Server != ServerNotSet:
		return "offline — cached"
	default:
		// nothing is automatic: the server is typed (Settings › Me)
		return "no server set"
	}
}

// JoinedAs is what the front ends show where the person sees they have
// joined: the nickname at the IP address of the server this daemon is
// connected to, "wobbly-otter @ 192.168.1.20"; with no connection, the
// nickname and WhereTo ("wobbly-otter · no server set"). The
// address is the one the connection reached (DaemonStatus.ServerIP), not a
// name the server gave itself. It is this machine's line: other people
// see the nickname alone.
func JoinedAs(nick string, st DaemonStatus, daemonUp bool) string {
	if nick == "" {
		nick = "…"
	}
	if daemonUp && st.Connected && st.ServerIP != "" {
		return nick + " @ " + st.ServerIP
	}
	return nick + " · " + WhereTo(st, daemonUp)
}

// Title is the window's title and the top bar's line (the owner,
// 2026-11-15): "nick@server:port/where", where is the open conversation,
// a channel's name or a person's nickname ("wobbly-otter@192.168.1.20:
// 47772/lobby"); "nick@server:port" with none open. The address is the
// one the connection reached (DaemonStatus.ServerAddr). Not connected:
// the nickname and WhereTo ("wobbly-otter · offline — cached").
func Title(nick string, st DaemonStatus, daemonUp bool, where string) string {
	if nick == "" {
		nick = "…"
	}
	if !daemonUp || !st.Connected || st.ServerAddr == "" {
		return nick + " · " + WhereTo(st, daemonUp)
	}
	title := nick + "@" + st.ServerAddr
	if where != "" {
		title += "/" + where
	}
	return title
}
