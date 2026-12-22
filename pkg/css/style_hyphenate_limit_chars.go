package css

// StyleHyphenateLimitChars is the computed hyphenate-limit-chars value; a
// zero count is auto. Mirrors Blink StyleHyphenateLimitChars
// (core/style/style_hyphenate_limit_chars.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which saturates each count at
// 255.
type StyleHyphenateLimitChars struct {
	minWordChars, minBeforeChars, minAfterChars uint8
}

func (l StyleHyphenateLimitChars) MinWordChars() int   { return int(l.minWordChars) }
func (l StyleHyphenateLimitChars) MinBeforeChars() int { return int(l.minBeforeChars) }
func (l StyleHyphenateLimitChars) MinAfterChars() int  { return int(l.minAfterChars) }

// IsAuto reports whether every count is auto.
func (l StyleHyphenateLimitChars) IsAuto() bool { return l == StyleHyphenateLimitChars{} }

// GetHyphenateLimitChars returns the hyphenate-limit-chars value
// (ComputedStyle::HyphenateLimitChars).
func (s *Style) GetHyphenateLimitChars() StyleHyphenateLimitChars {
	return StyleHyphenateLimitChars{}
}
