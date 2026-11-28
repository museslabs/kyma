package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	chromaStyles "github.com/alecthomas/chroma/v2/styles"
)

// Slides rendered off the UI's goroutine build code styles from several
// goroutines at once. Themes of the test's own make sure each style is built
// here for the first time.
func TestGetChromaStyle_Concurrent(t *testing.T) {
	dir := t.TempDir()
	var themes []string
	for i, color := range []string{"#ff0000", "#00ff00", "#0000ff"} {
		theme := filepath.Join(dir, fmt.Sprintf("%d.json", i))
		json := `{"code_block":{"chroma":{"text":{"color":"` + color + `"}}}}`
		if err := os.WriteFile(theme, []byte(json), 0o644); err != nil {
			t.Fatal(err)
		}
		themes = append(themes, theme)
	}

	var wg sync.WaitGroup
	for range 2 {
		for _, theme := range themes {
			wg.Go(func() {
				if GetChromaStyle(theme) == nil {
					t.Errorf("no chroma style for %s", theme)
				}
			})
		}
	}
	// Glamour reads chroma's registry for its code blocks meanwhile.
	wg.Go(func() { chromaStyles.Get("monokai") })
	wg.Wait()
}
