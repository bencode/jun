#!/bin/bash
# Tells the lead in terminal $1 of the agents it leads that start waiting
# for the user, stop waiting, or go while working: once the lead is idle and
# the changes stopped for a moment, in one line, what changed since it was
# last told, as each agent is then. Run from a loop, which starts it again
# when the watch ends.
self=$1

# The agents the lead leads, after each change the watch tells.
fold='foreach (inputs | select(.lead == $self)) as $e ({};
  .[$e.id | tostring] = {name: "#\($e.id) \($e.name // $e.agent)", to: $e.to,
    gone: ($e.to == "" and ($e.from == "working" or $e.from == "waiting"))})'
# What the lead was not told of the agents now.
news='[$now | to_entries[] | .value as $n | ($told[.key] // {to: "", gone: false}) as $t
  | if $n.gone and ($t.gone | not) then "\($n.name) gone while working"
    elif $n.to == "waiting" and $t.to != "waiting" then "\($n.name) waiting"
    elif $t.to == "waiting" and $n.to != "waiting" and $n.to != "" then "\($n.name) stopped waiting"
    else empty end] | join(", ")'

lead_status() {
  "$JUN_BIN" tool terminals | jq -r --argjson self "$self" '.[] | select(.id == $self) | .status // empty'
}

now='{}' told='{}' fresh='' text='' unseen=''
{ "$JUN_BIN" tool watch | jq --unbuffered -nc --argjson self "$self" "$fold"; echo end; } |
  while :; do
    if IFS= read -r -t 2 line; then
      [ "$line" != end ] || exit 1 # the watch ended
      now=$line fresh=1
      continue
    fi
    [ -z "$fresh" ] || text=$(jq -rn --argjson now "$now" --argjson told "$told" "$news") fresh=''
    [ -n "$text$unseen" ] || continue
    status=$(lead_status)
    [ -n "$status" ] || exit 1 # the lead is gone
    if [ "$status" != idle ]; then
      unseen='' # it took the last one
      continue
    fi
    [ -z "$unseen" ] && [ -n "$text" ] || continue # the last held for its draft, or not started yet
    unseen=$("$JUN_BIN" tool send "$self" "[jun-tick] $text: look, as the jun-lead skill says.") || exit 1
    told=$now text=''
  done
