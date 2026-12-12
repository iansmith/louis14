package html

import (
	"reflect"
	"testing"
)

// TestFoldQuoteMarksAndSoftHyphens pins the fold table
// (platform/text/unicode_utilities.cc:44-63 @ Chromium a9f50e52) and the
// way back to original byte offsets.
func TestFoldQuoteMarksAndSoftHyphens(t *testing.T) {
	unchanged := foldQuoteMarksAndSoftHyphens("plain 'text'")
	if unchanged.text != "plain 'text'" || unchanged.origin != nil || unchanged.originOffset(5) != 5 || unchanged.mappedOffset(5) != 5 {
		t.Errorf("text with nothing to fold = %+v, want it unchanged with a nil origin", unchanged)
	}

	original := "a" + leftDouble + "b" + rightDouble + softHyphen + rightSingle + gershayim + "c"
	folded := foldQuoteMarksAndSoftHyphens(original)
	if want := "a\"b\"\x00'\"c"; folded.text != want {
		t.Fatalf("folded text = %q, want %q", folded.text, want)
	}
	// One entry per folded byte and one for the end; each is where that
	// rune starts in the original.
	want := []int{0, 1, 4, 5, 8, 10, 13, 15, 16}
	if !reflect.DeepEqual(folded.origin, want) {
		t.Errorf("origin = %v, want %v", folded.origin, want)
	}
	if got := folded.originOffset(len(folded.text)); got != len(original) {
		t.Errorf("origin of the end = %d, want %d", got, len(original))
	}
	// mappedOffset is the way forward: the first folded byte that came from
	// the original offset.
	for foldedAt, originalAt := range want {
		if foldedAt > 0 && want[foldedAt-1] == originalAt {
			continue
		}
		if got := folded.mappedOffset(originalAt); got != foldedAt {
			t.Errorf("mappedOffset(%d) = %d, want %d", originalAt, got, foldedAt)
		}
	}
}

// TestMapRunes_OriginOnlyWhenBytesMove: a mapping that keeps every rune's
// byte length needs no offset map, and one that changes a length part-way
// maps the bytes before it to themselves.
func TestMapRunes_OriginOnlyWhenBytesMove(t *testing.T) {
	upper := func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}
	if got := mapRunes("abc "+eAcute, upper); got.text != "ABC "+eAcute || got.origin != nil {
		t.Errorf("same-length mapping = %+v, want ABC + accent with a nil origin", got)
	}
	// U+0130 (two bytes) lower-cases to "i" (one byte).
	got := mapRunes("ab"+string(rune(0x0130))+"c", func(r rune) rune {
		if r == 0x0130 {
			return 'i'
		}
		return r
	})
	if want := []int{0, 1, 2, 4, 5}; got.text != "abic" || !reflect.DeepEqual(got.origin, want) {
		t.Errorf("length-changing mapping = %+v, want abic with origin %v", got, want)
	}
}
