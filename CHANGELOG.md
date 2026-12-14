## [0.8.0] - 2026-12-14

### 🚀 Features

- **Directory-level skill management.** Register and tag project directories with `skm directory`, inspect installed skills with `skm scan`, and preview and apply changes with `skm plan` and `skm apply`. Manage Codex and Claude Code installations across directories and restore them on another machine by checking out the skills library and mapping its directory IDs to local paths. Desired installations are stored in the library's `installations.yaml`.
- **Simplified Chinese CLI and TUI.** SKM follows the system locale at startup. Set `language: zh-CN` or `language: en` in `config.yaml` to choose a language explicitly. Commands, flags, the completion protocol, and machine-readable reports keep their existing interfaces.
- **TUI installation management.** Browse directories and tags, preview batch installs, and manage current installations from skill details. User-level skill installs from the TUI write declarations by default. Set `user_skill_install_local_only: true` for local-only installs by default, or toggle the behavior with `w` in the preview.

### 🐛 Bug Fixes

- Keep the selected directory as the default install scope and show directory declarations alongside existing links in the TUI.
- Cancel stale install previews, keep in-progress installs associated with their source row, and preserve import results and selection when catalog scans finish out of order.

## [0.7.1] - 2026-10-18

### 🚀 Features

- *(deploy)* Reuse initialized repositories and accept platform targets

### 🐛 Bug Fixes

- *(deploy)* Ignore repository-level symlinks during skill discovery

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.7.0-dev
## [0.7.0] - 2026-10-17

### 🚀 Features

- [**breaking**] Reduce fork to a copied directory merged on update

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.6.1-dev
- Bump version to v0.7.0
## [0.6.1] - 2026-10-15

### 🐛 Bug Fixes

- *(release)* Build portable Linux binaries

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.6.0-dev
- Bump version to v0.6.1
## [0.6.0] - 2026-10-15

### 🚀 Features

- Add fork-based skill customization and upstream patch updates

### 🐛 Bug Fixes

- *(tui)* Support spaces and cursor editing in import
- *(tui)* Select imported skills and restore ordinary address editing

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.5.0-dev
- Bump version to v0.6.0
## [0.5.0] - 2026-10-07

### 🚀 Features

- Add local-first deploy workflow

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.4.4-dev
- Gitignore
- Bump version to v0.5.0
## [0.4.4] - 2026-10-01

### 🐛 Bug Fixes

- *(install)* Default to ~/.local/bin and report conflicting skm on PATH

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.4.3-dev
- Bump version to v0.4.4
## [0.4.3] - 2026-10-01

### 🚀 Features

- Plugin upgrade

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.4.2-dev
- Bump version to v0.4.3
## [0.4.2] - 2026-09-24

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.4.1-dev
- Use the CHANGELOG section as the release description
- Span the release notes from the last published release
- Bump version to v0.4.2
## [0.4.1] - 2026-09-24

### 🚀 Features

- Register a target plugin's target on plugin add

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.4.0-dev
- Bump version to v0.4.1
## [0.4.0] - 2026-09-24

### 🚀 Features

- Job spinner and bounded timeouts; update refreshes installs
- Add compact skill share install
- Replace share install with source-address share/apply, add local backup
- Backup and restore

### 🐛 Bug Fixes

- Skip unshareable entries when sharing

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.3.1-dev
- Bump version to v0.4.0
## [0.3.1] - 2026-09-15

### 🚀 Features

- Support bare npx skills add <owner>/<repo> and group skills-sh imports

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.3.0-dev
- Bump version to v0.3.1
## [0.3.0] - 2026-09-10

### 🐛 Bug Fixes

- Reject ambiguous entry references, focus imported skill after rescan

### 🚜 Refactor

- Move targets into config.yaml and fix update provider identity

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.2.0-dev
- Pin Go version and clarify architecture boundary
- Bump version to v0.3.0
## [0.2.0] - 2026-08-25

### 🚀 Features

- Deepseek-harness install targets + services/providers/targets restructure

### 📚 Documentation

- Refine README value proposition

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.1.2-dev
- Bump version to v0.2.0
## [0.1.2] - 2026-08-14

### 🚀 Features

- Recognize skills.sh's npx command and page URL as import addresses
- Preserve external skill directory identity on adopt

### 🐛 Bug Fixes

- Batch update
- Accept www.skills.sh page URLs and use triangle icon for skills-sh provider

### 📚 Documentation

- Add animated TUI demo gif, restructure and re-sync READMEs

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.1.1-dev
- Bump version to v0.1.2
## [0.1.1] - 2026-08-12

### 📚 Documentation

- Highlight providers/targets, add tag-triggered release workflow
- Recommend discover+adopt for quick start, sync zh-CN README

### ⚙️ Miscellaneous Tasks

- Prepare next version v0.1.0-dev
- Bump version to v0.1.1
## [0.1.0] - 2026-08-11

### 🚀 Features

- Rewrite skmgr in Go (001-skmgr-rewrite)
- Open Provider & Target, TUI gap-fill, and post-completion refinements (002)
- Open Provider & Target plugin protocol, install-status columns, TUI polish
- Complete TUI UX and simplify services
- Complete TUI UX review and refinements
- Add CLI parity for TUI operations
- *(engines)* Bootstrap and repair skill repositories

### 🐛 Bug Fixes

- Local using
- Make Codex command adapters discoverable

### 🚜 Refactor

- Engineering-optimization pass (003) — concepts, data-flow, structure

### ⚙️ Miscellaneous Tasks

- Init gitignore
- Bump version to v0.1.0
