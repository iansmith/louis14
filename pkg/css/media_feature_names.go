package css

// The media feature names of blink::media_feature_names
// (third_party/blink/renderer/core/css/media_feature_names.json5 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), one constant per name there:
// k<Name>MediaFeature is <name>MediaFeature here.
const (
	anyHoverMediaFeature                   = "any-hover"
	anyPointerMediaFeature                 = "any-pointer"
	blockSizeMediaFeature                  = "block-size"
	colorMediaFeature                      = "color"
	colorIndexMediaFeature                 = "color-index"
	colorGamutMediaFeature                 = "color-gamut"
	forcedColorsMediaFeature               = "forced-colors"
	gridMediaFeature                       = "grid"
	monochromeMediaFeature                 = "monochrome"
	heightMediaFeature                     = "height"
	hoverMediaFeature                      = "hover"
	widthMediaFeature                      = "width"
	orientationMediaFeature                = "orientation"
	aspectRatioMediaFeature                = "aspect-ratio"
	deviceAspectRatioMediaFeature          = "device-aspect-ratio"
	dynamicRangeMediaFeature               = "dynamic-range"
	videoDynamicRangeMediaFeature          = "video-dynamic-range"
	devicePixelRatioMediaFeature           = "-webkit-device-pixel-ratio"
	deviceHeightMediaFeature               = "device-height"
	deviceWidthMediaFeature                = "device-width"
	displayModeMediaFeature                = "display-mode"
	displayStateMediaFeature               = "display-state"
	fallbackMediaFeature                   = "fallback"
	inlineSizeMediaFeature                 = "inline-size"
	maxColorMediaFeature                   = "max-color"
	maxColorIndexMediaFeature              = "max-color-index"
	maxAspectRatioMediaFeature             = "max-aspect-ratio"
	maxBlockSizeMediaFeature               = "max-block-size"
	minBlockSizeMediaFeature               = "min-block-size"
	maxDeviceAspectRatioMediaFeature       = "max-device-aspect-ratio"
	maxDevicePixelRatioMediaFeature        = "-webkit-max-device-pixel-ratio"
	maxDeviceHeightMediaFeature            = "max-device-height"
	maxDeviceWidthMediaFeature             = "max-device-width"
	maxHeightMediaFeature                  = "max-height"
	maxInlineSizeMediaFeature              = "max-inline-size"
	maxMonochromeMediaFeature              = "max-monochrome"
	maxWidthMediaFeature                   = "max-width"
	maxResolutionMediaFeature              = "max-resolution"
	minColorMediaFeature                   = "min-color"
	minColorIndexMediaFeature              = "min-color-index"
	minAspectRatioMediaFeature             = "min-aspect-ratio"
	minDeviceAspectRatioMediaFeature       = "min-device-aspect-ratio"
	minDevicePixelRatioMediaFeature        = "-webkit-min-device-pixel-ratio"
	minDeviceHeightMediaFeature            = "min-device-height"
	minDeviceWidthMediaFeature             = "min-device-width"
	minHeightMediaFeature                  = "min-height"
	minInlineSizeMediaFeature              = "min-inline-size"
	minMonochromeMediaFeature              = "min-monochrome"
	minWidthMediaFeature                   = "min-width"
	minResolutionMediaFeature              = "min-resolution"
	navigationControlsMediaFeature         = "navigation-controls"
	originTrialTestMediaFeature            = "origin-trial-test"
	pointerMediaFeature                    = "pointer"
	prefersColorSchemeMediaFeature         = "prefers-color-scheme"
	prefersContrastMediaFeature            = "prefers-contrast"
	prefersReducedMotionMediaFeature       = "prefers-reduced-motion"
	prefersReducedDataMediaFeature         = "prefers-reduced-data"
	prefersReducedTransparencyMediaFeature = "prefers-reduced-transparency"
	resolutionMediaFeature                 = "resolution"
	transform3dMediaFeature                = "-webkit-transform-3d"
	scanMediaFeature                       = "scan"
	overflowInlineMediaFeature             = "overflow-inline"
	overflowBlockMediaFeature              = "overflow-block"
	updateMediaFeature                     = "update"
	devicePostureMediaFeature              = "device-posture"
	horizontalViewportSegmentsMediaFeature = "horizontal-viewport-segments"
	verticalViewportSegmentsMediaFeature   = "vertical-viewport-segments"
	snappedMediaFeature                    = "snapped"
	stuckMediaFeature                      = "stuck"
	invertedColorsMediaFeature             = "inverted-colors"
	scriptingMediaFeature                  = "scripting"
	resizableMediaFeature                  = "resizable"
	scrollableMediaFeature                 = "scrollable"
	scrolledMediaFeature                   = "scrolled"
)

// The runtime-enabled features the media query code asks about, with the
// value each has in a stable Chromium at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b
// (third_party/blink/renderer/platform/runtime_enabled_features.json5:
// status "stable" is true; "experimental", "test" and no status are false).
const (
	// CSSScrolledContainerQueries: stable.
	cssScrolledContainerQueriesEnabled = true
	// DevicePosture: stable.
	devicePostureEnabled = true
	// ForcedColors: stable.
	forcedColorsEnabled = true
	// ViewportSegments: stable.
	viewportSegmentsEnabled = true
	// CSSCustomMedia: test.
	cssCustomMediaEnabled = false
	// CSSVideoDynamicRangeMediaQueries: experimental.
	cssVideoDynamicRangeMediaQueriesEnabled = false
	// DesktopPWAsAdditionalWindowingControls: experimental.
	desktopPWAsAdditionalWindowingControlsEnabled = false
	// InvertedColors: experimental.
	invertedColorsEnabled = false
	// MediaQueryNavigationControls: no status.
	mediaQueryNavigationControlsEnabled = false
	// PrefersReducedData: experimental.
	prefersReducedDataEnabled = false
	// OriginTrialsSampleAPI: an origin trial, off without a token.
	originTrialsSampleAPIEnabled = false
)
