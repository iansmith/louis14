package wtf

import "strings"

// NormalizeLineEndingsToLF makes each CR LF and each lone CR of text an LF.
// Mirrors NormalizeLineEndingsToLf (platform/wtf/text/line_ending.cc:174 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which is also what
// NormalizeLineEndingsToNative (:210) does on a platform that is not Windows.
func NormalizeLineEndingsToLF(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
