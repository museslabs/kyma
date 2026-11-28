package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/museslabs/kyma/internal/config"
	"github.com/museslabs/kyma/internal/tui/transitions"
)

// newTestModel builds a deck where every slide swipes in, showing the first.
func newTestModel(t *testing.T, bodies ...string) (model, []*Slide) {
	t.Helper()

	props := config.Properties{Transition: transitions.Get("swipeLeft", transitions.Fps)}
	var slides []*Slide
	for _, body := range bodies {
		slide, err := NewSlide(body, props)
		if err != nil {
			t.Fatalf("NewSlide() failed: %v", err)
		}
		if n := len(slides); n > 0 {
			slides[n-1].Next, slide.Prev = slide, slides[n-1]
		}
		slides = append(slides, slide)
	}

	m := model{
		slide:        slides[0],
		rootSlide:    slides[0],
		keys:         keys,
		timerDisplay: NewTimerDisplay(),
		globalTimer:  NewTimer(),
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return updated.(model), slides
}

func press(m model, keys ...string) model {
	named := map[string]tea.KeyType{
		"right": tea.KeyRight, "pgdown": tea.KeyPgDown, "f5": tea.KeyF5,
		"end": tea.KeyEnd, "enter": tea.KeyEnter, "esc": tea.KeyEsc,
	}
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if t, ok := named[k]; ok {
			msg = tea.KeyMsg{Type: t}
		}
		updated, _ := m.Update(msg)
		m = updated.(model)
	}
	return m
}

// frames delivers the frame a transition asked for, and the ones after it
// until they stop.
func frames(t *testing.T, m model) model {
	t.Helper()
	for range 1000 {
		updated, cmd := m.Update(transitions.FrameMsg(time.Now()))
		m = updated.(model)
		if cmd == nil {
			return m
		}
	}
	t.Fatal("the transition never finished")
	return m
}

// TestModel_InterruptedTransition presses keys while a transition plays. No
// slide may be left halfway through one, or next and previous stop working.
func TestModel_InterruptedTransition(t *testing.T) {
	tests := []struct {
		name string
		// before is pressed while the next frame is on its way, and after once
		// the frames stop, so an overlay opened in before is open for them.
		before, after []string
		// on is the slide, counted from 1, the presentation ends up on.
		on int
	}{
		{"f5 after pgdown", []string{"pgdown", "f5"}, nil, 1},
		{"end", []string{"right", "end"}, nil, 3},
		{"go to", []string{"right", "g", "3", "enter"}, nil, 3},
		{"go to cancelled", []string{"right", "g"}, []string{"esc"}, 2},
		{"palette cancelled", []string{"right", "p"}, []string{"esc"}, 2},
		{"jump cancelled", []string{"right", "1"}, []string{"esc"}, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, slides := newTestModel(t, "# One", "# Two", "# Three")
			m = frames(t, press(m, tt.before...))
			m = press(m, tt.after...)

			if m.slide != slides[tt.on-1] {
				t.Fatalf("on %q, want %q", m.slide.Data, slides[tt.on-1].Data)
			}
			for i, s := range slides {
				if s.ActiveTransition != nil && s.ActiveTransition.Animating() {
					t.Errorf("slide %d is stuck halfway through %s", i+1, s.ActiveTransition.Name())
				}
			}
		})
	}
}

// TestModel_ReloadDuringTransition saves the deck while a transition plays.
func TestModel_ReloadDuringTransition(t *testing.T) {
	m, _ := newTestModel(t, "# One", "# Two")
	_, reloaded := newTestModel(t, "# One", "# Two")

	m = press(m, "right")
	updated, _ := m.Update(UpdateSlidesMsg{NewRoot: reloaded[0]})
	m = frames(t, updated.(model))
	if m.slide != reloaded[1] {
		t.Errorf("on %q, want %q", m.slide.Data, reloaded[1].Data)
	}
}
