package text

// SetSubpixelPositioning sets whether text has fractional advances and
// offsets.
func SetSubpixelPositioning(bool) {}

// SubpixelPositioning reports what SetSubpixelPositioning set.
func SubpixelPositioning() bool { return true }
