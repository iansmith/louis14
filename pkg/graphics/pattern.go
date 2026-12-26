package graphics

// RepeatMode is Blink's Pattern::RepeatMode (platform/graphics/pattern.h:47
// @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159; the same line at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the axes a pattern's tile
// repeats on.
type RepeatMode uint8

const (
	RepeatModeX RepeatMode = 1 << 0
	RepeatModeY RepeatMode = 1 << 1

	RepeatModeNone RepeatMode = 0
	RepeatModeXY   RepeatMode = RepeatModeX | RepeatModeY
)

// IsRepeatX and IsRepeatY are Pattern::IsRepeatX and Pattern::IsRepeatY
// (pattern.h:70, :71 at the same revisions).
func (m RepeatMode) IsRepeatX() bool { return m&RepeatModeX != 0 }
func (m RepeatMode) IsRepeatY() bool { return m&RepeatModeY != 0 }
