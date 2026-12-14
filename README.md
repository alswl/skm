# skm

**Local-first AI coding-skill management: one personal skill library, installed where you choose.**

English | [简体中文](README.zh-CN.md)

[![CI](https://github.com/alswl/skm/actions/workflows/ci.yml/badge.svg)](https://github.com/alswl/skm/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Release](https://img.shields.io/github/v/release/alswl/skm?include_prereleases&sort=semver)](https://github.com/alswl/skm/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

Claude Code has `~/.claude/skills`. Codex has `~/.codex/skills`. Pi has its own. Every new agent
brings another directory, and your carefully written skills end up copy-pasted into all of them —
drifting, duplicating, and quietly rotting.

`skm` keeps **your own, local-first library** of skills and commands. Install them into the tools
you use, or choose which projects get which skills. Adopt skills you already have locally, or
import from GitHub, GitLab, Skills.sh, and local files. Batch-update them with one command, browse
them in a TUI, or script the workflow in CI. Use Git to version or sync the library when you need to.

![skm TUI demo: init, import from skills.sh and GitHub, discover and adopt an unmanaged skill, install, and inspect it](docs/assets/demo.gif)

One column per tool. A `✓` means installed there. That's the whole idea.

## Customize community skills

```sh
skm import owner/repo/path/to/skill
skm fork review                  # copy it to skills-fork/ and switch existing installs
# Edit the files in skills-fork/<path>/ (`skm info review` prints it).
skm update review                # carry your edits onto the new upstream version
skm fork review --discard        # delete the fork and go back to the upstream
```

A fork is a plain copy: `skills/<path>/` stays the upstream and `skills-fork/<path>/` is yours.
While the copy exists it is the active version: installs point at it, and `list`, `info` and
`status` report it (`info` and `status --json` add `upstream_path`). That directory is the only
state, so there is nothing to migrate or clean up. The fork takes effect the moment it is
created: existing installs switch in the same operation.

**Updating.** `skm update` fetches the new upstream, then merges your edits onto it file by file
(`git merge-file`, with the current upstream as the common base, so `git` must be on `PATH`).
Files you did not touch take the new upstream version, files only you changed keep yours, and a
change both sides made identically is kept once. If everything merges, both directories are
replaced together and existing installs are refreshed. If anything conflicts, a file is binary and
changed on both sides, or a merge takes longer than 30 seconds, skm stops and changes nothing;
the error names the file. Fix your fork and run `update` again, or `fork --replace` to start over
from the upstream. `update --dry-run` runs the whole merge without writing anything, and
`batch-update` lists a conflicting fork under `failed` with its reason while updating the rest.

**Replace and discard.** `fork --replace` deletes the existing fork and copies the upstream again;
`fork --discard` deletes it and returns to the upstream. Neither asks on the command line, so
check `skills-fork/` is committed first. Archive, delete, normalize and convert refuse a forked
Skill until you discard the fork. An update that is interrupted halfway is not recovered
automatically: restore the two directories from Git.

**In the TUI**, `F` forks the selected skill. A forked entry shows `active+fork` in the status
column and in the bottom summary (the `?` help explains it). `x` offers create, replace and
discard; replace and discard ask for confirmation. Pressing `F` on an entry that already has a
fork only points you at `x`, so your copy is never deleted by accident. `p` and `P` update, and a
conflict shows its reason in the status bar. Fixing broken installs is `f`.

Commit `skills/` and `skills-fork/` to your own Git repository; skm never commits for you. Symlink
installs point at the complete directory, so the target tool sees `skills/<path>/meta.json`.
Known limits: only a change to a file's content is carried over (a permission-only change is
not), and a skill that contains a dangling symlink cannot be updated.

While editing an import address, a static reverse-video cell marks the insertion
point, including with `NO_COLOR`. It does not depend on the terminal's native
cursor or window focus; arrow keys move it without shifting fully visible text.

## ✨ What you get

- 📦 **Local first, fully yours.** Skills live in your personal Git repo: plain directories and
  Markdown, usable offline and easy to commit, branch, review, and back up like any other code.
- 📥 **Import from the platforms you use.** Bring in skills from GitHub, GitLab, Skills.sh, local
  paths, or files — and discover and adopt skills already installed for Claude Code, Codex, and more.
- 🔄 **Automated batch updates in one command.** `skm batch-update` (or `P` in the TUI) updates every
  eligible entry and keeps the result for each one, so there is no repetitive manual cleanup.
- 🔁 **Use one skill across tools and projects.** Install skills into your configured tools with
  `skm install`, or [install by project directory or tag](#manage-skills-across-directories) for Codex
  and Claude Code. Keep the installation declarations with your library to restore them on another machine.
- 🔍 **Always know where things stand.** The install columns and `skm status` tell you what's installed
  where, what's dangling, what drifted.
- 🔌 **Built to extend.** Platforms and targets are configuration, not code: `skm target add` connects
  another local destination, while provider and target plugins support custom platforms and install
  behavior — no release required.

Providers say where assets come from; targets say where they get installed. Both ship with
built-ins, and both are pluggable with plain executables — no Go, no rebuilding skm.

| Provider | Brings in |
|---|---|
| Local | A path on disk |
| SelfBuild | A skill/command you author in place |
| GitHub | A repo, a subdirectory, or one file's URL — paste `owner/repo`, `owner/repo/path/to/skill`, or a `blob` link straight from the address bar |
| GitLab | Any GitLab repo |
| Skills.sh | The Skills.sh registry |
| *your own* | Anything a plugin executable can fetch |

| Target | Installs into |
|---|---|
| Claude skills | `~/.claude/skills` |
| Claude commands | `~/.claude/commands` |
| Codex | `~/.codex/skills` |
| pi | `~/.pi/agent/skills` |
| dsh (deepseek-harness) | `~/.dsh/skills` (or `$DSH_HOME`/skills) |
| shared agents | `~/.agents/skills` (or `$DSH_AGENTS_HOME`/skills) |
| *your own* | Any path, via `skm target add` |

## 🏁 Quick start

Install skm on macOS or Linux (arm64 or amd64), then check the installed version.

```bash
curl -fsSL https://raw.githubusercontent.com/alswl/skm/master/install.sh | sh
export PATH="${SKM_INSTALL_DIR:-${XDG_BIN_HOME:-$HOME/.local/bin}}:$PATH"
hash -r
skm version
```

skm installs to `~/.local/bin` by default (override with `SKM_INSTALL_DIR`).

Optionally, try deploying a skill collection. This example uses Matt Pocock's
skills; choose any source and targets that suit you:

```bash
skm init ./skm
skm deploy --repo https://github.com/mattpocock/skills.git --root ./skm --target codex,claude
```

Deploy uses an initialized repository, discovered upward from cwd or selected with `--root`.
Use `--into` to explicitly create a new library, or `--no-repo` for direct target copies. See the
[deploy reference](docs/cli/skm_deploy.md) for details.

## 🚀 First run

Point skm at your skills repo, then just run `skm` — that's the primary way to use it:

```bash
skm init ~/skills && cd ~/skills
skm
```

You get a searchable catalog with one install column per tool, entry detail, a target editor
(`t`), and a task center (`J`) where long-running jobs report progress while you keep browsing.

Don't start from a blank repo — you almost certainly have skills already sitting in
`~/.claude/skills`, `~/.codex/skills`, and the like. Press `o` to discover them, `enter` to adopt
the ones you want into the repo.

| Key | Action |
|---|---|
| `j` / `k` | move · `/` search · `enter` detail |
| `i` | install / uninstall for the selected entry · `f` fix broken installs |
| `F` | fork the selected skill (replace or discard it from `x`) |
| `m` | import · `p` update · `P` update all · `a` archive · `d` delete |
| `o` | discover unmanaged skills · `c` claim one into the repo |
| `M` | browse registered project directories and tags |
| `x` | all actions for the current entry |
| `t` | targets · `J` task center · `?` full key map |

The footer always shows what's available *right now* — unavailable actions are dimmed, and pressing
one tells you why instead of silently doing nothing. Confirmations spell out the consequence before
anything destructive happens.

### Addressing duplicate names

An entry's repository-relative path is its identity. If two active entries share a name, commands
such as `delete`, `archive`, `install`, and `update` reject the bare name and list the candidate
paths. Re-run the command with one of those paths, for example
`skm delete skills/local/mf-cli --force`. The TUI always uses this exact path for its selected row.

Prefer scripting? Every action has a CLI equivalent:

```bash
skm discover
skm adopt ~/.codex/skills/review
skm import ./my-skill --kind skill
skm install code-review --target codex
skm list
skm status code-review
skm backup create
skm backup restore --force
```

`deploy`, `install`, and `uninstall` accept target names or platforms through `--target`.
For example, `--target claude` selects `claude-skills` for skills and `claude-commands` for
commands. Exact target names take precedence; if a platform has several targets for the
same kind, select one by name. Repeated selections of the same target are applied once.

`backup create` snapshots which entries exist and where each one is installed; `backup restore`
puts them back on those targets. It stores no file content — your repo is the source of truth for
that — and `--force` lets the reinstall overwrite whatever occupies an install path now.

Then `git init && git commit` the repository and you're done — your skills are now versioned,
portable, and installed in every tool at once.

## Manage skills across directories

`skm plan` and `skm apply` manage desired installations in `installations.yaml` at the skills library root.
Directory IDs and tags travel with the library; local paths live in the skm configuration
directory and must be set again for another checkout or machine. Actual installations are
scanned from disk, not saved as installation history.

Run these commands from your SKM library. The example assumes the library already contains
`code-review` and `~/src/api` and `~/src/web` are Git working trees.

```bash
skm directory discover ~/src
skm directory add "api=$HOME/src/api" "web=$HOME/src/web" --tag backend
skm directory tag --directory web --add frontend
skm directory list --tag backend

skm plan --add code-review --target codex --target claude --tag backend --json > plan.json
```

Review the skills, clients and directories in `plan.json`. If the plan flags links outside Git
ignore rules and you accept those links, regenerate it with `--allow-unignored` before applying.

```bash
skm apply --plan plan.json
skm scan --directory api --json
```

After a successful apply, the scan shows the Codex and Claude Code links for `code-review` in
`api`. Commit `installations.yaml` with the skills library to carry those declarations to another
machine.

Directory targets are Codex (`.agents/skills`) and Claude Code (`.claude/skills`). For user-level
installations, use `--user` and configured target names. Existing objects and tracked files remain protected.

On a new machine, check out the library, use `skm directory path api ~/src/api` for
each directory, then save and apply `skm plan --json`. To record an existing library
link, use `skm plan --capture PATH --target codex --directory api --json` and apply
that plan. Dropping a declaration with `--drop` leaves its link in place; use a separate
`--unlink PATH --target codex --directory api` plan to remove a selected, uncovered link.
In the TUI, press `M` from the skill list to open Directories. Press `i` on a skill to select a user target, directory, or tag. In Directories, `i` brings the current directory or tag filter into the batch plan. Press `l` in skill detail to manage existing installations.

User-level skill installations from the TUI write declarations by default. Set `user_skill_install_local_only: true` in `config.yaml` to default to a local-only install, or press `w` in the user-level preview to change just this plan.

See the [TUI wireflows](docs/tui-wireflows.md) for screens and step-by-step actions.

Unlink previews require a filesystem with verified exclusive rename support. On Linux,
skm recognizes ext2/3/4, Btrfs, tmpfs and XFS on kernel 4.9 or later; other filesystem
types are blocked because their support cannot be established without modifying the filesystem.

## ⚙️ Configuration

Settings resolve **flag > environment variable > settings file > default**, so anything you can put
in a file you can still override for one invocation.

```yaml
# ~/.config/skm/config.yaml — optional; without it nothing changes
root: ~/skills           # same as --root; omit to discover upward from cwd
plugin_dirs:             # scanned after the default ~/.config/skm/plugins
  - ~/work/skm-plugins
targets:                 # custom targets and built-in overrides
  - name: my-tool
    path: ~/.mytool/skills
    accepts: [skill]
    strategies:
      skill: skill-symlink
```

| Setting | Flag | Environment | Notes |
| --- | --- | --- | --- |
| Repository root | `--root` | `SKM_ROOT` | Discovered upward from cwd when unset |
| Extra plugin dirs | — | `SKM_PLUGINS_DIR` | OS path list (`:`-separated); replaces the file's list |
| Config directory | `--config` | `XDG_CONFIG_HOME` | Holds `config.yaml`; defaults to `~/.config/skm` |
| CLI and TUI language | — | `LC_ALL`, `LC_MESSAGES`, `LANG` | Follows the system locale by default. Set `language` in `config.yaml` to [choose English or Simplified Chinese](#interface-language). |

`--config` is flag-only by design: the settings file lives *in* the config directory, so it cannot
also choose it.

### Interface language

SKM chooses one language at startup for the CLI and TUI. It checks the first
nonempty value among `LC_ALL`, `LC_MESSAGES`, and `LANG`. Simplified Chinese
locales such as `zh_CN.UTF-8`, `zh_SG.UTF-8`, and `zh-Hans` select Simplified
Chinese. Other locales use English.

To persist an override, add `language: zh-CN` or `language: en` to
`$XDG_CONFIG_HOME/skm/config.yaml` (normally `~/.config/skm/config.yaml`).
If you use `--config DIR`, edit `DIR/config.yaml`. Delete the field, or set
it to an empty string, to follow the system again. An unknown value also
falls back to the system. The next CLI invocation or TUI restart picks up
changes. An already-running TUI keeps its startup language.

Missing translations fall back to English. Commands, flags, completion
protocols, and machine reports use their existing interface. To add a
translation, update the message catalog in `pkg/i18n`, preserve format
arguments and diagnostic keys, and run `go test ./pkg/i18n` plus the CLI
and TUI tests. Verify terminal layouts using display cells for both languages.

## 🔌 Plugins

Custom providers and targets live beside the built-ins as plugins — a plugin that's broken, slow, or
hung is isolated and never takes skm down or blocks the others:

```text
~/.config/skm/plugins/
├── providers/   # where assets come from
└── targets/     # how assets get installed
```

Install one instead of symlinking it by hand — `add` links the executable, so edits in your own
checkout take effect immediately:

```bash
skm plugin add ~/ws/skills/skm/plugins/providers/ali-skills   # kind read from providers/
skm plugin add ~/bin/my-target --kind target --name acme-target
skm plugin list && skm plugin remove acme-target
```

For a conventional skill directory, no target plugin is needed: run
`scripts/skm-targets-bootstrap.sh my-tool "$MY_SKILLS_DIR"` to register separate
skill and command targets that share that directory. Use a target plugin only when
the installation layout or diagnostics need custom behavior.

```bash
skm target add --name my-tool --platform mytool --path ~/.mytool/skills \
  --accepts skill --strategy skill=skill-symlink
skm provider list && skm provider validate
skm target plugin list
```

Protocol, error codes, and working templates: [docs/plugins/README.md](docs/plugins/README.md).

## 📚 Docs & development

Full command reference: [docs/cli](docs/cli/) — or `skm <command> --help` for anything. Driving skm
from a coding agent? [skill/SKILL.md](skill/SKILL.md) is a ready-made skill for that — install it
with `skm import ./skill`. Build from source instead of installing a release:

```bash
git clone git@github.com:alswl/skm.git && cd skm && make build && make install
```

```bash
make build && make test && make lint
```

## License

MIT © Jingchao — see [LICENSE](LICENSE).
