package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Kind is what a single action does to one entry of a target skills dir.
type Kind int

const (
	Unchanged   Kind = iota // already links to the right skill
	Add                     // missing: create the link
	Relink                  // a symlink to somewhere else: point it at the skill
	ReplaceCopy             // a real directory (old copy): back it up, then link
	Prune                   // a managed link whose skill is gone: remove it
	Skip                    // something unexpected is in the way: leave it alone
)

func (k Kind) String() string {
	switch k {
	case Unchanged:
		return "unchanged"
	case Add:
		return "added"
	case Relink:
		return "relinked"
	case ReplaceCopy:
		return "replaced"
	case Prune:
		return "pruned"
	case Skip:
		return "skipped"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// Action is one planned change inside a target skills dir.
type Action struct {
	Kind   Kind
	Name   string
	Dest   string // entry in the target skills dir
	Target string // real skill path to link to (Add, Relink, ReplaceCopy)
	Old    string // previous link destination (Relink, Prune)
	Reason string // why the entry is skipped (Skip)
}

// PlanOptions tunes Plan.
type PlanOptions struct {
	Prune bool
}

// ErrSelfTarget means the target skills dir is one of the sources.
var ErrSelfTarget = errors.New("target skills dir is a source dir")

// Plan compares a target skills dir against the collected set and returns
// the actions needed to bring it in sync. It does not modify anything.
// A missing skills dir is treated as empty.
func Plan(skillsDir string, set Set, opt PlanOptions) ([]Action, error) {
	if real, err := filepath.EvalSymlinks(skillsDir); err == nil {
		for _, root := range set.Roots {
			if real == root {
				return nil, fmt.Errorf("%w: %s", ErrSelfTarget, skillsDir)
			}
		}
	}

	var actions []Action
	for _, name := range set.Names() {
		sk := set.Skills[name]
		a, err := planOne(filepath.Join(skillsDir, name), sk)
		if err != nil {
			return nil, err
		}
		actions = append(actions, a)
	}

	if !opt.Prune {
		return actions, nil
	}
	entries, err := os.ReadDir(skillsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return actions, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if IsIgnored(name) || e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		if _, managed := set.Skills[name]; managed {
			continue
		}
		dest := filepath.Join(skillsDir, name)
		old, err := os.Readlink(dest)
		if err != nil {
			return nil, err
		}
		abs := old
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(skillsDir, abs)
		}
		_, statErr := os.Stat(dest)
		dangling := statErr != nil
		if dangling || set.Owns(filepath.Clean(abs)) || ownsResolved(set, dest) {
			actions = append(actions, Action{Kind: Prune, Name: name, Dest: dest, Old: old})
		}
	}
	return actions, nil
}

func ownsResolved(set Set, dest string) bool {
	real, err := filepath.EvalSymlinks(dest)
	return err == nil && set.Owns(real)
}

func planOne(dest string, sk Skill) (Action, error) {
	a := Action{Name: sk.Name, Dest: dest, Target: sk.Path}
	info, err := os.Lstat(dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		a.Kind = Add
		return a, nil
	case err != nil:
		return Action{}, err
	}

	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		old, err := os.Readlink(dest)
		if err != nil {
			return Action{}, err
		}
		a.Old = old
		if real, err := filepath.EvalSymlinks(dest); err == nil && real == sk.Path && old == sk.Path {
			a.Kind = Unchanged
		} else {
			a.Kind = Relink
		}
	case info.IsDir():
		a.Kind = ReplaceCopy
	default:
		a.Kind = Skip
		a.Reason = "not a directory or symlink"
	}
	return a, nil
}
