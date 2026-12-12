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
// byte length needs no offset map; one that changes a length part-way maps
// the bytes before it to themselves, and every byte of a rune that became
// several to that rune's start.
func TestMapRunes_OriginOnlyWhenBytesMove(t *testing.T) {
	upper := func(dst []rune, r rune) []rune {
		if r >= 'a' && r <= 'z' {
			r += 'A' - 'a'
		}
		return append(dst, r)
	}
	if got := mapRunes("abc "+eAcute, upper); got.text != "ABC "+eAcute || got.origin != nil {
		t.Errorf("same-length mapping = %+v, want ABC + accent with a nil origin", got)
	}
	// The two-byte accented letter becomes "e" (one byte) and "x" becomes
	// "xyz" (three).
	got := mapRunes("ab"+eAcute+"xc", func(dst []rune, r rune) []rune {
		switch r {
		case 0x00E9:
			return append(dst, 'e')
		case 'x':
			return append(dst, 'x', 'y', 'z')
		}
		return append(dst, r)
	})
	if want := []int{0, 1, 2, 4, 4, 4, 5, 6}; got.text != "abexyzc" || !reflect.DeepEqual(got.origin, want) {
		t.Errorf("length-changing mapping = %+v, want abexyzc with origin %v", got, want)
	}
	if at := got.mappedOffset(5); at != 6 {
		t.Errorf("mappedOffset(5) = %d, want 6 (the c)", at)
	}
}
