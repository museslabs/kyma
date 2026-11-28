package transitions

import (
	"strings"
	"testing"
)

// TestSlideUpAndDown_MoveTheSlidesByY checks which lines slide up and slide
// down draw once the spring has moved y lines. Each frame is as tall as the
// slides: a taller one does not fit the terminal, which the app reports
// instead of drawing the slide.
func TestSlideUpAndDown_MoveTheSlidesByY(t *testing.T) {
	prev, next := "p0\np1\np2\np3", "n0\nn1\nn2\nn3"

	tests := []struct {
		name string
		tr   Transition
		want string
	}{
		{"slideUp/start", slideUp{y: 0}, prev},
		{"slideUp/one line in", slideUp{y: 1}, "p1\np2\np3\nn0"},
		{"slideUp/overshoot", slideUp{y: 9}, next},
		{"slideDown/start", slideDown{y: 0}, prev},
		{"slideDown/one line in", slideDown{y: 1}, "n3\np0\np1\np2"},
		{"slideDown/overshoot", slideDown{y: 9}, next},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tr.View(prev, next); got != tt.want {
				t.Errorf("View() = %q, want %q", got, tt.want)
			}
		})
	}

	// A slide too tall for the terminal stays too tall for the whole
	// transition, so the app shows its error screen, not a cropped copy.
	t.Run("taller next", func(t *testing.T) {
		for _, tr := range []Transition{slideUp{y: 1}, slideDown{y: 1}} {
			if got := strings.Count(tr.View(prev, next+"\nn4"), "\n") + 1; got != 5 {
				t.Errorf("%s: frame is %d lines tall, want 5", tr.Name(), got)
			}
		}
	})
}
