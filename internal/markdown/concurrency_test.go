package markdown

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// Slides rendered off the UI's goroutine run glamour from several goroutines at
// once. Glamour registers its code style once per process, so the test runs
// itself again in a fresh process, where that registration still has to happen.
func TestRenderer_ConcurrentCodeBlocks(t *testing.T) {
	if os.Getenv("KYMA_TEST_FRESH_PROCESS") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRenderer_ConcurrentCodeBlocks$", "-test.count=1")
		cmd.Env = append(os.Environ(), "KYMA_TEST_FRESH_PROCESS=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("in a fresh process: %v\n%s", err, out)
		}
		return
	}

	// A theme that names a chroma style for its code blocks, with no chroma
	// block of its own.
	theme := filepath.Join(t.TempDir(), "mono.json")
	if err := os.WriteFile(theme, []byte(`{"code_block":{"theme":"monokai"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	custom, err := NewRenderer(theme)
	if err != nil {
		t.Fatal(err)
	}
	dark, err := NewRenderer("dark")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := dark.Render("```go\ny := 2\n```\n", true, 80, 24); err != nil {
			t.Error(err)
		}
	})
	if _, err := custom.Render("```go\nx := 1\n```\n", true, 80, 24); err != nil {
		t.Error(err)
	}
	wg.Wait()
}
