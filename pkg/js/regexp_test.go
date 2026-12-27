package js

import (
	"testing"
	"time"
)

// Regular expressions with characters above U+FFFF find what they do in
// Chrome 159, and what is a syntax error there is one here (LOU-1588).
func TestRegExp(t *testing.T) { runChrome159Scenario(t, "regexp") }

// A page with a few hundred patterns that ignore case and have sets of nearly
// all characters, as a list of words to look for makes, stays far within the
// budget of a task (LOU-1588).
func TestManyRegExpsThatIgnoreCase(t *testing.T) {
	start := time.Now()
	log := runLoggingScript(t, New(), parseHTML(t, logMarkup), `
		var n = 0;
		for (var i = 0; i < 400; i++) {
			if (new RegExp("^\\S+@\\S+\\.\\W." + i, "i").test("a@b.-c" + i)) n++;
		}
		log(n);`)
	if log != "400;" {
		t.Errorf("matches: %s want 400;", log)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("took %v", elapsed)
	}
}
