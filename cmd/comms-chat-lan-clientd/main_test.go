package main

import (
	"testing"

	"goframework.io/cliflags"
)

func TestTheCommandLineReads(t *testing.T) {
	build := func() (*cliflags.Command, error) {
		return &cliflags.Command{Name: Name, Flags: &Flags{}, Handler: func(*cliflags.Invocation) error { return nil }}, nil
	}
	invocation, err := cliflags.Parse(build, []string{"--server", "kestrel:47772", "--nick", "sam", "--no-discovery", "-v"})
	if err != nil {
		t.Fatal(err)
	}
	flags := flagsOf(invocation)
	if flags.Server != "kestrel:47772" || flags.Nick != "sam" || !flags.NoDiscovery || !flags.Verbose || flags.Ephemeral {
		t.Fatalf("read %+v", *flags)
	}
}
