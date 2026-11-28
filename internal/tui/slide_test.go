package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/museslabs/kyma/internal/config"
)

// TestSlide_ViewFitsTheFrame is the invariant a presenter actually notices: the
// slide, border included, is exactly as wide as the terminal, so a grid never
// pushes content past the frame.
func TestSlide_ViewFitsTheFrame(t *testing.T) {
	bodies := map[string]string{
		"plain":   "# Title\n\nsome text",
		"columns": "[row]\n[col]left[/col]\n[col]right[/col]\n[/row]",
		"master": "# Title\n\n[grid]\n[col span=2]\n## Main\n\nbody\n[/col]\n" +
			"[col]\n[row]one[/row]\n[row]two[/row]\n[/col]\n[/grid]",
		"bordered columns": "[row gap=2]\n[col border=rounded pad=1]a[/col]\n" +
			"[col border=rounded pad=1]b[/col]\n[/row]",
	}

	for _, size := range [][2]int{{80, 24}, {120, 40}, {60, 20}} {
		width, height := size[0], size[1]

		for name, body := range bodies {
			t.Run(name, func(t *testing.T) {
				slide, err := NewSlide(body, config.Properties{})
				if err != nil {
					t.Fatalf("NewSlide() failed: %v", err)
				}
				slide.Style = config.StyleConfig{}.Apply(width, height)

				for i, line := range strings.Split(slide.View(false, width, height), "\n") {
					if got := ansi.StringWidth(line); got != width {
						t.Errorf(
							"%dx%d: line %d is %d cells wide, want %d:\n%q",
							width, height, i, got, width, ansi.Strip(line),
						)
					}
				}
			})
		}
	}
}

// TestSlide_MasterLayout runs a slide through the templating layer the way the
// presentation loader does.
func TestSlide_MasterLayout(t *testing.T) {
	config.GlobalConfig.Masters = map[string]string{
		"two-col": "[row]\n[col span=2]\n[slot main]\n[/col]\n[col]\n[slot side]\n[/col]\n[/row]",
	}
	t.Cleanup(func() { config.GlobalConfig.Masters = nil })

	slide, err := NewSlide(
		"[slot main]\n# Headline\n[/slot]\n[slot side]\n- a note\n[/slot]",
		config.Properties{Master: "two-col"},
	)
	if err != nil {
		t.Fatalf("NewSlide() failed: %v", err)
	}
	slide.Style = config.StyleConfig{}.Apply(80, 24)

	out := ansi.Strip(slide.View(false, 80, 24))
	for _, want := range []string{"Headline", "a note"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered slide is missing %q:\n%s", want, out)
		}
	}

	// The layout put them side by side, so both land on the same line.
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Headline") && strings.Contains(line, "a note") {
			return
		}
	}
	t.Errorf("the slots were not laid out side by side:\n%s", out)
}

func TestSlide_UnknownMasterLayout(t *testing.T) {
	if _, err := NewSlide("# Title", config.Properties{Master: "nope"}); err == nil {
		t.Error("NewSlide() accepted a layout that does not exist")
	}
}

// TestSlide_LayoutAlignsText checks that a slide's layout moves its text and
// code on a terminal wider than them: center puts them midway between where
// left and right do, those two are far apart, and the code, and a link too
// long to wrap, keep their place next to the text, though both are wider than
// the rest. Content padded to the slide's full width only shifts by the few
// cells of glamour's margin.
func TestSlide_LayoutAlignsText(t *testing.T) {
	const width, height = 120, 30
	link := "https://" + strings.Repeat("abcdefgh/", 8)

	text, code, long := map[string]int{}, map[string]int{}, map[string]int{}
	for _, layout := range []string{"left", "center", "right"} {
		props, err := config.NewProperties("style:\n  layout: " + layout)
		if err != nil {
			t.Fatalf("NewProperties() failed: %v", err)
		}
		slide, err := NewSlide(
			"# Title\n\nA short line.\n\n"+link+"\n\n```go{1}\nx := 1 // "+strings.Repeat("=", 70)+"\n```\n",
			props,
		)
		if err != nil {
			t.Fatalf("NewSlide() failed: %v", err)
		}
		slide.Style = props.Style.Apply(width, height)

		for _, line := range strings.Split(ansi.Strip(slide.View(false, width, height)), "\n") {
			if i := strings.Index(line, "A short line."); i >= 0 {
				text[layout] = len([]rune(line[:i]))
			}
			if i := strings.Index(line, "x := 1"); i >= 0 {
				code[layout] = len([]rune(line[:i]))
			}
			if i := strings.Index(line, link); i >= 0 {
				long[layout] = len([]rune(line[:i]))
			}
		}
	}

	left, center, right := text["left"], text["center"], text["right"]
	if right-left < width/4 || center-left != right-center {
		t.Errorf(
			"text starts at column %d for left, %d for center and %d for right, "+
				"want left and right at least %d apart with center midway",
			left, center, right, width/4,
		)
	}
	for _, layout := range []string{"center", "right"} {
		for what, at := range map[string]map[string]int{"code": code, "the link": long} {
			if got, want := at[layout]-text[layout], at["left"]-text["left"]; got != want {
				t.Errorf(
					"%s: %s starts %d columns from the text, want %d as under left",
					layout, what, got, want,
				)
			}
		}
	}
}

// TestSlide_GridKeepsTheSlideWidth checks that a centered slide moves its text
// but leaves a grid filling the slide, whether the grid is among text or is
// the whole slide, as a master layout is.
func TestSlide_GridKeepsTheSlideWidth(t *testing.T) {
	const width, height = 160, 30
	grid := "[row]\n[col]\nleft column\n[/col]\n[col]\nright column\n[/col]\n[/row]\n"

	indents := func(t *testing.T, body string) map[string]int {
		t.Helper()

		props, err := config.NewProperties("style:\n  layout: center")
		if err != nil {
			t.Fatalf("NewProperties() failed: %v", err)
		}
		slide, err := NewSlide(body, props)
		if err != nil {
			t.Fatalf("NewSlide() failed: %v", err)
		}
		slide.Style = props.Style.Apply(width, height)

		found := map[string]int{}
		for _, line := range strings.Split(ansi.Strip(slide.View(false, width, height)), "\n") {
			for _, text := range []string{"Some text.", "left column"} {
				if i := strings.Index(line, text); i >= 0 {
					found[text] = len([]rune(line[:i]))
				}
			}
		}
		return found
	}

	t.Run("among text", func(t *testing.T) {
		got := indents(t, "Some text.\n\n"+grid)
		text, column := got["Some text."], got["left column"]
		if text < width/4 || column >= width/4 {
			t.Errorf(
				"text starts at column %d and the grid's text at %d, want the "+
					"text centered past column %d and the grid filling the slide",
				text, column, width/4,
			)
		}
	})

	t.Run("on its own", func(t *testing.T) {
		if column := indents(t, grid)["left column"]; column >= width/4 {
			t.Errorf("grid's text starts at column %d, want the grid to fill the slide", column)
		}
	})
}

// TestSlide_LayoutKeepsHeadingBackground checks that a heading drawn on a
// background, the widest line of a centered slide, keeps the background cell
// that pads it on the right when the text is cut back to the widest line.
func TestSlide_LayoutKeepsHeadingBackground(t *testing.T) {
	props, err := config.NewProperties("style:\n  layout: center")
	if err != nil {
		t.Fatalf("NewProperties() failed: %v", err)
	}
	slide, err := NewSlide("# Title\n\nab", props)
	if err != nil {
		t.Fatalf("NewSlide() failed: %v", err)
	}
	slide.Style = props.Style.Apply(80, 24)

	// Each run of text, after the SGR sequence that styles it.
	runs := regexp.MustCompile(`\x1b\[([0-9;]*)m([^\x1b]*)`)
	for _, line := range strings.Split(slide.View(false, 80, 24), "\n") {
		if !strings.Contains(line, "Title") {
			continue
		}
		cells := 0
		for _, m := range runs.FindAllStringSubmatch(line, -1) {
			if strings.Contains(";"+m[1]+";", ";48;") {
				cells += len(m[2])
			}
		}
		if want := len(" Title "); cells != want {
			t.Errorf("the heading has %d cells on its background, want %d:\n%q", cells, want, line)
		}
		return
	}
	t.Fatal("the slide has no heading")
}

// TestSlide_GridFillsTheSlide checks that a grid claiming the slide's height
// with span ends on the slide's last row rather than past it, whether it is
// the whole slide or comes after a heading, blank lines around its tags
// included.
func TestSlide_GridFillsTheSlide(t *testing.T) {
	const width, height = 120, 40
	grid := "[grid]\n[row span=1 border=rounded]\nonly row\n[/row]\n[/grid]"

	for name, body := range map[string]string{
		"bare":                    grid,
		"blank lines around":      "\n" + grid + "\n\n",
		"under a heading":         "# Title\n\n" + grid,
		"under a heading, blanks": "# Title\n\n" + grid + "\n\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			slide, err := NewSlide(body, config.Properties{})
			if err != nil {
				t.Fatalf("NewSlide() failed: %v", err)
			}
			slide.Style = config.StyleConfig{}.Apply(width, height)

			lines := strings.Split(ansi.Strip(slide.View(false, width, height)), "\n")
			if len(lines) != height {
				t.Fatalf("slide is %d lines, want %d:\n%s", len(lines), height, strings.Join(lines, "\n"))
			}
			if !strings.Contains(lines[height-2], "╰") {
				t.Errorf("grid ends above the slide's last row:\n%s", strings.Join(lines, "\n"))
			}
		})
	}
}

// TestSlide_GridsKeepTheirGap checks that the blank lines between two grids
// stay on a slide that is nothing but grids, as they do under a heading.
func TestSlide_GridsKeepTheirGap(t *testing.T) {
	rows := "[row border=rounded]\nfirst\n[/row]\n\n[row border=rounded]\nsecond\n[/row]"
	between := func(body string) string {
		slide, err := NewSlide(body, config.Properties{})
		if err != nil {
			t.Fatalf("NewSlide() failed: %v", err)
		}
		slide.Style = config.StyleConfig{}.Apply(60, 24)
		view := ansi.Strip(slide.View(false, 60, 24))
		return view[strings.Index(view, "first"):strings.Index(view, "second")]
	}
	if alone, under := between(rows), between("# Title\n\n"+rows); alone != under {
		t.Errorf("the rows on their own are drawn\n%s\nand under a heading\n%s", alone, under)
	}
}
