package css

import "louis14/pkg/html"

// PointerType is blink::mojom::PointerType
// (third_party/blink/public/mojom/webpreferences/web_preferences.mojom:15-20
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The values are bit flags.
type PointerType int

const (
	PointerNone PointerType = 1 << iota
	PointerCoarseType
	PointerFineType
)

// HoverType is blink::mojom::HoverType (web_preferences.mojom:22-26), bit
// flags like PointerType.
type HoverType int

const (
	HoverNone HoverType = 1 << iota
	HoverHoverType
)

// PreferredColorScheme is blink::mojom::PreferredColorScheme.
type PreferredColorScheme int

const (
	PreferredColorSchemeDark PreferredColorScheme = iota
	PreferredColorSchemeLight
)

// PreferredContrast is blink::mojom::PreferredContrast.
type PreferredContrast int

const (
	PreferredContrastNoPreference PreferredContrast = iota
	PreferredContrastMore
	PreferredContrastLess
	PreferredContrastCustom
)

// ForcedColors is blink::ForcedColors.
type ForcedColors int

const (
	ForcedColorsNone ForcedColors = iota
	ForcedColorsActive
)

// Scripting is blink::Scripting.
type Scripting int

const (
	ScriptingNone Scripting = iota
	ScriptingInitialOnly
	ScriptingEnabled
)

// DevicePostureType is blink::mojom::DevicePostureType.
type DevicePostureType int

const (
	DevicePostureContinuous DevicePostureType = iota
	DevicePostureFolded
)

// OutputDeviceUpdateAbilityType is
// blink::mojom::OutputDeviceUpdateAbilityType (web_preferences.mojom:33-36).
type OutputDeviceUpdateAbilityType int

const (
	OutputDeviceUpdateAbilitySlowType OutputDeviceUpdateAbilityType = iota
	OutputDeviceUpdateAbilityFastType
)

// ColorSpaceGamut is blink::ColorSpaceGamut
// (third_party/blink/renderer/platform/graphics/color_space_gamut.h), in
// the classes ColorGamutMediaFeatureEval tells apart.
type ColorSpaceGamut int

const (
	// ColorSpaceGamutSRGB stands for kUnknown, kLessThanNTSC, NTSC and SRGB.
	ColorSpaceGamutSRGB ColorSpaceGamut = iota
	// ColorSpaceGamutP3 stands for kAlmostP3, P3, kAdobeRGB and kWide.
	ColorSpaceGamutP3
	// ColorSpaceGamutBT2020 stands for BT2020, kProPhoto and kUltraWide.
	ColorSpaceGamutBT2020
)

// The media types the evaluator tests for: blink::media_type_names.
const (
	mediaTypeScreen = "screen"
	mediaTypePrint  = "print"
	mediaTypeTv     = "tv"
)

// MediaValues is blink::MediaValues
// (third_party/blink/renderer/core/css/media_values.h, media_values.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): what the media features are
// evaluated against. It holds its values as blink::MediaValuesCached
// (media_values_cached.h) does, in fields, where MediaValuesDynamic reads
// them from the frame.
//
// NewMediaValues gives the values of what louis14 renders: a page on a
// colour screen with a mouse, scripting on. An embedder changes a field
// to render for something else.
//
// Not ported: the container-query values (InlineSize, BlockSize, Stuck*,
// Snapped*, Scrollable*, Scrolled*, AnchoredFallback), which
// MediaQueryFeatureSet keeps out of @media, and the values of features
// whose runtime flag is off (WindowShowState, Resizable,
// GetNavigationControls, PrefersReducedData).
type MediaValues struct {
	// ViewportWidth and ViewportHeight are Width() and Height().
	ViewportWidth, ViewportHeight float64
	// HasViewport is whether the viewport size is known: Width() and
	// Height() having a value. Without it a width- or height-dependent
	// feature evaluates to unknown.
	HasViewport bool

	DeviceWidth, DeviceHeight  int
	DevicePixelRatio           float32
	DeviceSupportsHDR          bool
	ColorBitsPerComponent      int
	MonochromeBitsPerComponent int
	InvertedColors             bool
	PrimaryPointerType         PointerType
	// AvailablePointerTypes is a set of PointerType bits.
	AvailablePointerTypes int
	PrimaryHoverType      HoverType
	// AvailableHoverTypes is a set of HoverType bits.
	AvailableHoverTypes int
	ThreeDEnabled       bool
	MediaType           string
	// DisplayMode is the display-mode keyword of the
	// blink::mojom::DisplayMode value.
	DisplayMode string
	// StrictMode is false for a document in quirks mode.
	StrictMode                 bool
	ColorGamut                 ColorSpaceGamut
	PreferredColorScheme       PreferredColorScheme
	PreferredContrast          PreferredContrast
	PrefersReducedMotion       bool
	PrefersReducedTransparency bool
	ForcedColors               ForcedColors
	HorizontalViewportSegments int
	VerticalViewportSegments   int
	DevicePosture              DevicePostureType
	OutputDeviceUpdateAbility  OutputDeviceUpdateAbilityType
	Scripting                  Scripting
}

// defaultMediaValues are the values of the device louis14 renders for,
// before a viewport is known.
func defaultMediaValues() *MediaValues {
	return &MediaValues{
		DevicePixelRatio:           1,
		ColorBitsPerComponent:      8,
		PrimaryPointerType:         PointerFineType,
		AvailablePointerTypes:      int(PointerFineType),
		PrimaryHoverType:           HoverHoverType,
		AvailableHoverTypes:        int(HoverHoverType),
		ThreeDEnabled:              true,
		MediaType:                  mediaTypeScreen,
		DisplayMode:                "browser",
		StrictMode:                 true,
		ColorGamut:                 ColorSpaceGamutSRGB,
		PreferredColorScheme:       PreferredColorSchemeLight,
		PreferredContrast:          PreferredContrastNoPreference,
		ForcedColors:               ForcedColorsNone,
		HorizontalViewportSegments: 1,
		VerticalViewportSegments:   1,
		DevicePosture:              DevicePostureContinuous,
		OutputDeviceUpdateAbility:  OutputDeviceUpdateAbilityFastType,
		Scripting:                  ScriptingEnabled,
	}
}

// NewMediaValues are the media values of a viewport of the given size.
// louis14 has no screen apart from the viewport, so the device size is the
// viewport's.
func NewMediaValues(viewportWidth, viewportHeight float64) *MediaValues {
	values := defaultMediaValues()
	values.ViewportWidth, values.ViewportHeight = viewportWidth, viewportHeight
	values.HasViewport = true
	values.DeviceWidth, values.DeviceHeight = int(viewportWidth), int(viewportHeight)
	return values
}

// newDocumentMediaValues are the media values of doc in a viewport of the
// given size: NewMediaValues with the colour scheme doc's page prefers
// (MediaValues::CalculatePreferredColorScheme, core/css/media_values.cc:396 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A nil doc, of a node in no
// document, prefers light.
func newDocumentMediaValues(doc *html.Document, viewportWidth, viewportHeight float64) *MediaValues {
	values := NewMediaValues(viewportWidth, viewportHeight)
	if doc != nil && doc.PrefersDarkColorScheme {
		values.PreferredColorScheme = PreferredColorSchemeDark
	}
	return values
}

// lengthResolver is the MediaValues as a CSSLengthResolver, which Blink's
// MediaValues is by inheritance: font-relative units resolve against the
// initial style (MediaValues::CalculateEmSize and the functions after it,
// media_values.cc:236-242) and viewport units against the viewport.
func (v *MediaValues) lengthResolver() calcContext {
	ctx := initialConversionData()
	ctx.viewportWidth, ctx.viewportHeight = v.ViewportWidth, v.ViewportHeight
	return ctx
}
