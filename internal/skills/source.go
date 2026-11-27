// Package skills plans and applies skill symlinks between agent config dirs.
package skills

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Manifest is the file that marks a directory as a skill.
const Manifest = "SKILL.md"

// Reserved entries in a skills dir are managed by Claude Code itself and are
// never read as sources, linked, backed up or pruned.
var Reserved = []string{"synced"}

// Skill is one skill available from a source dir.
type Skill struct {
	Name   string // directory name, used as the link name in targets
	Path   string // fully resolved real path of the skill directory
	Source string // source root it was found in
}

// Conflict records two sources offering different skills under one name.
type Conflict struct {
	Name    string
	Kept    Skill
	Ignored Skill
}

// Set is the result of collecting skills from all sources.
type Set struct {
	Skills    map[string]Skill
	Conflicts []Conflict
	// Roots holds the resolved source roots, used to tell links this tool
	// manages apart from links the user created by hand.
	Roots []string
}

// Names returns the skill names in sorted order.
func (s Set) Names() []string {
	names := make([]string, 0, len(s.Skills))
	for n := range s.Skills {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Owns reports whether path lies inside one of the source roots.
func (s Set) Owns(path string) bool {
	return slices.ContainsFunc(s.Roots, func(root string) bool { return within(path, root) })
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// IsIgnored reports whether a dir entry name is skipped on both sides.
func IsIgnored(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains(Reserved, name)
}

// Collect gathers skills from the source dirs in priority order: when two
// sources offer the same name, the earlier one wins. Missing sources are
// skipped. Entries resolving to the same real directory are not conflicts.
func Collect(sources []string) (Set, error) {
	set := Set{Skills: map[string]Skill{}}
	for _, src := range sources {
		root, err := filepath.EvalSymlinks(src)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Set{}, err
		}
		set.Roots = append(set.Roots, root)

		entries, err := os.ReadDir(root)
		if err != nil {
			return Set{}, err
		}
		for _, e := range entries {
			if IsIgnored(e.Name()) {
				continue
			}
			real, ok := resolveSkill(filepath.Join(root, e.Name()))
			if !ok {
				continue
			}
			sk := Skill{Name: e.Name(), Path: real, Source: src}
			if prev, dup := set.Skills[sk.Name]; dup {
				if prev.Path != sk.Path {
					set.Conflicts = append(set.Conflicts, Conflict{Name: sk.Name, Kept: prev, Ignored: sk})
				}
				continue
			}
			set.Skills[sk.Name] = sk
		}
	}
	return set, nil
}

// resolveSkill returns the real path of entry when it is (or links to) a
// directory holding a SKILL.md file.
func resolveSkill(entry string) (string, bool) {
	real, err := filepath.EvalSymlinks(entry)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", false
	}
	m, err := os.Stat(filepath.Join(real, Manifest))
	if err != nil || !m.Mode().IsRegular() {
		return "", false
	}
	return real, true
}
