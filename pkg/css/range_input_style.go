package css

import (
	"strconv"

	"louis14/pkg/html"
)

// The styles of an <input type=range> and of the slider in its user-agent
// shadow tree (core/html/resources/html.css:843-899). Line numbers are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// sliderThumbSize is the width and height of a slider's thumb
// (LayoutTheme::AdjustSliderThumbSize, core/layout/layout_theme.cc:582-598);
// zoom is not modelled.
const sliderThumbSize = "16px"

// applyRangeInputUserAgentStyles gives style the UA rules of a range input
// (html.css:843-859 and :897-899). Without a baseline of its own the box
// synthesizes one off its border box (RangeInputType::AdjustStyle, core/html/
// forms/range_input_type.cc:298-301).
func applyRangeInputUserAgentStyles(node *html.Node, style *Style) {
	applyFormControlTextStyles(style)
	style.Set("text-align", "start")
	style.Set("appearance", "auto")
	style.Set("box-sizing", "content-box")
	expandShorthand(style, "padding", "0px")
	expandShorthand(style, "border", "none")
	expandShorthand(style, "margin", "2px")
	if html.IsDisabledFormControl(node) {
		style.Set("background-color", "transparent")
		style.Set("color", "#c5c5c5")
	} else {
		style.Set("background-color", "white")
		style.Set("color", "#101010")
	}
	style.Set(InternalInlineBlockBaselineEdgeProperty, "border-box")
}

// applySliderUserAgentStyles gives style the UA rules of node when it is a part
// of a slider (html.css:861-895).
//
// No Blink analog for the look of the thumb: ThemePainter draws it. Nor for
// its margin, which puts it where the value is: layout moves the thumb there
// (AdjustSliderThumbInlineOffset, core/layout/block_layout_algorithm.cc:
// 4066-4075).
func applySliderUserAgentStyles(node *html.Node, style *Style) {
	part, input := html.SliderPartOf(node)
	if part == html.SliderPartNone {
		return
	}
	style.Set("box-sizing", "border-box")
	switch part {
	case html.SliderPartContainer:
		style.Set("display", "flex")
		expandShorthand(style, "flex", "1")
		expandShorthand(style, "min-inline-size", "0px")
		if html.DataList(input) != nil {
			expandShorthand(style, "min-block-size", "22px")
		}
	case html.SliderPartTrack:
		expandShorthand(style, "flex", "1")
		expandShorthand(style, "min-inline-size", "0px")
		style.Set("align-self", "center")
	case html.SliderPartThumb:
		style.Set("width", sliderThumbSize)
		style.Set("height", sliderThumbSize)
		ratio := strconv.FormatFloat(html.RatioValue(input), 'f', -1, 64)
		expandShorthand(style, "margin-inline-start", "calc("+ratio+" * (100% - "+sliderThumbSize+"))")
		expandShorthand(style, "border-radius", "50%")
		if html.IsDisabledFormControl(input) {
			style.Set("background-color", "#cbcbcb")
		} else {
			style.Set("background-color", "#0075ff")
		}
	}
}

// adjustSliderStyle makes the changes to the computed style of node, a part of
// a slider, that depend on other computed values: a container with a list of
// values is centered in the input (StyleAdjuster::AdjustSliderContainerStyle,
// core/css/resolver/style_adjuster.cc:517-538), and the track of an input with
// an `appearance` shows the bar that ThemePainter draws there.
func adjustSliderStyle(node *html.Node, style *Style, styles map[*html.Node]*Style) {
	part, input := html.SliderPartOf(node)
	if part == html.SliderPartNone {
		return
	}
	horizontal := !IsVerticalWritingMode(style)
	switch part {
	case html.SliderPartContainer:
		if horizontal && html.DataList(input) != nil {
			style.Set("align-self", "unsafe center")
		}
	case html.SliderPartTrack:
		if _, ok := nativeAppearance(styles[input]); !ok {
			return
		}
		inner, outer := "calc(100% - 2px) 6px", "100% 8px"
		if !horizontal {
			inner, outer = "6px calc(100% - 2px)", "8px 100%"
		}
		style.Set("background-image", "linear-gradient(#efefef, #efefef), linear-gradient(#b2b2b2, #b2b2b2)")
		style.Set("background-size", inner+", "+outer)
		style.Set("background-position", "center")
		style.Set("background-repeat", "no-repeat")
	}
}
