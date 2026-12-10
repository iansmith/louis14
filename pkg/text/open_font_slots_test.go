package text

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"mazarin/textshape"
)

// The provider has textshape.MaxFonts slots per process and a font opened
// for layout keeps its slot. When they run out, openFont returns FontID -1
// and every later font is measured with estimated advances and not painted.
// That must be reported, once, naming the font that did not open.
//
// no Blink analog: Blink's font cache has no fixed number of slots.
//
// The slots are the process's, so a child process uses them up.
func TestOpenFontReportsExhaustedSlots(t *testing.T) {
	const childEnv = "LOUIS14_OPEN_FONT_SLOTS_CHILD"
	ahem := DefaultFontConfig().Ahem
	if os.Getenv(childEnv) != "" {
		for size := 1; size <= textshape.MaxFonts; size++ {
			if m := openFont(ahem, float64(size)); m.FontID < 0 {
				t.Fatalf("size %d of %d did not open", size, textshape.MaxFonts)
			}
		}
		for size := textshape.MaxFonts + 1; size <= textshape.MaxFonts+3; size++ {
			if m := openFont(ahem, float64(size)); m.FontID >= 0 {
				t.Fatalf("size %d opened with every slot taken", size)
			}
		}
		return
	}

	child := exec.Command(os.Args[0], "-test.run=^TestOpenFontReportsExhaustedSlots$")
	child.Env = append(os.Environ(), childEnv+"=1")
	out, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
	var reports []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "font slots") {
			reports = append(reports, line)
		}
	}
	if len(reports) != 1 {
		t.Fatalf("%d reports of exhausted font slots, want 1:\n%s", len(reports), out)
	}
	if !strings.Contains(reports[0], "Ahem") {
		t.Errorf("the report does not name the font: %s", reports[0])
	}
}
