package tool

const usage = "usage: jun tool help | terminals | watch |\n" +
	"  terminals update <id> [--name <name>] [--every <every>] [--at <HH:MM>] [--text <text>] [--no-timer]\n" +
	"    [--lead <id> | --no-lead] |\n" +
	"  screen <id|machine/target> [--lines N] | open <target> [--in <perspective>] [--peek] | close <target> | back | forward |\n" +
	"  send <id|name|machine/target> <text|-> | message [--title <title>] [--kind <kind>] [--link <resource>] [<text|->] |\n" +
	"  message | message update <id> [--kind <kind>] [--task <id>] [<text|->] | message delete <id> |\n" +
	"  goal [--all | --state <state>…] [--match <text>] | goal <id> | goal add … <title> | goal update <id> … | goal delete <id> |\n" +
	"  task [--all | --state <state>…] [--owner <role>] [--project <name>] [--goal <id>] [--match <text>] |\n" +
	"  task <id> | task add --goal <id> … <title> | task update <id> … | task delete <id> |\n" +
	"  roles | roles --mine | roles --open | roles --team <name> | roles <name> [--limit <n>] |\n" +
	"  run [--project <name>] [--dir <path>] [--open] <command…> | stop <id|name|machine/target> | join <id> | leave |\n" +
	"  loop <every> [--dir <path>] <command…> | loop | loop cancel <id>"

const help = `jun tool: ask the Jun that runs this terminal about its terminals, and
change what it shows.

Run it as "$JUN_BIN" tool …, which works whatever PATH says.

  jun tool help
      This text.
  jun tool terminals
      Jun's running terminals and online remote herdr agents, as a JSON
      array (local terminals by id, then remote agents by machine and pane):
        id       the terminal's id, for local commands; absent for remotes
        machine  the remote machine name (from settings.yaml); absent locally
        pane     the remote herdr pane_id (e.g. w1:p1); absent locally
        name     what agents call it, when it has one; absent otherwise
        project  the project it belongs to
        dir      its shell's directory
        title    its title, as Jun shows it
        agent    claude, codex, pi or agy, when one runs in it; absent otherwise
        status   waiting, working or idle, with agent
        self     true for the terminal the caller runs in
        lead     the terminal of the agent that leads it, when one does:
                 the agent that ran it, or the one it joined
        timer    its timer, when it has one: every (absent for one that
                 fires once), next, the time it fires next, and text
      A name the user gives an agent is its name here: find its id by it.
  jun tool terminals update <id> [--name <name>] [--every <every>]
                                 [--at <HH:MM>] [--text <text>] [--no-timer]
                                 [--lead <id> | --no-lead]
      Changes the terminal, each option once, in any order; any terminal
      may change any running one. Prints nothing.
      --name    names it, for the user and agents to call its agent by, in
                place of any name before; '' drops it. A name is one line
                of at most 64 bytes, not a number, without '/', and no other
                running terminal's, whatever its case. Jun shows it in Agents,
                beside the terminal's id. send and stop take a name or an
                id; the other commands take the id. A name is a role: an
                agent naming its own terminal gives the role its session,
                from the agent's variables, out of any role it had, and
                '' takes it out.
                A role is kept while it has a session, after the terminal
                ends and Jun quits; naming a terminal a role's name, when
                no running terminal has it, takes that role on. A
                terminal whose agent ends gives up a name that is a role.
                A role's name given another terminal, as to bring the
                role back after its session is resumed there, needs an
                agent in it: the role is open, and the terminal is led
                by the running terminal of the role's lead, or by none.
                Only an agent naming itself adds its session to the role.
      --every   sets its timer, in place of any before, for the agent in it
                to be signaled every interval, as loop's: first after one
                interval, or at --at.
      --at      sets its timer to fire at the next HH:MM, local time, once,
                unless --every goes with it.
      --text    what the signal says after its tag, one line of at most
                500 bytes: [jun-timer 30m] <text>, or [jun-timer 15:00]
                <text> for one that fires once.
      --no-timer drops the timer.
      --lead    makes the agent in that terminal its lead, as join does for
                the caller, with the same refusals; its role's lead too,
                when its name is a role. It wins over the lead --name sets.
      --no-lead drops its lead, and its role's, as leave does.
      A timer needs an agent in the terminal. Jun signals it once it is
      due and the agent idle, with nothing in its input: a signal missed
      while it works comes once, when it is done. Jun forgets names when
      the terminal ends or Jun quits; a role's timer is kept with the
      role and restored when a terminal takes that role again.
  jun tool roles
      The roles, as a JSON array, by name: name, lead (the role it
      reports to, if any), open (an agent took it and has not ended;
      one still open after Jun quit was at work then), terminal (the
      running one of that name, if any), timer (its saved timer
      definition, if any: every and from, or at, and text), count (its
      sessions) and last (its latest session: agent, id, home (the
      agent's directory, when not its default), dir, at, when it took
      the role, and resume, the shell command that resumes it).
  jun tool roles <name> [--limit <n>]
      That role, with its latest sessions in sessions, the latest first:
      20 unless --limit says.
  jun tool roles --team <name>
      That role, then the roles that report to it.
  jun tool roles --open
      The open roles no running terminal has: the ones to bring back,
      each lead before the roles that report to it.
  jun tool roles --mine
      The role of the agent session the command runs in, as roles <name>
      gives it, from the agent's variables: an empty array when it has
      none. A resumed session finds its name here.
  jun tool watch
      Agents' status as it changes, a JSON object a line, until Jun quits
      or the reader falls behind; then status 1. It starts with each
      agent, from empty:
        id, name, project, agent,   as terminals has them
        title, lead
        from, to                    the status before and now; from is
                                    empty for a new agent, to for one gone
      Jun tells idle after it holds for a few seconds, the rest at once.
  jun tool screen <id> [--lines N]
  jun tool screen <machine>/<pane|name> [--lines N]
      The last N lines of the terminal's text, scrollback included, as
      plain text (default 40, at most 500). A line the terminal wraps is
      one line. Agents' text includes their frames, status bars and input
      boxes. For a remote herdr agent, pass <machine>/<pane_id> or
      <machine>/<name> (e.g. air/w1:p1).

Changing what Jun shows, for the user to see something:
  jun tool open <target>
      terminal:<id>        shows the terminal's tab, switching project and
                           perspective as needed; reopens a closed tab
      terminal:<id> --peek shows an agent's terminal in the peek drawer, or
                           its tab when that is on screen
      diff:<id>            opens the changes of the branch the terminal is
                           on, in the current perspective
      diff:<id> --in <perspective>
                           first switches to that perspective of the
                           terminal's project, made when there is none
      file:<path>          opens the file in a tab of its own, read-only,
                           wherever it is; opened again, reads it again
      project:<name>       switches to the project
      perspective:<name>   switches to the perspective of the current
                           project, made when there is none
  jun tool close <target>
      terminal:<id>        closes its tab in the current perspective; the
                           shell and agent keep running (use stop to end it)
      diff:<id>            closes the Diff of its branch there
      file:<path>          closes its tab there
      peek                 closes the peek drawer
      perspective:<name>   deletes the perspective; with terminals in it,
                           Jun asks the user to confirm, and says so
  jun tool back | forward
      One step through where the user has been, as ⌘[ and ⌘] go.

  Names match whatever their case. Except for open file:<path> (which
  opens in the caller's region without moving focus when the user is
  elsewhere), Jun changes what it shows only for the terminal the user is
  with: the one shown in the peek drawer, or else the terminal last
  focused; and not while a dialog waits for the user. A change done prints
  nothing, or what it leaves pending.

Sending:
  jun tool send <id|name|machine/target> <text>
  jun tool send <id|name|machine/target> -
      Submits the text to the agent in the terminal, as pasted then
      Enter: line breaks stay in one message. The first argument is a
      terminal id, a running terminal's name (whatever its case), or
      <machine>/<pane_id|name> for a remote herdr agent: use the name for
      a named local agent, since terminal ids change across restarts, and
      the id only when it has no name. Refused when no running terminal
      has that name. With -, the text is standard input. Line breaks at
      its end go; at most 1 MiB. Locally, any agent takes it, whatever it
      is doing, the caller's own too; a terminal running no agent does not.
      On a remote herdr agent, herdr refuses send while the agent is waiting
      (agent_blocked), and Jun refuses if its input holds text. Prints
      nothing once the agent works, else "sent, not started yet" after 5
      seconds. While the user has typed in a local agent's input and not
      submitted it, Jun holds the text, after any held before, and submits
      it once the input is empty; it prints "held: ..." at once.
  jun tool message [--title <title>] [--kind <kind>] [--link <resource>] [--task <id>] <text>
  jun tool message [--title <title>] [--kind <kind>] [--link <resource>] [--task <id>] -
      Shows the text to the user, in Messages in Global, without
      disturbing them: any terminal may, at any time. A title of one
      line, at most 200 bytes, goes above it; with a title the text may
      go. The kind, ask, warn, done or info, the default, gives it its
      icon. The resource, terminal:<id>, diff:<id>, role:<name>,
      file:<path> or project:<name>, is where it takes the user, and Jun
      tells the project from it; report on another agent with
      terminal:<its id>. A terminal whose name is a role is kept as
      role:<name>, which leads to the terminal the role is in, else
      offers to resume it. Without one it is plain news, leading nowhere.
      A resource that does not exist is status 1 and shows nothing.
      --task names the task it is about (see task). With -, the text is
      standard input. Line breaks at its end go; at most 4 KiB. Messages
      last across Jun's runs, but links to terminals and diffs end with
      the run. What asks or warns stays until it is done; the rest stays
      a week, the latest 500 at most, then goes to an archive beside
      Jun's configuration. Prints the message's id, which shows as M<id>.
  jun tool message update <id> [--kind <kind>] [--task <id>] [<text>]
  jun tool message update <id> [--kind <kind>] [--task <id>] -
      Changes the message's kind or task, adds the text as a reply below
      it, or any of them: ask or warn becoming done tells the user it is
      handled, so make it done once they have answered. A task becoming
      done or dropped makes its asks and warnings done. A reply moves the
      message to the top of its kind; a message keeps its last 50. Any
      terminal may, whoever sent it. No such message is status 1. Prints
      nothing.
  jun tool message delete <id>
      Takes the message out, for one sent by mistake. A matter handled
      is no mistake: make its message done, for the user to read. Its
      number is not given again. Any terminal may, whoever sent it. No
      such message is status 1. Prints nothing.
  jun tool message
      The messages, the latest first, as a JSON array: id, time, kind,
      title, text, from, the sender's role, project, link, as --link
      takes it, task, and replies, each with time and text.

Goals and tasks, what the user means to get done, kept across Jun's runs.
A goal serves the goal above it, if any; a task is a piece of one goal,
followed by one role. Jun shows a goal as G<id> and a task as T<id>; the
commands take the id. An id is never given again. Goals of one parent
come in the order of their importance, tasks of one goal in the order to
do them. Any terminal may change any of them.
  jun tool goal [--all | --state <state>…] [--match <text>]
      The goals, as a JSON array, each followed by those under it: open
      ones, unless --all or --state says (open, done, dropped; again for
      more). --match keeps those with the text in their title, outcome or
      text, whatever its case. Each has id, parent (absent for none),
      title, outcome (when it is done), text, link, due, period, state,
      createdAt and endedAt (when it became done or dropped).
  jun tool goal <id>
      {"goals": the goal and those above it, the top one first, "tasks":
      the goal's own tasks, whatever their state}.
  jun tool goal add [--parent <id>] --outcome <outcome> [--due <date>]
                    [--period <period>] [--link <resource>] [--text <text>|-] <title>
      Adds an open goal, the last of its siblings, and prints its id.
      The title and outcome are one line each, at most 200 and 500 bytes;
      the text at most 4 KiB: more goes in a file the link names. The
      link is file:<path> or project:<name>, which last. --due is a date
      as 2026-11-28; --period the user's plan for it: a month as 2026-11,
      an ISO week as 2026-W48, or a day as 2026-11-23.
  jun tool goal update <id> [--title <title>] [--outcome <outcome>] [--parent <id>]
                    [--due <date>] [--period <period>] [--link <resource>]
                    [--text <text>|-] [--rank <n>] [--state open|done|dropped]
      Changes the goal: '' clears due, period, link and text; --parent 0
      makes it a top one. --rank places it among its siblings, from 1;
      moved to another parent, it goes last there unless --rank says.
      done or dropped is for whoever judges the outcome, not the tasks.
  jun tool goal delete <id>
      Takes out a goal with no goals or tasks under it; drop any other.
  jun tool task [--all | --state <state>…] [--owner <role>] [--project <name>]
                [--goal <id>] [--match <text>]
      The tasks, as a JSON array, by their goals in order: the ones to do
      and doing, unless --all or --state says (todo, doing, done,
      dropped). --goal keeps that goal's and those of the goals under it;
      the others as goal's; all of them together. Each has id, goal,
      title, outcome, link, project, owner, state, priority (P0 or P1;
      none is P2), createdAt, startedAt (when it first became doing) and
      endedAt; task <id> adds text and sessions.
  jun tool task <id>
      {"goals": the task's goal and those above it, the top one first,
      "tasks": the task}, with sessions: the agents' sessions that touched
      it, the first first, each with its role then, agent, id, home, dir,
      at and resume, the shell command that resumes it.
  jun tool task add --goal <id> [--owner <role>] [--project <name>] [--priority P0|P1|P2]
                    [--outcome <outcome>] [--link <resource>] [--text <text>|-] <title>
      Adds a task to do, the last of its goal's, and prints its id. The
      owner is a role's name; the project is the caller's unless given.
      The priority says how much it matters beside the other tasks,
      whatever their goals: P0 urgent, P1 important, P2, the default, as
      the rest.
  jun tool task update <id> [--state todo|doing|done|dropped] [--priority P0|P1|P2]
                    [--owner <role>] [--goal <id>] [--project <name>] [--title <title>]
                    [--outcome <outcome>] [--link <resource>] [--text <text>|-] [--rank <n>]
      Changes the task, as goal update does; '' clears owner, outcome,
      link and text. To take one: --owner <your name> --state doing. Jun
      keeps its times: doing first starts it, done or dropped ends it,
      todo starts it over.
  jun tool task delete <id>
      Takes out a task still to do; drop any other.
  An agent that adds or changes a task is recorded in its sessions,
  from the agent's variables, once a session.

Running commands, each in a terminal of its own, in the caller's
project, with no tab unless asked for:
  jun tool run [--project <name>] [--dir <path>] [--open] <command…>
      Starts a terminal in the directory (default: the current one) and
      types the command into its shell, which stays once the command
      ends. Prints the terminal's id. --project starts it in that project,
      in its directory unless --dir says otherwise. --open shows it in a
      tab, focused, as open does, for the terminal the user is with only.
      Run by an agent, the terminal has that agent as its lead.
  jun tool stop <id|name|machine/target>
      Ends a terminal cleanly (paired with run, unlike close terminal:
      which only closes its tab). For an idle agent (local or remote
      <machine>/<pane_id|name>), sends its exit command (/exit for Claude
      Code and agy, /quit for Codex and Pi) so its session is saved and,
      locally, its role goes offline, waits up to 8s for the agent to
      exit, then ends the shell or closes the remote pane. Never
      force-kills an agent: if it does not exit in time, reports an error
      and leaves the terminal open. Refused for your own agent, a working
      or waiting agent, one with text in its input or held messages, or a
      loop (use loop cancel). Ends a plain local shell directly. Prints
      nothing.
  jun tool loop <every> [--dir <path>] <command…>
      Runs the command again and again in a terminal of its own, every
      interval (90s, 5m, 1h: at least 1m) after a run ends, with
      $SHELL -l -c, as a script runs: write absolute paths or $JUN_BIN.
      Each run shows its time and exit status there. Prints the loop's
      id, its terminal's. Loops are kept across Jun's runs and restarted
      when Jun starts.
  jun tool loop
      The loops, as a JSON array: id, every, command, project, dir.
  jun tool loop cancel <id>
      Ends the loop and its terminal, removing it from saved loops;
      Control-C or closing its terminal does too.
  The words of a command are joined by spaces into one command line, as
  ssh joins them: quote a command whose own quotes must stay.

Leading, for an agent that has others work for it:
  jun tool join <id>
      Makes the agent in that terminal the caller's lead, in place of any
      other: terminals and watch tell it, and Jun shows it beside the
      caller in Agents. A terminal running no agent, the caller's own and
      one the caller leads, however far down, are refused.
  jun tool leave
      Drops the caller's lead. A terminal that ends drops its own, and
      those of the terminals it leads. Leads last until Jun quits; a
      role's, set by join and dropped by leave, stays (see roles).

Environment, set in each of Jun's terminals:
  JUN_API       the socket of the Jun that runs the terminal; nothing else
                is tried without it
  JUN_BIN       Jun's executable
  JUN_TERMINAL  the terminal's id. Jun tells the caller by its processes,
                and takes this only for one outside its terminals

Exit status: 0 done, 1 refused or Jun unreachable, 2 usage error.
Errors go to standard error.

Outside Jun's terminals, as in the commands Codex's shared server runs,
the variables are missing. Have the user run this in the Jun terminal of
the session, and set what it prints:
  ` + EnvCommand + `

In a sandbox: the commands connect to the Unix socket in JUN_API. Codex's
and Antigravity CLI's (agy) default sandboxes block it ("connect: operation
not permitted"): approve running the command outside the sandbox, or for
Codex set network_access = true under [sandbox_workspace_write] in
~/.codex/config.toml. Claude Code's sandbox and Pi let it through.
`
