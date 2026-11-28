package tui

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/museslabs/kyma/internal/config"
)

// image is how a still slide draws a kitty image: the command, anchored where
// the cursor stands, then the cells it covers.
const image = "\x1b7\x1b_Ga=T,f=24,s=1,v=1;AAAA\x1b\\\x1b8"

func TestPlaceOverlay_KeepsEscapeCodesWhole(t *testing.T) {
	bg := "│" + image + "\x1b[1;35mHello there, slide text\x1b[0m        │\n" +
		"│second line of the slide              │"
	out := placeOverlay(3, 0, "TIMER\nTIMER", bg)

	if before, _, _ := strings.Cut(out, "TIMER"); !strings.Contains(before, image) {
		t.Errorf("the image command was cut apart: %q", before)
	}
	if n := strings.Count(out, "\x1b_G"); n != 1 {
		t.Errorf("the image command is sent %d times, want 1: %q", n, out)
	}
	bgLines := strings.Split(bg, "\n")
	for i, line := range strings.Split(out, "\n") {
		if got, want := ansi.StringWidth(line), ansi.StringWidth(bgLines[i]); got != want {
			t.Errorf("line %d is %d cells wide, want %d: %q", i, got, want, line)
		}
		plain := ansi.Strip(line)
		if at := strings.Index(plain, "TIMER"); at < 0 || ansi.StringWidth(plain[:at]) != 3 {
			t.Errorf("line %d does not have the overlay at column 3: %q", i, plain)
		}
	}
}

// The renderer opens every still slide with a delete-images command. Sent
// again with the timer's lines, it would wipe the images on the lines Bubble
// Tea doesn't redraw.
func TestPlaceOverlay_DropsImageDeletesUnderIt(t *testing.T) {
	const del = "\x1b_Ga=d\x1b\\"
	bg := "│" + del + "first line of the slide │\n" +
		"│second line of the slide│\n" +
		"│" + del + "third line of the slide │"
	lines := strings.Split(placeOverlay(3, 0, "TT\nTT", bg), "\n")

	for i, line := range lines[:2] {
		if strings.Contains(line, "\x1b_G") {
			t.Errorf("line %d under the overlay deletes images: %q", i, line)
		}
	}
	if !strings.Contains(lines[2], del) {
		t.Errorf("the line below the overlay lost its delete: %q", lines[2])
	}
}

func TestPlaceOverlay_KeepsWideCharactersInTheirCells(t *testing.T) {
	for name, bg := range map[string]string{
		"joined emoji":     "│\U0001F469‍\U0001F469‍\U0001F467 and some more text here│",
		"cut on the right": "│" + strings.Repeat("世界", 5) + "│",
		"decomposed é":     "│abe\u0301e\u0301e\u0301e\u0301 and more text│",
	} {
		for x := 1; x < 6; x++ {
			out := placeOverlay(x, 0, "TT", bg)
			if got, want := ansi.StringWidth(out), ansi.StringWidth(bg); got != want {
				t.Errorf("%s at x=%d: line is %d cells wide, want %d: %q", name, x, got, want, out)
			}
		}
	}
}

// An image anchored on a covered cell, even the overlay's first one, would be
// drawn over the overlay.
func TestPlaceOverlay_DropsImagesItCovers(t *testing.T) {
	for x := 1; x < 5; x++ {
		bg := "│ab" + image + "cdefgh and some more text│"
		if out := placeOverlay(x, 0, "TT", bg); x > 1 && x <= 3 && strings.Contains(out, "\x1b_G") {
			t.Errorf("x=%d: the image under the overlay is still sent: %q", x, out)
		} else if x == 1 || x > 3 {
			if n := strings.Count(out, "\x1b_G"); n != 1 {
				t.Errorf("x=%d: the image next to the overlay is sent %d times, want 1: %q", x, n, out)
			}
		}
	}
}

func TestPlaceOverlay_KeepsCombiningMarksWithTheirBase(t *testing.T) {
	bg := "│abe\u0301xyz and more text│"
	out := placeOverlay(1, 0, "TTT", bg)
	if want := "TTTxyz"; !strings.Contains(ansi.Strip(out), want) {
		t.Errorf("a combining mark landed on the overlay: %q, want %q in it", ansi.Strip(out), want)
	}
}

// A left-aligned still slide opens its first line with the delete-images
// command, right where the timer goes.
func TestTimer_OverStillSlide(t *testing.T) {
	props, err := config.NewProperties("style:\n  layout: left\n")
	if err != nil {
		t.Fatal(err)
	}
	slide, err := NewSlide("# Title\n\nsome text", props)
	if err != nil {
		t.Fatal(err)
	}
	slide.Timer = NewTimer().Start()
	m := model{
		slide:        slide,
		rootSlide:    slide,
		width:        80,
		height:       24,
		globalTimer:  NewTimer().Start(),
		timerDisplay: NewTimerDisplay().ToggleVisible(),
	}

	lines := strings.Split(m.View(), "\n")
	for i, line := range lines {
		if w := ansi.StringWidth(line); w != m.width {
			t.Errorf("line %d is %d cells wide, want %d: %q", i, w, m.width, line)
		}
	}
	for i, line := range lines[1:3] {
		if strings.Contains(line, "\x1b_G") {
			t.Errorf("timer line %d carries an image command: %q", i+1, line)
		}
	}
	plain := ansi.Strip(lines[1])
	if at := strings.Index(plain, "Total"); at < 0 || ansi.StringWidth(plain[:at]) != 4 {
		t.Errorf("the timer is not at column 4: %q", plain)
	}
}

// The jump prompt draws the slide's images as block art, as the palette and
// go-to do, so it has to delete them. With the timer up, the slide's own
// delete is dropped from the timer's lines, and every jump closed without
// moving would place the images again over the old ones.
func TestJump_DeletesImages(t *testing.T) {
	props, err := config.NewProperties("")
	if err != nil {
		t.Fatal(err)
	}
	slide, err := NewSlide("# Title\n\nsome text", props)
	if err != nil {
		t.Fatal(err)
	}
	jump := NewJump().SetShowing(true)
	m := model{slide: slide, rootSlide: slide, width: 80, height: 24, jump: &jump}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	m.View()
	os.Stdout = stdout
	w.Close()
	printed, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(printed), "\x1b_Ga=d\x1b\\") {
		t.Errorf("the jump prompt does not delete the slide's images: %q", printed)
	}
}
