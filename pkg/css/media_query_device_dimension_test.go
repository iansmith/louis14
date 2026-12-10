package css

import "testing"

// TestMediaDeviceDimensionEvaluation covers the device-width /
// device-height features and their min- / max- forms (Media Queries 4
// §4.1, WPT mediaqueries/mq-invalid-media-type-006.html):
// DeviceWidthMediaFeatureEval and DeviceHeightMediaFeatureEval compare the
// length with the device's size
// (third_party/blink/renderer/core/css/media_query_evaluator.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 has no screen apart
// from the viewport, so NewMediaValues gives the device the viewport's
// size.
func TestMediaDeviceDimensionEvaluation(t *testing.T) {
	const vw, vh = 800.0, 600.0

	cases := []struct {
		name string
		mq   string
		want KleeneValue
	}{
		// The exact failing query from mq-invalid-media-type-006 (#invalid2).
		// device-width:768px against an 800px viewport → 800 != 768 → False,
		// so the whole AND is False and the rule must NOT apply.
		{
			name: "screen and (min-width:480px) and (device-width:768px) → False at 800px",
			mq:   "@media screen and (min-width: 480px) and (device-width: 768px)",
			want: KleeneFalse,
		},
		// device-width matching the viewport approximation → True.
		{
			name: "(device-width:800px) → True at 800px",
			mq:   "@media (device-width: 800px)",
			want: KleeneTrue,
		},
		// min-device-width below the viewport → True.
		{
			name: "(min-device-width:480px) → True at 800px",
			mq:   "@media (min-device-width: 480px)",
			want: KleeneTrue,
		},
		// min-device-width above the viewport → False.
		{
			name: "(min-device-width:1000px) → False at 800px",
			mq:   "@media (min-device-width: 1000px)",
			want: KleeneFalse,
		},
		// max-device-height at/above the viewport height → True.
		{
			name: "(max-device-height:600px) → True at 600px",
			mq:   "@media (max-device-height: 600px)",
			want: KleeneTrue,
		},
		// device-height not equal to viewport height → False.
		{
			name: "(device-height:768px) → False at 600px",
			mq:   "@media (device-height: 768px)",
			want: KleeneFalse,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := evalMediaQueryText(t, tc.mq[len("@media"):], vw, vh); got != tc.want {
				t.Errorf("%s evaluates to %v, want %v", tc.mq, got, tc.want)
			}
		})
	}
}
