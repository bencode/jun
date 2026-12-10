---
name: jun-workflow
description: How a team of agents in Jun, the terminal workspace, works toward the user's goals - goals, tasks and messages; handing out work; bringing the user what they must decide; reporting results; keeping the running roles across a restart. Use when you hand out, take or finish a task, when you or a member needs the user to decide something, when you report to your lead, and before Jun or the machine restarts.
---

# Jun workflow

How a team works with the user through Jun. The commands are those of the `jun-tools` skill: read it for how each works.

## Goals, tasks and messages

Jun keeps the three across its runs.

| | What it is |
|---|---|
| Goal | An outcome the user wants. The lead creates it in the user's words. Whether it is reached is the user's call, or that of the lead they ask. |
| Task | One concrete piece of work: it belongs to one goal and has one owner, a role. `todo` → `doing` (started) → `done` \| `dropped`. |
| Message | Hangs on a task (`--task`), so the user sees what it is for. `ask`: waits for the user to decide or act. `warn`: the user should take a look. `done` / `info`: a result, progress. When the task ends, its asks and warnings become `done` by themselves. |

## The flow

1. **Handing out work.** The user asks in conversation. The lead files it under a goal, a new one if none fits, adds the task with its owner, then hands it out with `send`. No task, no work.
2. **A decision for the user.** A member `send`s it to its lead, which decides what it can; what it cannot, it sends as an `ask` on the task. An agent with no lead sends the `ask` itself. A member brings the lead anything else for the user too, with `send` rather than `message`.
3. **Waiting for the user goes in Messages**, never only in your reply: Jun's watch on agents sees one waiting on a prompt, not a question asked in its reply.
4. **Done.** A member `send`s its result to its lead, rather than `message`, and answers the user it talks with in its reply. The lead checks it and marks the task `done`.
5. **The user only reads Messages and talks with you**; agents create and update goals, tasks and messages. Whoever hears the user's answer makes the `ask` `done` with the answer as its reply, and tells the task's owner the decision.

```sh
"$JUN_BIN" tool task add --goal 3 --owner Euler 'Fix the parser'       # 1, then send Euler the task
"$JUN_BIN" tool task update 8 --owner Euler --state doing              # Euler starts
"$JUN_BIN" tool message --title 'Euler (#7) asks to open a PR' --kind ask --task 8 --link terminal:7 'I suggest yes.'
"$JUN_BIN" tool message update 12 --kind done 'You agreed; Euler goes on.'   # 5
```

## Rules

- **What the user must decide** is always `--kind ask` with `--task <id>`, even while they talk with you: the asks in Messages are their list of what waits on them, and each task shows that it waits. Say it in your reply too if it helps.
- **One message a matter.** `ask` means the user has something to do, and `warn` something to look at, so when they have done it, make it `done`. Add what happens next as replies, rather than new messages.
- **At most 7 online agents per team.** When a team has more than 7 agents running, retire the idle, less-used roles with `stop <name>` (preserving their sessions) and bring a role back from `roles` when work needs it again.

## Across a restart

When Jun quits, it records which roles were running an agent (`open: true`) and clears stale ones. On the next start, Jun automatically restores those roles one by one — leads before members, 3 seconds apart — along with their leads, saved timers, and saved loops; Agents shows progress while restoration runs. No manual snapshot script or wakeup message to each agent is needed.

If a role fails to start, Jun ends its empty shell and posts a `warn` message in Messages linked to `role:<name>` so the lead or user can inspect and resume it manually. Set `roles.autoRestore: false` in `settings.yaml` to skip automatic restore; in that case (or when bringing back an offline role), use `roles --open` and the **Bring roles back** steps in `jun-tools`.
