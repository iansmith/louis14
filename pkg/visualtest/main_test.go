package visualtest

import (
	"os"
	"testing"

	"louis14/pkg/text"
)

// TestMain turns subpixel positioning off (text.SetSubpixelPositioning) for every
// render of the package, the WPT reftests among them. Some of those compare an
// edge that is where a glyph ends with one at a whole pixel, and match only if
// the glyphs advance by whole pixels: css-text-decor/text-decoration-inset-011
// and css-text-decor/text-underline-offset-calc.
func TestMain(m *testing.M) {
	text.SetSubpixelPositioning(false)
	os.Exit(m.Run())
}
