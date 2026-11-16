package chat

import (
	"errors"
	"net"
	"strconv"
	"strings"
)

// The server is found by its address alone, typed by the person (Settings
// › Me) or given with --server or COMMS_CHAT_LAN_SERVER: comms-chat-lan
// speaks TCP only, with no discovery (the owner, 2026-11-16).

// DefaultServerPort is the port a server address without one gets: the
// one comms-chat-lan-server listens on unless told otherwise.
const DefaultServerPort = 47772

// ServerNotSet is DaemonStatus.Server while no server is set.
const ServerNotSet = "not set"

// NoServerNote is the link's note while no server is set.
const NoServerNote = "no server set: type its address in Settings › Me"

// ServerAddress checks a typed server address and puts it in its dialled
// form, "host:port": "kestrel" is "kestrel:47772", "192.168.1.20:5000"
// stays, "[fe80::1]:47772" and "fe80::1" are an IPv6 address's. An empty
// address, a scheme, a path, spaces or a port outside 1..65535 are
// refused, with a sentence saying why.
func ServerAddress(typed string) (string, error) {
	s := strings.TrimSpace(typed)
	switch {
	case s == "":
		return "", errors.New("type the server's address: host or host:port")
	case strings.Contains(s, "://") || strings.ContainsAny(s, "/ \t@?#"):
		return "", errors.New("only host or host:port, like 192.168.1.20:47772 or kestrel")
	}
	host, port := s, ""
	if h, p, err := net.SplitHostPort(s); err == nil {
		if p == "" {
			return "", errors.New("the port after the colon is missing")
		}
		host, port = h, p
	} else if strings.Count(s, ":") == 1 {
		return "", errors.New("the port after the colon is missing")
	} else if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		host = s[1 : len(s)-1]
	}
	if port == "" {
		port = strconv.Itoa(DefaultServerPort)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", errors.New("the port is a number from 1 to 65535")
	}
	if host == "" {
		return "", errors.New("the host before the port is missing")
	}
	if net.ParseIP(host) == nil && !hostName(host) {
		return "", errors.New("that is not a host name or an IP address")
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

// hostName is a DNS name's shape: labels of letters, digits and hyphens.
func hostName(h string) bool {
	if len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(h, "."), ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

// ServerResult is what setting the server came to (chatapi SetServer):
// connected there, or why not.
type ServerResult struct {
	// Server is the address set, in its dialled form.
	Server string `json:"server"`
	// Connected says the link is up there.
	Connected bool `json:"connected"`
	// Problem is why not, in a sentence: "can't reach …", "… key changed".
	Problem string `json:"problem,omitempty"`
	// KeyChange says the server answered with a key other than the one
	// pinned for it, or another server answered in place of the one this
	// machine was with: Status' KeyChange holds it, for the person to
	// compare and accept.
	KeyChange bool `json:"keyChange,omitempty"`
}

// LinkProblem is a failed attempt as the front ends say it: the key's
// refusal, or that the server cannot be reached and why.
func LinkProblem(addr, err string, keyHeld bool) string {
	if keyHeld {
		return "the server at " + addr + " presented another key than the one this machine knows: compare the keys before accepting"
	}
	return "can't reach " + addr + ": " + err
}
