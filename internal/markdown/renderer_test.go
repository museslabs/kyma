package markdown

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/muesli/termenv"
)

func TestRenderer_BasicRender(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}

	got, gotErr := r.Render(
		`
Glamour
=======

A casual introduction. 你好世界!


## Let’s talk about artichokes

The _artichoke_ is mentioned as a garden plant in the 8th century BC by Homer
**and** Hesiod. The naturally occurring variant of the artichoke, the cardoon,
which is native to the Mediterranean area, also has records of use as a food
among the ancient Greeks and Romans. Pliny the Elder mentioned growing of
_carduus_ in Carthage and Cordoba.

> He holds him with a skinny hand,
> ‘There was a ship,’ quoth he.
> ‘Hold off! unhand me, grey-beard loon!’
> An artichoke, dropt he.

--Samuel Taylor Coleridge, [The Rime of the Ancient Mariner][rime]

[rime]: https://poetryfoundation.org/poems/43997/
		`, false, 0, 0)
	if gotErr != nil {
		t.Errorf("Render() failed: %v", gotErr)
	}

	golden.RequireEqual(t, got)
}

func TestRenderer_RenderCodeBlockWithHighlightedLines(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}

	codeBlock := `package main

import "fmt"

func main() {
	fmt.Println("Hello World")
}
	`

	got, gotErr := r.Render(fmt.Sprintf("# Slide\n```go{3,6}\n%s\n```", codeBlock), false, 0, 0)
	if gotErr != nil {
		t.Errorf("Render() failed: %v", gotErr)
	}

	golden.RequireEqual(t, got)
}

// TestRenderer_DimsLinesOutsideTheHighlight checks that a line a code block
// leaves out of its highlighted range is drawn in the theme's comment color,
// and a highlighted line is not.
func TestRenderer_DimsLinesOutsideTheHighlight(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })

	custom := filepath.Join(t.TempDir(), "theme.json")
	if err := os.WriteFile(custom, []byte(`{"code_block": {"chroma": {"comment": {"color": "#808080"}}}}`), 0o644); err != nil {
		t.Fatalf("could not write theme: %v", err)
	}

	tests := []struct {
		theme  string
		dimmed string
	}{
		{theme: custom, dimmed: "\x1b[38;2;128;128;128m"},
		{theme: "dark", dimmed: "\x1b[38;2;103;103;103m"},
		{theme: "light", dimmed: "\x1b[38;2;141;141;141m"},
		{theme: "dracula", dimmed: "\x1b[38;2;97;113;163m"},
		{theme: "tokyo-night", dimmed: "\x1b[38;2;86;95;137m"},
	}
	for _, tt := range tests {
		t.Run(filepath.Base(tt.theme), func(t *testing.T) {
			r, err := NewRenderer(tt.theme)
			if err != nil {
				t.Fatalf("could not create renderer: %v", err)
			}

			got, err := r.Render("```go{2}\ndimmed()\nhighlighted()\n```", false, 0, 0)
			if err != nil {
				t.Fatalf("Render() failed: %v", err)
			}
			if !strings.Contains(got, tt.dimmed+"dimmed()") {
				t.Errorf("line outside the range is not dimmed:\n%q", got)
			}
			if strings.Contains(got, tt.dimmed+"highlighted()") {
				t.Errorf("highlighted line is dimmed:\n%q", got)
			}
		})
	}
}

func TestRenderer_RenderCodeBlockWithLineNumbers(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}

	codeBlock := `package main

import "fmt"

func main() {
	fmt.Println("Hello World")
}`

	got, gotErr := r.Render(
		fmt.Sprintf("# Slide\n```go{3,6} --numbered\n%s\n```\n", codeBlock),
		false, 0, 0,
	)
	if gotErr != nil {
		t.Errorf("Render() failed: %v", gotErr)
	}

	golden.RequireEqual(t, got)
}

func TestRenderer_RenderCodeBlockWithStartFromLine(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}

	codeBlock := `func (l *List[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for e := l.head; e != nil; e = e.next {
			if !yield(e.val) {
				return
			}
		}
	}
}`

	got, gotErr := r.Render(
		fmt.Sprintf("# Slide\n```go{2-8} --numbered --start-at-line 10\n%s\n```\n", codeBlock),
		false, 0, 0,
	)
	if gotErr != nil {
		t.Errorf("Render() failed: %v", gotErr)
	}

	golden.RequireEqual(t, got)
}

func TestRenderer_GridLayout(t *testing.T) {
	r, err := NewRenderer("dark")
	if err != nil {
		t.Fatalf("could not construct receiver type: %v", err)
	}

	got, gotErr := r.Render(
		`
Heading
=======

[grid]
[column]
## Grid column 1 data
[/column]

[column]
## Grid column 2

> Lorem ipsum dolor sit amet, consectetur adipiscing elit.
[/column]

[column]
## Grid column 3

- item 1
- item 2
- item 3
[/column]
[/grid]

[Epilogue](https://kyma.ink)
		`, false, 0, 0)
	if gotErr != nil {
		t.Errorf("Render() failed: %v", gotErr)
	}

	golden.RequireEqual(t, got)
}

// TestInk checks that a slide's text is measured up to its last space that
// shows: one drawn on a background, in reverse video, underlined or struck
// through, rather than up to its last letter.
func TestInk(t *testing.T) {
	for line, want := range map[string]int{
		"ab\x1b[38;5;252m \x1b[0m": 2,
		"ab\x1b[48;5;63m \x1b[0m":  3,
		"ab\x1b[1;7m \x1b[0m":      3,
		"ab\x1b[4:3m \x1b[0m":      3,
		"ab\x1b[9m \x1b[29m ":      3,
		"ab\x1b[38;5;41m \x1b[0m":  2,
		"ab\x1b[7;27m \x1b[4:3;24m \x1b[4;4:0m \x1b[9;29m \x1b[41;49m \x1b[48;5;63;0m ": 2,
	} {
		if got := ink(line); got != want {
			t.Errorf("ink(%q) = %d, want %d", line, got, want)
		}
	}
}

// TestAlignText_FullWidth checks that text as wide as the slide is left as
// it was drawn: with nothing to align, padding the narrower lines to the
// slide's width would only move them away from where the layout puts them.
func TestAlignText_FullWidth(t *testing.T) {
	s := "ab \ncdefgh\n"
	if got := alignText(s, [][2]int{{0, len(s)}}, 6); got != s {
		t.Errorf("alignText() = %q, want %q unchanged", got, s)
	}
}
