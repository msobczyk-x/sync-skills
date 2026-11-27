package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseRC(t *testing.T) {
	home := "/home/u"
	rc := `
# alias claude-old='CLAUDE_CONFIG_DIR=~/.claude-old claude'
alias claude-work='CLAUDE_CONFIG_DIR=~/.claude-work claude'
alias claude-alt="CLAUDE_CONFIG_DIR=$HOME/configs/.claude-alt claude"
export CLAUDE_CONFIG_DIR="${HOME}/quoted dir"
CLAUDE_CONFIG_DIR='/opt/claude' claude
CLAUDE_CONFIG_DIR=relative/path claude
CLAUDE_CONFIG_DIR=$OTHER/x claude
`
	got, err := ParseRC(strings.NewReader(rc), home)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/home/u/.claude-work",
		"/home/u/configs/.claude-alt",
		"/home/u/quoted dir",
		"/opt/claude",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ParseRC:\n got  %q\n want %q", got, want)
	}
}

func TestExpandPath(t *testing.T) {
	tests := []struct{ in, want string }{
		{"~", "/h"},
		{"~/a/../b", "/h/b"},
		{"$HOME/x", "/h/x"},
		{"${HOME}/x/", "/h/x"},
		{"/abs", "/abs"},
		{"rel", ""},
		{"~other/x", ""},
		{"$XDG/x", ""},
	}
	for _, tt := range tests {
		if got := ExpandPath(tt.in, "/h"); got != tt.want {
			t.Errorf("ExpandPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDiscover(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{".claude", ".claude-work", ".claude-alt"} {
		if err := os.Mkdir(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	zshrc := filepath.Join(home, ".zshrc")
	write(t, zshrc, `alias a='CLAUDE_CONFIG_DIR=~/.claude-work claude'
alias b='CLAUDE_CONFIG_DIR=~/.claude-work/ claude'
alias c='CLAUDE_CONFIG_DIR=~/.claude claude'
alias d='CLAUDE_CONFIG_DIR=~/.claude-missing claude'
`)
	bashrc := filepath.Join(home, ".bashrc")
	write(t, bashrc, `export CLAUDE_CONFIG_DIR="$HOME/.claude-alt"`)

	got, err := Discover(home, []string{zshrc, bashrc, filepath.Join(home, ".nope")}, "~/.claude-work")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(home, ".claude-work"), filepath.Join(home, ".claude-alt")}
	if !slices.Equal(got, want) {
		t.Errorf("Discover:\n got  %q\n want %q", got, want)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
