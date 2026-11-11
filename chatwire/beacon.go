package chatwire

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	connections "goframework.io/networking-connections"

	"github.com/codemodify/comms-chat-lan/chat"
)

// The beacon: "there is a server here", over UDP multicast.
//
// One Beacon type serves both roles. The server calls [Beacon.Update] with
// what it wants said and Run repeats it; a client calls Run without ever
// calling Update, and only listens. A Beacon with nothing to announce
// sends nothing, which is exactly what a client should do.
//
// This is deliberately not mDNS. A correct DNS-SD responder is RFC 6762 and
// RFC 6763 — conflict resolution, known-answer suppression, cache-flush
// bits, negative responses — and a partial one is worse than none, because
// it collides with the real responder (avahi) already running on the
// machine. What this app needs is one sentence, repeated: "I am <id>,
// connect to me on <port>". That is what the beacon sends.
//
// The cost is stated in the README and in docs/protocol.md: the server is
// discoverable only by this application's own clients. `avahi-browse` will
// not show it. Where multicast does not reach — a client on another
// segment, a VPN, a container network without a multicast route — the
// client is told the address instead, with -server or COMMS_CHAT_LAN_SERVER.
const (
	// BeaconGroup is the IPv4 multicast group. 239.192.0.0/14 is the
	// IPv4 organisation-local scope (RFC 2365): it is routed inside a
	// site and never off it, which is exactly the reach a LAN chat wants.
	BeaconGroup = "239.192.77.77"
	// BeaconPort is the UDP port the group is joined on.
	BeaconPort = 47771
	// BeaconMagic prefixes every packet, so anything else that happens to
	// use the group is rejected in one comparison instead of being handed
	// to the JSON parser. It carries the protocol version, so a client of
	// the peer-to-peer version of this application and a server of this
	// one never even parse each other's packets.
	BeaconMagic = "CHATLAN/2 "
	// beaconMaxPacket bounds a packet. It is under the smallest MTU we
	// might meet, so an announcement is never fragmented.
	beaconMaxPacket = 1200

	// BeaconInterval is how often the server re-announces itself.
	BeaconInterval = 12 * time.Second
	// BeaconExpiry is how long a server stays found without being heard
	// from. Three missed announcements: one lost packet, which on a busy
	// wireless network is routine, must not make the server blink out.
	BeaconExpiry = 40 * time.Second
)

// Beacon is the UDP multicast [Discovery].
type Beacon struct {
	// Group and Port override the defaults. Tests use a private group so
	// a test run cannot be seen by, or see, a real one on the same LAN.
	Group string
	Port  int
	// Interval and Expiry override the defaults.
	Interval time.Duration
	Expiry   time.Duration
	// Iface pins the multicast interface by name. Empty means every
	// multicast-capable interface that is up.
	Iface string
	// Loopback lets a second instance on this machine hear us. It is on
	// by default: two copies on one box is how the app is tried out, and
	// it is how the tests work.
	Loopback bool

	mu  sync.Mutex
	ann Announcement
}

// NewBeacon is the beacon configured from the environment:
// COMMS_CHAT_LAN_IFACE pins the interface. A server calls [Beacon.Update] on
// it; a client leaves it silent and only listens.
func NewBeacon() *Beacon {
	return &Beacon{Iface: strings.TrimSpace(os.Getenv(chat.EnvIface)), Loopback: true}
}

// Name implements [Discovery].
func (b *Beacon) Name() string { return "beacon" }

// Update implements [Discovery].
func (b *Beacon) Update(a Announcement) {
	a.Version = ProtocolVersion
	b.mu.Lock()
	b.ann = a
	b.mu.Unlock()
}

func (b *Beacon) current() Announcement {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ann
}

func (b *Beacon) group() string {
	if b.Group != "" {
		return b.Group
	}
	return BeaconGroup
}

func (b *Beacon) port() int {
	if b.Port > 0 {
		return b.Port
	}
	return BeaconPort
}

func (b *Beacon) interval() time.Duration {
	if b.Interval > 0 {
		return b.Interval
	}
	return BeaconInterval
}

func (b *Beacon) expiry() time.Duration {
	if b.Expiry > 0 {
		return b.Expiry
	}
	return BeaconExpiry
}

// Run implements [Discovery]: it joins the group, announces on a ticker
// if there is anything to announce, reads announcements and expires
// servers that go quiet, until ctx is cancelled. It sends a goodbye on the
// way out.
func (b *Beacon) Run(ctx context.Context, ev DiscoveryEvents) error {
	group, err := netip.ParseAddr(b.group())
	if err != nil || !group.Is4() {
		return fmt.Errorf("chat: %q is not an IPv4 multicast address", b.group())
	}
	addr := netip.AddrPortFrom(group, uint16(b.port()))

	// One socket on the group's port, shared with other processes
	// (SharePort: SO_REUSEADDR, and SO_REUSEPORT on the BSDs and macOS;
	// never on Linux, where it would deal each announcement out to one of
	// the copies sharing the port): several copies of the app on one
	// machine must all be able to bind it, and each hear every server,
	// as trying the app out means running two side by side. TTL 1: one
	// hop, this is a LAN app by construction. Joined on nothing yet, so
	// that each interface's join is noted on its own below.
	conn, err := connections.ListenMulticast(ctx, addr, connections.SharePort(), connections.TTL(1),
		connections.Loopback(b.Loopback), connections.Interfaces())
	if err != nil {
		return fmt.Errorf("chat: beacon listen: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ifaces := b.multicastInterfaces(ev)
	joined := 0
	for i := range ifaces {
		if err := conn.Join(&ifaces[i]); err != nil {
			ev.note(fmt.Sprintf("beacon: %s: join %s: %v", ifaces[i].Name, group, err))
			continue
		}
		joined++
	}
	if joined == 0 {
		// Still useful: on a single-instance machine with no multicast
		// route, the system's own choice keeps a local pair talking.
		if err := conn.Join(nil); err != nil {
			ev.note(fmt.Sprintf("beacon: no interface joined %s: %v", group, err))
		}
	}

	var wg sync.WaitGroup
	heard := make(chan Announcement, 64)

	// The reader. It is stopped by closing the socket from the sender
	// goroutine, which is how a blocking ReadFrom is cancelled in Go.
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(heard)
		buf := make([]byte, beaconMaxPacket+64)
		self := b.current().ID
		for {
			n, src, _, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			a, ok := parseBeacon(buf[:n], net.UDPAddrFromAddrPort(src))
			if !ok || a.ID == "" {
				continue
			}
			if self == "" {
				self = b.current().ID
			}
			if a.ID == self {
				continue // our own announcement, looped back
			}
			select {
			case heard <- a:
			default: // a flood must not grow a queue; drop and carry on
			}
		}
	}()

	b.announce(conn, addr, ifaces, false)
	tick := time.NewTicker(b.interval())
	defer tick.Stop()
	sweep := time.NewTicker(b.expiry() / 4)
	defer sweep.Stop()

	last := map[ServerID]time.Time{}
	for {
		select {
		case <-ctx.Done():
			b.announce(conn, addr, ifaces, true) // goodbye, best effort
			_ = conn.Close()
			wg.Wait()
			return nil

		case a, ok := <-heard:
			if !ok {
				return nil
			}
			if a.Bye {
				if _, known := last[a.ID]; known {
					delete(last, a.ID)
					ev.left(a.ID)
				}
				continue
			}
			last[a.ID] = a.Heard
			ev.appeared(a)

		case <-tick.C:
			b.announce(conn, addr, ifaces, false)

		case now := <-sweep.C:
			for id, t := range last {
				if now.Sub(t) > b.expiry() {
					delete(last, id)
					ev.left(id)
				}
			}
		}
	}
}

// announce writes one packet to the group on every joined interface. A
// multi-homed machine (a laptop on wifi with a docker bridge up) otherwise
// announces on whichever interface the routing table prefers, which is
// rarely the one the other people are on.
func (b *Beacon) announce(conn *connections.MulticastConn, addr netip.AddrPort, ifaces []net.Interface, bye bool) {
	a := b.current()
	if a.ID == "" {
		return
	}
	a.Version = ProtocolVersion
	a.Bye = bye
	pkt, err := encodeBeacon(a)
	if err != nil {
		return
	}
	if len(ifaces) == 0 {
		_, _ = conn.WriteTo(pkt, addr, 0) // the system's choice
		return
	}
	for i := range ifaces {
		_, _ = conn.WriteTo(pkt, addr, ifaces[i].Index)
	}
}

// multicastInterfaces is every interface worth announcing on: up,
// multicast-capable, and with an IPv4 address. COMMS_CHAT_LAN_IFACE pins one.
func (b *Beacon) multicastInterfaces(ev DiscoveryEvents) []net.Interface {
	all, err := net.Interfaces()
	if err != nil {
		ev.note("beacon: cannot list interfaces: " + err.Error())
		return nil
	}
	var out []net.Interface
	for _, ifi := range all {
		if b.Iface != "" && ifi.Name != b.Iface {
			continue
		}
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		if !hasIPv4(ifi) {
			continue
		}
		out = append(out, ifi)
	}
	if len(out) == 0 && b.Iface != "" {
		ev.note("beacon: " + chat.EnvIface + "=" + b.Iface + " matches no up multicast interface")
	}
	return out
}

func hasIPv4(ifi net.Interface) bool {
	addrs, err := ifi.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
			return true
		}
	}
	return false
}

// encodeBeacon is the wire form: the magic, then one compact JSON object.
func encodeBeacon(a Announcement) ([]byte, error) {
	body, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	pkt := append([]byte(BeaconMagic), body...)
	if len(pkt) > beaconMaxPacket {
		// Nothing in an announcement can grow without bound any more —
		// it is an id, a name and a port — so this is a programming
		// error rather than a packet to trim and send anyway.
		return nil, fmt.Errorf("chat: announcement too large (%d bytes)", len(pkt))
	}
	return pkt, nil
}

// parseBeacon decodes a packet. The server's address is taken from the
// packet source, never from the payload: an announcement can lie about
// what it is called, but it cannot point a client at a machine it does not
// occupy.
func parseBeacon(pkt []byte, src net.Addr) (Announcement, bool) {
	if len(pkt) > beaconMaxPacket+64 || len(pkt) < len(BeaconMagic) {
		return Announcement{}, false
	}
	if string(pkt[:len(BeaconMagic)]) != BeaconMagic {
		return Announcement{}, false
	}
	var a Announcement
	if err := json.Unmarshal(pkt[len(BeaconMagic):], &a); err != nil {
		return Announcement{}, false
	}
	if !a.valid() {
		return Announcement{}, false
	}
	a = a.clean()
	a.Heard = time.Now()
	if ua, ok := src.(*net.UDPAddr); ok && ua.IP != nil {
		a.Addr = net.JoinHostPort(ua.IP.String(), strconv.Itoa(a.Port))
	}
	if a.Addr == "" && !a.Bye {
		return Announcement{}, false
	}
	return a, true
}
