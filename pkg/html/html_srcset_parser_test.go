package html

import (
	"fmt"
	"math"
	"testing"
)

// The cases are Blink's (core/html/parser/html_srcset_parser_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the selection
// SrcsetSelectionMatchesImageSet gives, which is stable there.

func TestImageCandidateDefault(t *testing.T) {
	c := emptyImageCandidate()
	if c.Density() != 1 || c.ResourceWidth() != -1 || c.SrcOrigin() || !c.IsEmpty() {
		t.Errorf("empty candidate = density %v, width %d, src origin %v, empty %v",
			c.Density(), c.ResourceWidth(), c.SrcOrigin(), c.IsEmpty())
	}
}

func TestBestFitSourceForImageAttributes(t *testing.T) {
	const (
		png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUg"
		svg = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxMDAiIGhlaWdodD0iMTAwIj4KCTxyZWN0IHdpZHRoPSIxMDAiIGhlaWdodD0iMTAwIiBmaWxsPSJncmVlbiIvPgo8L3N2Zz4K"
		// The long mixed list the Blink test repeats.
		mixed = "1x,,  ,   x    ,2x  , 1x.gif, 3x, 4x.gif 4x 100z, 5x.gif 5, dx.gif dx, 2x.gif   2x ,"
	)
	for _, tc := range []struct {
		dsf, size     float32
		src, srcset   string
		url           string
		density       float32
		resourceWidth int
	}{
		{2.0, 0.5, "", "data:,a 1w, data:,b 2x", "data:,a", 2.0, 1},
		{2.0, 1, "", "data:,a 2w, data:,b 2x", "data:,a", 2.0, 2},
		{2.0, -1, "", "1x.gif 1x, 2x.gif 2x", "2x.gif", 2.0, -1},
		{2.0, -1, "", "1x.gif 1q, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "", "1x.gif 1q, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "", "1x.gif 1x 100h, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "", "1x.gif 1x 100w, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "", "1x.gif 1x 100h 100w, 2x.gif 2x", "2x.gif", 2.0, -1},
		{2.0, -1, "", "1x.gif 1x, 2x.gif -2x", "1x.gif", 1.0, -1},
		{2.0, -1, "", "0x.gif 0x", "0x.gif", 0.0, -1},
		{2.0, -1, "", "0x.gif -0x", "0x.gif", 0.0, -1},
		{2.0, -1, "", "neg.gif -2x", "", 1.0, -1},
		{2.0, -1, "", "1x.gif 1x, 2x.gif 2q", "1x.gif", 1.0, -1},
		{2.0, -1, "", "1x.gif, 2x.gif 2q", "1x.gif", 1.0, -1},
		{2.0, -1, "", "1x.gif  , 2x.gif 2q", "1x.gif", 1.0, -1},
		{2.0, -1, "1x.gif 1x, 2x.gif 2x", "1x.gif 1x, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "1x.gif 1x, 2x.gif 2x", "1x.gif 1x, 2x.gif 2x", "1x.gif", 1.0, -1},
		{1.0, -1, "1x.gif 1x, 2x.gif 2x", "", "1x.gif 1x, 2x.gif 2x", 1.0, -1},
		{2.0, -1, "src.gif", "1x.gif 1x, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "src.gif", "1x.gif 1x, 2x.gif 2x", "1x.gif", 1.0, -1},
		{1.0, -1, "src.gif", "2x.gif 2x", "src.gif", 1.0, -1},
		{2.0, -1, "src.gif", "2x.gif 2x", "2x.gif", 2.0, -1},
		{2.0, -1, "src.gif", "2x.gif 2px", "src.gif", 1.0, -1},
		{2.0, -1, "src.gif", "2x.gif 2ex", "src.gif", 1.0, -1},
		{10.0, -1, "src.gif", "2x.gif 2e1x", "2x.gif", 20.0, -1},
		{2.0, -1, "src.gif", "2x.gif 2e1x", "2x.gif", 20.0, -1},
		{2.0, -1, "src.gif", "2x.gif +2x", "src.gif", 1.0, -1},
		{1.5, -1, "src.gif", "2x.gif 2x", "2x.gif", 2.0, -1},
		{2.5, -1, "src.gif", "2x.gif 2x", "2x.gif", 2.0, -1},
		{2.5, -1, "src.gif", "2x.gif 2x, 3x.gif 3x", "3x.gif", 3.0, -1},
		{2.0, -1, "", "1x,,  ,   x    ,2x  ", "1x", 1.0, -1},
		{2.0, -1, "", ",,1x,,  ,   x    ,2x  ", "1x", 1.0, -1},
		{2.0, -1, "", ",,1x,,", "1x", 1.0, -1},
		{2.0, -1, "", ",1x,", "1x", 1.0, -1},
		{2.0, -1, "", png + " 1x, 2x.gif 2x", "2x.gif", 2.0, -1},
		{2.0, -1, "", png + " 2x, 1x.gif 1x", png, 2.0, -1},
		{2.0, -1, "", mixed, "2x.gif", 2.0, -1},
		{4.0, -1, "", "1x,,  ,   x    ,2x  , 1x.gif, 3x, 4x.gif 4x 100h, 5x.gif 5, dx.gif dx, 2x.gif   2x ,", "2x.gif", 2.0, -1},
		{4.0, -1, "", mixed, "2x.gif", 2.0, -1},
		{1.0, -1, "", mixed, "1x", 1.0, -1},
		{5.0, -1, "", mixed, "2x.gif", 2.0, -1},
		{2.0, -1, "", "1x.gif 1x, " + svg + " 2x", svg, 2.0, -1},
		{2.0, -1, "1x.gif", svg + " 2x", svg, 2.0, -1},
		{2.0, -1, "1x.svg#red", "1x.svg#green 2x", "1x.svg#green", 2.0, -1},
		{2.0, -1, "", "1x.svg#red 1x, 1x.svg#green 2x", "1x.svg#green", 2.0, -1},
		{1.0, 400, "", "400.gif 400w, 6000.gif 6000w", "400.gif", 1.0, 400},
		{1.0, 400, "", "400.gif 400pw, 6000.gif 6000w", "6000.gif", 15.0, 6000},
		{1.0, 400, "fallback.gif", "400.gif 400pw", "fallback.gif", 1.0, -1},
		{1.0, 400, "fallback.gif", "400.gif +400w", "fallback.gif", 1.0, -1},
		{1.0, 400, "", "400.gif 400w 400h, 6000.gif 6000w", "400.gif", 1.0, 400},
		{4.0, 400, "", "400.gif 400w, 6000.gif 6000w", "6000.gif", 15.0, 6000},
		{3.8, 400, "", "400.gif 400w, 6000.gif 6000w", "6000.gif", 15.0, 6000},
		{0.9, 800, "src.gif", "400.gif 400w", "400.gif", 0.5, 400},
		{0.9, 800, "src.gif", "1x.gif 1x, 400.gif 400w", "1x.gif", 1.0, -1},
		{0.9, 800, "src.gif", "1x.gif 0.6x, 400.gif 400w", "1x.gif", 0.6, -1},
		{0.9, 800, "src.gif", "1x.gif 1x, 400.gif 720w", "400.gif", 0.9, 720},
		{0.9, 800, "src.gif", "1x.gif 1x, 400.gif 719w", "1x.gif", 1.0, -1},
		{2.0, 800, "src.gif", "400.gif 400w", "400.gif", 0.5, 400},
		{1.0, 400, "src.gif", "800.gif 800w", "800.gif", 2.0, 800},
		{1.0, 400, "src.gif", "0.gif 0w, 800.gif 800w", "800.gif", 2.0, 800},
		{1.0, 400, "src.gif", "0.gif 0w, 2x.gif 2x", "src.gif", 1.0, -1},
		{1.0, 400, "src.gif", "800.gif 2x, 1600.gif 1600w", "800.gif", 2.0, -1},
		{1.0, 400, "", "400.gif 400w, 2x.gif 2x", "400.gif", 1.0, 400},
		{2.0, 400, "", "400.gif 400w, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, 0, "", "400.gif 400w, 6000.gif 6000w", "400.gif", float32(math.Inf(1)), 400},
		{2.0, -1, "", ", 1x.gif 1x, 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "", ",1x.gif 1x, 2x.gif 2x", "1x.gif", 1.0, -1},
		{1.0, -1, "", ",1x.gif 1.x , 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.2, -1, "", ",1x.gif 1x, 1.4x.gif 1.4x, 2x.gif 2x", "1.4x.gif", 1.4, -1},
		{1.0, -1, "", "inf.gif 0.00000000001x", "inf.gif", 1e-11, -1},
		{1.0, -1, "", "data:,a ( , data:,b 1x, ), data:,c", "data:,c", 1.0, -1},
		{1.0, 1, "", "data:,a 1w 1h", "data:,a", 1.0, 1},
		{1.0, -1, "", ",1x.gif 1x future-descriptor(3x, 4h, whatever), 2x.gif 2x", "2x.gif", 2.0, -1},
		{2.0, -1, "", ",1x.gif 1x future-descriptor(3x, 4h, whatever), 2x.gif 2x", "2x.gif", 2.0, -1},
		{1.0, -1, "", "data:,a 1 w", "", 1.0, -1},
		{1.0, -1, "", "data:,a 1  w", "", 1.0, -1},
		{1.0, -1, "", "data:,a +1x", "", 1.0, -1},
		{1.0, -1, "", "data:,a   +1x", "", 1.0, -1},
		{1.0, -1, "", "data:,a 1.0x", "data:,a", 1.0, -1},
		{1.0, -1, "", "1%20and%202.gif 1x", "1%20and%202.gif", 1.0, -1},
		{1.0, 700, "", "data:,a 0.5x, data:,b 1400w", "data:,b", 2.0, 1400},
	} {
		name := fmt.Sprintf("dsf=%v size=%v src=%.40q srcset=%.60q", tc.dsf, tc.size, tc.src, tc.srcset)
		got := BestFitSourceForImageAttributes(tc.dsf, tc.size, &tc.src, &tc.srcset, nil)
		if got.URL() != tc.url || got.Density() != tc.density || got.ResourceWidth() != tc.resourceWidth {
			t.Errorf("%s: got %q density %v width %d, want %q density %v width %d", name,
				got.URL(), got.Density(), got.ResourceWidth(), tc.url, tc.density, tc.resourceWidth)
		}
	}
}

// An absent attribute is Blink's null String: with no srcset the src
// candidate keeps an unset density (-1), and with neither there is no
// candidate (BestFitSourceForImageAttributes, html_srcset_parser.cc).
func TestBestFitSourceForImageAttributesAbsent(t *testing.T) {
	src := "a.png"
	got := BestFitSourceForImageAttributes(1, 800, &src, nil, nil)
	if got.URL() != "a.png" || got.Density() != -1 || !got.SrcOrigin() {
		t.Errorf("src only: got %q density %v src origin %v", got.URL(), got.Density(), got.SrcOrigin())
	}
	got = BestFitSourceForImageAttributes(1, 800, nil, nil, nil)
	if !got.IsEmpty() || got.Density() != 1 {
		t.Errorf("neither: got %q density %v", got.URL(), got.Density())
	}
}

// With a document, a data: candidate of higher density than the winner is
// taken (AvoidDownloadIfHigherDensityResourceIsInCache).
func TestBestFitSourceForSrcsetAttributePrefersHigherDensityData(t *testing.T) {
	const srcset = "a.png 1x, data:,b 2x"
	if got := BestFitSourceForSrcsetAttribute(1, 800, srcset, nil); got.URL() != "a.png" {
		t.Errorf("no document: got %q, want a.png", got.URL())
	}
	if got := BestFitSourceForSrcsetAttribute(1, 800, srcset, &Document{}); got.URL() != "data:,b" {
		t.Errorf("document: got %q, want data:,b", got.URL())
	}
}

// ImageSourceURL is the <img>'s chosen candidate, else its src
// (HTMLImageElement::ImageSourceURL), and the pixel ratio is the inverse of
// the candidate's density, kept when the candidate has none
// (SetBestFitURLAndDPRFromImageCandidate).
func TestSetBestFitURLAndDPRFromImageCandidate(t *testing.T) {
	img := &Node{Type: ElementNode, TagName: "img", Attributes: map[string]string{"src": "a.png"}}
	if img.ImageSourceURL() != "a.png" || img.ImageDevicePixelRatio() != 1 {
		t.Fatalf("before selection: %q ratio %v", img.ImageSourceURL(), img.ImageDevicePixelRatio())
	}
	srcset := "b.png 2x"
	src := "a.png"
	img.SetBestFitURLAndDPRFromImageCandidate(BestFitSourceForImageAttributes(2, 800, &src, &srcset, nil))
	if img.ImageSourceURL() != "b.png" || img.ImageDevicePixelRatio() != 0.5 {
		t.Errorf("2x: %q ratio %v", img.ImageSourceURL(), img.ImageDevicePixelRatio())
	}
	img.SetBestFitURLAndDPRFromImageCandidate(BestFitSourceForImageAttributes(2, 800, &src, nil, nil))
	if img.ImageSourceURL() != "a.png" || img.ImageDevicePixelRatio() != 0.5 {
		t.Errorf("src without density: %q ratio %v", img.ImageSourceURL(), img.ImageDevicePixelRatio())
	}
	img.SetBestFitURLAndDPRFromImageCandidate(BestFitSourceForImageAttributes(2, 800, nil, nil, nil))
	if img.ImageDevicePixelRatio() != 1 {
		t.Errorf("no candidate: ratio %v", img.ImageDevicePixelRatio())
	}
}
