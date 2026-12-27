package text

import (
	"math"
	"slices"
	"testing"
	"unicode/utf8"

	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/shaping/ @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// The spacings of the tests: what is added to a character's advance is
// testLetterSpacing, testWordSpacing, or both.
const (
	testLetterSpacing = 3
	testWordSpacing   = 5
)

// testSpacing is the spacing of text with the test values set.
func testSpacing(t *testing.T, text string, allowWordSpacingAnywhere bool) *ShapeResultSpacing {
	t.Helper()
	spacing := NewShapeResultSpacing(text, allowWordSpacingAnywhere)
	if !spacing.SetSpacing(testLetterSpacing, testWordSpacing) {
		t.Fatal("SetSpacing reports no spacing")
	}
	return spacing
}

// oneRunResult is a result of text with one run of script, a glyph of its own
// cluster for each character, each with an advance of 10.
func oneRunResult(text string, rtl bool, script language.Script) *ShapeResult {
	var glyphs []ShapeResultGlyph
	for i := range text {
		glyphs = append(glyphs, ShapeResultGlyph{Glyph: 1, CharacterIndex: i, Advance: 10})
	}
	direction := geometry.DirectionLTR
	if rtl {
		slices.Reverse(glyphs)
		direction = geometry.DirectionRTL
	}
	result := newShapeResult(0, len(text), direction)
	result.insertRun(ShapeResultRun{StartIndex: 0, NumCharacters: len(text), RTL: rtl, Glyphs: glyphs, script: script})
	return result
}

// addedSpacing is what spaced's clusters advance more than plain's, in the
// text's order.
func addedSpacing(plain, spaced *ShapeResult) []float64 {
	before := plain.Clusters()
	var added []float64
	for i, cluster := range spaced.Clusters() {
		added = append(added, cluster.Advance-before[i].Advance)
	}
	return added
}

// ShapeResultSpacing::ComputeSpacing and ShapeResult::ApplySpacing.
func TestApplySpacing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		text     string
		anywhere bool
		script   language.Script
		rtl      bool
		want     []float64 // of each character
	}{
		{name: "space", text: "a b", want: []float64{3, 8, 3}},
		{name: "space at index 0", text: " a", want: []float64{3, 3}},
		{name: "space at index 0, word spacing anywhere", text: " a", anywhere: true, want: []float64{8, 3}},
		{name: "no-break space at index 0", text: "\u00A0a", want: []float64{8, 3}},
		{name: "no-break space", text: "a\u00A0b", want: []float64{3, 8, 3}},
		{name: "tab", text: "a\tb", want: []float64{3, 3, 3}},
		{name: "line feed", text: "a\nb", want: []float64{3, 8, 3}},
		{name: "ideographic space", text: "a\u3000b", want: []float64{3, 3, 3}},
		// Form feed, carriage return, object replacement, ZWSP, ZWNJ, ZWJ,
		// word joiner, ZWNBSP and soft hyphen.
		{name: "zero width", text: "\f\r\uFFFCa\u200B\u200C\u200D\u2060\uFEFF\u00ADb", want: []float64{0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 3}},
		{name: "outside ASCII", text: "é \u65E5", want: []float64{3, 8, 3}},
		{name: "outside the BMP", text: "\U0001F600 \U00020000", want: []float64{3, 8, 3}},
		// Blink reads a UTF-16 code unit, a surrogate here, which is not
		// default-ignorable; Chrome 159 spaces these.
		{name: "default-ignorables outside the BMP", text: "a\U0001D173\U000E0001b", want: []float64{3, 3, 3, 3}},
		{name: "Arabic", text: "\u0645\u0631 \u062D\u0628", script: language.Arabic, rtl: true, want: []float64{0, 0, 8, 0, 0}},
		// The script is the run's, whatever the character's.
		{name: "punctuation in an Arabic run", text: ".a", script: language.Arabic, want: []float64{0, 0}},
		{name: "Arabic characters in a Latin run", text: "\u0645\u0631", script: language.Latin, want: []float64{3, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := tc.script
			if script == 0 {
				script = language.Latin
			}
			spacing := testSpacing(t, tc.text, tc.anywhere)

			var computed []float64
			for i := range tc.text {
				computed = append(computed, spacing.ComputeSpacing(i, isCursiveScript(script)))
			}
			if !slices.Equal(computed, tc.want) {
				t.Errorf("ComputeSpacing gives %v, want %v", computed, tc.want)
			}

			plain, spaced := oneRunResult(tc.text, tc.rtl, script), oneRunResult(tc.text, tc.rtl, script)
			spaced.ApplySpacing(spacing, 0)
			if got := addedSpacing(plain, spaced); !slices.Equal(got, tc.want) {
				t.Errorf("ApplySpacing adds %v, want %v", got, tc.want)
			}
			checkConsistency(t, spaced)
			width := 10 * float64(utf8.RuneCountInString(tc.text))
			for _, w := range tc.want {
				width += w
			}
			if spaced.Width != width || spaced.Runs[0].Width != width {
				t.Errorf("width %v, run %v, want %v", spaced.Width, spaced.Runs[0].Width, width)
			}
		})
	}
}

func TestIsCursiveScript(t *testing.T) {
	for _, script := range []language.Script{language.Arabic, language.Hanifi_Rohingya, language.Mandaic, language.Mongolian, language.Nko, language.Phags_Pa, language.Syriac} {
		if !isCursiveScript(script) {
			t.Errorf("%v is not cursive", script)
		}
	}
	for _, script := range []language.Script{language.Latin, language.Hebrew, language.Common, language.Devanagari, language.Thai} {
		if isCursiveScript(script) {
			t.Errorf("%v is cursive", script)
		}
	}
}

// Only the last glyph of a cluster gets spacing, and no offset changes. In a
// right-to-left run that is the last glyph in visual order.
func TestApplySpacingToCluster(t *testing.T) {
	const text = "A\u0301"
	base := ShapeResultGlyph{Glyph: 1, Advance: 10}
	mark := ShapeResultGlyph{Glyph: 2, OffsetX: -4, OffsetY: -2}
	for _, tc := range []struct {
		direction geometry.Direction
		glyphs    []ShapeResultGlyph // in visual order
	}{
		{geometry.DirectionLTR, []ShapeResultGlyph{base, mark}},
		{geometry.DirectionRTL, []ShapeResultGlyph{mark, base}},
	} {
		result := newShapeResult(0, len(text), tc.direction)
		result.insertRun(ShapeResultRun{NumCharacters: len(text), RTL: tc.direction == geometry.DirectionRTL, Glyphs: tc.glyphs})
		want := slices.Clone(result.Runs[0].Glyphs)
		want[1].Advance += testLetterSpacing
		want[1].spacing = testLetterSpacing

		result.ApplySpacing(testSpacing(t, text, false), 0)

		if !slices.Equal(result.Runs[0].Glyphs, want) {
			t.Errorf("%v: glyphs %+v, want %+v", tc.direction, result.Runs[0].Glyphs, want)
		}
		if result.Width != 13 || result.Runs[0].Width != 13 {
			t.Errorf("%v: width %v, run %v, want 13", tc.direction, result.Width, result.Runs[0].Width)
		}
	}
}

// Each run is spaced by its own script, and the widths are added up again.
func TestApplySpacingToRuns(t *testing.T) {
	const latin, arabic = "a ", "\u0645\u0631"
	result := oneRunResult(latin, false, language.Latin)
	oneRunResult(arabic, false, language.Arabic).CopyRange(0, len(arabic), result)

	result.ApplySpacing(testSpacing(t, latin+arabic, false), 0)

	checkConsistency(t, result)
	if got, want := []float64{result.Runs[0].Width, result.Runs[1].Width, result.Width}, []float64{31, 20, 51}; !slices.Equal(got, want) {
		t.Errorf("widths %v, want %v", got, want)
	}
}

// A shaped mark is in the cluster of its base, and a result's position data
// is of the spaced advances, whether or not it was computed before.
func TestApplySpacingToShapedText(t *testing.T) {
	// q has no precomposed form with U+0301: two glyphs.
	const text, first = "q\u0301 b", "q\u0301"
	font := latinFont()
	for _, direction := range bothDirections {
		plain := shapeText(font, text, direction, 0, -1)
		spaced := shapeText(font, text, direction, 0, -1)
		spaced.EnsurePositionData()
		if got := spaced.NumGlyphs(); got != 4 {
			t.Fatalf("%d glyphs, want 4", got)
		}

		spaced.ApplySpacing(testSpacing(t, text, false), 0)

		checkConsistency(t, spaced)
		// Three clusters, one of them a space.
		if got, want := spaced.Width-plain.Width, float64(3*testLetterSpacing+testWordSpacing); !nearlyEqual(got, want) {
			t.Errorf("%v: %v wider, want %v", direction, got, want)
		}
		spaced.EnsurePositionData()
		plain.EnsurePositionData()
		// Positions are LayoutUnits, each rounded up.
		wider := spaced.CachedWidth(0, len(first)).Sub(plain.CachedWidth(0, len(first))).Float64()
		if math.Abs(wider-testLetterSpacing) > 1.0/32 {
			t.Errorf("%v: the first cluster is %v wider, want %v", direction, wider, testLetterSpacing)
		}
	}
}

// Punctuation in Arabic text is shaped in an Arabic run and gets no
// letter-spacing, as the letters get none; the space gets both.
func TestApplySpacingToShapedArabic(t *testing.T) {
	const text = "\u0645\u0631. \u062D\u0628"
	font := arabicFont(t)
	plain := shapeText(font, text, geometry.DirectionRTL, 0, -1)
	spaced := shapeText(font, text, geometry.DirectionRTL, 0, -1)

	spaced.ApplySpacing(testSpacing(t, text, false), 0)

	if got, want := spaced.Width-plain.Width, float64(testLetterSpacing+testWordSpacing); !nearlyEqual(got, want) {
		t.Errorf("%v wider, want %v", got, want)
	}
}

// The result's offsets plus the text start offset are those of the spacing's
// text (ShapeResult::ApplySpacing).
func TestApplySpacingTextStartOffset(t *testing.T) {
	spacing := testSpacing(t, "xx a", false)
	// The space is not at index 0 of the spacing's text.
	plain, spaced := oneRunResult(" a", false, language.Latin), oneRunResult(" a", false, language.Latin)
	spaced.ApplySpacing(spacing, 2)
	if got, want := addedSpacing(plain, spaced), []float64{8, 3}; !slices.Equal(got, want) {
		t.Errorf("added %v, want %v", got, want)
	}
}

func TestSetSpacing(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		letterSpacing, wordSpacing float64
		has                        bool
		want                       float64 // at the space of "a b"
	}{
		{name: "none"},
		{name: "letter", letterSpacing: 3, has: true, want: 3},
		{name: "word", wordSpacing: 5, has: true, want: 5},
		{name: "negative", letterSpacing: -3, wordSpacing: -5, has: true, want: -8},
		// TextRunLayoutUnit holds multiples of 1/65536 px, truncated toward
		// zero.
		{name: "below the unit", letterSpacing: 1.0 / 100000, wordSpacing: -1.0 / 100000},
		{name: "truncated", letterSpacing: 0.1, has: true, want: 6553.0 / 65536},
		{name: "truncated toward zero", letterSpacing: -0.1, has: true, want: -6553.0 / 65536},
		{name: "clamped", letterSpacing: 1e9, has: true, want: float64(1<<31-1) / 65536},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spacing := testSpacing(t, "a b", false) // whose values are replaced
			if got := spacing.SetSpacing(tc.letterSpacing, tc.wordSpacing); got != tc.has {
				t.Errorf("SetSpacing reports %v, want %v", got, tc.has)
			}
			if got := spacing.ComputeSpacing(1, false); got != tc.want {
				t.Errorf("spacing %v, want %v", got, tc.want)
			}
		})
	}
}

// Spacing is applied once, which a copy of a spaced result remembers
// (ShapeResult::CopyRangeInternal).
func TestApplySpacingOnce(t *testing.T) {
	spacing := testSpacing(t, "ab", false)
	result := oneRunResult("ab", false, language.Latin)
	result.ApplySpacing(spacing, 0)
	for name, r := range map[string]*ShapeResult{"the result": result, "a copy": result.SubRange(0, 1)} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("spacing applied twice")
				}
			}()
			r.ApplySpacing(spacing, 0)
		})
	}
}
