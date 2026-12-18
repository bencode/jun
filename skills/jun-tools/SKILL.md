---
name: jun-tools
description: Work with the other agents and terminals of Jun, the terminal workspace, through "$JUN_BIN" tool. List Jun's terminals and the status of the Claude Code, Codex, Pi and Antigravity CLI (agy) agents in them; read a terminal's screen; send a message to another agent; tell the user something; show the user a terminal, a file or a branch's changes; run a command in a new terminal; run one on a schedule; read a review the user points to. Use for tasks involving another agent or terminal in Jun, including diagnosing missing JUN_* variables.
---

# Jun tools

Jun runs agents in terminals. `jun tool` lets a program in one of them see the others and act on them. Jun gives the tools only: how you use them is up to your task and the user's instructions. To work as a team does in Jun, handing out work, asking the user to decide and reporting, follow the `jun-workflow` skill.

## Before you start

- Jun sets `JUN_API`, `JUN_BIN` and `JUN_TERMINAL` in each of its terminals. Commands need `JUN_API` and `JUN_BIN` in their execution environment.
- Always run `"$JUN_BIN" tool …`, which works whatever `PATH` says.
- `"$JUN_BIN" tool help` is the full reference. Read it when an option or output is unclear, rather than guessing.
- In Codex's and Antigravity CLI's (`agy`) default sandboxes, the socket is blocked (`connect: operation not permitted`). Claude Code and Pi reach it.
  - Codex: ask to run the command outside the sandbox.
  - `agy`: a command that matches a rule in `permissions.allow` of its `settings.json` runs again outside the sandbox by itself: do not ask. A rule matches the command as written: a variable, `$(…)` or a pipe can keep it from matching. Run a command no rule takes with `BypassSandbox: true`.
- Exit status: 0 done, 1 refused or Jun unreachable (the reason is on standard error), 2 usage error.

### When the variables are missing

Your commands may run outside the terminal your session is in, as the commands of Codex's shared background server do: `JUN_API`, `JUN_BIN` and `JUN_TERMINAL` are missing there. Do not guess them, and do not stop at saying they are missing. Ask the user, in their language, to run this in the Jun terminal your session is in and paste what it prints:

```sh
env | grep JUN_
```

Then set all three for each command, quoting paths with spaces, and check with `terminals`:

```sh
export JUN_API='<JUN_API>' JUN_BIN='<JUN_BIN>' JUN_TERMINAL=<JUN_TERMINAL>
"$JUN_BIN" tool terminals
```

Jun knows a caller by its processes. A caller in none of its terminals is taken to be the terminal `JUN_TERMINAL` names, so `self` and `open` work as in that terminal. If it prints nothing, their terminal is not one of Jun's: tell them so.

When a command fails, its error says what to do next: follow it.

## Commands

| Command | Does |
|---|---|
| `terminals` | Jun's local terminals and online remote `herdr` agents as JSON: `id` (local), `machine` & `pane` (remote), `name` (synced from `herdr`'s `isbell_role` when present, else `herdr` handle), `project`, `dir`, `title`, `agent` (`claude`, `codex`, `pi`, `agy`), `status`, `self`, `lead`, `timer` |
| `terminals update <id> --name <name>` | Names that terminal, for the user and agents to call it by; `--name ''` drops the name. Naming your own terminal gives the role of that name your session |
| `terminals update <id> --lead <id>` / `… --no-lead` | Makes the agent in the second terminal that terminal's lead, as `join` does for you / drops its lead, as `leave` does |
| `roles` / `roles --mine` / `roles <name> [--limit <n>]` | The roles as JSON: `name`, `lead`, `open`, `terminal`, `count`, `last` / the role of your session / that role with its latest `sessions`, 20 unless `--limit` says |
| `roles --team <name>` / `roles --open` | That role, then the roles reporting to it / the open roles no running terminal has, leads first |
| `terminals update <id> --every <every> \| --at <HH:MM> [--text <text>]` / `… --no-timer` | Sets that terminal's timer, which signals its agent on a schedule, or drops it |
| `watch` | Runs until Jun quits: agents' status as it changes, a JSON line each with `id`, `project`, `agent`, `title`, `lead`, `from`, `to` |
| `screen <id\|machine/target> [--lines N]` | The last N lines of a terminal's or remote agent's text, scrollback included (default 40, at most 500) |
| `send <id\|name\|machine/target> <text>` / `… -` | Submits the text to the agent (by local running name, local id, or remote `<machine>/<pane\|role\|name>`), as pasted then Enter; `-` reads standard input |
| `open terminal:<id> [--peek]` | Shows that terminal to the user: its tab, or the peek drawer |
| `open diff:<id> [--in <perspective>]` | Opens the changes of the branch that terminal is on |
| `open file:<path>` | Opens the file in a tab, read-only, wherever it is; opened again, reads it again |
| `open project:<name>` / `open perspective:<name>` | Switches the user's project or perspective |
| `close terminal:<id>` / `close diff:<id>` / `close file:<path>` / `close peek` | Closes what `open` opened; a terminal's shell and agent keep running (use `stop` to end a terminal) |
| `close perspective:<name>` | Deletes the perspective; with terminals in it, Jun asks the user to confirm |
| `back` / `forward` | Steps through where the user has been |
| `message [--title <t>] [--kind ask\|warn\|done\|info] [--link <resource>] <text>` / `… -` | Tells the user, in Messages in Global, without disturbing them, and prints the message's id; `-` reads standard input, and with a title the text may go |
| `message update <id> [--kind <kind>] [--task <id>] [<text>]` / `… -` | Changes the message's kind or task, adds the text as a reply, or any of them |
| `message delete <id>` | Takes the message out of Messages, for one sent by mistake; its number is not given again |
| `message` | The messages as JSON, the latest first: `id`, `time`, `kind`, `title`, `text`, `project`, `link`, `task`, `replies` |
| `goal [--all \| --state <state>…] [--match <text>]` / `goal <id>` | The user's goals as JSON, each followed by those under it / a goal with those above it and its tasks |
| `goal add [--parent <id>] --outcome <outcome> [--due <date>] [--period <period>] [--link <resource>] [--text <text>\|-] <title>` | Adds a goal; prints its id |
| `goal update <id> […] [--rank <n>] [--state open\|done\|dropped]` / `goal delete <id>` | Changes a goal, with the options of `add` and `--title` / takes out one nothing is under |
| `task [--all \| --state <state>…] [--owner <role>] [--project <name>] [--goal <id>] [--match <text>]` / `task <id>` | The tasks as JSON, by their goals / a task, whole, with its goals and the `sessions` that touched it |
| `task add --goal <id> [--owner <role>] [--project <name>] [--priority P0\|P1\|P2] [--outcome <o>] [--link <resource>] [--text <text>\|-] <title>` | Adds a task to a goal; prints its id |
| `task update <id> [--state todo\|doing\|done\|dropped] [--priority P0\|P1\|P2] [--owner <role>] [--goal <id>] […] [--rank <n>]` / `task delete <id>` | Changes a task / takes out one still to do |
| `run [--project <name>] [--dir <path>] [--open] <command…>` | Starts a terminal running the command, in your project or the one named; prints its id |
| `stop <id\|name\|machine/target>` | Gracefully exits an idle agent (local or remote `<machine>/<pane\|role\|name>`), then ends the terminal or closes the remote pane |
| `join <id>` / `leave` | Makes the agent in that terminal your lead / drops your lead |
| `loop <every> [--dir <path>] <command…>` | Runs the command every interval (at least `1m`) in a terminal of its own; prints the loop's id |
| `loop` / `loop cancel <id>` | Lists the loops as JSON / ends one |

Ids are terminal ids, the same for every command. They last while Jun runs. Goals and tasks have their own ids, which last: see **Work toward goals**.

## Status

`status` comes with `agent`:

- `waiting`: the agent asks the user something, such as a permission or a choice, or Claude Code shows a notice that waits for Enter.
- `working`: it is busy.
- `idle`: nothing runs. Idle does not tell done from stuck or from a question asked in its reply: read its `screen`.

## Reaching someone

| To | Use |
|---|---|
| Answer the user you are talking with | Your reply; what waits on them goes in Messages too, as `jun-workflow` says |
| Tell the user something they are not here to read | `message`, or your lead, as `jun-workflow` says |
| Show the user something they asked to see | `open`, which works only while they are with you |
| Have another agent do something | `send` |

## Common work

**Find an agent.** Run `terminals` and pick by `name`, `project`, `dir`, `title` and `agent`. `self: true` is your own terminal. When the user calls an agent by name, as in "what is Euler doing?" or "hand this to Euler", `send` and `stop` take the name directly; the other commands take its `id` from `terminals`. The agents it leads are those whose `lead` is its `id`.

**Name yourself.** A name is a role: it lasts, and the sessions that took it are its memory. When you name your own terminal, Jun records your session as the role's, from the variable your agent gives your commands (`CLAUDE_CODE_SESSION_ID`, `CODEX_THREAD_ID`, `PI_SESSION_ID` or `ANTIGRAVITY_CONVERSATION_ID`). When the user or your lead asks you to name yourself:

1. `roles --mine`. A role there is yours, as when your session was resumed: take its name back. When it has a `lead` and a terminal in `terminals` has that name, `join` it.
2. Otherwise `roles` and `terminals` show the names taken. Pick one that is neither, from the theme you were given if any.
3. A role's name that no running terminal has takes that role on: your session joins its memory. Do so only when the user or your lead asks you to carry that role on, and then read its memory first, as below.

```sh
"$JUN_BIN" tool roles --mine | jq -r '.[0].name // empty'
"$JUN_BIN" tool terminals update "$JUN_TERMINAL" --name Euler
```

A name is one line of at most 64 bytes, not a number, without `/`, and no other running terminal's, whatever its case. Renamed, your session moves to the new role; `--name ''` takes it out. A role with no session left goes. When you end, your terminal gives the name up, for your session to take it back when resumed.

Your role keeps its lead: `join` makes the role of the terminal you join your role's lead, and `leave` drops it. A role is `open` from when you name yourself until you end; one still open after Jun quit was at work then.

**Name another agent.** A name you give another terminal lasts while it runs. A role's name, given a terminal once `terminals` shows its `agent`, makes it that role: the role is open, and Jun leads the terminal as the role is led. Only the agent naming itself adds its session to the role's memory: for a new role, ask the agent to name itself, with the name if the user chose one:

```sh
id=$("$JUN_BIN" tool run --project web claude)
"$JUN_BIN" tool send "$id" 'Name yourself Euler, as jun-tools says.'
"$JUN_BIN" tool terminals update 9 --lead 4     # terminal 4 now leads terminal 9
```

**Read a role's memory.** `roles <name> --limit 3` gives its latest sessions, the latest first: `agent`, `id`, `home`, `dir` and `at`, when it took the role. Find each one's file by its id, in its `home` when it has one, else the agent's default directory:

| Agent | Default directory | File in it |
|---|---|---|
| `claude` | `~/.claude` | `projects/*/<id>.jsonl` |
| `codex` | `~/.codex` | `sessions/*/*/*/rollout-*-<id>.jsonl` |
| `pi` | `~/.pi/agent` | `sessions/*/*_<id>.jsonl` |
| `agy` | `~/.gemini/antigravity-cli` | `brain/<id>/.system_generated/logs/transcript.jsonl` |

Read the end of the latest: its last prompts and replies say what the role was doing. Sessions can be long and a role can have many: do not read whole files or every session. Go further back only for something you look for, choosing by `dir` and `at` with a larger `--limit`.

**Bring roles back.** Jun does not resume roles itself; do it when the user asks. Each session in `roles` has `resume`, the command that resumes it, and `dir`, where it ran.

- **A role**: run its latest session's `resume` in its `dir`, in the project the user names or the one `terminals` shows for that `dir`. Once `terminals` shows its `agent`, give the terminal the role's name: the session is already the role's, and Jun leads it as the role is led. The agent need do nothing.
- **A team**: `roles --team <lead>`. Bring the lead back first, then the others, for them to find their lead running.
- **All that was open**: `roles --open` lists the open roles no terminal has, leads first: bring each back in that order. Ask the user before starting many. It also lists roles that stopped long ago: after a restart, bring back the roles saved before it, as `jun-workflow` says.

```sh
r=$("$JUN_BIN" tool roles Darwin --limit 1)
id=$("$JUN_BIN" tool run --project web --dir "$(jq -r '.[0].last.dir' <<<"$r")" "$(jq -r '.[0].last.resume' <<<"$r")")
until [ -n "$("$JUN_BIN" tool terminals | jq -r ".[] | select(.id == $id) | .agent // empty")" ]; do sleep 2; done
"$JUN_BIN" tool terminals update "$id" --name Darwin
```

A role you start reports to you until you name it, which gives it its role's lead, or none. Codex otherwise runs in its shared background server, whose commands get the variables of the terminal that started it: append `--no-daemon` to a Codex `resume` for its commands to find their own terminal.

**See how it is going.** `screen <id> --lines 80` (or `screen <machine>/<pane|name> --lines 80` for a remote `herdr` agent). The text includes the agent's frames, status bar and input box; its last reply is near the bottom.

**Hand it work or a message.** Address a named local agent by its name (case-insensitive) — terminal ids change across restarts, so use an id only when the terminal has no name. Address an online remote `herdr` agent as `<machine>/<pane_id>` or `<machine>/<name>` (e.g. `air/w1:p1`). If the name is not running (or matches multiple panes on that remote machine), `send` fails without sending.

```sh
"$JUN_BIN" tool send Euler 'Run the tests and fix what fails, then summarize the changes.'
printf '%s\n' "$long_message" | "$JUN_BIN" tool send Euler -
"$JUN_BIN" tool send air/w1:p1 'Summarize the current branch.'
```

- `send` prints nothing once the agent works, or `sent, not started yet` if it has not in 5 seconds: check its `screen`.
- Locally, `held: …` means the user is typing in that agent's input: Jun submits the text once they submit or clear theirs. Do not send it again. On a remote `herdr` agent with text in its input, `send` refuses immediately with an error instead of holding.
- Line breaks stay in one message. Use `-` for long or multi-line text.
- Afterwards, check `terminals` for its status, then `screen` for its answer. Trust what the screen shows over what the agent says it did.

**Show the user something.**

```sh
"$JUN_BIN" tool open diff:7            # the changes on terminal 7's branch
"$JUN_BIN" tool open file:report.md    # a file, from your directory or any other
"$JUN_BIN" tool open terminal:7 --peek # a terminal, in the peek drawer
```

**Tell the user something.** `message` shows it in Messages in Global, for the user to read when they look. Any terminal may send one at any time. Messages last across Jun's runs; the user only reads them, and agents change them.

- `--title`: what happened, in one line of at most 200 bytes.
- The text: what the user needs beyond that, at most 4 KiB.
- `--kind` gives it its icon: `ask` when the user has something to do, `warn`, `done`, or `info`, the default.
- `--link` names what it is about, as `open` does: `terminal:<id>`, `diff:<id>` with the same id from `terminals`, `role:<name>`, `file:<path>` or `project:<name>`. Jun tells the project from it, and a click takes the user there, peeking an agent. A resource that does not exist is an error and shows nothing.
- A terminal whose name is a role is kept as `role:<name>`, and `message` lists it so: a click finds the role's terminal, or offers to resume it, after a restart too. Other terminals and `diff:` links end with the run. Your role shows as the sender, `from`.

Give `--link` whenever the message is about something: without it, the message is plain news, which takes the user nowhere. That holds for your own work too: `$JUN_TERMINAL` is your terminal's id.

```sh
"$JUN_BIN" tool message --title 'Asks to open a PR' --kind ask --link terminal:7 'I suggest yes.'
"$JUN_BIN" tool message --title 'Parser fix ready to review' --kind done --link "diff:$JUN_TERMINAL"
"$JUN_BIN" tool message 'The nightly run failed: 2 tests, both in the parser.'
printf '%s\n' "$long_message" | "$JUN_BIN" tool message --link "file:report.md" -
```

**Follow a message up.** `message` prints the id; the user sees `12` as `M12`, and may call it that. Messages lists asks and warnings above the rest and counts them in its title until they are `done`. A task becoming `done` or `dropped` makes the asks and warnings about it `done` for you. `message update` with a text adds it as a reply, which moves the message to the top of its kind. Any terminal may update any message. Delete only one sent by mistake, such as a wrong link or a loop that repeated itself; a matter handled stays, as `done`, for the user to read. A deleted message's number is not given again.

```sh
"$JUN_BIN" tool message update 12 --kind done 'You agreed; it goes on.'
"$JUN_BIN" tool message update 12 'PR #53 is open, the tests pass.'
"$JUN_BIN" tool message delete 13                                 # sent by mistake
"$JUN_BIN" tool message | jq -c '.[] | select(.kind == "ask")'    # what still waits for the user
```

**Read a review.** The user may give you the path of a review: a JSON file of what they noted on a branch's changes and files. Read it as context for what they ask: a review alone asks for nothing, and they say what to do with it.

- `source` is the branch, `head` its commit, and `doneAt` is set once the user finished the review.
- Each of `notes` has the user's `text`, and in `anchor` where it was made: `path`, from the repository's top level, or from `source` when that is a directory; `lines` as `first` and `last`, from 1; `quote`, the text there; `head`.
- `side` `old` is on what the comparison in `diff` removed: those lines are of the base, not the file now.
- `uncommitted` says the text was not committed, so `head` does not hold it.
- Lines move: look for `quote`, and trust it over `lines`.

**Work toward goals.** The user's goals are a tree of what and why, kept across Jun's runs; a task is a piece of one goal, followed by one role. Jun shows them as `G3` and `T8`, and the commands take `3` and `8`; the user may say either. Goals of one parent come in the order of their importance, tasks of one goal in the order to do them.

- **What you work for**: `task <id>` gives the task, then in `goals` its goal and those above it, the top one first. Each goal's `outcome` says when it is done.
- **Your tasks**: `task --owner <your name>`; `task` alone lists the ones not ended. A list leaves out `text` and `sessions`.
- **Taking one**: `task update <id> --owner <your name> --state doing`. When its outcome holds, `--state done`; given up, `--state dropped`. Jun keeps the times.
- **Priority**: `--priority P0` when the user says a task is urgent, `P1` when important; `P2`, the default, for the rest. It holds across goals; `--rank` orders a goal's tasks.
- **Breaking a goal into tasks**: `task add --goal <id> --owner <member's name> '<title>'`, then `--rank` to order them.
- **A message about a task**: `message --task <id> …`.
- **Details** go in a file: `--link file:<path>`; a text has at most 4 KiB.
- Jun records each agent session that adds or changes a task in its `sessions`, with its role, for anyone to follow the work back.

Who creates goals and tasks, and who ends them, is in `jun-workflow`.

```sh
"$JUN_BIN" tool task 8 | jq -r '.goals[] | "G\(.id) \(.title): \(.outcome)"'
"$JUN_BIN" tool task update 8 --owner Euler --state doing
"$JUN_BIN" tool message --title 'Asks to open a PR' --kind ask --task 8 --link "terminal:$JUN_TERMINAL"
```

**Start another agent or a job.**

```sh
"$JUN_BIN" tool run --dir ../api codex
"$JUN_BIN" tool run --project api codex     # in another project, in its directory
"$JUN_BIN" tool run 'make test 2>&1 | tail -20'
```

The new terminal belongs to your project, or the one named, and has no tab: follow it with `screen <id>`, or pass `--open` to show it to the user.

**Stop an agent or terminal.** `stop <id|name|machine/target>` pairs with `run` and ends the terminal cleanly (unlike `close terminal:<id>`, which only hides the tab while the shell and agent keep running):

```sh
"$JUN_BIN" tool stop Euler
"$JUN_BIN" tool stop 14
"$JUN_BIN" tool stop air/w1:p1
```

- For an `idle` agent (local or remote `<machine>/<pane_id|name>`), Jun sends its exit command (`/exit` for Claude Code and `agy`, `/quit` for Codex and Pi) so its session is saved (and locally its role goes offline), waits up to 8 seconds for the agent to exit, then ends the local shell or closes the remote pane leaving no empty shell.
- It never force-kills an agent: if the agent does not exit in time, `stop` fails with status 1 and leaves the terminal open to inspect with `screen`.
- Refused when the agent is `working` or `waiting`, has a user draft in its input or held messages waiting to be sent, or when the terminal is a loop (use `loop cancel <id>`). Ends a plain local shell directly.

**Lead other agents.** The agents you start with `run` have you as their `lead`; in Agents, Jun lists them under you. Follow just yours:

```sh
"$JUN_BIN" tool terminals | jq -c ".[] | select(.lead == $JUN_TERMINAL)"
"$JUN_BIN" tool watch | jq --unbuffered -c "select(.lead == $JUN_TERMINAL)"
```

A session the user started and hands to you joins you itself: when the user tells you to work for terminal 3, run `join 3`. `leave` ends it; so does either terminal ending. A lead is a mark, not a lock: anyone may still `send` to your agents. To lead a team, hearing when its agents wait or seem stuck, follow the `jun-lead` skill.

**Hear of changes as they happen.** For an event, use `watch`, not a short loop:

```sh
"$JUN_BIN" tool watch | jq --unbuffered -c 'select(.to == "waiting")'
```

It starts with a line for each agent, `from` empty. `idle` comes after it has held for 3 seconds, the rest at once. When Jun quits or the reader falls behind, it ends with status 1: run it again.

**Wake on a schedule.** A timer signals the agent in a terminal, yours or another's, every interval or once, when it is idle with nothing in its input: a signal missed while it works comes once, when it is done. Give it a text that says what to do, to know it after your context is compacted.

```sh
"$JUN_BIN" tool terminals update "$JUN_TERMINAL" --every 30m --text 'Look for new P1 and P2 tickets and hand them out'
"$JUN_BIN" tool terminals update "$JUN_TERMINAL" --at 15:00 --text 'Check the PR for reviews'   # once, the next 15:00
"$JUN_BIN" tool terminals update "$JUN_TERMINAL" --no-timer
```

A message that starts `[jun-timer 30m]` or `[jun-timer 15:00]` is that signal, from a timer you or another agent set, not the user: do what its text says. A terminal has one timer at most; a new one replaces it. `timer` in `terminals` shows `every`, `next` and `text`. Timers end with the terminal, or when Jun quits.

**Check in on a schedule.** For a command on a schedule, or a check before a send, use a loop:

```sh
tick='[ "$("$JUN_BIN" tool terminals | jq -r ".[] | select(.id==7) | .status")" = idle ] && "$JUN_BIN" tool send 7 "Report your progress and anything blocking you."'
"$JUN_BIN" tool loop 10m "$tick"
"$JUN_BIN" tool loop                # the loops
"$JUN_BIN" tool loop cancel 12      # end one
```

The command checks that the agent is `idle` first, since `send` does not look: see the pitfalls. It needs `jq`.

A check a script can make needs no agent: have the loop tell the user itself, which spends no tokens. Keep to one message for the matter, as above: a failure the message already tells is no news, and once the check passes, the message is `done`. Here the link leads to the loop's terminal, which shows each run:

```sh
check='open=$("$JUN_BIN" tool message | jq -r --arg l "terminal:$JUN_TERMINAL" "first(.[] | select(.link == \$l and .kind == \"warn\") | .id) // empty")
if make test; then
  [ -z "$open" ] || "$JUN_BIN" tool message update "$open" --kind done "They pass again."
elif [ -z "$open" ]; then
  "$JUN_BIN" tool message --title "Tests fail in api" --kind warn --link "terminal:$JUN_TERMINAL"
fi'
"$JUN_BIN" tool loop 1h --dir ~/work/api "$check"
```

## Pitfalls

- **Quoting.** The words of a command are joined by spaces into one command line, as `ssh` joins them. To keep quotes inside it, quote the whole command, as the loop above does.
- **Loops run as scripts.** A loop runs its command with `$SHELL -l -c`: login files apply, `.zshrc` does not. Write absolute paths, or `"$JUN_BIN"`. A run waits for the one before to end.
- **Loops cost.** Each run that sends wakes an agent and spends its tokens. Send only what needs an agent's judgement, choose the interval for the task, and cancel loops you no longer need: they last until cancelled or Jun quits.
- **Only agents take `send`.** A terminal running no agent refuses it, since the text would run as a command.
- **`send` does not look.** Locally, it pastes and presses Enter whatever the agent shows: on a `waiting` question, that Enter can answer it. Read the `screen` before you send, and have a scheduled send check the status. On a remote `herdr` agent, `herdr` refuses `send` while the agent is `waiting` (`agent_blocked`).
- **Drafts.** While the user has text in a local agent's input box, Jun holds what you send, prints `held: …`, and submits it once the input is empty. Do not send it again. On a remote `herdr` agent with text in its input, `send` refuses immediately with status 1 instead of holding.
- **Questions are the user's.** A `waiting` agent asks the user; do not answer its permissions or choices with `send`. Tell the user with `message --kind ask --link terminal:<id>`: a click peeks it.
- **A file shown outside the project does not follow its changes.** After writing to it, `open file:` again.
- **Changing what the user sees.** `open` (except `file:<path>`, which opens in your region without moving focus when the user is elsewhere), `close`, `back`, `forward` and `run --open` work only for the terminal the user is with (shown in the peek drawer, or last focused), and not while a Jun dialog is open. Otherwise they are refused: tell the user what you would show.
