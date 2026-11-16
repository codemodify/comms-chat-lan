package chat

import "testing"

func TestAServerAddressIsCheckedAndGetsItsPort(t *testing.T) {
	for typed, want := range map[string]string{
		"kestrel":            "kestrel:47772",
		" 192.168.1.20 ":     "192.168.1.20:47772",
		"192.168.1.20:5000":  "192.168.1.20:5000",
		"chat.example.lan:1": "chat.example.lan:1",
		"fe80::1":            "[fe80::1]:47772",
		"[fe80::1]":          "[fe80::1]:47772",
		"[fe80::1]:47773":    "[fe80::1]:47773",
	} {
		if got, err := ServerAddress(typed); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", typed, got, err, want)
		}
	}
	for _, typed := range []string{"", "  ", "http://kestrel", "kestrel/chat", "kes trel", "kestrel:", "kestrel:0", "kestrel:65536",
		"kestrel:port", ":47772", "-kestrel", "sam@kestrel", "kes!trel"} {
		if got, err := ServerAddress(typed); err == nil {
			t.Errorf("%q taken as %q", typed, got)
		}
	}
}
