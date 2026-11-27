package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fixture builds a fake home:
//
//	.agents/skills/{alpha,beta,gamma}   real skills
//	.agents/skills/no-manifest          dir without SKILL.md
//	.claude/skills/{alpha,beta}         links into .agents
//	.claude/skills/local                real skill only in .claude
//	.claude/skills/synced               reserved, must be ignored
//	.codex/skills/beta                  different skill, same name (conflict)
//	.claude-work/                       target config
type fixture struct {
	home, agents, claude, codex, cfg, skillsDir string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	home := t.TempDir()
	if r, err := filepath.EvalSymlinks(home); err == nil {
		home = r // macOS: /var -> /private/var
	}
	f := fixture{
		home:   home,
		agents: filepath.Join(home, ".agents", "skills"),
		claude: filepath.Join(home, ".claude", "skills"),
		codex:  filepath.Join(home, ".codex", "skills"),
		cfg:    filepath.Join(home, ".claude-work"),
	}
	f.skillsDir = filepath.Join(f.cfg, "skills")
	for _, n := range []string{"alpha", "beta", "gamma"} {
		mkSkill(t, filepath.Join(f.agents, n))
	}
	mkdir(t, filepath.Join(f.agents, "no-manifest"))
	mkdir(t, f.claude)
	for _, n := range []string{"alpha", "beta"} {
		symlink(t, filepath.Join("..", "..", ".agents", "skills", n), filepath.Join(f.claude, n))
	}
	mkSkill(t, filepath.Join(f.claude, "local"))
	mkSkill(t, filepath.Join(f.claude, "synced"))
	mkSkill(t, filepath.Join(f.codex, "beta"))
	mkdir(t, f.cfg)
	return f
}

func (f fixture) sources() []string {
	return []string{f.claude, f.agents, f.codex, filepath.Join(f.home, ".missing", "skills")}
}

func (f fixture) collect(t *testing.T) Set {
	t.Helper()
	set, err := Collect(f.sources())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestCollect(t *testing.T) {
	f := newFixture(t)
	set := f.collect(t)

	if got, want := set.Names(), []string{"alpha", "beta", "gamma", "local"}; !slices.Equal(got, want) {
		t.Fatalf("names = %q, want %q", got, want)
	}
	if got, want := set.Skills["alpha"].Path, filepath.Join(f.agents, "alpha"); got != want {
		t.Errorf("alpha resolves to %s, want %s", got, want)
	}
	if len(set.Conflicts) != 1 || set.Conflicts[0].Name != "beta" ||
		set.Conflicts[0].Ignored.Path != filepath.Join(f.codex, "beta") {
		t.Errorf("conflicts = %+v, want one for beta ignoring codex", set.Conflicts)
	}
	if len(set.Roots) != 3 {
		t.Errorf("roots = %q, want 3 existing roots", set.Roots)
	}
}

func TestPlan(t *testing.T) {
	f := newFixture(t)
	set := f.collect(t)

	mkdir(t, f.skillsDir)
	// alpha: already correct
	symlink(t, filepath.Join(f.agents, "alpha"), filepath.Join(f.skillsDir, "alpha"))
	// beta: old stale copy
	mkSkill(t, filepath.Join(f.skillsDir, "beta"))
	// gamma: link through the ~/.claude chain -> normalize
	symlink(t, filepath.Join(f.claude, "alpha"), filepath.Join(f.skillsDir, "gamma"))
	// local: a plain file is in the way
	write(t, filepath.Join(f.skillsDir, "local"), "x")
	// removed: managed link whose skill is gone
	symlink(t, filepath.Join(f.agents, "removed"), filepath.Join(f.skillsDir, "removed"))
	// managed-alive: points into a source root at a non-skill dir
	symlink(t, filepath.Join(f.agents, "no-manifest"), filepath.Join(f.skillsDir, "managed-alive"))
	// custom: user's own real skill and own external link stay
	mkSkill(t, filepath.Join(f.skillsDir, "custom"))
	ext := filepath.Join(f.home, "elsewhere", "ext")
	mkSkill(t, ext)
	symlink(t, ext, filepath.Join(f.skillsDir, "ext"))
	// reserved and dot entries stay
	mkdir(t, filepath.Join(f.skillsDir, "synced"))
	symlink(t, "/nonexistent", filepath.Join(f.skillsDir, ".hidden"))

	actions, err := Plan(f.skillsDir, set, PlanOptions{Prune: true})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Kind{}
	for _, a := range actions {
		got[a.Name] = a.Kind
	}
	want := map[string]Kind{
		"alpha":         Unchanged,
		"beta":          ReplaceCopy,
		"gamma":         Relink,
		"local":         Skip,
		"removed":       Prune,
		"managed-alive": Prune,
	}
	if len(got) != len(want) {
		t.Errorf("got %d actions %v, want %v", len(got), got, want)
	}
	for n, k := range want {
		if got[n] != k {
			t.Errorf("%s: got %v, want %v", n, got[n], k)
		}
	}

	noPrune, err := Plan(f.skillsDir, set, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range noPrune {
		if a.Kind == Prune {
			t.Errorf("prune disabled but got prune for %s", a.Name)
		}
	}
}

func TestPlanMissingDirAddsAll(t *testing.T) {
	f := newFixture(t)
	actions, err := Plan(f.skillsDir, f.collect(t), PlanOptions{Prune: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 4 {
		t.Fatalf("got %d actions, want 4", len(actions))
	}
	for _, a := range actions {
		if a.Kind != Add {
			t.Errorf("%s: got %v, want add", a.Name, a.Kind)
		}
	}
}

func TestPlanRefusesSourceAsTarget(t *testing.T) {
	f := newFixture(t)
	symlink(t, f.claude, f.skillsDir)
	if _, err := Plan(f.skillsDir, f.collect(t), PlanOptions{Prune: true}); err == nil {
		t.Fatal("expected error when target skills dir is a source")
	}
}

func TestApply(t *testing.T) {
	f := newFixture(t)
	set := f.collect(t)
	mkSkill(t, filepath.Join(f.skillsDir, "beta"))
	write(t, filepath.Join(f.skillsDir, "beta", "notes.txt"), "keep me")
	symlink(t, filepath.Join(f.agents, "removed"), filepath.Join(f.skillsDir, "removed"))

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	actions, err := Plan(f.skillsDir, set, PlanOptions{Prune: true})
	if err != nil {
		t.Fatal(err)
	}

	// Dry run changes nothing.
	for _, r := range Apply(f.cfg, actions, ApplyOptions{DryRun: true, Now: now}) {
		if r.Err != nil {
			t.Fatalf("dry run %s: %v", r.Name, r.Err)
		}
	}
	if info, err := os.Lstat(filepath.Join(f.skillsDir, "beta")); err != nil || !info.IsDir() {
		t.Fatal("dry run modified beta")
	}
	if _, err := os.Lstat(filepath.Join(f.skillsDir, "alpha")); err == nil {
		t.Fatal("dry run created alpha")
	}

	for _, r := range Apply(f.cfg, actions, ApplyOptions{Now: now}) {
		if r.Err != nil {
			t.Fatalf("%s %v: %v", r.Name, r.Kind, r.Err)
		}
	}

	for _, n := range set.Names() {
		dest := filepath.Join(f.skillsDir, n)
		target, err := os.Readlink(dest)
		if err != nil {
			t.Fatalf("%s is not a link: %v", n, err)
		}
		if target != set.Skills[n].Path {
			t.Errorf("%s -> %s, want %s", n, target, set.Skills[n].Path)
		}
	}
	backup := filepath.Join(f.cfg, BackupDirName, "2026-01-02T03-04-05", "beta", "notes.txt")
	if b, err := os.ReadFile(backup); err != nil || string(b) != "keep me" {
		t.Errorf("backup missing or wrong: %v %q", err, b)
	}
	if _, err := os.Lstat(filepath.Join(f.skillsDir, "removed")); err == nil {
		t.Error("removed link not pruned")
	}
	entries, _ := os.ReadDir(f.skillsDir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".sync-tmp-") {
			t.Errorf("leftover temp entry %s", e.Name())
		}
	}

	// Second run is a no-op.
	again, err := Plan(f.skillsDir, set, PlanOptions{Prune: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range again {
		if a.Kind != Unchanged {
			t.Errorf("second run: %s is %v, want unchanged", a.Name, a.Kind)
		}
	}
}

func TestLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(dir); err == nil {
		t.Fatal("second lock succeeded while first is held")
	}
	unlock()

	// A lock from a dead process is taken over.
	write(t, filepath.Join(dir, LockName), "999999999\n")
	unlock, err = Lock(dir)
	if err != nil {
		t.Fatalf("stale lock not taken over: %v", err)
	}
	unlock()
	if _, err := os.Stat(filepath.Join(dir, LockName)); !os.IsNotExist(err) {
		t.Error("lock file left behind")
	}
}

func mkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mkSkill(t *testing.T, dir string) {
	t.Helper()
	mkdir(t, dir)
	write(t, filepath.Join(dir, Manifest), "---\nname: "+filepath.Base(dir)+"\n---\n")
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	mkdir(t, filepath.Dir(link))
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
