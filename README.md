# sync-skills

Keep the agent skills in your custom Claude Code config dirs in sync with the
ones installed for your default setup.

If you run several Claude Code profiles with `CLAUDE_CONFIG_DIR`, for example:

```sh
alias claude-work='CLAUDE_CONFIG_DIR=~/.claude-work claude'
alias claude-alt='CLAUDE_CONFIG_DIR=~/configs/.claude-alt claude'
```

then skills installed into `~/.claude/skills` (or `~/.agents/skills` by
`npx skills add …`) don't appear in those profiles. `sync-skills` finds the
profiles and links every skill into them. Because they are symlinks, later
skill updates reach every profile without another sync. Run it again only
after you add or remove a skill.

## Install

```sh
go install github.com/msobczyk-x/sync-skills@latest
```

Or from a clone: `make install` (puts the binary in `$(go env GOPATH)/bin`).
Requires Go 1.27+. Works on macOS and Linux.

## Usage

```sh
sync-skills -n        # dry run: show what would change
sync-skills           # sync
sync-skills -q        # only summaries
```

Example output:

```
~/.claude-work
  + new-skill
  ⇄ old-copied-skill (old copy backed up)
  - removed-skill (-> ~/.agents/skills/removed-skill)
  +1 added  ~0 relinked  ⇄1 replaced  -1 pruned  =40 unchanged
  backups: ~/.claude-work/skills-backup/2026-01-02T03-04-05
```

### Flags

| Flag | Meaning |
| --- | --- |
| `-n`, `--dry-run` | Print the plan, change nothing |
| `-q`, `--quiet` | Only summaries, warnings and errors |
| `-v`, `--verbose` | Also list unchanged skills |
| `--no-prune` | Keep links whose skill no longer exists in any source |
| `--target DIR` | Config dir to sync into (repeatable; skips discovery) |
| `--source DIR` | Skills dir to sync from (repeatable; replaces the defaults) |
| `--rc FILE` | Shell file to scan for `CLAUDE_CONFIG_DIR` (repeatable) |
| `--version` | Print version |

## How it works

**Targets.** The tool reads `CLAUDE_CONFIG_DIR=…` assignments from `~/.zshenv`,
`~/.zprofile`, `~/.zshrc`, `~/.bash_profile`, `~/.bashrc`, `~/.profile` and the
current environment. It expands `~` and `$HOME` and drops duplicates,
commented-out lines, missing dirs and the default `~/.claude`. Each target
gets its skills in `<dir>/skills`.

**Sources**, in priority order (on a name clash the first one wins, with a
warning):

1. `~/.claude/skills`
2. `~/.agents/skills`
3. `~/.codex/skills`, `~/.config/opencode/skills`, `~/.gemini/skills`,
   `~/.cursor/skills` (when present)

A skill is a directory, or a link to one, that contains `SKILL.md`. Dot
entries and Claude Code's own `synced/` folder are ignored. Links point to the
skill's real path, so chains like `~/.claude/skills/x → ~/.agents/skills/x`
are flattened.

**Per skill in each target:**

| Found in target | Action |
| --- | --- |
| nothing | link it |
| correct link | leave it |
| link elsewhere | repoint it |
| real directory (an old copy) | move it to `<dir>/skills-backup/<timestamp>/`, then link |
| a plain file | warn and leave it |

**Pruning.** A link in the target whose skill is gone from every source is
removed when it is dangling or points into a source dir. Your own skill
directories, and links to anywhere else, are never touched.

**Safety.** Links are created under a temporary name and renamed into place,
so a skill is never missing mid-run. A failed copy replacement restores the
original. A lock file (`<dir>/.sync-skills.lock`) stops two runs on the same
config at once, and a lock left by a crashed run is taken over. A failed
action doesn't stop the run, and any failure makes the exit code 1.

## Development

```sh
make test    # gofmt check, go vet, go test -race
make build   # ./bin/sync-skills
```

## License

MIT
