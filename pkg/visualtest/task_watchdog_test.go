package visualtest

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"louis14/pkg/js"
)

// A page the script watchdog gave up is not rendered and compared: its
// render fails, as the test is a TIMEOUT under wptrunner. Otherwise a test
// and a reference that both wait on the clock in a loop are interrupted at
// the same point, paint the same, and pass.
func TestRenderFailsWhenThePageWasGivenUp(t *testing.T) {
	defer func(old time.Duration) { scriptTaskBudget = old }(scriptTaskBudget)
	scriptTaskBudget = 100 * time.Millisecond
	out := filepath.Join(t.TempDir(), "out.png")
	err := RenderHTMLToFile(`<!DOCTYPE html><p>text</p><script>while (true) {}</script>`, out, 200, 100)
	if !errors.Is(err, js.ErrTaskDidNotReturn) {
		t.Errorf("render error = %v, want js.ErrTaskDidNotReturn", err)
	}
}
