package css

import (
	"strconv"
	"strings"
)

// parseColorWithLegacyRules is HTML's "rules for parsing a legacy colour
// value", for colour attributes (HTMLElement::ParseColorWithLegacyRules,
// core/html/html_element.cc:4229-4258 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It fails for an empty value and
// for `transparent`, which set no colour.
func parseColorWithLegacyRules(value string) (Color, bool) {
	if value == "" {
		return Color{}, false
	}
	value = strings.TrimSpace(value)
	name := asciiToLower(value)
	if name == "transparent" {
		return Color{}, false
	}
	// A 3- or 6-digit hex colour or a named one.
	if (len(value) == 4 || len(value) == 7) && value[0] == '#' {
		// ParseColor takes some that are not hex, so that is checked here.
		if _, err := strconv.ParseUint(value[1:], 16, 32); err == nil {
			if c, ok := ParseColor(value); ok {
				return c, true
			}
		}
	}
	if c, ok := namedColors[name]; ok {
		return c, true
	}
	return parseColorStringWithCrazyLegacyRules(value), true
}

// parseColorStringWithCrazyLegacyRules reads a colour out of any string
// (core/html/html_element.cc:4155-4227 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func parseColorStringWithCrazyLegacyRules(value string) Color {
	const maxColorLength = 128
	digits := make([]byte, 0, maxColorLength+2)
	// Anything but a hex digit is a 0; a character outside the BMP is the two
	// of its UTF-16 code units.
	for _, r := range strings.TrimPrefix(value, "#") {
		if len(digits) >= maxColorLength {
			break
		}
		switch {
		case r < 0x80 && isHexDigit(byte(r)):
			digits = append(digits, byte(r))
		case r > 0xFFFF:
			digits = append(digits, '0', '0')
		default:
			digits = append(digits, '0')
		}
	}
	digits = digits[:min(len(digits), maxColorLength)]
	if len(digits) == 0 {
		return Color{A: 1}
	}
	digits = append(digits, '0', '0')

	hex := func(s []byte) uint8 {
		v, _ := strconv.ParseUint(string(s), 16, 8)
		return uint8(v)
	}
	if len(digits) < 6 {
		return Color{R: hex(digits[0:1]), G: hex(digits[1:2]), B: hex(digits[2:3]), A: 1}
	}
	// Two digits of each third, from its last eight, skipping leading zeros
	// the three share.
	length := len(digits) / 3
	red := length - min(length, 8)
	green, blue := red+length, red+2*length
	for digits[red] == '0' && digits[green] == '0' && digits[blue] == '0' && length-red > 2 {
		red, green, blue = red+1, green+1, blue+1
	}
	return Color{R: hex(digits[red : red+2]), G: hex(digits[green : green+2]), B: hex(digits[blue : blue+2]), A: 1}
}
