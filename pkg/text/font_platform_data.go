package text

import (
	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// SyntheticItalic reports whether the face at fontPath, chosen for request,
// is drawn slanted: FontPlatformData::SyntheticItalic.
//
// Not implemented yet (LOU-1245).
func SyntheticItalic(fontPath string, request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue) bool {
	return false
}
