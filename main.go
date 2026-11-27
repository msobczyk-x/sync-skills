// Command sync-skills links the skills installed for the default Claude Code
// config (and other agents) into every custom CLAUDE_CONFIG_DIR.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/msobczyk-x/sync-skills/internal/config"
	"github.com/msobczyk-x/sync-skills/internal/skills"
)

var version = "dev"

const usage = `sync-skills links the skills of your default agent configs into custom
Claude Code config dirs (the ones set with CLAUDE_CONFIG_DIR).

Usage:
  sync-skills [flags]

Targets are found in CLAUDE_CONFIG_DIR assignments in your shell startup files
(~/.zshrc, ~/.zprofile, ~/.bashrc, ...) and in the current environment.

Sources, first wins on a name clash:
  ~/.claude/skills  ~/.agents/skills  ~/.codex/skills
  ~/.config/opencode/skills  ~/.gemini/skills  ~/.cursor/skills

Flags:
`

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

type options struct {
	dryRun, quiet, verbose, noPrune, showVersion bool
	targets, sources, rcFiles                    listFlag
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var o options
	fl := flag.NewFlagSet("sync-skills", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() {
		fmt.Fprint(stderr, usage)
		fl.PrintDefaults()
	}
	for _, name := range []string{"n", "dry-run"} {
		fl.BoolVar(&o.dryRun, name, false, "show what would change without touching anything")
	}
	for _, name := range []string{"q", "quiet"} {
		fl.BoolVar(&o.quiet, name, false, "print only summaries, warnings and errors")
	}
	for _, name := range []string{"v", "verbose"} {
		fl.BoolVar(&o.verbose, name, false, "also list unchanged skills")
	}
	fl.BoolVar(&o.noPrune, "no-prune", false, "keep links whose skill was removed from all sources")
	fl.BoolVar(&o.showVersion, "version", false, "print version and exit")
	fl.Var(&o.targets, "target", "config dir to sync into (repeatable; replaces discovery)")
	fl.Var(&o.sources, "source", "skills dir to sync from (repeatable; replaces the defaults)")
	fl.Var(&o.rcFiles, "rc", "shell file to scan for CLAUDE_CONFIG_DIR (repeatable; replaces the defaults)")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fl.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %s\n", strings.Join(fl.Args(), " "))
		return 2
	}
	if o.showVersion {
		fmt.Fprintln(stdout, buildVersion())
		return 0
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	p := printer{out: stdout, err: stderr, home: home, quiet: o.quiet, verbose: o.verbose}

	targets, err := resolveTargets(o, home)
	if err != nil {
		p.errorf("%v", err)
		return 2
	}
	if len(targets) == 0 {
		p.errorf("no custom config dirs found; set CLAUDE_CONFIG_DIR in a shell startup file or pass --target")
		return 1
	}

	sources := []string(o.sources)
	if len(sources) == 0 {
		sources = defaultSources(home)
	}
	set, err := skills.Collect(sources)
	if err != nil {
		p.errorf("reading sources: %v", err)
		return 2
	}
	if len(set.Roots) == 0 {
		p.errorf("none of the source dirs exist: %s", p.paths(sources))
		return 1
	}
	for _, c := range set.Conflicts {
		p.warnf("%s: using %s, ignoring %s", c.Name, p.short(c.Kept.Path), p.short(c.Ignored.Path))
	}
	if o.dryRun {
		p.infof("dry run: nothing will be changed")
	}

	failed := false
	for _, cfg := range targets {
		if !syncTarget(cfg, set, o, p) {
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

func syncTarget(cfg string, set skills.Set, o options, p printer) bool {
	p.header(cfg)
	if !o.dryRun {
		unlock, err := skills.Lock(cfg)
		if err != nil {
			p.errorf("  %v", err)
			return false
		}
		defer unlock()
	}

	actions, err := skills.Plan(filepath.Join(cfg, "skills"), set, skills.PlanOptions{Prune: !o.noPrune})
	if err != nil {
		p.errorf("  %v", err)
		return false
	}
	results := skills.Apply(cfg, actions, skills.ApplyOptions{DryRun: o.dryRun})

	counts := map[skills.Kind]int{}
	ok := true
	backupDir := ""
	for _, r := range results {
		if r.Backup != "" {
			backupDir = filepath.Dir(r.Backup)
		}
		if r.Err != nil {
			ok = false
			p.errorf("  ! %s: %s failed: %v", r.Name, r.Kind, r.Err)
			continue
		}
		counts[r.Kind]++
		p.result(r)
	}
	p.summary(counts, len(results)-sum(counts), backupDir)
	return ok
}

func sum(m map[skills.Kind]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func resolveTargets(o options, home string) ([]string, error) {
	if len(o.targets) > 0 {
		var out []string
		for _, t := range o.targets {
			p := config.ExpandPath(t, home)
			if p == "" {
				abs, err := filepath.Abs(t)
				if err != nil {
					return nil, err
				}
				p = abs
			}
			info, err := os.Stat(p)
			if err != nil {
				return nil, fmt.Errorf("target %s: %w", t, err)
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("target %s: not a directory", t)
			}
			out = append(out, p)
		}
		return out, nil
	}
	rc := []string(o.rcFiles)
	if len(rc) == 0 {
		rc = config.DefaultRCFiles(home)
	}
	return config.Discover(home, rc, os.Getenv(config.EnvVar))
}

func defaultSources(home string) []string {
	return []string{
		filepath.Join(config.DefaultConfigDir(home), "skills"),
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".codex", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
		filepath.Join(home, ".gemini", "skills"),
		filepath.Join(home, ".cursor", "skills"),
	}
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}
