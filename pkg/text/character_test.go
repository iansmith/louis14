package text

import "testing"

// Only space, LF, tab and CR collapse (Character::IsCollapsibleSpace,
// platform/text/character.h:150-153 @ a9f50e52): no other Unicode space
// does, the ideographic space, the em space and the no-break space included.
func TestIsCollapsibleSpace(t *testing.T) {
	for _, r := range " \n\t\r" {
		if !IsCollapsibleSpace(r) {
			t.Errorf("IsCollapsibleSpace(%U) = false, want true", r)
		}
	}
	for _, r := range "\f\v\u0085\u00A0\u1680\u2003\u2028\u2029\u202F\u3000X" {
		if IsCollapsibleSpace(r) {
			t.Errorf("IsCollapsibleSpace(%U) = true, want false", r)
		}
	}
}

// The ideographic space is the one other space separator
// (Character::IsOtherSpaceSeparator, platform/text/character.h:155-158 @
// a9f50e52).
func TestIsOtherSpaceSeparator(t *testing.T) {
	if !IsOtherSpaceSeparator('\u3000') {
		t.Error("IsOtherSpaceSeparator(U+3000) = false, want true")
	}
	for _, r := range " \t\u00A0\u2003\u1680" {
		if IsOtherSpaceSeparator(r) {
			t.Errorf("IsOtherSpaceSeparator(%U) = true, want false", r)
		}
	}
}
