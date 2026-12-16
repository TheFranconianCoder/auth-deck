package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("version failed: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "auth-deck") {
		t.Fatalf("version output = %q, want auth-deck", got)
	}
}

func TestLegacyVersionFlag(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(normalizeFlags([]string{"-version"}))
	if err := root.Execute(); err != nil {
		t.Fatalf("legacy -version failed: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "auth-deck") {
		t.Fatalf("version output = %q, want auth-deck", got)
	}
}

func TestCommandTree(t *testing.T) {
	root := newRootCmd()
	names := map[string]bool{}
	for _, cmd := range root.Commands() {
		names[cmd.Name()] = true
	}
	if !names["version"] {
		t.Fatalf("version command missing: %v", names)
	}
	if names["completion"] {
		t.Fatalf("default completion command must be disabled")
	}
}

func TestUnknownCommand(t *testing.T) {
	root := newRootCmd()
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"does-not-exist"})
	if err := root.Execute(); err == nil {
		t.Fatal("unknown command should fail")
	}
}

func TestHelpListsCommands(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatalf("help failed: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "version") || !strings.Contains(got, "--config") {
		t.Fatalf("help output = %q", got)
	}
}

func TestNormalizeFlags(t *testing.T) {
	got := normalizeFlags([]string{"-config", "x.yaml", "--version", "-h", "--", "-config"})
	want := []string{"--config", "x.yaml", "--version", "-h", "--", "-config"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("normalizeFlags = %v, want %v", got, want)
	}
}
