package wtf

import "testing"

// TestItalicMathVariant: ItalicMathVariant (platform/wtf/text/
// math_transform.cc @ feb46ee808abee961e9321277b70b55697d3f8ad), the
// italic column of the table of MathML Core, Appendix C.2.
func TestItalicMathVariant(t *testing.T) {
	tests := []struct{ in, want rune }{
		{'A', 0x1d434}, {'Z', 0x1d44d}, {'a', 0x1d44e}, {'z', 0x1d467},
		// The hole in the block: PLANCK CONSTANT.
		{'h', 0x210e},
		{0x0131, 0x1d6a4}, {0x0237, 0x1d6a5},
		{0x0391, 0x1d6e2}, {0x03a9, 0x1d6fa}, {0x03b1, 0x1d6fc}, {0x03c9, 0x1d714},
		{0x03f4, 0x1d6f3}, {0x2207, 0x1d6fb}, {0x2202, 0x1d715}, {0x03f5, 0x1d716},
		{0x03d1, 0x1d717}, {0x03f0, 0x1d718}, {0x03d5, 0x1d719}, {0x03f1, 0x1d71a}, {0x03d6, 0x1d71b},
		// Unchanged.
		{'1', '1'}, {' ', ' '}, {0x03a2, 0x03a2}, {0x03dc, 0x03dc}, {0x03dd, 0x03dd}, {0x00e9, 0x00e9}, {0x1d434, 0x1d434},
	}
	for _, tt := range tests {
		if got := ItalicMathVariant(tt.in); got != tt.want {
			t.Errorf("ItalicMathVariant(%U) = %U, want %U", tt.in, got, tt.want)
		}
	}
}
