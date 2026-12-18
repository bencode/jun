# Agent Tools

Programs in Jun's terminals, agents above all, can ask the Jun that runs them about its terminals, and change what it shows, with `jun tool`. An agent you work with, in a project of its own, can then see what the other agents are doing, read their screens, bring you a terminal or a branch's changes to look at, pass a message on to another agent, and run commands in terminals of their own, once or again and again. Jun gives the tools only; how an agent uses them, as a coordinator or otherwise, is up to the instructions or skill you give it.

`"$JUN_BIN" tool help` prints what this page says, for an agent to read.

## As a skill

Three skills build on these tools, in the [Agent Skills](https://agentskills.io) format, which Claude Code, Codex, Pi and Antigravity CLI read:

- [`jun-tools`](../skills/jun-tools/SKILL.md) teaches an agent the tools: when to use them, the common work, and the pitfalls.
- [`jun-lead`](../skills/jun-lead/SKILL.md) makes an agent a team's lead: it hears when the agents it leads wait for you or seem stuck, decides what it can, and brings you the rest in Messages, one message a matter.
- [`jun-workflow`](../skills/jun-workflow/SKILL.md) is how a team works toward your goals: goals, tasks and messages, handing out work, bringing you what you must decide, and keeping the running roles across a restart.

Install them for your user with the [skills](https://github.com/vercel-labs/skills) CLI:

```sh
npx skills add bencode/jun -g
```

Or copy the folders in `skills/` to `~/.claude/skills/` for Claude Code (`$CLAUDE_CONFIG_DIR/skills/` when that is set), or to `~/.agents/skills/` for Codex, Pi and Antigravity CLI.

## Commands

| Command | Output |
|---|---|
| `jun tool help` | The commands, fields, environment and exit status |
| `jun tool terminals` | Jun's running terminals and online remote `herdr` agents, as a JSON array |
| `jun tool terminals update <id> [--name <name>] [--every <every>] [--at <HH:MM>] [--text <text>] [--no-timer] [--lead <id> \| --no-lead]` | Names the terminal, or drops its name for `''`; sets or drops its timer; sets or drops its lead. Prints nothing. |
| `jun tool roles` / `roles --mine` / `roles --open` / `roles --team <name>` / `roles <name> [--limit <n>]` | The [roles](#roles), as a JSON array, by name / the role of the caller's session / the open roles no terminal has, leads first / a role and the roles reporting to it / that role with its latest sessions |
| `jun tool watch` | Agents' status as it changes, as JSON, a line each, until it ends |
| `jun tool screen <id\|machine/target> [--lines N]` | The last N lines of the terminal's or remote agent's text, as plain text |
| `jun tool open <target> [--in <perspective>] [--peek]` | Shows the target. Prints nothing. |
| `jun tool close <target>` | Closes the target. Prints nothing, or what it leaves pending. |
| `jun tool back` / `jun tool forward` | One step back or forward through where you have been, as ⌘[ and ⌘] go. Prints nothing. |
| `jun tool send <id\|name\|machine/target> <text>` / `… -` | Submits the text to the agent (by id, running name, or `<machine>/<pane\|role\|name>`). Locally holds while the user types; remotely refuses on input text. |
| `jun tool message [--title <title>] [--kind <kind>] [--link <resource>] <text>`, or `-` for the text | Shows the text to the user, in [Messages](agents-view.md#messages). Prints the message's id. |
| `jun tool message update <id> [--kind <kind>] [--task <id>] [<text>]`, or `-` for the text | Changes the message's kind or task, adds a reply, or any of them. Prints nothing. |
| `jun tool message delete <id>` | Takes the message out, as one sent by mistake. Prints nothing. |
| `jun tool message` | The messages, as a JSON array, the latest first |
| `jun tool goal [--all \| --state <state>…] [--match <text>]` / `goal <id>` | The [goals](#goal-and-task), as a JSON array, each followed by those under it / a goal with those above it and its tasks |
| `jun tool goal add …` / `goal update <id> …` / `goal delete <id>` | Adds a goal and prints its id / changes it / takes it out. The others print nothing. |
| `jun tool task [--all \| --state <state>…] [--owner <role>] [--project <name>] [--goal <id>] [--match <text>]` / `task <id>` | The tasks, as a JSON array, by their goals / a task, whole, with its goals |
| `jun tool task add …` / `task update <id> …` / `task delete <id>` | Adds a task and prints its id / changes it / takes it out. The others print nothing. |
| `jun tool run [--project <name>] [--dir <path>] [--open] <command…>` | Starts a terminal running the command. Prints its id. |
| `jun tool stop <id\|name\|machine/target>` | Gracefully exits an idle agent (local or remote `<machine>/<pane\|role\|name>`), then ends the terminal or closes the remote pane. Prints nothing. |
| `jun tool join <id>` | Makes the agent in that terminal the caller's lead. Prints nothing. |
| `jun tool leave` | Drops the caller's lead. Prints nothing. |
| `jun tool loop <every> [--dir <path>] <command…>` | Runs the command every interval in a terminal of its own. Prints the loop's id. |
| `jun tool loop` | The loops, as a JSON array |
| `jun tool loop cancel <id>` | Ends the loop and its terminal. Prints nothing. |

Run them as `"$JUN_BIN" tool …`, which works whatever `PATH` and aliases say.

### terminals

```json
[
  {
    "id": 3,
    "name": "Euler",
    "project": "web",
    "dir": "/path/to/web",
    "title": "Fix the login form",
    "agent": "claude",
    "status": "waiting",
    "self": false,
    "lead": 2,
    "timer": { "every": "30m", "next": "2026-11-20T12:30:00+08:00", "text": "Look for new P1 and P2 tickets" }
  }
]
```

| Field | Meaning |
|---|---|
| `id` | The terminal's id, for local commands; omitted for remote `herdr` agents. Ids hold while Jun runs; a new run numbers its terminals anew. |
| `machine` | Remote machine name from `remotes` in `settings.yaml`; omitted for local terminals |
| `pane` | Remote `herdr` `pane_id` (e.g. `w1:p1`); omitted for local terminals |
| `name` | What agents call it, when it has [one](#terminals-update); for remote `herdr` agents, synced from `herdr`'s `isbell_role` token (falling back to the `herdr` handle name); absent otherwise |
| `project` | The project the terminal belongs to |
| `dir` | Its shell's directory |
| `title` | Its title, as the Agents view or its tab shows it |
| `agent` | `claude`, `codex`, `pi` or `agy`, when one runs in it; absent otherwise |
| `status` | `waiting`, `working` or `idle`, as the [Agents](agents-view.md) view shows it; with `agent` only |
| `self` | `true` for the terminal the caller runs in |
| `lead` | The terminal of the agent that [leads](#join-and-leave) it, when one does |
| `timer` | Its [timer](#timers), when it has one: `every`, absent for one that fires once; `next`, when it fires next; `text`, absent for none |

Terminals with closed tabs are listed too: their shells keep running. Terminals whose shell has ended are not.

### terminals update

`terminals update <id>` changes a terminal: its name, its timer, its lead, or any of them. Each option comes once, in any order. Any terminal may change any running one.

`--name <name>` names a terminal, for you and agents to call it by, as in "hand this to Euler" or "what is Euler doing?". `send` and `stop` take the name directly; the other commands take the id from `terminals`.

- **Who**: an agent names itself, which makes the name a [role](#roles); another may name it too, as to bring a role back. A new name takes the place of the one before; `--name ''` drops it.
- **A name** is one line of at most 64 bytes, not a number, without `/`, and no other running terminal's, whatever its case.
- **Shown** in [Agents](agents-view.md#order-and-status), beside the terminal's number, and given as `name` by `terminals` and `watch`.
- **It ends** with the terminal, or when Jun quits; a role stays. A name that is a role also ends when the agent in the terminal does, for the session resumed elsewhere to take it back.

#### Roles

A name is a role: an entity that lasts, and the sessions that took it are its memory. When an agent names its own terminal, Jun records the agent's session as the role's: Claude Code, Codex, Pi and Antigravity CLI give their commands its id, in `CLAUDE_CODE_SESSION_ID`, `CODEX_THREAD_ID`, `PI_SESSION_ID` and `ANTIGRAVITY_CONVERSATION_ID`, and `jun tool` sends it along, with the agent's directory when another than its default (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `PI_CODING_AGENT_DIR`, `ANTIGRAVITY_APP_DATA_DIR`) and Pi's session file (`PI_SESSION_FILE`). A role's name given to another agent's terminal records no session, but makes the terminal that role while it runs: the role is open, and the terminal is led by the running terminal of the role's lead, or by none. That is how a role comes back in the terminal its session was resumed in. Naming a terminal that runs no agent a role's name is refused.

- **Kept** by Jun beside its configuration, read and changed only through `jun tool`. A role lasts while it has a session, across Jun's runs.
- **Renamed**, the agent's session moves to the new role; `--name ''` takes it out. A role with no session left goes, and its name with it.
- **Taken on**: naming a terminal a role's name that no running terminal has makes the agent's session part of that role. Do so to carry a role on, not by chance: look at `roles` first.
- **Resumed**, a session keeps its id: `roles --mine` finds its role, for the agent to take the name back.
- **Lead**: a role reports to another. `join` makes the caller's role report to the role of the terminal joined, none when that terminal's name is no role; `leave` drops it. `terminals update <id> --lead <lead>` and `--no-lead` do the same for another terminal. The latest wins: a role that led the caller's, itself or through others, stops reporting to it. A role with no lead yet that its agent names, in a terminal led by a role's, reports to that role.
- **Open** from when an agent names itself a role until it ends in its shell, or the terminal is renamed. When Jun quits, it updates `open` so only roles currently running an agent in a live terminal stay `open: true`, clearing stale entries.

`roles` lists each role with `name`, `lead` (the role it reports to, if any), `open`, `terminal` (the running one of that name, if any), `timer` (its saved [timer](#timers) definition, if any: `every` and `from`, or `at`, and `text`), `count` (its sessions) and `last`, its latest session: `agent`, `id`, `home` (the agent's directory, when not its default), `dir`, `at`, when it took the role, and `resume`, the shell command that resumes it, as Sessions resumes one, with the settings' `claude.configDirs` command for its directory. `roles <name>` gives that role with its latest `sessions`, the latest first, 20 unless `--limit` says, and `roles --mine` the same for the role of the caller's session, or an empty array. `roles --team <name>` gives that role, then the roles reporting to it; `roles --open` the open roles no running terminal has, each lead before the roles reporting to it.

On startup, Jun automatically restores `open` roles one by one (leads first, spaced 3 seconds apart) in each role's recorded project and directory, re-attaching leads and saved timers once the expected agent starts; a role that fails to start closes its shell and posts a `warn` message linked to `role:<name>`. Set `roles.autoRestore: false` in `settings.yaml` to disable automatic restore. If an agent needs a proxy or custom environment, configure a launcher script or shell function as its `command` in `settings.yaml` so fresh starts and automatic restores run the same way. To bring an offline role back manually, run its `resume` in its `dir` with `jun tool run` and name its terminal once the agent runs (or let the resumed agent take its name back with `roles --mine`).

Jun does not read the sessions: the [jun-tools](#as-a-skill) skill tells an agent where each agent keeps them and how much of them to read.

#### Timers

A timer wakes the agent in a terminal on a schedule, as a lead that looks for new tickets every 30 minutes. Jun only signals it; what it does then is its own to know, from its skill and context.

```sh
"$JUN_BIN" tool terminals update 7 --every 30m --text 'Look for new P1 and P2 tickets'
"$JUN_BIN" tool terminals update 7 --at 15:00 --text 'Check the PR for reviews'
```

- **`--every <every>`** signals the agent every interval, written as `loop`'s: `90s`, `5m` or `1h`, at least `1m`. The first comes one interval on, or at `--at`.
- **`--at <HH:MM>`** signals it once, at the next time the clock reads so, local time: today, or tomorrow once past. With `--every`, it is the first of them.
- **`--text <text>`** follows the signal's tag, one line of at most 500 bytes. The signal is `[jun-timer 30m] <text>`, or `[jun-timer 15:00] <text>` for one that fires once.
- **`--no-timer`** drops the timer, and clears a role's saved timer too. A new timer takes the place of the one before: a terminal has one at most.
- **When**: once it is due, and the agent idle with nothing in its input. A signal missed while the agent works or you type in its input comes once, when it can; then the next is the next slot on its schedule. One that fires once goes from both the terminal and its role.
- **Kept with a role**: when the terminal's name is a [role](#roles), Jun keeps the timer's definition (`every` + `from`, or `at`, and `text`) on the role in `roles.json`, without rewriting the file as periodic ticks fire. When a terminal takes that role again without setting a timer, Jun restores it: a periodic timer picks the next `from + k·every` slot after now (missed ticks during downtime are skipped); a one-shot timer whose `at` has passed fires once when the agent is idle, then clears. If the terminal already carries a timer when taking a role, its timer wins and overwrites the role's. A terminal whose name is not a role has its timer forgotten when the terminal ends or Jun quits.
- **Needs an agent** in the terminal to be set. Jun shows it in [Agents](agents-view.md#layout).

### watch

Runs until Jun quits, printing a line as soon as there is news of an agent:

```json
{"id":3,"name":"Euler","project":"web","agent":"claude","title":"Fix the login form","from":"working","to":"waiting"}
```

| Field | Meaning |
|---|---|
| `id`, `name`, `project`, `agent`, `title`, `lead` | As `terminals` has them. A new name alone is no news: it comes with the agent's next line. |
| `from` | The status before; empty for an agent that is new |
| `to` | The status now; empty for an agent that is gone, or whose terminal closed |

- **It starts** with a line for each agent, `from` empty, so that a change just before it began is not lost.
- **When Jun tells**: Jun reads the agents' status every second. `waiting`, `working`, a new agent and one gone are told at once. `idle` is told once it has held for 3 seconds: agents go idle for a moment between steps, and that is no news.
- **It ends** with status 1 when Jun quits, or when the reader falls too far behind, for Jun never waits for a reader. Run it again to catch up, from a loop for instance.
- **Filter** with `jq`, which needs `--unbuffered` in a pipeline to pass each line on as it comes:

```sh
"$JUN_BIN" tool watch | jq --unbuffered -c 'select(.to == "waiting")'
```

### screen

- Accepts a local terminal `<id>` or a remote `herdr` agent `<machine>/<pane_id|name>` (configured via `remotes` in `settings.yaml`, e.g. `air/w1:p1`).
- The terminal's text with its scrollback, after the blank lines below the cursor: 40 lines by default, 1 to 500 with `--lines`.
- A line the terminal wraps on screen counts as one.
- An agent's text includes what it draws around its messages: frames, status bars and its input box.

### Resources

A resource names something in Jun. `open` and `message --link` take these forms but `role:`, which only `message --link` takes, and `close` all but `project:` and `role:`. `open` and `close` also take the `perspective:` and `peek` of the table below, which are no resources: they depend on where the user is.

| Resource | What it is |
|---|---|
| `terminal:<id>` | A terminal, with the `id` that `terminals` and `watch` give |
| `diff:<id>` | The changes of the branch that terminal is on: the same id |
| `file:<path>` | A file. A relative path starts from the caller's directory |
| `project:<name>` | A project, whatever the case of its name |
| `role:<name>` | A [role](#roles), whatever the case of its name: the terminal it is in, else its sessions to resume |

### open and close

| Target | `open` | `close` |
|---|---|---|
| `terminal:<id>` | Shows the terminal's tab, switching project and perspective as needed, and reopens its tab when it was closed. With `--peek`, an agent's terminal shows in the [peek drawer](agents-view.md#peek) instead, or its tab when that is on screen. | Closes its tab in the current perspective. The shell and agent keep running; use [`stop`](#run-stop-and-loop) to end the terminal. |
| `diff:<id>` | Opens the changes of the branch the terminal is on, as its agent's Review Changes does, in the current perspective. With `--in <perspective>`, first switches to that perspective of the terminal's project, made when there is none. | Closes the Diff of that branch in the current perspective. |
| `file:<path>` | Opens the file in a tab of its own, read-only, wherever it is: see [Files](files.md#files-outside-the-project). Opened again, the file is read again. | Closes its tab in the current perspective |
| `project:<name>` | Switches to the project | — |
| `perspective:<name>` | Switches to the perspective of the current project, made when there is none | Deletes it, as Delete Perspective… does: with terminals in it, Jun asks you to confirm, and prints `waiting for the user to confirm`. A project keeps at least one perspective. |
| `peek` | — | Closes the peek drawer |

- Names match whatever their case.
- The first time a project's repository is asked for, Jun reads its branches and worktrees; `diff:` waits a few seconds for them. When the terminal is in none of the worktrees read, as when its agent made one since, Jun reads them again once.

A review, for instance, takes two calls: `open diff:7 --in Review`, and once you are done, `back`.

### When Jun changes what it shows

`open`, `close`, `back` and `forward` change what you see, so Jun runs them only:

- **For the terminal you are with**: the one shown in the peek drawer, or else the terminal you last focused. Otherwise: `the user is not with you`.
- **While no dialog waits for you**: the command palette, a form, a confirmation, an error or the shortcuts panel. Otherwise: `Jun is waiting for the user`.
- **On another terminal**: a terminal cannot open or close itself (`that is your own terminal`).

Opening another terminal gives it the focus, so you are then with that terminal: the caller's next change is refused until you come back to it.

Exception: `open file:<path>` (or a bare existing file path) does not require you to be with the caller; when you are elsewhere, it opens in the caller's region without moving focus.

### send

- The first argument is a local terminal id (positive integer), a running local terminal's name (case-insensitive; names cannot be numbers or contain `/`), or `<machine>/<pane_id|name>` for an online remote `herdr` agent. Use the name for a named local agent, since terminal ids change across restarts, and the id only when the terminal has no name. If a known role is not running in any terminal, or no running terminal has that name (or multiple remote agents on the same machine share a name), `send` fails without submitting.
- The text goes in as a paste, then Enter, as when you paste a message and submit it: its line breaks stay in one message. Checked with Claude Code 2.1.318, Codex 0.166.0 and Pi 1.5.0.
- With `-`, the text is standard input, for long or multi-line messages. Line breaks at its end go; at most 1 MiB.
- Locally, any agent takes it, whatever it is doing, the caller's own terminal too. A terminal running no agent does not: text there would run as a command. On a remote `herdr` agent, `herdr` refuses `send` while the agent is `waiting` (`agent_blocked`).
- Once sent, Jun waits up to 5 seconds for the agent to work. If it does not by then, `send` prints `sent, not started yet`, still with status 0.
- While the user has typed something in a local agent's input and not submitted it, Enter would submit it with the text. Jun holds the text instead, and submits it once the input is empty, as the user submits or clears it; `send` prints `held: …` at once, with status 0. Texts sent to an agent while others are held follow them, in order. Held texts go if the agent or Jun quits first. Placeholders and suggested prompts, which agents show dim, are not the user's. While texts are held, the agent's terminal shows how many at its bottom right, as `✉ 2 waiting`, and so does its row in [Agents](agents-view.md#layout). For a remote `herdr` agent with text in its input, `send` refuses immediately with status 1 instead of holding.

### message

`message` tells the user something without disturbing them: it appears in [Messages](agents-view.md#messages), in Global.

```sh
"$JUN_BIN" tool message --title 'Asks to open a PR' --kind ask --link terminal:7 'I suggest yes.'
```

- **Who may send**: any terminal of Jun, at any time, whatever the user is looking at. Outside Jun's terminals it is refused.
- **`--title`**: one line, at most 200 bytes. With a title, the text may go.
- **`--kind`**: `ask` when the user has something to do, `warn`, `done`, or `info`, the default. It gives the message its icon and color.
- **`--link`**: the [resource](#resources) it is about, where a click takes the user. Jun tells the project from it, so a loop reporting on every agent gives only this. Without it, the message is plain news: no tag, and a click does nothing.
- **A resource that does not exist** is status 1, and shows nothing: the terminal, file or project, or a terminal in no worktree for `diff:`. `peek` and `perspective:` are not for messages.
- **The text**: with `-`, standard input. Line breaks at its end go; at most 4 KiB.
- **The sender**: the role of the caller's terminal, if its name is one, shows as `from` and before the tag.
- **A terminal that is a role**: `terminal:<id>` of a terminal whose name is a role is kept as `role:<name>`, which outlives the terminal: a click goes to the terminal the role is in then, or offers to resume it. `message` lists it as `role:<name>`.
- **How long it stays**: across Jun's runs. A terminal's id does not last, so a link to another terminal, or a `diff:`, ends with the run, and never points at another terminal. What asks or warns stays until it is done; the rest stays a week from its last reply, the latest 500 at most, then goes to `archive/messages-<month>.jsonl` beside [`config.json`](configuration.md).
- **Its id**: `message` prints it. Jun shows it as `M12`; the commands take `12`.
- **`--task`**: the [task](#goal-and-task) the message is about, by its id. A task that does not exist is status 1. `message update <id> --task <id>` sets it later.

#### Updating a message

`message update` changes what the user sees of a message: its kind, a reply below it, or both, at least one of them.

```sh
"$JUN_BIN" tool message update 12 --kind done 'You agreed; it goes on.'
"$JUN_BIN" tool message update 12 'PR #53 is open, the tests pass.'
"$JUN_BIN" tool message update 12 --kind done
```

- **`ask` means the user has something to do, and `warn` something to look at**, so either becoming `done` tells them it is handled: make it `done` once they have answered. Until then Messages lists it above the rest and counts it in its title.
- **A task ending**, `done` or `dropped`, makes the asks and warnings about it (`--task`) `done`, with no reply. They stay `done` if the task opens again.
- **A reply** has its own time, and moves the message to the top of its kind. A new kind alone leaves the message where it is among its kind.
- **The text**: as for `message`. A message keeps its last 50 replies.
- **Who may update**: any terminal of Jun, whoever sent the message. Outside Jun's terminals it is refused.
- **A message that does not exist** is status 1, as is one Jun no longer keeps.

#### Deleting a message

`message delete` takes a message out of Messages, for one sent by mistake or by a loop gone wrong. The user only reads Messages: deleting is the agents'.

```sh
"$JUN_BIN" tool message delete 12
```

- **A matter handled is no mistake**: make its message `done`, for the user to read, rather than deleting it.
- **Its number** is not given again: the next message still gets the next number, and `update` or `delete` of `12` is then status 1, as for a message that does not exist.
- **Only the message goes**: the terminal, Diff, file or project it links to stays as it was, and so does its task.
- **Who may delete**: any terminal of Jun, whoever sent the message. Outside Jun's terminals it is refused.

#### Reading messages back

`message` with nothing after it lists them, for instance to find what still waits for the user:

```sh
"$JUN_BIN" tool message | jq -c '.[] | select(.kind == "ask")'
```

```json
[
  {
    "id": 12,
    "time": "2026-11-05T19:30:00+08:00",
    "kind": "done",
    "title": "Asks to open a PR",
    "text": "I suggest yes.",
    "project": "web",
    "link": "terminal:7",
    "replies": [
      { "time": "2026-11-05T19:32:00+08:00", "text": "You agreed; it goes on." }
    ]
  }
]
```

`link` is as `--link` takes it; `title`, `text`, `project`, `link` and `replies` are absent when there are none.

### goal and task

Goals and tasks are what the user means to get done, kept in `goals.json` beside the [layout file](configuration.md), across Jun's runs. A goal is a tree of what and why: each serves the goal above it, if any. A task is a piece of one goal, followed by one role. Agents read and change them here; the user tells an agent what to change.

```sh
"$JUN_BIN" tool goal add --outcome 'Agents use goals in Jun' --period 2026-W48 'Goals and tasks'
"$JUN_BIN" tool task add --goal 3 --owner Gauss 'Write the model and the tools'
"$JUN_BIN" tool task update 8 --owner Gauss --state doing
"$JUN_BIN" tool task 8 | jq '.goals[].title'
```

- **Ids**: Jun shows a goal as `G3` and a task as `T8`; the commands take `3` and `8`. An id is never given again, even once its goal or task is gone, so `T8` in a document or a commit stays that task.
- **Order**: goals of one parent come in the order of their importance, tasks of one goal in the order to do them. `--rank <n>` places one among its siblings, from 1; moved to another goal or parent, it goes last there unless `--rank` says.
- **A goal** has a `title` and an `outcome`, one line each, at most 200 and 500 bytes: what counts as done. Optional: `--text`, at most 4 KiB, with `-` for standard input; `--link`; `--due`, a date as `2026-11-28`; `--period`, the user's plan for it: a month as `2026-11`, an ISO week as `2026-W48` or a day as `2026-11-23`. Its `state` is `open`, `done` or `dropped`: whoever judges the outcome sets it, not its tasks.
- **A task** has a `goal` and a `title`. Optional: `--outcome`, `--text`, `--link`, `--owner`, a role's name as [roles](#roles) lists them, and `--project`, the caller's unless given. Its `state` is `todo`, `doing`, `done` or `dropped`.
- **Priority**: `--priority P0`, `P1` or `P2` says how much a task matters beside the others, whatever their goals: `P0` urgent, `P1` important, `P2`, the default, as the rest. A task gives `priority` only as `P0` or `P1`.
- **Details** go elsewhere: `--link` takes `file:<path>` or `project:<name>`, the [resources](#resources) that last; a text longer than 4 KiB is refused, for it to go in that file.
- **Taking a task**: `task update <id> --owner <your name> --state doing`, in so many words.
- **Times**: Jun keeps them. `createdAt`; `startedAt`, when it first became `doing`; `endedAt`, when it became `done` or `dropped`, cleared when it opens again. `todo` starts it over. A goal has `createdAt` and `endedAt`.
- **Sessions**: an agent that adds or changes a task is recorded in its `sessions`, once a session, with its role then, from its variables as a name is. `task <id>` gives each with `resume`, the command that resumes it, as [roles](#roles) does: the way back to who did what.
- **`''`** clears an optional field: `--link ''`, `--owner ''`. `goal update --parent 0` makes a goal a top one.
- **Taking out**: `goal delete` only a goal with no goals or tasks under it, `task delete` only a task still `todo`. Drop any other, for its history to stay.
- **Who may change them**: any terminal of Jun. Outside Jun's terminals it is refused.

#### Reading goals and tasks

`goal` and `task` list the open goals and the tasks not ended: `--all` lists them all, `--state` those in the states given, again for more. The other options narrow the list, all together: `--owner` and `--project`, whatever their case; `--goal <id>`, that goal's tasks and those of the goals under it; `--match <text>`, in the title, outcome or text, whatever its case. A list leaves out a task's `text` and `sessions`; `task <id>` has them.

```sh
"$JUN_BIN" tool task --owner Gauss
"$JUN_BIN" tool task --all | jq -c '.[] | select(.endedAt >= "2026-11-24")'
```

`goal <id>` and `task <id>` give an object: `goals`, the goal and those above it, the top one first, and `tasks`, the goal's own or the one task.

```json
{
  "goals": [
    { "id": 3, "title": "Goals and tasks", "outcome": "Agents use goals in Jun", "period": "2026-W48", "state": "open", "createdAt": "2026-11-24T10:00:00+08:00" }
  ],
  "tasks": [
    {
      "id": 8, "goal": 3, "title": "Write the model and the tools", "project": "jun", "owner": "Gauss", "state": "doing",
      "createdAt": "2026-11-24T10:05:00+08:00", "startedAt": "2026-11-24T10:06:00+08:00",
      "sessions": [
        { "role": "Gauss", "agent": "claude", "id": "4f6e2a10-…", "dir": "/Users/me/work/jun", "at": "2026-11-24T10:05:00+08:00", "resume": "claude --resume 4f6e2a10-…" }
      ]
    }
  ]
}
```

Absent fields have no value. Jun reads `goals.json` at startup only: quit it before editing the file by hand. A file it cannot read is left as it is and reported, and changes then last while Jun runs.

### run, stop and loop

`run` and `loop` start a command in a terminal of the caller's project, in `--dir`, by default the caller's current directory. The terminal has no tab: `open terminal:<id>` shows it, and `terminals` lists it. `stop` is the counterpart to `run`: it ends a terminal cleanly instead of only closing its tab (`close terminal:`).

- **`run --project <name>`** starts the terminal in that project instead, whatever the case of its name, in the project's directory unless `--dir` says otherwise. A project that does not exist is status 1.
- **A terminal an agent runs** has that agent as its [lead](#join-and-leave). One that a shell or a loop runs has none.

- **The command**: the words after the options, joined by spaces into one command line, as `ssh` joins them. Quote a command whose own quotes must stay: `run 'git commit -m "a b"'`.
- **run** types the command into a new shell, as if you had, so your shell's configuration applies; the shell stays once the command ends. `run codex` starts Codex there. With `--open`, the terminal shows in a tab, focused, under the same rules as `open`.
- **stop `<id|name|machine/target>`** ends a terminal cleanly, taking a local terminal id, a running local terminal's name (case-insensitive), or `<machine>/<pane_id|name>` for a remote `herdr` agent (required).
  - **Idle agent**: sends its exit command (`/exit` for Claude Code and Antigravity CLI, `/quit` for Codex and Pi) so its session is saved cleanly (and locally its role becomes offline), waits up to 8 seconds for the agent to leave the foreground, then closes the local shell or remote `herdr` pane so no empty shell stays behind. It never force-kills an agent: if the agent does not exit in time, `stop` returns status 1 and leaves the terminal or remote pane alive to inspect with `screen`.
  - **Refused**: when the agent is `working` or `waiting`, has text in its input box or held messages waiting to be sent, is already stopping, or is a loop (use `loop cancel <id>`).
  - **Plain local shell** (no agent): ends the shell directly.
- **loop** runs the command again and again, each run the interval after the one before ends, so that runs never overlap. The interval is written as `90s`, `5m` or `1h`, at least `1m`.
  - It runs with `$SHELL -l -c`, as a script runs: your login files apply, not `.zshrc`. Write absolute paths, or `"$JUN_BIN"`.
  - Each run shows in the loop's terminal with its time and exit status.
  - A loop's id is its terminal's, for `screen` and `open` too.
- **Kept across runs**: Jun saves running loops in `loops.json` beside [`config.json`](configuration.md) (without terminal ids) and restarts them in their project and directory when Jun starts. If a saved loop's project is missing, Jun reports an error and leaves the entry in `loops.json` untouched.
- **Ending a loop**: `loop cancel <id>`, Control-C, or ending its terminal while Jun runs removes it from `loops.json`. Quitting Jun leaves saved loops untouched.

Jun runs what it is asked: a loop may run `run`, or start another loop. A loop that sends to an agent wakes it as `send` does:

```sh
"$JUN_BIN" tool loop 10m "$JUN_BIN" tool send 7 "'How is it going? Report anything blocking you.'"
```

`send` presses Enter whatever the agent shows, so a loop that may meet a question should check the agent's `status` first. To wake an agent on a schedule, a [timer](#timers) does that, idle only; a loop is for commands.

### loop

```json
[
  {
    "id": 12,
    "every": "10m",
    "command": "/path/to/jun tool send 7 'How is it going?'",
    "project": "web",
    "dir": "/path/to/web"
  }
]
```

### join and leave

An agent can lead others: hand them work, follow them and answer them. Jun records which agent leads which terminal, and shows it in [Agents](agents-view.md#order-and-status); what leading means is up to the agents.

- **A lead comes** from `run`, for the terminal an agent starts, or from `join <id>`, which a terminal calls to be led by the agent in terminal `<id>`, as a session you started yourself and hand over does.
- **One lead at a time**: a join takes the place of the lead before.
- **Refused**: a terminal running no agent, the caller's own, and a terminal the caller leads, however far down.
- **It ends** with `leave`, or when either terminal ends. The terminals the ended one led then have no lead, not the one above it. Leads last until Jun quits.
- **A lead follows its own** with `lead` in `terminals` and `watch`:

```sh
"$JUN_BIN" tool watch | jq --unbuffered -c "select(.lead == $JUN_TERMINAL)"
```

## Environment

Jun sets these in each of its terminals:

| Variable | Value |
|---|---|
| `JUN_API` | The socket of the Jun that runs the terminal. The commands try no other: without it they fail. |
| `JUN_BIN` | Jun's executable |
| `JUN_TERMINAL` | The terminal's id, for reference |

Jun tells which terminal a caller runs in by its processes, as macOS reports them, not by `JUN_TERMINAL`.

- **The socket**: `jun.sock`, beside the [configuration file](configuration.md).
- **Who can connect**: only your user.
- **Another Jun**: while a Jun serves the socket, another one with the same configuration file serves no tools, and says so. A socket left by a Jun that ended is replaced.
- **Outside Jun's terminals**: the read-only commands work from anywhere with `JUN_API` set, for instance to debug, and then `self` is `false` everywhere. Changes are refused (`caller is not a terminal of this Jun`).
- **A Jun in another's terminal**: its terminals reach it, not the outer Jun. A program there that points `JUN_API` at the outer Jun by hand counts, for the outer Jun, as running in the terminal the inner Jun was started from, as its processes descend from that terminal's shell.

## Exit status

| Status | Meaning |
|---|---|
| 0 | Done |
| 1 | Refused, or Jun did not answer or cannot be reached; the reason goes to standard error |
| 2 | Usage error |

## In a sandbox

The commands connect to a Unix socket, which some agents' sandboxes block:

| Agent | Socket in its sandbox |
|---|---|
| Claude Code | Reached, with the sandbox's defaults |
| Codex | Blocked in `read-only` and `workspace-write` (`connect: operation not permitted`). Approve running the command outside the sandbox, or allow commands network access in `~/.codex/config.toml`: `network_access = true` under `[sandbox_workspace_write]`. |
| Pi | Reached: Pi runs commands without a sandbox |
| Antigravity CLI (`agy`) | Blocked in its default sandbox (`connect: operation not permitted`). Approve running the command outside the sandbox. |

Checked with Claude Code 2.1.318, Codex 0.166.0, Pi 1.5.0 and Antigravity CLI 1.5.23.

## A directory named tool

`jun tool` runs the tools. To open a directory named `tool` as a project, write `jun ./tool`.

A tool command without `tool`, such as `jun open file:x.md`, exits with status 2 and prints the command to run instead, unless a directory or file of that name is in the working directory.
