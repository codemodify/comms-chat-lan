package main

import (
	"testing"

	"goframework.io/cliflags"
)

func TestTheCommandLineReads(t *testing.T) {
	build := func() (*cliflags.Command, error) {
		return &cliflags.Command{Name: Name, Flags: &Flags{}, Handler: func(*cliflags.Invocation) error { return nil }}, nil
	}
	invocation, err := cliflags.Parse(build, []string{"--port", "47800", "--name", "the office", "--ephemeral"})
	if err != nil {
		t.Fatal(err)
	}
	flags := flagsOf(invocation)
	if flags.Port != 47800 || flags.Name != "the office" || !flags.Ephemeral || flags.NoDiscovery {
		t.Fatalf("read %+v", *flags)
	}
}
