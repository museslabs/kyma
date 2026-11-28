package transitions

import (
	"math"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/harmonica"
)

type slideDown struct {
	height    int
	fps       int
	spring    harmonica.Spring
	y         float64
	yVel      float64
	animating bool
	direction direction
}

func newSlideDown(fps int) slideDown {
	const frequency = 7.0
	const damping = 0.8

	return slideDown{
		fps:    fps,
		spring: harmonica.NewSpring(harmonica.FPS(fps), frequency, damping),
	}
}

func (t slideDown) Start(_, height int, direction direction) Transition {
	t.height = height
	t.animating = true
	t.y = 0
	t.yVel = 0
	t.direction = direction
	return t
}

func (t slideDown) Animating() bool {
	return t.animating
}

func (t slideDown) Update() (Transition, tea.Cmd) {
	targetY := float64(t.height)

	t.y, t.yVel = t.spring.Update(t.y, t.yVel, targetY)

	if t.y >= targetY {
		t.animating = false
		return t, nil
	}

	return t, Animate(time.Duration(t.fps))
}

// View pushes prev down by y lines and fills the space above with as much of
// next as has come in, so the frame stays as tall as the taller slide.
func (t slideDown) View(prev, next string) string {
	prevLines := strings.Split(prev, "\n")
	nextLines := strings.Split(next, "\n")

	y := min(int(math.Round(t.y)), len(prevLines), len(nextLines))
	n := y + max(len(nextLines)-len(prevLines), 0)

	return strings.Join(slices.Concat(nextLines[len(nextLines)-n:], prevLines[:len(prevLines)-y]), "\n")
}

func (t slideDown) Name() string {
	return "slideDown"
}

func (t slideDown) Opposite() Transition {
	return newSlideUp(t.fps)
}

func (t slideDown) Direction() direction {
	return t.direction
}
