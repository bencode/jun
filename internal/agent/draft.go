package agent

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HasDraft reports whether the agent's input holds text the user has typed
// and not submitted, as its screen shows it: vt is the terminal's snapshot,
// its text with their styles. Agents show the hints in an empty input, such
// as a placeholder or a suggested prompt, dim; the user's text is not.
// Claude Code (in light themes) and Antigravity CLI show them in a muted
// gray foreground instead, while chromatic syntax highlights (such as
// Claude's slash commands) and default-foreground text remain user input.
func HasDraft(kind Kind, vt []byte) bool {
	shown := strings.Split(typedText(vt, false), "\n")
	typed := strings.Split(typedText(vt, usesMutedHints(kind)), "\n") // the same rows
	end := len(shown)
	for end > 0 && strings.TrimSpace(shown[end-1]) == "" {
		end--
	}
	shown, typed = shown[max(0, end-tailLines):end], typed[max(0, end-tailLines):end]
	switch kind {
	case Codex:
		return codexDraft(typed)
	case Claude:
		return boxDraft(shown, typed, "❯!", false) // its prompt, ! in shell mode
	case Agy:
		// Its prompt, ! in shell mode; its background tasks show in a box
		// of their own under the input.
		return boxDraft(shown, typed, ">!", true)
	default:
		return boxDraft(shown, typed, "", false)
	}
}

// usesMutedHints reports whether kind shows empty-input hints in a muted
// gray foreground rather than dim.
func usesMutedHints(kind Kind) bool {
	return kind == Agy || kind == Claude
}

// boxDraft reads the input agents show in a box between two rules, past the
// prompt the box starts with, if one of prompts: shown is the screen's
// lines, typed the same with the hints left out. The input is the last box
// on the screen, or, when other boxes may sit under it, the last that starts
// with a prompt as shown.
func boxDraft(shown, typed []string, prompts string, under bool) bool {
	bottom := -1
	for i := len(shown) - 1; i >= 0; i-- {
		if !strings.HasPrefix(strings.TrimSpace(shown[i]), "──") {
			continue
		}
		if bottom >= 0 && (!under || startsWithAny(shown[i+1], prompts)) {
			input := strings.TrimSpace(strings.Join(typed[i+1:bottom], "\n"))
			if startsWithAny(input, prompts) {
				_, n := utf8.DecodeRuneInString(input)
				input = strings.TrimSpace(input[n:])
			}
			return input != ""
		}
		bottom = i
	}
	return false
}

func startsWithAny(line, runes string) bool {
	r, n := utf8.DecodeRuneInString(strings.TrimSpace(line))
	return n > 0 && strings.ContainsRune(runes, r)
}

// codexDraft reads Codex's input, the last line that starts with its ›: a
// draft starts on it.
func codexDraft(lines []string) bool {
	for i := len(lines) - 1; i >= 0; i-- {
		if rest, ok := strings.CutPrefix(strings.TrimLeftFunc(lines[i], unicode.IsSpace), "›"); ok {
			return strings.TrimSpace(rest) != ""
		}
	}
	return false
}

// typedText turns a VT snapshot into its text, a line each row, with dim
// text as blanks, and with mutedHints text in a muted gray foreground too.
func typedText(vt []byte, mutedHints bool) string {
	var b strings.Builder
	var style textStyle
	for i := 0; i < len(vt); {
		c := vt[i]
		switch {
		case c == 0x1b && i+1 < len(vt):
			var params string
			i, params = escape(vt, i)
			if params != "" {
				style = sgrStyle(params, style)
			}
		case c == '\n':
			b.WriteByte('\n')
			i++
		case c < 0x20 || c == 0x7f:
			i++
		default:
			r, n := utf8.DecodeRune(vt[i:])
			i += n
			if style.dim || mutedHints && style.muted {
				r = ' '
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// escape skips the escape sequence at vt[i], and returns where it ends and,
// for a CSI that sets the style (SGR), its parameters, "0" for none.
func escape(vt []byte, i int) (int, string) {
	switch vt[i+1] {
	case '[':
		j := i + 2
		for j < len(vt) && (vt[j] < 0x40 || vt[j] > 0x7e) {
			j++
		}
		if j >= len(vt) {
			return len(vt), ""
		}
		params := string(vt[i+2 : j])
		if vt[j] != 'm' || strings.ContainsAny(params, "<=>?") {
			return j + 1, ""
		}
		if params == "" {
			params = "0"
		}
		return j + 1, params
	case ']', 'P', '_', '^', 'X':
		// A string, up to BEL or ST.
		for j := i + 2; j < len(vt); j++ {
			if vt[j] == 0x07 {
				return j + 1, ""
			}
			if vt[j] == 0x1b && j+1 < len(vt) && vt[j+1] == '\\' {
				return j + 2, ""
			}
		}
		return len(vt), ""
	case '(', ')', '*', '+', '#', '%':
		return min(i+3, len(vt)), ""
	default:
		return i + 2, ""
	}
}

// textStyle is what of the style of text tells a hint: dim, or in a muted
// gray foreground rather than the terminal's own or a chromatic highlight.
type textStyle struct{ dim, muted bool }

// sgrStyle is the style of text after the SGR parameters, style before them.
func sgrStyle(params string, style textStyle) textStyle {
	fields := strings.Split(params, ";")
	for k := 0; k < len(fields); k++ {
		code, err := strconv.Atoi(strings.SplitN(fields[k], ":", 2)[0])
		if err != nil {
			code = 0
		}
		switch {
		case code == 0:
			style = textStyle{}
		case code == 22:
			style.dim = false
		case code == 2:
			style.dim = true
		case code == 39:
			style.muted = false
		case code == 90:
			style.muted = true
		case code >= 30 && code <= 37 || code >= 91 && code <= 97:
			style.muted = false
		case code == 38 || code == 48 || code == 58: // a color, its parameters after it unless given with colons
			if code == 38 {
				style.muted = isMuted38(fields, k)
			}
			if strings.Contains(fields[k], ":") || k+1 >= len(fields) {
				continue
			}
			if fields[k+1] == "5" {
				k += 2
			} else if fields[k+1] == "2" {
				k += 4
			}
		}
	}
	return style
}

func isMuted38(fields []string, k int) bool {
	if strings.Contains(fields[k], ":") {
		parts := strings.Split(fields[k], ":")
		if len(parts) >= 3 && parts[1] == "5" {
			n, err := strconv.Atoi(parts[2])
			return err == nil && isGray256(n)
		}
		if len(parts) >= 6 && parts[1] == "2" {
			return parseGrayRGB(parts[3], parts[4], parts[5])
		}
		if len(parts) == 5 && parts[1] == "2" {
			return parseGrayRGB(parts[2], parts[3], parts[4])
		}
		return false
	}
	if k+2 < len(fields) && fields[k+1] == "5" {
		n, err := strconv.Atoi(fields[k+2])
		return err == nil && isGray256(n)
	}
	if k+4 < len(fields) && fields[k+1] == "2" {
		return parseGrayRGB(fields[k+2], fields[k+3], fields[k+4])
	}
	return false
}

func isGray256(n int) bool {
	return n == 8 || (n >= 234 && n <= 253)
}

func parseGrayRGB(rs, gs, bs string) bool {
	r, err1 := strconv.Atoi(rs)
	g, err2 := strconv.Atoi(gs)
	b, err3 := strconv.Atoi(bs)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	if r < 0 || r > 255 || g < 0 || g > 255 || b < 0 || b > 255 {
		return false
	}
	lo, hi := min(r, g, b), max(r, g, b)
	return lo >= 24 && hi <= 232 && hi-lo <= 16
}
