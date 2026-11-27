package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	src := filepath.Join(home, ".agents", "skills", "demo")
	must(t, os.MkdirAll(src, 0o755))
	must(t, os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("x"), 0o644))
	cfg := filepath.Join(home, ".claude-work")
	must(t, os.MkdirAll(cfg, 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".zshrc"),
		[]byte("alias claude-work='CLAUDE_CONFIG_DIR=~/.claude-work claude'\n"), 0o644))

	var out, errOut bytes.Buffer
	if code := run([]string{"-n"}, &out, &errOut); code != 0 {
		t.Fatalf("dry run exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "+ demo") {
		t.Errorf("dry run output missing add:\n%s", out.String())
	}
	if _, err := os.Lstat(filepath.Join(cfg, "skills", "demo")); err == nil {
		t.Fatal("dry run created a link")
	}

	out.Reset()
	if code := run(nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(cfg, "skills", "demo", "SKILL.md")); err != nil {
		t.Fatalf("link not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg, ".sync-skills.lock")); !os.IsNotExist(err) {
		t.Error("lock not released")
	}

	out.Reset()
	if code := run([]string{"-q"}, &out, &errOut); code != 0 {
		t.Fatalf("second run exit %d", code)
	}
	if !strings.Contains(out.String(), "=1 unchanged") {
		t.Errorf("second run not idempotent:\n%s", out.String())
	}
}

func TestRunNoTargets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "no custom config dirs found") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
