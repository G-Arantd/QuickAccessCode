package main

import (
	"testing"
)

func TestParseFlagsKeepOpenAliases(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-k"}, true},
		{[]string{"--keep"}, true},
		{[]string{"-keep"}, true},
		{[]string{"--keep-open"}, true},
		{[]string{"-keep-open"}, true},
	}

	for _, c := range cases {
		opts, err := parseFlags(c.args)
		if err != nil {
			t.Fatalf("parseFlags(%v) returned unexpected error: %v", c.args, err)
		}
		if opts.KeepOpen != c.want {
			t.Errorf("parseFlags(%v).KeepOpen = %v, expected %v", c.args, opts.KeepOpen, c.want)
		}
	}

	if _, err := parseFlags([]string{"--unknown"}); err == nil {
		t.Fatal("unknown flag should return an error")
	}
}

func TestIsShellNameOnlyMatchesShells(t *testing.T) {
	for _, sh := range []string{"bash", "zsh", "fish", "sh", "-bash", "-zsh"} {
		if !isShellName(sh) {
			t.Errorf("expected %q to be recognized as a shell", sh)
		}
	}
	for _, nonShell := range []string{"", "kitty", "alacritty", "konsole", "go", "systemd", "codium"} {
		if isShellName(nonShell) {
			t.Errorf("%q is not a shell and must not receive SIGHUP when closing console", nonShell)
		}
	}
}
