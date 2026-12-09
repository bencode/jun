# Jun

A native workspace for macOS and Linux, for running terminal coding agents (Claude Code, Codex, Pi, Antigravity CLI) side by side, across projects.

- **Platform**: Apple Silicon Mac, macOS 13 or later; Linux on x86-64 and ARM64, with GTK 3 and glibc 2.28 or later (Ubuntu 22.04 and later)
- **Built with**: Go and [MyGo](https://github.com/egoist/mygo); terminals rendered on the GPU by Ghostty; no WebView
- **AI**: none of its own. Jun runs the agent CLIs you already have, and makes no AI API calls.
- **Status**: 0.9.0. Ad-hoc signed, with no automatic updates.

![Jun with Claude Code, Codex and Pi running in one project](docs/images/overview.png)

## Install

### Download

1. Download `jun-0.9.0-arm64.dmg` from [Releases](https://github.com/bencode/jun/releases/latest).
2. Open the DMG and drag **Jun** into **Applications**.
3. Open Jun the first time. It is ad-hoc signed, not notarized, so macOS asks first:
   - **macOS 13–14**: Control-click **Jun** in Applications → **Open** → **Open**.
   - **macOS 15 and later**: open Jun once and close the warning. Then go to **System Settings → Privacy & Security**, click **Open Anyway** next to Jun, and confirm.
   - **Or**, in a terminal: `xattr -dr com.apple.quarantine /Applications/Jun.app`

### Build from source

An app you build yourself opens without the warning.

- **Requires**: Go, Git, the Xcode command line tools, and access to `proxy.golang.org` and GitHub.
  - Go downloads the version that `go.mod` asks for (1.27.3) on the first build.

```sh
git clone https://github.com/bencode/jun.git
cd jun
go tool mygo build -platform darwin/arm64
```

- Then drag `build/darwin-arm64/Jun.app` into **Applications**.

### Linux

Jun for Linux is built from source. Build on any machine, a Mac included, for `linux/amd64` or `linux/arm64`:

```sh
go tool mygo build -platform linux/amd64
```

- Install the Debian package, on Ubuntu or Debian: `sudo apt install ./build/linux-amd64/jun_<version>_amd64.deb`. It puts Jun in `/opt/jun`, the `jun` command in `/usr/bin`, and Jun in the applications menu.
- Or the RPM package, on Fedora: `sudo dnf install ./build/linux-amd64/jun-<version>-1.x86_64.rpm`.
- Or, without root, run `install.sh` beside `jun-<version>-linux-amd64.tar.gz`: it installs Jun for you, in `~/.local`.
- Shortcuts use Ctrl+Shift where macOS uses ⌘: see [Keyboard Shortcuts on Linux](docs/shortcuts.md#on-linux).

### Optional: `jun` command on macOS

```sh
alias jun=/Applications/Jun.app/Contents/MacOS/Jun
```

- Add it to your shell's profile. Then `jun .` opens the current directory as a project, and `jun notes.md` shows a file in a tab of the current project.

## Quick start

1. **Open a project**: ⌘O, or drag a directory onto the project rail at the window's left.
2. **Open a terminal**: ⌘T.
3. **Run an agent** in it: `claude`, `codex`, `pi` or `agy`.
4. **Watch your agents**: show Global with the rightmost switch at the top right. The **Agents** view lists every agent in every project, the ones waiting for you first.
5. **Look back**: **Sessions** in the side bar (⌘B) lists past sessions. ⌘⇧D reviews a branch's changes.
6. **Let agents work together**: install the [skills](docs/agent-tools.md#as-a-skill), and agents can name themselves, lead others, keep tasks and tell you what waits on you.

## Features

- **Projects and perspectives**: many projects in one window. Each has named layouts, such as Work and Review. → [Workspace](docs/workspace.md)
- **Layout**: one to three columns, a bottom region, the side bar and Global. Drag tabs between them. → [Workspace](docs/workspace.md)
- **Terminals**: Ghostty on the GPU. Shells keep running when their tab is closed or hidden, and can be reopened. → [Terminals](docs/terminals.md)
- **Agents**: Claude Code, Codex, Pi and Antigravity CLI (`agy`) across all projects, as waiting, working or idle, each lead with its team. ⌘J peeks at the next waiting one. → [Agents](docs/agents-view.md)
- **Roles**: an agent's name is a role that outlasts its terminal, with the sessions that took it, its lead and its timer. A role can be resumed after a restart. → [Names and roles](docs/agents-view.md#names-and-roles)
- **Tasks**: the goals and tasks agents keep for you, with priorities P0 to P2, in Global. → [Tasks](docs/agents-view.md#tasks)
- **Messages**: what agents tell you, what waits on you first, kept across runs. → [Messages](docs/agents-view.md#messages)
- **Agent tools**: `jun tool` lets agents see and drive Jun: terminals, messages, goals and tasks, timers and loops. The skills `jun-tools`, `jun-workflow` and `jun-lead` teach them. → [Agent tools](docs/agent-tools.md)
- **Files**: the repository by branch and worktree, read-only, with Markdown and image previews. ⌘P searches it. → [Files](docs/files.md)
- **Sessions**: the project's Claude Code, Codex, Pi and Antigravity CLI history. Read a session, or resume it in a terminal. → [Sessions](docs/sessions.md)
- **Skills**: the skills of the project and of your agents, in the side bar, to read. → [Skills](docs/skills.md)
- **Diff**: a branch's changes, side by side or unified, to review an agent's work before its pull request. → [Diff](docs/diff.md)
- **Reviews**: notes on a Diff or a file, saved for an agent to read. → [Reviews](docs/reviews.md)
- **Command palette**: ⌘K for commands, projects, perspectives and directories.
- **Keyboard**: shortcuts for tabs, regions, perspectives and projects. They are listed under **Keyboard Shortcuts** in ⌘K. → [Shortcuts](docs/shortcuts.md)
- **Themes**: Jun's own, or any Ghostty theme, including your own in `~/.config/ghostty/themes`.
- **Languages**: English and Simplified Chinese.
- **Settings**: one YAML file, opened in Jun with ⌘,. → [Settings](docs/settings.md)

| Agents | Files |
|---|---|
| ![Agents view with waiting, working and idle agents](docs/images/agents.png) | ![Files tree with a Markdown preview](docs/images/files.png) |
| **Sessions** | **Diff** |
| ![Sessions list with a session open](docs/images/sessions.png) | ![Side-by-side diff of a branch](docs/images/diff.png) |

## Configuration

| File | Holds | Default location | Override |
|---|---|---|---|
| `settings.yaml` | language, theme, text size, Claude Code folders | `~/.config/jun/settings.yaml` | `JUN_SETTINGS_PATH` |
| `config.json` | projects, perspectives, layout, tabs | macOS: `~/Library/Application Support/Jun/config.json`<br>Linux: `~/.config/Jun/config.json` | `JUN_CONFIG_PATH` |

Beside `config.json`, Jun keeps what agents and you leave across runs: `roles.json` (roles), `goals.json` (goals and tasks), `messages.json` (messages, with `archive/` for old ones), `loops.json` (loops) and `reviews/`. See [Configuration](docs/configuration.md).

- **Sessions** reads Claude Code's sessions from `claude.configDirs` in the settings file, else from `CLAUDE_CONFIG_DIR`, else from `~/.claude`. It reads Codex's from `CODEX_HOME`, else from `~/.codex`, Pi's from `PI_CODING_AGENT_SESSION_DIR` / `PI_CODING_AGENT_DIR` / `~/.pi/agent/sessions`, and Antigravity CLI's from `ANTIGRAVITY_APP_DATA_DIR`, else `~/.gemini/antigravity-cli`. **Skills** reads Claude Code's skills from the same folders.
- More: [Configuration](docs/configuration.md), [Settings](docs/settings.md).

## Limitations

- macOS: an app for Apple Silicon only. Linux: built from source.
- Ad-hoc signed and not notarized, so the first open needs the steps above. No automatic updates.
- Quitting Jun ends its shells. The next start opens fresh shells in the same tabs, without their earlier processes or output; loops and the timers of roles come back. The window's size and position are not saved.
- Agent status is read from each terminal's title and screen. A new version of an agent may show something Jun misses.
- Files and Diff are read-only.

## Development

- **Requires**: macOS 13 or later, the Xcode command line tools, Go 1.27.3 or later.
- Give development builds their own files, so they do not share a layout or settings with the installed app:

```sh
JUN_CONFIG_PATH="$PWD/priv/config.dev.json" JUN_SETTINGS_PATH="$PWD/priv/settings.dev.yaml" go run ./cmd/jun
go test ./...
go vet ./...
go tool mygo build -platform darwin/arm64   # build/darwin-arm64/Jun.app and the DMG
```

| Package | Does |
|---|---|
| `cmd/jun` | the application's entry point |
| `internal/app` | the native UI: regions, views, palette, menus, saving |
| `internal/layout` | the model of projects, perspectives, regions and tabs, and its validation |
| `internal/config` | the layout file: versions, migrations, atomic writes |
| `internal/settings` | the settings file |
| `internal/terminal` | terminal sessions and their lifecycle |
| `internal/agent` | recognizing agents and reading their status |
| `internal/history` | reading Claude Code, Codex, Pi and Antigravity CLI sessions |
| `internal/repo` | Git: branches, worktrees, files and diffs |
| `internal/tool` | `jun tool`: the commands agents run, and Jun's socket that answers them |
| `internal/roles` | roles, their sessions, leads and timers, in `roles.json` |
| `internal/goals` | goals and tasks, in `goals.json` |
| `internal/messages` | messages, in `messages.json`, and their archive |
| `internal/review` | reviews: notes on Diffs and files |
| `internal/skills` | finding the skills of a project and of each agent |
| `internal/theme` | Jun's colors, and Ghostty's themes |

- `priv/` holds local plans, notes and builds. It is ignored by Git, as are `.mygo/` and `build/`.
- The MyGo dependency and its fork: [docs/mygo.md](docs/mygo.md).

## Docs

| Page | Covers |
|---|---|
| [Workspace](docs/workspace.md) | projects, perspectives, regions, tabs and focus |
| [Terminals](docs/terminals.md) | shells, background sessions, quitting and restarting |
| [Agents](docs/agents-view.md) | recognition, status, names and roles, Tasks, Messages, Peek |
| [Agent tools](docs/agent-tools.md) | `jun tool` for agents, and the skills |
| [Files](docs/files.md) | the tree, previews, ⌘P search |
| [Sessions](docs/sessions.md) | which sessions, the list, reading and resuming |
| [Skills](docs/skills.md) | the skills listed in the side bar |
| [Diff](docs/diff.md) | opening a diff, what it compares, reading it |
| [Reviews](docs/reviews.md) | notes on Diffs and files, for agents |
| [Diagrams](docs/diagrams.md) | Mermaid diagrams in Markdown |
| [Configuration](docs/configuration.md) | the layout file and the files beside it: what they save, how, and what happens on errors |
| [Settings](docs/settings.md) | the settings file and its keys |
| [Shortcuts](docs/shortcuts.md) | every keyboard shortcut |
| [MyGo](docs/mygo.md) | the MyGo dependency and its fork |
