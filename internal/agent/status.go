// Package agent recognizes coding agents running in terminals and reads
// their state from what they show. Status rules follow cc-mission-control.
package agent

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Kind string

const (
	Claude Kind = "claude"
	Codex  Kind = "codex"
	Pi     Kind = "pi"
	Agy    Kind = "agy"
)

type Status string

const (
	Waiting Status = "waiting"
	Working Status = "working"
	Idle    Status = "idle"
)

// KindOf maps a foreground command, as ps reports it, to an agent.
func KindOf(command string) (Kind, bool) {
	kind := Kind(filepath.Base(strings.TrimSpace(command)))
	return kind, kind == Claude || kind == Codex || kind == Pi || kind == Agy
}

// ExitCommand returns the slash command that exits the agent cleanly from an
// idle prompt, or "" for an unknown agent kind.
func ExitCommand(kind Kind) string {
	switch kind {
	case Codex, Pi:
		return "/quit"
	case Claude, Agy:
		return "/exit"
	default:
		return ""
	}
}

const idleMarker = "✳"

var (
	claudeWaiting      = regexp.MustCompile(`❯\s+\d+\.`)
	claudeNotice       = regexp.MustCompile(`Enter to (?:continue|confirm) · Esc to cancel\s*$`) // the screen's last line
	codexActionTitle   = regexp.MustCompile(`^\[\s*[!.]\s*\]\s*Action Required(?:\s*\|.*)?\s*$`)
	codexWaitingCursor = regexp.MustCompile(`(?m)^\s*›\s+\d+\.`)
	codexWaitingFooter = regexp.MustCompile(`(?i)\benter to (?:submit answer|select|confirm)\b`)
	piWorking          = regexp.MustCompile(`(?m)^[\s─]*[⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏] Working(?:\.\.\.)?(?: \([^\n]* to interrupt\))?[\s─]*$`)
	agyIdleFooter      = regexp.MustCompile(`(?m)^\s*\?\s+for shortcuts\b`)
	agyWorkingFooter   = regexp.MustCompile(`(?m)^\s*esc to cancel\b`)
	agyWorkingInline   = regexp.MustCompile(`(?i)\((?:enter/)?esc to cancel\)`)
	agySpinnerLine     = regexp.MustCompile(`(?m)^\s*[⠀-⣿]\s+\S`)
	agyConfirmCursor   = regexp.MustCompile(`(?m)^\s*>\s+\d+\.`)
	agyConfirmPrompt   = regexp.MustCompile(`(?:Run this command\?|Do you want to proceed\?|Trust this folder\?|requires permission to read, edit, and execute files here\.|Yes,\s+(?:allow|approve|accept|proceed|elevate|run)|No,\s+deny)`)
	agyQuestionCursor  = regexp.MustCompile(`(?m)^\s*[›>]\s+(?:\d+\.|\[[ xX]\])`)
	agyQuestionFooter  = regexp.MustCompile(`(?i)(?:←/→ to navigate|\benter to (?:select|submit|confirm)\b)`)
	titlePrefix        = regexp.MustCompile(`^(?:\[\s*.\s*\]\s*Action Required\s*\|\s*|[⠀-⣿✳◐◑]\s*)`)
	commandTitle       = regexp.MustCompile(`^(?:(?:agy|claude|codex|pi|reclaude|claude-\S+)\s.*--(?:resume|session)\b|π - \S)`)
)

// A live dialog is anchored to the bottom of the screen; a resolved one
// scrolls up, so only the tail counts.
const tailLines = 30

func tail(text string) string {
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-tailLines):], "\n")
}

func spinner(title string) bool {
	r := []rune(title)
	return len(r) > 0 && r[0] >= 0x2800 && r[0] <= 0x28ff
}

// DetectStatus reads an agent's status from its title and screen text.
func DetectStatus(kind Kind, title, screen string) Status {
	screen = tail(screen)
	if kind == Agy {
		return detectAgyStatus(title, screen)
	}
	if kind == Pi {
		if piWorking.MatchString(screen) {
			return Working
		}
		return Idle
	}
	if kind == Codex {
		if codexActionTitle.MatchString(title) || codexWaitingCursor.MatchString(screen) && codexWaitingFooter.MatchString(screen) {
			return Waiting
		}
		if spinner(title) {
			return Working
		}
		return Idle
	}
	if spinner(title) || strings.HasPrefix(title, "◐") || strings.HasPrefix(title, "◑") {
		return Working
	}
	if strings.HasPrefix(title, idleMarker) && claudeWaiting.MatchString(screen) || claudeNotice.MatchString(screen) {
		return Waiting
	}
	return Idle
}

// lastNonEmpty returns up to the last n non-blank lines of text, in order.
func lastNonEmpty(text string, n int) string {
	lines := strings.Split(text, "\n")
	picked := make([]string, 0, n)
	for i := len(lines) - 1; i >= 0 && len(picked) < n; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			picked = append(picked, lines[i])
		}
	}
	slices.Reverse(picked)
	return strings.Join(picked, "\n")
}

// agyHasInputBox reports whether screen ends with agy's framed prompt box
// (between its last two horizontal rules) rather than a modal choice dialog.
func agyHasInputBox(screen string) bool {
	lines := strings.Split(screen, "\n")
	bottom := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "──") {
			continue
		}
		if bottom < 0 {
			bottom = i
			continue
		}
		below := 0
		for _, l := range lines[bottom+1:] {
			if strings.TrimSpace(l) != "" {
				below++
			}
		}
		if below > 2 {
			return false
		}
		inside := strings.TrimSpace(strings.Join(lines[i+1:bottom], "\n"))
		if inside == "" || agyConfirmCursor.MatchString(inside) {
			return false
		}
		return strings.HasPrefix(inside, ">") || strings.HasPrefix(inside, "!")
	}
	return false
}

// detectAgyStatus reads Antigravity CLI's status from its title and screen tail.
func detectAgyStatus(title, screen string) Status {
	footer := lastNonEmpty(screen, 2)
	if agyIdleFooter.MatchString(footer) {
		return Idle
	}
	if agyWorkingFooter.MatchString(footer) && agyHasInputBox(screen) {
		return Working
	}
	if agyConfirmCursor.MatchString(screen) && agyConfirmPrompt.MatchString(screen) ||
		agyQuestionCursor.MatchString(screen) && agyQuestionFooter.MatchString(screen) {
		return Waiting
	}
	if spinner(title) || agyWorkingFooter.MatchString(footer) ||
		agyWorkingInline.MatchString(screen) || agySpinnerLine.MatchString(screen) {
		return Working
	}
	return Idle
}

// DisplayTitle drops the status prefixes agents put in their titles.
func DisplayTitle(title string) string {
	return strings.TrimSpace(titlePrefix.ReplaceAllString(strings.TrimSpace(title), ""))
}

// IsCommandTitle tells a title that says nothing of the agent's work: the
// command that started it, as a shell shows it, or Pi's "π - <dir>".
func IsCommandTitle(title string) bool {
	return commandTitle.MatchString(DisplayTitle(title))
}
