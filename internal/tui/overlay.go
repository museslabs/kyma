// This code is from https://github.com/charmbracelet/lipgloss/pull/102 & https://github.com/yorukot/superfile
package tui

import (
	"strings"

	charmansi "github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

type whitespace struct {
	style termenv.Style
	chars string
}

type WhitespaceOption func(*whitespace)

func (w whitespace) render(width int) string {
	if w.chars == "" {
		w.chars = " "
	}

	r := []rune(w.chars)
	j := 0
	b := strings.Builder{}

	// Cycle through runes and print them into the whitespace.
	for i := 0; i < width; {
		b.WriteRune(r[j])
		j++
		if j >= len(r) {
			j = 0
		}
		i += charmansi.StringWidth(string(r[j]))
	}

	// Fill any extra gaps white spaces. This might be necessary if any runes
	// are more than one cell wide, which could leave a one-rune gap.
	short := width - charmansi.StringWidth(b.String())
	if short > 0 {
		b.WriteString(strings.Repeat(" ", short))
	}

	return w.style.Styled(b.String())
}

// placeOverlay places fg on top of bg.
func placeOverlay(x, y int, fg, bg string, opts ...WhitespaceOption) string {
	fgLines, fgWidth := getLines(fg)
	bgLines, bgWidth := getLines(bg)
	bgHeight := len(bgLines)
	fgHeight := len(fgLines)

	if fgWidth >= bgWidth && fgHeight >= bgHeight {
		// FIXME: return fg or bg?
		return fg
	}
	// TODO: allow placement outside of the bg box?
	x = clamp(x, 0, bgWidth-fgWidth)
	y = clamp(y, 0, bgHeight-fgHeight)

	ws := &whitespace{}
	for _, opt := range opts {
		opt(ws)
	}

	var b strings.Builder

	for i, bgLine := range bgLines {
		if i > 0 {
			b.WriteByte('\n')
		}
		if i < y || i >= y+fgHeight {
			b.WriteString(bgLine)
			continue
		}

		// Bubble Tea redraws only the lines that change. The timer redraws its
		// own lines every second, so a delete-images command riding on them
		// would wipe the images on every line that isn't redrawn.
		bgLine = dropImageDeletes(bgLine)

		pos := 0
		if x > 0 {
			left := cutLeft(bgLine, x)
			pos = charmansi.StringWidth(left)
			b.WriteString(left)
			if pos < x {
				b.WriteString(ws.render(x - pos))
				pos = x
			}
		}

		fgLine := fgLines[i-y]
		b.WriteString(fgLine)
		pos += charmansi.StringWidth(fgLine)

		right := cutRight(bgLine, pos)
		bgWidth = charmansi.StringWidth(bgLine)
		rightWidth := charmansi.StringWidth(right)
		if rightWidth <= bgWidth-pos {
			b.WriteString(ws.render(bgWidth - rightWidth - pos))
		}

		b.WriteString(right)
	}

	return b.String()
}

// cutLeft returns the first n cells of s, with the style they were drawn in
// reset after them. Escape codes at or past the cut are dropped with the text,
// so the part of the line the overlay covers cannot leak styles or images
// into it. x/ansi's Truncate would keep them.
func cutLeft(s string, n int) string {
	var (
		b     strings.Builder
		state byte
		width int
	)
	for len(s) > 0 {
		seq, w, read, newState := charmansi.DecodeSequence(s, state, nil)
		if width+w > n || width == n && isEscape(seq) {
			break
		}
		state = newState
		width += w
		b.WriteString(seq)
		s = s[read:]
	}
	b.WriteString(charmansi.ResetStyle)
	return b.String()
}

func isEscape(seq string) bool {
	return seq != "" && (seq[0] == charmansi.ESC || seq[0] >= 0x80 && seq[0] <= 0x9f)
}

// cutRight returns s without its first n cells. Of the escape codes in the
// part it drops it keeps only styles, so images left of or under the overlay
// aren't sent a second time after it. Half of a wide character at the cut
// becomes a space.
func cutRight(s string, n int) string {
	var (
		b     strings.Builder
		state byte
		width int
	)
	for len(s) > 0 && width < n {
		seq, w, read, newState := charmansi.DecodeSequence(s, state, nil)
		state = newState
		s = s[read:]
		width += w
		if w == 0 && strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
			b.WriteString(seq)
		}
	}
	// Combining marks after the last skipped cell belong to it, not to the
	// overlay's last cell.
	for len(s) > 0 {
		seq, w, read, newState := charmansi.DecodeSequence(s, state, nil)
		if w > 0 || isEscape(seq) {
			break
		}
		state = newState
		s = s[read:]
	}
	if width > n {
		b.WriteString(strings.Repeat(" ", width-n))
	}
	b.WriteString(s)
	return b.String()
}

// dropImageDeletes removes kitty's delete-images commands from s.
func dropImageDeletes(s string) string {
	if !strings.Contains(s, "\x1b_G") {
		return s
	}
	var (
		b     strings.Builder
		state byte
	)
	for len(s) > 0 {
		seq, _, read, newState := charmansi.DecodeSequence(s, state, nil)
		state = newState
		s = s[read:]
		if !isImageDelete(seq) {
			b.WriteString(seq)
		}
	}
	return b.String()
}

func isImageDelete(seq string) bool {
	keys, ok := strings.CutPrefix(seq, "\x1b_G")
	if !ok {
		return false
	}
	keys, _, _ = strings.Cut(strings.TrimSuffix(keys, "\x1b\\"), ";")
	for _, kv := range strings.Split(keys, ",") {
		if kv == "a=d" || kv == "a=D" {
			return true
		}
	}
	return false
}

func clamp(v, lower, upper int) int {
	return min(max(v, lower), upper)
}

// Split a string into lines, additionally returning the size of the widest
// line.
func getLines(s string) ([]string, int) {
	lines := strings.Split(s, "\n")
	widest := 0
	for _, l := range lines {
		w := charmansi.StringWidth(l)
		if widest < w {
			widest = w
		}
	}

	return lines, widest
}
