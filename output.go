package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/msobczyk-x/sync-skills/internal/skills"
)

type printer struct {
	out, err       io.Writer
	home           string
	quiet, verbose bool
}

// short replaces the home dir prefix with ~ for readable output.
func (p printer) short(path string) string {
	if rest, ok := strings.CutPrefix(path, p.home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return path
}

func (p printer) paths(list []string) string {
	s := make([]string, len(list))
	for i, v := range list {
		s[i] = p.short(v)
	}
	return strings.Join(s, ", ")
}

func (p printer) infof(format string, a ...any) {
	if !p.quiet {
		fmt.Fprintf(p.out, format+"\n", a...)
	}
}

func (p printer) warnf(format string, a ...any) {
	fmt.Fprintf(p.err, "warning: "+format+"\n", a...)
}

func (p printer) errorf(format string, a ...any) {
	fmt.Fprintf(p.err, "error: "+format+"\n", a...)
}

func (p printer) header(cfg string) {
	fmt.Fprintf(p.out, "%s\n", p.short(cfg))
}

func (p printer) result(r skills.Result) {
	switch r.Kind {
	case skills.Unchanged:
		if p.verbose {
			p.infof("  = %s", r.Name)
		}
	case skills.Add:
		p.infof("  + %s", r.Name)
	case skills.Relink:
		p.infof("  ~ %s (was -> %s)", r.Name, p.short(r.Old))
	case skills.ReplaceCopy:
		p.infof("  ⇄ %s (old copy backed up)", r.Name)
	case skills.Prune:
		p.infof("  - %s (-> %s)", r.Name, p.short(r.Old))
	case skills.Skip:
		p.warnf("%s: left alone, %s", p.short(r.Dest), r.Reason)
	}
}

func (p printer) summary(c map[skills.Kind]int, failed int, backupDir string) {
	line := fmt.Sprintf("  +%d added  ~%d relinked  ⇄%d replaced  -%d pruned  =%d unchanged",
		c[skills.Add], c[skills.Relink], c[skills.ReplaceCopy], c[skills.Prune], c[skills.Unchanged])
	if n := c[skills.Skip]; n > 0 {
		line += fmt.Sprintf("  !%d skipped", n)
	}
	if failed > 0 {
		line += fmt.Sprintf("  ✗%d failed", failed)
	}
	fmt.Fprintln(p.out, line)
	if c[skills.ReplaceCopy] > 0 {
		fmt.Fprintf(p.out, "  backups: %s\n", p.short(backupDir))
	}
}
