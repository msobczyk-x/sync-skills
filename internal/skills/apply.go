package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// BackupDirName is created next to the skills dir to hold replaced copies,
// outside skills/ so Claude Code does not load them.
const BackupDirName = "skills-backup"

// LockName is the lock file created in the config dir while syncing.
const LockName = ".sync-skills.lock"

// ApplyOptions tunes Apply.
type ApplyOptions struct {
	DryRun bool
	Now    time.Time // names the backup folder; zero means time.Now()
}

// Result is the outcome of one action.
type Result struct {
	Action
	Backup string // where a replaced copy was moved (ReplaceCopy)
	Err    error
}

// Apply runs the planned actions against configDir/skills. Every action is
// attempted; failures are reported per action in the results.
func Apply(configDir string, actions []Action, opt ApplyOptions) []Result {
	skillsDir := filepath.Join(configDir, "skills")
	now := opt.Now
	if now.IsZero() {
		now = time.Now()
	}
	backupDir := filepath.Join(configDir, BackupDirName, now.Format("2006-01-02T15-04-05"))

	results := make([]Result, 0, len(actions))
	for _, a := range actions {
		r := Result{Action: a}
		if a.Kind == ReplaceCopy {
			r.Backup = filepath.Join(backupDir, a.Name)
		}
		if !opt.DryRun {
			r.Err = applyOne(skillsDir, r)
		}
		results = append(results, r)
	}
	return results
}

func applyOne(skillsDir string, r Result) error {
	switch r.Kind {
	case Unchanged, Skip:
		return nil
	case Add, Relink:
		if err := os.MkdirAll(skillsDir, 0o755); err != nil {
			return err
		}
		return swapLink(r.Dest, r.Target, nil)
	case ReplaceCopy:
		return swapLink(r.Dest, r.Target, func() (func(), error) {
			if err := os.MkdirAll(filepath.Dir(r.Backup), 0o755); err != nil {
				return nil, err
			}
			if err := os.Rename(r.Dest, r.Backup); err != nil {
				return nil, err
			}
			return func() { _ = os.Rename(r.Backup, r.Dest) }, nil
		})
	case Prune:
		info, err := os.Lstat(r.Dest)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return fmt.Errorf("refusing to prune %s: no longer a symlink", r.Dest)
		}
		return os.Remove(r.Dest)
	}
	return fmt.Errorf("unknown action %v", r.Kind)
}

// swapLink points dest at target. The link is created under a temporary name
// first and renamed into place, so dest is never missing when it was a link.
// moveAside, when set, moves a directory out of the way just before the rename
// and returns a func that puts it back if the rename fails.
func swapLink(dest, target string, moveAside func() (undo func(), err error)) error {
	tmp := filepath.Join(filepath.Dir(dest), "."+filepath.Base(dest)+".sync-tmp-"+strconv.Itoa(os.Getpid()))
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	undo := func() {}
	if moveAside != nil {
		u, err := moveAside()
		if err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("back up existing copy: %w", err)
		}
		undo = u
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		undo()
		return err
	}
	return nil
}

// ErrLocked means another sync holds the config dir lock.
var ErrLocked = errors.New("another sync-skills run holds the lock")

// Lock takes an exclusive lock on configDir. A lock left behind by a process
// that is no longer running is taken over. Call the returned func to release.
func Lock(configDir string) (func(), error) {
	path := filepath.Join(configDir, LockName)
	for range 2 {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if !stale(path) {
			return nil, fmt.Errorf("%w (%s)", ErrLocked, path)
		}
		_ = os.Remove(path)
	}
	return nil, fmt.Errorf("%w (%s)", ErrLocked, path)
}

func stale(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return true
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return true
	}
	return p.Signal(syscall.Signal(0)) != nil
}
