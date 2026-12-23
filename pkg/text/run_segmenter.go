package text

import (
	"louis14/pkg/css"

	"github.com/go-text/typesetting/language"
)

type RunSegmenterRange struct {
	Start, End           int
	Script               language.Script
	RenderOrientation    RenderOrientation
	FontFallbackPriority FontFallbackPriority
}

// RunSegmenter is not written yet: it finds no run.
type RunSegmenter struct{}

func NewRunSegmenter(text string, orientation css.FontOrientation) *RunSegmenter { return nil }

func (*RunSegmenter) Consume() (r RunSegmenterRange, ok bool) { return r, false }
