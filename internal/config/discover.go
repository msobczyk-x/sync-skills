// Package config discovers custom Claude Code configuration directories.
package config

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// EnvVar is the environment variable Claude Code reads its config dir from.
const EnvVar = "CLAUDE_CONFIG_DIR"

var assignment = regexp.MustCompile(EnvVar + `=(?:"([^"]+)"|'([^']+)'|([^\s;'"&|)]+))`)

// DefaultRCFiles returns the shell startup files scanned when none are given.
func DefaultRCFiles(home string) []string {
	names := []string{".zshenv", ".zprofile", ".zshrc", ".bash_profile", ".bashrc", ".profile"}
	files := make([]string, 0, len(names))
	for _, n := range names {
		files = append(files, filepath.Join(home, n))
	}
	return files
}

// DefaultConfigDir is the config dir Claude Code uses without CLAUDE_CONFIG_DIR.
func DefaultConfigDir(home string) string {
	return filepath.Join(home, ".claude")
}

// ParseRC returns every CLAUDE_CONFIG_DIR value assigned in a shell file,
// expanded against home. Commented-out lines are ignored.
func ParseRC(r io.Reader, home string) ([]string, error) {
	var dirs []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, m := range assignment.FindAllStringSubmatch(line, -1) {
			raw := m[1] + m[2] + m[3]
			if p := ExpandPath(raw, home); p != "" {
				dirs = append(dirs, p)
			}
		}
	}
	return dirs, sc.Err()
}

// ExpandPath expands a leading ~ and $HOME / ${HOME} and cleans the result.
// It returns "" for values that are still relative or reference other variables.
func ExpandPath(p, home string) string {
	switch {
	case p == "~":
		p = home
	case strings.HasPrefix(p, "~/"):
		p = filepath.Join(home, p[2:])
	}
	p = strings.ReplaceAll(p, "${HOME}", home)
	p = strings.ReplaceAll(p, "$HOME", home)
	if strings.Contains(p, "$") || !filepath.IsAbs(p) {
		return ""
	}
	return filepath.Clean(p)
}

// Discover returns the existing custom config dirs found in rcFiles and in
// envValue (the current CLAUDE_CONFIG_DIR), deduplicated, in discovery order,
// excluding the default ~/.claude dir. Missing rc files are skipped.
func Discover(home string, rcFiles []string, envValue string) ([]string, error) {
	var candidates []string
	for _, f := range rcFiles {
		fh, err := os.Open(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		dirs, err := ParseRC(fh, home)
		fh.Close()
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, dirs...)
	}
	if p := ExpandPath(envValue, home); p != "" {
		candidates = append(candidates, p)
	}

	defaultDir := canonical(DefaultConfigDir(home))
	seen := map[string]bool{defaultDir: true}
	var out []string
	for _, c := range candidates {
		key := canonical(c)
		if seen[key] {
			continue
		}
		seen[key] = true
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			out = append(out, c)
		}
	}
	return out, nil
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}
