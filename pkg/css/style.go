package css

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/graphics"
	"louis14/pkg/html"
)

// URLData mirrors Blink's `CSSUrlData` (`core/css/css_url_data.h:57-150` @
// chromium-main bf955d02bf0b0c67868b2e62359c0af199af9acc): a parsed
// `url(...)` reference carries both the relative form (as written in the
// source) and the absolute form (resolved against the parsing
// document's base URL at parse time). louis14 stores both so consumers
// fetch by `Absolute` while `Relative` survives for serialization /
// getComputedStyle / cross-document re-resolution on the next cascade pass.
type URLData struct {
	Relative string // The original `url()` inner value as written.
	Absolute string // Resolved against the owning document's BaseDir.
}

type Style struct {
	Properties     map[string]string
	ViewportWidth  float64 // Viewport width in pixels (for vw/vmin/vmax units)
	ViewportHeight float64 // Viewport height in pixels (for vh/vmin/vmax units)
	ChWidth        float64 // The font's ZeroWidth (css.Font.ZeroWidth); valid only when HasZeroWidth

	// HasZeroWidth reports that a font selector set ChWidth, so a ChWidth of
	// 0 is a real zero-advance "0" glyph. ChWidth already has the no-glyph
	// 0.5em / upright 1em fallback baked in (SimpleFontData::ZeroInlineSize);
	// false only means no selector ran, and chScale then falls back itself.
	// Set together with ChWidth by SetZeroWidth. Mirrors Blink's
	// FontMetrics::HasZeroWidth / SetZeroWidth (platform/fonts/
	// font_metrics.h:178/:173 @ 5992657f556bcd9d207a4aca187488462f027cab).
	HasZeroWidth bool

	// UsedFontSize is the post-`font-size-adjust` font-size in pixels; 0 is a
	// valid value (font-size-adjust: 0 — glyphs collapse to invisible). Read
	// UsedFontSizeSet to distinguish "not yet computed" from "intentionally
	// zero". CSS Fonts 5 §1.7: the used font-size becomes
	//   specified_size * (adjust_value / first_font.actual_aspect_ratio)
	// when font-size-adjust is set to a <number>. All font-relative units on
	// this element (em, ex, ch, …) resolve against the used font-size; child
	// elements still inherit the *computed* (pre-adjust) size for their own
	// em resolution per Fonts 5. Mirrors Blink's `FontDescription::EffectiveSize`
	// at third_party/blink/renderer/platform/fonts/font_description.cc.
	UsedFontSize    float64
	UsedFontSizeSet bool

	// XHeight is the measured x-height in pixels of the element's font at the
	// used font-size (0 = not measured; ex unit then falls back to 0.5em).
	// Filled at cascade time by Style.UpdateFont, like ChWidth.
	XHeight float64

	// CapHeight is the measured cap-height in pixels of the element's font at
	// the used font-size (0 = not measured; cap unit then falls back to 0.7em).
	// Sourced from the OS/2 sCapHeight metric. Mirrors Blink's
	// FontMetrics::CapHeight() in font_metrics.h at SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Filled at cascade time by
	// Style.UpdateFont, like XHeight.
	CapHeight float64

	// LineSpacing is the measured line spacing in pixels of the element's
	// primary font at the used font-size, what line-height: normal computes
	// to (0 = not measured; GetLineHeight then falls back to 1.2em). Filled
	// at cascade time by Style.UpdateFont, like XHeight.
	LineSpacing float64

	// LhSize is the computed line-height in pixels of the element (0 = not
	// computed; lh unit then falls back to 1.2em). CSS Values 4 §6.1: the lh
	// unit equals the element's computed line-height. Mirrors Blink's
	// FontSizes::Lh() → CSSToLengthConversionData::FontSizes at SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Filled at cascade time by
	// Style.UpdateLineHeight, once line-height is computed.
	LhSize float64

	// IcWidth is the measured advance width of U+6C34 (水) in pixels of the
	// element's font at the used font-size; valid only when
	// HasIdeographicInlineSize. Filled at cascade time by Style.UpdateFont,
	// like ChWidth. CSS Values 4 §6.1: the ic unit equals the advance measure
	// of the full-width CJK character U+6C34.
	IcWidth float64

	// HasIdeographicInlineSize reports that IcWidth was measured from a U+6C34
	// primary font that has the 水 glyph, so an IcWidth of 0 is a real zero
	// advance (ic = 0) rather than "no 水 glyph" (ic falls back to 1em).
	// Together with IcWidth it is Blink's std::optional<float>
	// SimpleFontData::IdeographicInlineSize (platform/fonts/
	// simple_font_data.h:111), which CSSToLengthConversionData::FontSizes::Ic
	// replaces with Em only when it has no value (core/css/
	// css_to_length_conversion_data.cc:139-152), both @
	// 5992657f556bcd9d207a4aca187488462f027cab.
	HasIdeographicInlineSize bool

	// BaseDir is the owning document's BaseDir, propagated by the cascade
	// (see ApplyStylesToDocument). Used by inline `style=""` parsing in
	// cascade.go (via NewParserContext(s.BaseDir)) and as the cross-
	// document re-stamp signal for the LOU-137 v2 adoptNode path
	// (when a moved node lands in a new document, the next cascade pass
	// re-stamps this field). Empty for top-level documents.
	//
	// It is also the base an <img src> is completed against at layout
	// (getImgIntrinsicInfo) and at paint (newPaintLayer), as
	// Document::CompleteURL does
	// (third_party/blink/renderer/core/dom/document.cc:7553 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	//
	// Post-LOU-138 phase 7: getter-time `url()` resolution no longer
	// reads this field — typed wrappers (CSSImageValue / CSSURIValue)
	// store the parse-time-resolved absolute form and consumers read
	// .Data.Absolute directly. Filter / backdrop-filter values likewise
	// carry pre-resolved URLs in their URLData.
	BaseDir string

	// AppliedTextDecorations is the accumulated text-decoration vector for this
	// element. CSS Text Decor 3 §2: text-decoration is NOT inherited; instead,
	// each box that establishes a text decoration appends an AppliedTextDecoration
	// to its parent's vector. A child cannot remove an ancestor's entry.
	// Mirrors Blink's `AppliedTextDecorationVector` on `ComputedStyle`
	// (third_party/blink/renderer/core/style/applied_text_decoration.h:50 at
	// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Populated post-cascade by
	// ResolveAppliedTextDecorations.
	AppliedTextDecorations []AppliedTextDecoration

	// CascadedProps records the longhand property names that received a
	// cascaded value on THIS element's own cascade (UA defaults,
	// presentational attributes, author rules, inline style) — as opposed to
	// values that arrive via inheritance (ApplyInheritedProperties) after
	// ComputeStyle returns. A declaration whose cascaded value is the literal
	// `inherit` keyword is excluded: it re-inherits and must not count as
	// "specified on the element". Nil for styles built outside the cascade
	// (anonymous boxes, pseudo-element styles, hand-assembled test styles) —
	// nil means "not recorded", and ::first-line application then falls back
	// to the LOU-179 value-comparison heuristic (firstLineDeclaredProps),
	// because pseudo-element styles DO declare properties that must keep
	// outranking ::first-line (e.g. a ::first-letter color, CSS Pseudo-4
	// §7.3.3).
	//
	// Consumed by pkg/layout's ::first-line application: Blink re-resolves
	// each first-line inline with the parent's first-line style as the
	// inheritance parent (StyleRequest(kPseudoIdFirstLineInherited, …),
	// LayoutObject::FirstLineStyleWithoutFallback, layout_object.cc:4386-4404
	// @ Chromium 906a32d8634edf17db094507908f439bd9b52de5), so an element's
	// own matched declarations outrank inherited ::first-line values; this
	// set is the minimal louis14 analog of that re-application.
	//
	// Shared by reference across Clone(); never mutated post-cascade.
	CascadedProps map[string]bool

	// baseComputedStyle is the style without the values of the element's CSS
	// animations and transitions, nil when the style has none.
	// Mirrors ComputedStyle::GetBaseComputedStyle()
	// (core/style/computed_style.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The before-change style of
	// the transitions is built from it.
	baseComputedStyle *Style

	// explicitInheritance is the set of properties whose cascaded value on
	// this element is the `inherit` keyword: the complement of CascadedProps
	// among the element's declarations, recorded with it. The per-property
	// form of ComputedStyle::HasExplicitInheritance() (core/style/
	// computed_style.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
	// CSSAnimations::EnsureAfterChangeStyleIfNecessary reads to tell whether
	// a property that does not inherit by default can carry an ancestor's
	// animated value. Keyed by the physical longhand once a logical
	// declaration is mapped to it (resolveDirectionAwareProperties). Shared
	// by reference across Clone() and never mutated: a change replaces the
	// map (setExplicitInheritance).
	explicitInheritance map[string]bool

	// declaredLengths holds the element's own values that the cascade rewrote
	// (declaredLength), by property; an inherited value has none. No Blink
	// analog: Blink runs the cascade again when a ::first-line font changes
	// what a value computes to (lengthForFont, ResolveFirstLineFont). Shared by
	// reference across Clone() and never mutated: a change replaces the map
	// (keepDeclaredLength).
	declaredLengths map[string]declaredLength

	// activeInterpolationsForAnimations is the set of properties the
	// element's CSS animations set in this style. Mirrors the keys of
	// CSSAnimationUpdate::ActiveInterpolationsForAnimations()
	// (core/animation/css/css_animation_update.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which keep a transition of
	// the same property from starting.
	activeInterpolationsForAnimations map[string]bool

	// cascadePositions is the cascade position each direction-aware
	// property was last set at, and cascadeSeq the order counter it draws
	// from (setCascadePosition), for resolveDirectionAwareProperties.
	cascadePositions map[string]cascadePosition
	cascadeSeq       int32

	// FontFeatureValues is the document-wide @font-feature-values rule list,
	// snapshot at cascade time. CSS Fonts 4 §11.4: named alternates in
	// `font-variant-alternates: stylistic(name) | styleset(name) | …` resolve
	// against this list, filtered by the element's first font-family.
	// Mirrors Blink's CSSFontFeatureValuesStorage attached to ComputedStyle
	// (third_party/blink/renderer/platform/fonts/font_feature_values_storage.h
	// at Chromium SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	//
	// Shared by reference across all Style values in a document — never
	// mutated post-cascade, so the slice can be safely reused.
	FontFeatureValues []FontFeatureValuesRule

	// HasAuthorHighlightColors is set on HIGHLIGHT pseudo-element styles
	// (::selection / ::target-text / ::highlight(name)) when an author rule
	// anywhere in the style's highlight inheritance chain set `color` or
	// `background-color` — CSS Pseudo-4 §highlight-cascade's "paired
	// defaults" gate: the UA default highlight color pair applies only when
	// NO author highlight color exists in the chain. Mirrors Blink's
	// monotonic ComputedStyle flag of the same name
	// (computed_style_extra_fields.json5:903-911 and
	// HighlightStyleUtils::UseDefaultHighlightColors,
	// core/highlight/highlight_style_utils.cc:241-250, both @ Chromium main
	// 72259ecfb56eacf259e21783dd2b31608ac951a3) — monotonic because a child
	// highlight style starts as a clone of the parent highlight style
	// (highlight inheritance, see ComputeHighlightPseudoElementStyle), so an
	// ancestor's author colors keep suppressing the UA pair for the whole
	// subtree. Meaningless (always false) on non-highlight styles.
	HasAuthorHighlightColors bool

	// UAShadowHostData is set on the style of an <img> showing fallback
	// content (html.LayoutDispositionFallbackContent) by AdjustHostStyle; it
	// carries the host's sizing and alt/src values to the alt-text shadow
	// elements' style callbacks. Mirrors ComputedStyle's
	// StyleUAShadowHostData (style_ua_shadow_host_data.h @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520). Nil otherwise. Shared by
	// reference across Clone(); never mutated after AdjustHostStyle.
	UAShadowHostData *StyleUAShadowHostData

	// fontSelector is the font lookup Style.UpdateFont builds this style's
	// font from. The cascade sets it on every element style
	// (ApplyStylesToDocumentWithFontSelector); pseudo-element styles take the
	// originating element's, and Clone / anonymous styles copy it through
	// copyStyleResolutionContext, so any style can re-build its font after a
	// late font-property write. nil = no fonts (unit fallbacks). Mirrors the
	// FontSelector a Blink Font carries (Font::GetFontSelector,
	// platform/fonts/font.h:195/253 @ 5992657f556bcd9d207a4aca187488462f027cab),
	// which FontBuilder::ComputeFontSelector reuses for a style whose
	// font-family is not set (core/css/resolver/font_builder.cc:647).
	fontSelector FontSelector

	// resolver is what the document's cascade resolved this element's style
	// with, for the transitions of its pseudo-elements
	// (ApplyPseudoElementTransitions); nil for a style built outside that
	// cascade.
	resolver *styleResolver

	// documentColorSchemes is the page and preferred colour schemes of the
	// element's document, which its used colour scheme depends on
	// (UsedColorSchemeDark). Every style of the document's cascade has it, as
	// every ComputedStyle of a Blink document is built from that document's
	// initial style (StyleResolver::InitialStyleBuilderForElement,
	// core/css/resolver/style_resolver.cc:2392 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	documentColorSchemes documentColorSchemes

	// animationTainted holds the custom properties whose computed value an
	// animation or transition gave, or was substituted from such a value: a
	// var() of one is invalid in the animation and transition properties
	// (CSSVariableData::IsAnimationTainted, core/css/css_variable_data.h:102 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
	// CSS Variables 1 §2.2). Shared by reference across Clone(); never
	// mutated post-cascade.
	animationTainted map[string]bool

	// scopeFrame is the element's styleScopeFrame from the cascade pass,
	// kept so its pseudo-elements match within it, as Blink recalcs a
	// pseudo-element within its originating element's StyleScopeFrame
	// (Element::RecalcStyle, core/dom/element.cc:5126-5167 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A pure cache, nil
	// outside the cascade; Clone drops it.
	scopeFrame *styleScopeFrame

	// remFontSize is the computed font-size of the document's root element,
	// the rem unit's size for this style's lengths. convertFontSize sets it
	// on every cascaded style (the root takes its own size; every other
	// element its parent's remFontSize); absent (a style built outside the
	// cascade) leaves rem at the initial font-size. Mirrors the root
	// ComputedStyle that CSSToLengthConversionData::FontSizes reads rem_
	// from (core/css/css_to_length_conversion_data.cc:84-93 @
	// 5992657f556bcd9d207a4aca187488462f027cab).
	remFontSize optionalFloat

	// rootFont is the font of the document's root element, which rex, rch,
	// ric and rcap read. The font step records it on the root element
	// (applyFontAndLineHeight), convertFontSize hands it down beside
	// remFontSize, and what it points at is never changed. nil (a style built
	// outside the cascade) leaves the style's own font standing for the root's, as
	// FontSizes reads the element's without a root element style
	// (core/css/css_to_length_conversion_data.cc:90-99 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :84-93 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	rootFont *fontMetrics

	// fontSize is the size the font-size property was last computed from
	// (convertFontSize) or inherited with (inheritComputedValue): Blink's
	// FontDescription KeywordSize and IsAbsoluteSize, read through getSize.
	fontSize computedFontSize

	// isInBlockifyingDisplay is ComputedStyle::IsInBlockifyingDisplay: set
	// by AdjustStyleForDisplay when this style's layout parent blockifies
	// its children (style_adjuster.cc:765-766 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Read through
	// IsInBlockifyingDisplay / BlockifiesChildren.
	isInBlockifyingDisplay bool

	// isInInlinifyingDisplay is ComputedStyle::IsInInlinifyingDisplay: set
	// by AdjustStyleForDisplay when this style's layout parent inlinifies
	// its children (style_adjuster.cc:805 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Read through
	// IsInInlinifyingDisplay / InlinifiesChildren.
	isInInlinifyingDisplay bool

	// isFieldSetOrMediaElement is set by AdjustComputedStyle on the style
	// of a fieldset, audio or video element, whose element children are
	// never inlinified (ShouldBeInlinified, style_adjuster.cc:160-172 @
	// same SHA). Blink asks the parent element; louis14's adjuster is given
	// the layout parent's style, not its element.
	isFieldSetOrMediaElement bool

	// isSpecifiedDisplayWebkitBox is set by AdjustStyleForDisplay on a
	// line-clamped box whose display it changed from -webkit-box or
	// -webkit-inline-box. Mirrors ComputedStyle::IsSpecifiedDisplayWebkitBox
	// (core/style/computed_style_extra_fields.json5:1107-1111, set at core/css/resolver/
	// style_adjuster.cc:850-862 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	// Read through HasLineClamp.
	isSpecifiedDisplayWebkitBox bool

	// topLayerElement is the element rendered in the top layer whose style,
	// or whose ::backdrop's style, this is; nil for every other style.
	// adjustStyleForTopLayer sets it for the element,
	// computePseudoElementStyle for the ::backdrop. Read through
	// IsRenderedInTopLayer.
	topLayerElement *html.Node

	// originalDisplay is ComputedStyle::OriginalDisplay: the display value
	// before StyleAdjuster's adjustments, recorded by AdjustComputedStyle.
	// Empty for styles that never went through it (anonymous boxes); read
	// through OriginalDisplay.
	originalDisplay DisplayType

	// transform and transformOrigin are the computed `transform` and
	// `transform-origin` values (ComputedStyle::Transform /
	// GetTransformOrigin), set at computed-value time or copied by
	// `inherit`. Each is valid only while the property text still equals
	// its Source; otherwise Transform / GetTransformOrigin compute from the
	// text. Shared by Clone; never mutated in place.
	transform       *computedTransform
	transformOrigin *computedTransformOrigin
	// independent caches the computed translate, rotate and scale
	// properties (ComputedStyle::Translate / Rotate / Scale) on the same
	// terms.
	independent [3]*computedIndependentTransform

	// currentAnimations holds ComputedStyle's HasCurrent*Animation bits
	// that are compositing reasons, for its CSS animations in effect or
	// still to start.
	currentAnimations currentAnimationFlags

	// listStyleTypeTreeScope and contentTreeScope are the tree scopes the
	// counter style names of list-style-type and of content's counter()
	// and counters() are looked up from: the scope of the declaration that
	// gave the value (ListStyleTypeData::GetTreeScope, core/style/
	// list_style_type_data.h:58, and CounterContentData, core/css/properties/
	// longhands/longhands_custom.cc:3293-3296 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), inherited with the value.
	// nil when no author rule gave it: for a UA rule Blink has no scope
	// and for a presentational hint the document's (StyleCascade::
	// GetTreeScope, core/css/resolver/style_cascade.cc:3076-3085), and
	// louis14 takes nil for the document's, since the names UA rules use
	// are the ones no @counter-style rule can define.
	listStyleTypeTreeScope *html.TreeScope
	contentTreeScope       *html.TreeScope

	// animationNameTreeScope is the tree scope the names of animation-name
	// are looked up from, that of the declaration that gave them or else
	// the element's own: the scope of each ScopedCSSName
	// (core/style/scoped_css_name.h:27-57 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), inherited with the names.
	// animationNameInherited is true when `inherit` took both from the
	// parent's style.
	animationNameTreeScope *html.TreeScope
	animationNameInherited bool
}

// currentAnimationFlags is the set of properties a current or in-effect CSS
// animation affects, of those whose animation is a compositing reason.
// Mirrors ComputedStyle's HasCurrentOpacityAnimation /
// HasCurrentFilterAnimation / HasCurrentBackdropFilterAnimation /
// HasCurrentTransformRelatedAnimation, set by UpdateAnimationFlagsForEffect
// (core/animation/css/css_animations.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type currentAnimationFlags uint8

const (
	currentOpacityAnimation currentAnimationFlags = 1 << iota
	currentFilterAnimation
	currentBackdropFilterAnimation
	// transform, translate, rotate or scale.
	currentTransformRelatedAnimation
)

// currentAnimationFlagsByProperty maps each property whose current animation
// sets a currentAnimationFlags bit to that bit (UpdateAnimationFlagsForEffect,
// css_animations.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var currentAnimationFlagsByProperty = map[string]currentAnimationFlags{
	"opacity":         currentOpacityAnimation,
	"filter":          currentFilterAnimation,
	"backdrop-filter": currentBackdropFilterAnimation,
	"transform":       currentTransformRelatedAnimation,
	"translate":       currentTransformRelatedAnimation,
	"rotate":          currentTransformRelatedAnimation,
	"scale":           currentTransformRelatedAnimation,
}

// ShouldCompositeForCurrentAnimations mirrors ComputedStyle::
// ShouldCompositeForCurrentAnimations (computed_style.h:2071-2077 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a current animation of opacity,
// a transform-related property, filter or backdrop-filter.
func (s *Style) ShouldCompositeForCurrentAnimations() bool {
	return s.currentAnimations != 0
}

// hasCurrentFilterOrBackdropFilterAnimation reports a current animation of
// filter or backdrop-filter: with opacity's (HasNonInitialOpacity), the
// animations that are direct compositing reasons for the element's effect or
// filter node, which a transform-related one is not
// (kDirectReasonsForEffectProperty / kDirectReasonsForFilterProperty,
// platform/graphics/compositing_reasons.h:164-175 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's HasNonInitialFilter and
// HasNonInitialBackdropFilter do not read them (computed_style.h:2192-2201).
func (s *Style) hasCurrentFilterOrBackdropFilterAnimation() bool {
	return s.currentAnimations&(currentFilterAnimation|currentBackdropFilterAnimation) != 0
}

// CloneInFlowFragment returns the style a fragment of this element that is
// not the element itself paints with: position static, so it paints in flow
// order, and none of the element's current-animation compositing reasons.
func (s *Style) CloneInFlowFragment() *Style {
	c := s.Clone()
	c.Set("position", "static")
	c.currentAnimations = 0
	return c
}

// baseComputedStyleOrThis mirrors ComputedStyle::GetBaseComputedStyleOrThis()
// (core/style/computed_style.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) baseComputedStyleOrThis() *Style {
	if s.baseComputedStyle != nil {
		return s.baseComputedStyle
	}
	return s
}

// HasCurrentOpacityAnimation reports a current or in-effect animation of
// opacity (ComputedStyle::HasCurrentOpacityAnimation).
func (s *Style) HasCurrentOpacityAnimation() bool {
	return s.currentAnimations&currentOpacityAnimation != 0
}

// computedTransform is a computed transform list with the property text it
// was computed from, and whether `inherit` copied it from the parent.
type computedTransform struct {
	ops       TransformOperations
	source    string
	inherited bool
}

// computedTransformOrigin is computedTransform for transform-origin.
type computedTransformOrigin struct {
	origin    TransformOrigin
	source    string
	inherited bool
}

func NewStyle() *Style {
	return &Style{Properties: make(map[string]string)}
}

// Clone returns a deep copy of this Style with all properties copied.
func (s *Style) Clone() *Style {
	dst := &Style{
		Properties: make(map[string]string, len(s.Properties)),
	}
	copyStyleResolutionContext(dst, s)
	for k, v := range s.Properties {
		dst.Properties[k] = v
	}
	if len(s.AppliedTextDecorations) > 0 {
		dst.AppliedTextDecorations = make([]AppliedTextDecoration, len(s.AppliedTextDecorations))
		copy(dst.AppliedTextDecorations, s.AppliedTextDecorations)
	}
	dst.CascadedProps = s.CascadedProps // shared by reference; never mutated post-cascade
	dst.explicitInheritance = s.explicitInheritance
	dst.declaredLengths = s.declaredLengths
	dst.fontSize = s.fontSize
	dst.UAShadowHostData = s.UAShadowHostData // shared by reference; never mutated after AdjustHostStyle
	dst.isInBlockifyingDisplay = s.isInBlockifyingDisplay
	dst.isInInlinifyingDisplay = s.isInInlinifyingDisplay
	dst.isFieldSetOrMediaElement = s.isFieldSetOrMediaElement
	dst.isSpecifiedDisplayWebkitBox = s.isSpecifiedDisplayWebkitBox
	dst.topLayerElement = s.topLayerElement
	dst.originalDisplay = s.originalDisplay
	dst.transform = s.transform
	dst.transformOrigin = s.transformOrigin
	dst.independent = s.independent
	dst.currentAnimations = s.currentAnimations
	dst.listStyleTypeTreeScope = s.listStyleTypeTreeScope
	dst.contentTreeScope = s.contentTreeScope
	dst.animationNameTreeScope = s.animationNameTreeScope
	dst.animationNameInherited = s.animationNameInherited
	return dst
}

func (s *Style) Get(property string) (string, bool) {
	// white-space and text-wrap are computed from their longhands. Callers
	// compare white-space with its keywords, so it is GetWhiteSpace's here,
	// and the computed value, which names both longhands where no keyword
	// does, is the one materializeWrappingShorthands writes.
	if isWrappingShorthand(property) {
		value, ok := s.wrappingShorthandValue(property)
		if ok && property == "white-space" {
			value = string(s.GetWhiteSpace())
		}
		return value, ok
	}
	val, ok := s.Properties[property]
	if !ok {
		return val, ok
	}
	hadVar := containsVarFunction(val)
	val, varResolutionFailed := s.substituteVarAndEnv(val)
	// CSS Variables §3 "Invalid at Computed Value Time" (IACVT): when a
	// property's declared value contained a var() reference that failed to
	// resolve (the referenced custom property is undefined OR cyclic AND no
	// fallback was supplied), the entire declaration is invalid at computed
	// value time. The property must fall back to its inherited value (for
	// inherited props) or initial value (for non-inherited). Mirrors Blink's
	// CSSVariableResolver::ResolveVariableReferences IACVT path at SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Returning ok=false routes
	// the lookup through ApplyInheritedProperties / resolveInheritValues.
	if varResolutionFailed {
		return "", false
	}
	// What follows is for a style built without the cascade, which leaves no
	// var() (revertLayerResolver.resolveSubstitutedKeywords).
	// CSS-wide keywords that survive var() substitution are resolved at
	// computed-value time AFTER the substitution per CSS Variables 1 §3.2:
	// `var(--foo, unset)` first substitutes (yielding `unset`), then the
	// wide keyword is processed in the usual cascade path.
	//
	// We only handle the keyword forms that route through inheritance:
	//   - `inherit`: copy the parent's computed value. Returning ok=false
	//     lets ApplyInheritedProperties do the copy.
	//   - `unset` on an inherited property (custom properties + most
	//     typography props): behave as `inherit`.
	// `initial` / `unset` on a non-inherited property is left in place so
	// the property keeps its initial-value semantics at the call site
	// (e.g. `color: initial` reaches GetTextColor as the literal `initial`
	// which the painter resolves to the canvas-text initial). Required by
	// wide-keyword-fallback-002 (`--color: var(--foo, unset)` must
	// inherit the parent's --color).
	if hadVar {
		trimmed := strings.TrimSpace(val)
		lower := asciiToLower(trimmed)
		isCustom := isCustomProperty(property)
		isInherited := isCustom || inheritableProperties[property]
		switch lower {
		case "inherit":
			return "", false
		case "unset":
			if isInherited {
				return "", false
			}
		}
	}
	// IACVT also fires when the substituted result is not a syntactically
	// valid value for the property — e.g. `color: var(--non-color)` where
	// --non-color is `10px`. We can only IACVT-gate properties whose
	// validator we have. Today that's color-typed properties — the existing
	// isResolvedColorValue gate.
	if hadVar && isColorProperty(property) {
		if !isResolvedColorValue(val) {
			return "", false
		}
	}
	return val, ok
}

// InheritsExplicitly reports whether the element has its value of the
// physical longhand property from the `inherit` keyword: the cascaded value is
// the keyword (explicitInheritance), and no animation or transition gives
// another one.
func (s *Style) InheritsExplicitly(property string) bool {
	return s.explicitInheritance[property] &&
		s.baseComputedStyleOrThis().Properties[property] == s.Properties[property]
}

// isResolvedColorValue reports whether the post-substitution value parses as
// a CSS color or is one of the always-valid keywords. This is the
// substitution-time complement to isValidColorValue: by this point any
// var()/env() reference has been substituted, so we can run ParseColor.
//
// Keyword comparison is ASCII case-insensitive (CSS Syntax §6: identifiers
// are matched ASCII-case-insensitively). strings.ToLower would Unicode-fold
// "İ" (U+0130) to "i" and falsely match "İnitial" as the `initial` keyword;
// asciiToLower preserves non-ASCII bytes as-is.
func isResolvedColorValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	lower := asciiToLower(trimmed)
	if lower == "currentcolor" {
		return true
	}
	if _, wide := cssWideKeyword(trimmed); wide {
		return true
	}
	_, ok := ParseColor(trimmed)
	return ok
}

// asciiToLower lowercases A-Z to a-z but leaves all other bytes (including
// non-ASCII UTF-8 sequences) untouched. Used for ASCII-case-insensitive CSS
// keyword matching where Unicode case folding would over-match.
func asciiToLower(s string) string {
	first := 0
	for first < len(s) && (s[first] < 'A' || s[first] > 'Z') {
		first++
	}
	if first == len(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:first])
	for i := first; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// substituteVarAndEnv substitutes the var() and env() references of a declared
// value from s's custom properties, and reports whether that failed: the value
// is then invalid at computed-value time.
func (s *Style) substituteVarAndEnv(val string) (resolved string, failed bool) {
	if !mayHoldVarOrEnv(val) || !scanSubstitutionFunctions(val).varOrEnv {
		return val, false
	}
	resolved, ok := newStyleCascade(s, nil, nil).substituteForParser(val, true)
	return resolved, !ok
}

// resolveEnvValue substitutes the env() references of val. It returns "",
// valid for no property, when one is of an unknown variable and has no
// fallback.
func resolveEnvValue(val string) string {
	resolved, _ := newStyleCascade(NewStyle(), nil, nil).substituteForParser(val, true)
	return resolved
}

func (s *Style) Set(property, value string) {
	// CSS spec: box-shadow accepts either "none" OR a comma-separated list of
	// shadows, but not both. Reject invalid declarations so they don't overwrite
	// a previous valid value in the cascade.
	if property == "box-shadow" && value != "none" {
		parts := SplitTopLevelCommas(value)
		for _, part := range parts {
			if strings.TrimSpace(part) == "none" {
				return // Invalid: "none" mixed with other values
			}
		}
	}
	// white-space and text-wrap are stored as their longhands.
	if isWrappingShorthand(property) {
		expandShorthand(s, property, value)
		return
	}
	s.Properties[property] = value
	if property == "font-size" {
		// A font-size written anew is not the size last computed, also when
		// it is written the same (computedFontSize).
		s.fontSize = computedFontSize{}
	}
	// Known divergence: a corner written out as zero does not spread a
	// border-radius held whole, which GetBorderRadiiResolved still reads for
	// it when no corner is above zero. The fragments of a split box all draw
	// the element's four corners, so spreading it needs the fragments' corners
	// (pkg/render/paint_layer.go) too; border-radius is then always expanded,
	// and nothing here is needed.
	if strings.HasSuffix(property, "-radius") && slices.Contains(borderRadiusLonghands, property) {
		if _, whole := s.Properties["border-radius"]; whole &&
			!(isLiteralValue(value) && !IsMathFunction(value) && s.parseBorderRadiusEllipticalResolved(property, 1, 1).IsZero()) {
			s.spreadBorderRadius()
		}
	}
}

// borderRadiusLonghands are the corners, top left first and clockwise.
var borderRadiusLonghands = shorthandLonghands["border-radius"]

// spreadBorderRadius moves a border-radius held whole onto the corners, for one
// of them to take a value of its own.
func (s *Style) spreadBorderRadius() {
	copyBorderRadiusToCorners(s.Properties)
	delete(s.Properties, "border-radius")
}

// copyBorderRadiusToCorners gives each corner that values does not hold the
// border-radius that it holds whole.
func copyBorderRadiusToCorners(values map[string]string) {
	radius, whole := values["border-radius"]
	if !whole {
		return
	}
	for _, corner := range borderRadiusLonghands {
		if _, set := values[corner]; !set {
			values[corner] = radius
		}
	}
}

// holdBorderRadiusWhole is the reverse of spreadBorderRadius: corners that all
// have the same one value, which a substitution or an animation gave them,
// are held as a literal border-radius of that value is
// (expandBorderRadiusProperty). Reports whether they are now.
func (s *Style) holdBorderRadiusWhole() bool {
	radius := s.Properties[borderRadiusLonghands[0]]
	if _, wide := cssWideKeyword(radius); wide || len(splitShorthandParts(radius)) != 1 ||
		slices.ContainsFunc(borderRadiusLonghands, func(corner string) bool { return s.Properties[corner] != radius }) {
		return false
	}
	expandBorderRadiusProperty(s, radius)
	return true
}

func (s *Style) GetLength(property string) (float64, bool) {
	val, ok := s.Get(property)
	if !ok {
		return 0, false
	}
	return s.GetLengthForVal(val)
}

// GetLengthForVal parses a CSS length string against this style's conversion
// context (cssToLengthConversionData). Equivalent to GetLength but accepts a
// raw value string rather than a property name.
func (s *Style) GetLengthForVal(val string) (float64, bool) {
	return parseLengthFullWithCh(val, s.cssToLengthConversionData())
}

// initialStyleForElement returns the initial style with its font built by fs:
// the parent style the root element's font-size resolves against, and the
// style MediaValues measures font-relative units from. With a nil fs the font
// stays unmeasured and the font-relative units take their fallbacks. Mirrors
// StyleResolver::InitialStyleForElement → InitialStyleBuilderForElement, which
// builds the document's initial font with FontBuilder::CreateInitialFont
// (core/css/resolver/style_resolver.cc:2612-2652; set as the root's parent
// style at :1995-2000; StyleForViewport builds the LayoutView's style from it
// at :1362-1363) @ 5992657f556bcd9d207a4aca187488462f027cab.
func initialStyleForElement(fs FontSelector) *Style {
	s := NewStyle()
	s.UpdateFont(fs)
	return s
}

// initialConversionData is the conversion data of the initial style with no
// font selector: the context for lengths parsed with no element — media
// queries (Blink's MediaValues reads the LayoutView's initial style,
// core/css/media_values.cc:236-274 @ 5992657f556bcd9d207a4aca187488462f027cab)
// and the context-free ParseLengthFull. louis14's
// media evaluator carries no FontSelector, so its font metrics are unmeasured
// and ch / ex / cap / ic take their fallbacks. Built once, on first use, and
// assigned in init: a package-level initializer would form a cycle through
// GetFontSize, which itself parses through ParseLengthFull.
var initialConversionData func() calcContext

func init() {
	initialConversionData = sync.OnceValue(func() calcContext {
		return initialStyleForElement(nil).cssToLengthConversionData()
	})
}

// cssToLengthConversionDataWithPercentBase is cssToLengthConversionData with a
// percentage base, the shape every calc-with-percent resolution uses. A
// percentResolvesToZero context takes % terms as 0 even against a zero base
// (intrinsic sizing, or a zero containing block). Blink keeps the percentage
// base out of CSSToLengthConversionData and passes it to
// Length::Evaluate / FloatValueForLength at use time; louis14's calcContext
// carries both.
func (s *Style) cssToLengthConversionDataWithPercentBase(percentBase float64, percentResolvesToZero bool) calcContext {
	ctx := s.cssToLengthConversionData()
	ctx.percentBase, ctx.percentResolvesToZero = percentBase, percentResolvesToZero
	return ctx
}

// cssToLengthConversionData returns the context this style's own lengths
// resolve against: its font-size and font metrics, line-height, viewport and
// the root font and font-size, with no percentage base. Mirrors
// StyleResolverState::CssToLengthConversionData
// (core/css/resolver/style_resolver_state.h:128 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (s *Style) cssToLengthConversionData() calcContext {
	m := s.fontMetrics()
	root := s.rootFont
	if root == nil {
		own := m // a copy, so that m stays off the heap
		root = &own
	}
	return calcContext{
		fontSize:       m.fontSize,
		viewportWidth:  s.ViewportWidth,
		viewportHeight: s.ViewportHeight,
		chScale:        m.chScale,
		xHeight:        m.xHeight,
		capHeight:      m.capHeight,
		lhSize:         s.LhSize,
		icWidth:        m.icWidth,
		remFontSize:    s.remFontSize,
		rootFont:       root,

		verticalWritingMode: IsVerticalWritingMode(s),
	}
}

// fontMetrics is what the font-metric units read of one font: the element's
// for ex, ch, ic and cap, the root element's for rex, rch, ric and rcap.
// Mirrors the font_ / em_ and root_font_ / rem_ pairs of
// CSSToLengthConversionData::FontSizes, as its constructor fills them
// (core/css/css_to_length_conversion_data.cc:90-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :84-93 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type fontMetrics struct {
	fontSize float64
	// xHeight and capHeight are in px; 0 means none was measured.
	xHeight, capHeight float64
	chScale            float64       // the "0" advance over fontSize
	icWidth            optionalFloat // the 水 advance
}

func (s *Style) fontMetrics() fontMetrics {
	return fontMetrics{
		fontSize:  s.GetFontSize(),
		xHeight:   s.XHeight,
		capHeight: s.CapHeight,
		chScale:   s.chScale(),
		icWidth:   s.ideographicInlineSize(),
	}
}

// exSize is one ex or rex: the x-height, else half the font-size
// (FontSizes::Ex and Rex, core/css/css_to_length_conversion_data.cc:101-121 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :95-115 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (m fontMetrics) exSize() float64 {
	if m.xHeight > 0 {
		return m.xHeight
	}
	return m.fontSize * 0.5
}

// chSize is one ch or rch: the advance of "0" in the inline axis (CSS Values 4
// §6.1.1; FontSizes::Ch and Rch, :123-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :117-137 @
// feb46ee808abee961e9321277b70b55697d3f8ad). chScale has the fallback.
func (m fontMetrics) chSize() float64 { return m.fontSize * m.chScale }

// icSize is one ic or ric: the advance of 水, which is used as it is, 0
// included, else the font-size (FontSizes::Ic and Ric, :145-173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :139-167 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (m fontMetrics) icSize() float64 {
	if m.icWidth.ok {
		return m.icWidth.value
	}
	return m.fontSize
}

// capSize is one cap or rcap: the cap-height, else 0.7em, which Blink's
// FontSizes::Cap and Rcap (:175-195 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :169-189 @
// feb46ee808abee961e9321277b70b55697d3f8ad) do not have.
func (m fontMetrics) capSize() float64 {
	if m.capHeight > 0 {
		return m.capHeight
	}
	return m.fontSize * 0.7
}

// fontMetricUnits are the units that read a font's metrics. Each has a root
// form, r before it, that reads the root element's.
var fontMetricUnits = []struct {
	name string
	size func(fontMetrics) float64
}{
	{"ex", fontMetrics.exSize},
	{"ch", fontMetrics.chSize},
	{"ic", fontMetrics.icSize},
	{"cap", fontMetrics.capSize},
}

// fontMetrics is the metrics of the font of the element ctx is for.
func (ctx calcContext) fontMetrics() fontMetrics {
	return fontMetrics{
		fontSize:  ctx.fontSize,
		xHeight:   ctx.xHeight,
		capHeight: ctx.capHeight,
		chScale:   ctx.chScale,
		icWidth:   ctx.icWidth,
	}
}

// rootFontMetrics is the metrics of the root element's font; for a
// calcContext built by hand (rootFont nil), the initial style's.
func (ctx calcContext) rootFontMetrics() fontMetrics {
	if ctx.rootFont != nil {
		return *ctx.rootFont
	}
	return initialConversionData().fontMetrics()
}

// optionalFloat is a float64 that may be absent; the zero value is absent.
// No Blink analog as a type: Go's stand-in for the std::optional<float> that
// FontSizes::Ic reads (core/css/css_to_length_conversion_data.cc:142 @
// 5992657f556bcd9d207a4aca187488462f027cab).
type optionalFloat struct {
	value float64
	ok    bool
}

// ideographicInlineSize returns the element's 水 advance (IcWidth), present
// only when HasIdeographicInlineSize — the value FontSizes::Ic reads from
// PrimaryFontWithCjkWater()->IdeographicInlineSize()
// (core/css/css_to_length_conversion_data.cc:141-145 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (s *Style) ideographicInlineSize() optionalFloat {
	return optionalFloat{value: s.IcWidth, ok: s.HasIdeographicInlineSize}
}

// SetZeroWidth records the measured advance of "0" (which may be 0) and marks
// it as measured. Mirrors Blink's FontMetrics::SetZeroWidth (see HasZeroWidth).
func (s *Style) SetZeroWidth(w float64) {
	s.ChWidth = w
	s.HasZeroWidth = true
}

// chScale returns the ch unit multiplier relative to the font-size: the
// font's ZeroWidth over it, read as given. Mirrors
// CSSToLengthConversionData::FontSizes::Ch (core/css/
// css_to_length_conversion_data.cc:117-126 @
// 5992657f556bcd9d207a4aca187488462f027cab), which does no orientation logic:
// SimpleFontData::ZeroInlineSize already returns the "0" glyph's vertical
// advance for upright text, or the 0.5em / upright 1em fallback for a font
// with no "0" glyph (text.simpleFontData). A style
// no font selector measured (HasZeroWidth false) has no Blink analog — Blink
// always has a Font — and falls back to ZeroInlineSizeFallback: 0.5em, or
// 1em upright.
func (s *Style) chScale() float64 {
	if s.HasZeroWidth {
		if fs := s.GetFontSize(); fs > 0 {
			return s.ChWidth / fs
		}
	}
	return ZeroInlineSizeFallback(1, s.ComputeFontOrientation())
}

// ParseURLReference extracts the fragment id from a CSS `url(#id)`
// value. Accepts the full CSS Image Values L4 §3.1 `<url>` grammar:
//
//	url(#id)
//	url("#id")
//	url('#id')
//	url( #id )           — whitespace around the inner expression
//	url(path#id)         — path part is stripped
//	url(#id), url(#id2)  — extracts only the FIRST fragment from a list
//	url(#id-with-hyphens-and_underscores.dots)
//
// Returns (id, true) on success. Returns ("", false) for:
//
//	"" / "none" / non-`url()` syntax
//	`url()` (empty inner)
//	`url(http://...)` (no `#` fragment, non-empty path → URL without fragment)
//	`url(#)` (empty fragment)
//
// This is the shared helper for `mask`/`mask-image`, `clip-path`,
// `filter`, and `fill`/`stroke` paint server resolution — replaces the
// per-callsite parsers that scattered across the SVG-foundation phases.
// Mirrors Blink's `CSSURIValue::FragmentIdentifier` + its consumers
// (core/css/css_uri_value.cc, core/style/style_image.cc).
func ParseURLReference(val string) (string, bool) {
	val = strings.TrimSpace(val)
	// Take the first item of a comma-separated list. CSS Masking 1
	// allows `mask-image: url(#a), url(#b)` — the SVG fast-path
	// currently uses only the first reference (matches mask-opacity-1d).
	if i := strings.Index(val, ","); i >= 0 {
		val = strings.TrimSpace(val[:i])
	}
	if !strings.HasPrefix(val, "url(") {
		return "", false
	}
	if !strings.HasSuffix(val, ")") {
		return "", false
	}
	inner := val[4 : len(val)-1]
	inner = strings.TrimSpace(inner)
	// Strip surrounding quotes (CSS allows both forms).
	if len(inner) >= 2 {
		inner = CSSStringValue(inner)
	}
	if inner == "" {
		return "", false
	}
	// Extract the fragment portion after `#`. The path part (if any)
	// is dropped — louis14's resolution is in-document only, matching
	// Blink's TreeScope-scoped lookup behavior.
	idx := strings.Index(inner, "#")
	if idx < 0 {
		// No fragment → not a same-document SVG resource reference.
		return "", false
	}
	id := inner[idx+1:]
	if id == "" {
		return "", false
	}
	return id, true
}

// ParsePercentage parses a percentage value (e.g., "140%") and returns the number (e.g., 140).
func ParsePercentage(val string) (float64, bool) {
	val = strings.TrimSpace(val)
	if !strings.HasSuffix(val, "%") {
		return 0, false
	}
	numStr := strings.TrimSuffix(val, "%")
	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, false
	}
	return num, true
}

// GetPercentage returns the percentage value of a property (e.g., "140%" returns 140).
func (s *Style) GetPercentage(property string) (float64, bool) {
	val, ok := s.Get(property)
	if !ok {
		return 0, false
	}
	return ParsePercentage(val)
}

// ParseLength parses a length value (e.g., "100px" or "100") with no font or
// viewport: em and rem are the initial 16px and viewport units are 0. A Style
// accessor resolves through (*Style).GetLengthForVal instead.
func ParseLength(val string) (float64, bool) {
	return ParseLengthFull(val, initialFontSize, 0, 0)
}

// ParseLengthFull parses a length value with em, rem, and viewport unit support
// for a caller with no Style: the font-relative units take the initial style's
// font metrics (initialConversionData) scaled to fontSize, and rem is the
// initial font-size. A caller holding a Style resolves through
// (*Style).GetLengthForVal instead, so its own font's metrics apply.
func ParseLengthFull(val string, fontSize, viewportWidth, viewportHeight float64) (float64, bool) {
	// Overriding fontSize is sound only because the selectorless initial
	// style has no absolute-px metrics (xHeight / capHeight / icWidth unset;
	// chScale is an em ratio), so every unit of the element's font scales with
	// it. rex, rch, ric and rcap read the root's, which stays the initial one.
	ctx := initialConversionData()
	ctx.fontSize, ctx.viewportWidth, ctx.viewportHeight = fontSize, viewportWidth, viewportHeight
	return parseLengthFullWithCh(val, ctx)
}

// parseLengthFullWithCh resolves a single <length> (or a math function, with
// percentages unresolved) against the conversion context ctx — see
// calcContext for each field and its fallback. ctx.percentBase is ignored.
// Mirrors Blink's `LengthValue::ToCSSValue` font-relative branch in
// third_party/blink/renderer/core/css/css_to_length_conversion_data.cc at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f, which sources the ex unit from
// FontMetrics::XHeight and the cap unit from FontMetrics::CapHeight rather
// than fixed em fractions.
func parseLengthFullWithCh(val string, ctx calcContext) (float64, bool) {
	val = strings.TrimSpace(val)
	// Resolve env() variables before any other parsing
	if strings.Contains(val, "env(") {
		val = resolveEnvValue(val)
		val = strings.TrimSpace(val)
	}
	// Math functions (calc / min / max / clamp). Route through the
	// shared EvalMathFunction dispatch so nested calls and percent-base
	// propagation behave the same regardless of the head identifier.
	// Note: percentBase is left 0 here — callers that have a layout-time
	// percentage resolution size go through Style.EvalMathWithBase.
	if IsMathFunction(val) {
		ctx.percentBase, ctx.percentResolvesToZero = 0, false
		length, ok := EvalMathFunction(val, ctx)
		if math.IsNaN(length) {
			// Censored once, for the whole function, not per operand, as
			// CSSMathFunctionValue::ClampToPermittedRange → CensorNaNToZero
			// does (css_math_function_value.cc:191 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). evalMinMaxCtx (min,
			// max), evalClampCtx and evalSignCtx can still drop a nested NaN
			// before this point (math_expression.go).
			length = 0
		}
		return length, ok
	}
	// Unit names match ASCII case-insensitively: CSSPrimitiveValue::
	// StringToUnitType (css_primitive_value.h:451) looks them up in a trie
	// generated with lower-case matching (build/scripts/core/css/templates/
	// css_primitive_value_unit_trie.cc.tmpl, trie_length_switch(..., True))
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
	val = asciiToLower(val)
	// Viewport-percentage units (CSSLengthResolver, css_length_resolver.cc:
	// 11-60 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The small, large
	// and dynamic viewports are all the static viewport.
	for _, u := range viewportLengthUnits {
		if strings.HasSuffix(val, u.name) {
			num, err := strconv.ParseFloat(strings.TrimSuffix(val, u.name), 64)
			if err != nil {
				return 0, false
			}
			return num * u.size(ctx) / 100, true
		}
	}
	if strings.HasSuffix(val, "rem") {
		// rem is the root element's computed font-size; absent (no root in
		// the context — media queries, context-free parsers) it is the
		// initial font-size. Mirrors CSSToLengthConversionData::RemFontSize
		// (core/css/css_to_length_conversion_data.cc:381-384 @
		// 5992657f556bcd9d207a4aca187488462f027cab).
		numStr := strings.TrimSuffix(val, "rem")
		num, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, false
		}
		if ctx.remFontSize.ok {
			return num * ctx.remFontSize.value, true
		}
		return num * initialFontSize, true
	}
	if strings.HasSuffix(val, "em") {
		numStr := strings.TrimSuffix(val, "em")
		num, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, false
		}
		return num * ctx.fontSize, true
	}
	// ex, ch, ic and cap, and their root forms.
	for _, u := range fontMetricUnits {
		if numStr, found := strings.CutSuffix(val, u.name); found {
			metrics := ctx.fontMetrics()
			if rootNumStr, isRoot := strings.CutSuffix(numStr, "r"); isRoot {
				numStr, metrics = rootNumStr, ctx.rootFontMetrics()
			}
			num, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
			if err != nil {
				return 0, false
			}
			return num * u.size(metrics), true
		}
	}
	// rlh unit: root line-height (must be checked before lh to avoid suffix conflict).
	// Approximate as 16px * 1.2 = 19.2px.
	if strings.HasSuffix(val, "rlh") {
		numStr := strings.TrimSuffix(val, "rlh")
		num, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
		if err != nil {
			return 0, false
		}
		return num * 19.2, true // 16px default font size * 1.2 line-height
	}
	// lh unit: line-height of the element. CSS Values 4 §6.1: equal to the
	// element's computed line-height. Uses the ctx.lhSize measurement when
	// available; falls back to 1.2em when no measurement has been threaded
	// (e.g. for callers that don't have a Style in hand). Mirrors Blink's
	// LineHeightSize::Lh() in css_to_length_conversion_data.cc at SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	if strings.HasSuffix(val, "lh") {
		numStr := strings.TrimSuffix(val, "lh")
		num, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
		if err != nil {
			return 0, false
		}
		if ctx.lhSize > 0 {
			return num * ctx.lhSize, true
		}
		return num * ctx.fontSize * 1.2, true
	}
	// Absolute lengths: CSSPrimitiveValue::ConversionToCanonicalUnitsScaleFactor
	// (css_primitive_value.cc:498-530), at 96px per inch.
	for _, u := range absoluteLengthUnits {
		if strings.HasSuffix(val, u.name) {
			num, err := strconv.ParseFloat(strings.TrimSuffix(val, u.name), 64)
			if err != nil {
				return 0, false
			}
			return num * u.px, true
		}
	}
	// Resolution units (check longer suffixes first to avoid conflicts)
	if strings.HasSuffix(val, "dppx") {
		numStr := strings.TrimSuffix(val, "dppx")
		num, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, false
		}
		return num, true // dppx is the base resolution unit; return as-is for MQ comparisons
	}
	if strings.HasSuffix(val, "dpcm") {
		numStr := strings.TrimSuffix(val, "dpcm")
		num, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, false
		}
		return num / 2.54 * 96.0, true // dpcm to dppx: 1dpcm ≈ 96/2.54 px per inch
	}
	if strings.HasSuffix(val, "dpi") {
		numStr := strings.TrimSuffix(val, "dpi")
		num, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, false
		}
		return num / 96.0, true // dpi to dppx: 1dpi = 1/96 dppx (96dpi = 1dppx)
	}
	if strings.HasSuffix(val, "px") {
		val = strings.TrimSuffix(val, "px")
	} else {
		// CSS 2.1: lengths require units (except 0)
		// Bare numbers without units are invalid
		num, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return 0, false
		}
		if num == 0 {
			return 0, true
		}
		return 0, false // non-zero without unit is invalid
	}
	num, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0, false
	}
	return num, true
}

// viewportLengthUnit is a viewport-percentage unit and the viewport size
// 100 of it make.
type viewportLengthUnit struct {
	name string
	size func(calcContext) float64
}

// viewportLengthUnits are the viewport-percentage units, a longer suffix
// before any shorter one it ends with. vi and vb measure the inline and block axes of the element's
// writing mode (ViewportInlineSizePercent / ViewportBlockSizePercent,
// css_length_resolver.cc:19-25). The container query units stand in as
// viewport units: louis14 has no container context.
var viewportLengthUnits = func() []viewportLengthUnit {
	width := func(c calcContext) float64 { return c.viewportWidth }
	height := func(c calcContext) float64 { return c.viewportHeight }
	vmin := func(c calcContext) float64 { return math.Min(c.viewportWidth, c.viewportHeight) }
	vmax := func(c calcContext) float64 { return math.Max(c.viewportWidth, c.viewportHeight) }
	inline := func(c calcContext) float64 {
		if c.verticalWritingMode {
			return c.viewportHeight
		}
		return c.viewportWidth
	}
	block := func(c calcContext) float64 {
		if c.verticalWritingMode {
			return c.viewportWidth
		}
		return c.viewportHeight
	}
	var units []viewportLengthUnit
	add := func(size func(calcContext) float64, names ...string) {
		for _, n := range names {
			units = append(units, viewportLengthUnit{n, size})
		}
	}
	add(vmin, "dvmin", "svmin", "lvmin", "vmin", "cqmin")
	add(vmax, "dvmax", "svmax", "lvmax", "vmax", "cqmax")
	add(inline, "dvi", "svi", "lvi", "vi")
	add(block, "dvb", "svb", "lvb", "vb")
	add(width, "dvw", "svw", "lvw", "vw", "cqw", "cqi")
	add(height, "dvh", "svh", "lvh", "vh", "cqh", "cqb")
	return units
}()

// absoluteLengthUnits are the absolute length units and their size in px.
var absoluteLengthUnits = []struct {
	name string
	px   float64
}{
	{"q", 96.0 / 25.4 / 4}, {"mm", 96.0 / 25.4}, {"cm", 96.0 / 2.54},
	{"in", 96.0}, {"pt", 96.0 / 72}, {"pc", 16.0},
}

// isASCIILetter reports whether b is an ASCII letter of either case.
func isASCIILetter(b byte) bool { return b|0x20 >= 'a' && b|0x20 <= 'z' }

// IsFitContentFunction returns true if val is fit-content(<length-percentage>),
// i.e., the functional form with an argument. This is distinct from the bare
// keyword "fit-content" (shrink-to-fit). Mirrors CSS Sizing 3 §5.1.5.
//
// Examples that return true:  "fit-content(100px)", "fit-content(50%)"
// Examples that return false: "fit-content" (bare keyword), "min-content"
func IsFitContentFunction(val string) bool {
	val = strings.TrimSpace(val)
	return strings.HasPrefix(val, "fit-content(") && strings.HasSuffix(val, ")")
}

// ParseFitContentArg extracts the argument string from a fit-content(<L>) value.
// Returns the trimmed inner argument and true if val is a fit-content() function;
// otherwise returns ("", false).
func ParseFitContentArg(val string) (string, bool) {
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "fit-content(") || !strings.HasSuffix(val, ")") {
		return "", false
	}
	inner := strings.TrimSpace(val[len("fit-content(") : len(val)-1])
	return inner, true
}

// FitContentArgHasPercent returns true if the argument of a fit-content(<L>)
// value contains a percentage term (bare "%" or calc-with-%). Used to detect
// cyclic-percentage arguments that must be treated differently during intrinsic
// size contribution computation (CSS Sizing 3 §5.1.5).
func FitContentArgHasPercent(val string) bool {
	inner, ok := ParseFitContentArg(val)
	if !ok {
		return false
	}
	return strings.Contains(inner, "%")
}

// calcContext holds all parameters needed to resolve a length or a math
// function: louis14's CSSToLengthConversionData
// (core/css/css_to_length_conversion_data.h @
// 5992657f556bcd9d207a4aca187488462f027cab). A Style builds the full one with
// cssToLengthConversionData.
type calcContext struct {
	fontSize       float64
	percentBase    float64
	viewportWidth  float64
	viewportHeight float64
	// verticalWritingMode is whether the element's writing mode is vertical,
	// which swaps the viewport axes vi and vb measure (CSSToLengthConversionData's
	// writing_mode_).
	verticalWritingMode bool
	chScale             float64
	// xHeight is the element's measured x-height in pixels for the ex unit
	// (0 = caller has no measurement; ex falls back to 0.5em).
	xHeight float64
	// capHeight is the element's measured cap-height in pixels for the cap unit
	// (0 = caller has no measurement; cap falls back to 0.7em).
	capHeight float64
	// lhSize is the element's computed line-height in pixels for the lh unit
	// (0 = caller has no measurement; lh falls back to 1.2em).
	lhSize float64
	// icWidth is the element's 水 advance in pixels for the ic unit; the zero
	// value (absent — the caller has no font) makes ic fall back to 1em.
	icWidth optionalFloat
	// remFontSize is the root element's computed font-size for the rem unit;
	// the zero value (absent — no root element, e.g. media queries) makes rem
	// the initial font-size, while a present 0 is a real zero. Mirrors
	// CSSToLengthConversionData::FontSizes::rem_
	// (core/css/css_to_length_conversion_data.h:111 @
	// 5992657f556bcd9d207a4aca187488462f027cab).
	remFontSize optionalFloat
	// rootFont is the root element's font, for rex, rch, ric and rcap; nil
	// (see rootFontMetrics) leaves them the initial style's metrics.
	rootFont *fontMetrics
	// percentResolvesToZero, when true, causes percent tokens to resolve to 0
	// instead of failing the parse. Mirrors Blink's intrinsic-sizing behavior
	// where text-indent's percentage is treated as 0 (third_party/blink/
	// renderer/core/layout/inline/inline_node.cc — InlineNode::ComputeMinMaxSizes
	// uses LayoutUnit() for HasPercent text-indent).
	percentResolvesToZero bool
	// percentBaseKnown, when true, says percentBase is the resolved basis even
	// when it is zero or negative (a fill-layer tile larger than its
	// positioning area), so percentages resolve against it rather than
	// failing. Set by CalculationValue.Evaluate.
	percentBaseKnown bool
}

// evalCalcFull evaluates a calc() expression with full context (viewport, ch scale, percent base).
func evalCalcFull(expr string, ctx calcContext) (float64, bool) {
	expr = strings.TrimSpace(expr)
	if strings.Contains(expr, "env(") {
		expr = resolveEnvValue(expr)
		expr = strings.TrimSpace(expr)
	}
	tokens := tokenizeCalc(expr)
	if len(tokens) == 0 {
		return 0, false
	}
	result, ok := parseCalcAddSub(tokens, 0, ctx)
	if !ok {
		return 0, false
	}
	return result.value, true
}

type calcResult struct {
	value float64
	pos   int // position in token slice after consuming
}

func parseCalcAddSub(tokens []string, pos int, ctx calcContext) (calcResult, bool) {
	left, ok := parseCalcMulDiv(tokens, pos, ctx)
	if !ok {
		return calcResult{}, false
	}
	for left.pos < len(tokens) {
		op := tokens[left.pos]
		if op != "+" && op != "-" {
			break
		}
		right, ok := parseCalcMulDiv(tokens, left.pos+1, ctx)
		if !ok {
			return calcResult{}, false
		}
		if op == "+" {
			left.value += right.value
		} else {
			left.value -= right.value
		}
		left.pos = right.pos
	}
	return left, true
}

func parseCalcMulDiv(tokens []string, pos int, ctx calcContext) (calcResult, bool) {
	left, ok := parseCalcAtom(tokens, pos, ctx)
	if !ok {
		return calcResult{}, false
	}
	for left.pos < len(tokens) {
		op := tokens[left.pos]
		if op != "*" && op != "/" {
			break
		}
		right, ok := parseCalcAtom(tokens, left.pos+1, ctx)
		if !ok {
			return calcResult{}, false
		}
		if op == "*" {
			left.value *= right.value
		} else {
			if right.value == 0 {
				return calcResult{}, false
			}
			left.value /= right.value
		}
		left.pos = right.pos
	}
	return left, true
}

func parseCalcAtom(tokens []string, pos int, ctx calcContext) (calcResult, bool) {
	if pos >= len(tokens) {
		return calcResult{}, false
	}
	token := tokens[pos]
	// Handle parenthesized sub-expressions
	if token == "(" {
		result, ok := parseCalcAddSub(tokens, pos+1, ctx)
		if !ok || result.pos >= len(tokens) || tokens[result.pos] != ")" {
			return calcResult{}, false
		}
		result.pos++ // consume ")"
		return result, true
	}
	// Handle nested math functions inside a calc() atom: `calc`, `min`,
	// `max`, `clamp` followed by `(` ... matching `)`. Mirrors Blink's
	// CSSMathExpressionOperation::ParseMathFunction (css_math_expression_node.cc
	// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f) where each math-function head
	// is a CSSValueID switch arm in ConsumeMathFunctionArguments.
	if expr, consumed, ok := extractNestedMathCall(tokens, pos); ok {
		val, evalOK := EvalMathFunction(expr, ctx)
		if !evalOK {
			return calcResult{}, false
		}
		return calcResult{value: val, pos: pos + consumed}, true
	}
	// Handle percentage values: resolve against percentBase. With
	// percentResolvesToZero, percent terms evaluate to 0 (used in intrinsic
	// sizing where there is no containing block to resolve against).
	if strings.HasSuffix(token, "%") && (ctx.percentBase > 0 || ctx.percentResolvesToZero || ctx.percentBaseKnown) {
		numStr := strings.TrimSuffix(token, "%")
		if num, err := strconv.ParseFloat(numStr, 64); err == nil {
			return calcResult{value: num * ctx.percentBase / 100, pos: pos + 1}, true
		}
	}
	// Parse as a length value using full context (viewport, ch scale, x-height, cap-height, lh-size, ic-width)
	val, ok := parseLengthFullWithCh(token, ctx)
	if ok {
		return calcResult{value: val, pos: pos + 1}, true
	}
	// Try as plain number (unitless, e.g., divisor)
	num, err := strconv.ParseFloat(token, 64)
	if err != nil {
		return calcResult{}, false
	}
	return calcResult{value: num, pos: pos + 1}, true
}

// tokenizeCalc splits a calc expression into tokens: numbers with units, operators, parens.
func tokenizeCalc(expr string) []string {
	var tokens []string
	i := 0
	for i < len(expr) {
		ch := expr[i]
		if ch == ' ' || ch == '\t' {
			i++
			continue
		}
		if ch == '(' || ch == ')' {
			tokens = append(tokens, string(ch))
			i++
			continue
		}
		if ch == '+' || ch == '*' || ch == '/' {
			tokens = append(tokens, string(ch))
			i++
			continue
		}
		// Comma — argument separator for nested math functions. Must be
		// preserved as a distinct token so extractNestedMathCall can
		// reconstruct min()/max()/clamp() argument lists faithfully.
		// (calcContext-level evaluators never see commas — they only
		// appear in re-fed sub-call strings, which SplitTopLevelCommas
		// then splits on.)
		if ch == ',' {
			tokens = append(tokens, ",")
			i++
			continue
		}
		// Minus: could be operator or negative sign
		if ch == '-' {
			// It's an operator if the previous token is a number/closing paren
			if len(tokens) > 0 {
				prev := tokens[len(tokens)-1]
				if prev != "+" && prev != "-" && prev != "*" && prev != "/" && prev != "(" {
					tokens = append(tokens, "-")
					i++
					continue
				}
			}
			// Otherwise it's part of a number (negative sign) — fall through to number parsing
		}
		// Number (possibly with unit suffix)
		start := i
		if expr[i] == '-' {
			i++
		}
		for i < len(expr) && ((expr[i] >= '0' && expr[i] <= '9') || expr[i] == '.') {
			i++
		}
		// Consume unit suffix (px, em, rem, %, etc.)
		unitStart := i
		for i < len(expr) && (isASCIILetter(expr[i]) || expr[i] == '%') {
			i++
		}
		if i > start {
			token := expr[start:i]
			// Handle bare % at unitStart
			if i > unitStart && expr[unitStart:i] == "%" {
				// Keep the full token with %
			}
			tokens = append(tokens, token)
		} else {
			// Unknown character, skip
			i++
		}
	}
	return tokens
}

// Phase 2: Box model helpers

// BoxEdge represents the four sides of a box (top, right, bottom, left)
type BoxEdge struct {
	Top        float64
	Right      float64
	Bottom     float64
	Left       float64
	AutoTop    bool // True if margin-top: auto
	AutoRight  bool // True if margin-right: auto
	AutoBottom bool // True if margin-bottom: auto
	AutoLeft   bool // True if margin-left: auto
}

// GetMargin returns the margin values for all four sides
func (s *Style) GetMargin() BoxEdge {
	top, autoTop := s.getLengthOrAuto("margin-top")
	right, autoRight := s.getLengthOrAuto("margin-right")
	bottom, autoBottom := s.getLengthOrAuto("margin-bottom")
	left, autoLeft := s.getLengthOrAuto("margin-left")

	return BoxEdge{
		Top:        top,
		Right:      right,
		Bottom:     bottom,
		Left:       left,
		AutoTop:    autoTop,
		AutoRight:  autoRight,
		AutoBottom: autoBottom,
		AutoLeft:   autoLeft,
	}
}

// resolveMarginEdge resolves a single margin property against the containing
// block's inline-size. Per CSS 2.1 §8.3, margin values CAN be negative — no
// clamp to zero. A zero containing width is a valid base: a percentage (bare
// or in any math function) contributes 0 and the length terms survive,
// matching Blink's MinimumValueForLength(margin, base), where a calc never
// fails (core/layout/length_utils.cc ComputePhysicalMargins).
func (s *Style) resolveMarginEdge(prop string, containingWidth float64) float64 {
	v, _ := s.resolveLengthOrPercent(prop, containingWidth, true)
	return v
}

// GetMarginForWidth resolves margin values including percentage values against the given containing block width.
// Use this for inline elements where margin percentages must be resolved.
func (s *Style) GetMarginForWidth(containingWidth float64) BoxEdge {
	return BoxEdge{
		Top:    0, // Inline top/bottom margins ignored per CSS 2.1 §8.3
		Right:  s.resolveMarginEdge("margin-right", containingWidth),
		Bottom: 0, // Inline top/bottom margins ignored per CSS 2.1 §8.3
		Left:   s.resolveMarginEdge("margin-left", containingWidth),
	}
}

// GetAllMarginsForWidth resolves all four margin values including percentage values
// against the given containing block inline-size. Per CSS 2.1 §8.3, ALL margin
// percentages (including top/bottom) resolve against the containing block's width
// (inline-size in the containing block's writing mode).
func (s *Style) GetAllMarginsForWidth(containingWidth float64) BoxEdge {
	return BoxEdge{
		Top:    s.resolveMarginEdge("margin-top", containingWidth),
		Right:  s.resolveMarginEdge("margin-right", containingWidth),
		Bottom: s.resolveMarginEdge("margin-bottom", containingWidth),
		Left:   s.resolveMarginEdge("margin-left", containingWidth),
	}
}

// GetPadding returns the padding values for all four sides
func (s *Style) GetPadding() BoxEdge {
	return BoxEdge{
		Top:    s.getLengthOrZero("padding-top"),
		Right:  s.getLengthOrZero("padding-right"),
		Bottom: s.getLengthOrZero("padding-bottom"),
		Left:   s.getLengthOrZero("padding-left"),
	}
}

// GetPaddingForWidth resolves all four padding values including percentage values
// against the given containing block inline-size. Per CSS 2.1 §8.4, ALL padding
// percentages (including top/bottom) resolve against the containing block's width
// (inline-size in the containing block's writing mode).
func (s *Style) GetPaddingForWidth(containingWidth float64) BoxEdge {
	return BoxEdge{
		Top:    s.resolvePaddingEdge("padding-top", containingWidth),
		Right:  s.resolvePaddingEdge("padding-right", containingWidth),
		Bottom: s.resolvePaddingEdge("padding-bottom", containingWidth),
		Left:   s.resolvePaddingEdge("padding-left", containingWidth),
	}
}

// resolvePaddingEdge resolves a single padding property against the
// containing block's inline-size (a zero base is valid, as for margins).
// Padding cannot be negative (CSS 2.1 §8.4).
func (s *Style) resolvePaddingEdge(prop string, containingWidth float64) float64 {
	v, _ := s.resolveLengthOrPercent(prop, containingWidth, true)
	return math.Max(0, v)
}

// GetBorderWidth returns the used border width for all four sides: each
// side's border-*-width (initial medium), or 0 when that side's border-style
// is none or hidden. Mirrors ComputedStyle::Border{Top,Right,Bottom,Left}Width
// → BorderWidth(style, width) (core/style/computed_style.h:585-617 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetBorderWidth() BoxEdge {
	styles := s.GetBorderStyle()
	return BoxEdge{
		Top:    s.borderWidth(styles.Top, "border-top-width"),
		Right:  s.borderWidth(styles.Right, "border-right-width"),
		Bottom: s.borderWidth(styles.Bottom, "border-bottom-width"),
		Left:   s.borderWidth(styles.Left, "border-left-width"),
	}
}

// initialBorderWidth is border-*-width's initial value, medium. Mirrors the
// default_value "3" of border-top-width (core/css/css_properties.json5:2841 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const initialBorderWidth = 3.0

// mediumBorderWidth is the keyword medium as the longhands store it.
var mediumBorderWidth = fmt.Sprintf("%gpx", initialBorderWidth)

// borderWidth returns the used width of a border side: 0 when its style is
// none or hidden (ComputedStyle::BorderWidth, core/style/computed_style.h:585-590
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), else the side's computed
// border-*-width, initialBorderWidth when unset or initial/unset
// (ComputedStyle::BorderTopWidthInternal, computed_style.h:607 @ same SHA).
func (s *Style) borderWidth(style BorderStyle, property string) float64 {
	if style == BorderStyleNone || style == BorderStyleHidden {
		return 0
	}
	v, ok := s.Get(property)
	if !ok || isInitialValueKeyword(v) {
		return initialBorderWidth
	}
	if own := s.lengthForFont(property, v); own != v {
		v, _ = computeLengthComponents(s, own, ClampLineWidth) // as the cascade did
	}
	w, _ := s.GetLengthForVal(v)
	return max(0, w) // CSS Values 4 §10.12: a math function is clamped
}

// isInitialValueKeyword reports whether a non-inherited property's stored
// value is a CSS-wide keyword meaning its initial value (initial, or unset
// on a non-inherited property — Style.Get leaves both in place).
func isInitialValueKeyword(v string) bool {
	kw, _ := cssWideKeyword(v)
	return kw == "initial" || kw == "unset"
}

// getLengthOrZero returns the length value or 0 if not found
func (s *Style) getLengthOrZero(property string) float64 {
	val, ok := s.GetLength(property)
	if !ok {
		return 0
	}
	return val
}

// getLengthOrAuto returns the length value and whether it's "auto"
// Returns (value, isAuto) where value is 0 if auto
func (s *Style) getLengthOrAuto(property string) (float64, bool) {
	if val, ok := s.Get(property); ok {
		if val == "auto" {
			return 0, true
		}
	}
	return s.getLengthOrZero(property), false
}

// Phase 12: Border styling

// BorderStyle represents the border-style property value
type BorderStyle string

const (
	BorderStyleNone   BorderStyle = "none"
	BorderStyleHidden BorderStyle = "hidden"
	BorderStyleInset  BorderStyle = "inset"
	BorderStyleGroove BorderStyle = "groove"
	BorderStyleOutset BorderStyle = "outset"
	BorderStyleRidge  BorderStyle = "ridge"
	BorderStyleDotted BorderStyle = "dotted"
	BorderStyleDashed BorderStyle = "dashed"
	BorderStyleSolid  BorderStyle = "solid"
	BorderStyleDouble BorderStyle = "double"
)

// CollapsedBorderStyle maps a border or column rule style to the one the
// collapsing border model paints: outset as groove and inset as ridge
// (ComputedStyle::CollapsedBorderStyle, core/style/computed_style.h:592-603
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func CollapsedBorderStyle(style BorderStyle) BorderStyle {
	switch style {
	case BorderStyleOutset:
		return BorderStyleGroove
	case BorderStyleInset:
		return BorderStyleRidge
	}
	return style
}

// BorderStyleEdge represents border styles for all four sides
type BorderStyleEdge struct {
	Top    BorderStyle
	Right  BorderStyle
	Bottom BorderStyle
	Left   BorderStyle
}

// GetBorderStyle returns the border style for all four sides
func (s *Style) GetBorderStyle() BorderStyleEdge {
	return BorderStyleEdge{
		Top:    s.getBorderStyleSide("border-top-style"),
		Right:  s.getBorderStyleSide("border-right-style"),
		Bottom: s.getBorderStyleSide("border-bottom-style"),
		Left:   s.getBorderStyleSide("border-left-style"),
	}
}

// getBorderStyleSide returns the border style for a specific side. Unset
// takes border-style's initial value, none (default_value "none" of
// border-top-style, core/css/css_properties.json5:2820 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) getBorderStyleSide(property string) BorderStyle {
	v, ok := s.Get(property)
	if !ok || isInitialValueKeyword(v) {
		return BorderStyleNone
	}
	if isLineStyleKeyword(v) {
		return BorderStyle(v)
	}
	return BorderStyleSolid
}

// EllipticalRadius holds horizontal and vertical radii for a border corner.
type EllipticalRadius struct {
	Rx, Ry float64
}

// IsCircular returns true if both radii are equal.
func (e EllipticalRadius) IsCircular() bool { return e.Rx == e.Ry }

// IsZero returns true if both radii are zero.
func (e EllipticalRadius) IsZero() bool { return e.Rx == 0 && e.Ry == 0 }

// EllipticalRadii holds per-corner elliptical radii for a rounded rectangle.
// Order: [0]=TopLeft, [1]=TopRight, [2]=BottomRight, [3]=BottomLeft.
// Mirrors Blink's FloatRoundedRect::Radii.
type EllipticalRadii [4]EllipticalRadius

// IsZero returns true if all corners have zero radii.
func (r EllipticalRadii) IsZero() bool {
	return r[0].IsZero() && r[1].IsZero() && r[2].IsZero() && r[3].IsZero()
}

// IsCircular returns true if all corners have equal Rx and Ry.
func (r EllipticalRadii) IsCircular() bool {
	return r[0].IsCircular() && r[1].IsCircular() && r[2].IsCircular() && r[3].IsCircular()
}

// ConstrainRadii implements CSS Backgrounds 5.5 corner overlap reduction.
// If the sum of adjacent radii exceeds the corresponding side length,
// all radii are scaled down by a uniform factor.
func (r EllipticalRadii) ConstrainRadii(w, h float64) EllipticalRadii {
	if w <= 0 || h <= 0 {
		return EllipticalRadii{}
	}
	f := 1.0
	// Top edge: TL.Rx + TR.Rx vs width
	if s := r[0].Rx + r[1].Rx; s > 0 && w/s < f {
		f = w / s
	}
	// Bottom edge: BL.Rx + BR.Rx vs width
	if s := r[3].Rx + r[2].Rx; s > 0 && w/s < f {
		f = w / s
	}
	// Left edge: TL.Ry + BL.Ry vs height
	if s := r[0].Ry + r[3].Ry; s > 0 && h/s < f {
		f = h / s
	}
	// Right edge: TR.Ry + BR.Ry vs height
	if s := r[1].Ry + r[2].Ry; s > 0 && h/s < f {
		f = h / s
	}
	if f >= 1 {
		return r
	}
	var out EllipticalRadii
	for i := range r {
		out[i].Rx = r[i].Rx * f
		out[i].Ry = r[i].Ry * f
		// Per Blink: if either component is zero after scaling, zero both.
		if out[i].Rx <= 0 || out[i].Ry <= 0 {
			out[i] = EllipticalRadius{}
		}
	}
	return out
}

// Inset shrinks radii inward by the given amounts (Blink's Radii::Shrink).
// TL: Rx -= left, Ry -= top; TR: Rx -= right, Ry -= top;
// BR: Rx -= right, Ry -= bottom; BL: Rx -= left, Ry -= bottom.
// If either component <= 0, BOTH become 0. Zero radii stay zero.
func (r EllipticalRadii) Inset(top, right, bottom, left float64) EllipticalRadii {
	var out EllipticalRadii
	// TL
	if !r[0].IsZero() {
		out[0].Rx = r[0].Rx - left
		out[0].Ry = r[0].Ry - top
		if out[0].Rx <= 0 || out[0].Ry <= 0 {
			out[0] = EllipticalRadius{}
		}
	}
	// TR
	if !r[1].IsZero() {
		out[1].Rx = r[1].Rx - right
		out[1].Ry = r[1].Ry - top
		if out[1].Rx <= 0 || out[1].Ry <= 0 {
			out[1] = EllipticalRadius{}
		}
	}
	// BR
	if !r[2].IsZero() {
		out[2].Rx = r[2].Rx - right
		out[2].Ry = r[2].Ry - bottom
		if out[2].Rx <= 0 || out[2].Ry <= 0 {
			out[2] = EllipticalRadius{}
		}
	}
	// BL
	if !r[3].IsZero() {
		out[3].Rx = r[3].Rx - left
		out[3].Ry = r[3].Ry - bottom
		if out[3].Rx <= 0 || out[3].Ry <= 0 {
			out[3] = EllipticalRadius{}
		}
	}
	return out
}

// Outset expands radii outward by the given amounts (Blink's Radii::Outset).
// Only adjusts non-zero radii. Zero radii stay zero.
func (r EllipticalRadii) Outset(top, right, bottom, left float64) EllipticalRadii {
	var out EllipticalRadii
	for i := range r {
		out[i] = r[i]
	}
	if !r[0].IsZero() {
		out[0].Rx += left
		out[0].Ry += top
	}
	if !r[1].IsZero() {
		out[1].Rx += right
		out[1].Ry += top
	}
	if !r[2].IsZero() {
		out[2].Rx += right
		out[2].Ry += bottom
	}
	if !r[3].IsZero() {
		out[3].Rx += left
		out[3].Ry += bottom
	}
	return out
}

// adjustedRadiusDimension expands one radius dimension by outset using
// Blink's coverage-factor formula (AdjustedRadiusDimension,
// platform/geometry/float_rounded_rect.cc @ 4883d11fef4a). coverage measures
// how much of the box edge the corner curvature covers; at full coverage the
// expansion is purely additive, at zero coverage it degenerates to the
// retracted CSS Backgrounds 3 §5.4 cubic (CSSWG resolution:
// https://github.com/w3c/csswg-drafts/issues/7103).
func adjustedRadiusDimension(radius, outset, coverage float64) float64 {
	if radius > outset || coverage > 1 {
		return radius + outset
	}
	ratio := radius / outset
	omr := 1 - ratio
	return radius + outset*(1-omr*omr*omr*(1-coverage*coverage*coverage))
}

// OutsetWithCornerCorrectionUsingCoverageFactor expands radii outward
// (or shrinks, for negative outsets), mirroring Blink's
// Radii::OutsetWithCornerCorrectionUsingCoverageFactor +
// ComputeOutsetAdjustedBorderRadius (platform/geometry/float_rounded_rect.cc
// @ 4883d11fef4a, runtime feature ShadowContourFollowsBorder, stable).
// Per-side outsets map to corners like Outset/Inset; w and h are the
// pre-outset box dimensions used for the coverage factor; each dimension
// clamps at 0 independently (gfx::SizeF semantics).
func (r EllipticalRadii) OutsetWithCornerCorrectionUsingCoverageFactor(top, right, bottom, left, w, h float64) EllipticalRadii {
	out := r
	if w <= 0 || h <= 0 {
		return out
	}
	// Corner i takes (x-outset, y-outset) per the Outset/Inset mapping:
	// TL (left, top), TR (right, top), BR (right, bottom), BL (left, bottom).
	sides := [4][2]float64{{left, top}, {right, top}, {right, bottom}, {left, bottom}}
	for i := range out {
		ox, oy := sides[i][0], sides[i][1]
		if out[i].IsZero() || (ox == 0 && oy == 0) {
			continue
		}
		coverage := 2 * math.Min(out[i].Rx/w, out[i].Ry/h)
		out[i].Rx = math.Max(adjustedRadiusDimension(out[i].Rx, ox, coverage), 0)
		out[i].Ry = math.Max(adjustedRadiusDimension(out[i].Ry, oy, coverage), 0)
	}
	return out
}

// BorderRadiusCorners holds the radius for each corner of a box.
type BorderRadiusCorners struct {
	TopLeft     float64
	TopRight    float64
	BottomRight float64
	BottomLeft  float64
}

// IsUniform returns true if all corners have the same radius.
func (r BorderRadiusCorners) IsUniform() bool {
	return r.TopLeft == r.TopRight && r.TopRight == r.BottomRight && r.BottomRight == r.BottomLeft
}

// MaxRadius returns the largest corner radius.
func (r BorderRadiusCorners) MaxRadius() float64 {
	m := r.TopLeft
	if r.TopRight > m {
		m = r.TopRight
	}
	if r.BottomRight > m {
		m = r.BottomRight
	}
	if r.BottomLeft > m {
		m = r.BottomLeft
	}
	return m
}

// GetBorderRadius returns the border-radius value (simplified - single value for all corners)
func (s *Style) GetBorderRadius() float64 {
	corners := s.GetBorderRadiusCorners()
	return corners.MaxRadius()
}

// GetBorderRadiusCorners returns per-corner border-radius values.
func (s *Style) GetBorderRadiusCorners() BorderRadiusCorners {
	return s.GetBorderRadiusCornersResolved(0, 0)
}

// GetBorderRadiusCornersResolved returns per-corner border-radius values,
// resolving percentage values against the given box dimensions.
// Per CSS spec, horizontal radius percentages resolve against box width,
// vertical radius percentages resolve against box height.
// For the simplified (circular) case, we use the geometric mean approach:
// percentage is resolved as pct * sqrt(width*height) for consistency, but
// since this returns only horizontal radius, we resolve against width.
func (s *Style) GetBorderRadiusCornersResolved(boxWidth, boxHeight float64) BorderRadiusCorners {
	var corners BorderRadiusCorners

	// For percentage resolution of circular border-radius, the spec says:
	// horizontal radius: percentage of width; vertical radius: percentage of height.
	// For the simplified single-radius case, we use the respective dimension.
	// The diagonal reference (sqrt(w²+h²)/sqrt(2)) is NOT correct per spec.

	// Check individual corners first (higher specificity)
	if r := s.parseBorderRadiusFirstWithRef("border-top-left-radius", boxWidth); r > 0 {
		corners.TopLeft = r
	}
	if r := s.parseBorderRadiusFirstWithRef("border-top-right-radius", boxWidth); r > 0 {
		corners.TopRight = r
	}
	if r := s.parseBorderRadiusFirstWithRef("border-bottom-right-radius", boxWidth); r > 0 {
		corners.BottomRight = r
	}
	if r := s.parseBorderRadiusFirstWithRef("border-bottom-left-radius", boxWidth); r > 0 {
		corners.BottomLeft = r
	}

	// If any individual corner was set, return those values
	if corners.TopLeft > 0 || corners.TopRight > 0 || corners.BottomRight > 0 || corners.BottomLeft > 0 {
		return corners
	}

	// Fall back to shorthand border-radius (already expanded by expandShorthand)
	// Check for percentage in shorthand
	if val, ok := s.Get("border-radius"); ok {
		if pct, ok := ParsePercentage(val); ok {
			r := pct / 100 * boxWidth
			return BorderRadiusCorners{r, r, r, r}
		}
		if r, ok := s.GetLength("border-radius"); ok {
			return BorderRadiusCorners{r, r, r, r}
		}
	}

	return corners // all zeros
}

// parseBorderRadiusFirst parses a border-radius value, returning the first (horizontal) radius.
// Handles both single value "10px" and two-value "75px 50px" syntax.
func (s *Style) parseBorderRadiusFirst(property string) float64 {
	return s.parseBorderRadiusFirstWithRef(property, 0)
}

// parseBorderRadiusFirstWithRef parses a border-radius value with a reference length for percentage resolution.
// Per CSS spec: if either component is zero or negative, the corner is not rounded.
func (s *Style) parseBorderRadiusFirstWithRef(property string, refLen float64) float64 {
	val, ok := s.Get(property)
	if !ok {
		return 0
	}
	// splitShorthandParts is paren-aware; strings.Fields would mis-split
	// `calc(10px + 5%) 0` into `["calc(10px", "+", "5%)", "0"]`.
	parts := splitShorthandParts(val)

	// Two-value syntax: "25px 0" or "50px -25px" — check both components.
	if len(parts) == 2 {
		ctx := s.cssToLengthConversionData()
		rx := parseBorderRadiusComponent(parts[0], ctx, refLen)
		ry := parseBorderRadiusComponent(parts[1], ctx, refLen)
		// If either component is zero or negative, the corner is sharp.
		// Negative values make the declaration invalid per CSS spec.
		if rx <= 0 || ry <= 0 {
			return 0
		}
		return rx
	}

	// Single value: try percentage, then length.
	if pct, ok := ParsePercentage(val); ok {
		r := pct / 100 * refLen
		if r <= 0 {
			return 0
		}
		return r
	}
	if r, ok := s.GetLengthForVal(val); ok {
		if r <= 0 {
			return 0
		}
		return r
	}
	return 0
}

// parseBorderRadiusComponent parses a single border-radius component (length,
// percentage, or math function). Returns a negative value for invalid/negative
// inputs so callers can detect it. Percentages (bare or in a math function)
// resolve against refLen (the relevant box dimension — width for Rx, height
// for Ry).
func parseBorderRadiusComponent(val string, ctx calcContext, refLen float64) float64 {
	ctx.percentBase = refLen
	if r, ok := computeLengthOrPercentage(strings.TrimSpace(val), ctx); ok {
		return r
	}
	return -1 // unparseable = invalid
}

// GetBorderRadiusCornersElliptical returns per-corner elliptical border-radius values.
// Each corner may have different horizontal and vertical radii.
func (s *Style) GetBorderRadiusCornersElliptical() [4]EllipticalRadius {
	var corners [4]EllipticalRadius
	for i, prop := range borderRadiusLonghands {
		corners[i] = s.parseBorderRadiusElliptical(prop)
	}
	// Check if any was set
	anySet := false
	for _, c := range corners {
		if c.Rx > 0 || c.Ry > 0 {
			anySet = true
			break
		}
	}
	if !anySet {
		if r, ok := s.GetLength("border-radius"); ok {
			for i := range corners {
				corners[i] = EllipticalRadius{r, r}
			}
		}
	}
	return corners
}

// HasEllipticalBorderRadius returns true if any corner has different Rx and Ry.
func (s *Style) HasEllipticalBorderRadius() bool {
	corners := s.GetBorderRadiusCornersElliptical()
	for _, c := range corners {
		if c.Rx != c.Ry && (c.Rx > 0 || c.Ry > 0) {
			return true
		}
	}
	return false
}

func (s *Style) parseBorderRadiusElliptical(property string) EllipticalRadius {
	val, ok := s.Get(property)
	if !ok {
		return EllipticalRadius{}
	}
	// Try as single value first
	if r, ok := s.GetLengthForVal(val); ok {
		return EllipticalRadius{r, r}
	}
	// Two-value syntax: "75px 50px" or "calc(...) calc(...)" (paren-aware).
	parts := splitShorthandParts(val)
	var result EllipticalRadius
	if len(parts) >= 1 {
		if r, ok := s.GetLengthForVal(parts[0]); ok {
			result.Rx = r
			result.Ry = r // default same
		}
	}
	if len(parts) >= 2 {
		if r, ok := s.GetLengthForVal(parts[1]); ok {
			result.Ry = r
		}
	}
	return result
}

// GetBorderRadiiResolved returns per-corner elliptical border-radius values,
// resolving percentages: Rx% against boxWidth, Ry% against boxHeight.
// Per CSS spec, negative values and values where either component is zero
// result in a sharp (zero) corner.
func (s *Style) GetBorderRadiiResolved(boxWidth, boxHeight float64) EllipticalRadii {
	var radii EllipticalRadii
	for i, prop := range borderRadiusLonghands {
		radii[i] = s.parseBorderRadiusEllipticalResolved(prop, boxWidth, boxHeight)
	}
	// Check if any was set via individual properties
	anySet := false
	for _, c := range radii {
		if !c.IsZero() {
			anySet = true
			break
		}
	}
	if !anySet {
		// Fall back to shorthand border-radius
		if val, ok := s.Get("border-radius"); ok {
			ctx := s.cssToLengthConversionData()
			rx := parseBorderRadiusComponent(val, ctx, boxWidth)
			if rx > 0 {
				// Single-value shorthand: same Rx and Ry
				// For percentage, Ry resolves against height
				ry := parseBorderRadiusComponent(val, ctx, boxHeight)
				if ry > 0 {
					e := EllipticalRadius{rx, ry}
					return EllipticalRadii{e, e, e, e}
				}
			}
		}
	}
	return radii
}

// parseBorderRadiusEllipticalResolved parses a per-corner border-radius value
// with percentage resolution against the given box dimensions.
func (s *Style) parseBorderRadiusEllipticalResolved(property string, boxWidth, boxHeight float64) EllipticalRadius {
	val, ok := s.Get(property)
	if !ok {
		return EllipticalRadius{}
	}
	// Paren-aware split: `calc(10px + 5%) calc(...)` would be mis-split by strings.Fields.
	parts := splitShorthandParts(val)

	ctx := s.cssToLengthConversionData()

	if len(parts) == 2 {
		// Two-value syntax: "25px 50%" or "50px -25px"
		rx := parseBorderRadiusComponent(parts[0], ctx, boxWidth)
		ry := parseBorderRadiusComponent(parts[1], ctx, boxHeight)
		// If either component is zero or negative, corner is sharp
		if rx <= 0 || ry <= 0 {
			return EllipticalRadius{}
		}
		return EllipticalRadius{rx, ry}
	}

	// Single value: resolves against both dimensions
	rx := parseBorderRadiusComponent(val, ctx, boxWidth)
	ry := parseBorderRadiusComponent(val, ctx, boxHeight)
	if rx <= 0 || ry <= 0 {
		return EllipticalRadius{}
	}
	return EllipticalRadius{rx, ry}
}

// GetMaxWidth returns the max-width value if set
func (s *Style) GetMaxWidth() (float64, bool) {
	return s.GetLength("max-width")
}

// Phase 4: Positioning helpers

// Position type constants
type PositionType string

const (
	PositionStatic   PositionType = "static"
	PositionRelative PositionType = "relative"
	PositionAbsolute PositionType = "absolute"
	PositionFixed    PositionType = "fixed"
	PositionSticky   PositionType = "sticky"
)

// GetPosition returns the position type (default: static)
func (s *Style) GetPosition() PositionType {
	pos, ok := s.Get("position")
	if !ok {
		return PositionStatic
	}
	switch pos {
	case "relative":
		return PositionRelative
	case "absolute":
		return PositionAbsolute
	case "fixed":
		return PositionFixed
	case "sticky":
		return PositionSticky
	default:
		return PositionStatic
	}
}

// GetPositionOffset returns the offset values for positioned elements
type PositionOffset struct {
	Top       float64
	Right     float64
	Bottom    float64
	Left      float64
	HasTop    bool
	HasRight  bool
	HasBottom bool
	HasLeft   bool
}

// GetPositionOffset returns positioning offset values.
// Percentage values are not resolved (use GetPositionOffsetResolved for that).
func (s *Style) GetPositionOffset() PositionOffset {
	return s.GetPositionOffsetResolved(0, 0)
}

// GetPositionOffsetResolved returns positioning offset values with percentage
// resolution. For top/bottom, percentages resolve against cbHeight. For
// left/right, percentages resolve against cbWidth.
func (s *Style) GetPositionOffsetResolved(cbWidth, cbHeight float64) PositionOffset {
	offset := PositionOffset{}
	offset.Top, offset.HasTop = s.resolveLengthOrPercent("top", cbHeight, false)
	offset.Right, offset.HasRight = s.resolveLengthOrPercent("right", cbWidth, false)
	offset.Bottom, offset.HasBottom = s.resolveLengthOrPercent("bottom", cbHeight, false)
	offset.Left, offset.HasLeft = s.resolveLengthOrPercent("left", cbWidth, false)
	return offset
}

// EvalMathWithBase evaluates a CSS math function (calc/min/max/clamp) using
// the style's full font/viewport context plus the supplied percent base.
// Returns (result, true) on success, (0, false) on parse/type errors or when
// val isn't a math function.
func (s *Style) EvalMathWithBase(val string, percentBase float64) (float64, bool) {
	if !IsMathFunction(val) {
		return 0, false
	}
	return EvalMathFunction(val, s.cssToLengthConversionDataWithPercentBase(percentBase, false))
}

// ResolveLengthPercentage resolves property as a <length-percentage> through
// this style's conversion data, its percentages (bare, or in calc() / min()
// / max() / clamp()) of percentBase, a zero base giving 0: Length::Evaluate
// with the use-time percentage base (length.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). False when unset, auto or
// invalid.
func (s *Style) ResolveLengthPercentage(property string, percentBase float64) (float64, bool) {
	return s.resolveLengthOrPercent(property, percentBase, true)
}

// resolveLengthOrPercent resolves property as a <length-percentage> through
// this style's conversion data, taking percentages (bare, or in calc() /
// min() / max() / clamp() alike) of reference; false when unset, auto or
// invalid. percentResolvesToZero lets % terms evaluate against a zero
// reference.
func (s *Style) resolveLengthOrPercent(property string, reference float64, percentResolvesToZero bool) (float64, bool) {
	val, ok := s.Get(property)
	if !ok || val == "auto" {
		return 0, false
	}
	return computeLengthOrPercentage(val, s.cssToLengthConversionDataWithPercentBase(reference, percentResolvesToZero))
}

// computeLengthOrPercentage resolves a <length-percentage> value against ctx,
// taking percentages (bare or inside a math function) of ctx.percentBase.
// Mirrors Blink's ComputeFontSize / FloatValueForLength split: a length
// computes through the conversion data, a math function evaluates with the
// percentage base (core/css/resolver/style_builder_converter.cc:912-924 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func computeLengthOrPercentage(val string, ctx calcContext) (float64, bool) {
	// CSS Values 4 §10: math functions (calc/min/max/clamp) with a % term
	// need the reference as percent base; the full context resolves the
	// font-relative and viewport units inside the expression.
	if IsMathFunctionWithPercent(val) {
		if result, calcOK := EvalMathFunction(val, ctx); calcOK {
			return result, true
		}
	}
	if length, ok := parseLengthFullWithCh(val, ctx); ok {
		return length, true
	}
	if pct, ok := ParsePercentage(val); ok {
		return pct / 100.0 * ctx.percentBase, true
	}
	return 0, false
}

// GetZIndex returns the z-index value (default: 0). A `calc()`-resolved
// z-index is rounded toward positive infinity per CSS Values 4 §6.3:
// "Halfway values are rounded toward positive infinity." So
// `z-index: calc(3 / 2)` → 2, not 1.
func (s *Style) GetZIndex() int {
	if zindex, ok := s.Get("z-index"); ok {
		// Simple integer parsing first (most common case).
		var z int
		if _, err := fmt.Sscanf(zindex, "%d", &z); err == nil {
			return z
		}
		// calc()/min()/max()/clamp() — compute the numeric value and
		// round per §6.3 (round half toward +inf).
		if IsMathFunction(zindex) {
			if v, ok := EvalMathFunction(zindex, s.cssToLengthConversionData()); ok {
				return int(math.Floor(v + 0.5))
			}
		}
	}
	return 0
}

// HasExplicitZIndex returns true if z-index is set to an integer value
// (not "auto" or unset). Only positioned elements with explicit z-index
// create new stacking contexts.
func (s *Style) HasExplicitZIndex() bool {
	zindex, ok := s.Get("z-index")
	if !ok || zindex == "auto" || zindex == "" {
		return false
	}
	var z int
	if _, err := fmt.Sscanf(zindex, "%d", &z); err == nil {
		return true
	}
	// calc() z-index: treat as explicit when the expression resolves to
	// a number. Mirrors Blink's CSSPropertyParser, which accepts any
	// <integer> form for z-index including math functions.
	if IsMathFunction(zindex) {
		_, ok := EvalMathFunction(zindex, s.cssToLengthConversionData())
		return ok
	}
	return false
}

// ParseInlineStyle parses a `style=""` attribute's contents. ctx carries
// the owning document's BaseDir; every url() token in the value is rewritten
// to its absolute form against ctx before being stored in Style.Properties.
// Pass nil for "no base URL" (test fixtures that don't exercise URL composition).
func ParseInlineStyle(styleAttr string, ctx *ParserContext) *Style {
	style := NewStyle()
	decls, importantProps := parseInlineDeclarations(styleAttr, ctx), make(map[string]bool)
	for _, important := range []bool{false, true} {
		applyInlineDeclarations(style, decls, important, importantProps, func(string) {})
	}
	return style
}

// applyInlineDeclarations applies one pass over a style attribute's
// declarations to style (applyDeclarationPass): the important ones or the
// others. applied is told each property set.
func applyInlineDeclarations(style *Style, decls *DeclarationResult, important bool, importantProps map[string]bool, applied func(property string)) {
	applyDeclarationPass(style, decls, important, importantProps, nil, func(property, value string) {
		expandShorthand(style, property, value)
		applied(property)
	})
}

// parseInlineDeclarations parses a style attribute as the declaration list
// a rule's block is (parseDeclarations: validation, in-block !important),
// once its url() tokens are resolved against ctx — one declaration-list
// parser for both, as Blink's (CSSParser::ParseInlineStyleDeclaration @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func parseInlineDeclarations(styleAttr string, ctx *ParserContext) *DeclarationResult {
	// Resolve every url() token against ctx.BaseDir up front, as
	// ParseStylesheet does (CSSParserContext::CompleteURL).
	// Comments go first, as for a stylesheet, so a `!` or `;` in one is
	// not syntax.
	return parseDeclarations(ctx.RewriteURLs(StripComments(styleAttr)))
}

// normalizeVendorPrefixedValue resolves common vendor-prefixed length/width keywords
// to their standard CSS equivalents.
func normalizeVendorPrefixedValue(val string) string {
	lower := strings.ToLower(strings.TrimSpace(val))
	switch lower {
	case "-webkit-fill-available", "-moz-available", "-webkit-stretch", "stretch":
		return "100%"
	case "-webkit-fit-content", "-moz-fit-content":
		return "fit-content"
	case "-webkit-max-content", "-moz-max-content":
		return "max-content"
	case "-webkit-min-content", "-moz-min-content":
		return "min-content"
	}
	return val
}

// expandShorthand expands shorthand CSS properties into individual properties
func expandShorthand(style *Style, property, value string) {
	// Custom properties (--*) are never shorthands — store as-is
	if isCustomProperty(property) {
		style.Set(property, value)
		return
	}
	// A CSS-wide keyword on a shorthand sets every longhand to it (CSS
	// Cascade 4 §7.3), whatever the shorthand's own grammar.
	if longhands, ok := shorthandLonghands[property]; ok && setLonghandsToCSSWideKeyword(style, value, longhands) {
		return
	}
	// Already pending, from the block's own expansion. A shorthand stored whole
	// (overflow, border-radius) is one of the keys that hold it, and must not
	// be made pending again.
	if strings.HasPrefix(value, pendingSubstitutionPrefix) {
		style.Set(property, value)
		return
	}
	references := scanSubstitutionFunctions(value)
	if references.badURL {
		return // valid for no property
	}
	// A shorthand with a var(), env() or attr() is expanded once that is
	// substituted (styleCascade.resolvePendingSubstitution).
	if references.varOrEnv || references.attr {
		if keys := pendingSubstitutionKeys(property); keys != nil {
			pending := pendingSubstitutionValue(property, value)
			for _, key := range keys {
				style.Set(key, pending)
			}
			return
		}
	}
	// A longhand's own value is parsed then too; until it is, no check below
	// applies to it.
	if references.varOrEnv {
		style.Set(storageKey(property), value)
		return
	}
	switch property {
	case "margin", "padding":
		// margin: 10px -> margin-top/right/bottom/left: 10px
		expandSides(style, property+"-", value, "")
	case "border":
		// border: 1px solid black -> border-width/style/color
		expandBorderSides(style, value, "border-top", "border-right", "border-bottom", "border-left")
	case "border-top", "border-right", "border-bottom", "border-left":
		expandBorderSides(style, value, property)
	case "border-width", "border-style", "border-color":
		expandSides(style, "border-", value, strings.TrimPrefix(property, "border"))
	case "border-radius":
		expandBorderRadiusProperty(style, value)
	case "border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius":
		if _, wide := cssWideKeyword(value); wide || references.attr || isValidLonghandValue(property, value) {
			style.Set(property, value)
		}
	case "background":
		expandBackgroundProperty(style, value)
	case "font":
		expandFontProperty(style, value)
	case "flex":
		expandFlexProperty(style, value)
	case "flex-flow":
		expandFlexFlowProperty(style, value)
	case "list-style":
		// list-style shorthand: sets list-style-type, list-style-position, list-style-image
		// Parse the shorthand by tokenizing and categorizing each component.
		// Positions: inside, outside. Types: none, disc, circle, square, decimal,
		// or a quoted <string> (CSS Lists 3 §3.2 list-style-type accepts <string>).
		// Image: url(...) or none.
		// Tokenize preserving url(...) and quoted strings as single tokens.
		var listTokens []string
		rest := value
		for rest != "" {
			rest = strings.TrimSpace(rest)
			if rest == "" {
				break
			}
			if strings.HasPrefix(rest, "url(") {
				// Find matching close paren, respecting quotes.
				depth := 0
				inQ := byte(0)
				i := 0
				for i < len(rest) {
					ch := rest[i]
					if inQ != 0 {
						if ch == inQ {
							inQ = 0
						}
					} else if ch == '\'' || ch == '"' {
						inQ = ch
					} else if ch == '(' {
						depth++
					} else if ch == ')' {
						depth--
						if depth == 0 {
							i++
							break
						}
					}
					i++
				}
				listTokens = append(listTokens, rest[:i])
				rest = rest[i:]
			} else if rest[0] == '"' || rest[0] == '\'' {
				// Quoted string token for list-style-type: <string> (CSS Lists 3 §3.2).
				// Preserve the quote bytes so downstream type-classification can
				// distinguish a string literal from a keyword.
				q := rest[0]
				i := 1
				for i < len(rest) {
					if rest[i] == '\\' && i+1 < len(rest) {
						i += 2
						continue
					}
					if rest[i] == q {
						i++
						break
					}
					i++
				}
				listTokens = append(listTokens, rest[:i])
				rest = rest[i:]
			} else {
				idx := strings.IndexByte(rest, ' ')
				if idx < 0 {
					listTokens = append(listTokens, rest)
					rest = ""
				} else {
					listTokens = append(listTokens, rest[:idx])
					rest = rest[idx+1:]
				}
			}
		}
		// Every longhand is set, the ones the value omits to their initial
		// values (ListStyle::ParseShorthand, core/css/properties/shorthands/
		// shorthands_custom.cc:4233-4267 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		for _, longhand := range shorthandLonghands[property] {
			style.Set(longhand, nonDefaultInitialValues[longhand])
		}
		foundType := false
		for _, tok := range listTokens {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			if strings.HasPrefix(tok, "url(") {
				style.Set("list-style-image", tok)
			} else if tok == "inside" || tok == "outside" {
				style.Set("list-style-position", tok)
			} else if tok == "none" {
				// The first none is the type's; another leaves the image
				// none, as it is.
				if !foundType {
					style.Set("list-style-type", "none")
					foundType = true
				}
			} else {
				style.Set("list-style-type", tok)
				foundType = true
			}
		}
	case "gap":
		// gap: row-gap, then column-gap, the one value for both;
		// components are split respecting parentheses, so a calc() is one
		// (Gap::ParseShorthand @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		parts := splitShorthandParts(value)
		if len(parts) == 1 {
			style.Set("row-gap", parts[0])
			style.Set("column-gap", parts[0])
		} else if len(parts) == 2 {
			style.Set("row-gap", parts[0])
			style.Set("column-gap", parts[1])
		}
	case "contain-intrinsic-size":
		// contain-intrinsic-size: <axis>{1,2} → contain-intrinsic-width /
		// -height, the second defaulting to the first; an invalid value
		// drops the declaration (ContainIntrinsicSize::ParseShorthand,
		// Blink css_parsing_utils @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if axes, ok := parseContainIntrinsicSizeAxes(value); ok {
			style.Set("contain-intrinsic-width", axes[0])
			style.Set("contain-intrinsic-height", axes[len(axes)-1])
		}
	case "contain-intrinsic-width", "contain-intrinsic-height",
		"contain-intrinsic-inline-size", "contain-intrinsic-block-size":
		// One <axis> or a CSS-wide keyword, else the declaration is
		// dropped (ConsumeIntrinsicSizeLonghand, the parse_helper of all
		// four, css_properties.json5:9333-9353 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The logical pair is
		// stored under its internal key until
		// resolveDirectionAwareProperties maps it onto width or height.
		key := storageKey(property)
		if isCSSWideKeyword(strings.TrimSpace(value)) {
			style.Set(key, value)
		} else if axes, ok := parseContainIntrinsicSizeAxes(value); ok && len(axes) == 1 {
			style.Set(key, axes[0])
		}
	case "place-items":
		// place-items shorthand: <align-items> <justify-items>
		parts := strings.Fields(value)
		if len(parts) == 1 {
			style.Set("align-items", parts[0])
			style.Set("justify-items", parts[0])
		} else if len(parts) >= 2 {
			style.Set("align-items", parts[0])
			style.Set("justify-items", parts[1])
		}
	case "place-content":
		// place-content shorthand: <align-content> <justify-content>
		parts := strings.Fields(value)
		if len(parts) == 1 {
			style.Set("align-content", parts[0])
			style.Set("justify-content", parts[0])
		} else if len(parts) >= 2 {
			style.Set("align-content", parts[0])
			style.Set("justify-content", parts[1])
		}
	case "place-self":
		// place-self shorthand: <align-self> <justify-self>
		parts := strings.Fields(value)
		if len(parts) == 1 {
			style.Set("align-self", parts[0])
			style.Set("justify-self", parts[0])
		} else if len(parts) >= 2 {
			style.Set("align-self", parts[0])
			style.Set("justify-self", parts[1])
		}
	case "columns":
		// columns shorthand. CSS Multicol L1: <column-width> || <column-count>.
		// CSS Multicol L2 §4.1 extends this with an optional `/ <column-height>`
		// suffix: `columns: 2 / 100px`, `columns: 20em auto / 200px`, etc.
		// Split on `/` first: the segment after the `/` is column-height (any
		// length or `auto`). The segment before is the L1 shorthand.
		// Both longhands are set every time, an omitted one to its initial
		// value auto (Columns::ParseShorthand, core/css/properties/
		// shorthands/shorthands_custom.cc:1941-1994 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		headValue, heightValue, hasSlash := strings.Cut(value, "/")
		columnWidth, columnCount := "auto", "auto"
		for _, part := range strings.Fields(headValue) {
			if part == "auto" {
				continue
			}
			if n, err := strconv.Atoi(part); err == nil && n >= 1 {
				// <column-count> requires an integer in [1,∞]. `0` and
				// negatives fall through to the column-width branch (a bare
				// `0` is a valid zero-length; negatives are rejected by the
				// parse-time isValidColumnsShorthand check before reaching
				// expandShorthand). Mirrors Blink's column-shorthand parser.
				columnCount = part
			} else {
				columnWidth = part
			}
		}
		style.Set("column-width", columnWidth)
		style.Set("column-count", columnCount)
		if hasSlash {
			h := strings.TrimSpace(heightValue)
			if h != "" {
				style.Set("column-height", h)
			}
		}
	case "white-space", "text-wrap":
		expandWrappingShorthand(style, property, value)
	case "overflow":
		// overflow shorthand: 1 or 2 values for overflow-x and overflow-y.
		// The "overflow" remnant (GetOverflow's fallback) MUST store the full
		// declared value: the cascade re-expands rule.Declarations entries in
		// random map order, and a lossy remnant re-expanding after the
		// longhands would clobber overflow-y (LOU-301). Full value =
		// idempotent re-expansion in any order.
		x, y := value, value
		if parts := strings.Fields(value); len(parts) == 2 {
			x, y = parts[0], parts[1]
		}
		style.Set("overflow", value)
		style.Set("overflow-x", x)
		style.Set("overflow-y", y)
	// CSS Logical Properties: a logical longhand is stored only under its
	// internal key (logicalLonghandStorageKeys) and cascades as itself;
	// resolveDirectionAwareProperties maps it onto its physical longhand for
	// the element's writing-mode and direction at computed time.
	case "margin-inline-start", "margin-inline-end", "margin-block-start", "margin-block-end",
		"padding-inline-start", "padding-inline-end", "padding-block-start", "padding-block-end",
		"inset-inline-start", "inset-inline-end", "inset-block-start", "inset-block-end",
		"scroll-margin-inline-start", "scroll-margin-inline-end", "scroll-margin-block-start", "scroll-margin-block-end",
		"scroll-padding-inline-start", "scroll-padding-inline-end", "scroll-padding-block-start", "scroll-padding-block-end",
		"border-inline-start-width", "border-inline-end-width", "border-block-start-width", "border-block-end-width",
		"border-inline-start-style", "border-inline-end-style", "border-block-start-style", "border-block-end-style",
		"border-inline-start-color", "border-inline-end-color", "border-block-start-color", "border-block-end-color":
		style.Set("_"+property, value)
	case "margin-inline", "margin-block", "padding-inline", "padding-block", "inset-inline", "inset-block",
		"scroll-margin-inline", "scroll-margin-block", "scroll-padding-inline", "scroll-padding-block":
		// <start> [<end>]: one value sets both.
		parts := splitShorthandParts(value)
		if len(parts) == 0 || len(parts) > 2 {
			return
		}
		end := parts[len(parts)-1]
		style.Set("_"+property+"-start", parts[0])
		style.Set("_"+property+"-end", end)
	case "border-inline", "border-block":
		expandBorderSides(style, value, "_"+property+"-start", "_"+property+"-end")
	case "border-inline-start", "border-inline-end", "border-block-start", "border-block-end":
		expandBorderSides(style, value, "_"+property)
	case "inset":
		expandSides(style, "", value, "")
	case "scroll-margin", "scroll-padding":
		expandSides(style, property+"-", value, "")
	case "inline-size", "block-size", "min-inline-size", "min-block-size", "max-inline-size", "max-block-size":
		style.Set("_"+property, normalizeVendorPrefixedValue(value))
	case "outline":
		expandOutlineShorthand(style, value)
	case "column-rule":
		expandColumnRuleShorthand(style, value)
	case "grid-area":
		// Omitted: grid-column-start copies grid-row-start, grid-row-end
		// copies grid-row-start, grid-column-end copies grid-column-start.
		expandGridLineShorthand(style, value, shorthandLonghands[property], []int{0, 0, 0, 1})
	case "grid-row", "grid-column":
		expandGridLineShorthand(style, value, shorthandLonghands[property], []int{0, 0})
	case "grid-template":
		s := newComponentStream(value)
		if rows, columns, areas, ok := consumeGridTemplateShorthand(s); ok && s.atEnd() {
			style.Set("grid-template-rows", rows)
			style.Set("grid-template-columns", columns)
			style.Set("grid-template-areas", areas)
		}
	case "grid":
		expandGridShorthand(style, value)
	case "transition":
		// Store transition value as-is; static renderer ignores it
		style.Set("transition", value)
	case "animation":
		// CSS Animations §4: decompose the `animation` shorthand into its 8
		// longhands so the keyframe-application pass (pkg/css/animation.go) can
		// read them. The raw `animation` key is intentionally NOT stored: doing
		// so would let the cascade re-expand it and race a same-rule
		// animation-* longhand declaration (declaration order is lost once a
		// rule's declarations are a map).
		expandAnimationShorthand(style, value)
	case "transition-property", "transition-duration", "transition-timing-function", "transition-delay",
		"transition-behavior":
		style.Set(property, value)
	case "animation-name", "animation-duration", "animation-timing-function", "animation-delay",
		"animation-iteration-count", "animation-direction", "animation-fill-mode", "animation-play-state",
		"animation-range", "animation-timeline":
		style.Set(property, value)
	case "text-emphasis":
		// text-emphasis shorthand: <style> || <color>
		// Either component may appear first; color is detected by ParseColor.
		parts := splitTopLevelFields(value)
		if len(parts) == 0 {
			break
		}
		// Collect non-color parts as style, color part as color
		var styleParts []string
		colorSet := false
		for _, p := range parts {
			if !colorSet {
				if _, ok := ParseColor(p); ok {
					style.Set("text-emphasis-color", p)
					colorSet = true
					continue
				}
			}
			styleParts = append(styleParts, p)
		}
		if len(styleParts) > 0 {
			style.Set("text-emphasis-style", strings.Join(styleParts, " "))
		}
	case "width", "height", "min-width", "max-width", "min-height", "max-height", "flex-basis":
		// Normalize vendor-prefixed size keywords before storing
		style.Set(property, normalizeVendorPrefixedValue(value))
	case "border-image":
		// border-image shorthand per CSS Backgrounds 3 §6.6:
		//   <source> [<slice>{1,4}[/<width>{1,4}[/<outset>{1,4}]]?]? <repeat>{1,2}?
		// Every omitted longhand resets to its initial value per the CSS
		// shorthand resolution rule. The <repeat> keywords (stretch | repeat |
		// round | space) terminate the last whitespace-separated section.
		// Mirrors Blink's CSSBorderImageShorthand parser at SHA
		// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		v := strings.TrimSpace(value)
		// Reset all longhands to initial; the assignments below override
		// whichever components the value supplies.
		style.Set("border-image-source", "none")
		style.Set("border-image-slice", "100%")
		style.Set("border-image-width", "1")
		style.Set("border-image-outset", "0")
		style.Set("border-image-repeat", "stretch")
		// Split into slash-separated parts (but be careful of slashes inside parens).
		slashParts := splitBorderImageSlashes(v)
		// extractRepeat splits trailing repeat keywords off a slash-section's
		// trailing whitespace-separated tokens.
		isRepeatKw := func(s string) bool {
			switch s {
			case "stretch", "repeat", "round", "space":
				return true
			}
			return false
		}
		extractRepeat := func(section string) (prefix, repeatStr string) {
			fields := strings.Fields(section)
			n := len(fields)
			for n > 0 && isRepeatKw(fields[n-1]) {
				n--
			}
			if n == len(fields) {
				return section, ""
			}
			return strings.Join(fields[:n], " "), strings.Join(fields[n:], " ")
		}
		var repeatStr string
		if len(slashParts) >= 1 {
			firstPart := strings.TrimSpace(slashParts[0])
			srcEnd := findBorderImageSourceEnd(firstPart)
			src := strings.TrimSpace(firstPart[:srcEnd])
			rest := strings.TrimSpace(firstPart[srcEnd:])
			if src == "" {
				src = "none"
			}
			style.Set("border-image-source", src)
			if len(slashParts) == 1 {
				// No slashes: trailing tokens may be the repeat keyword(s).
				slice, rep := extractRepeat(rest)
				if rep != "" {
					repeatStr = rep
				}
				if slice != "" {
					style.Set("border-image-slice", slice)
				}
			} else if rest != "" {
				style.Set("border-image-slice", rest)
			}
		}
		if len(slashParts) == 2 {
			widthSec, rep := extractRepeat(strings.TrimSpace(slashParts[1]))
			if rep != "" {
				repeatStr = rep
			}
			if widthSec != "" {
				style.Set("border-image-width", widthSec)
			}
		} else if len(slashParts) >= 3 {
			style.Set("border-image-width", strings.TrimSpace(slashParts[1]))
			outsetSec, rep := extractRepeat(strings.TrimSpace(slashParts[2]))
			if rep != "" {
				repeatStr = rep
			}
			if outsetSec != "" {
				style.Set("border-image-outset", outsetSec)
			}
		}
		if repeatStr != "" {
			style.Set("border-image-repeat", repeatStr)
		}
	case "text-decoration":
		// CSS Text Decor 4 §2.6: text-decoration is a shorthand for:
		//   text-decoration-line, text-decoration-style,
		//   text-decoration-color, text-decoration-thickness.
		// Each omitted component is reset to its initial value.
		// Mirrors Blink at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		expandTextDecorationShorthand(style, value)
	case "font-synthesis":
		// CSS Fonts 4 §6.5: font-synthesis is a shorthand for:
		//   font-synthesis-weight, font-synthesis-style,
		//   font-synthesis-small-caps, font-synthesis-position.
		// Grammar: none | [ weight || style || small-caps || position ].
		// Any longhand not listed in the value is set to `none`; `none`
		// alone sets all four to `none`. Mirrors Blink's
		// `font_synthesis.cc::ParseShorthand` at SHA
		// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		expandFontSynthesisShorthand(style, value)
	case "font-variant":
		// An invalid value sets nothing, so the declaration drops.
		for lh, v := range parseFontVariantShorthand(value) {
			style.Set(lh, v)
		}
	case "all":
		// CSS Cascade 3 §8 / CSS Cascade 4 §6.3: the `all` shorthand resets
		// every longhand CSS property to the supplied CSS-wide keyword, with
		// three exclusions: `direction`, `unicode-bidi`, and custom properties
		// (--*). See expandAllShorthand for the Blink citations.
		expandAllShorthand(style, value)
	case "border-top-width", "border-right-width", "border-bottom-width", "border-left-width":
		// CSS Backgrounds 3 §5.1: the border-*-width longhands accept line-width
		// keywords (thin/medium/thick) as well as lengths. Resolve the keyword to
		// a pixel value at parse/cascade time, matching Blink's
		// css_longhand::Border{Top,Right,Bottom,Left}Width::ParseSingleValue ->
		// ConsumeBorderWidth behavior @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		if px, ok := borderWidthKeyword(value); ok {
			style.Set(property, px)
		} else {
			style.Set(property, value)
		}
	default:
		// Regular property
		style.Set(property, value)
	}
}

// expandAllShorthand implements the `all` CSS shorthand per CSS Cascade 3 §8
// and CSS Cascade 4 §6.3. The shorthand expands to every longhand CSS property
// except `direction`, `unicode-bidi`, and custom properties (--*). Accepted
// values are the CSS-wide keywords: initial, inherit, unset, revert,
// revert-layer.
//
// Each covered longhand is set to the keyword through expandShorthand, as a
// CSS-wide keyword on any shorthand is (setLonghandsToCSSWideKeyword), so a
// logical longhand also writes its storage key. The cascade's CSS-wide
// keyword passes then resolve the keyword per longhand: resolveCSSWideKeywords
// (initial, unset, revert against the UA + presentational-attribute snapshot,
// revert-layer against the layer's) and resolveInheritValues (inherit).
//
// Mirrors Blink, which expands `all` like any shorthand given a CSS-wide
// keyword (CSSPropertyParser::ParseCSSWideKeyword ->
// AddExpandedPropertyForValue, css_property_parser.cc:447-469,
// css_parsing_utils.cc:4347-4358) over the longhands css_properties.json5
// generates for it (:8800), every longhand but the affected_by_all: false
// direction (:1393) and unicode-bidi (:6686), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Custom properties are not
// longhands.
func expandAllShorthand(style *Style, value string) {
	keyword, ok := cssWideKeyword(value)
	if !ok {
		// Per spec, the `all` shorthand only accepts CSS-wide keywords; any
		// other value is invalid and the declaration is dropped (one to
		// substitute waits in expandShorthand). Mirrors Blink's
		// CSSPropertyParser::ParseSingleValue check.
		return
	}
	// Each longhand takes the keyword through expandShorthand, so a logical
	// longhand writes it under its storage key too, and the CSS-wide keyword
	// passes resolve it there (revert against that key's snapshot).
	for prop := range cssLonghandProperties {
		switch {
		case !allShorthandCovers(prop):
		case storageKey(prop) != prop:
			expandShorthand(style, prop, keyword)
		default:
			style.Set(prop, keyword)
		}
	}
}

// allShorthandCovers reports whether `all` sets prop: every longhand but
// direction and unicode-bidi, whose initial values come from the document
// language and bidi context, not CSS (CSS Cascade 4 §6.3). A logical
// longhand's internal storage key counts as the longhand, and border-radius,
// which holds the corners' value when it is one, as they do.
func allShorthandCovers(prop string) bool {
	prop = longhandOfStorageKey(prop)
	return (cssLonghandProperties[prop] || prop == "border-radius") && prop != "direction" && prop != "unicode-bidi"
}

// absentPropertyInitialValues is the initial value, as text, of properties
// that Style keeps at their initial value by not holding them, for a reader
// that needs the value itself: the underlying value of an animation
// (cssInterpolationEnvironment.underlyingValue). Each is
// ComputedStyleInitialValues' (InitialOpacity, InitialTransform, InitialScale,
// InitialBorderTopLeftRadius;
// core/css/css_properties.json5 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// and equals its getter's absent-property fallback. It lists the properties a
// reader has needed so far, not every property.
var absentPropertyInitialValues = map[string]string{
	"border-bottom-left-radius":  "0px",
	"border-bottom-right-radius": "0px",
	"border-bottom-width":        mediumBorderWidth,
	"border-left-width":          mediumBorderWidth,
	"border-right-width":         mediumBorderWidth,
	"border-top-left-radius":     "0px",
	"border-top-right-radius":    "0px",
	"border-top-width":           mediumBorderWidth,
	"flex-grow":                  "0",
	"flex-shrink":                "1",
	"margin-bottom":              "0px",
	"margin-left":                "0px",
	"margin-right":               "0px",
	"margin-top":                 "0px",
	"letter-spacing":             nonDefaultInitialValues["letter-spacing"],
	"opacity":                    "1",
	"order":                      "0",
	"outline-offset":             "0px",
	"outline-width":              mediumBorderWidth,
	"padding-bottom":             "0px",
	"padding-left":               "0px",
	"padding-right":              "0px",
	"padding-top":                "0px",
	"scale":                      "none",
	"transform":                  "none",
	"word-spacing":               nonDefaultInitialValues["word-spacing"],
}

// nonDefaultInitialValues maps CSS longhand properties whose `initial` /
// `unset` resolution must store the canonical initial value explicitly,
// rather than deleting the property and relying on the getter fallback.
//
// Two reasons a property needs an entry here:
//
//  1. The getter's absence-of-property fallback differs from the spec
//     initial (e.g. GetDisplay returns DisplayBlock when absent, but the
//     CSS Display §2 initial is `inline`).
//
//  2. The property is INHERITABLE. For inheritable properties, the
//     post-cascade ApplyInheritedProperties pass copies the parent's value
//     into any absent slot — which would clobber an `initial`-induced
//     deletion. Storing the explicit initial value makes the slot present,
//     so the inherit-when-absent pass leaves it alone. Mirrors Blink's
//     StyleResolver writing CSSInitialValue into the ComputedStyleBuilder
//     rather than leaving the property unset (Blink SHA
//     4883d11fef4a8713e32cd582ecef6dc5457c8c3f, style_cascade.cc).
//
// Properties NOT listed here are non-inheritable with spec-conformant
// getter fallbacks, so deletion is the correct resolution; every inherited
// property has an entry (TestInitialOnAnInheritedPropertyDoesNotInherit).
var nonDefaultInitialValues = map[string]string{
	// CSS Display §2: the initial value of `display` is `inline`. louis14's
	// GetDisplay returns DisplayBlock when the property is absent (a defensive
	// choice for elements with no UA rule), so `all: initial` must store
	// `inline` explicitly to override it.
	"display": "inline",
	// CSS Color 4 §3.2: initial value of `color` is `canvastext`
	// (historically black on most platforms). `color` IS inherited, so
	// without an explicit entry here ApplyInheritedProperties would re-fill
	// the deleted slot with the parent's color — breaking the contract
	// "`color: initial` resets to the initial value, NOT the inherited".
	// Required by text-decoration-subelements-003 where
	// `sup.unhide { color: initial; }` must render black against a
	// `color: transparent` parent.
	"color": "canvastext",
	// CSS Color Adjust 1 §3: initial value of `color-scheme` is `normal`.
	// `color-scheme` IS inherited (inheritableProperties), so an
	// explicit initial here prevents ApplyInheritedProperties from re-filling
	// the slot with the parent's scheme after `color-scheme: initial`.
	"color-scheme": "normal",
	// -webkit-text-fill-color is inherited and initially currentcolor
	// (core/css/css_properties.json5:7878-7882 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): without the entry
	// `initial` would leave the parent's fill in place of the element's
	// own color.
	"-webkit-text-fill-color": "currentcolor",
	// CSS Text 4 §7.1: initial value of `text-align` is `start`. `text-align`
	// IS inherited (inheritableProperties), so without an explicit
	// initial here ApplyInheritedProperties re-fills a deleted slot with the
	// parent's alignment — making `text-align: initial` wrongly inherit instead
	// of reset. Required by css-pseudo/marker-content marker-text-align-001,
	// where `li > div { text-align: initial }` must compute `start` even under
	// an `end`-aligned `li`.
	"text-align": "start",
	// CSS Ruby 1 §4.3: initial value of `ruby-align` is `space-around`
	// (css_properties.json5:7761 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
	// inherited, default_value "space-around"). It is inherited, so without
	// this entry `ruby-align: initial` and `all: initial` keep the parent's
	// value.
	"ruby-align": "space-around",
	// CSS Fonts 4 §2.5: initial value of `font-size` is `medium` (16px).
	// `font-size` IS inherited, so without this entry `font-size: initial`
	// re-inherits the parent's size. Mirrors FontBuilder::InitialSize =
	// FontSizeFunctions::InitialKeywordSize (core/css/resolver/font_builder.h
	// :119-122, core/css/font_size_functions.h:75 @
	// 5992657f556bcd9d207a4aca187488462f027cab). GetFontSize reads the keyword
	// as initialFontSize. Required by css-values/calc-rem-lang.
	"font-size": "medium",
	// Inherited (css_properties.json5:1411 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	"font-family": InitialFontFamily,
	// Inherited (css_properties.json5:1892 @ the same SHA).
	"-webkit-locale": "auto",
	// Inherited per Blink's css_properties.json5 `inherited: true` @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (cssProperties), so each
	// needs its explicit initial (reason 2). Values are the spec initials,
	// each equal to its getter's absent-property fallback. Required by
	// css-pseudo/marker-text-align-001 (text-align-last: initial).
	"caption-side":            "top",
	"fill":                    "black",
	"fill-opacity":            "1",
	"fill-rule":               "nonzero",
	"shape-rendering":         "auto",
	"stroke":                  "none",
	"stroke-dasharray":        "none",
	"stroke-dashoffset":       "0",
	"stroke-linecap":          "butt",
	"stroke-linejoin":         "miter",
	"stroke-miterlimit":       "4",
	"stroke-opacity":          "1",
	"stroke-width":            "1px",
	"text-anchor":             textAnchorKeywords[TextAnchorStart],
	"image-rendering":         "auto",
	"scrollbar-color":         "auto",
	"text-align-last":         "auto",
	"text-underline-offset":   "auto",
	"text-underline-position": "auto",
	"font-optical-sizing":     "auto",
	"font-size-adjust":        "none",
	"font-variant-caps":       "normal",
	"font-language-override":  "normal",
	"font-variation-settings": "normal",
	"hyphenate-character":     "auto",
	"hyphenate-limit-chars":   "auto",
	"text-autospace":          "no-autospace",
	"text-fit":                "none",
	"text-justify":            "auto",
	"text-spacing-trim":       "normal",
	"word-wrap":               "normal",
	// The inherited longhands of the font and list-style shorthands, which a
	// shorthand (a var() one included) sets to their initial value when its
	// value omits them; without an entry the inheritance pass would copy the
	// parent's value instead (css_properties.json5 initial values @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	"font-style":              "normal",
	"font-weight":             "normal",
	"font-stretch":            "normal",
	"font-variant-ligatures":  "normal",
	"font-variant-numeric":    "normal",
	"font-variant-east-asian": "normal",
	"font-variant-alternates": "normal",
	"font-variant-position":   "normal",
	"font-variant-emoji":      "normal",
	"font-kerning":            "auto",
	"font-feature-settings":   "normal",
	"line-height":             "normal",
	"list-style-image":        "none",
	"list-style-position":     "outside",
	"list-style-type":         "disc",
	// The other inherited properties (css_properties.json5 `inherited:
	// true`, each with its default_value or, for a typed one, the value
	// that parses to it @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so
	// that `initial` sets every inherited property as
	// StyleBuilder::ApplyProperty does with ApplyInitial
	// (core/css/resolver/style_builder.cc:104-130 @ the same SHA) and the
	// inheritance pass leaves it. Each is the value its getter falls back
	// to when the property is unset.
	"accent-color":                "auto",          // :2002
	"border-collapse":             "separate",      // :2491
	"border-spacing":              "0",             // :6897, :6909 (the two longhands)
	"caret-animation":             "auto",          // :3005
	"caret-color":                 "auto",          // :3016
	"caret-shape":                 "auto",          // :3033
	"color-interpolation-filters": "linearrgb",     // :3115
	"cursor":                      "auto",          // :3375
	"direction":                   "ltr",           // :1393
	"empty-cells":                 "show",          // :3484
	"font-synthesis-position":     "auto",          // CSS Fonts 4 §6.5; no Blink longhand
	"font-synthesis-small-caps":   "auto",          // :1748
	"font-synthesis-style":        "auto",          // :1730
	"font-synthesis-weight":       "auto",          // :1712
	"hyphens":                     "manual",        // :3996
	"image-orientation":           "from-image",    // :4038
	"letter-spacing":              "normal",        // :4181
	"line-break":                  "auto",          // :7433
	"orphans":                     "2",             // :4766
	"overflow-wrap":               "normal",        // :4870
	"quotes":                      "auto",          // :5324
	"ruby-overhang":               "auto",          // :7772
	"ruby-position":               "over",          // :7794
	"tab-size":                    "8",             // :6101
	"text-combine-upright":        "none",          // :6213
	"text-decoration-skip-ink":    "auto",          // :6268
	"text-decoration-skip-spaces": "none",          // :6285
	"text-emphasis-color":         "currentcolor",  // :7830
	"text-emphasis-position":      "auto",          // :7851
	"text-emphasis-style":         "none",          // :7865
	"text-indent":                 "0",             // :6340
	"text-orientation":            "mixed",         // :1918
	"text-shadow":                 "none",          // :6385
	"text-transform":              "none",          // :6453
	"visibility":                  "visible",       // :6815
	"white-space-collapse":        "collapse",      // :8029
	"text-wrap-mode":              "wrap",          // :8053
	"text-wrap-style":             "auto",          // :8067
	"widows":                      "2",             // :8081
	"word-break":                  "normal",        // :8136
	"word-spacing":                "normal",        // :8150
	"writing-mode":                "horizontal-tb", // :1944
	"-webkit-text-security":       "none",          // :8140 @ feb46ee808abee961e9321277b70b55697d3f8ad
}

// applyDeclarationWithVisitedFilter expands `property: value` into `style`,
// but if `visitedOnly` is true (the rule's selector contains `:visited`),
// only the visitedAllowedProperties subset of resulting longhands is kept
// (CSS Selectors 4 §17.2). applyRules has dropped the declarations that set
// none of them (setsVisitedAllowed); this drops the others of a shorthand
// like `border`, or of `all`.
//
// Implementation: when visitedOnly is true, expand into a fresh temp style,
// then copy only the visited-allowed longhands to the destination.
//
// For revert tracking, the temp style needs the same revert-snapshot machinery
// as the real style — but since `all: revert` from a :visited rule only
// affects visited-allowed properties, we copy only those over. The revert
// sentinel survives in the destination and is resolved by the post-cascade
// resolveCSSWideKeywords pass against the snapshot already captured for the
// destination style.
func applyDeclarationWithVisitedFilter(style *Style, property, value string, visitedOnly bool) {
	if !visitedOnly {
		expandShorthand(style, property, value)
		return
	}
	tmp := &Style{Properties: make(map[string]string)}
	expandShorthand(tmp, property, value)
	for k, v := range tmp.Properties {
		if visitedAllowed(k) {
			style.Set(k, v)
		}
	}
}

// setsVisitedAllowed reports whether a declaration of property sets a
// longhand that is visitedAllowed. A `:visited` rule's others are not in the
// cascade at all, as with the CSSProperty::kVisited filter of AddLinkFilter
// (core/css/resolver/cascade_expansion.cc:40-53 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func setsVisitedAllowed(property string) bool {
	if property == "all" || visitedAllowed(property) {
		return true
	}
	for _, lh := range shorthandLonghands[property] {
		if visitedAllowed(lh) {
			return true
		}
	}
	return false
}

// longhandOfStorageKey is the longhand whose storageKey is key.
func longhandOfStorageKey(key string) string {
	if longhand, logical := logicalLonghandStorageKeys[key]; logical {
		return longhand
	}
	return key
}

// visitedAllowed reports whether the longhand property, by its name or its
// storage key, is in visitedAllowedProperties.
func visitedAllowed(property string) bool {
	return visitedAllowedProperties[longhandOfStorageKey(property)]
}

// visitedAllowedProperties is the CSS Selectors 4 §17.2 subset of properties
// whose declared value from a `:visited`-matched rule may affect the rendered
// visited link. Mirrors Blink's StyleResolverState `IsVisitedDependentProperty`
// at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Declarations outside this
// set (including non-color longhands reset by `all`) are dropped from
// `:visited` rules to preserve user-browsing-history privacy.
var visitedAllowedProperties = map[string]bool{
	"color":               true,
	"background-color":    true,
	"border-top-color":    true,
	"border-right-color":  true,
	"border-bottom-color": true,
	"border-left-color":   true,
	"outline-color":       true,
	"column-rule-color":   true,
	// Each logical one has a visited property of its own
	// (core/css/css_properties.json5:10338-10369 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	"border-block-start-color":  true,
	"border-block-end-color":    true,
	"border-inline-start-color": true,
	"border-inline-end-color":   true,
	"text-decoration-color":     true,
	"text-emphasis-color":       true,
	"caret-color":               true,
	// -internal-visited-text-fill-color is its visited_property_for
	// (core/css/css_properties.json5:10468-10469 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	"-webkit-text-fill-color": true,
	"fill":                    true,
	"stroke":                  true,
}

// selectorMatchesVisited reports whether any part of the given selector
// contains the `:visited` pseudo-class — i.e. whether the rule's declarations
// must be filtered to the visited-allowed subset before being applied.
func selectorMatchesVisited(sel Selector) bool {
	for _, part := range sel.Parts {
		for _, pc := range part.PseudoClasses {
			if pc == "visited" {
				return true
			}
		}
	}
	return false
}

// allShorthandRevertSnapshot captures the cascade origin baseline against
// which `all: revert` and `all: revert-layer` resolve. ComputeStyle calls
// snapshotForAllRevert after the UA + presentational-attribute pass (i.e.
// after every value the spec considers "below the author origin") to record
// the pre-author state. resolveAllRevertValues then replays each "revert"
// sentinel against that snapshot.
type allShorthandRevertSnapshot map[string]string

func snapshotForAllRevert(s *Style) allShorthandRevertSnapshot {
	snap := make(allShorthandRevertSnapshot, len(s.Properties))
	for k, v := range s.Properties {
		snap[k] = v
	}
	copyBorderRadiusToCorners(snap) // Each corner reverts on its own.
	return snap
}

// initialValueText returns the initial value of prop, as text, when
// nonDefaultInitialValues or absentPropertyInitialValues has it.
func initialValueText(prop string) (string, bool) {
	if initial, ok := nonDefaultInitialValues[prop]; ok {
		return initial, true
	}
	initial, ok := absentPropertyInitialValues[prop]
	return initial, ok
}

// applyInitialOrUnset applies `initial` or `unset` (kw) to a non-custom
// property: `unset` on an inherited property becomes `inherit`, for the
// inheritance pass to resolve; otherwise the property takes its initial
// value, stored when it has an entry in nonDefaultInitialValues (every
// inherited property, and those whose getter's fallback differs from it)
// and dropped otherwise (CSS Cascade 4 §7.3).
func applyInitialOrUnset(s *Style, prop, kw string) {
	if kw == "unset" && inheritableProperties[prop] {
		s.Set(prop, "inherit")
	} else if init, ok := nonDefaultInitialValues[prop]; ok {
		s.Set(prop, init)
	} else {
		delete(s.Properties, prop)
	}
}

// resolveCSSWideKeywords handles the longhand-level CSS-wide keywords that
// expandShorthand stores verbatim — `initial`, `unset`, `revert`, and
// `revert-layer`. `inherit` is resolved separately in resolveInheritValues
// since it needs the parent style.
//
// Per CSS Cascade 4 §6.1:
//   - `initial`: replace with the spec initial value. For louis14, the getter
//     fallback returns the initial value for most properties, so delete the
//     entry; for properties listed in nonDefaultInitialValues, store the
//     canonical initial explicitly.
//   - `unset`: behaves as `inherit` for inheritable properties, `initial`
//     otherwise. We rewrite to `inherit` and let resolveInheritValues finish
//     the work, mirroring Blink's CSSUnsetValue handling that defers to
//     either inherit or initial based on the property metadata.
//   - `revert`: roll back to the prior cascade origin (UA + presentational
//     attributes — every value below the author origin), which layers has
//     (revertLayerResolver.originValue).
//   - `revert-layer`: the cascade has rolled back every other one
//     (revertLayerResolver.substitute). What is left is a presentational
//     attribute's, which has nothing below it.
//
// Mirrors Blink's CSSRevertValue / CSSRevertLayerValue handling at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func resolveCSSWideKeywords(s *Style, layers *revertLayerResolver) {
	resolveCSSWideKeywordsOf(s, s.Properties, layers)
}

// resolveCSSWideKeywordsOf is resolveCSSWideKeywords for the keys of
// properties.
func resolveCSSWideKeywordsOf[V any](s *Style, properties map[string]V, layers *revertLayerResolver) {
	for prop := range properties {
		val, ok := s.Properties[prop]
		if !ok || isCustomProperty(prop) {
			continue // styleCascade.applyCustomProperties has computed them
		}
		keyword, _ := cssWideKeyword(val)
		// A logical longhand's initial / unset applies to the physical
		// longhand it maps onto (resolveDirectionAwareProperties).
		if logicalLonghandStorageKeys[prop] != "" && (keyword == "initial" || keyword == "unset") {
			continue
		}
		switch keyword {
		case "initial", "unset":
			applyInitialOrUnset(s, prop, keyword)
		case "revert":
			value, set := layers.originValue(prop)
			s.setReverted(prop, value, set)
		case "revert-layer":
			s.setReverted(prop, "", false) // a presentation attribute's
		}
	}
}

// setReverted gives the property stored under key the value it is rolled back
// to, or leaves it as if not declared when set is false. A logical longhand
// is then `unset`, which its physical one must take
// (resolveDirectionAwareProperties).
func (s *Style) setReverted(key, value string, set bool) {
	switch {
	case set:
		s.Set(key, value)
	case logicalLonghandStorageKeys[key] != "":
		s.Properties[key] = "unset"
	default:
		delete(s.Properties, key)
	}
}

// revertLayerProperty rolls prop back to its value in layerSnap, the start of
// a layer, or to that in originSnap when it was not declared there.
func revertLayerProperty(s *Style, prop string, originSnap, layerSnap allShorthandRevertSnapshot) {
	value, set := layerSnap[prop]
	if !set {
		value, set = originSnap[prop]
	}
	s.setReverted(prop, value, set)
}

// expandOutlineShorthand parses the outline shorthand into outline-width, outline-style, outline-color.
// Format: "3px solid blue" — order of components is not significant.
// CSS-wide keywords are handled by expandShorthand before this runs.
func expandOutlineShorthand(style *Style, value string) {
	width, outlineStyle, color, ok := lineShorthandComponents(value,
		// CSS UI 4 §4: `auto` is a valid outline-style, painted as Blink's
		// focus ring (drawFocusRing in pkg/render), and `hidden` is not.
		func(part string) bool { return part == "auto" || part != "hidden" && isLineStyleKeyword(part) })
	if !ok {
		return
	}
	style.Set("outline-width", cmp.Or(width, mediumBorderWidth))
	style.Set("outline-style", cmp.Or(outlineStyle, "none"))
	style.Set("outline-color", cmp.Or(color, "auto")) // CSS UI 4 §4.4 initial value
}

// lineShorthandComponents returns the width, style and colour of value, that of
// a border or outline shorthand, "" for one left out and for a colour that
// louis14 cannot compute; ok is false when a part is none of them or it gives one
// twice. isStyle is given a part in lower case.
// Mirrors ConsumeBorderShorthand (core/css/properties/css_parsing_utils.cc:
// 2778-2823 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func lineShorthandComponents(value string, isStyle func(string) bool) (width, lineStyle, color string, ok bool) {
	for _, part := range splitShorthandParts(value) {
		component, text := &color, part
		if keyword := asciiToLower(part); isStyle(keyword) {
			component, text = &lineStyle, keyword
		} else if bw, ok := borderWidthKeyword(keyword); ok {
			component, text = &width, bw
		} else if _, isLength := ParseLength(keyword); (isLength || startsMathFunction(keyword)) && isValidLonghandValue("border-top-width", keyword) {
			component, text = &width, keyword
		} else if !isDeferredOrCSSWideValue(part) && !isColorSyntax(part) {
			return "", "", "", false
		}
		if *component != "" {
			return "", "", "", false
		}
		*component = text
	}
	if !isDeferredOrCSSWideValue(color) && !isComputableColor(color) {
		color = ""
	}

	return width, lineStyle, color, true
}

// tokenizeShorthand splits a CSS shorthand value into top-level tokens while
// preserving balanced parens — so `var(--w)`, `calc(1em + 2px)`, and
// `rgba(0, 0, 0, 0.5)` each survive as a single token instead of being split
// at internal whitespace.
func tokenizeShorthand(value string) []string {
	var out []string
	var cur strings.Builder
	depth := 0
	for _, r := range value {
		switch r {
		case '(':
			depth++
			cur.WriteRune(r)
		case ')':
			if depth > 0 {
				depth--
			}
			cur.WriteRune(r)
		case ' ', '\t', '\n', '\r':
			if depth == 0 {
				if cur.Len() > 0 {
					out = append(out, cur.String())
					cur.Reset()
				}
			} else {
				cur.WriteRune(r)
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// expandColumnRuleShorthand parses the column-rule shorthand into column-rule-width, column-rule-style, column-rule-color.
// Format: "4px solid green" — order: width style color (order not significant per spec).
func expandColumnRuleShorthand(style *Style, value string) {
	// Reset column-rule sub-properties to initial values
	style.Set("column-rule-width", "medium")
	style.Set("column-rule-style", "none")
	style.Set("column-rule-color", "currentcolor")

	parts := strings.Fields(value)
	for _, part := range parts {
		if keyword := asciiToLower(part); isLineStyleKeyword(keyword) {
			style.Set("column-rule-style", keyword)
		} else if bw, ok := borderWidthKeyword(part); ok {
			style.Set("column-rule-width", bw)
		} else if _, ok := ParseLength(part); ok {
			style.Set("column-rule-width", part)
		} else if part != "" {
			// Try as color
			if _, ok2 := ParseColor(part); ok2 {
				style.Set("column-rule-color", part)
			}
		}
	}
}

// expandTextDecorationShorthand expands the `text-decoration` shorthand into
// its four longhands: text-decoration-line, text-decoration-style,
// text-decoration-color, text-decoration-thickness.
//
// Per CSS Text Decor 4 §2.6
// (https://drafts.csswg.org/css-text-decor-4/#text-decoration-property), each
// omitted component is reset to its initial value:
//   - line      → none
//   - style     → solid
//   - color     → currentcolor
//   - thickness → auto
//
// Mirrors Blink's `ConsumeShorthandGreedily` logic for the text-decoration
// shorthand at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func expandTextDecorationShorthand(style *Style, value string) {
	// Initial values (reset before parsing).
	style.Set("text-decoration-line", "none")
	style.Set("text-decoration-style", "solid")
	style.Set("text-decoration-color", "currentcolor")
	style.Set("text-decoration-thickness", "auto")

	v := strings.TrimSpace(value)
	if v == "" {
		return
	}

	// Tokenize, but keep functional notations like rgb(...) / hsl(...) as
	// single tokens. Walk paren depth.
	var tokens []string
	depth := 0
	start := 0
	for i := 0; i < len(v); i++ {
		ch := v[i]
		switch ch {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ' ', '\t', '\n':
			if depth == 0 {
				if i > start {
					tokens = append(tokens, v[start:i])
				}
				start = i + 1
			}
		}
	}
	if start < len(v) {
		tokens = append(tokens, v[start:])
	}

	// Collect line keywords (may be multiple: underline overline line-through blink).
	// Single style keyword. Single color. Single thickness (auto|from-font|<length-percentage>).
	var lineTokens []string
	styleSet := false
	colorSet := false
	thicknessSet := false
	for _, tok := range tokens {
		lower := strings.ToLower(tok)
		switch lower {
		case "none":
			// `none` is only a valid line keyword (and only standalone). Keep
			// the initial "none" — no other line tokens allowed.
			lineTokens = append(lineTokens, "none")
			continue
		case "underline", "overline", "line-through", "blink":
			lineTokens = append(lineTokens, lower)
			continue
		case "solid", "double", "dotted", "dashed", "wavy":
			if !styleSet {
				style.Set("text-decoration-style", lower)
				styleSet = true
			}
			continue
		case "auto", "from-font":
			if !thicknessSet {
				style.Set("text-decoration-thickness", lower)
				thicknessSet = true
			}
			continue
		}
		// Numeric / percentage / calc → thickness.
		if !thicknessSet {
			if _, ok := ParseLength(tok); ok {
				style.Set("text-decoration-thickness", tok)
				thicknessSet = true
				continue
			}
			if strings.HasSuffix(tok, "%") {
				if _, ok := ParsePercentage(tok); ok {
					style.Set("text-decoration-thickness", tok)
					thicknessSet = true
					continue
				}
			}
		}
		// Color (named, hex, functional).
		if !colorSet {
			if _, ok := ParseColor(tok); ok {
				style.Set("text-decoration-color", tok)
				colorSet = true
				continue
			}
		}
	}

	if len(lineTokens) > 0 {
		style.Set("text-decoration-line", strings.Join(lineTokens, " "))
	}
}

// expandFontSynthesisShorthand expands the `font-synthesis` shorthand into
// its four longhands: font-synthesis-weight, font-synthesis-style,
// font-synthesis-small-caps, font-synthesis-position.
//
// Per CSS Fonts 4 §6.5
// (https://drafts.csswg.org/css-fonts-4/#font-synthesis), the grammar is:
//
//	none | [ weight || style || small-caps || position ]
//
// Each keyword present in the value sets the corresponding longhand to
// `auto`; each omitted keyword (and every longhand when the value is `none`)
// is set to `none`. The four longhands' initial value is `auto`, but a value
// like `font-synthesis: weight` must explicitly *reset* the others to `none`.
// Mirrors Blink's font_synthesis.cc::ParseShorthand at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func expandFontSynthesisShorthand(style *Style, value string) {
	v := strings.TrimSpace(strings.ToLower(value))
	// `none` → all four longhands set to `none`.
	// Any other value: walk the token list; explicitly listed keywords
	// become `auto`, the rest stay `none`.
	style.Set("font-synthesis-weight", "none")
	style.Set("font-synthesis-style", "none")
	style.Set("font-synthesis-small-caps", "none")
	style.Set("font-synthesis-position", "none")
	if v == "" || v == "none" {
		return
	}
	for _, tok := range strings.Fields(v) {
		switch tok {
		case "weight":
			style.Set("font-synthesis-weight", "auto")
		case "style":
			style.Set("font-synthesis-style", "auto")
		case "small-caps":
			style.Set("font-synthesis-small-caps", "auto")
		case "position":
			style.Set("font-synthesis-position", "auto")
		}
	}
}

// splitBorderImageSlashes splits a border-image value string on "/" characters
// that are not inside parentheses, returning up to 3 parts.
func splitBorderImageSlashes(v string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(v); i++ {
		ch := v[i]
		if ch == '(' {
			depth++
		} else if ch == ')' {
			if depth > 0 {
				depth--
			}
		} else if ch == '/' && depth == 0 {
			parts = append(parts, v[start:i])
			start = i + 1
		}
	}
	parts = append(parts, v[start:])
	return parts
}

// findBorderImageSourceEnd returns the index in s at which the source image
// value ends. The source is either a url(...) or a *gradient(...) function.
// Returns len(s) if the whole string is the source.
func findBorderImageSourceEnd(s string) int {
	s = strings.TrimSpace(s)
	offset := len(s) - len(strings.TrimLeft(s, " \t")) // leading spaces already trimmed by caller
	_ = offset
	// Walk paren-depth to find end of leading function token
	i := 0
	depth := 0
	for i < len(s) {
		if s[i] == '(' {
			depth++
			i++
		} else if s[i] == ')' {
			depth--
			i++
			if depth == 0 {
				// End of the function; skip trailing spaces
				return i
			}
		} else if s[i] == ' ' && depth == 0 {
			// Space outside any parens — source ends here
			return i
		} else {
			i++
		}
	}
	return i
}

// GetColumnRuleWidth returns the column-rule-width in pixels. Lengths in
// font-relative units (em/rem/ex/ch) resolve against this style's own
// computed font-size, matching how GetBorderWidth and GetColumnGapMulticolWithBase
// handle the same units.
func (s *Style) GetColumnRuleWidth() float64 {
	if v, ok := s.Get("column-rule-width"); ok {
		v = strings.TrimSpace(v)
		switch v {
		case "thin":
			return 1
		case "medium":
			return initialBorderWidth
		case "thick":
			return 5
		}
		if px, ok2 := s.GetLengthForVal(v); ok2 {
			return px
		}
	}
	return 0
}

// GetColumnRuleStyle returns the column-rule-style (none, solid, dashed, dotted, etc.)
func (s *Style) GetColumnRuleStyle() string {
	if v, ok := s.Get("column-rule-style"); ok {
		return strings.TrimSpace(v)
	}
	return "none"
}

// HasColumnRule returns true when column-rule-style is set to a visible value.
// Mirrors Blink's ComputedStyle::HasColumnRule().
func (s *Style) HasColumnRule() bool {
	rs := s.GetColumnRuleStyle()
	return rs != "" && rs != "none"
}

// GetColumnRuleColor returns the used column-rule-color (initial currentcolor).
func (s *Style) GetColumnRuleColor() Color {
	return s.VisitedDependentColor("column-rule-color")
}

// GetOutlineStyle returns the outline-style value (default: "none")
func (s *Style) GetOutlineStyle() string {
	if val, ok := s.Get("outline-style"); ok {
		return val
	}
	return "none"
}

// GetOutlineWidth returns the used outline width in pixels.
// Returns 0 when outline-style is "none" or outline-width is not set.
func (s *Style) GetOutlineWidth() float64 {
	outlineStyle := s.GetOutlineStyle()
	if outlineStyle == "none" || outlineStyle == "" {
		return 0
	}
	// CSS UI 4 §4.2: when outline-style is auto, the specified outline-width
	// is ignored — the UA paints its focus-ring width. Mirrors Blink's
	// FocusRingStrokeWidth constant kWidth=3.0f (outline_painter.cc:39 @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	if outlineStyle == "auto" {
		return 3
	}
	if val, ok := s.Get("outline-width"); ok {
		switch strings.ToLower(val) {
		case "thin":
			return 1
		case "medium":
			return initialBorderWidth
		case "thick":
			return 5
		}
		if px, ok2 := s.GetLengthForVal(val); ok2 {
			return ClampLineWidth(px)
		}
	}
	return initialBorderWidth
}

// ClampLineWidth rounds a line width to its computed whole-pixel value:
// widths strictly between 0 and 1 round up to 1 so thin lines stay visible,
// all others round down, within LayoutUnit's integer range. The length is
// narrowed to a float first, so 28.999999999999996 is 29. Mirrors Blink's
// StyleBuilderConverter::ConvertBorderWidth (ComputeLength<float>) →
// ClampLineWidth (style_builder_converter.cc:1965-1998 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1964-1997 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which border, outline and
// column-rule widths reach.
func ClampLineWidth(w float64) float64 {
	w = float64(float32(w))
	if w <= 0 {
		return 0
	}
	if w < 1 {
		return 1
	}
	return min(math.Floor(w), layoutunit.IntMax)
}

// GetOutlineColor returns the outline color as RGBA components.
// Per CSS UI 4 §4.4 the initial value is `auto`: when painting the `auto`
// (focus-ring) outline style it resolves to the element's accent-color if
// one is set, otherwise — and for non-auto outline styles — to currentcolor
// (the element's computed color). The accent-color rule
// has no Blink analog at a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where
// outline-color has no auto keyword and resolves to currentColor; Blink's
// focus ring takes the UA stylesheet's -webkit-focus-ring-color instead
// (focusRingColor). The contract here is CSS UI 4 §4.4 plus WPT
// css-ui/outline-color-002..004.
func (s *Style) GetOutlineColor() (r, g, b uint8, a float64) {
	colorStr := "auto"
	if val, ok := s.Get("outline-color"); ok {
		colorStr = val
	}
	if strings.EqualFold(colorStr, "auto") {
		if s.GetOutlineStyle() == "auto" {
			if ac, ok := s.Get("accent-color"); ok && !strings.EqualFold(strings.TrimSpace(ac), "auto") {
				if c, ok2 := s.ResolvedColor(ac); ok2 {
					return c.R, c.G, c.B, c.A
				}
			}
		}
		colorStr = "currentcolor"
	}
	// currentcolor, and any color function referencing it (color-mix() etc.),
	// resolve against the element's color at use time, as
	// VisitedDependentColor(GetCSSPropertyOutlineColor()) does for the outline
	// painter (core/paint/outline_painter.cc:454 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	c, ok := s.ResolvedColor(colorStr)
	if !ok {
		c = s.GetColor()
	}
	return c.R, c.G, c.B, c.A
}

// GetOutlineOffset returns the outline-offset in pixels (default: 0).
func (s *Style) GetOutlineOffset() float64 {
	if val, ok := s.Get("outline-offset"); ok {
		if px, ok2 := s.GetLengthForVal(val); ok2 {
			return px
		}
	}
	return 0
}

// expandBorderRadiusProperty expands border-radius shorthand into per-corner properties.
// CSS spec: border-radius: TL TR BR BL (1-4 values, same pattern as margin/padding)
// Single value: all corners. Two values: TL+BR, TR+BL. Three: TL, TR+BL, BR. Four: TL TR BR BL.
// Note: the "/" syntax for elliptical radii is not supported.
func expandBorderRadiusProperty(style *Style, value string) {
	// Handle elliptical radii (slash syntax): "10px 20px / 5px 15px"
	// First set = horizontal radii (Rx), second set = vertical radii (Ry).
	// splitOnSlashOutsideParens / splitShorthandParts respect parentheses so
	// `calc(...)` tokens with embedded spaces and `/` are preserved.
	var hParts, vParts []string
	if hHalf, vHalf, hasSlash := splitOnSlashOutsideParens(value); hasSlash {
		hParts = splitShorthandParts(strings.TrimSpace(hHalf))
		vParts = splitShorthandParts(strings.TrimSpace(vHalf))
	} else {
		hParts = splitShorthandParts(value)
		vParts = nil // no vertical set = same as horizontal
	}

	// One invalid value makes the whole declaration invalid.
	if _, wide := cssWideKeyword(value); !wide {
		for _, part := range slices.Concat(hParts, vParts) {
			if !isValidLonghandValue("border-radius", part) {
				return
			}
		}
	}

	// Expand 1-4 values to exactly 4 per CSS spec (TL, TR, BR, BL pattern).
	hExpanded := expandFourValues(hParts)
	var vExpanded [4]string
	if vParts != nil {
		vExpanded = expandFourValues(vParts)
	}

	if hExpanded == [4]string{} || vParts != nil && vExpanded == [4]string{} {
		return // no valid values
	}

	if vParts == nil && len(hParts) == 1 {
		// Single value, no slash — store as shorthand for backward compat
		style.Set("border-radius", hParts[0])
		// Corners are read before the whole value, so the earlier ones go.
		for _, corner := range borderRadiusLonghands {
			delete(style.Properties, corner)
		}
		return
	}

	// Store per-corner as "Rx Ry" two-value or just "Rx" single-value
	for i, prop := range borderRadiusLonghands {
		if vParts != nil {
			style.Set(prop, hExpanded[i]+" "+vExpanded[i])
		} else {
			style.Set(prop, hExpanded[i])
		}
	}
}

// expandFourValues expands 1-4 CSS values to exactly 4 using the standard
// TL TR BR BL pattern (same as margin/padding).
func expandFourValues[T any](parts []T) [4]T {
	switch len(parts) {
	case 1:
		return [4]T{parts[0], parts[0], parts[0], parts[0]}
	case 2:
		return [4]T{parts[0], parts[1], parts[0], parts[1]}
	case 3:
		return [4]T{parts[0], parts[1], parts[2], parts[1]}
	case 4:
		return [4]T{parts[0], parts[1], parts[2], parts[3]}
	}
	return [4]T{}
}

// splitOnSlashOutsideParens splits a CSS shorthand at the first `/` that is
// not inside parentheses. Used by border-radius (and other shorthands where
// `/` separates two value sets) so that `calc(... / ...)` is not mis-split.
// Returns (left, right, true) when a top-level slash is found; otherwise
// returns ("", "", false).
func splitOnSlashOutsideParens(value string) (string, string, bool) {
	depth := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		case '/':
			if depth == 0 {
				return value[:i], value[i+1:], true
			}
		}
	}
	return "", "", false
}

// splitShorthandParts splits a CSS shorthand value by whitespace, respecting parentheses.
// Unlike strings.Fields, correctly handles values like "calc(10px + 1%) 0 0 0".
func splitShorthandParts(value string) []string {
	var parts []string
	depth := 0
	start := -1
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch == '(' {
			depth++
			if start == -1 {
				start = i
			}
		} else if ch == ')' {
			depth--
			if start == -1 {
				start = i
			}
		} else if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			if depth == 0 && start != -1 {
				parts = append(parts, value[start:i])
				start = -1
			}
		} else {
			if start == -1 {
				start = i
			}
		}
	}
	if start != -1 {
		parts = append(parts, value[start:])
	}
	return parts
}

// expandSides sets the longhand prefix+side+suffix of each physical side from
// the 1-4 values of a box shorthand: "10px" (all), "10px 20px" (vertical
// horizontal), "10px 20px 30px" (top horizontal bottom) or
// "10px 20px 30px 40px" (top right bottom left).
func expandSides(style *Style, prefix, value, suffix string) {
	parts := splitShorthandParts(value)
	if len(parts) == 0 || len(parts) > len(physicalSides) {
		return
	}
	for i, part := range parts {
		if !strings.Contains(part, "(") {
			continue
		}
		if !isValidLonghandValue(prefix+physicalSides[0]+suffix, part) {
			return
		}
		if startsMathFunction(part) {
			parts[i] = asciiToLower(part) // the only case IsMathFunction knows
		}
	}
	for i, part := range expandFourValues(parts) {
		style.Set(prefix+physicalSides[i]+suffix, part)
	}
}

// borderWidthKeyword resolves thin/medium/thick to pixel values.
func borderWidthKeyword(val string) (string, bool) {
	switch strings.ToLower(val) {
	case "thin":
		return "1px", true
	case "medium":
		return mediumBorderWidth, true
	case "thick":
		return "5px", true
	}
	return "", false
}

// expandBorderSides expands the value of border, border-<side> or a
// flow-relative one of them ("1px solid black") for each of sides, the
// prefixes of the longhands to set ("border-top", "_border-inline-start").
// What the value leaves out gets its initial value; one that
// lineShorthandComponents does not take sets nothing.
// IMPORTANT: Store ONLY longhands (border-top-width, etc.), NOT intermediate
// shorthand keys (border-width, border-style, border-color). Storing shorthands
// causes them to be re-expanded by the cascade when iterating rule.Declarations,
// which may overwrite longhands set by later declarations in the same rule
// (e.g. border-width: 40px 20px 60px 30px appearing after border: 0px solid).
func expandBorderSides(style *Style, value string, sides ...string) {
	width, lineStyle, color, ok := lineShorthandComponents(value, isLineStyleKeyword)
	if !ok {
		return
	}
	width = cmp.Or(width, mediumBorderWidth)
	lineStyle = cmp.Or(lineStyle, "none")
	color = cmp.Or(color, "currentcolor")
	for _, side := range sides {
		style.Set(side+"-width", width)
		style.Set(side+"-style", lineStyle)
		style.Set(side+"-color", color)
	}
}

// expandFlexProperty expands the flex shorthand:
// none | [ <flex-grow> <flex-shrink>? || <flex-basis> ]. CSS-wide keywords are
// handled by expandShorthand before this runs. Mirrors Flex::ParseShorthand
// (core/css/properties/shorthands/shorthands_custom.cc:2949-3035 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :3069-3155 @
// feb46ee808abee961e9321277b70b55697d3f8ad), with which an omitted grow or
// shrink is 1 and an omitted basis 0%, which is content where the container's
// main size is indefinite.
func expandFlexProperty(style *Style, value string) {
	var grow, shrink, basis string
	parts := splitShorthandParts(value)
	if len(parts) == 1 && strings.EqualFold(parts[0], "none") {
		grow, shrink, basis = "0", "0", "auto"
		parts = nil
	} else if len(parts) == 0 {
		return
	}
	for _, part := range parts {
		switch number := isFlexNumber(part); {
		case number && grow == "":
			grow = part
		case number && shrink == "":
			shrink = part
		case basis == "" && isValidLonghandValue("flex-basis", part): // of the numbers, only a literal zero
			basis = part
			if grow != "" && shrink == "" {
				// The basis does not come between the two.
				shrink = "1"
			}
		default:
			return
		}
	}
	style.Set("flex-grow", cmp.Or(grow, "1"))
	style.Set("flex-shrink", cmp.Or(shrink, "1"))
	style.Set("flex-basis", cmp.Or(basis, "0%"))
}

// isFlexNumber returns true if the value is a unitless number (for flex-grow/flex-shrink),
// a math function of that type included.
func isFlexNumber(val string) bool {
	number, ok := parseNumberValue(val, ValueRangeNonNegative, (*CSSMathFunctionValue).IsNumber, initialConversionData)
	return ok && number >= 0
}

// parseNumberValue parses a <number> or a math function that accept takes,
// which is clamped to valueRange; ctx resolves the relative lengths in one
// (CSSPrimitiveValue::ComputeNumber, core/css/css_primitive_value.cc:377-384 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func parseNumberValue(val string, valueRange CSSPrimitiveValueRange, accept func(*CSSMathFunctionValue) bool, ctx func() calcContext) (float64, bool) {
	if f, err := strconv.ParseFloat(val, 64); err == nil {
		return f, true
	}
	if IsMathFunction(val) {
		stream := NewCSSParserTokenStream(val)
		if v := consumeMathFunction(stream, valueRange, true, accept); v != nil && stream.AtEnd() {
			return v.ComputeNumber(ctx())
		}
	}
	return 0, false
}

// expandFlexFlowProperty expands flex-flow shorthand into flex-direction and flex-wrap.
// Per CSS Flexbox spec, shorthand resets all sub-properties to initial values first.
func expandFlexFlowProperty(style *Style, value string) {
	// Reset both sub-properties to their initial values first
	style.Set("flex-direction", "row")
	style.Set("flex-wrap", "nowrap")

	parts := strings.Fields(value)
	for _, part := range parts {
		switch part {
		case "row", "row-reverse", "column", "column-reverse":
			style.Set("flex-direction", part)
		case "nowrap", "wrap", "wrap-reverse":
			style.Set("flex-wrap", part)
		}
	}
}

// cssWideKeyword returns value lowercased when it is one of the CSS-wide
// keywords (CSS Cascade 4 §7.3 / Cascade 5: initial, inherit, unset, revert,
// revert-layer). It trims CSS whitespace only and matches ASCII
// case-insensitively, as identifiers are (CSS Syntax 3 §4.3; Blink's
// css_parsing_utils::IsCSSWideKeyword @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): Unicode folding would take
// "İnitial" (U+0130) for `initial`.
func cssWideKeyword(value string) (string, bool) {
	kw := asciiToLower(strings.Trim(value, cssWhitespace))
	if slices.Contains(cssWideKeywords[:], kw) {
		return kw, true
	}
	return "", false
}

// isRevertLayer reports whether value is the CSS-wide keyword `revert-layer`.
func isRevertLayer(value string) bool {
	return len(value) >= len("revert-layer") && strings.EqualFold(strings.Trim(value, cssWhitespace), "revert-layer")
}

// cssWideKeywords are the CSS-wide keywords, lowercased.
var cssWideKeywords = [...]string{"inherit", "initial", "unset", "revert", "revert-layer"}

// setLonghandsToCSSWideKeyword sets every longhand to value when value is a
// CSS-wide keyword (initial, inherit, unset, revert, revert-layer), the only
// values a shorthand passes to all its longhands unchanged; the post-cascade
// resolveInheritValues / resolveCSSWideKeywords passes then resolve them.
// Each longhand goes through expandShorthand so a logical longhand lands on
// its writing-mode marker like a direct declaration would. Reports whether
// it did. Mirrors Blink's CSSPropertyParser::ParseValueStart, which consumes
// a CSS-wide keyword for every longhand of shorthandForProperty before any
// per-shorthand grammar runs (core/css/parser/css_property_parser.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func setLonghandsToCSSWideKeyword(style *Style, value string, longhands []string) bool {
	kw, ok := cssWideKeyword(value)
	if !ok {
		return false
	}
	for _, lh := range longhands {
		expandShorthand(style, lh, kw)
	}
	return true
}

// fontResetOnlyLonghands are the longhands of font, the font-variant ones
// aside, that no value of it can give a value.
var fontResetOnlyLonghands = slices.DeleteFunc(slices.Clone(shorthandLonghands["font"]), func(lh string) bool {
	return slices.Contains(fontSerialized, lh) || slices.Contains(shorthandLonghands["font-variant"], lh)
})

// expandFontProperty expands the font shorthand.
// Format: [style || variant || weight || stretch]? size[/line-height]
// family[, family...]
//
// It reads the value as CSS Syntax tokens, as ConsumeFont does
// (core/css/properties/shorthands/shorthands_custom.cc:3094 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3214 @
// feb46ee808abee961e9321277b70b55697d3f8ad); a longhand is set to the text of
// its component values as written.
func expandFontProperty(style *Style, value string) {
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	// font resets the longhands its value cannot set, and every font-variant
	// longhand, of which the value can set font-variant-caps alone, to
	// small-caps (ConsumeFont, core/css/properties/shorthands/
	// shorthands_custom.cc:3163-3229 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3283-3349 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). The others are set to the
	// initial keyword, which the cascade computes and CSSOM serialization
	// leaves out.
	resetLonghands := func() {
		for _, lh := range shorthandLonghands["font-variant"] {
			style.Set(lh, "normal")
		}
		for _, lh := range fontResetOnlyLonghands {
			style.Set(lh, "initial")
		}
	}
	state := stream.Save()
	first := consumeComponentText(stream)
	if stream.AtEnd() {
		// A system font: every longhand takes a pending system font value
		// (ConsumeSystemFont, shorthands_custom.cc:3081-3092 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which computes to
		// normal and, for the size, to the default font size
		// (core/css/resolver/style_builder_converter.cc:947-949, :1119-1120
		// and :1168-1169 @ feb46ee808abee961e9321277b70b55697d3f8ad). Its
		// family, the platform's GUI font, is not ported: font-family stays.
		if isSystemFontKeyword(asciiToLower(first)) {
			for _, lh := range []string{"font-style", "font-weight", "font-stretch", "line-height"} {
				style.Set(lh, "normal")
			}
			style.Set("font-size", formatPx(initialFontSize))
			resetLonghands()
		}
		return
	}
	stream.Restore(state)

	// Up to four of style, variant, weight and stretch, in any order, each at
	// most once and any of them `normal` (ConsumeFont,
	// shorthands_custom.cc:3225-3271 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, :3105-3151 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Stretch is a keyword only.
	var fontStyle, fontWeight, fontStretch string
	smallCaps := false
	for i := 0; i < 4 && !stream.AtEnd(); i++ {
		var ident string
		if token := stream.Peek(); token.GetType() == IdentToken {
			ident = asciiToLower(token.Value())
		}
		switch {
		case ident == "normal":
			stream.ConsumeIncludingWhitespace()
			continue
		case fontStyle == "" && (ident == "italic" || ident == "oblique"):
			if fontStyle = consumeFontStyle(stream); fontStyle == "" {
				return
			}
			continue
		case !smallCaps && ident == "small-caps":
			stream.ConsumeIncludingWhitespace()
			smallCaps = true
			continue
		}
		if fontWeight == "" {
			if fontWeight = consumeFontWeight(stream); fontWeight != "" {
				continue
			}
		}
		if fontStretch != "" || !IsFontStretchKeyword(ident) {
			break
		}
		stream.ConsumeIncludingWhitespace()
		fontStretch = ident
	}
	// Next should be size[/line-height].
	size := consumeFontSize(stream)
	if size == "" {
		return
	}
	// CSS spec: font shorthand resets line-height to normal when not
	// explicitly specified (CSS Fonts 4 §4).
	lineHeight := "normal"
	if ConsumeSlashIncludingWhitespace(stream) {
		if lineHeight = consumeLineHeight(stream); lineHeight == "" {
			return
		}
	}
	// A value without a size, a line-height after its slash, or a family is
	// invalid and sets no longhand, and so is one with a delimiter where the
	// family should start (ConsumeFont returns false,
	// shorthands_custom.cc:3239-3284 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A family rejected further in
	// is left to validateDeclaredLonghand, which in a literal declaration drops
	// only font-family (LOU-841).
	if token := stream.Peek(); stream.AtEnd() || token.GetType() == CommaToken || AtDelimiter(token, '/') {
		return
	}
	// The family is the rest of the value.
	familyStart := stream.LookAheadOffset()
	stream.SkipUntilPeekedTypeIs()
	family := stream.StringRangeAt(familyStart, stream.LookAheadOffset()-familyStart)

	// What the value does not name is `normal`.
	style.Set("font-style", cmp.Or(fontStyle, "normal"))
	style.Set("font-weight", cmp.Or(fontWeight, "normal"))
	style.Set("font-stretch", cmp.Or(fontStretch, "normal"))
	style.Set("font-size", size)
	style.Set("line-height", lineHeight)
	style.Set("font-family", strings.TrimRight(family, cssWhitespace))
	resetLonghands()
	if smallCaps {
		style.Set("font-variant-caps", "small-caps")
	}
}

// consumeComponentText consumes the next component value, a token or a whole
// block, and the white space after it, and returns it as written; "" at the
// end of the stream.
func consumeComponentText(stream *CSSParserTokenStream) string {
	if stream.AtEnd() {
		return ""
	}
	start := stream.LookAheadOffset()
	if stream.Peek().GetBlockType() == BlockStart {
		stream.skipBlock()
	} else {
		stream.Consume()
	}
	text := stream.StringRangeAt(start, stream.Offset()-start)
	stream.ConsumeWhitespace()
	return text
}

// consumeComponentTextIf returns the next component value as written if
// consume takes it, or "" with the stream unmoved.
func consumeComponentTextIf(stream *CSSParserTokenStream, consume func() bool) string {
	state := stream.Save()
	ok := consume()
	stream.Restore(state)
	if !ok {
		return ""
	}
	return consumeComponentText(stream)
}

// consumeFontSize mirrors blink::css_parsing_utils::ConsumeFontSize
// (core/css/properties/css_parsing_utils.cc:6179-6194 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :6217-6232 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an absolute or relative size
// keyword, `math`, or a non-negative <length-percentage>. It returns the size
// as written, or "" with the stream unmoved.
func consumeFontSize(stream *CSSParserTokenStream) string {
	if token := stream.Peek(); token.GetType() == IdentToken {
		ident := asciiToLower(token.Value())
		if _, ok := keywordSize(ident); !ok && ident != "smaller" && ident != "larger" && ident != "math" {
			return ""
		}
		return consumeComponentText(stream)
	}
	return consumeLengthOrPercentText(stream)
}

// consumeLineHeight mirrors blink::css_parsing_utils::ConsumeLineHeight
// (core/css/properties/css_parsing_utils.cc:6234-6248 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :6196-6211 @
// feb46ee808abee961e9321277b70b55697d3f8ad): `normal`, a non-negative
// <number> or a non-negative <length-percentage>. It returns the line-height
// as written, or "" with the stream unmoved.
func consumeLineHeight(stream *CSSParserTokenStream) string {
	if token := stream.Peek(); AtIdent(token, "normal") || token.GetType() == NumberToken && token.NumericValue() >= 0 {
		return consumeComponentText(stream)
	}
	return consumeLengthOrPercentText(stream)
}

// consumeLengthOrPercentText consumes a non-negative <length-percentage> and
// returns it as written, or "" with the stream unmoved.
func consumeLengthOrPercentText(stream *CSSParserTokenStream) string {
	// Not Blink's rule: louis14 types fewer units and functions than Blink, so
	// a non-negative dimension whose unit it does not type (rex, ric, ...) is
	// also taken, and so is any function, as the longhands take it:
	// sibling-index() is resolved in the cascade, and no list names it, if() or
	// a custom function.
	token := stream.Peek()
	asWritten := token.GetType() == FunctionToken ||
		token.GetType() == DimensionToken && token.NumericValue() >= 0 &&
			numericTokenCategory(token) == CalcOther
	return consumeComponentTextIf(stream, func() bool {
		return asWritten || ConsumeLengthOrPercent(stream, ValueRangeNonNegative) != nil
	})
}

// Phase 19: Enhanced color with alpha channel
type Color struct {
	R, G, B uint8
	A       float64 // Alpha: 0.0 (transparent) to 1.0 (opaque), default 1.0
}

// parseSpaceSeparatedColorArgs parses space-separated color function arguments
// with optional slash for alpha: "L C H" or "L C H / alpha"
// Returns the parts before the slash and the alpha value (default 1.0).
//
// CSS comments (`/* ... */`) inside the argument string are stripped before
// tokenization so that `rgb(10/* c */175/* c */10/100%)` parses identically
// to `rgb(10 175 10 / 100%)`.
func parseSpaceSeparatedColorArgs(inner string) (parts []string, alpha float64) {
	alpha = 1.0
	inner = StripComments(inner)
	// Handle the slash separator for alpha
	if idx := strings.Index(inner, "/"); idx >= 0 {
		alpha = parseAlpha(inner[idx+1:])
		inner = inner[:idx]
	}
	parts = strings.Fields(inner)
	return
}

// parseAlpha parses a CSS alpha component, which may be a <number> in
// [0,1] or a <percentage> in [0%, 100%] per CSS Color 4 §1.4. Out-of-range
// values are clamped to [0,1] (CSS Color 4 §4.1.1: "alpha values outside
// this range are clamped"). Returns 1.0 on parse failure (caller treats
// this as the default).
//
// Mirrors Blink's `ConsumeAlpha()` clamp step in
// `third_party/blink/renderer/core/css/parser/css_color_parsing.cc`
// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func parseAlpha(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 1.0
	}
	a := parseColorFloat01(s, 1.0)
	if a < 0 {
		return 0
	}
	if a > 1 {
		return 1
	}
	return a
}

// parseColorFloat01 parses a color component value as a fraction in [0,1].
// If the value ends with '%', it is divided by maxPercent to get [0,1].
// Otherwise it is divided by maxValue to get [0,1].
func parseColorFloat01(s string, maxValue float64) float64 {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		var v float64
		fmt.Sscanf(strings.TrimSuffix(s, "%"), "%f", &v)
		return v / 100.0
	}
	var v float64
	fmt.Sscanf(s, "%f", &v)
	return v / maxValue
}

// parseRGBByte parses one R/G/B component of an rgb()/rgba() functional
// notation. Accepts integer/number form (0-255) or percent form (0%-100%) per
// CSS Color Level 4 §"rgb()". Returns the byte value and a validity flag
// (false if out of range). Mirrors Blink's CSSPropertyParserHelpers handling
// where percent and number forms produce the same final byte after rounding.
// legacyRGBComponentsMixed reports whether the three R/G/B components of a
// legacy comma-form rgb()/rgba() function mix <number> and <percentage>
// types. Per CSS Color 4 §5.1 such mixed-type forms are invalid in legacy
// notation (the modern space-separated form has no such restriction).
// Mirrors Blink's `ConsumeRGBParameters()` post-comma type-mismatch check
// in `third_party/blink/renderer/core/css/parser/css_color_parsing.cc`
// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func legacyRGBComponentsMixed(parts []string) bool {
	if len(parts) < 3 {
		return false
	}
	hasNumber := false
	hasPercent := false
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		if strings.HasSuffix(t, "%") {
			hasPercent = true
		} else {
			hasNumber = true
		}
	}
	return hasNumber && hasPercent
}

func parseRGBByte(s string) (uint8, bool) {
	v := parseColorFloat01(s, 255.0)
	// CSS Color 4 §4.1: out-of-range RGB component values in the legacy
	// rgb()/rgba() functional notations are clamped to the [0, 255] range
	// (after percentage resolution). The function must still return a
	// valid Color — never reject the whole declaration just because a
	// component is out of gamut. Mirrors Blink's
	// `LegacyRGB::ToRGBA8()` clamp in
	// `third_party/blink/renderer/core/css/properties/css_color_parsing.cc`
	// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f); see
	// crbug.com/1483736 for the regression this guard prevents.
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	return uint8(math.Round(v * 255)), true
}

// parseSpaceSeparatedRGB parses CSS4 space-separated rgb/rgba syntax:
// "R G B" or "R G B / A" where values can be numbers (0-255) or percentages.
func parseSpaceSeparatedRGB(inner string) (Color, bool) {
	parts, alpha := parseSpaceSeparatedColorArgs(inner)
	if len(parts) < 3 {
		return Color{}, false
	}
	r := int(math.Round(parseColorFloat01(parts[0], 255.0) * 255))
	g := int(math.Round(parseColorFloat01(parts[1], 255.0) * 255))
	b := int(math.Round(parseColorFloat01(parts[2], 255.0) * 255))
	if r < 0 {
		r = 0
	} else if r > 255 {
		r = 255
	}
	if g < 0 {
		g = 0
	} else if g > 255 {
		g = 255
	}
	if b < 0 {
		b = 0
	} else if b > 255 {
		b = 255
	}
	return Color{uint8(r), uint8(g), uint8(b), alpha}, true
}

// clampLab clamps a Lab/OKLab/LCH/OKLCH Lightness component to its declared
// range, mirroring CSS Color 4 §13 "all values must be clamped to the limits
// expected by their colorspace". Required by the lab-l-over-100-* and
// oklab-l-almost-* WPT reftests: `lab(150 ...)` must render identically to
// `lab(100 ...)`, and `oklab(0.0001% ...)` must collapse to `oklab(0 ...)`.
func clampLab(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// parseLabComponent parses a Lab a/b component.
// Can be a raw number (-125 to 125) or a percentage (-100% to 100% of maxVal).
func parseLabComponent(s string, maxVal float64) float64 {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		var v float64
		fmt.Sscanf(strings.TrimSuffix(s, "%"), "%f", &v)
		return v / 100.0 * maxVal
	}
	var v float64
	fmt.Sscanf(s, "%f", &v)
	return v
}

// parseHueDegrees parses a hue value in degrees.
// Accepts plain numbers (degrees), "Ndeg", "Ngrad", "Nrad", "Nturn"
// per CSS Values 4 §6.1 <angle>. The "grad" check must precede "rad"
// because HasSuffix("Xgrad", "rad") is also true.
func parseHueDegrees(s string) float64 {
	v, _ := parseHueDegreesValidated(s)
	return v
}

// parseHueDegreesValidated parses a CSS <hue> value (CSS Values 4 §7.4) and
// returns it in degrees. Accepts the canonical units `deg`, `grad`, `rad`,
// `turn`, plus a unitless <number> per CSS Color 4 §4.3 (interpreted as
// degrees). Returns ok=false on any unrecognized unit (e.g. `0px`, `0%`),
// so the surrounding hsl()/hsla()/hwb() parser can reject the declaration
// instead of silently producing 0.
//
// Mirrors Blink's `ConsumeHue()` in `core/css/parser/css_color_parsing.cc`
// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func parseHueDegreesValidated(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "none" {
		return 0, true
	}
	if strings.HasSuffix(s, "deg") {
		var v float64
		n, _ := fmt.Sscanf(strings.TrimSuffix(s, "deg"), "%f", &v)
		return v, n == 1
	}
	if strings.HasSuffix(s, "grad") {
		var v float64
		n, _ := fmt.Sscanf(strings.TrimSuffix(s, "grad"), "%f", &v)
		return v * 360.0 / 400.0, n == 1
	}
	if strings.HasSuffix(s, "rad") {
		var v float64
		n, _ := fmt.Sscanf(strings.TrimSuffix(s, "rad"), "%f", &v)
		return v * 180.0 / math.Pi, n == 1
	}
	if strings.HasSuffix(s, "turn") {
		var v float64
		n, _ := fmt.Sscanf(strings.TrimSuffix(s, "turn"), "%f", &v)
		return v * 360.0, n == 1
	}
	// A bare hue token must be a <number> (degrees). A percentage or any
	// other dimension is invalid here. Accept only digits, sign, dot, and
	// exponent characters.
	if !isHueNumberToken(s) {
		return 0, false
	}
	var v float64
	n, _ := fmt.Sscanf(s, "%f", &v)
	return v, n == 1
}

// isHueNumberToken reports whether s consists solely of characters legal in
// a CSS <number> token (sign, digits, dot, exponent). Rejects percentages
// and dimensions so the bare-number branch of parseHueDegreesValidated does
// not silently accept e.g. "0px" or "100%".
func isHueNumberToken(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r == '.':
		case r == '+' || r == '-':
			if i != 0 {
				// Sign only allowed at the start or after 'e'/'E'.
				prev := rune(s[i-1])
				if prev != 'e' && prev != 'E' {
					return false
				}
			}
		case r == 'e' || r == 'E':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// parseHSLArgs parses the inner argument string of an hsl()/hsla()
// function (CSS comments already stripped by caller). Accepts both the
// legacy comma-separated form `H, S%, L%[, A]` and the modern
// space-separated form `H S% L%[ / A]`. Returns (hue in degrees,
// saturation 0..1, lightness 0..1, alpha 0..1).
//
// Modern form is detected by the absence of a comma at depth-0 in the
// inner string — comments have already been stripped, so this is safe.
func parseHSLArgs(inner string) (h, s, l, a float64, ok bool) {
	a = 1.0
	var hStr, sStr, lStr string
	legacyForm := false
	if strings.Contains(inner, ",") {
		legacyForm = true
		parts := strings.Split(inner, ",")
		// Legacy hsl()/hsla() form takes exactly 3 args (H,S,L) or 4
		// (H,S,L,A). Trailing commas or extra arguments are invalid per
		// CSS Color 4 §4.3. Mirrors Blink's `ConsumeHslColor()` arity
		// check in `css_color_parsing.cc` (Chromium @ 4883d11f...).
		if len(parts) != 3 && len(parts) != 4 {
			return
		}
		hStr = strings.TrimSpace(parts[0])
		sStr = strings.TrimSpace(parts[1])
		lStr = strings.TrimSpace(parts[2])
		if len(parts) == 4 {
			aStr := strings.TrimSpace(parts[3])
			if aStr == "" {
				return
			}
			a = parseAlpha(aStr)
		}
	} else {
		var parts []string
		parts, a = parseSpaceSeparatedColorArgs(inner)
		if len(parts) < 3 {
			return
		}
		hStr = parts[0]
		sStr = parts[1]
		lStr = parts[2]
	}
	var hOK bool
	h, hOK = parseHueDegreesValidated(hStr)
	if !hOK {
		return
	}
	// CSS Color 4 §4.3: in the legacy comma form, saturation and lightness
	// MUST be percentages (`hsl(0, 100%, 50%)`). Mirrors Blink's
	// `ConsumeHslColor()` legacy-syntax-validation step in
	// `third_party/blink/renderer/core/css/parser/css_color_parsing.cc`
	// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	if legacyForm {
		if !strings.HasSuffix(sStr, "%") || !strings.HasSuffix(lStr, "%") {
			return
		}
	}
	s = parseColorFloat01(sStr, 100.0)
	l = parseColorFloat01(lStr, 100.0)
	// CSS Color 4 §4.3: negative saturation is clamped to 0; saturation
	// above 100% is clamped to 100%. Lightness is similarly clamped to
	// [0,100%]. Mirrors Blink's `ParseHSLParameters()` clamp step in
	// `third_party/blink/renderer/core/css/parser/css_parser_fast_paths.cc`
	// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	if s < 0 {
		s = 0
	} else if s > 1 {
		s = 1
	}
	if l < 0 {
		l = 0
	} else if l > 1 {
		l = 1
	}
	ok = true
	return
}

// hslToColor converts HSL components (hue in degrees, s/l in [0,1],
// alpha in [0,1]) to an sRGB Color. Mirrors CSS Color 4 §5.2's reference
// HSL → RGB algorithm and Blink's `HSLToRGB` in color.cc.
func hslToColor(h, s, l, a float64) Color {
	r, g, b := hslToRGB(angleToUnitCircleDegrees(h), s, l)
	return Color{
		R: uint8(math.Round(r * 255)),
		G: uint8(math.Round(g * 255)),
		B: uint8(math.Round(b * 255)),
		A: a,
	}
}

// parseColorFunction parses a CSS color() function and returns RGBA uint8 components.
// Supports the eight predefined CSS Color 4 §10 color spaces:
//   - srgb / srgb-linear
//   - display-p3 / display-p3-linear
//   - a98-rgb / rec2020 / rec2020-linear
//   - prophoto-rgb (D50 white point)
//   - xyz / xyz-d50 / xyz-d65
//
// Format: color(<colorspace> r g b) or color(<colorspace> r g b / alpha).
// Per CSS Color 4 §6.5, each numeric component may be either a <number> in
// the colorspace's native range (typically 0..1) or a <percentage> mapping
// 0%..100% to that same native range.
//
// Mirrors Blink's `CSSColorFunctionParser::ConsumeFunctionalSyntaxColor()`
// dispatch on the colorspace keyword
// (`third_party/blink/renderer/core/css/properties/css_color_function_parser.cc`
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Matrix math is consolidated in
// `pkg/css/colorspace.go`, mirroring Blink's consolidation in
// `platform/graphics/color.cc` + `gfx::` color layer.
func parseColorFunction(s string) (uint8, uint8, uint8, uint8, bool) {
	start := strings.Index(s, "(")
	end := strings.LastIndex(s, ")")
	if start < 0 || end < 0 || end <= start {
		return 0, 0, 0, 255, false
	}
	inner := strings.TrimSpace(s[start+1 : end])

	parts, alpha := parseSpaceSeparatedColorArgs(inner)
	if len(parts) < 4 {
		return 0, 0, 0, 255, false
	}

	colorSpace := strings.ToLower(parts[0])
	// Per CSS Color 4 §6.5: a component is either a <number> in the
	// colorspace's native unit range (0..1 for all predefined spaces) or a
	// <percentage> mapping 0%..100% to that same range. parseLabComponent
	// implements the percent-or-number rule with `maxVal` as the percent
	// reference — for predefined RGB/XYZ spaces the reference is 1.0.
	r := parseLabComponent(parts[1], 1.0)
	g := parseLabComponent(parts[2], 1.0)
	b := parseLabComponent(parts[3], 1.0)

	// Convert to sRGB based on the color space. Out-of-gamut sources go
	// through CSS Color 4 §13.3 OkLCh chroma-reduction gamut mapping; for
	// in-gamut sources the gamut-map helper is identity. Mirrors Blink's
	// `Color::ConvertToColorSpace()` → `IsBakedGamutMappingEnabled()` path
	// (`platform/graphics/color.cc` @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	switch colorSpace {
	case "srgb":
		// sRGB source is already gamma-encoded. Linearise so the gamut-map
		// step can decide chroma reduction on the linear-light triple, then
		// re-encode via gamutMapLinearSRGB.
		r, g, b = gamutMapLinearSRGB(sRGBToLinear(r), sRGBToLinear(g), sRGBToLinear(b))
	case "srgb-linear":
		r, g, b = srgbLinearToSRGB(r, g, b)
	case "display-p3":
		r, g, b = p3ToSRGB(r, g, b)
	case "display-p3-linear":
		r, g, b = displayP3LinearToSRGB(r, g, b)
	case "a98-rgb":
		r, g, b = a98RGBToSRGB(r, g, b)
	case "rec2020":
		r, g, b = rec2020ToSRGB(r, g, b)
	case "rec2020-linear":
		r, g, b = rec2020LinearToSRGB(r, g, b)
	case "prophoto-rgb":
		r, g, b = prophotoRGBToSRGB(r, g, b)
	case "xyz", "xyz-d65":
		// CSS Color 4 §10: bare `xyz` is an alias for `xyz-d65` (NOT d50).
		// "When unprefixed, the predefined xyz space is defined relative
		// to the CIE D65 white point."
		r, g, b = xyzD65ToSRGB(r, g, b)
	case "xyz-d50":
		// xyz-d50 requires Bradford chromatic adaptation D50→D65 before
		// the XYZ-D65 → sRGB matrix step.
		r, g, b = xyzD50ToSRGB(r, g, b)
	default:
		return 0, 0, 0, 255, false
	}

	clampU8 := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 255
		}
		return uint8(v*255 + 0.5)
	}
	return clampU8(r), clampU8(g), clampU8(b), clampU8(alpha), true
}

// systemColors holds RGB values for CSS Color 4 §9 system colors (light theme).
//
// Blink reference: `third_party/blink/renderer/platform/theme/web_theme_engine_default.cc`
// (`WebThemeEngineDefault::GetSystemColor`, Chromium @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). The UA picks the actual RGB; the
// values below mirror Blink's light-theme defaults. Tests only require that
// every deprecated alias resolves to the SAME RGB as its modern equivalent
// (CSS Color 4 §10), which is guaranteed by routing both through this single
// map via `deprecatedSystemColorAliases`.
//
// Keys are lowercase (CSS ident keywords are ASCII case-insensitive).
var systemColors = map[string]Color{
	"accentcolor":      {0, 95, 204, 1.0},
	"accentcolortext":  {255, 255, 255, 1.0},
	"activetext":       {255, 0, 0, 1.0},
	"buttonborder":     {118, 118, 118, 1.0},
	"buttonface":       {239, 239, 239, 1.0},
	"buttontext":       {0, 0, 0, 1.0},
	"canvas":           {255, 255, 255, 1.0},
	"canvastext":       {0, 0, 0, 1.0},
	"field":            {255, 255, 255, 1.0},
	"fieldtext":        {0, 0, 0, 1.0},
	"graytext":         {128, 128, 128, 1.0},
	"highlight":        {180, 213, 255, 1.0},
	"highlighttext":    {0, 0, 0, 1.0},
	"linktext":         {0, 0, 238, 1.0},
	"mark":             {255, 255, 0, 1.0},
	"marktext":         {0, 0, 0, 1.0},
	"selecteditem":     {180, 213, 255, 1.0},
	"selecteditemtext": {0, 0, 0, 1.0},
	"visitedtext":      {85, 26, 139, 1.0},
}

// deprecatedSystemColorAliases maps the 23 deprecated CSS2 system colors
// to their modern CSS Color 4 §9 equivalents per CSS Color 4 §10
// (https://drafts.csswg.org/css-color-4/#deprecated-system-colors).
//
// Blink reference: `third_party/blink/renderer/core/css/css_system_color.cc`
// (alias table, Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
//
// Keys are lowercase (CSS ident keywords are ASCII case-insensitive); each
// value MUST exist as a key in `systemColors`.
var deprecatedSystemColorAliases = map[string]string{
	"activeborder":        "buttonborder",
	"activecaption":       "canvas",
	"appworkspace":        "canvas",
	"background":          "canvas",
	"buttonhighlight":     "buttonface",
	"buttonshadow":        "buttonface",
	"captiontext":         "canvastext",
	"inactiveborder":      "buttonborder",
	"inactivecaption":     "canvas",
	"inactivecaptiontext": "graytext",
	"infobackground":      "canvas",
	"infotext":            "canvastext",
	"menu":                "canvas",
	"menutext":            "canvastext",
	"scrollbar":           "canvas",
	"threeddarkshadow":    "buttonborder",
	"threedface":          "buttonface",
	"threedhighlight":     "buttonborder",
	"threedlightshadow":   "buttonborder",
	"threedshadow":        "buttonborder",
	"window":              "canvas",
	"windowframe":         "buttonborder",
	"windowtext":          "canvastext",
}

// ParseColorWithCurrentColor parses a CSS color value with a known currentColor.
// Used to resolve `currentcolor` and CSS Color 5 §4 relative-color syntax
// (`<func>(from currentColor ...)`) where the base color is the element's
// computed `color` value. Mirrors Blink's `CSSRelativeColorValue::Resolve()`
// path (`third_party/blink/renderer/core/css/css_relative_color_value.cc`
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f), which materialises the base
// color at use-time and binds its components into the relative-color
// expression environment.
func ParseColorWithCurrentColor(colorStr string, currentColor Color) (Color, bool) {
	colorStr = strings.TrimSpace(colorStr)
	if strings.EqualFold(colorStr, "currentcolor") {
		return currentColor, true
	}
	if c, ok, isUnresolved := parseUnresolvedColorFunction(colorStr, currentColor); isUnresolved {
		return c, ok
	}
	if c, ok := parseRelativeColor(colorStr, currentColor); ok {
		return c, true
	}
	// color-mix() and contrast-color() may contain "currentcolor" as an
	// operand; resolve those operands against currentColor rather than falling
	// through to the static ParseColor path (which can't resolve
	// "currentcolor").
	// Mirrors Blink's CSSColorMixValue::Resolve() and CSSColor::ContrastColor
	// late-resolution paths @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	lower := strings.ToLower(colorStr)
	if strings.HasPrefix(lower, "color-mix(") && strings.HasSuffix(lower, ")") {
		return parseColorMixWithCurrentColor(resolveNestedColorFunctions(colorStr, currentColor), currentColor)
	}
	if strings.HasPrefix(lower, "contrast-color(") && strings.HasSuffix(lower, ")") {
		inner := strings.TrimSpace(colorStr[len("contrast-color(") : len(colorStr)-1])
		base, ok := ParseColorWithCurrentColor(inner, currentColor)
		if !ok {
			return Color{}, false
		}
		return contrastColorFor(base), true
	}
	// light-dark() may contain "currentcolor" as an operand; resolve the selected
	// operand through ParseColorWithCurrentColor so currentcolor resolves correctly.
	// Both operands must be colours (css_parsing_utils::ConsumeLightDark,
	// core/css/properties/css_parsing_utils.cc:890-918 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// Default to light (dark=false) since we have no element context here; the
	// element's own used color-scheme is applied later in resolveInheritValues.
	if strings.HasPrefix(lower, "light-dark(") && strings.HasSuffix(lower, ")") {
		operands := SplitTopLevelCommas(colorStr[len("light-dark(") : len(colorStr)-1])
		if len(operands) != 2 {
			return Color{}, false
		}
		if _, ok := ParseColorWithCurrentColor(operands[1], currentColor); !ok {
			return Color{}, false
		}
		return ParseColorWithCurrentColor(operands[0], currentColor)
	}
	return parseNonRelativeColor(colorStr)
}

// parseUnresolvedColorFunction parses value when it is an alpha(), or a
// color-mix() that names no colour space, which mixes in the default one, oklab
// (ColorInterpolationSpace, core/css/properties/css_parsing_utils.cc:2045-2056 @
// feb46ee808abee961e9321277b70b55697d3f8ad). isUnresolved reports whether it is
// one of them, ok whether it is valid. Where Blink keeps a StyleColor::
// UnresolvedColorFunction, louis14 resolves it against currentColor.
func parseUnresolvedColorFunction(value string, currentColor Color) (c Color, ok, isUnresolved bool) {
	// Without tokenizing every colour.
	switch name, arguments, _ := strings.Cut(value, "("); asciiToLower(name) {
	case "alpha":
	case "color-mix":
		if strings.HasPrefix(arguments, "in ") {
			return Color{}, false, false
		}
	default:
		return Color{}, false, false
	}
	stream := NewCSSParserTokenStream(value)
	consume := peekUnresolvedColorFunction(stream)
	if consume == nil {
		return Color{}, false, false
	}
	guard := NewRestoringBlockGuard(stream)
	stream.ConsumeWhitespace()
	c, ok = consume(stream, currentColor)
	if !ok || !guard.Release() || !stream.AtEnd() {
		return Color{}, false, true
	}
	return c, true, true
}

// peekUnresolvedColorFunction returns what consumes the arguments of the
// function at the head of the stream, nil when parseUnresolvedColorFunction
// does not take it.
func peekUnresolvedColorFunction(stream *CSSParserTokenStream) func(*CSSParserTokenStream, Color) (Color, bool) {
	if stream.Peek().GetType() != FunctionToken {
		return nil
	}
	switch asciiToLower(stream.Peek().Value()) {
	case "alpha":
		return consumeRelativeAlphaFunction
	case "color-mix":
		defer stream.Restore(stream.Save())
		stream.index++
		stream.ConsumeWhitespace()
		if !ConsumeIfIdent(stream, "in") {
			return consumeColorMixFunction
		}
	}
	return nil
}

// resolveNestedColorFunctions replaces the functions in value, a color-mix(),
// that parseUnresolvedColorFunction takes by the colour they are, an invalid
// one by transparent as parseColorMixWithCurrentColor does, which would not
// resolve a currentcolor in them.
func resolveNestedColorFunctions(value string, currentColor Color) string {
	if strings.Count(value, "(") == 1 {
		return value // nothing is nested
	}
	return replaceFunctions(value, func(stream *CSSParserTokenStream) (string, bool) {
		if peekUnresolvedColorFunction(stream) == nil {
			return "", false
		}
		c, _ := consumeColor(stream, currentColor)
		return formatColorAsRGBA(c), true
	})
}

// replaceFunctions replaces functions in value, at any depth. replace is called
// at each one: it consumes the function and returns what takes its place, or
// returns false to keep it.
func replaceFunctions(value string, replace func(*CSSParserTokenStream) (string, bool)) string {
	stream := NewCSSParserTokenStream(value)
	var replaced strings.Builder
	copied := 0
	for !stream.Peek().IsEOF() {
		start, state := stream.LookAheadOffset(), stream.Save()
		if stream.Peek().GetType() == FunctionToken {
			if replacement, ok := replace(stream); ok {
				replaced.WriteString(stream.StringRangeAt(copied, start-copied) + " " + replacement + " ")
				copied = stream.Offset()
				continue
			}
			stream.Restore(state)
		}
		stream.index++
	}
	replaced.WriteString(stream.StringRangeAt(copied, stream.LookAheadOffset()-copied))
	return replaced.String()
}

// consumeColor consumes the token or the function at the head of the stream
// and reports whether it is a colour (css_parsing_utils::ConsumeColor,
// core/css/properties/css_parsing_utils.cc:2420 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which consumes nothing else).
func consumeColor(stream *CSSParserTokenStream, currentColor Color) (Color, bool) {
	return ParseColorWithCurrentColor(consumeComponentText(stream), currentColor)
}

// isColorSyntax reports whether value is a <color> by Blink's grammar, one that
// louis14 cannot compute included.
func isColorSyntax(value string) bool {
	if !strings.ContainsAny(value, "(/ \t\n\v\f\r") { // one token: without tokenizing it
		_, ok := ParseColorWithCurrentColor(value, Color{})
		return ok
	}
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	return consumeColorSyntax(stream) && stream.AtEnd()
}

// isComputableColor reports whether louis14 can compute value, a colour by
// isColorSyntax. ParseColor does not tell: it reads some that it cannot compute
// as another colour.
func isComputableColor(value string) bool {
	if !strings.Contains(value, "(") {
		return true
	}
	ok := true
	replaceFunctions(value, func(stream *CSSParserTokenStream) (string, bool) {
		isMath := atMathFunction(stream)
		function := consumeComponentText(stream)
		if isMath || !ok {
			return "", true // no colour is in it
		}
		// The colours in it are looked at on their own.
		function = replaceFunctions(asciiToLower(function), func(stream *CSSParserTokenStream) (string, bool) {
			if stream.Save() == 0 {
				return "", false
			}
			isMath := atMathFunction(stream)
			argument := consumeComponentText(stream)
			if !isMath {
				argument = "red"
			}
			return argument, true
		})
		_, isColor := ParseColorWithCurrentColor(function, Color{})
		_, isComputed := computeColorMath(function)
		ok = isColor && isComputed
		return "", false
	})
	return ok
}

// atMathFunction reports whether one of mathFunctionArguments is at the head of
// the stream.
func atMathFunction(stream *CSSParserTokenStream) bool {
	if stream.Peek().GetType() != FunctionToken {
		return false
	}
	_, isMath := mathFunctionArguments[asciiToLower(stream.Peek().Value())]
	return isMath
}

// consumeColorSyntax consumes the <color> at the head of the stream without
// computing it: css_parsing_utils::ConsumeColor
// (core/css/properties/css_parsing_utils.cc:2420-2484 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). When there is none, it leaves the
// stream anywhere in the component.
func consumeColorSyntax(stream *CSSParserTokenStream) bool {
	if stream.Peek().GetType() != FunctionToken {
		_, ok := consumeColor(stream, Color{})
		return ok
	}
	name := asciiToLower(stream.Peek().Value())
	guard := NewBlockGuard(stream)
	stream.ConsumeWhitespace()
	ok := false
	switch name {
	case "color-mix":
		ok = consumeColorMixSyntax(stream)
	case "alpha": // consumeRelativeAlphaFunction
		ok = ConsumeIfIdent(stream, "from") && consumeColorSyntax(stream) && ConsumeSlashIncludingWhitespace(stream)
		if ok {
			_, ok = consumeColorChannelSyntax(stream, []string{"alpha"}, false)
		}
	case "contrast-color": // ConsumeContrastColorFunction, css_parsing_utils.cc:2328-2351 @ a9f50e52
		ok = consumeColorSyntax(stream)
	case "light-dark": // ConsumeLightDark, css_parsing_utils.cc:889-918 @ a9f50e52
		ok = consumeColorSyntax(stream) && ConsumeCommaIncludingWhitespace(stream) && consumeColorSyntax(stream)
	default:
		ok = consumeFunctionalColorSyntax(stream, name)
	}
	ok = ok && stream.AtEnd()
	guard.Close()
	stream.ConsumeWhitespace()
	return ok
}

// colorFunctionChannels are the channels of each function that
// IsValidColorFunction (core/css/properties/css_color_function_parser.cc:29-45 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) has, but for color().
var colorFunctionChannels = map[string][]string{
	"rgb": {"r", "g", "b"}, "rgba": {"r", "g", "b"}, "hsl": {"h", "s", "l"}, "hsla": {"h", "s", "l"}, "hwb": {"h", "w", "b"},
	"lab": {"l", "a", "b"}, "oklab": {"l", "a", "b"}, "lch": {"l", "c", "h"}, "oklch": {"l", "c", "h"},
}

// colorSpaceChannels are the channels of each color space of color():
// ColorSpaceFromColorSpaceArgument
// (core/css/properties/css_color_function_parser.cc:71-105 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without the rec2100 ones, which
// Chrome does not enable.
var colorSpaceChannels = map[string][]string{
	"srgb": {"r", "g", "b"}, "srgb-linear": {"r", "g", "b"}, "display-p3": {"r", "g", "b"}, "display-p3-linear": {"r", "g", "b"},
	"a98-rgb": {"r", "g", "b"}, "prophoto-rgb": {"r", "g", "b"}, "rec2020": {"r", "g", "b"},
	"xyz": {"x", "y", "z"}, "xyz-d50": {"x", "y", "z"}, "xyz-d65": {"x", "y", "z"},
}

// consumeFunctionalColorSyntax consumes the arguments of the function called
// name when it is color() or one of colorFunctionChannels:
// ColorFunctionParser::ConsumeFunctionalSyntaxColor
// (core/css/properties/css_color_function_parser.cc:521-735 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consumeFunctionalColorSyntax(stream *CSSParserTokenStream, name string) bool {
	channels, ok := colorFunctionChannels[name]
	if !ok && name != "color" {
		return false
	}
	isRelative := ConsumeIfIdent(stream, "from")
	if isRelative && !consumeColorSyntax(stream) {
		return false
	}
	if name == "color" {
		space, _ := ConsumeIdent(stream)
		if channels, ok = colorSpaceChannels[space]; !ok {
			return false
		}
	}
	var keywords []string // the channels a relative colour can name
	if isRelative {
		keywords = append(slices.Clone(channels), "alpha")
	}
	var categories [3]CalculationResultCategory
	var commas [2]bool
	for i, channel := range channels {
		if categories[i], ok = consumeColorChannelSyntax(stream, keywords, channel == "h"); !ok {
			return false
		}
		if i < len(commas) {
			commas[i] = ConsumeCommaIncludingWhitespace(stream)
		}
	}
	if commas[0] != commas[1] {
		return false
	}
	if !commas[0] {
		if ConsumeSlashIncludingWhitespace(stream) {
			_, ok = consumeColorChannelSyntax(stream, keywords, false)
		}
		return ok
	}
	// The legacy syntax, which has no none.
	if isRelative {
		return false
	}
	switch name {
	case "rgb", "rgba":
		ok = categories[0] != CalcIdent && categories[0] == categories[1] && categories[1] == categories[2]
	case "hsl", "hsla":
		ok = categories[0] != CalcIdent && categories[1] == CalcPercent && categories[2] == CalcPercent
	default:
		return false
	}
	if ok && ConsumeCommaIncludingWhitespace(stream) {
		var alpha CalculationResultCategory
		alpha, ok = consumeColorChannelSyntax(stream, nil, false)
		ok = ok && alpha != CalcIdent
	}
	return ok
}

// consumeColorChannelSyntax consumes a channel or the alpha of a colour function
// and returns its category, CalcIdent for none. keywords are the channels it can
// name, nil unless the colour is relative. Mirrors ColorFunctionParser's
// ConsumeRelativeColorChannel, ConsumeChannel and ConsumeAlpha
// (core/css/properties/css_color_function_parser.cc:123-165 and :248-354 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consumeColorChannelSyntax(stream *CSSParserTokenStream, keywords []string, isHue bool) (CalculationResultCategory, bool) {
	category := CalcOther
	switch token := stream.Peek(); token.GetType() {
	case IdentToken:
		id, _ := ConsumeIdent(stream)
		if id == "none" {
			return CalcIdent, true
		}
		return CalcNumber, slices.Contains(keywords, id)
	case NumberToken, PercentageToken, DimensionToken:
		category = numericTokenCategory(stream.ConsumeIncludingWhitespace())
	case FunctionToken:
		parser := mathTypeParser{stream: stream, keywords: keywords}
		category = parser.consumeMathFunction()
		// ConsumeMathFunctionAngle does not allow percentages
		// (css_parsing_utils.cc:1572-1586 @ a9f50e52).
		if category == CalcAngle && parser.hasPercentage && keywords == nil {
			return CalcOther, false
		}
	}
	if isHue {
		return category, category == CalcNumber || category == CalcAngle
	}
	return category, category == CalcNumber || category == CalcPercent
}

// consumeColorInterpolationSpace consumes "in <space> [<method> hue]?":
// css_parsing_utils::ConsumeColorInterpolationSpace
// (core/css/properties/css_parsing_utils.cc:2077-2197 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). When ok is false, space and method
// are what was read before the error.
func consumeColorInterpolationSpace(stream *CSSParserTokenStream) (space, method string, ok bool) {
	if !ConsumeIfIdent(stream, "in") {
		return "", "", false
	}
	space, _ = ConsumeIdent(stream)
	channels, ok := colorSpaceChannels[space]
	if !ok && space != "rgb" && space != "rgba" && space != "hsla" {
		channels, ok = colorFunctionChannels[space]
	}
	if ok && slices.Contains(channels, "h") && stream.Peek().GetType() == IdentToken {
		method, _ = ConsumeIdent(stream)
		ok = slices.Contains([]string{"shorter", "longer", "decreasing", "increasing"}, method) && ConsumeIfIdent(stream, "hue")
	}
	return space, method, ok
}

// consumeColorMixSyntax consumes the arguments of a color-mix():
// css_parsing_utils::ConsumeColorMixFunction
// (core/css/properties/css_parsing_utils.cc:2214-2312 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without the check for two 0%,
// which :2182-2269 @ feb46ee808abee961e9321277b70b55697d3f8ad and Chrome 158 do
// not have.
func consumeColorMixSyntax(stream *CSSParserTokenStream) bool {
	if AtIdent(stream.Peek(), "in") {
		if _, _, ok := consumeColorInterpolationSpace(stream); !ok || !ConsumeCommaIncludingWhitespace(stream) {
			return false
		}
	}
	consume := func(stream *CSSParserTokenStream) (Color, bool) { return Color{}, consumeColorSyntax(stream) }
	if _, _, ok := consumeColorMixItem(stream, consume); !ok || !ConsumeCommaIncludingWhitespace(stream) {
		return false
	}
	_, _, ok := consumeColorMixItem(stream, consume)
	return ok
}

// cssMathType is blink::CSSMathType (core/css/css_math_expression_node.h:108-180
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the type of a calculation, the
// power of each base unit it has. The zero value is a number.
type cssMathType struct {
	powers      [CalcOther]int            // by base category; never CalcNumber
	percentHint CalculationResultCategory // what percentages resolve against, CalcNumber if unknown
}

// newCSSMathType mirrors CSSMathType::CSSMathType(CalculationResultCategory)
// (css_math_expression_node.cc:284-293 @ a9f50e52).
func newCSSMathType(category CalculationResultCategory) cssMathType {
	var t cssMathType
	switch category {
	case CalcNumber:
		return t
	case CalcLengthFunction:
		category, t.percentHint = CalcLength, CalcLength
	case CalcPercentAngle:
		category, t.percentHint = CalcAngle, CalcAngle
	}
	t.powers[category] = 1
	return t
}

// category mirrors CSSMathType::Category (css_math_expression_node.cc:368-446 @
// a9f50e52).
func (t cssMathType) category() CalculationResultCategory {
	base, sum := CalcPercent, t.powers[CalcPercent]
	for i, power := range t.powers {
		if category := CalculationResultCategory(i); power != 0 && category != CalcPercent {
			if base != CalcPercent {
				return CalcIntermediate
			}
			base = category
			sum += power
		}
	}
	switch {
	case sum == 0:
		return CalcNumber
	case sum != 1:
		return CalcIntermediate
	case t.percentHint == CalcNumber:
		return base
	case base == CalcLength:
		return CalcLengthFunction
	case base == CalcAngle:
		return CalcPercentAngle
	}
	return CalcOther
}

// withHint mirrors CSSMathType::ApplyHint (css_math_expression_node.cc:452-467 @
// a9f50e52).
func (t cssMathType) withHint(hint CalculationResultCategory) cssMathType {
	if t.percentHint == CalcNumber && hint != CalcNumber {
		t.percentHint = hint
		t.powers[hint] += t.powers[CalcPercent]
		t.powers[CalcPercent] = 0
	}
	return t
}

// plus is the type of a sum or a difference: operator+(CSSMathType, CSSMathType)
// (css_math_expression_node.cc:469-548 @ a9f50e52).
func (t cssMathType) plus(other cssMathType) (cssMathType, bool) {
	t, other = t.withHint(other.percentHint), other.withHint(t.percentHint)
	if t == other {
		return t, true
	}
	for _, hint := range []CalculationResultCategory{CalcLength, CalcAngle, CalcTime, CalcFrequency, CalcResolution} {
		if hinted := t.withHint(hint); hinted == other.withHint(hint) {
			return hinted, true
		}
	}
	return cssMathType{}, false
}

// times is the type of a product, or of a quotient when power is -1:
// operator*(CSSMathType, CSSMathType) (css_math_expression_node.cc:550-578 @
// a9f50e52).
func (t cssMathType) times(other cssMathType, power int) (cssMathType, bool) {
	t, other = t.withHint(other.percentHint), other.withHint(t.percentHint)
	for i := range t.powers {
		t.powers[i] += power * other.powers[i]
	}
	return t, t.percentHint == other.percentHint
}

// mathOperand is what mathTypeParser knows of a CSSMathExpressionNode.
type mathOperand struct {
	cssMathType
	// isEager is CanEagerlySimplify (css_math_expression_node.cc:722-743 @
	// a9f50e52): Blink holds it as a literal with a canonical value.
	isEager bool
}

// numericTokenCategory is the category of a number, a percentage or a dimension:
// CalcOther for a unit that math does not take. It adds to unitCategory the units
// that one lacks: the angles, times and frequencies.
func numericTokenCategory(token CSSParserToken) CalculationResultCategory {
	if token.GetType() == PercentageToken {
		return CalcPercent
	}
	switch unit := token.Unit(); unit {
	case "deg", "grad", "rad", "turn":
		return CalcAngle
	case "s", "ms":
		return CalcTime
	case "hz", "khz":
		return CalcFrequency
	default:
		return unitCategory(unit)
	}
}

// mathTypeParser finds the type of a math function without evaluating it, so
// that it takes all those of CSSMathExpressionNodeParser
// (core/css/css_math_expression_node.cc:4377-5262 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that a colour can have, unlike
// louis14's.
type mathTypeParser struct {
	stream        *CSSParserTokenStream
	keywords      []string // that are numbers: the channels of a relative colour
	hasPercentage bool     // a percentage was consumed
}

// consumeMathFunction consumes the math function at the head of the stream and
// returns its category, CalcOther when there is none or it is invalid.
func (p *mathTypeParser) consumeMathFunction() CalculationResultCategory {
	if p.stream.Peek().GetType() == FunctionToken {
		if operand, _, ok := p.parseValueTerm(0); ok {
			return operand.category()
		}
	}
	return CalcOther
}

// parseValueExpression mirrors ParseValueExpression and
// ParseAdditiveValueExpression (css_math_expression_node.cc:5156-5245 @
// a9f50e52).
func (p *mathTypeParser) parseValueExpression(depth int) (mathOperand, bool) {
	depth++
	if depth > kMaxExpressionDepth {
		return mathOperand{}, false
	}
	result, spaceAfter, ok := p.parseMultiplicativeExpression(depth)
	for ok {
		op := parseCSSArithmeticOperator(p.stream.Peek())
		if op != CSSMathOperatorAdd && op != CSSMathOperatorSubtract {
			break
		}
		p.stream.Consume()
		if !spaceAfter || p.stream.Peek().GetType() != WhitespaceToken {
			return mathOperand{}, false
		}
		p.stream.ConsumeWhitespace()
		var right mathOperand
		if right, spaceAfter, ok = p.parseMultiplicativeExpression(depth); ok {
			result.cssMathType, ok = result.plus(right.cssMathType)
			ok = ok && result.category() != CalcOther
			result.isEager = result.isEager && right.isEager
		}
	}
	return result, ok
}

// parseMultiplicativeExpression mirrors ParseValueMultiplicativeExpression
// (css_math_expression_node.cc:5091-5154 @ a9f50e52). spaceAfter is whether
// white space followed it.
func (p *mathTypeParser) parseMultiplicativeExpression(depth int) (result mathOperand, spaceAfter, ok bool) {
	result, spaceAfter, ok = p.parseValueTerm(depth)
	for ok {
		power := 1
		switch parseCSSArithmeticOperator(p.stream.Peek()) {
		case CSSMathOperatorMultiply:
		case CSSMathOperatorDivide:
			power = -1
		default:
			return result, spaceAfter, true
		}
		p.stream.ConsumeIncludingWhitespace()
		var right mathOperand
		if right, spaceAfter, ok = p.parseValueTerm(depth); ok {
			// Only a product with a number is a literal
			// (CreateArithmeticOperationSimplified).
			result.isEager = result.isEager && right.isEager &&
				(right.category() == CalcNumber || power == 1 && result.category() == CalcNumber)
			result.cssMathType, ok = result.times(right.cssMathType, power)
			ok = ok && result.category() != CalcOther
		}
	}
	return result, spaceAfter, false
}

// parseValueTerm mirrors ParseValue and ParseValueTerm
// (css_math_expression_node.cc:4945-5020 and :5045-5089 @ a9f50e52). spaceAfter
// is whether white space followed it.
func (p *mathTypeParser) parseValueTerm(depth int) (result mathOperand, spaceAfter, ok bool) {
	token := p.stream.Peek()
	switch token.GetType() {
	case FunctionToken, LeftParenthesisToken:
		name := "calc"
		if token.GetType() == FunctionToken {
			name = asciiToLower(token.Value())
		}
		guard := NewBlockGuard(p.stream)
		p.stream.ConsumeWhitespace()
		result, ok = p.parseMathFunction(name, depth)
		ok = ok && p.stream.AtEnd()
		guard.Close()
	case IdentToken:
		p.stream.Consume()
		switch id := asciiToLower(token.Value()); id {
		case "infinity", "-infinity", "nan", "pi", "e":
			result.isEager, ok = true, true
		default:
			ok = slices.Contains(p.keywords, id)
		}
	case NumberToken, PercentageToken, DimensionToken:
		p.stream.Consume()
		category := numericTokenCategory(token)
		if ok = category != CalcOther; ok {
			_, isAbsolute := absoluteLengthUnitPx(token.Unit())
			result = mathOperand{newCSSMathType(category), category != CalcPercent && (category != CalcLength || isAbsolute)}
			p.hasPercentage = p.hasPercentage || category == CalcPercent
		}
	}
	spaceAfter = p.stream.Peek().GetType() == WhitespaceToken
	p.stream.ConsumeWhitespace()
	return result, spaceAfter, ok
}

// mathFunctionArguments are the fewest and the most calculations that each math
// function takes (ParseMathFunction, css_math_expression_node.cc:4683-4942 @
// a9f50e52). It leaves out anchor(), anchor-size() and calc-size(), which are no
// part of a colour, and media-progress() and container-progress(), which Chrome
// 158 does not take there.
var mathFunctionArguments = map[string][2]int{
	"calc": {1, 1}, "-webkit-calc": {1, 1}, "min": {1, math.MaxInt}, "max": {1, math.MaxInt}, "clamp": {3, 3},
	"round": {1, 2}, "mod": {2, 2}, "rem": {2, 2}, "random": {2, 3}, "progress": {3, 3},
	"sin": {1, 1}, "cos": {1, 1}, "tan": {1, 1}, "asin": {1, 1}, "acos": {1, 1}, "atan": {1, 1}, "atan2": {2, 2},
	"pow": {2, 2}, "sqrt": {1, 1}, "hypot": {1, kMaxExpressionDepth}, "log": {1, 2}, "exp": {1, 1},
	"abs": {1, 1}, "sign": {1, 1}, "sibling-index": {0, 0}, "sibling-count": {0, 0},
}

// parseMathFunction mirrors ParseMathFunction (css_math_expression_node.cc:
// 4683-4942 @ a9f50e52); the caller checks that the arguments end there.
func (p *mathTypeParser) parseMathFunction(name string, depth int) (mathOperand, bool) {
	count, ok := mathFunctionArguments[name]
	if !ok {
		return mathOperand{}, false
	}
	hasOption := false // an argument that is no calculation comes first
	switch name {
	case "round": // ParseRoundingStrategy, css_math_expression_node.cc:5022-5043 @ a9f50e52
		hasOption = slices.ContainsFunc([]string{"nearest", "up", "down", "to-zero"}, func(strategy string) bool {
			return ConsumeIfIdent(p.stream, strategy)
		})
	case "random":
		hasOption = consumeRandomCacheKey(p.stream)
	}
	if hasOption && !ConsumeCommaIncludingWhitespace(p.stream) {
		return mathOperand{}, false
	}
	var operands []mathOperand
	parsed := 0
	for ; !p.stream.AtEnd() && parsed < count[1]; parsed++ {
		if parsed > 0 && !ConsumeCommaIncludingWhitespace(p.stream) {
			return mathOperand{}, false
		}
		if name == "clamp" && parsed != 1 && ConsumeIfIdent(p.stream, "none") {
			continue // no bound
		}
		operand, ok := p.parseValueExpression(depth)
		if !ok {
			return mathOperand{}, false
		}
		operands = append(operands, operand)
	}
	if parsed < count[0] {
		return mathOperand{}, false
	}
	return mathFunctionType(name, operands)
}

// mathFunctionType returns the type of a math function of operands, which
// mathFunctionArguments allows; ok is false when it does not take their types.
// Mirrors CSSMathExpressionOperation's CreateComparisonFunction,
// CanonicalizeRoundArguments, CreateTrigonometricFunction,
// CreateSteppedValueFunction, CreateExponentialFunction and
// CreateSignRelatedFunction (css_math_expression_node.cc:1896-2265 @ a9f50e52).
func mathFunctionType(name string, operands []mathOperand) (result mathOperand, ok bool) {
	if len(operands) == 0 {
		return mathOperand{}, true // sibling-index() or sibling-count()
	}
	first := operands[0].category()
	sum, isEager := first, operands[0].isEager
	sameCategory := true
	for _, operand := range operands[1:] {
		sum = addSubtractCategory(sum, operand.category()) // DetermineComparisonCategory
		isEager = isEager && operand.isEager
		sameCategory = sameCategory && operand.category() == first
	}
	category := sum
	switch name {
	case "calc", "-webkit-calc", "min", "max", "clamp", "mod", "rem":
		if len(operands) == 1 {
			return operands[0], true
		}
		ok = true
	case "random":
		ok, isEager = true, false
	case "round":
		ok = len(operands) == 2 || first == CalcNumber
	case "sin", "cos", "tan":
		category, ok = CalcNumber, first == CalcNumber || first == CalcAngle
	case "asin", "acos", "atan":
		category, ok = CalcAngle, first == CalcNumber
	case "atan2":
		category, ok = CalcAngle, sameCategory
	case "pow", "log":
		ok = sum == CalcNumber
	case "sqrt":
		ok = first != CalcIntermediate && (first == CalcNumber || !isEager)
	case "exp":
		category, ok = CalcNumber, first != CalcIntermediate && (first == CalcNumber || !isEager)
	case "hypot", "abs":
		ok = first != CalcIntermediate
	case "sign":
		category, ok = CalcNumber, first != CalcIntermediate
	case "progress": // ParseProgressNotation, css_math_expression_node.cc:4519-4600 @ a9f50e52
		category, ok = CalcNumber, first != CalcIntermediate && sameCategory
	}
	if !ok || category == CalcOther {
		return mathOperand{}, false
	}
	return mathOperand{newCSSMathType(category), isEager}, true
}

// consumeRandomCacheKey consumes the <random-value-sharing> at the head of the
// arguments of random(), if there is one: RandomCacheKey::Parse
// (core/css/css_math_expression_node.cc:5661-5728 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consumeRandomCacheKey(stream *CSSParserTokenStream) bool {
	if stream.Peek().GetType() != IdentToken {
		return false
	}
	if start := stream.Save(); stream.Peek().Value() == "fixed" {
		stream.ConsumeIncludingWhitespace()
		if stream.Peek().GetType() == NumberToken {
			value := stream.ConsumeIncludingWhitespace().NumericValue()
			if value >= 0 && value <= 1 {
				return true
			}
		} else if category := (&mathTypeParser{stream: stream}).consumeMathFunction(); category == CalcNumber {
			return true
		}
		stream.Restore(start)
		return false
	}
	if ConsumeIfIdent(stream, "auto") {
		return true
	}
	var name, elementScoped, uaIdent bool
	for stream.Peek().GetType() == IdentToken {
		var part *bool
		switch value := stream.Peek().Value(); {
		case strings.HasPrefix(value, "--"):
			part = &name
		case value == "element-scoped":
			part = &elementScoped
		case value == "property-scoped", value == "property-index-scoped", strings.HasPrefix(value, "ua-"):
			part = &uaIdent
		}
		if part == nil || *part {
			break
		}
		*part = true
		stream.ConsumeIncludingWhitespace()
	}
	return name || elementScoped || uaIdent
}

// consumeRelativeAlphaFunction consumes the arguments of an alpha(): the origin
// colour with another alpha. It mirrors
// ColorFunctionParser::ConsumeRelativeAlphaFunction
// (core/css/properties/css_color_function_parser.cc:690-734 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which requires the alpha as
// Chrome 158 does, unlike :737-781 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// and StyleColor::UnresolvedAlphaColor::Resolve (core/css/style_color.cc:250-280
// @ feb46ee8).
func consumeRelativeAlphaFunction(stream *CSSParserTokenStream, currentColor Color) (Color, bool) {
	if !ConsumeIfIdent(stream, "from") {
		return Color{}, false
	}
	origin, ok := consumeColor(stream, currentColor)
	if !ok || !ConsumeSlashIncludingWhitespace(stream) {
		return Color{}, false
	}
	// The keyword alpha is the origin's, also inside a math function.
	first, copied := stream.index, stream.LookAheadOffset()
	stream.SkipUntilPeekedTypeIs()
	var alpha strings.Builder
	for _, token := range stream.tokens[first:stream.index] {
		if AtIdent(token, "alpha") {
			alpha.WriteString(stream.StringRangeAt(copied, token.start-copied))
			fmt.Fprintf(&alpha, " %g ", origin.A)
			copied = token.end
		}
	}
	alpha.WriteString(stream.StringRangeAt(copied, stream.LookAheadOffset()-copied))
	origin.A, ok = parseAlphaChannel(alpha.String(), origin.A)
	return origin, ok
}

// parseAlphaChannel parses the alpha of a colour function, clamped to [0, 1]
// (ColorFunctionParser::ConsumeAlpha,
// core/css/properties/css_color_function_parser.cc:277-315 @
// feb46ee808abee961e9321277b70b55697d3f8ad). none is 0: Color has no missing
// components. Math that louis14 cannot evaluate is fallback.
func parseAlphaChannel(value string, fallback float64) (alpha float64, ok bool) {
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	alpha = fallback
	if number := ConsumeNumber(stream, ValueRangeAll); number != nil {
		alpha = number.ComputeValueInCanonicalUnit(initialConversionData())
	} else if percentage := ConsumePercent(stream, ValueRangeAll); percentage != nil {
		alpha = percentage.ComputeValueInCanonicalUnit(initialConversionData()) / 100
	} else if ConsumeIfIdent(stream, "none") {
		alpha = 0
	} else if category := (&mathTypeParser{stream: stream}).consumeMathFunction(); category != CalcNumber && category != CalcPercent {
		return 0, false
	}
	return colorClamp01(clampDouble(alpha)), stream.AtEnd()
}

// consumeColorMixFunction consumes the arguments of a color-mix() that names no
// colour space: css_parsing_utils::ConsumeColorMixFunction
// (core/css/properties/css_parsing_utils.cc:2213-2268 @
// feb46ee808abee961e9321277b70b55697d3f8ad),
// CSSColorMixValue::NormalizePercentages (core/css/css_color_mix_value.cc:22-59
// @ feb46ee8) and Color::FromColorMix, which mixes premultiplied colours
// (platform/graphics/color.cc:295-307 and :520-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consumeColorMixFunction(stream *CSSParserTokenStream, currentColor Color) (Color, bool) {
	consume := func(stream *CSSParserTokenStream) (Color, bool) { return consumeColor(stream, currentColor) }
	c1, p1, ok := consumeColorMixItem(stream, consume)
	if !ok || !ConsumeCommaIncludingWhitespace(stream) {
		return Color{}, false
	}
	c2, p2, ok := consumeColorMixItem(stream, consume)
	if !ok {
		return Color{}, false
	}
	switch {
	case p1 < 0 && p2 < 0:
		p1, p2 = 0.5, 0.5
	case p1 < 0:
		p1 = 1 - p2
	case p2 < 0:
		p2 = 1 - p1
	}
	alphaMultiplier := math.Min(p1+p2, 1)
	if alphaMultiplier == 0 {
		p1, p2 = 0.5, 0.5
	}
	// What each colour weighs, its alpha premultiplied.
	w1, w2 := c1.A*p1/(p1+p2), c2.A*p2/(p1+p2)
	alpha := w1 + w2
	if alpha == 0 {
		return Color{}, true
	}
	l1, a1, b1 := srgbToOKLab(float64(c1.R)/255, float64(c1.G)/255, float64(c1.B)/255)
	l2, a2, b2 := srgbToOKLab(float64(c2.R)/255, float64(c2.G)/255, float64(c2.B)/255)
	r, g, b := linearSRGBToSRGBClamped(oklabToLinearSRGB((l1*w1+l2*w2)/alpha, (a1*w1+a2*w2)/alpha, (b1*w1+b2*w2)/alpha))
	return Color{
		R: uint8(math.Round(r * 255)),
		G: uint8(math.Round(g * 255)),
		B: uint8(math.Round(b * 255)),
		A: alpha * alphaMultiplier,
	}, true
}

// consumeColorMixItem consumes an argument of color-mix(), <color> &&
// <percentage [0,100]>? (css_parsing_utils.cc:2182-2210 @
// feb46ee808abee961e9321277b70b55697d3f8ad), with the percentage of
// consumeColorMixPercentage.
func consumeColorMixItem(stream *CSSParserTokenStream, consume func(*CSSParserTokenStream) (Color, bool)) (c Color, percentage float64, ok bool) {
	start := stream.Save()
	if percentage, ok = consumeColorMixPercentage(stream); !ok {
		return Color{}, 0, false
	}
	percentageFirst := stream.Save() != start
	if c, ok = consume(stream); ok && !percentageFirst {
		percentage, ok = consumeColorMixPercentage(stream)
	}
	return c, percentage, ok
}

// consumeColorMixPercentage consumes the percentage at the head of the stream,
// if any, as a fraction: -1 when there is none or louis14 cannot evaluate it.
// Only a literal is invalid outside [0, 1]; math is clamped.
func consumeColorMixPercentage(stream *CSSParserTokenStream) (fraction float64, ok bool) {
	percentage := ConsumePercent(stream, ValueRangeAll)
	if percentage == nil {
		if !atMathFunction(stream) {
			return -1, true
		}
		category := (&mathTypeParser{stream: stream}).consumeMathFunction()
		return -1, category == CalcPercent
	}
	fraction = clampDouble(percentage.ComputeValueInCanonicalUnit(initialConversionData())) / 100
	clamped := colorClamp01(fraction)
	_, isLiteral := percentage.(*CSSNumericLiteralValue)
	return clamped, !isLiteral || fraction == clamped
}

// parseRelativeColor attempts to parse a CSS Color 5 §4 relative-color form
// `<func>(from <base> <c1> <c2> <c3> [/ <alpha>])`. Returns (color, true) on
// success; (_, false) if the input isn't a relative-color form. The `base`
// can be `currentcolor` (resolved via currentColor argument) or any color
// literal accepted by ParseColor.
//
// Component bindings per function (CSS Color 5 §4.1 "Resolving Components"):
//   - rgb / rgba — r, g, b (0..255, surfaced as 0..1 fractions of 255)
//   - hsl / hsla — h (deg), s (0..1), l (0..1)
//   - hwb — h (deg), w (0..1), b (0..1)
//   - lab — l (0..100), a, b (±125)
//   - lch — l (0..100), c (0..150), h (deg)
//   - oklab — l (0..1), a, b (±0.4)
//   - oklch — l (0..1), c (0..0.4), h (deg)
//   - color(<space> ...) — r, g, b (0..1) for RGB-like spaces; x, y, z for xyz-*
//
// Each remaining token is either the bound identifier (which substitutes the
// base component's value) or a literal number / percentage / angle. The
// resulting concrete color expression is fed back through ParseColor so the
// percent semantics and gamut mapping match the absolute-form path exactly.
func parseRelativeColor(colorStr string, currentColor Color) (Color, bool) {
	absolute, isRelative := absoluteFormOfRelativeColor(colorStr, currentColor)
	if !isRelative {
		return Color{}, false
	}
	return ParseColor(absolute)
}

// absoluteFormOfRelativeColor returns the concrete color expression of a
// relative color, empty if its base is not a color. isRelative is false if
// colorStr does not have the form of one.
func absoluteFormOfRelativeColor(colorStr string, currentColor Color) (absolute string, isRelative bool) {
	lower := strings.ToLower(colorStr)
	openIdx := strings.Index(lower, "(")
	if openIdx <= 0 || !strings.HasSuffix(lower, ")") {
		return "", false
	}
	funcName := strings.TrimSpace(lower[:openIdx])
	inner := strings.TrimSpace(colorStr[openIdx+1 : len(colorStr)-1])

	// Must begin with `from <base>` (case-insensitive `from` keyword).
	innerLower := strings.ToLower(inner)
	if !strings.HasPrefix(innerLower, "from ") && !strings.HasPrefix(innerLower, "from\t") {
		return "", false
	}
	inner = strings.TrimSpace(inner[4:])

	// For `color()`, the next token is the color-space identifier; for the
	// other functional forms, the base color follows `from` directly.
	var space string
	if funcName == "color" {
		// Pattern: `<base> <space> c1 c2 c3 [/ alpha]`. The base may itself
		// be a function call with internal spaces (e.g. `rgb(1 2 3)`), so we
		// must skip balanced parens when locating the next whitespace.
		baseEnd := findTopLevelSpace(inner)
		if baseEnd < 0 {
			return "", false
		}
		baseStr := strings.TrimSpace(inner[:baseEnd])
		rest := strings.TrimSpace(inner[baseEnd:])
		spaceEnd := findTopLevelSpace(rest)
		if spaceEnd < 0 {
			return "", false
		}
		space = strings.ToLower(strings.TrimSpace(rest[:spaceEnd]))
		components := strings.TrimSpace(rest[spaceEnd:])
		return resolveRelativeComponents(funcName, space, baseStr, components, currentColor)
	}

	// rgb/hsl/hwb/lab/lch/oklab/oklch all have shape `<base> c1 c2 c3 [/ a]`.
	baseEnd := findTopLevelSpace(inner)
	if baseEnd < 0 {
		return "", false
	}
	baseStr := strings.TrimSpace(inner[:baseEnd])
	components := strings.TrimSpace(inner[baseEnd:])
	return resolveRelativeComponents(funcName, "", baseStr, components, currentColor)
}

// findTopLevelSpace returns the index of the first ASCII whitespace character
// in s that is NOT nested inside parentheses, or -1 if none.
func findTopLevelSpace(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ', '\t', '\n', '\r':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// resolveRelativeComponents materialises the base color, decomposes it into
// the named function's component bindings, then rebuilds the color string, for
// ParseColor, by substituting component identifiers with their literals.
func resolveRelativeComponents(funcName, space, baseStr, components string, currentColor Color) (absolute string, isRelative bool) {
	// Reject a function or colour space without a relative form before parsing
	// the base: the caller parses the base again as part of what else the value
	// may be, and that doubles the time at each nesting level.
	if _, ok := relativeComponentBindings(funcName, space, Color{}); !ok {
		return "", false
	}
	base, ok := ParseColorWithCurrentColor(baseStr, currentColor)
	if !ok {
		return "", true
	}

	// Decompose base color into the function's native components. Each entry
	// in compMap maps the bound identifier (e.g. "r" / "l" / "h") to its
	// formatted literal in the syntax that ParseColor expects (e.g. "0.5",
	// "120deg"). Alpha is bound as "alpha" via the slash position; we surface
	// the base alpha for the slash-substitution case.
	compMap, _ := relativeComponentBindings(funcName, space, base)

	return substituteRelativeComponents(funcName, space, components, compMap), true
}

// relativeComponentBindings returns a map from component identifier (lowercase
// single letter or `alpha`) to its serialised literal for the given
// function/space, sourced from the base color. The output literals are in the
// syntax the absolute form accepts (numbers for fractions, "<n>deg" for
// angles, none for a powerless hue) so the substituted string round-trips through ParseColor.
func relativeComponentBindings(funcName, space string, base Color) (map[string]string, bool) {
	r := float64(base.R) / 255.0
	g := float64(base.G) / 255.0
	b := float64(base.B) / 255.0
	alpha := fmt.Sprintf("%g", base.A)

	switch funcName {
	case "rgb", "rgba":
		return map[string]string{
			"r":     fmt.Sprintf("%d", base.R),
			"g":     fmt.Sprintf("%d", base.G),
			"b":     fmt.Sprintf("%d", base.B),
			"alpha": alpha,
		}, true
	case "hsl", "hsla":
		h, s, l := rgbToHSL(r, g, b)
		return map[string]string{
			"h":     relativeHue(h, s == 0),
			"s":     fmt.Sprintf("%g%%", s*100),
			"l":     fmt.Sprintf("%g%%", l*100),
			"alpha": alpha,
		}, true
	case "hwb":
		hue, w, bl := sRGBToHWB(r, g, b)
		return map[string]string{
			"h":     relativeHue(hue, w+bl >= 1),
			"w":     fmt.Sprintf("%g%%", w*100),
			"b":     fmt.Sprintf("%g%%", bl*100),
			"alpha": alpha,
		}, true
	case "lab":
		// sRGB → linear → XYZ-D65 → Bradford → XYZ-D50 → Lab.
		L, a, bLab := srgbToLab(r, g, b)
		return map[string]string{
			"l":     fmt.Sprintf("%g", L),
			"a":     fmt.Sprintf("%g", a),
			"b":     fmt.Sprintf("%g", bLab),
			"alpha": alpha,
		}, true
	case "lch":
		L, C, h := sRGBToLCH(r, g, b)
		return map[string]string{
			"l":     fmt.Sprintf("%g", L),
			"c":     fmt.Sprintf("%g", C),
			"h":     relativeHue(h, C <= achromaticChromaThreshold),
			"alpha": alpha,
		}, true
	case "oklab":
		L, a, bLab := srgbToOKLab(r, g, b)
		return map[string]string{
			"l":     fmt.Sprintf("%g", L),
			"a":     fmt.Sprintf("%g", a),
			"b":     fmt.Sprintf("%g", bLab),
			"alpha": alpha,
		}, true
	case "oklch":
		L, C, h := labToLCH(srgbToOKLab(r, g, b))
		return map[string]string{
			"l":     fmt.Sprintf("%g", L),
			"c":     fmt.Sprintf("%g", C),
			"h":     relativeHue(h, C <= achromaticChromaThreshold),
			"alpha": alpha,
		}, true
	case "color":
		// Decompose sRGB into the requested predefined space's native
		// components. Only the RGB-like spaces and xyz-d50/d65 appear in the
		// failing reftests; for each we round-trip through XYZ-D65.
		lr := sRGBToLinear(r)
		lg := sRGBToLinear(g)
		lb := sRGBToLinear(b)
		// XYZ-D65 of base.
		x := 0.4124564*lr + 0.3575761*lg + 0.1804375*lb
		y := 0.2126729*lr + 0.7151522*lg + 0.0721750*lb
		z := 0.0193339*lr + 0.1191920*lg + 0.9503041*lb
		switch space {
		case "srgb":
			return map[string]string{
				"r":     fmt.Sprintf("%g", r),
				"g":     fmt.Sprintf("%g", g),
				"b":     fmt.Sprintf("%g", b),
				"alpha": alpha,
			}, true
		case "srgb-linear":
			return map[string]string{
				"r":     fmt.Sprintf("%g", lr),
				"g":     fmt.Sprintf("%g", lg),
				"b":     fmt.Sprintf("%g", lb),
				"alpha": alpha,
			}, true
		case "display-p3":
			// linear sRGB → XYZ-D65 → display-p3 (linear) → gamma.
			pr, pg, pb := xyzD65ToDisplayP3(x, y, z)
			return map[string]string{
				"r":     fmt.Sprintf("%g", linearToSRGB(pr)),
				"g":     fmt.Sprintf("%g", linearToSRGB(pg)),
				"b":     fmt.Sprintf("%g", linearToSRGB(pb)),
				"alpha": alpha,
			}, true
		case "a98-rgb":
			pr, pg, pb := xyzD65ToA98RGB(x, y, z)
			return map[string]string{
				"r":     fmt.Sprintf("%g", math.Pow(math.Max(0, pr), 256.0/563.0)),
				"g":     fmt.Sprintf("%g", math.Pow(math.Max(0, pg), 256.0/563.0)),
				"b":     fmt.Sprintf("%g", math.Pow(math.Max(0, pb), 256.0/563.0)),
				"alpha": alpha,
			}, true
		case "rec2020":
			pr, pg, pb := xyzD65ToRec2020Linear(x, y, z)
			return map[string]string{
				"r":     fmt.Sprintf("%g", rec2020LinearToGamma(pr)),
				"g":     fmt.Sprintf("%g", rec2020LinearToGamma(pg)),
				"b":     fmt.Sprintf("%g", rec2020LinearToGamma(pb)),
				"alpha": alpha,
			}, true
		case "prophoto-rgb":
			xd50, yd50, zd50 := bradfordD65ToD50(x, y, z)
			pr, pg, pb := xyzD50ToProphotoRGBLinear(xd50, yd50, zd50)
			return map[string]string{
				"r":     fmt.Sprintf("%g", prophotoLinearToGamma(pr)),
				"g":     fmt.Sprintf("%g", prophotoLinearToGamma(pg)),
				"b":     fmt.Sprintf("%g", prophotoLinearToGamma(pb)),
				"alpha": alpha,
			}, true
		case "xyz-d50":
			xd50, yd50, zd50 := bradfordD65ToD50(x, y, z)
			return map[string]string{
				"x":     fmt.Sprintf("%g", xd50),
				"y":     fmt.Sprintf("%g", yd50),
				"z":     fmt.Sprintf("%g", zd50),
				"alpha": alpha,
			}, true
		case "xyz", "xyz-d65":
			// `xyz` is an alias for `xyz-d65` per CSS Color 4 §10.
			return map[string]string{
				"x":     fmt.Sprintf("%g", x),
				"y":     fmt.Sprintf("%g", y),
				"z":     fmt.Sprintf("%g", z),
				"alpha": alpha,
			}, true
		}
	}
	return nil, false
}

// relativeHue returns the literal of the hue of a base color: none if it is
// powerless, as Color::ConvertToColorSpaceForInterpolation makes it for
// StyleColor::UnresolvedRelativeColor::Resolve (core/css/style_color.cc:421-439 @
// feb46ee808abee961e9321277b70b55697d3f8ad; it is 0 in :373-393 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func relativeHue(hue float64, powerless bool) string {
	if powerless {
		return "none"
	}
	return fmt.Sprintf("%gdeg", hue)
}

// substituteRelativeComponents replaces bound component identifiers (whole
// tokens like `r`, `l`, `h`) inside the components string with their
// literals from compMap, leaving literal numbers/percentages/angles and
// `none` untouched. Returns the rebuilt absolute-form color string ready for
// ParseColor.
func substituteRelativeComponents(funcName, space, components string, compMap map[string]string) string {
	// Split on top-level whitespace and `/`, keeping the slash as a separator.
	tokens := splitRelativeTokens(components)
	for i, tok := range tokens {
		if v, ok := compMap[strings.ToLower(tok)]; ok {
			tokens[i] = v
		}
	}
	var inner strings.Builder
	if funcName == "color" {
		inner.WriteString(space)
		inner.WriteByte(' ')
	}
	inner.WriteString(strings.Join(tokens, " "))
	return funcName + "(" + inner.String() + ")"
}

// splitRelativeTokens splits a relative-color component list on whitespace
// and `/`, preserving `/` as its own token. Tokens may themselves contain
// parens (e.g. `calc(...)`); balance is tracked so internal whitespace
// doesn't split a calc expression.
func splitRelativeTokens(s string) []string {
	var tokens []string
	depth := 0
	start := 0
	flush := func(end int) {
		if end > start {
			t := strings.TrimSpace(s[start:end])
			if t != "" {
				tokens = append(tokens, t)
			}
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ', '\t', '\n', '\r':
			if depth == 0 {
				flush(i)
				start = i + 1
			}
		case '/':
			if depth == 0 {
				flush(i)
				tokens = append(tokens, "/")
				start = i + 1
			}
		}
	}
	flush(len(s))
	return tokens
}

// srgbToLab converts gamma-encoded sRGB [0,1] to CIE Lab (L 0..100, a/b ±125).
// Used by relative-color decomposition; pairs with labToRGB in colorspace.go.
func srgbToLab(r, g, b float64) (float64, float64, float64) {
	lr := sRGBToLinear(r)
	lg := sRGBToLinear(g)
	lb := sRGBToLinear(b)
	// linear sRGB → XYZ D65.
	x := 0.4124564*lr + 0.3575761*lg + 0.1804375*lb
	y := 0.2126729*lr + 0.7151522*lg + 0.0721750*lb
	z := 0.0193339*lr + 0.1191920*lg + 0.9503041*lb
	// Bradford D65 → D50.
	xd, yd, zd := bradfordD65ToD50(x, y, z)
	// Normalise by D50 reference white.
	const xn, yn, zn = 0.96422, 1.0, 0.82521
	fx := labFInv(xd / xn)
	fy := labFInv(yd / yn)
	fz := labFInv(zd / zn)
	L := 116*fy - 16
	a := 500 * (fx - fy)
	bLab := 200 * (fy - fz)
	return L, a, bLab
}

// labFInv is the forward CIE Lab transfer function f (the inverse of labF in
// colorspace.go). Named `Inv` because it's the inverse of the `labF` used in
// the Lab→XYZ direction.
func labFInv(t float64) float64 {
	const delta = 6.0 / 29.0
	if t > delta*delta*delta {
		return math.Cbrt(t)
	}
	return t/(3*delta*delta) + 4.0/29.0
}

// bradfordD65ToD50 is the inverse of bradfordD50ToD65 in colorspace.go.
func bradfordD65ToD50(x, y, z float64) (float64, float64, float64) {
	x2 := 1.0479298208405488*x + 0.022946793341019088*y + -0.05019222954313557*z
	y2 := 0.029627815688159344*x + 0.990434484573249*y + -0.01707382502938514*z
	z2 := -0.009243058152591178*x + 0.015055144896577895*y + 0.7518742899580008*z
	return x2, y2, z2
}

// xyzD65ToDisplayP3 converts XYZ D65 to linear-light Display P3 via the
// inverse of the display-p3 → XYZ-D65 matrix.
func xyzD65ToDisplayP3(x, y, z float64) (float64, float64, float64) {
	r := 2.493497*x + -0.931384*y + -0.402711*z
	g := -0.829489*x + 1.762664*y + 0.023625*z
	b := 0.035846*x + -0.076172*y + 0.956885*z
	return r, g, b
}

// xyzD65ToA98RGB converts XYZ D65 to linear A98-RGB.
func xyzD65ToA98RGB(x, y, z float64) (float64, float64, float64) {
	r := 2.0415879*x + -0.5650070*y + -0.3447314*z
	g := -0.9692436*x + 1.8759675*y + 0.0415551*z
	b := 0.0134443*x + -0.1183624*y + 1.0151750*z
	return r, g, b
}

// xyzD65ToRec2020Linear converts XYZ D65 to linear Rec.2020.
func xyzD65ToRec2020Linear(x, y, z float64) (float64, float64, float64) {
	r := 1.7166512*x + -0.3556708*y + -0.2533663*z
	g := -0.6666844*x + 1.6164812*y + 0.0157685*z
	b := 0.0176399*x + -0.0427706*y + 0.9421031*z
	return r, g, b
}

// rec2020LinearToGamma applies the Rec.2020 transfer function to a linear-
// light value. Sign-preserving for out-of-gamut inputs.
func rec2020LinearToGamma(c float64) float64 {
	const alpha = 1.09929682680944
	const beta = 0.018053968510807
	abs := math.Abs(c)
	var enc float64
	if abs < beta {
		enc = 4.5 * abs
	} else {
		enc = alpha*math.Pow(abs, 0.45) - (alpha - 1)
	}
	if c < 0 {
		return -enc
	}
	return enc
}

// xyzD50ToProphotoRGBLinear converts XYZ D50 to linear ProPhoto-RGB.
func xyzD50ToProphotoRGBLinear(x, y, z float64) (float64, float64, float64) {
	r := 1.3457989731028281*x + -0.25558010007997534*y + -0.05110628506753401*z
	g := -0.5446224939028347*x + 1.5082327413132781*y + 0.02053603239147973*z
	b := 0.0*x + 0.0*y + 1.2119675456389454*z
	return r, g, b
}

// prophotoLinearToGamma applies the ProPhoto transfer function to a linear-
// light value. Sign-preserving. Threshold per CSS Color 4 §17.4: linear
// values below Et = 1/512 use a linear segment; above, the standard 1.8
// gamma. The inverse threshold (used by prophotoToLinear in colorspace.go)
// is 16 * Et = 1/32 in encoded-value space.
func prophotoLinearToGamma(c float64) float64 {
	const et = 1.0 / 512.0
	abs := math.Abs(c)
	var enc float64
	if abs < et {
		enc = abs * 16
	} else {
		enc = math.Pow(abs, 1.0/1.8)
	}
	if c < 0 {
		return -enc
	}
	return enc
}

// contrastColorFor returns white or black, whichever maximises the WCAG 2.x
// contrast ratio against base. Used by both the ParseColor and
// ParseColorWithCurrentColor dispatch paths for contrast-color().
// Mirrors Blink's ContrastColorForBackground @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func contrastColorFor(base Color) Color {
	// Compute WCAG relative luminance: linearise sRGB, then apply ITU
	// coefficients (WCAG 2.x §G17).
	lr := sRGBToLinear(float64(base.R) / 255)
	lg := sRGBToLinear(float64(base.G) / 255)
	lb := sRGBToLinear(float64(base.B) / 255)
	lum := 0.2126729*lr + 0.7151522*lg + 0.0721750*lb
	// Contrast ratio against white = 1.05/(lum+0.05).
	// Contrast ratio against black = (lum+0.05)/0.05.
	// White wins when lum < 0.179 (the crossover point).
	if lum < 0.179 {
		return Color{R: 255, G: 255, B: 255, A: 1.0}
	}
	return Color{R: 0, G: 0, B: 0, A: 1.0}
}

func ParseColor(colorStr string) (Color, bool) {
	colorStr = strings.TrimSpace(colorStr)

	if c, ok, isUnresolved := parseUnresolvedColorFunction(colorStr, Color{}); isUnresolved {
		return c, ok
	}

	// CSS Color 5 §4 relative-color form `<func>(from <base> ...)`. Only
	// resolvable here when the base is itself a literal color (not
	// `currentcolor`); the late-resolution path for currentColor lives in
	// paint_layer.go via ParseColorWithCurrentColor.
	if c, ok := parseRelativeColor(colorStr, Color{}); ok {
		return c, true
	}
	return parseNonRelativeColor(colorStr)
}

// computeColorMath replaces each math function among the arguments of colorStr, a
// colour function in lower case, by its value (ColorFunctionParser::ConsumeChannel,
// core/css/properties/css_color_function_parser.cc:123-165 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ok is false when louis14 cannot
// evaluate one.
func computeColorMath(colorStr string) (computed string, ok bool) {
	name, arguments, _ := strings.Cut(colorStr, "(")
	if !strings.Contains(arguments, "(") {
		return colorStr, true
	}
	if _, isColorFunction := colorFunctionChannels[name]; !isColorFunction && name != "color" {
		return colorStr, true
	}
	ok = true
	computed = replaceFunctions(colorStr, func(stream *CSSParserTokenStream) (string, bool) {
		if stream.Save() == 0 {
			return "", false // the colour function
		}
		if !atMathFunction(stream) {
			return consumeComponentText(stream), true
		}
		channel, unit := ConsumeNumber(stream, ValueRangeAll), ""
		if channel == nil {
			channel, unit = ConsumePercent(stream, ValueRangeAll), "%"
		}
		if channel == nil {
			ok = false
			return "", false
		}
		return formatNum(clampDouble(channel.ComputeValueInCanonicalUnit(initialConversionData()))) + unit, true
	})
	return computed, ok
}

// parseNonRelativeColor is ParseColor for a trimmed value that
// parseRelativeColor and parseUnresolvedColorFunction do not take. Its callers
// have tried them, and trying them again at every level of a nested colour
// would take exponential time.
func parseNonRelativeColor(colorStr string) (Color, bool) {
	// Reject quoted values — CSS color values are never strings
	if strings.HasPrefix(colorStr, "'") || strings.HasPrefix(colorStr, "\"") {
		return Color{}, false
	}

	colorStr = strings.ToLower(colorStr)
	if computed, ok := computeColorMath(colorStr); ok {
		colorStr = computed
	}

	// Handle transparent
	if colorStr == "transparent" {
		return Color{0, 0, 0, 0.0}, true
	}

	// Handle rgb() / rgba() format. CSS Color 4 §5.1 unifies the two —
	// both accept legacy comma form and modern slash-alpha form, and
	// `rgb()` may carry alpha.
	if (strings.HasPrefix(colorStr, "rgb(") || strings.HasPrefix(colorStr, "rgba(")) && strings.HasSuffix(colorStr, ")") {
		var values string
		if strings.HasPrefix(colorStr, "rgba(") {
			values = strings.TrimSuffix(strings.TrimPrefix(colorStr, "rgba("), ")")
		} else {
			values = strings.TrimSuffix(strings.TrimPrefix(colorStr, "rgb("), ")")
		}
		// Strip comments before splitting so `rgb(10,/* x */175,/* y */10)`
		// is treated as `rgb(10, 175, 10)`.
		values = StripComments(values)
		parts := strings.Split(values, ",")
		// CSS Color 4 §5.1 legacy comma form: the three RGB components must
		// be all <number> or all <percentage>; mixing rejects. Modern
		// space-separated form (§5.1, parseSpaceSeparatedRGB) permits any
		// mix. Mirrors Blink's ConsumeRGBParameters() which tracks the
		// expected component-type after the first one and fails on mismatch
		// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
		if (len(parts) == 3 || len(parts) == 4) && legacyRGBComponentsMixed(parts[:3]) {
			return Color{}, false
		}
		if len(parts) == 3 {
			r, rOK := parseRGBByte(parts[0])
			g, gOK := parseRGBByte(parts[1])
			b, bOK := parseRGBByte(parts[2])
			if rOK && gOK && bOK {
				return Color{r, g, b, 1.0}, true
			}
		} else if len(parts) == 4 {
			// Legacy comma form with alpha (Color 4 §5.1 allows `rgb()`
			// to carry alpha; `rgba()` is an alias).
			r, rOK := parseRGBByte(parts[0])
			g, gOK := parseRGBByte(parts[1])
			b, bOK := parseRGBByte(parts[2])
			a := parseAlpha(parts[3])
			if rOK && gOK && bOK {
				return Color{r, g, b, a}, true
			}
		} else if len(parts) == 1 {
			// Modern space-separated form: rgb(R G B) or rgb(R G B / A).
			if c, ok := parseSpaceSeparatedRGB(values); ok {
				return c, true
			}
		}
	}

	// Handle hsl()/hsla() format — CSS Color 4 §5.2.
	if (strings.HasPrefix(colorStr, "hsl(") || strings.HasPrefix(colorStr, "hsla(")) && strings.HasSuffix(colorStr, ")") {
		inner := colorStr
		if strings.HasPrefix(inner, "hsla(") {
			inner = strings.TrimSuffix(strings.TrimPrefix(inner, "hsla("), ")")
		} else {
			inner = strings.TrimSuffix(strings.TrimPrefix(inner, "hsl("), ")")
		}
		// Strip comments before form-detection so comments-as-separators
		// don't break the comma/space distinction.
		inner = StripComments(inner)
		if h, sat, l, a, ok := parseHSLArgs(inner); ok {
			return hslToColor(h, sat, l, a), true
		}
	}

	// Handle lab() format: lab(L a b) or lab(L a b / alpha) — CSS Color 4 §8.
	// L is <number 0..100> or <percentage 0%..100%>; a/b are <number ±125> or
	// <percentage ±100%> mapping to ±125. L is clamped to [0,100] per §13.
	if strings.HasPrefix(colorStr, "lab(") && strings.HasSuffix(colorStr, ")") {
		inner := colorStr[4 : len(colorStr)-1]
		parts, alpha := parseSpaceSeparatedColorArgs(inner)
		if len(parts) >= 3 {
			L := clampLab(parseLabComponent(parts[0], 100.0), 0, 100)
			a := parseLabComponent(parts[1], 125.0)
			bLab := parseLabComponent(parts[2], 125.0)
			r, g, b := labToRGB(L, a, bLab)
			return Color{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: alpha,
			}, true
		}
	}

	// Handle oklab() format: oklab(L a b) or oklab(L a b / alpha) — CSS Color 4 §8.
	// L is <number 0..1> or <percentage 0%..100%>; a/b are <number ±0.4> or
	// <percentage ±100%> mapping to ±0.4. L is clamped to [0,1] per §13.
	if strings.HasPrefix(colorStr, "oklab(") && strings.HasSuffix(colorStr, ")") {
		inner := colorStr[6 : len(colorStr)-1]
		parts, alpha := parseSpaceSeparatedColorArgs(inner)
		if len(parts) >= 3 {
			L := clampLab(parseLabComponent(parts[0], 1.0), 0, 1)
			a := parseLabComponent(parts[1], 0.4)
			bLab := parseLabComponent(parts[2], 0.4)
			r, g, b := oklabToSRGB(L, a, bLab)
			return Color{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: alpha,
			}, true
		}
	}

	// Handle oklch() format: oklch(L C H) or oklch(L C H / alpha) — CSS Color 4 §9.
	// L is <number 0..1> or <percentage 0%..100%>; C is <number 0..0.4> or
	// <percentage 0%..100%> mapping to 0..0.4; H is <angle> or <number> in degrees.
	// L is clamped to [0,1] per §13; negative C is clamped to 0.
	if strings.HasPrefix(colorStr, "oklch(") && strings.HasSuffix(colorStr, ")") {
		inner := colorStr[6 : len(colorStr)-1]
		parts, alpha := parseSpaceSeparatedColorArgs(inner)
		if len(parts) >= 3 {
			L := clampLab(parseLabComponent(parts[0], 1.0), 0, 1)
			C := math.Max(0, parseLabComponent(parts[1], 0.4))
			H := parseHueDegrees(parts[2])
			r, g, b := oklchToRGB(L, C, H)
			return Color{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: alpha,
			}, true
		}
	}

	// Handle lch() format: lch(L C H) or lch(L C H / alpha) — CSS Color 4 §9.
	// L is <number 0..100> or <percentage 0%..100%>; C is <number 0..150> or
	// <percentage 0%..100%> mapping to 0..150; H is <angle> or <number>.
	// L is clamped to [0,100] per §13; negative C is clamped to 0.
	if strings.HasPrefix(colorStr, "lch(") && strings.HasSuffix(colorStr, ")") {
		inner := colorStr[4 : len(colorStr)-1]
		parts, alpha := parseSpaceSeparatedColorArgs(inner)
		if len(parts) >= 3 {
			L := clampLab(parseLabComponent(parts[0], 100.0), 0, 100)
			C := math.Max(0, parseLabComponent(parts[1], 150.0))
			H := parseHueDegrees(parts[2])
			r, g, b := lchToRGB(L, C, H)
			return Color{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: alpha,
			}, true
		}
	}

	// Handle hwb() format: hwb(H W% B%) or hwb(H W% B% / alpha)
	// H is 0-360, W and B are percentages 0-100
	if strings.HasPrefix(colorStr, "hwb(") && strings.HasSuffix(colorStr, ")") {
		inner := colorStr[4 : len(colorStr)-1]
		parts, alpha := parseSpaceSeparatedColorArgs(inner)
		if len(parts) >= 3 {
			H := parseHueDegrees(parts[0])
			W := parseColorFloat01(parts[1], 100.0) * 100.0 // convert fraction to percentage
			B := parseColorFloat01(parts[2], 100.0) * 100.0
			r, g, b := hwbToRGB(H, W, B)
			return Color{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: alpha,
			}, true
		}
	}

	// Handle color() function: color(colorspace r g b [/ alpha])
	if strings.HasPrefix(colorStr, "color(") && strings.HasSuffix(colorStr, ")") {
		if r, g, b, a, ok := parseColorFunction(colorStr); ok {
			return Color{r, g, b, float64(a) / 255.0}, true
		}
	}

	// Handle color-mix() format: color-mix(in colorspace, color1 [pct%], color2 [pct%])
	if strings.HasPrefix(colorStr, "color-mix(") && strings.HasSuffix(colorStr, ")") {
		return parseColorMix(colorStr)
	}

	// Handle contrast-color() — CSS Color 5 §9.
	// Parses the single inner color argument, computes WCAG 2.x relative
	// luminance, and returns black or white whichever gives the higher
	// contrast ratio against that color.
	// Mirrors Blink's CSSColor::ContrastColor @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	if strings.HasPrefix(colorStr, "contrast-color(") && strings.HasSuffix(colorStr, ")") {
		inner := strings.TrimSpace(colorStr[len("contrast-color(") : len(colorStr)-1])
		base, ok := ParseColor(inner)
		if !ok {
			return Color{}, false
		}
		return contrastColorFor(base), true
	}

	// Try hex color first (#RGB, #RGBA, #RRGGBB, #RRGGBBAA per CSS Color 4 §5.2).
	// Mirrors Blink's CSSParserFastPaths::ParseColor() hex branch which accepts
	// 3/4/6/8 hex-digit forms @ third_party/blink/renderer/core/css/parser/
	// css_parser_fast_paths.cc::ParseColor (Chromium 4883d11f).
	if strings.HasPrefix(colorStr, "#") {
		hex := colorStr[1:]
		var r, g, b, a uint8

		switch len(hex) {
		case 3:
			// #RGB format - expand each nibble to a full byte
			n, _ := fmt.Sscanf(hex, "%1x%1x%1x", &r, &g, &b)
			if n != 3 {
				return Color{}, false
			}
			r = r*16 + r
			g = g*16 + g
			b = b*16 + b
			return Color{r, g, b, 1.0}, true
		case 4:
			// #RGBA format - expand each nibble to a full byte (alpha included)
			n, _ := fmt.Sscanf(hex, "%1x%1x%1x%1x", &r, &g, &b, &a)
			if n != 4 {
				return Color{}, false
			}
			r = r*16 + r
			g = g*16 + g
			b = b*16 + b
			a = a*16 + a
			return Color{r, g, b, float64(a) / 255.0}, true
		case 6:
			// #RRGGBB format
			n, _ := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b)
			if n != 3 {
				return Color{}, false
			}
			return Color{r, g, b, 1.0}, true
		case 8:
			// #RRGGBBAA format
			n, _ := fmt.Sscanf(hex, "%02x%02x%02x%02x", &r, &g, &b, &a)
			if n != 4 {
				return Color{}, false
			}
			return Color{r, g, b, float64(a) / 255.0}, true
		}
	}

	// CSS Color 4 §6.1 named colors. The canonical list of 148 color keywords
	// (147 distinct values + the "grey" spellings that alias the "gray" forms).
	// Mirrors Blink's `NamedColor` table in
	// third_party/blink/renderer/platform/graphics/color.cc (Chromium
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	if color, ok := namedColors[colorStr]; ok {
		return color, true
	}

	// CSS Color 4 §9 system colors (modern) and §10 deprecated aliases.
	// Aliases resolve to a modern name first, then to its RGB. Both paths
	// share the single `systemColors` map so deprecated → modern always
	// produces the same Color value as the modern keyword (the contract
	// the deprecated-sameas-* WPT reftests verify).
	//
	// Blink reference: `core/css/properties/longhands/color.cc`
	// `ColorPropertyFunctions::ApplyValue` resolves the keyword via
	// `ColorFromCSSValue` and then `WebThemeEngine::GetSystemColor`
	// (Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	if modern, ok := deprecatedSystemColorAliases[colorStr]; ok {
		colorStr = modern
	}
	if color, ok := systemColors[colorStr]; ok {
		return color, true
	}
	// The keywords of ResolveQuirkOrLinkOrFocusRingColor
	// (core/css/resolver/style_builder_converter.cc:170-184 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; core/css/css_value_keywords.json5:
	// 228-229 @ same SHA and @ feb46ee808abee961e9321277b70b55697d3f8ad). Every
	// link is unvisited.
	switch colorStr {
	case "-webkit-focus-ring-color":
		return focusRingColor, true
	case "-webkit-link":
		return systemColors["linktext"], true
	case "-webkit-activelink":
		return systemColors["activetext"], true
	}
	return Color{}, false
}

// focusRingColor is -webkit-focus-ring-color: LayoutTheme::FocusRingColor
// (core/layout/layout_theme.cc:913-916 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Chrome on Linux sets
// through renderer preferences to #101010
// (chrome/browser/renderer_preferences_util.cc:114-115, same SHA). A profile
// using the GTK system theme would take the theme's focus color instead.
var focusRingColor = Color{R: 0x10, G: 0x10, B: 0x10, A: 1}

// Phase 6: Text rendering helpers

// GetFontSize returns the *computed* (specified) font-size in pixels — the
// post-cascade value, BEFORE the `font-size-adjust` used-size adjustment.
// CSS box geometry (em-based margins, line-height, ch unit base, …) resolves
// against this value per Blink's observed behavior: only glyph rendering
// scales to the used size, while line boxes, margins, and inherited
// em resolution stay anchored to the specified size. Mirrors Blink's
// `FontDescription::SpecifiedSize()` at
// third_party/blink/renderer/platform/fonts/font_description.h @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// The cascade stores font-size as px (convertFontSize), keywords included;
// a font-size set outside the cascade is read context-free (em = rem =
// 16px, no viewport), and an unparseable one, a keyword there too, is
// initialFontSize. The result is clamped to
// maximumAllowedFontSize, as Blink's FontBuilder::SetSize clamps the specified
// size (core/css/resolver/font_builder.cc:284 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (s *Style) GetFontSize() float64 {
	val, ok := s.Get("font-size")
	if !ok {
		return initialFontSize
	}
	if size, ok := ParseLength(val); ok {
		return math.Min(size, maximumAllowedFontSize)
	}
	return initialFontSize
}

const (
	// initialFontSize is font-size's initial value, medium
	// (FontSizeFunctions::InitialKeywordSize, core/css/font_size_functions.h:75
	// @ 5992657f556bcd9d207a4aca187488462f027cab), for every family but the
	// generic monospace, whose medium is defaultFixedFontSize: Blink's
	// default_font_size (public/common/web_preferences/web_preferences.h:59
	// @ feb46ee808abee961e9321277b70b55697d3f8ad and
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	initialFontSize = 16.0
	// maximumAllowedFontSize caps the computed font-size. Mirrors
	// kMaximumAllowedFontSize (core/style/computed_style_constants.h:487 @
	// 5992657f556bcd9d207a4aca187488462f027cab).
	maximumAllowedFontSize = 10000.0
	// maxRasterizedFontSize caps the used font-size that glyphs are shaped and
	// rasterized at, guarding against out-of-memory glyph rasters; em / rem
	// geometry keeps the computed size. No Blink analog: louis14's raster
	// guard (it formerly capped the computed size, which leaked into em
	// lengths).
	maxRasterizedFontSize = 500.0
)

// GetUsedFontSize returns the *used* font-size in pixels — the specified
// size with CSS Fonts 5 §1.7 `font-size-adjust` applied. Returns
// [GetFontSize] when font-size-adjust is `none` or no font has been built
// for the style (Style.UpdateFont populates UsedFontSize). Glyph rasterization
// and text shaping should pass this value to the shaper; box geometry
// stays on [GetFontSize] (see that accessor's contract).
//
// Mirrors Blink's `FontDescription::EffectiveSize()` in
// third_party/blink/renderer/platform/fonts/font_description.cc @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f, called from
// `Font::DrawText` to source the shaper's font size.
//
// The result is capped at maxRasterizedFontSize.
func (s *Style) GetUsedFontSize() float64 {
	if s.UsedFontSizeSet {
		return math.Min(s.UsedFontSize, maxRasterizedFontSize)
	}
	return math.Min(s.GetFontSize(), maxRasterizedFontSize)
}

// GetColor returns the text color (default: black)
func (s *Style) GetColor() Color {
	if colorStr, ok := s.Get("color"); ok {
		if color, ok := ParseColor(colorStr); ok {
			return color
		}
	}
	return Color{0, 0, 0, 1.0} // Default to black
}

// ResolvedColor resolves a <color> value against this style's currentColor
// (its computed color): currentcolor itself, and color functions that
// reference it (color-mix(), relative colors, contrast-color(),
// light-dark()), resolve at use time. Mirrors ComputedStyle::ResolvedColor
// (core/style/computed_style.cc:2632-2638 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) → StyleColor::Resolve
// (core/css/style_color.cc:463-493 @ same SHA).
func (s *Style) ResolvedColor(val string) (Color, bool) {
	return ParseColorWithCurrentColor(val, s.GetColor())
}

// VisitedDependentColor returns the used value of a <color> property whose
// initial value is currentcolor: the property resolved against
// currentColorFor(property), or that color when unset or unparseable. Mirrors
// ComputedStyle::VisitedDependentColor (core/style/computed_style.cc:2506-2514
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no :visited
// colors, so the unvisited color is always the result.
func (s *Style) VisitedDependentColor(property string) Color {
	currentColor := s.currentColorFor(property)
	if v, ok := s.Get(property); ok {
		if c, ok := ParseColorWithCurrentColor(v, currentColor); ok {
			return c
		}
	}
	return currentColor
}

// currentColorFor returns what currentcolor means in the given <color>
// property: the element's color, but a fixed light gray in the color of a
// border side with a three-dimensional style, except on the table display
// types. getComputedStyle still reports the element's color. Mirrors
// ComputedStyleUtils::BorderSideColor (core/css/properties/
// computed_style_utils.cc:210-236 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :220-245 @ feb46ee808abee961e9321277b70b55697d3f8ad, where the table
// exception no longer has a runtime flag).
func (s *Style) currentColorFor(property string) Color {
	switch property {
	case "border-top-color", "border-right-color", "border-bottom-color", "border-left-color":
		switch s.getBorderStyleSide(strings.TrimSuffix(property, "color") + "style") {
		case BorderStyleInset, BorderStyleOutset, BorderStyleRidge, BorderStyleGroove:
			if !isDisplayTableType(s.GetDisplay()) {
				return Color{238, 238, 238, 1}
			}
		}
	}
	return s.GetColor()
}

// isDisplayTableType reports whether display is a table or a part of one.
// Mirrors ComputedStyle::IsDisplayTableType (core/style/computed_style.h:
// 2761-2771 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isDisplayTableType(display DisplayType) bool {
	switch display {
	case DisplayTable, DisplayInlineTable, DisplayTableRowGroup,
		DisplayTableHeaderGroup, DisplayTableFooterGroup, DisplayTableRow,
		DisplayTableColumnGroup, DisplayTableColumn, DisplayTableCell,
		DisplayTableCaption:
		return true
	}
	return false
}

// Phase 5: Float layout helpers

// FloatType represents the float property value
type FloatType string

const (
	FloatNone  FloatType = "none"
	FloatLeft  FloatType = "left"
	FloatRight FloatType = "right"
)

// IsFloating reports whether float computes to anything but none; the
// direction does not affect that. Mirrors ComputedStyle::IsFloating
// (style/computed_style.h:1513 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsFloating() bool {
	return s.Floating(DirectionLTR) != FloatNone
}

// Floating returns the physical float side, with inline-start and inline-end
// resolved against the containing block's direction. Mirrors
// ComputedStyle::Floating(TextDirection cb_direction)
// (style/computed_style.h:1520-1530 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The keyword matches ASCII case-insensitively, as CssValueKeywordID does.
func (s *Style) Floating(cbDirection Direction) FloatType {
	val, _ := s.Get("float")
	switch asciiToLower(val) {
	case "left":
		return FloatLeft
	case "right":
		return FloatRight
	case "inline-start":
		if cbDirection == DirectionRTL {
			return FloatRight
		}
		return FloatLeft
	case "inline-end":
		if cbDirection == DirectionRTL {
			return FloatLeft
		}
		return FloatRight
	}
	return FloatNone
}

// ClearType represents the clear property value
type ClearType string

const (
	ClearNone  ClearType = "none"
	ClearLeft  ClearType = "left"
	ClearRight ClearType = "right"
	ClearBoth  ClearType = "both"
)

// Clear returns the physical clear value, with inline-start and inline-end
// resolved against the containing block's direction. Mirrors
// ComputedStyle::Clear(TextDirection cb_direction)
// (style/computed_style.h:1609-1620 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The keyword matches ASCII case-insensitively, as CssValueKeywordID does.
func (s *Style) Clear(cbDirection Direction) ClearType {
	val, _ := s.Get("clear")
	switch asciiToLower(val) {
	case "left":
		return ClearLeft
	case "right":
		return ClearRight
	case "both":
		return ClearBoth
	case "inline-start":
		if cbDirection == DirectionRTL {
			return ClearRight
		}
		return ClearLeft
	case "inline-end":
		if cbDirection == DirectionRTL {
			return ClearLeft
		}
		return ClearRight
	}
	return ClearNone
}

// Phase 6 Enhancements: Text styling

// TextAlign represents the text-align property value
type TextAlign string

const (
	TextAlignLeft   TextAlign = "left"
	TextAlignCenter TextAlign = "center"
	TextAlignRight  TextAlign = "right"
)

// GetTextAlign returns the text-align value (default: left)
func (s *Style) GetTextAlign() TextAlign {
	if align, ok := s.Get("text-align"); ok {
		switch align {
		case "center":
			return TextAlignCenter
		case "right":
			return TextAlignRight
		}
	}
	return TextAlignLeft
}

// GetTextAlignLast returns the text-align-last value (default: "auto").
// Controls alignment of the last line (or a line before a forced break).
func (s *Style) GetTextAlignLast() string {
	v, _ := s.Get("text-align-last")
	v = strings.TrimSpace(strings.ToLower(v))
	switch v {
	case "left", "right", "center", "justify", "start", "end":
		return v
	default:
		return "auto"
	}
}

// Direction represents the CSS direction property
type Direction string

const (
	DirectionLTR Direction = "ltr"
	DirectionRTL Direction = "rtl"
)

// GetDirection returns the direction value (default: ltr)
func (s *Style) GetDirection() Direction {
	if dir, ok := s.Get("direction"); ok {
		if dir == "rtl" {
			return DirectionRTL
		}
	}
	return DirectionLTR
}

// FontWeight represents the font-weight property value
type FontWeight string

const (
	FontWeightNormal FontWeight = "normal"
	FontWeightBold   FontWeight = "bold"
)

// GetFontWeight returns the font-weight value (default: normal)
func (s *Style) GetFontWeight() FontWeight {
	if weight, ok := s.Get("font-weight"); ok {
		switch weight {
		case "bold", "700", "800", "900":
			return FontWeightBold
		}
	}
	return FontWeightNormal
}

// FontStyle represents the font-style property value
type FontStyle string

const (
	FontStyleNormal FontStyle = "normal"
	FontStyleItalic FontStyle = "italic"
)

// GetFontStyle returns the font-style value (default: normal)
func (s *Style) GetFontStyle() FontStyle {
	if style, ok := s.Get("font-style"); ok {
		switch style {
		case "italic", "oblique":
			return FontStyleItalic
		}
	}
	return FontStyleNormal
}

// fontVariantKeywords returns the value of prop, a font-variant-* longhand
// made of keywords, lower-case, normal when not set. A declared value is
// stored lower-case (consumeFontVariantLonghand), but one substituted from
// var() is not parsed again.
func (s *Style) fontVariantKeywords(prop string) string {
	v, _ := s.Get(prop)
	if v = asciiToLower(strings.TrimSpace(v)); v != "" {
		return v
	}
	return "normal"
}

// GetFontVariantCaps returns the font-variant-caps value (default: normal).
func (s *Style) GetFontVariantCaps() string {
	return s.fontVariantKeywords("font-variant-caps")
}

// FontVariantPosition enumerates the font-variant-position values: Blink's
// FontDescription::FontVariantPosition (platform/fonts/font_description.h:
// 122-126 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type FontVariantPosition string

const (
	FontVariantPositionNormal FontVariantPosition = "normal"
	FontVariantPositionSub    FontVariantPosition = "sub"
	FontVariantPositionSuper  FontVariantPosition = "super"
)

// GetFontVariantPosition returns the font-variant-position value (CSS Fonts
// 4 §6.5; initial: normal).
func (s *Style) GetFontVariantPosition() FontVariantPosition {
	switch v := FontVariantPosition(s.fontVariantKeywords("font-variant-position")); v {
	case FontVariantPositionSub, FontVariantPositionSuper:
		return v
	}
	return FontVariantPositionNormal
}

// GetFontVariantNumeric returns the font-variant-numeric value (default: normal).
func (s *Style) GetFontVariantNumeric() string {
	return s.fontVariantKeywords("font-variant-numeric")
}

// InitialLetterValue holds the parsed initial-letter property.
type InitialLetterValue struct {
	Size  float64 // how many lines tall
	Sink  int     // how many lines to sink (default = floor(Size); 1 for raise)
	Raise bool    // true when the `raise` keyword is used (top-aligned)
	Set   bool    // true if initial-letter is specified
}

// GetInitialLetter parses the initial-letter property per CSS Inline Layout 3
// §7.3 (https://drafts.csswg.org/css-inline/#initial-letter-property).
//
// Grammar: `normal | [ <number> <integer>? ] | [ <number> && [ drop | raise ] ]`
//
// <number> (Size) is the number of lines the initial letter spans. The second
// component is either an explicit integer sink count, or one of the keywords
// `drop` / `raise`. Per Blink StyleInitialLetter (style_initial_letter.cc @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f): a bare number and `drop` both
// default the sink to floor(size); `raise` forces sink=1 (the letter is raised
// so its top aligns with the first line and surrounding text is pushed below).
// The keyword may appear on either side of the number (the `&&` combinator).
func (s *Style) GetInitialLetter() InitialLetterValue {
	v, ok := s.Get("initial-letter")
	if !ok {
		return InitialLetterValue{}
	}
	v = strings.TrimSpace(v)
	if v == "" || v == "normal" {
		return InitialLetterValue{}
	}

	// After <number>, the grammar has two mutually exclusive forms:
	// `<number> <integer>?` (optional explicit sink, no keyword) or
	// `<number> && [drop|raise]?` (optional keyword, no explicit sink). So an
	// explicit integer sink and a drop/raise keyword cannot co-occur, at most
	// one keyword is allowed, and the sink must be a positive integer. Any
	// other combination is an invalid declaration and is ignored (→ normal).
	var size float64
	haveSize := false
	var sinkInt int
	haveSink := false
	raise := false
	drop := false
	for _, part := range strings.Fields(v) {
		switch strings.ToLower(part) {
		case "drop":
			if drop || raise || haveSink {
				return InitialLetterValue{}
			}
			drop = true
			continue
		case "raise":
			if drop || raise || haveSink {
				return InitialLetterValue{}
			}
			raise = true
			continue
		}
		// Numeric token: the first is Size (a <number>), a later one is the
		// explicit integer <sink>.
		if !haveSize {
			f, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return InitialLetterValue{}
			}
			size = f
			haveSize = true
		} else if i, err := strconv.Atoi(part); err == nil {
			if haveSink || drop || raise || i <= 0 {
				return InitialLetterValue{}
			}
			sinkInt = i
			haveSink = true
		} else {
			return InitialLetterValue{}
		}
	}
	if !haveSize || size <= 0 {
		return InitialLetterValue{}
	}

	// Sink defaults to floor(size) (bare number / `drop`); `raise` forces sink=1;
	// an explicit integer sink overrides. The three are mutually exclusive.
	sink := int(math.Floor(size))
	switch {
	case haveSink:
		sink = sinkInt
	case raise:
		sink = 1
	}
	return InitialLetterValue{Size: size, Sink: sink, Raise: raise, Set: true}
}

// GetFontVariantLigatures returns the font-variant-ligatures value.
// Default is "normal" (standard ligatures enabled).
func (s *Style) GetFontVariantLigatures() string {
	return s.fontVariantKeywords("font-variant-ligatures")
}

// GetFontVariantEastAsian returns the font-variant-east-asian value per
// CSS Fonts 4 §6.5. Grammar: `normal | [ <east-asian-variant-values> ||
// <east-asian-width-values> || ruby ]`, where east-asian-variant-values is
// one of `jis78 | jis83 | jis90 | jis04 | simplified | traditional` and
// east-asian-width-values is one of `full-width | proportional-width`.
//
// Mirrors Blink's font_variant_east_asian.cc parser
// (third_party/blink/renderer/core/css/properties/longhands/
// font_variant_east_asian.cc) at Chromium SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. text.GetFontFeatures maps each
// keyword to its OpenType feature.
func (s *Style) GetFontVariantEastAsian() string {
	return s.fontVariantKeywords("font-variant-east-asian")
}

// GetFontVariantAlternates returns the font-variant-alternates value per
// CSS Fonts 4 §6.6. Accepts `normal | historical-forms` plus functional
// notations: `stylistic(<name>)`, `styleset(<name>#)`,
// `character-variant(<name>#)`, `swash(<name>)`, `ornaments(<name>)`,
// `annotation(<name>)`. Named values are resolved at paint time via
// `@font-feature-values` rules (CSS Fonts 4 §11.4).
//
// Mirrors Blink's css_font_variant_alternates_value.cc parser at Chromium
// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. The OT-tag emission
// happens in [fontVariantAlternatesFeatures] in pkg/render/paint_layer.go.
func (s *Style) GetFontVariantAlternates() string {
	v, _ := s.Get("font-variant-alternates")
	v = strings.TrimSpace(v) // Don't lower-case: name args inside parens are case-sensitive.
	if v == "" {
		return "normal"
	}
	return v
}

// FontKerning enumerates the three CSS Fonts 4 §6.2 font-kerning values.
// Mirrors Blink's FontDescription::Kerning enum
// (third_party/blink/renderer/platform/fonts/font_description.h, kAuto/kNormal/kNone
// at Chromium SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
type FontKerning string

const (
	FontKerningAuto   FontKerning = "auto"
	FontKerningNormal FontKerning = "normal"
	FontKerningNone   FontKerning = "none"
)

// GetFontKerning returns the font-kerning property value.
// Per CSS Fonts 4 §6.2 the default is `auto`, which UAs implement as
// `normal` for proportional fonts (HarfBuzz default = kern on). Only the
// explicit `none` keyword has observable effect in louis14 today; it pushes
// `kern=0`/`vkrn=0` into the shaper feature list.
func (s *Style) GetFontKerning() FontKerning {
	v, _ := s.Get("font-kerning")
	switch strings.TrimSpace(strings.ToLower(v)) {
	case string(FontKerningNone):
		return FontKerningNone
	case string(FontKerningNormal):
		return FontKerningNormal
	default:
		return FontKerningAuto
	}
}

// FontSynthesisStyleValue enumerates the three CSS Fonts 4 §6.6
// font-synthesis-style values. Blink at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f
// has only `auto` / `none` (FontSynthesisStyle enum in font_description.h);
// `oblique-only` is louis14-only (no Blink analog at this SHA) and is
// implemented per spec directly:
//
//	auto         — UA may synthesize via 12° skew AND substitute italic↔oblique
//	               at the matcher.
//	none         — UA may NOT synthesize via skew. Substitution still allowed.
//	oblique-only — UA may synthesize via skew on an oblique face, but may NOT
//	               substitute italic↔oblique at the matcher. Italic request +
//	               only-oblique family → falls through to normal face.
type FontSynthesisStyleValue int

const (
	FontSynthesisStyleAuto FontSynthesisStyleValue = iota
	FontSynthesisStyleNone
	FontSynthesisStyleObliqueOnly
)

// SkewAllowed reports whether the UA may synthesize italic via 12° skew on a
// non-italic face under this policy. Both `auto` and `oblique-only` permit
// skew synthesis (the spec gates skew application on whether the active face
// is oblique-capable, separately from matcher fallback). `none` forbids skew.
func (v FontSynthesisStyleValue) SkewAllowed() bool {
	return v != FontSynthesisStyleNone
}

// FontSynthesis enumerates which synthesis types the UA is permitted to apply.
// `Weight`, `SmallCaps`, and `Position` are `true` when the corresponding
// longhand resolves to `auto` and `false` for `none`, mirroring Blink's
// two-valued `Synthesis*` flag accessors at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. `Style` carries the three-valued
// CSS Fonts 4 enum (Blink has no analog at this SHA — see
// FontSynthesisStyleValue).
type FontSynthesis struct {
	Weight    bool
	Style     FontSynthesisStyleValue
	SmallCaps bool
	Position  bool
}

// GetFontSynthesis returns which font-synthesis aspects the UA may apply, per
// CSS Fonts 4 §6.6. `font-synthesis-weight`/`-small-caps`/`-position` are
// `auto`|`none` (initial `auto`); `font-synthesis-style` is
// `auto`|`none`|`oblique-only` (initial `auto`).
// Reads the four longhands populated by `expandFontSynthesisShorthand`;
// falls back to the initial value for any longhand not set on this style
// (which happens for the root element when no font-synthesis rule applied —
// inheritance brings the resolved value down to children).
func (s *Style) GetFontSynthesis() FontSynthesis {
	readBool := func(prop string) bool {
		v, ok := s.Get(prop)
		if !ok {
			return true // initial: auto → allowed
		}
		return strings.TrimSpace(strings.ToLower(v)) != "none"
	}
	style := FontSynthesisStyleAuto
	if v, ok := s.Get("font-synthesis-style"); ok {
		switch strings.TrimSpace(strings.ToLower(v)) {
		case "none":
			style = FontSynthesisStyleNone
		case "oblique-only":
			style = FontSynthesisStyleObliqueOnly
		}
	}
	return FontSynthesis{
		Weight:    readBool("font-synthesis-weight"),
		Style:     style,
		SmallCaps: readBool("font-synthesis-small-caps"),
		Position:  readBool("font-synthesis-position"),
	}
}

// FontSizeAdjustMetric identifies which font metric `font-size-adjust` is
// keyed off of. Mirrors Blink's `FontSizeAdjust::Metric` enum in
// third_party/blink/renderer/platform/fonts/font_size_adjust.h at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Default is ex-height.
type FontSizeAdjustMetric int

const (
	FontSizeAdjustExHeight  FontSizeAdjustMetric = iota // x-height / font-size (default)
	FontSizeAdjustCapHeight                             // cap-height / font-size
	FontSizeAdjustChWidth                               // 0-glyph advance width / font-size
	FontSizeAdjustIcWidth                               // 水-glyph advance width / font-size
	FontSizeAdjustIcHeight                              // 水-glyph advance height / font-size
)

// FontSizeAdjust is the typed CSS Fonts 5 §1.7 `font-size-adjust` value.
// Grammar: `none | [ ex-height | cap-height | ch-width | ic-width | ic-height ]?
// [ from-font | <number> ]`.
//
//   - None=true: property is `none` or unset; no adjustment applied.
//   - FromFont=true: the number is the primary font's aspect value, not yet
//     known. Building the style's font replaces the property with that number
//     (Style.UpdateFont), so it stays only where no font was measured.
//   - Otherwise a font is used at
//     computed_size * (Value / its aspect value for Metric).
type FontSizeAdjust struct {
	None     bool
	FromFont bool
	Metric   FontSizeAdjustMetric
	Value    float64
}

// IsActive reports whether there is a number to size fonts with: not for
// `none`, nor for a `from-font` that no font has resolved.
func (a FontSizeAdjust) IsActive() bool {
	return !a.None && !a.FromFont
}

// fontSizeAdjustMetricNames are the keywords of the metrics.
var fontSizeAdjustMetricNames = [...]string{
	FontSizeAdjustExHeight:  "ex-height",
	FontSizeAdjustCapHeight: "cap-height",
	FontSizeAdjustChWidth:   "ch-width",
	FontSizeAdjustIcWidth:   "ic-width",
	FontSizeAdjustIcHeight:  "ic-height",
}

// computedValue serializes an adjust with a number: the number, after the
// metric's keyword unless that is the default, ex-height
// (ComputedStyleUtils::ValueForFontSizeAdjust,
// core/css/properties/computed_style_utils.cc:1067 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1109 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (a FontSizeAdjust) computedValue() string {
	if a.Metric == FontSizeAdjustExHeight {
		return formatCSSNumber(a.Value)
	}
	return fontSizeAdjustMetricNames[a.Metric] + " " + formatCSSNumber(a.Value)
}

// GetFontSizeAdjust parses the computed `font-size-adjust` value into the
// typed form. Returns `{None: true}` for unset or `none`. Invalid values
// also map to `{None: true}` per the cascade contract.
func (s *Style) GetFontSizeAdjust() FontSizeAdjust {
	v, ok := s.Get("font-size-adjust")
	if !ok {
		return FontSizeAdjust{None: true}
	}
	v = strings.TrimSpace(v)
	if v == "" || v == "none" {
		return FontSizeAdjust{None: true}
	}
	metric := FontSizeAdjustExHeight
	rest := v
	for named, token := range fontSizeAdjustMetricNames {
		if strings.HasPrefix(rest, token) {
			after := strings.TrimSpace(rest[len(token):])
			if after != rest {
				metric = FontSizeAdjustMetric(named)
				rest = after
				break
			}
		}
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return FontSizeAdjust{None: true}
	}
	if rest == "from-font" {
		return FontSizeAdjust{FromFont: true, Metric: metric}
	}
	// Number, percentage, or calc() expression evaluating to <number>.
	// CSS Fonts 5 §1.7 grammar restricts the value to `<number>` / `from-font`;
	// calc() expressions are accepted because the spec defers to CSS Values 4
	// for `<number>` resolution (calc() that resolves to a number is valid).
	if strings.HasPrefix(rest, "calc(") && strings.HasSuffix(rest, ")") {
		// Reuse the calc evaluator with no length context — only arithmetic on
		// unitless numbers is meaningful for font-size-adjust.
		if f, ok := evalCalcFull(rest[5:len(rest)-1], calcContext{}); ok && f >= 0 {
			return FontSizeAdjust{Metric: metric, Value: f}
		}
		return FontSizeAdjust{None: true}
	}
	f, err := strconv.ParseFloat(rest, 64)
	if err != nil || f < 0 {
		return FontSizeAdjust{None: true}
	}
	return FontSizeAdjust{Metric: metric, Value: f}
}

// GetFontOpticalSizing returns whether optical sizing is enabled.
// Returns true unless font-optical-sizing is explicitly set to "none".
func (s *Style) GetFontOpticalSizing() bool {
	v, _ := s.Get("font-optical-sizing")
	return strings.TrimSpace(v) != "none"
}

// InitialFontFamily is the initial value of font-family: the standard font,
// which depends on the content language. It is the family list without a
// family, which no declaration can write; Blink has the generic family
// kStandardFamily for it (FontBuilder::InitialGenericFamily, core/css/
// resolver/font_builder.h:116-118 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const InitialFontFamily = ""

// StandardFontFamily is the standard font of a language without one of its
// own, and what the initial font-family serializes as
// (FontBuilder::StandardFontFamilyName, core/css/resolver/font_builder.cc:
// 67-76; IDS_STANDARD_FONT_FAMILY, chrome/app/resources/
// locale_settings_linux.grd:154-156, both @ the same SHA).
const StandardFontFamily = "Times New Roman"

// Locale returns the content language of the text, the value of
// -webkit-locale, "" for auto: Blink's FontDescription::Locale
// (platform/fonts/font_description.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the language of
// the document (Content-Language), which Blink's root style starts with.
func (s *Style) Locale() string {
	locale, _ := s.Get("-webkit-locale")
	if !isQuotedStringValue(locale) {
		return ""
	}
	return CSSStringValue(locale)
}

// IsMonospaceFamily reports whether the computed font-family is the one
// generic family monospace: Blink's FontDescription::IsMonospace
// (platform/fonts/font_description.h:257-260 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :256-259 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The value is stored as
// declared, so a quoted "monospace", which names a family, is not it, nor is
// a longer list. Which face a family name loads is a separate question,
// answered by name (text.FontConfig.resolveBuiltinFamily).
func (s *Style) IsMonospaceFamily() bool {
	family, _ := s.Get("font-family")
	family = trimCSSSpace(family)
	// The length rules out a non-ASCII letter that folds to an ASCII one.
	return len(family) == len("monospace") && strings.EqualFold(family, "monospace")
}

// IsAhemFamily returns true if the computed font-family is the Ahem test font.
// Ahem is a special test font where all glyphs are 1em x 1em squares, designed for CSS testing.
func (s *Style) IsAhemFamily() bool {
	if family, ok := s.Get("font-family"); ok {
		lower := strings.ToLower(family)
		return strings.Contains(lower, "ahem")
	}
	return false
}

// Phase 17: Text decoration

// TextDecoration represents the text-decoration property value
type TextDecoration string

const (
	TextDecorationNone        TextDecoration = "none"
	TextDecorationUnderline   TextDecoration = "underline"
	TextDecorationOverline    TextDecoration = "overline"
	TextDecorationLineThrough TextDecoration = "line-through"
)

// GetTextDecoration returns the text-decoration value (default: none)
func (s *Style) GetTextDecoration() TextDecoration {
	if decoration, ok := s.Get("text-decoration"); ok {
		switch decoration {
		case "underline":
			return TextDecorationUnderline
		case "overline":
			return TextDecorationOverline
		case "line-through":
			return TextDecorationLineThrough
		case "none":
			return TextDecorationNone
		}
	}
	return TextDecorationNone
}

// GetTextDecorationColor returns the text-decoration-color if set to
// something other than a bare currentcolor; callers own the currentcolor
// fallback (the decorating box's color). A color function referencing
// currentColor (color-mix() etc.) resolves against this element's color.
func (s *Style) GetTextDecorationColor() (Color, bool) {
	if val, ok := s.Get("text-decoration-color"); ok && !strings.EqualFold(strings.TrimSpace(val), "currentcolor") {
		return s.ResolvedColor(val)
	}
	return Color{}, false
}

// TextShadow represents a single text-shadow layer
type TextShadow struct {
	OffsetX float64
	OffsetY float64
	Blur    float64
	Color   Color
}

// GetTextShadow parses the text-shadow property and returns a slice of
// shadows. Syntax: [<color>? <offset-x> <offset-y> <blur>? <color>?], ...
func (s *Style) GetTextShadow() []TextShadow {
	return s.GetTextShadowWithCurrentColor(s.GetColor())
}

// GetTextShadowWithCurrentColor is GetTextShadow with a shadow's
// currentcolor, the keyword or an omitted color, resolved against the
// supplied currentColor rather than this style's own `color`: a highlight
// pseudo-element's current color can come from the layer below it. The
// list converts as box-shadow's does, without inset or spread
// (css_parsing_utils::ConsumeShadow with AllowInsetAndSpread::kForbid,
// core/css/properties/css_parsing_utils.cc:5979-6052 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextShadowWithCurrentColor(currentColor Color) []TextShadow {
	var shadows []TextShadow
	for _, shadow := range s.convertShadowList("text-shadow", currentColor, forbidInsetAndSpread) {
		color := shadow.Color
		if shadow.UseCurrentColor {
			color = currentColor
		}
		shadows = append(shadows, TextShadow{OffsetX: shadow.OffsetX, OffsetY: shadow.OffsetY, Blur: shadow.Blur, Color: color})
	}
	return shadows
}

// GetTextUnderlineOffset returns the text-underline-offset value in pixels.
// Percentages and calc() % terms resolve against the element's font-size
// (1em) per CSS Text Decor L4 §"text-underline-offset". Returns 0 for `auto`,
// the initial value, or any unparseable input.
func (s *Style) GetTextUnderlineOffset() float64 {
	return s.textUnderlineOffsetAt(s.GetFontSize(), 1)
}

// textUnderlineOffsetAt is GetTextUnderlineOffset for a used font of the
// computed size fontSize that text-fit paints at paintScale times it. Only a
// percentage by itself follows paintScale; the percentages of a calc() are of
// the computed size: Blink's StyleUnderlineOffsetToPixels
// (core/layout/text_decoration_offset.cc:125-140 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) textUnderlineOffsetAt(fontSize, paintScale float64) float64 {
	val, ok := s.Get("text-underline-offset")
	if !ok {
		return 0
	}
	v := strings.TrimSpace(val)
	if v == "" || strings.EqualFold(v, "auto") {
		return 0
	}
	percentBase := fontSize
	if _, isPercentage := ParsePercentage(v); isPercentage {
		percentBase *= paintScale
	}
	if px, ok := s.resolveLengthOrPercent("text-underline-offset", percentBase, false); ok {
		return px
	}
	return 0
}

// GetTextUnderlinePosition returns the text-underline-position keyword value.
// Mirrors Blink's ComputedStyle::TextUnderlinePosition (computed_style.h:1319
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Returns Auto for unset,
// unparseable, or the `auto` keyword; FromFont for `from-font`; Under for `under`.
func (s *Style) GetTextUnderlinePosition() TextUnderlinePosition {
	val, ok := s.Get("text-underline-position")
	if !ok {
		return TextUnderlinePositionAuto
	}
	v := strings.ToLower(strings.TrimSpace(val))
	if v == "" || v == "auto" {
		return TextUnderlinePositionAuto
	}
	// CSS Text Decor 4 §3.4 permits multi-keyword values (e.g. "from-font under",
	// "under left"). Tokenise so each keyword is matched independently; "under"
	// takes priority (it overrides the position axis choice from "from-font").
	pos := TextUnderlinePositionAuto
	for _, tok := range strings.Fields(v) {
		switch tok {
		case "under":
			return TextUnderlinePositionUnder
		case "from-font":
			pos = TextUnderlinePositionFromFont
		}
	}
	return pos
}

// Phase 20: Additional text properties

// GetLetterSpacing returns the used letter-spacing in pixels, 0 for normal.
func (s *Style) GetLetterSpacing() float64 {
	return s.usedSpacing("letter-spacing")
}

// GetWordSpacing returns the used word-spacing in pixels, 0 for normal.
func (s *Style) GetWordSpacing() float64 {
	return s.usedSpacing("word-spacing")
}

// usedSpacing resolves letter-spacing or word-spacing, a percentage being of
// the computed font size, not the one font-size-adjust gives:
// FontDescription::LetterSpacing and WordSpacing
// (platform/fonts/font_description.cc:205-231 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) usedSpacing(property string) float64 {
	// Unset and normal are zero without measuring the font size.
	val, ok := s.Get(property)
	if !ok || val == "normal" {
		return 0
	}
	val = s.lengthForFont(property, val)
	spacing, _ := computeLengthOrPercentage(val, s.cssToLengthConversionDataWithPercentBase(s.GetFontSize(), true))
	return spacing
}

// lengthForFont returns what to resolve for property, whose stored value is
// val: the element's own declared value if the cascade rewrote it to val, so
// that it is of the font the style, or its parent, has now. Layout gives a
// style the ::first-line font without running the cascade again.
func (s *Style) lengthForFont(property, val string) string {
	if length, ok := s.declaredLengths[property]; ok && length.computed == val {
		return length.declared
	}
	return val
}

// WhiteSpace represents the white-space property value
type WhiteSpace string

const (
	WhiteSpaceNormal      WhiteSpace = "normal"
	WhiteSpaceNowrap      WhiteSpace = "nowrap"
	WhiteSpacePre         WhiteSpace = "pre"
	WhiteSpacePreWrap     WhiteSpace = "pre-wrap"
	WhiteSpacePreLine     WhiteSpace = "pre-line"
	WhiteSpaceBreakSpaces WhiteSpace = "break-spaces"
)

// ShouldPreserveWhiteSpaces reports whether the white-space value preserves
// space/tab characters as real content rather than collapsing runs of them
// away. Mirrors ComputedStyle::ShouldPreserveWhiteSpaces
// (core/style/computed_style.h:2322 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): true for `pre`, `pre-wrap` and
// `break-spaces`, false for `normal`, `nowrap` and `pre-line`. `pre-line`
// still preserves newlines (whiteSpacePreservesBreaks in pkg/layout); the two
// are separate axes that the `white-space` shorthand packs together. So a
// `pre-line` div of only spaces collapses to no visible content, while in
// `pre`/`pre-wrap`/`break-spaces` it counts as "has content" (LOU-344's
// active-selection-063.html distinguishes them).
func (ws WhiteSpace) ShouldPreserveWhiteSpaces() bool {
	switch ws {
	case WhiteSpacePre, WhiteSpacePreWrap, WhiteSpaceBreakSpaces:
		return true
	}
	return false
}

// GetWhiteSpace returns the white-space keyword of white-space-collapse and
// text-wrap-mode (ComputedStyle::WhiteSpace, core/style/computed_style.h:2317
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). preserve-breaks and
// break-spaces beside nowrap have none: the keyword is then that of the
// collapsing, and GetTextWrap says the lines do not wrap.
func (s *Style) GetWhiteSpace() WhiteSpace {
	collapse := s.GetWhiteSpaceCollapse()
	if keyword, ok := toWhiteSpace(collapse, s.GetTextWrapMode()); ok {
		return keyword
	}
	keyword, _ := toWhiteSpace(collapse, TextWrapModeWrap)
	return keyword
}

// Phase 21: Overflow properties

// OverflowType represents the overflow property value
type OverflowType string

const (
	OverflowVisible OverflowType = "visible"
	OverflowHidden  OverflowType = "hidden"
	OverflowScroll  OverflowType = "scroll"
	OverflowAuto    OverflowType = "auto"
	OverflowClip    OverflowType = "clip"
)

// GetOverflow returns the overflow value (default: visible). A two-value
// shorthand ("clip visible") degrades to its first field; per-axis callers
// use GetOverflowX/GetOverflowY, which prefer the expanded longhands.
func (s *Style) GetOverflow() OverflowType {
	if overflow, ok := s.Get("overflow"); ok {
		// Match the whitespace semantics of the strings.Fields expansion.
		if idx := strings.IndexFunc(overflow, unicode.IsSpace); idx >= 0 {
			overflow = overflow[:idx]
		}
		switch overflow {
		case "hidden":
			return OverflowHidden
		case "scroll":
			return OverflowScroll
		case "auto", "overlay":
			return OverflowAuto
		case "visible":
			return OverflowVisible
		case "clip":
			return OverflowClip
		}
	}
	return OverflowVisible
}

// IsOverflowValueScrollable reports whether overflow is a scrollable value
// (hidden, scroll or auto — neither visible nor clip). Mirrors Blink's
// ComputedStyle::IsOverflowValueScrollable (core/style/computed_style.h:
// 1977-1979 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsOverflowValueScrollable(overflow OverflowType) bool {
	return overflow != OverflowVisible && overflow != OverflowClip
}

// IsScrollContainer reports whether either axis has a scrollable overflow
// value. Mirrors Blink's ComputedStyle::IsScrollContainer
// (core/style/computed_style.h:1984-1987 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsScrollContainer() bool {
	return s.IsOverflowValueScrollableX() || s.IsOverflowValueScrollableY()
}

// IsOverflowValueScrollableX / IsOverflowValueScrollableY report whether
// the physical horizontal / vertical axis has a scrollable overflow value.
// Mirror Blink's ComputedStyle::IsOverflowValueScrollableX/Y
// (core/style/computed_style.h:2003-2011 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsOverflowValueScrollableX() bool {
	return IsOverflowValueScrollable(s.GetOverflowX())
}

func (s *Style) IsOverflowValueScrollableY() bool {
	return IsOverflowValueScrollable(s.GetOverflowY())
}

// GetOverflowX returns the overflow-x value (default: overflow value).
//
// CSS Overflow Level 3 §3.2: "The visible/clip values of overflow compute
// to auto/hidden (respectively) if one of overflow-x or overflow-y is
// neither visible nor clip." In particular, a `visible` paired with `clip`
// remains `visible` (and a `clip` paired with `visible` remains `clip`).
// This mirrors Blink's `StyleAdjuster::AdjustStyleForDisplay` logic where
// the upgrade from visible→auto / clip→hidden only fires when the *other*
// axis is one of {scroll, auto, hidden}.
func (s *Style) GetOverflowX() OverflowType {
	result := s.GetOverflow()
	if overflowX, ok := s.Get("overflow-x"); ok {
		switch overflowX {
		case "hidden":
			result = OverflowHidden
		case "scroll":
			result = OverflowScroll
		case "auto", "overlay":
			result = OverflowAuto
		case "visible":
			result = OverflowVisible
		case "clip":
			result = OverflowClip
		}
	}
	otherAxis := s.getRawOverflowY()
	otherIsScrollish := otherAxis == OverflowHidden || otherAxis == OverflowScroll || otherAxis == OverflowAuto
	if otherIsScrollish {
		switch result {
		case OverflowVisible:
			return OverflowAuto
		case OverflowClip:
			return OverflowHidden
		}
	}
	return result
}

// GetOverflowY returns the overflow-y value (default: overflow value).
//
// CSS Overflow Level 3 §3.2: see GetOverflowX. The promotion of
// visible→auto / clip→hidden fires only when the other axis is scroll,
// auto, or hidden. `visible` paired with `clip` stays `visible`.
func (s *Style) GetOverflowY() OverflowType {
	result := s.GetOverflow()
	if overflowY, ok := s.Get("overflow-y"); ok {
		switch overflowY {
		case "hidden":
			result = OverflowHidden
		case "scroll":
			result = OverflowScroll
		case "auto", "overlay":
			result = OverflowAuto
		case "visible":
			result = OverflowVisible
		case "clip":
			result = OverflowClip
		}
	}
	otherAxis := s.getRawOverflowX()
	otherIsScrollish := otherAxis == OverflowHidden || otherAxis == OverflowScroll || otherAxis == OverflowAuto
	if otherIsScrollish {
		switch result {
		case OverflowVisible:
			return OverflowAuto
		case OverflowClip:
			return OverflowHidden
		}
	}
	return result
}

// getRawOverflowX returns the raw overflow-x value without interdependency logic.
func (s *Style) getRawOverflowX() OverflowType {
	if overflowX, ok := s.Get("overflow-x"); ok {
		switch overflowX {
		case "hidden":
			return OverflowHidden
		case "scroll":
			return OverflowScroll
		case "auto", "overlay":
			return OverflowAuto
		case "visible":
			return OverflowVisible
		case "clip":
			return OverflowClip
		}
	}
	return s.GetOverflow()
}

// getRawOverflowY returns the raw overflow-y value without interdependency logic.
func (s *Style) getRawOverflowY() OverflowType {
	if overflowY, ok := s.Get("overflow-y"); ok {
		switch overflowY {
		case "hidden":
			return OverflowHidden
		case "scroll":
			return OverflowScroll
		case "auto", "overlay":
			return OverflowAuto
		case "visible":
			return OverflowVisible
		case "clip":
			return OverflowClip
		}
	}
	return s.GetOverflow()
}

// OverflowClipMarginBox identifies the visual reference box used by the
// overflow-clip-margin property (CSS Overflow 3 §3.2). The clip rectangle
// is the named box edge, expanded outward by Length.
type OverflowClipMarginBox string

const (
	// OverflowClipMarginContentBox: clip edge starts at the content box.
	OverflowClipMarginContentBox OverflowClipMarginBox = "content-box"
	// OverflowClipMarginPaddingBox: clip edge starts at the padding box (default).
	OverflowClipMarginPaddingBox OverflowClipMarginBox = "padding-box"
	// OverflowClipMarginBorderBox: clip edge starts at the border box.
	OverflowClipMarginBorderBox OverflowClipMarginBox = "border-box"
)

// OverflowClipMargin holds the parsed value of `overflow-clip-margin`.
// Per CSS Overflow 3, the grammar is:
//
//	<visual-box> || <length [0,∞]>
//
// Default visual box is `padding-box`; default length is 0.
type OverflowClipMargin struct {
	Box    OverflowClipMarginBox
	Length float64
}

// GetOverflowClipMargin parses the `overflow-clip-margin` property.
// Returns the (visual-box, length) pair plus a `ok` flag indicating whether
// the property was set (and parsed successfully). When ok is false the
// caller should treat the value as the spec default (padding-box, 0).
//
// Grammar: <visual-box> || <length [0,∞]>; visual-box ∈ {content-box,
// padding-box, border-box}. Per the spec, negative lengths are invalid.
func (s *Style) GetOverflowClipMargin() (OverflowClipMargin, bool) {
	v, ok := s.Get("overflow-clip-margin")
	if !ok {
		return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
	}
	result := OverflowClipMargin{Box: OverflowClipMarginPaddingBox}
	sawLength := false
	sawBox := false
	for _, tok := range strings.Fields(v) {
		switch tok {
		case "content-box":
			if sawBox {
				return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
			}
			result.Box = OverflowClipMarginContentBox
			sawBox = true
		case "padding-box":
			if sawBox {
				return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
			}
			result.Box = OverflowClipMarginPaddingBox
			sawBox = true
		case "border-box":
			if sawBox {
				return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
			}
			result.Box = OverflowClipMarginBorderBox
			sawBox = true
		default:
			if sawLength {
				return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
			}
			length, parsed := s.GetLengthForVal(tok)
			if !parsed || length < 0 {
				return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
			}
			result.Length = length
			sawLength = true
		}
	}
	if !sawBox && !sawLength {
		return OverflowClipMargin{Box: OverflowClipMarginPaddingBox}, false
	}
	return result, true
}

// GetVisibility returns the visibility value (default: "visible")
func (s *Style) GetVisibility() string {
	if v, ok := s.Get("visibility"); ok {
		return v
	}
	return "visible"
}

// Phase 19: Visual effects

// GetOpacity returns the opacity value (0.0 to 1.0, default: 1.0)
func (s *Style) GetOpacity() float64 {
	if opacityStr, ok := s.Get("opacity"); ok {
		var opacity float64
		if _, err := fmt.Sscanf(opacityStr, "%f", &opacity); err == nil {
			// Clamp to 0.0 - 1.0
			if opacity < 0.0 {
				opacity = 0.0
			} else if opacity > 1.0 {
				opacity = 1.0
			}
			return opacity
		}
	}
	return 1.0 // Fully opaque by default
}

// BoxShadow represents a box-shadow effect
type BoxShadow struct {
	OffsetX         float64
	OffsetY         float64
	Blur            float64
	Spread          float64
	Color           Color
	Inset           bool
	UseCurrentColor bool // true when color is currentcolor or omitted
}

// GetBoxShadow parses and returns box-shadow values
func (s *Style) GetBoxShadow() []BoxShadow {
	return s.convertShadowList("box-shadow", s.GetColor(), allowInsetAndSpread)
}

// convertShadowList converts a shadow list property, box-shadow or
// text-shadow: `none`, or shadows separated by top-level commas, each one
// convertShadow (css_parsing_utils::ConsumeShadow,
// core/css/properties/css_parsing_utils.cc:5979-5988 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// StyleBuilderConverter::ConvertShadowList). A list that names `none`
// beside a shadow is invalid.
func (s *Style) convertShadowList(property string, currentColor Color, insetAndSpread insetAndSpreadMode) []BoxShadow {
	val, ok := s.Get(property)
	if !ok || val == "" {
		return nil
	}
	parts := SplitTopLevelCommas(val)
	if slices.Contains(parts, "none") {
		return nil
	}
	ctx := s.cssToLengthConversionData()
	var shadows []BoxShadow
	for _, part := range parts {
		if shadow := convertShadow(part, ctx, currentColor, insetAndSpread); shadow != nil {
			shadows = append(shadows, *shadow)
		}
	}
	return shadows
}

// insetAndSpreadMode says whether a shadow may carry the inset keyword and a
// spread length: box-shadow's may, text-shadow's may not.
type insetAndSpreadMode bool

const (
	allowInsetAndSpread  insetAndSpreadMode = true
	forbidInsetAndSpread insetAndSpreadMode = false
)

// convertShadow parses a single shadow value and resolves its lengths
// with the element's conversion data (em, rem, vw, ch, calc). A color that
// references currentColor inside a color function (color-mix() etc.) is
// resolved against currentColor; a bare currentcolor or omitted color stays
// UseCurrentColor. Mirrors StyleBuilderConverter::ConvertShadow
// (core/css/resolver/style_builder_converter.cc:2697-2735 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which ComputeLength()s x, y,
// blur and spread against the CSSToLengthConversionData.
// CSS syntax: [inset?] [<color>]? <offset-x> <offset-y> [<blur>]? [<spread>]? [<color>]? [inset?]
// The color and inset keyword can appear at either the start or end.
// insetAndSpread is ParseSingleShadow's AllowInsetAndSpread
// (core/css/properties/css_parsing_utils.cc:5990-6052, same SHA): forbidden
// for text-shadow, where either makes the shadow invalid. Both offsets are
// required.
func convertShadow(s string, ctx calcContext, currentColor Color, insetAndSpread insetAndSpreadMode) *BoxShadow {
	s = strings.TrimSpace(s)
	// Tokenize respecting parenthesized groups like calc(), rgba(), etc.
	tokens := tokenizeRespectingParens(s)

	if len(tokens) < 2 {
		return nil
	}

	shadow := &BoxShadow{
		Color:           Color{0, 0, 0, 1.0}, // Placeholder; resolved to currentcolor later
		UseCurrentColor: true,                // Default per CSS spec
	}

	// Pre-scan: extract 'inset' and color from either end, leaving only
	// length tokens for the positional parse.
	var lengths []float64
	var colorTokens []string
	for _, tok := range tokens {
		if tok == "inset" {
			if insetAndSpread == forbidInsetAndSpread {
				return nil
			}
			shadow.Inset = true
			continue
		}
		if l, ok := parseLengthFullWithCh(tok, ctx); ok {
			lengths = append(lengths, l)
		} else {
			colorTokens = append(colorTokens, tok)
		}
	}

	// Parse lengths: offset-x, offset-y, [blur], [spread]
	if len(lengths) < 2 || (len(lengths) > 3 && insetAndSpread == forbidInsetAndSpread) {
		return nil
	}
	shadow.OffsetX, shadow.OffsetY = lengths[0], lengths[1]
	if len(lengths) >= 3 {
		shadow.Blur = lengths[2]
		if shadow.Blur < 0 {
			return nil // Negative blur radius is invalid per spec
		}
	}
	if len(lengths) >= 4 {
		shadow.Spread = lengths[3]
	}

	// Parse color from non-length, non-inset tokens.
	if len(colorTokens) > 0 {
		colorStr := strings.Join(colorTokens, " ")
		if strings.EqualFold(colorStr, "currentcolor") {
			shadow.UseCurrentColor = true
		} else if c, ok := ParseColorWithCurrentColor(colorStr, currentColor); ok {
			shadow.Color = c
			shadow.UseCurrentColor = false
		}
	}

	return shadow
}

// tokenizeRespectingParens splits a string by CSS whitespace but keeps
// parenthesized groups (like calc(), rgba()) together as single tokens. A
// group's closing parenthesis ends its token, so `rgb(0,0,0)1px` is two.
func tokenizeRespectingParens(s string) []string {
	var tokens []string
	depth := 0
	start := -1
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '(':
			depth++
			if start == -1 {
				start = i
			}
		case ch == ')':
			depth--
			if depth == 0 && start >= 0 {
				tokens = append(tokens, s[start:i+1])
				start = -1
			}
		case isCSSWhitespace(ch):
			if depth > 0 {
				continue // Inside parens, skip whitespace
			}
			if start >= 0 {
				tokens = append(tokens, s[start:i])
				start = -1
			}
		default:
			if start == -1 {
				start = i
			}
		}
	}
	if start >= 0 && start < len(s) {
		tokens = append(tokens, s[start:])
	}
	return tokens
}

// isColor checks if a token might be a color value
func isColor(s string) bool {
	if strings.HasPrefix(s, "#") || strings.HasPrefix(s, "rgb") || strings.HasPrefix(s, "hsl") ||
		strings.HasPrefix(s, "oklch(") || strings.HasPrefix(s, "lch(") ||
		strings.HasPrefix(s, "oklab(") || strings.HasPrefix(s, "lab(") ||
		strings.HasPrefix(s, "hwb(") || strings.HasPrefix(s, "color-mix(") ||
		strings.HasPrefix(s, "contrast-color(") || strings.HasPrefix(s, "color(") {
		return true
	}
	// Bare numbers and lengths are not colors
	if _, ok := ParseLength(s); ok {
		return false
	}
	// Named colors and other non-length, non-keyword tokens
	if s == "inset" {
		return false
	}
	_, ok := ParseColor(s)
	return ok
}

// Phase 7: Display modes

// DisplayType represents the display property value
type DisplayType string

const (
	DisplayBlock            DisplayType = "block"
	DisplayInline           DisplayType = "inline"
	DisplayInlineBlock      DisplayType = "inline-block"
	DisplayNone             DisplayType = "none"
	DisplayTable            DisplayType = "table"
	DisplayTableRow         DisplayType = "table-row"
	DisplayTableCell        DisplayType = "table-cell"
	DisplayTableHeaderGroup DisplayType = "table-header-group"
	DisplayTableRowGroup    DisplayType = "table-row-group"
	DisplayTableFooterGroup DisplayType = "table-footer-group"
	DisplayTableColumn      DisplayType = "table-column"
	DisplayTableColumnGroup DisplayType = "table-column-group"
	DisplayListItem         DisplayType = "list-item" // Phase 23
	// DisplayInlineListItem is an inline-level box with the list-item inner
	// display type — CSS Display L3 `display: inline list-item` (and the
	// `inline flow-root list-item` variant). Mirrors Blink EDisplay::
	// kInlineListItem. It is inline-level (flows in an IFC, shrink-to-fits)
	// and IsListItemDisplay() is true so it gets its own ::marker box.
	DisplayInlineListItem DisplayType = "inline-list-item"
	DisplayFlex           DisplayType = "flex"
	DisplayInlineFlex     DisplayType = "inline-flex"
	DisplayGrid           DisplayType = "grid"
	DisplayInlineGrid     DisplayType = "inline-grid"
	DisplayContents       DisplayType = "contents"
	DisplayTableCaption   DisplayType = "table-caption"
	DisplayFlowRoot       DisplayType = "flow-root"
	DisplayRuby           DisplayType = "ruby"
	DisplayRubyText       DisplayType = "ruby-text"
	// DisplayBlockRuby is the block-level form of ruby (CSS Display L3
	// two-keyword `display: block ruby`). Mirrors Blink's
	// EDisplay::kBlockRuby. Blink generates a LayoutRubyAsBlock principal
	// LayoutBlockFlow wrapping a single anonymous inline `display:ruby`
	// box that holds all children (`layout_ruby_as_block.{h,cc}`).
	DisplayBlockRuby   DisplayType = "block ruby"
	DisplayInlineTable DisplayType = "inline-table"
	// DisplayMath / DisplayBlockMath are `display: math` (= `inline math`)
	// and `display: block math`: Blink EDisplay::kMath / kBlockMath
	// (css_value_id_mappings.h:234-235 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). They only survive the
	// computed-style pass on MathML elements; AdjustComputedStyle maps them
	// to inline / block elsewhere.
	DisplayMath      DisplayType = "math"
	DisplayBlockMath DisplayType = "block math"
)

// GetTextIndent returns the text-indent value in pixels (default: 0).
// For percentage values (e.g. "50%"), returns (fraction, true) where fraction=0.5;
// caller must multiply by container width. For length values, returns (pixels, false).
func (s *Style) GetTextIndent() (float64, bool) {
	if val, _ := s.textIndent(); val != "" {
		if pct, ok := ParsePercentage(val); ok {
			return pct / 100.0, true
		}
		if length, ok := s.GetLengthForVal(val); ok {
			return length, false
		}
	}
	return 0, false
}

// ResolveTextIndentLength resolves text-indent's length, whatever the keywords,
// which say what lines take it (GetTextIndentFlags). It handles a length, a
// percentage of percentBase, the containing block's inline-size, and math
// functions with both, and returns 0 for unset or invalid values. With
// percentResolvesToZero, for intrinsic sizing, percentages count as 0 and the
// rest of a math function still counts (LineBreaker's HasPercent() check,
// core/layout/inline/line_breaker.cc:849-856 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) ResolveTextIndentLength(percentBase float64, percentResolvesToZero bool) float64 {
	length, _ := s.textIndent()
	if length == "" {
		return 0
	}
	v, _ := computeLengthOrPercentage(length, s.cssToLengthConversionDataWithPercentBase(percentBase, percentResolvesToZero))
	return v
}

// GetBoxSizing returns the box-sizing value (default: content-box)
func (s *Style) GetBoxSizing() string {
	if val, ok := s.Get("box-sizing"); ok {
		return val
	}
	return "content-box"
}

// GetDisplay returns the display value (default: block).
//
// Supports CSS Display L3 two-keyword forms for ruby:
//
//	`display: ruby`           → DisplayRuby (inline-level)
//	`display: block ruby`     → DisplayBlockRuby (block-level)
//	`display: inline ruby`    → DisplayRuby (explicit inline outer)
//
// Mirrors Blink's CSSDisplayValue parsing
// (third_party/blink/renderer/core/css/css_properties.json5:3416 — the
// `display` keyword list contains only `ruby` and `ruby-text` among
// ruby values; `block ruby` is the two-keyword L3 form).
//
// `ruby-base`, `ruby-base-container`, and `ruby-text-container` are not
// real display values in modern Blink (no kRubyBase / kRubyBaseContainer
// / kRubyTextContainer in EDisplay). A declaration of one is dropped at
// parse time (IsValidDisplayValue), but var() substitution can still
// deliver one; it falls through to the default here.
func (s *Style) GetDisplay() DisplayType {
	if display, ok := s.Get("display"); ok {
		// Keywords match ASCII case-insensitively (as LOU-675 folds the
		// other keyword getters); the declared value is stored as written.
		display = asciiToLower(strings.TrimSpace(display))
		// CSS Display L3 §2.1: the multi-value `display` syntax. Split on ANY
		// whitespace (space/tab/newline — strings.Fields handles all) and map
		// the supported two-keyword forms to a single DisplayType before the
		// single-keyword switch. Mirrors Blink's EDisplay parsing
		// (css_parsing_utils ConsumeDisplay → EDisplay::kInlineListItem etc.).
		if fields := strings.Fields(display); len(fields) > 1 {
			hasListItem := false
			outer := "block" // default outer display
			inner := ""
			for _, f := range fields {
				switch f {
				case "list-item":
					hasListItem = true
				case "inline", "block":
					outer = f
				case "flow", "flow-root", "flex", "grid", "table", "ruby", "math":
					inner = f
				}
			}
			if hasListItem {
				if outer == "inline" {
					return DisplayInlineListItem
				}
				return DisplayListItem
			}
			switch outer + " " + inner {
			case "inline flex":
				return DisplayInlineFlex
			case "inline grid":
				return DisplayInlineGrid
			case "inline table":
				return DisplayInlineTable
			case "inline flow-root":
				return DisplayInlineBlock
			case "block flow-root":
				return DisplayFlowRoot
			case "inline ruby":
				return DisplayRuby
			case "block ruby":
				return DisplayBlockRuby
			case "inline math":
				return DisplayMath
			case "block math":
				return DisplayBlockMath
			}
			// Remaining forms collapse to the outer type: `inline flow` →
			// inline; `block flow` and unrecognized inners → block (via the
			// single-keyword switch / default below).
			if outer == "inline" {
				return DisplayInline
			}
		}
		switch display {
		case "inline":
			return DisplayInline
		case "inline-block":
			return DisplayInlineBlock
		case "none":
			return DisplayNone
		case "table":
			return DisplayTable
		case "table-row":
			return DisplayTableRow
		case "table-cell":
			return DisplayTableCell
		case "table-header-group":
			return DisplayTableHeaderGroup
		case "table-row-group":
			return DisplayTableRowGroup
		case "table-footer-group":
			return DisplayTableFooterGroup
		case "table-column":
			return DisplayTableColumn
		case "table-column-group":
			return DisplayTableColumnGroup
		case "list-item":
			return DisplayListItem
		case "inline-list-item":
			return DisplayInlineListItem
		case "flex":
			return DisplayFlex
		case "inline-flex":
			return DisplayInlineFlex
		case "grid":
			return DisplayGrid
		case "inline-grid":
			return DisplayInlineGrid
		case "contents":
			return DisplayContents
		case "table-caption":
			return DisplayTableCaption
		case "flow-root":
			return DisplayFlowRoot
		case "-webkit-box", "-webkit-flex":
			return DisplayFlex
		case "-webkit-inline-box", "-webkit-inline-flex":
			return DisplayInlineFlex
		case "ruby", "inline ruby":
			return DisplayRuby
		case "block ruby":
			return DisplayBlockRuby
		case "ruby-text":
			return DisplayRubyText
		case "inline-table":
			return DisplayInlineTable
		case "math":
			return DisplayMath
		}
	}
	return DisplayBlock
}

// EquivalentInlineDisplay returns the inline-level display value that a
// block-level display maps to when its formatting context demands an
// inline child. Mirrors Blink's
// `core/css/resolver/style_adjuster.cc:303-356` `EquivalentInlineDisplay`.
//
// Used during the CSS Ruby §2.2 `#anon-gen-inlinize` step: when the
// layout parent is `display: ruby` or `display: ruby-text`, every
// in-flow child has its used display set to this equivalent so the
// child participates in the inline ruby line. Also used to convert
// `block ruby` back to `ruby` when inlinified.
func EquivalentInlineDisplay(d DisplayType) DisplayType {
	switch d {
	case DisplayBlock, DisplayFlowRoot, DisplayListItem:
		return DisplayInlineBlock
	case DisplayFlex:
		return DisplayInlineFlex
	case DisplayGrid:
		return DisplayInlineGrid
	case DisplayTable:
		return DisplayInlineTable
	case DisplayBlockRuby:
		return DisplayRuby
	}
	return d
}

// EquivalentBlockDisplay returns the block-level display value an
// inline-level (or internal table / ruby-text / contents) display maps to
// when it is blockified. Mirrors Blink's EquivalentBlockDisplay
// (core/css/resolver/style_adjuster.cc:248-299 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Block-level displays —
// including kListItem and kFlowRoot (:250-261) — are returned unchanged, so
// list-item-ness survives blockification (a floated `display: list-item`
// pseudo still generates its ::marker, LOU-358). kNone is NOTREACHED in
// Blink; callers never pass it, and it is returned unchanged here.
func EquivalentBlockDisplay(d DisplayType) DisplayType {
	switch d {
	case DisplayInlineTable:
		return DisplayTable
	case DisplayInlineFlex:
		return DisplayFlex
	case DisplayInlineGrid:
		return DisplayGrid
	case DisplayMath:
		return DisplayBlockMath
	case DisplayRuby:
		return DisplayBlockRuby
	case DisplayInlineListItem:
		return DisplayListItem
	case DisplayContents, DisplayInline, DisplayInlineBlock,
		DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup,
		DisplayTableColumn, DisplayTableColumnGroup,
		DisplayTableRow, DisplayTableCell, DisplayTableCaption, DisplayRubyText:
		return DisplayBlock
	}
	return d
}

// IsListItemDisplay reports whether the computed display establishes a
// list-item — `display: list-item` (block-level) or `display: inline
// list-item` (inline-level). Mirrors Blink's ComputedStyle::IsDisplayListItem
// (EDisplay::kListItem || kInlineListItem). The ::marker box is generated
// whenever this is true, regardless of the box's inline/block level.
func (s *Style) IsListItemDisplay() bool {
	d := s.GetDisplay()
	return d == DisplayListItem || d == DisplayInlineListItem
}

// copyStyleResolutionContext copies the non-property resolution context —
// viewport size, font metrics, root font and font-size, base direction,
// font-feature rules, the document's colour schemes — from src to dst. Shared
// by Clone and CreateAnonymousStyleWithDisplay so the field list cannot drift.
func copyStyleResolutionContext(dst, src *Style) {
	dst.ViewportWidth = src.ViewportWidth
	dst.ViewportHeight = src.ViewportHeight
	dst.ChWidth = src.ChWidth
	dst.HasZeroWidth = src.HasZeroWidth
	dst.UsedFontSize = src.UsedFontSize
	dst.UsedFontSizeSet = src.UsedFontSizeSet
	dst.XHeight = src.XHeight
	dst.CapHeight = src.CapHeight
	dst.LineSpacing = src.LineSpacing
	dst.LhSize = src.LhSize
	dst.IcWidth = src.IcWidth
	dst.HasIdeographicInlineSize = src.HasIdeographicInlineSize
	dst.BaseDir = src.BaseDir
	dst.FontFeatureValues = src.FontFeatureValues // shared by reference; never mutated post-cascade
	dst.HasAuthorHighlightColors = src.HasAuthorHighlightColors
	dst.fontSelector = src.fontSelector
	dst.resolver = src.resolver
	dst.documentColorSchemes = src.documentColorSchemes
	dst.animationTainted = src.animationTainted
	dst.remFontSize = src.remFontSize
	dst.rootFont = src.rootFont
}

// CreateAnonymousStyleWithDisplay builds the style for an anonymous box —
// an anonymous block, table row-group/row/cell wrapper, or block-ruby's inline
// ruby child. Like Blink, louis14 has one builder parameterised by display,
// not per-display variants. Mirrors Blink StyleResolver::CreateAnonymousStyleBuilderWithDisplay and its
// CreateAnonymousStyleWithDisplay wrapper
// (core/css/resolver/style_resolver.cc:3607-3622 @
// 5992657f556bcd9d207a4aca187488462f027cab), which Blink calls for anonymous
// blocks (layout_block.cc:515), table sections, rows and cells
// (layout_table_section.cc:20, layout_table_row.cc:21, layout_table_cell.cc:30),
// the block-ruby inline ruby (layout_ruby_as_block.cc:28) and a list marker's
// image/text child (list_marker.cc:300, :323), all @ 5992657f556b. The style
// is the initial style plus the parent's inherited properties, custom
// properties included; the parent's unicode-bidi; the parent's applied
// text-decoration vector; and display. Non-inherited properties such as
// borders, margins and padding never leak from the parent.
//
// louis14 also builds the default ::marker box's own style here
// (resolveMarkerStyle); Blink cascades that style instead, so the marker
// path reapplies the marker UA defaults and AdjustStyleForMarker's
// position-dependent changes afterwards.
func CreateAnonymousStyleWithDisplay(parent *Style, display string) *Style {
	s := NewStyle()
	if parent != nil {
		// Non-property resolution context travels with the style; without
		// it, inherited values on the anonymous box (e.g. viewport-unit or
		// rem lengths) resolve against zeroes or the initial font-size.
		copyStyleResolutionContext(s, parent)
		// ComputedStyleBuilder(InitialStyle(), parent_style) (:3610): the
		// parent's inherited values and computed custom properties.
		for prop, val := range parent.Properties {
			if inheritableProperties[prop] || isCustomProperty(prop) {
				s.Properties[prop] = val
				inheritComputedValue(s, parent, prop)
			}
		}
		// SetUnicodeBidi(parent_style.GetUnicodeBidi()) (:3611). Absent on
		// the parent means Blink's initial value, normal.
		if bidi, ok := parent.Properties["unicode-bidi"]; ok {
			s.Properties["unicode-bidi"] = bidi
		}
		// SetBaseTextDecorationData(parent_style.AppliedTextDecorationData())
		// (:3612).
		s.InheritAppliedTextDecorationsFrom(parent)
	}
	s.Set("display", display)
	return s
}

// InheritedEqual reports whether s and other agree on every inherited
// property. Custom properties are excluded, as in Blink, where inherited
// variables are compared separately by
// InheritedEqualIncludingInheritedVariables. Applied text decorations are
// excluded too: Blink keeps BaseTextDecorationData in the non-inherited
// "visual" field group (core/style/computed_style_extra_fields.json5:516-524
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Inherited values are copied
// into every computed style by ApplyInheritedProperties, so comparing the
// Properties entries compares computed values. Mirrors Blink's
// ComputedStyle::InheritedEqual (core/style/computed_style.cc:722-725 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) InheritedEqual(other *Style) bool {
	for prop := range inheritableProperties {
		v, ok := s.Properties[prop]
		ov, ook := other.Properties[prop]
		if ok != ook || v != ov {
			return false
		}
	}
	return true
}

// CreateInheritedDisplayContentsStyleIfNeeded returns the style of the
// anonymous inline that wraps a text child of a display:contents element, or
// nil when no wrapper is needed because the contents element (parentStyle)
// changes no inherited property relative to the text's layout parent
// (layoutParentStyle). Mirrors Blink's
// StyleResolver::CreateInheritedDisplayContentsStyleIfNeeded
// (core/css/resolver/style_resolver.cc:3351-3358 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func CreateInheritedDisplayContentsStyleIfNeeded(parentStyle, layoutParentStyle *Style) *Style {
	if parentStyle.InheritedEqual(layoutParentStyle) {
		return nil
	}
	return CreateAnonymousStyleWithDisplay(parentStyle, string(DisplayInline))
}

// MarkerShouldBeInside reports whether this list item's ::marker box is
// placed inside (as the first in-flow inline child) rather than through the
// outside carry/claim protocol. Mirrors Blink's
// ComputedStyle::MarkerShouldBeInside (computed_style.cc:2817-2827 @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f): per css-lists
// §list-style-position-outside, outside is equivalent to inside when the
// list item is an inline box. Blink checks EDisplay::kInlineListItem only —
// kInlineFlowRootListItem is a block container, not an inline box, and keeps
// its marker outside. GetDisplay() folds `inline flow-root list-item` into
// DisplayInlineListItem (the list-item check wins), so sniff the raw display
// for the flow-root keyword the same way EstablishesNewFormattingContext
// does.
func (s *Style) MarkerShouldBeInside() bool {
	return s.GetListStylePosition() == "inside" || s.IsInlineBoxListItem()
}

// IsInlineBoxListItem reports whether the element is a list item that is a
// true inline box — `display: inline list-item` — as opposed to the
// `inline flow-root list-item` variant, which is an atomic inline block
// container. Mirrors Blink's EDisplay::kInlineListItem vs
// kInlineFlowRootListItem split (LayoutInlineListItem derives from
// LayoutInline, layout_inline_list_item.h @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). GetDisplay() folds both
// variants into DisplayInlineListItem (the list-item check wins), so the
// raw display value is sniffed for the flow-root keyword the same way
// EstablishesNewFormattingContext does.
func (s *Style) IsInlineBoxListItem() bool {
	return s.GetDisplay() == DisplayInlineListItem && !s.rawDisplayHasFlowRoot()
}

// rawDisplayHasFlowRoot reports whether the raw multi-keyword `display`
// value contains the flow-root inner keyword. GetDisplay() folds variants
// like `inline flow-root list-item` into a single DisplayType (the
// list-item check wins), losing the flow-root bit, so callers that need it
// sniff the raw property.
func (s *Style) rawDisplayHasFlowRoot() bool {
	if raw, ok := s.Get("display"); ok {
		for _, f := range strings.Fields(raw) {
			if f == "flow-root" {
				return true
			}
		}
	}
	return false
}

// IsAtomicInlineDisplay reports whether the computed display generates
// an atomic inline-level box (CSS Display 3 §2.2): a single,
// indivisible inline-level box that establishes its own formatting
// context and is opaque to outer inline-axis effects. Used by the
// text-decoration propagation gate (CSS Text Decor 4 §1.3) — an atomic
// inline does NOT inherit decorations propagated by an outer inline
// or block decorator.
//
// Mirrors Blink's `EDisplay::IsAtomicInlineLevel` family — currently the
// inline equivalents of block/flex/grid/table plus the inline list-item
// variant (`inline list-item`). Replaced elements (img, video, svg,
// canvas, iframe, embed, object, button, input, textarea, select) ALSO
// generate atomic inlines per CSS Display 3, regardless of their
// computed `display`; that branch is the caller's responsibility (see
// IsReplacedElement in pkg/layout/inline_item.go — both checks must be
// combined where the propagation gate runs).
func (s *Style) IsAtomicInlineDisplay() bool {
	switch s.GetDisplay() {
	case DisplayInlineBlock, DisplayInlineFlex, DisplayInlineGrid,
		DisplayInlineTable, DisplayInlineListItem:
		return true
	}
	return false
}

// EstablishesNewFormattingContext reports whether the computed display
// makes this element establish a new (block or inline) formatting context
// that contains its descendants. Used by callers that need to know
// whether they should descend across the box boundary — for instance,
// the ::first-letter walk treats a flow-root child as opaque because its
// content belongs to a separate first formatted line.
//
// Detects flow-root via the multi-keyword `display` syntax — `inline
// flow-root list-item` collapses to DisplayInlineListItem in
// GetDisplay() (the list-item check wins), losing the flow-root bit, so
// we read the raw property here. Mirrors Blink's
// LayoutObject::CreatesNewFormattingContext for the relevant display
// keywords.
func (s *Style) EstablishesNewFormattingContext() bool {
	switch s.GetDisplay() {
	case DisplayFlowRoot, DisplayInlineBlock, DisplayTableCell,
		DisplayTableCaption, DisplayTable, DisplayInlineTable,
		DisplayFlex, DisplayInlineFlex,
		DisplayGrid, DisplayInlineGrid:
		// A table (and inline-table) wrapper box is always a BFC root per
		// CSS 2.1 §9.4.1 / §9.5, so it avoids floats and clamps negative
		// margins beside a float — Blink LayoutBox::CreatesNewFormattingContext
		// returns true for IsTable() (LOU-327).
		return true
	}
	// Inspect the raw display string for the `flow-root` inner keyword
	// combined with other outers (notably `inline flow-root list-item`,
	// which GetDisplay() folds into DisplayInlineListItem).
	return s.rawDisplayHasFlowRoot()
}

// IsInlineRuby reports whether the element should be treated as an
// inline-level ruby box (i.e. `display: ruby`, equivalently `display:
// inline ruby`). Mirrors Blink's LayoutObject::IsInlineRuby at
// `core/layout/layout_object.cc:522-525` (`IsLayoutInline() &&
// Display()==kRuby`), which `core/layout/inline/inline_items_builder.cc`
// (`:1550-1595`) uses to gate ruby column item emission.
// Vetted against Chromium main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (s *Style) IsInlineRuby() bool {
	return s.GetDisplay() == DisplayRuby
}

// IsInlineRubyText reports whether the element should be treated as an
// inline-level ruby annotation box (`display: ruby-text`). Mirrors
// Blink's LayoutObject::IsInlineRubyText at
// `core/layout/layout_object.cc:527-529` (`IsLayoutInline() &&
// Display()==kRubyText`); used alongside IsInlineRuby in the
// inline-item-collection ruby box-fixup. Vetted against Chromium main
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (s *Style) IsInlineRubyText() bool {
	return s.GetDisplay() == DisplayRubyText
}

// RubyAlign represents the CSS ruby-align property value.
//
// CSS Ruby 1 §7 — https://drafts.csswg.org/css-ruby-1/#ruby-align-property.
// Mirrors Blink's ERubyAlign in
// core/style/computed_style_base.h @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type RubyAlign int

const (
	// RubyAlignSpaceAround is the initial value per CSS Ruby 1 §7.
	RubyAlignSpaceAround RubyAlign = iota
	RubyAlignStart
	RubyAlignCenter
	RubyAlignSpaceBetween
)

// GetRubyAlign returns the ruby-align computed value (default: space-around).
//
// CSS Ruby 1 §7 — the property controls how the shorter of the base/annotation
// sub-lines is distributed within a ruby column's InlineSize slot.
// Mirrors Blink's ComputedStyle::RubyAlign accessor at
// core/style/computed_style_base.h @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (s *Style) GetRubyAlign() RubyAlign {
	if s == nil {
		return RubyAlignSpaceAround
	}
	val, ok := s.Get("ruby-align")
	if !ok {
		return RubyAlignSpaceAround
	}
	switch strings.TrimSpace(val) {
	case "start":
		return RubyAlignStart
	case "center":
		return RubyAlignCenter
	case "space-between":
		return RubyAlignSpaceBetween
	default:
		return RubyAlignSpaceAround
	}
}

// IsRubyOverhangSpaces reports whether ruby-overhang computes to `spaces`:
// a ruby annotation then overhangs only the white space beside its column,
// where the initial `auto` lets it overhang text. Mirrors
// ComputedStyle::RubyOverhang() == ERubyOverhang::kSpaces
// (css_properties.json5:7772-7781 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `none` is a legacy alias of
// `spaces`, which Blink's parser replaces it with
// (RubyOverhang::ParseSingleValue, core/css/properties/longhands/
// longhands_custom.cc:11727-11744 @ same SHA); louis14 keeps the declared
// keyword and maps it here.
func (s *Style) IsRubyOverhangSpaces() bool {
	if s == nil {
		return false
	}
	val, _ := s.Get("ruby-overhang")
	switch strings.TrimSpace(val) {
	case "spaces", "none":
		return true
	}
	return false
}

// IsRubyPositionUnder reports whether ruby-position computes to `under`,
// where the initial value is `over` (ComputedStyle::GetRubyPosition,
// css_properties.json5:7794-7806 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsRubyPositionUnder() bool {
	if s == nil {
		return false
	}
	val, _ := s.Get("ruby-position")
	return strings.TrimSpace(val) == "under"
}

// GetLineClamp returns the -webkit-line-clamp value (0 = no clamping)
func (s *Style) GetLineClamp() int {
	return s.getPositiveIntegerOr("-webkit-line-clamp", 0)
}

// GetBoxOrient returns the -webkit-box-orient value (empty string if not set)
func (s *Style) GetBoxOrient() string {
	if val, ok := s.Get("-webkit-box-orient"); ok {
		return strings.TrimSpace(val)
	}
	return ""
}

// isBoxOrientVertical reports whether -webkit-box-orient computes to vertical,
// which block-axis is another name of (CssValueIDToPlatformEnum<EBoxOrient>,
// core/css/css_value_id_mappings.h:44-53 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) isBoxOrientVertical() bool {
	orient := asciiToLower(s.GetBoxOrient())
	return orient == "vertical" || orient == "block-axis"
}

// HasLineClamp reports whether s is the style of a box that clamps its lines:
// one with a -webkit-line-clamp and a display of -webkit-box or
// -webkit-inline-box with a vertical orient, which AdjustStyleForDisplay
// changes. Mirrors ComputedStyle::HasLineClamp (core/style/
// computed_style.h:646-651 @ feb46ee808abee961e9321277b70b55697d3f8ad); its
// branch for `line-clamp` without the prefix is behind CSSLineClamp, off in
// Chrome 159.
func (s *Style) HasLineClamp() bool {
	return s != nil && s.isSpecifiedDisplayWebkitBox && s.GetLineClamp() != 0
}

// GetContain returns the contain property value (default: "none").
// Values include: none, layout, paint, size, style, content, strict.
func (s *Style) GetContain() string {
	if v, ok := s.Get("contain"); ok {
		return strings.TrimSpace(v)
	}
	return "none"
}

// HasLayoutContainment returns true if the element has layout containment.
// This is set by contain: layout, contain: content, or contain: strict,
// as well as space-separated combinations like "layout paint".
func (s *Style) HasLayoutContainment() bool {
	v := s.GetContain()
	if v == "none" {
		return false
	}
	if v == "strict" || v == "content" {
		return true
	}
	return strings.Contains(v, "layout")
}

// HasPaintContainment returns true if the element has paint containment.
// This is set by contain: paint, contain: content, or contain: strict,
// as well as space-separated combinations like "layout paint".
func (s *Style) HasPaintContainment() bool {
	v := s.GetContain()
	if v == "none" {
		return false
	}
	if v == "strict" || v == "content" {
		return true
	}
	return strings.Contains(v, "paint")
}

// HasSizeContainment returns true if the element has full (both-axis)
// size containment. This is set by `contain: size` or `contain: strict`,
// as well as space-separated combinations like "layout paint size".
// Notably, `contain: inline-size` does NOT enable full size containment;
// that case is reported by HasInlineSizeContainment() instead.
//
// Mirrors Blink's ComputedStyle::ContainsSize() (computed_style.h at SHA
// 4883d11fef): the `kContainsSize` bit is set by the `size` token,
// distinct from `kContainsInlineSize` which is set by `inline-size`.
func (s *Style) HasSizeContainment() bool {
	v := s.GetContain()
	if v == "none" || v == "content" {
		return false
	}
	if v == "strict" {
		return true
	}
	// Tokenize and look for the standalone `size` keyword; `inline-size`
	// must not match (substring search would falsely succeed).
	for _, tok := range strings.Fields(v) {
		if tok == "size" {
			return true
		}
	}
	return false
}

// HasInlineSizeContainment returns true if the element has inline-size containment.
// This is set by contain: inline-size, or space-separated combinations.
func (s *Style) HasInlineSizeContainment() bool {
	v := s.GetContain()
	if v == "none" {
		return false
	}
	return strings.Contains(v, "inline-size")
}

// HasStyleContainment returns true if the element has style containment.
// This is set by contain: style, contain: content, or contain: strict,
// as well as space-separated combinations like "layout style". Mirrors
// Blink ComputedStyle::ContainsStyle (computed_style.h at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f) and CSS Contain 1 §3.3 —
// style containment establishes a fresh counter scope and quote depth
// for the contained element's subtree.
func (s *Style) HasStyleContainment() bool {
	v := s.GetContain()
	if v == "none" {
		return false
	}
	if v == "strict" || v == "content" {
		return true
	}
	return strings.Contains(v, "style")
}

// HasAnyContainment returns true if the element has any form of containment.
func (s *Style) HasAnyContainment() bool {
	v := s.GetContain()
	return v != "none" && v != ""
}

// VerticalAlign represents the vertical-align property value. Mirrors
// blink::EVerticalAlign (core/style/computed_style_constants.h:238-249 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); -webkit-baseline-middle is not
// supported.
type VerticalAlign string

const (
	VerticalAlignBaseline   VerticalAlign = "baseline"
	VerticalAlignSub        VerticalAlign = "sub"
	VerticalAlignSuper      VerticalAlign = "super"
	VerticalAlignTextTop    VerticalAlign = "text-top"
	VerticalAlignTextBottom VerticalAlign = "text-bottom"
	VerticalAlignTop        VerticalAlign = "top"
	VerticalAlignMiddle     VerticalAlign = "middle"
	VerticalAlignBottom     VerticalAlign = "bottom"
	// VerticalAlignLength is a <length> or <percentage> (EVerticalAlign::
	// kLength); GetVerticalAlignOffset gives the offset.
	VerticalAlignLength VerticalAlign = "length"
)

// GetVerticalAlign returns the vertical-align value (default: baseline).
// A length or percentage is VerticalAlignLength; use GetVerticalAlignOffset
// for the offset.
func (s *Style) GetVerticalAlign() VerticalAlign {
	align, ok := s.Get("vertical-align")
	if !ok {
		return VerticalAlignBaseline
	}
	switch va := VerticalAlign(align); va {
	case VerticalAlignBaseline, VerticalAlignSub, VerticalAlignSuper, VerticalAlignTextTop,
		VerticalAlignTextBottom, VerticalAlignTop, VerticalAlignMiddle, VerticalAlignBottom:
		return va
	}
	if IsMathFunction(align) {
		return VerticalAlignLength
	}
	if _, ok := ParsePercentage(align); ok {
		return VerticalAlignLength
	}
	if _, ok := s.GetLengthForVal(align); ok {
		return VerticalAlignLength
	}
	return VerticalAlignBaseline
}

// GetVerticalAlignOffset returns the pixel offset for length-based vertical-align values
// (e.g., "10px" → 10.0). Positive means raise up (toward smaller Y). Returns 0 if not a length.
//
// CSS 2.1 §10.8.1: percentages on vertical-align resolve against the line-height
// of the element itself. calc()/min()/max()/clamp() are accepted per CSS Values 4
// §10 and threaded through the math evaluator with that percent base.
func (s *Style) GetVerticalAlignOffset() float64 {
	if align, ok := s.Get("vertical-align"); ok {
		switch align {
		case "top", "middle", "bottom", "baseline", "sub", "super", "text-top", "text-bottom":
			return 0
		default:
			// Math functions (calc/min/max/clamp): percent base is the
			// element's own line-height per §10.8.1.
			if IsMathFunction(align) {
				if v, ok := s.EvalMathWithBase(align, s.GetLineHeight()); ok {
					return v
				}
				return 0
			}
			// Bare percentage (e.g., "50%"): also against line-height.
			if pct, ok := ParsePercentage(align); ok {
				return pct / 100.0 * s.GetLineHeight()
			}
			if px, ok := s.GetLengthForVal(align); ok {
				return px
			}
		}
	}
	return 0
}

// IsLineHeightNormal returns true when line-height is 'normal' (the initial value).
// When true, the used line-height is the font's line spacing (GetLineHeight).
func (s *Style) IsLineHeightNormal() bool {
	val, ok := s.Get("line-height")
	if !ok {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(val), "normal")
}

// GetLineHeight returns the computed line-height in pixels. line-height:
// normal is the primary font's line spacing (Style.LineSpacing), falling
// back to 1.2 * font-size when no font was measured; Blink's
// ComputedStyle::ComputedLineHeightAsFixed (core/style/computed_style.cc:
// 2440-2449 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). CSS line-height
// accepts unitless numbers (e.g., "1.5") meaning a multiplier of the
// current font-size, unlike other CSS length properties where bare numbers
// are invalid.
func (s *Style) GetLineHeight() float64 {
	if s.IsLineHeightNormal() {
		if s.LineSpacing > 0 {
			return s.LineSpacing
		}
		return s.GetFontSize() * 1.2
	}
	val, _ := s.Get("line-height")
	// Try as a standard CSS length first (px, em, etc.)
	// Use writing-mode-aware ch scale for vertical writing modes.
	if lh, ok := s.GetLengthForVal(val); ok {
		return lh
	}
	// Try as a unitless multiplier (e.g., "1.5" means 1.5 × font-size). Blink
	// holds a number as a percent Length (StyleBuilderConverter::
	// ConvertLineHeight, core/css/resolver/style_builder_converter.cc:
	// 2205-2209), which ComputedLineHeightAsFixed evaluates against the font
	// size rounded to a LayoutUnit, truncating the product
	// (core/style/computed_style.cc:2451-2452; MinimumValueForLengthInternal,
	// platform/geometry/length_functions.cc:60-69), all @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
	val = strings.TrimSpace(val)
	if num, err := strconv.ParseFloat(val, 64); err == nil && num > 0 {
		fontSize := float32(layoutunit.FromFloat64Round(float64(float32(s.GetFontSize()))).Float64())
		product := fontSize * float32(clampToFloat(num*100)) / 100
		return layoutunit.FromFloat64Trunc(min(float64(product), layoutunit.MaxValue.Float64())).Float64()
	}
	// Try as a percentage (e.g., "150%" means 1.5 × font-size)
	if pct, ok := ParsePercentage(val); ok {
		return pct / 100.0 * s.GetFontSize()
	}
	return s.GetFontSize() * 1.2
}

// Phase 9: Table layout

// BorderCollapse represents the border-collapse property value
type BorderCollapse string

const (
	BorderCollapseSeparate BorderCollapse = "separate"
	BorderCollapseCollapse BorderCollapse = "collapse"
)

// GetBorderCollapse returns the border-collapse value (default: separate)
func (s *Style) GetBorderCollapse() BorderCollapse {
	if bc, ok := s.Get("border-collapse"); ok {
		switch bc {
		case "collapse":
			return BorderCollapseCollapse
		}
	}
	return BorderCollapseSeparate
}

// GetBorderSpacing returns the horizontal border-spacing value (default: 0 per CSS 2.1).
// If two values are given (horizontal vertical), returns the first (horizontal) value.
// CSS 2.1 §17.6.1: border-spacing takes one or two <length> values.
// One value → same for horizontal and vertical.
// Two values → first is horizontal, second is vertical.
func (s *Style) GetBorderSpacing() float64 {
	if val, ok := s.Get("border-spacing"); ok {
		// Handle two-value syntax: "96px 96px"
		parts := strings.Fields(val)
		if len(parts) >= 1 {
			if spacing, ok := s.GetLengthForVal(parts[0]); ok {
				return spacing
			}
		}
	}
	return 0 // CSS 2.1 initial value
}

// GetBorderSpacingV returns the vertical border-spacing value (default: 0 per CSS 2.1).
// If only one value is given, it applies to both horizontal and vertical.
// If two values are given (horizontal vertical), returns the second (vertical) value.
func (s *Style) GetBorderSpacingV() float64 {
	if val, ok := s.Get("border-spacing"); ok {
		parts := strings.Fields(val)
		if len(parts) >= 2 {
			if spacing, ok := s.GetLengthForVal(parts[1]); ok {
				return spacing
			}
		}
		// One value: same for both horizontal and vertical
		if len(parts) >= 1 {
			if spacing, ok := s.GetLengthForVal(parts[0]); ok {
				return spacing
			}
		}
	}
	return 0 // CSS 2.1 initial value
}

// TableLayout represents the table-layout property value
type TableLayout string

const (
	TableLayoutAuto  TableLayout = "auto"
	TableLayoutFixed TableLayout = "fixed"
)

// GetCaptionSide returns the caption-side value (default: top)
func (s *Style) GetCaptionSide() string {
	if val, ok := s.Get("caption-side"); ok {
		return val
	}
	return "top"
}

// GetEmptyCells returns the empty-cells value (default: show)
func (s *Style) GetEmptyCells() string {
	if val, ok := s.Get("empty-cells"); ok {
		return val
	}
	return "show"
}

// GetTableLayout returns the table-layout value (default: auto)
func (s *Style) GetTableLayout() TableLayout {
	if val, ok := s.Get("table-layout"); ok {
		if val == "fixed" {
			return TableLayoutFixed
		}
	}
	return TableLayoutAuto
}

// GetColumnCount returns the column-count value (0 means "auto"/not set)
func (s *Style) GetColumnCount() int {
	// "auto" is not an integer, so it reads as 0.
	return s.getPositiveIntegerOr("column-count", 0)
}

// GetColumnWidth returns the column-width value. 0 means "auto"/not set
// (no multi-column behavior from column-width alone). A specified value of
// 0 is clamped up to 1px per CSS Multi-column 1 §3.1: "the used value of
// column-width may differ from the specified value (e.g., if there is not
// enough room) but it will not be less than 1px (or some other minimum)."
// Required by WPT zero-column-width-layout. Font-relative and viewport units
// resolve against this element's font metrics and viewport (GetLengthForVal),
// as Blink's ConvertComputedLength<float> does at style-building time
// (css_properties.json5:7368 @ a9f50e522efa).
func (s *Style) GetColumnWidth() float64 {
	if val, ok := s.Get("column-width"); ok {
		val = strings.TrimSpace(val)
		if val == "auto" {
			return 0
		}
		if w, ok := s.GetLengthForVal(val); ok {
			if w < 1 && w >= 0 {
				return 1
			}
			return w
		}
	}
	return 0
}

// GetColumnSpan returns the column-span value ("none" or "all").
func (s *Style) GetColumnSpan() string {
	if v, ok := s.Get("column-span"); ok {
		v = strings.TrimSpace(strings.ToLower(v))
		if v == "all" {
			return "all"
		}
	}
	return "none"
}

// GetColumnFill returns the column-fill value ("balance", "auto", or "balance-all").
// Default is "balance" per CSS Multicol §3.5.
func (s *Style) GetColumnFill() string {
	if v, ok := s.Get("column-fill"); ok {
		v = strings.TrimSpace(strings.ToLower(v))
		if v == "auto" || v == "balance" || v == "balance-all" {
			return v
		}
	}
	return "balance"
}

// GetBreakBefore returns the break-before value ("auto", "column", "page", etc.).
// Default is "auto" (no forced break).
func (s *Style) GetBreakBefore() string {
	if v, ok := s.Get("break-before"); ok {
		return strings.TrimSpace(strings.ToLower(v))
	}
	return "auto"
}

// GetBreakAfter returns the break-after value ("auto", "column", "page", etc.).
// Default is "auto" (no forced break).
func (s *Style) GetBreakAfter() string {
	if v, ok := s.Get("break-after"); ok {
		return strings.TrimSpace(strings.ToLower(v))
	}
	return "auto"
}

// GetBreakInside returns the break-inside value ("auto", "avoid", "avoid-column",
// "avoid-page"). Default is "auto" (no break-avoidance).
func (s *Style) GetBreakInside() string {
	if v, ok := s.Get("break-inside"); ok {
		return strings.TrimSpace(strings.ToLower(v))
	}
	return "auto"
}

// GetOrphans returns the computed `orphans` value: the minimum number of
// line boxes of a block container left in a fragment before a break
// (CSS Fragmentation 3 §4.4). Initial value 2. Mirrors Blink's
// ComputedStyle::Orphans (css_properties.json5 `orphans`, initial 2 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetOrphans() int {
	return s.getPositiveIntegerOr("orphans", 2)
}

// GetWidows returns the computed `widows` value: the minimum number of line
// boxes of a block container left in a fragment after a break (CSS
// Fragmentation 3 §4.4). Initial value 2. Mirrors Blink's
// ComputedStyle::Widows (css_properties.json5 `widows`, initial 2 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetWidows() int {
	return s.getPositiveIntegerOr("widows", 2)
}

// getPositiveIntegerOr returns prop as an `<integer [1,∞]>`, or initial when
// it is unset or not a positive integer.
func (s *Style) getPositiveIntegerOr(prop string, initial int) int {
	if s == nil {
		return initial
	}
	if val, ok := s.Get(prop); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n > 0 {
			return n
		}
	}
	return initial
}

// GetColumnHeight returns the column-height value in CSS pixels.
// Returns -1 for "auto" (the default) or when unset or invalid.
// CSS Multi-column Level 2 §4.2: auto | <length [0,∞]>; no percentage.
func (s *Style) GetColumnHeight() float64 {
	if val, ok := s.Get("column-height"); ok {
		v := strings.TrimSpace(strings.ToLower(val))
		if v == "" || v == "auto" {
			return -1
		}
		if h, ok := s.GetLengthForVal(v); ok && h >= 0 {
			return h
		}
	}
	return -1
}

// GetColumnWrap returns the column-wrap value ("auto", "nowrap", or "wrap").
// Default is "auto" per CSS Multi-column Level 2 §4.2; "auto" resolves to
// "wrap" when column-height is non-auto, "nowrap" otherwise (Blink:
// ColumnLayoutAlgorithm::ShouldWrapColumns).
func (s *Style) GetColumnWrap() string {
	if v, ok := s.Get("column-wrap"); ok {
		v = strings.TrimSpace(strings.ToLower(v))
		if v == "wrap" || v == "nowrap" {
			return v
		}
	}
	return "auto"
}

// GetColumnGapMulticolWithBase returns the column-gap, a percentage resolved
// against percentBase, the multicol container's content inline size (CSS
// Multicol L1 §2.3); normal is 1em (ResolveColumnGapForMulticol).
func (s *Style) GetColumnGapMulticolWithBase(percentBase float64) float64 {
	return s.multicolGap("column-gap", percentBase)
}

// GetRowGapMulticolWithBase returns the row-gap between column rows in a
// column-wrap: wrap multicol (CSS Multicol L2 §4.2.6), a percentage
// resolved against percentBase, the multicol's content block size, 0 when
// indefinite (negative); normal is 1em, as for column-gap
// (ResolveRowGapForMulticol, length_utils.cc:1370-1374 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetRowGapMulticolWithBase(percentBase float64) float64 {
	return s.multicolGap("row-gap", percentBase)
}

// multicolGap is the gap longhand prop resolved against base, 1em when
// normal.
func (s *Style) multicolGap(prop string, base float64) float64 {
	if gap, ok := s.ResolveGap(prop, base); ok {
		return gap
	}
	return s.GetFontSize()
}

// Phase 10: Flexbox layout

// FlexDirection represents the flex-direction property value
type FlexDirection string

const (
	FlexDirectionRow           FlexDirection = "row"
	FlexDirectionRowReverse    FlexDirection = "row-reverse"
	FlexDirectionColumn        FlexDirection = "column"
	FlexDirectionColumnReverse FlexDirection = "column-reverse"
)

// GetFlexDirection returns the flex-direction value (default: row)
func (s *Style) GetFlexDirection() FlexDirection {
	if dir, ok := s.Get("flex-direction"); ok {
		switch dir {
		case "row-reverse":
			return FlexDirectionRowReverse
		case "column":
			return FlexDirectionColumn
		case "column-reverse":
			return FlexDirectionColumnReverse
		}
	}
	return FlexDirectionRow
}

// FlexWrap represents the flex-wrap property value
type FlexWrap string

const (
	FlexWrapNowrap      FlexWrap = "nowrap"
	FlexWrapWrap        FlexWrap = "wrap"
	FlexWrapWrapReverse FlexWrap = "wrap-reverse"
)

// GetFlexWrap returns the flex-wrap value (default: nowrap)
func (s *Style) GetFlexWrap() FlexWrap {
	if wrap, ok := s.Get("flex-wrap"); ok {
		switch wrap {
		case "wrap":
			return FlexWrapWrap
		case "wrap-reverse":
			return FlexWrapWrapReverse
		}
	}
	return FlexWrapNowrap
}

// JustifyContent represents the justify-content property value
type JustifyContent string

const (
	JustifyContentFlexStart    JustifyContent = "flex-start"
	JustifyContentFlexEnd      JustifyContent = "flex-end"
	JustifyContentCenter       JustifyContent = "center"
	JustifyContentSpaceBetween JustifyContent = "space-between"
	JustifyContentSpaceAround  JustifyContent = "space-around"
	JustifyContentSpaceEvenly  JustifyContent = "space-evenly"
	JustifyContentStretch      JustifyContent = "stretch"
	JustifyContentLeft         JustifyContent = "left"
	JustifyContentRight        JustifyContent = "right"
)

// stripSafeUnsafe removes an optional "safe " or "unsafe " prefix from an alignment value.
// Returns the stripped value and whether "safe" was specified.
func stripSafeUnsafe(val string) (string, bool) {
	if strings.HasPrefix(val, "safe ") {
		return val[5:], true
	}
	if strings.HasPrefix(val, "unsafe ") {
		return val[7:], false
	}
	return val, false
}

// GetJustifyContent returns the justify-content value (default: flex-start).
// Strips any "safe"/"unsafe" prefix; use IsSafeJustifyContent to check the safe flag.
// Note: "normal" resolves to "flex-start" in flex context per CSS Flexbox spec.
func (s *Style) GetJustifyContent() JustifyContent {
	if jc, ok := s.Get("justify-content"); ok {
		jc, _ = stripSafeUnsafe(jc)
		switch jc {
		case "flex-start", "start", "normal":
			return JustifyContentFlexStart
		case "flex-end", "end":
			return JustifyContentFlexEnd
		case "center":
			return JustifyContentCenter
		case "space-between":
			return JustifyContentSpaceBetween
		case "space-around":
			return JustifyContentSpaceAround
		case "space-evenly":
			return JustifyContentSpaceEvenly
		case "stretch":
			return JustifyContentStretch
		case "left":
			return JustifyContentLeft
		case "right":
			return JustifyContentRight
		}
	}
	return JustifyContentFlexStart
}

// IsSafeJustifyContent returns true if justify-content has the "safe" overflow keyword.
func (s *Style) IsSafeJustifyContent() bool {
	if jc, ok := s.Get("justify-content"); ok {
		_, safe := stripSafeUnsafe(jc)
		return safe
	}
	return false
}

// AlignItems represents the align-items property value
type AlignItems string

const (
	AlignItemsNormal       AlignItems = "normal" // initial value; resolves to stretch in flex context
	AlignItemsFlexStart    AlignItems = "flex-start"
	AlignItemsFlexEnd      AlignItems = "flex-end"
	AlignItemsCenter       AlignItems = "center"
	AlignItemsStretch      AlignItems = "stretch"
	AlignItemsBaseline     AlignItems = "baseline"
	AlignItemsLastBaseline AlignItems = "last-baseline"
	AlignItemsSelfStart    AlignItems = "self-start"
	AlignItemsSelfEnd      AlignItems = "self-end"
)

// GetAlignItems returns the align-items value (default: normal, which acts as stretch in flex).
// Strips any "safe"/"unsafe" prefix; use IsSafeAlignItems to check the safe flag.
func (s *Style) GetAlignItems() AlignItems {
	if ai, ok := s.Get("align-items"); ok {
		ai, _ = stripSafeUnsafe(ai)
		switch ai {
		case "normal":
			return AlignItemsNormal
		case "flex-start", "start":
			return AlignItemsFlexStart
		case "flex-end", "end":
			return AlignItemsFlexEnd
		case "center":
			return AlignItemsCenter
		case "baseline", "first baseline":
			return AlignItemsBaseline
		case "last baseline":
			return AlignItemsLastBaseline
		case "stretch":
			return AlignItemsStretch
		case "self-start":
			return AlignItemsSelfStart
		case "self-end":
			return AlignItemsSelfEnd
		}
	}
	return AlignItemsNormal
}

// IsSafeAlignItems returns true if align-items has the "safe" overflow keyword.
func (s *Style) IsSafeAlignItems() bool {
	if ai, ok := s.Get("align-items"); ok {
		_, safe := stripSafeUnsafe(ai)
		return safe
	}
	return false
}

// AlignContent represents the align-content property value
type AlignContent string

const (
	AlignContentNormal       AlignContent = "normal" // initial value; resolves to stretch in flex context
	AlignContentFlexStart    AlignContent = "flex-start"
	AlignContentFlexEnd      AlignContent = "flex-end"
	AlignContentCenter       AlignContent = "center"
	AlignContentStretch      AlignContent = "stretch"
	AlignContentSpaceBetween AlignContent = "space-between"
	AlignContentSpaceAround  AlignContent = "space-around"
	AlignContentSpaceEvenly  AlignContent = "space-evenly"
)

// InternalAlignContentBlockProperty is the UA-only
// -internal-align-content-block property: "center" centers a block
// container's content in the block axis (buttons). Mirrors Blink's
// -internal-align-content-block (css_properties.json5, name_for_methods
// AlignContentBlockCenter @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const InternalAlignContentBlockProperty = "-internal-align-content-block"

// AlignContentBlockCenter reports -internal-align-content-block: center.
// Mirrors ComputedStyle::AlignContentBlockCenter.
func (s *Style) AlignContentBlockCenter() bool {
	v, ok := s.Properties[InternalAlignContentBlockProperty]
	return ok && v == "center"
}

// InternalInlineBlockBaselineEdgeProperty is the UA-only edge a
// baseline-less inline-level box synthesizes its baseline from:
// "margin-box" (the default), "border-box" or "content-box". Mirrors
// ComputedStyle's InlineBlockBaselineEdge field (style/
// computed_style_extra_fields.json5:1060-1064 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which only AdjustStyle sets.
const InternalInlineBlockBaselineEdgeProperty = "-internal-inline-block-baseline-edge"

// InlineBlockBaselineEdge returns the synthesis edge; see
// InternalInlineBlockBaselineEdgeProperty.
func (s *Style) InlineBlockBaselineEdge() string {
	switch v := s.Properties[InternalInlineBlockBaselineEdgeProperty]; v {
	case "border-box", "content-box":
		return v
	}
	return "margin-box"
}

// InternalIgnoreOverflowForInlineBlockBaselineProperty is the UA-only flag
// that keeps a non-visible overflow from forcing an inline-block's baseline
// to be synthesized. Mirrors ComputedStyle::
// ShouldIgnoreOverflowPropertyForInlineBlockBaseline.
const InternalIgnoreOverflowForInlineBlockBaselineProperty = "-internal-ignore-overflow-for-inline-block-baseline"

// ShouldIgnoreOverflowPropertyForInlineBlockBaseline reports the flag; see
// InternalIgnoreOverflowForInlineBlockBaselineProperty.
func (s *Style) ShouldIgnoreOverflowPropertyForInlineBlockBaseline() bool {
	return s.Properties[InternalIgnoreOverflowForInlineBlockBaselineProperty] == "true"
}

// GetAlignContent returns the align-content value (default: normal, which acts as stretch in flex).
// Strips any "safe"/"unsafe" prefix; use IsSafeAlignContent to check the safe flag.
func (s *Style) GetAlignContent() AlignContent {
	if ac, ok := s.Get("align-content"); ok {
		ac, _ = stripSafeUnsafe(ac)
		switch ac {
		case "normal":
			return AlignContentNormal
		case "flex-start", "start":
			return AlignContentFlexStart
		case "flex-end", "end":
			return AlignContentFlexEnd
		case "center":
			return AlignContentCenter
		case "stretch":
			return AlignContentStretch
		case "space-between":
			return AlignContentSpaceBetween
		case "space-around":
			return AlignContentSpaceAround
		case "space-evenly":
			return AlignContentSpaceEvenly
		}
	}
	return AlignContentNormal
}

// IsSafeAlignContent returns true if align-content has the "safe" overflow keyword.
func (s *Style) IsSafeAlignContent() bool {
	if ac, ok := s.Get("align-content"); ok {
		_, safe := stripSafeUnsafe(ac)
		return safe
	}
	return false
}

// GetFlexGrow returns the flex-grow value (default: 0)
func (s *Style) GetFlexGrow() float64 {
	if val, ok := s.Get("flex-grow"); ok {
		if f, ok := parseNumberValue(val, ValueRangeNonNegative, (*CSSMathFunctionValue).IsNumber, s.cssToLengthConversionData); ok && f >= 0 {
			return f
		}
	}
	return 0.0
}

// GetFlexShrink returns the flex-shrink value (default: 1)
func (s *Style) GetFlexShrink() float64 {
	if val, ok := s.Get("flex-shrink"); ok {
		if f, ok := parseNumberValue(val, ValueRangeNonNegative, (*CSSMathFunctionValue).IsNumber, s.cssToLengthConversionData); ok && f >= 0 {
			return f
		}
	}
	return 1.0
}

// FlexBasisValue represents a flex-basis value which can be auto, a length, a percentage, or a calc() expression.
type FlexBasisValue struct {
	IsAuto     bool
	IsContent  bool    // flex-basis: content — always use content size, ignore width/height
	Length     float64 // absolute length in pixels (if not auto and not percentage)
	Percentage float64 // percentage value (if IsPercent)
	IsPercent  bool
	CalcExpr   string // the math-function value (if IsCalc); resolve with the item's Style.EvalMathWithBase
	IsCalc     bool
}

// GetFlexBasisValue returns the structured flex-basis value (default: auto)
func (s *Style) GetFlexBasisValue() FlexBasisValue {
	basis, ok := s.Get("flex-basis")
	if !ok || basis == "auto" {
		return FlexBasisValue{IsAuto: true}
	}
	if basis == "content" {
		return FlexBasisValue{IsContent: true}
	}
	if pct, ok := ParsePercentage(basis); ok {
		return FlexBasisValue{Percentage: pct, IsPercent: true}
	}
	// Math functions — defer percentage resolution until container size is known
	if IsMathFunction(basis) {
		return FlexBasisValue{IsCalc: true, CalcExpr: basis}
	}
	if length, ok := s.GetLengthForVal(basis); ok {
		// CSS Flexbox §7.3.3: flex-basis does not accept negative lengths
		if length < 0 {
			return FlexBasisValue{IsAuto: true}
		}
		return FlexBasisValue{Length: length}
	}
	return FlexBasisValue{IsAuto: true}
}

// GetFlexBasis returns the flex-basis value (default: auto, returns -1 for auto)
// Deprecated: Use GetFlexBasisValue for proper percentage support.
func (s *Style) GetFlexBasis() float64 {
	if basis, ok := s.Get("flex-basis"); ok {
		if basis == "auto" || basis == "content" {
			return -1
		}
		if length, ok := s.GetLengthForVal(basis); ok {
			return length
		}
	}
	return -1
}

// AlignSelf represents the align-self property value
type AlignSelf string

const (
	AlignSelfAuto         AlignSelf = "auto"   // initial value — use container's align-items
	AlignSelfNormal       AlignSelf = "normal" // like auto for flex items
	AlignSelfFlexStart    AlignSelf = "flex-start"
	AlignSelfFlexEnd      AlignSelf = "flex-end"
	AlignSelfCenter       AlignSelf = "center"
	AlignSelfStretch      AlignSelf = "stretch"
	AlignSelfBaseline     AlignSelf = "baseline"
	AlignSelfLastBaseline AlignSelf = "last-baseline"
	AlignSelfSelfStart    AlignSelf = "self-start"
	AlignSelfSelfEnd      AlignSelf = "self-end"
)

// GetAlignSelf returns the align-self value (default: auto).
// "auto" and "normal" both mean: use the container's align-items value.
func (s *Style) GetAlignSelf() AlignSelf {
	if as, ok := s.Get("align-self"); ok {
		as, _ = stripSafeUnsafe(as)
		switch as {
		case "auto":
			return AlignSelfAuto
		case "normal":
			return AlignSelfNormal
		case "flex-start", "start":
			return AlignSelfFlexStart
		case "flex-end", "end":
			return AlignSelfFlexEnd
		case "self-start":
			return AlignSelfSelfStart
		case "self-end":
			return AlignSelfSelfEnd
		case "center":
			return AlignSelfCenter
		case "stretch":
			return AlignSelfStretch
		case "initial":
			// CSS spec: 'initial' for align-self is 'auto' — fall through to auto.
			return AlignSelfAuto
		case "baseline", "first baseline":
			return AlignSelfBaseline
		case "last baseline":
			return AlignSelfLastBaseline
		}
	}
	return AlignSelfAuto
}

// IsSafeAlignSelf returns true if align-self has the "safe" overflow keyword.
func (s *Style) IsSafeAlignSelf() bool {
	if as, ok := s.Get("align-self"); ok {
		_, safe := stripSafeUnsafe(as)
		return safe
	}
	return false
}

// GetOrder returns the order value (default: 0)
func (s *Style) GetOrder() int {
	if order, ok := s.Get("order"); ok {
		var o int
		if _, err := fmt.Sscanf(order, "%d", &o); err == nil {
			return o
		}
	}
	return 0
}

// Phase 11: Pseudo-elements

// ContentValue represents a single value in the content property
type ContentValue struct {
	Type  string // "text", "url", "counter", "counters", "attr", "open-quote", "close-quote"
	Value string // The actual value (text content, URL path, counter name, attr name)

	// Separator is the join string for "counters" (counter list separator).
	// For "counter" and the non-counter Types it is unused.
	Separator string

	// Fallback is the fallback value for "attr" when the attribute is absent.
	// CSS Values 5 §11.5: attr(<name>, <fallback>) — if the attribute is missing
	// or empty, use Fallback instead. Empty string means no fallback (attribute
	// absent → empty string per CSS2.1 legacy; CSS Values 5 allows explicit fallback).
	Fallback string

	// Style is the optional <counter-style> argument for "counter" or
	// "counters", as counterStyleReference reads it. Empty means UA default
	// ("decimal").
	Style string
}

// GetContent returns the content property value for pseudo-elements
// Returns the content string and true if content is set, or "", false if not
func (s *Style) GetContent() (string, bool) {
	if content, ok := s.Get("content"); ok {
		// Handle "none" and "normal" (no content)
		if content == "none" || content == "normal" {
			return "", false
		}

		// Remove quotes from string content
		content = strings.TrimSpace(content)
		if len(content) >= 2 {
			// Remove single or double quotes
			content = CSSStringValue(content)
		}

		return content, true
	}
	return "", false
}

// GetContentValues returns the parsed content property as a list of values
// This handles complex content like: counter(ctr) url(img.png) "text" attr(class)
func (s *Style) GetContentValues() ([]ContentValue, bool) {
	raw, ok := s.Get("content")
	if !ok {
		return nil, false
	}

	// Handle "none" and "normal" (no content)
	raw = strings.TrimSpace(raw)
	if raw == "none" || raw == "normal" {
		return nil, false
	}

	values := ParseContentValues(raw)
	// CSS Lists 3 §counter-functions: if any counter()/counters()
	// name is a CSS-wide keyword (an invalid <custom-ident>), the
	// entire content declaration is invalid and is treated as if
	// `content: normal` were specified. Detect that here so the
	// caller does not silently render the surrounding text.
	for _, v := range values {
		if (v.Type == "counter" || v.Type == "counters") && isCSSWideKeyword(v.Value) {
			return nil, false
		}
	}
	return values, true
}

// isCSSWideKeyword reports whether an identifier is one of the CSS-wide
// keywords reserved against use as a <custom-ident> (CSS Values 4
// §custom-idents). Counter names must be valid <custom-ident>s, so
// `counter(inherit)` is a parse error.
func isCSSWideKeyword(s string) bool {
	kw := asciiToLower(strings.Trim(s, cssWhitespace))
	if kw == "default" || kw == "none" {
		return true
	}
	_, wide := cssWideKeyword(kw)
	return wide
}

// ParseContentValues parses a CSS content value into individual parts
func ParseContentValues(raw string) []ContentValue {
	var values []ContentValue
	raw = strings.TrimSpace(raw)

	for len(raw) > 0 {
		raw = strings.TrimSpace(raw)
		if len(raw) == 0 {
			break
		}

		// Check for quoted string
		if raw[0] == '"' || raw[0] == '\'' {
			// The string token's unescaped value (consumeStringToken).
			text, n, _ := consumeStringToken(raw[1:], raw[0])
			values = append(values, ContentValue{Type: "text", Value: text})
			raw = raw[1+n:]
			continue
		}

		// Check for function-style values: counter(), counters(), url(), attr()
		// First check if the raw string starts with a known function name followed by (
		// (longer "counters" tested before "counter" so the prefix match wins).
		funcIdx := -1
		funcName := ""
		for _, fn := range []string{"counters", "counter", "url", "attr"} {
			if strings.HasPrefix(strings.ToLower(raw), fn+"(") {
				funcIdx = len(fn)
				funcName = fn
				break
			}
		}
		if funcIdx > 0 {
			idx := funcIdx
			// Find matching closing paren
			depth := 1
			start := idx + 1
			end := start
			for end < len(raw) && depth > 0 {
				if raw[end] == '(' {
					depth++
				} else if raw[end] == ')' {
					depth--
				}
				end++
			}
			if depth == 0 {
				arg := strings.TrimSpace(raw[start : end-1])
				switch funcName {
				case "url":
					values = append(values, ContentValue{Type: "url", Value: CSSStringValue(arg)})
				case "counter":
					// counter(name) or counter(name, style)
					name, _, style := splitCounterArgs(arg)
					values = append(values, ContentValue{
						Type:  "counter",
						Value: name,
						Style: counterStyleReference(style),
					})
				case "counters":
					// counters(name, separator [, style])
					name, sepAndStyle, _ := splitCounterArgs(arg)
					// Re-split sepAndStyle by comma to separate the
					// separator (quoted) from the optional style.
					sep, style := splitCountersSepAndStyle(sepAndStyle)
					values = append(values, ContentValue{
						Type:      "counters",
						Value:     name,
						Separator: sep,
						Style:     counterStyleReference(style),
					})
				case "attr":
					// CSS Values 5 §11.5: attr(<name> [<type>]?, <fallback>?)
					// The legacy CSS2.1 form is attr(<name>) — no type or fallback.
					// Newer form: attr(<name> type(<type>), <fallback>) or
					// attr(<name>, <fallback>) — split at the first top-level comma.
					attrName, attrFallback := parseAttrNameAndFallback(arg)
					values = append(values, ContentValue{
						Type:     "attr",
						Value:    attrName,
						Fallback: attrFallback,
					})
				}
				raw = raw[end:]
				continue
			}
		}

		// Check for keywords
		lowerRaw := strings.ToLower(raw)
		if strings.HasPrefix(lowerRaw, "open-quote") {
			values = append(values, ContentValue{Type: "open-quote", Value: ""})
			raw = raw[10:]
			continue
		}
		if strings.HasPrefix(lowerRaw, "close-quote") {
			values = append(values, ContentValue{Type: "close-quote", Value: ""})
			raw = raw[11:]
			continue
		}
		if strings.HasPrefix(lowerRaw, "no-open-quote") {
			raw = raw[13:]
			continue
		}
		if strings.HasPrefix(lowerRaw, "no-close-quote") {
			raw = raw[14:]
			continue
		}

		// Unknown content - skip to next space or take rest
		if idx := strings.IndexAny(raw, " \t"); idx > 0 {
			raw = raw[idx:]
		} else {
			break
		}
	}

	return values
}

// parseAttrNameAndFallback parses the argument string inside attr(…) for use
// in the CSS content property (CSS Values 5 §11.5 legacy/no-type form).
//
// Forms handled:
//
//	attr(name)                     → name="name", fallback="" (hasFallback=false)
//	attr(name, "fallback text")    → name="name", fallback="fallback text", hasFallback=true
//	attr(name, invalid-ident)      → name="name", fallback="", hasFallback=false (non-string ident is invalid for string-type content)
//	attr(name type(<type>), ...)   → name="name" (type portion stripped), fallback if present
//
// The typed attr() extension (type(<type>)) is stripped for the content-property
// path since content attr() always resolves to a string regardless of type.
// Type-aware resolution for non-content properties is handled in resolveAttrInValue.
//
// CSS Values 5 §11.5: for string-type attr() (the content property default),
// the fallback MUST be a <string> (quoted). An unquoted identifier is not a
// valid string fallback and is treated as if no fallback were provided.
func parseAttrNameAndFallback(arg string) (name, fallback string) {
	arg = strings.TrimSpace(arg)
	// Split at the first top-level comma (separates name[+type] from fallback).
	commaIdx := indexTopLevel(arg, ',')
	rawName := arg
	rawFallback := ""
	hasFallback := false
	if commaIdx >= 0 {
		rawName = strings.TrimSpace(arg[:commaIdx])
		rawFallback = strings.TrimSpace(arg[commaIdx+1:])
		hasFallback = true
	}
	// Strip type annotation from the name part: "name type(<type>)" → "name".
	// The type keyword is separated by whitespace.
	if idx := strings.IndexByte(rawName, ' '); idx >= 0 {
		rawName = strings.TrimSpace(rawName[:idx])
	}
	if !hasFallback {
		return rawName, ""
	}
	// Fallback must be a <string> (quoted) for string-type content attr.
	// An unquoted identifier fallback is invalid for the string type and resolves to empty.
	if len(rawFallback) >= 2 {
		if isQuotedStringValue(rawFallback) {
			return rawName, CSSStringValue(rawFallback)
		}
	}
	// Non-quoted fallback: invalid for string type → treat as no usable fallback.
	return rawName, ""
}

// splitCounterArgs splits a counter()/counters() argument string at
// its first top-level comma, returning (name, rest, style).
//
//	counter(c)              -> ("c", "", "")
//	counter(c, decimal)     -> ("c", "", "decimal")
//	counters(c, ".")        -> ("c", `"."`, "")
//	counters(c, ".", lower-alpha) -> ("c", `"."`, "lower-alpha")
//
// For counter() (two parts) name and style. For counters() (two or
// three parts) call splitCountersSepAndStyle on `rest` afterward.
func splitCounterArgs(arg string) (name, rest, style string) {
	first := indexTopLevel(arg, ',')
	if first < 0 {
		return strings.TrimSpace(arg), "", ""
	}
	name = strings.TrimSpace(arg[:first])
	tail := strings.TrimSpace(arg[first+1:])
	return name, tail, tail
}

// splitCountersSepAndStyle splits the tail of a counters() argument
// into the separator (quoted string, returned with quotes stripped)
// and an optional style identifier. The tail is the substring after
// the first top-level comma of counters(name, ...).
//
//	`"."` -> (".", "")
//	`".", decimal` -> (".", "decimal")
func splitCountersSepAndStyle(tail string) (sep, style string) {
	tail = strings.TrimSpace(tail)
	if tail == "" {
		return "", ""
	}
	// The separator must be a quoted string; find its end.
	if tail[0] != '"' && tail[0] != '\'' {
		// Malformed — keep what we have as the separator literal.
		// Try to split off a trailing style identifier.
		if comma := strings.IndexByte(tail, ','); comma >= 0 {
			return strings.TrimSpace(tail[:comma]), strings.TrimSpace(tail[comma+1:])
		}
		return tail, ""
	}
	// The separator is the string token's unescaped value.
	sep, n, _ := consumeStringToken(tail[1:], tail[0])
	rest := strings.TrimSpace(tail[1+n:])
	if strings.HasPrefix(rest, ",") {
		style = strings.TrimSpace(rest[1:])
	}
	return sep, style
}

// Phase 15: CSS Grid properties

// GridTrack represents a single grid track (column or row)
type GridTrack struct {
	Size            float64     // Size in pixels (0 for auto)
	Auto            bool        // true if track is auto-sized
	Fr              float64     // fractional unit value (0 if not fr)
	Percent         float64     // percentage value (e.g., 75 for "75%")
	IsMinMax        bool        // true if this is a minmax() track
	MinSize         float64     // minimum size (px) for minmax()
	MaxFr           float64     // maximum as fr value for minmax()
	MaxSize         float64     // maximum as fixed size (px) for minmax()
	MaxAuto         bool        // true if max is "auto" for minmax()
	MinContent      bool        // true if value is "min-content"
	MaxContent      bool        // true if value is "max-content"
	IsFitContent    bool        // true if this is a fit-content() track
	FitContentMax   float64     // argument to fit-content() in pixels
	AutoFill        bool        // true if this is a repeat(auto-fill, ...) sentinel
	AutoFit         bool        // true if this is a repeat(auto-fit, ...) sentinel
	AutoFitExpanded bool        // true if this track was expanded from an auto-fit repetition
	AutoTemplate    []GridTrack // template tracks for auto-fill/auto-fit
	IsSubgrid       bool        // true if this represents a "subgrid" keyword
	// MinBreadthType and MaxBreadthType are a minmax() track's minimum and
	// maximum sizing functions when they are not lengths: auto,
	// min-content or max-content. The zero value, GridTrackBreadthFixed,
	// means the bound is what the fields above say (MinSize; MaxSize,
	// MaxFr or MaxAuto).
	MinBreadthType GridTrackBreadthType
	MaxBreadthType GridTrackBreadthType
}

// GridTrackBreadthType is the kind of a grid track's minimum or maximum
// breadth. Blink keeps each breadth as a Length (GridTrackSize::
// MinTrackBreadth / MaxTrackBreadth, core/style/grid_track_size.h:132-133)
// whose type is one of Length::Type's (platform/geometry/length.h:116-126 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); these are the ones a minmax()
// bound can take besides a flexible maximum, which MaxFr holds.
type GridTrackBreadthType uint8

const (
	// GridTrackBreadthFixed is Length::kFixed: the bound is the track's
	// length fields.
	GridTrackBreadthFixed GridTrackBreadthType = iota
	// GridTrackBreadthAuto is Length::kAuto.
	GridTrackBreadthAuto
	// GridTrackBreadthMinContent is Length::kMinContent.
	GridTrackBreadthMinContent
	// GridTrackBreadthMaxContent is Length::kMaxContent.
	GridTrackBreadthMaxContent
)

// gridTrackList parses the track list property prop (grid-template-columns /
// -rows, grid-auto-columns / -rows) with this style's conversion data, so a
// breadth's font-relative and viewport units resolve against the element.
// Mirrors StyleBuilderConverter::ConvertGridTrackList and
// ConvertGridTrackSizeList, which convert every breadth with
// state.CssToLengthConversionData() (core/css/resolver/
// style_builder_converter.cc:1693-1833, :1671-1691 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) gridTrackList(prop string) ([]GridTrack, map[string]int) {
	if val, ok := s.Get(prop); ok {
		return parseGridTracksWithNames(val, s.cssToLengthConversionData())
	}
	return nil, nil
}

// GetGridTemplateColumns parses grid-template-columns and returns track sizes
func (s *Style) GetGridTemplateColumns() []GridTrack {
	tracks, _ := s.gridTrackList("grid-template-columns")
	return tracks
}

// GetGridTemplateRows parses grid-template-rows and returns track sizes
func (s *Style) GetGridTemplateRows() []GridTrack {
	tracks, _ := s.gridTrackList("grid-template-rows")
	return tracks
}

// GetGridTemplateColumnsWithNames parses grid-template-columns and returns track sizes
// along with a map of named grid lines (name → 1-indexed line number).
func (s *Style) GetGridTemplateColumnsWithNames() ([]GridTrack, map[string]int) {
	return s.gridTrackList("grid-template-columns")
}

// GetGridTemplateRowsWithNames parses grid-template-rows and returns track sizes
// along with a map of named grid lines (name → 1-indexed line number).
func (s *Style) GetGridTemplateRowsWithNames() ([]GridTrack, map[string]int) {
	return s.gridTrackList("grid-template-rows")
}

// GetGridTemplateColumnsIsSubgrid returns true if grid-template-columns is "subgrid".
func (s *Style) GetGridTemplateColumnsIsSubgrid() bool {
	if val, ok := s.Get("grid-template-columns"); ok {
		return isSubgridValue(val)
	}
	return false
}

// GetGridTemplateRowsIsSubgrid returns true if grid-template-rows is "subgrid".
func (s *Style) GetGridTemplateRowsIsSubgrid() bool {
	if val, ok := s.Get("grid-template-rows"); ok {
		return isSubgridValue(val)
	}
	return false
}

// GetGridAutoFlow returns the grid-auto-flow value ("row" or "column").
func (s *Style) GetGridAutoFlow() string {
	if val, ok := s.Get("grid-auto-flow"); ok {
		val = strings.TrimSpace(val)
		// grid-auto-flow can be "row", "column", "row dense", "column dense", etc.
		if strings.HasPrefix(val, "column") {
			return "column"
		}
	}
	return "row"
}

// gridAutoTrack returns the first track of the implicit track property prop
// (grid-auto-rows or grid-auto-columns), nil when it is unset or has none.
func (s *Style) gridAutoTrack(prop string) *GridTrack {
	if tracks, _ := s.gridTrackList(prop); len(tracks) > 0 {
		return &tracks[0]
	}
	return nil
}

// GetGridAutoRows returns the grid-auto-rows track size for implicit rows
func (s *Style) GetGridAutoRows() *GridTrack {
	return s.gridAutoTrack("grid-auto-rows")
}

// GetGridAutoColumns returns the grid-auto-columns track size for implicit columns
func (s *Style) GetGridAutoColumns() *GridTrack {
	return s.gridAutoTrack("grid-auto-columns")
}

// expandRepeatTracks expands repeat() notation in grid track lists.
// For repeat(N, trackList): returns N copies of the track list tokens.
// For repeat(auto-fill, trackList): returns a single sentinel token "auto-fill:trackList".
// For repeat(auto-fit, trackList): returns a single sentinel token "auto-fit:trackList".
func expandRepeatTracks(parts []string) []string {
	var result []string
	for _, part := range parts {
		if strings.HasPrefix(part, "repeat(") && strings.HasSuffix(part, ")") {
			inner := strings.TrimSpace(part[7 : len(part)-1]) // strip "repeat(" and ")"
			// Find the first comma at depth 0
			commaIdx := indexTopLevel(inner, ',')
			if commaIdx < 0 {
				// Malformed repeat(), pass through as-is
				result = append(result, part)
				continue
			}
			countStr := strings.TrimSpace(inner[:commaIdx])
			trackListStr := strings.TrimSpace(inner[commaIdx+1:])

			if countStr == "auto-fill" || countStr == "auto-fit" {
				// Sentinel token: "auto-fill:trackList" or "auto-fit:trackList"
				result = append(result, countStr+":"+trackListStr)
			} else {
				// Numeric repeat: expand N times
				count := 0
				if n, err := strconv.Atoi(countStr); err == nil && n > 0 {
					count = n
				}
				templateParts := splitComponentValues(trackListStr)
				for i := 0; i < count; i++ {
					result = append(result, templateParts...)
				}
			}
		} else {
			result = append(result, part)
		}
	}
	return result
}

// parseGridTracksWithNames parses grid track definitions and also extracts named line names.
// Named lines like [left] in "100px [left] 200px [right]" map the name to the line index (1-indexed).
// Line 1 is before track 1, line 2 is between track 1 and 2, etc.
// Returns (tracks, lineNames map[name]lineNumber). A breadth's length resolves
// against the conversion data ctx (ConvertGridTrackBreadth →
// ConvertLengthOrAuto, core/css/resolver/style_builder_converter.cc:122-142 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func parseGridTracksWithNames(val string, ctx calcContext) ([]GridTrack, map[string]int) {
	if val == "none" {
		return nil, nil
	}
	if isSubgridValue(val) {
		return []GridTrack{{IsSubgrid: true}}, nil
	}

	tracks := make([]GridTrack, 0)
	lineNames := make(map[string]int)
	rawParts := splitComponentValues(val)
	parts := expandRepeatTracks(rawParts)

	// currentLine is 1-indexed: line 1 is before the first track
	currentLine := 1
	pendingNames := []string{} // names to assign to the next line

	for _, part := range parts {
		// Named line: [name] or [name1 name2]
		if strings.HasPrefix(part, "[") && strings.HasSuffix(part, "]") {
			inner := part[1 : len(part)-1]
			for _, name := range strings.Fields(inner) {
				pendingNames = append(pendingNames, name)
			}
			continue
		}

		// Assign pending names to current line before this track
		for _, name := range pendingNames {
			if _, exists := lineNames[name]; !exists {
				lineNames[name] = currentLine
			}
		}
		pendingNames = pendingNames[:0]

		// Parse the track itself
		var newTrack *GridTrack
		if strings.HasPrefix(part, "auto-fill:") || strings.HasPrefix(part, "auto-fit:") {
			colonIdx := strings.Index(part, ":")
			mode := part[:colonIdx]
			trackListStr := part[colonIdx+1:]
			templateTracks, _ := parseGridTracksWithNames(trackListStr, ctx)
			sentinel := GridTrack{AutoTemplate: templateTracks}
			if mode == "auto-fill" {
				sentinel.AutoFill = true
			} else {
				sentinel.AutoFit = true
			}
			newTrack = &sentinel
		} else if part == "auto" {
			t := GridTrack{Auto: true}
			newTrack = &t
		} else if part == "min-content" {
			t := GridTrack{MinContent: true}
			newTrack = &t
		} else if part == "max-content" {
			t := GridTrack{MaxContent: true}
			newTrack = &t
		} else if strings.HasPrefix(part, "minmax(") && strings.HasSuffix(part, ")") {
			if track, ok := parseGridMinMaxTrack(part[7:len(part)-1], ctx); ok {
				newTrack = &track
			}
		} else if strings.HasPrefix(part, "fit-content(") && strings.HasSuffix(part, ")") {
			argStr := strings.TrimSpace(part[12 : len(part)-1])
			if size, ok := parseLengthFullWithCh(argStr, ctx); ok {
				t := GridTrack{IsFitContent: true, FitContentMax: size}
				newTrack = &t
			}
		} else if strings.HasSuffix(part, "fr") {
			frStr := strings.TrimSuffix(part, "fr")
			if fr, err := strconv.ParseFloat(frStr, 64); err == nil {
				t := GridTrack{Fr: fr}
				newTrack = &t
			}
		} else if strings.HasSuffix(part, "%") {
			numStr := strings.TrimSuffix(part, "%")
			if pct, err := strconv.ParseFloat(numStr, 64); err == nil {
				t := GridTrack{Percent: pct}
				newTrack = &t
			}
		} else if size, ok := parseLengthFullWithCh(part, ctx); ok {
			t := GridTrack{Size: size}
			newTrack = &t
		}

		if newTrack != nil {
			tracks = append(tracks, *newTrack)
			currentLine++ // advance to the line after this track
		}
	}

	// Handle trailing named lines (after last track)
	for _, name := range pendingNames {
		if _, exists := lineNames[name]; !exists {
			lineNames[name] = currentLine
		}
	}

	if len(lineNames) == 0 {
		return tracks, nil
	}
	return tracks, lineNames
}

// parseGridMinMaxTrack parses the arguments of a minmax() track. Each bound
// keeps its sizing function: a length, or auto, min-content or max-content
// as its breadth type, and the maximum may be flexible (GridTrackSize's
// min and max breadths, core/style/grid_track_size.h:132-133 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ok is false without a comma.
// ctx is the conversion data a length bound resolves against.
func parseGridMinMaxTrack(inner string, ctx calcContext) (track GridTrack, ok bool) {
	commaIdx := strings.Index(inner, ",")
	if commaIdx < 0 {
		return GridTrack{}, false
	}
	minStr := strings.TrimSpace(inner[:commaIdx])
	maxStr := strings.TrimSpace(inner[commaIdx+1:])
	track = GridTrack{IsMinMax: true}
	if kind, isKeyword := gridTrackBreadthKeyword(minStr); isKeyword {
		track.MinBreadthType = kind
	} else if size, ok := parseLengthFullWithCh(minStr, ctx); ok {
		track.MinSize = size
	}
	if strings.HasSuffix(maxStr, "fr") {
		if fr, err := strconv.ParseFloat(strings.TrimSuffix(maxStr, "fr"), 64); err == nil {
			track.MaxFr = fr
		}
	} else if maxStr == "auto" {
		track.MaxAuto = true
	} else if kind, isKeyword := gridTrackBreadthKeyword(maxStr); isKeyword {
		track.MaxBreadthType = kind
	} else if size, ok := parseLengthFullWithCh(maxStr, ctx); ok {
		track.MaxSize = size
	}
	return track, true
}

// gridTrackBreadthKeyword maps a track breadth keyword to its type.
func gridTrackBreadthKeyword(v string) (GridTrackBreadthType, bool) {
	switch v {
	case "auto":
		return GridTrackBreadthAuto, true
	case "min-content":
		return GridTrackBreadthMinContent, true
	case "max-content":
		return GridTrackBreadthMaxContent, true
	}
	return GridTrackBreadthFixed, false
}

// ResolveGap resolves the gap longhand prop (row-gap or column-gap): a
// length with the element's conversion data (em, vh, ...), and a percentage,
// alone or in a math function, against base, its axis's available size,
// clamped to 0 when indefinite (base < 0); normal or unset is not a length.
// The clamped size is always a percentage base, 0 included, so a calc() or
// max() gap keeps its length there (MinimumValueForLength(gap,
// available.ClampIndefiniteToZero()): CalculateGutterSize,
// core/layout/grid/grid_track_sizing_algorithm.cc:156-176 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) ResolveGap(prop string, base float64) (float64, bool) {
	if v, ok := s.Get(prop); !ok || strings.TrimSpace(v) == "normal" {
		return 0, false
	}
	gap, ok := s.ResolveLengthPercentage(prop, max(base, 0))
	return max(0, gap), ok
}

// GridAreaInfo holds grid area placement (1-indexed, end exclusive)
type GridAreaInfo struct {
	RowStart, RowEnd, ColStart, ColEnd int
}

// GetGridTemplateAreas returns the named areas of grid-template-areas,
// read with ParseGridTemplateAreasRow (parseGridTemplateAreasRow), or nil
// for none or a value that is not valid.
func (s *Style) GetGridTemplateAreas() map[string]GridAreaInfo {
	v, ok := s.Get("grid-template-areas")
	if !ok || v == "" || v == "none" {
		return nil
	}
	spans, ok := parseGridTemplateAreas(splitComponentValues(v))
	if !ok {
		return nil
	}
	areas := make(map[string]GridAreaInfo, len(spans))
	for name, a := range spans {
		areas[name] = GridAreaInfo{RowStart: a.rowStart + 1, RowEnd: a.rowEnd + 1, ColStart: a.colStart + 1, ColEnd: a.colEnd + 1}
	}
	return areas
}

// GridLine is a parsed <grid-line>: auto, a span (a count and/or a
// name), or an explicit line (an integer and/or a name). Mirrors
// css_parsing_utils::ConsumeGridLine (core/css/properties/
// css_parsing_utils.cc:7282-7374 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type GridLine struct {
	Auto    bool
	Span    bool
	Integer int    // the line number, or the span count; 0 when absent
	Name    string // the <custom-ident>; "" when absent
}

// GridMaxTracks is the largest line number or span count a grid line
// keeps: Blink's kGridMaxTracks (core/style/grid_position.h:45 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const GridMaxTracks = 10000000

// IsCustomIdent reports whether the line is a lone <custom-ident>, the
// value a grid shorthand copies to an omitted end (IsCustomIdentValue in
// GridArea::ParseShorthand and ConsumeGridItemPositionShorthand).
func (l GridLine) IsCustomIdent() bool {
	return !l.Auto && !l.Span && l.Integer == 0 && l.Name != ""
}

// ParseGridLine parses a <grid-line> value: `auto`; `span`, first or last,
// with an integer of at least 1 and/or a <custom-ident> in any order; or a
// non-zero integer and/or a <custom-ident> in any order. A bare `span`, a
// repeated part or any other token is invalid. Integers clamp to
// GridMaxTracks, as StyleBuilderConverter::ConvertGridPosition clamps them
// (core/css/resolver/style_builder_converter.cc:1586-1591 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ParseGridLine(v string) (GridLine, bool) {
	tokens := strings.Fields(v)
	if len(tokens) == 1 && strings.EqualFold(tokens[0], "auto") {
		return GridLine{Auto: true}, true
	}
	var l GridLine
	hasInteger := false
	for i, tok := range tokens {
		switch n, isInt := gridLineInteger(tok); {
		case strings.EqualFold(tok, "span"):
			if l.Span || (i != 0 && i != len(tokens)-1) {
				return GridLine{}, false
			}
			l.Span = true
		case isInt:
			if hasInteger {
				return GridLine{}, false
			}
			l.Integer, hasInteger = n, true
		case isGridLineIdent(tok):
			if l.Name != "" {
				return GridLine{}, false
			}
			l.Name = tok
		default:
			return GridLine{}, false
		}
	}
	switch {
	case !hasInteger && l.Name == "":
		return GridLine{}, false
	case l.Span && hasInteger && l.Integer < 1:
		return GridLine{}, false
	case l.Span && !hasInteger:
		l.Integer = 1
	case !l.Span && hasInteger && l.Integer == 0:
		return GridLine{}, false
	}
	return l, true
}

// gridLineInteger parses an <integer> token, clamped to GridMaxTracks: one
// too large for an int is still an integer, and clamps like any other.
func gridLineInteger(tok string) (int, bool) {
	digits := strings.TrimLeft(tok, "+-")
	if digits == "" || len(tok)-len(digits) > 1 || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(tok)
	if err != nil { // out of range: only the sign matters
		n = GridMaxTracks
		if tok[0] == '-' {
			n = -GridMaxTracks
		}
	}
	return max(-GridMaxTracks, min(n, GridMaxTracks)), true
}

// isGridLineIdent reports whether tok is a <custom-ident> a grid line may
// name: an identifier other than the CSS-wide keywords, auto and span
// (ConsumeCustomIdentForGridLine).
func isGridLineIdent(tok string) bool {
	if _, wide := cssWideKeyword(tok); wide {
		return false
	}
	switch asciiToLower(tok) {
	case "auto", "span", "default":
		return false
	}
	return isIdentToken(tok)
}

// GetGridLine is the parsed value of a grid placement longhand
// (grid-row-start and the like); unset or invalid is auto.
func (s *Style) GetGridLine(prop string) GridLine {
	if v, ok := s.Get(prop); ok {
		if l, ok := ParseGridLine(v); ok {
			return l
		}
	}
	return GridLine{Auto: true}
}

// expandGridShorthand is Grid::ParseShorthand
// (core/css/properties/shorthands/shorthands_custom.cc:3773 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An invalid value sets nothing.
func expandGridShorthand(style *Style, value string) {
	values, ok := consumeGridShorthand(newComponentStream(value))
	if !ok {
		return
	}
	for i, lh := range shorthandLonghands["grid"] {
		style.Set(lh, values[i])
	}
}

// consumeGridShorthand parses a grid value into its longhands' values, in
// shorthandLonghands order. A <'grid-template'> sets the template longhands
// and leaves the auto ones implicit initial values. Otherwise the value is
// [ auto-flow && dense? ] <'grid-auto-rows'>? / <'grid-template-columns'>
// or <'grid-template-rows'> / [ auto-flow && dense? ] <'grid-auto-columns'>?,
// which sets the template longhands it does not name to none, and an
// omitted auto track list is an implicit initial value. "initial" stands for
// Blink's implicit values, which the serializer tells apart from specified
// ones (GetShorthandValueForGrid).
func consumeGridShorthand(s *componentStream) (values [6]string, ok bool) {
	const rows, columns, flow, autoRows, autoColumns = 0, 1, 3, 4, 5
	start := s.save()
	if r, c, a, ok := consumeGridTemplateShorthand(s); ok && s.atEnd() {
		return [6]string{r, c, a, "initial", "initial", "initial"}, true
	}
	s.restore(start)
	values = [6]string{"none", "none", "none", "", "initial", "initial"}
	if id := s.peekIdent(); id == "auto-flow" || id == "dense" {
		if values[flow], ok = consumeImplicitAutoFlow(s, "row"); !ok {
			return values, false
		}
		if !s.consumeSlash() {
			p := s.save()
			if !consumeGridTrackList(s, gridAuto) {
				return values, false
			}
			values[autoRows] = s.since(p)
			if !s.consumeSlash() {
				return values, false
			}
		}
		p := s.save()
		if !consumeGridTemplatesRowsOrColumns(s) {
			return values, false
		}
		values[columns] = s.since(p)
	} else {
		p := s.save()
		if !consumeGridTemplatesRowsOrColumns(s) {
			return values, false
		}
		values[rows] = s.since(p)
		if !s.consumeSlash() {
			return values, false
		}
		if values[flow], ok = consumeImplicitAutoFlow(s, "column"); !ok {
			return values, false
		}
		if p := s.save(); consumeGridTrackList(s, gridAuto) {
			values[autoColumns] = s.since(p)
		}
	}
	return values, s.atEnd()
}

// consumeImplicitAutoFlow is ConsumeImplicitAutoFlow (shorthands_custom.cc:
// 3743): [ auto-flow && dense? ], as the grid-auto-flow value for direction
// (dense alone for a dense row flow).
func consumeImplicitAutoFlow(s *componentStream, direction string) (string, bool) {
	var dense bool
	switch {
	case s.consumeIdent("auto-flow") != "":
		dense = s.consumeIdent("dense") != ""
	case s.consumeIdent("dense") != "":
		if s.consumeIdent("auto-flow") == "" {
			return "", false
		}
		dense = true
	default:
		return "", false
	}
	switch {
	case !dense:
		return direction, true
	case direction == "row":
		return "dense", true
	}
	return direction + " dense", true
}

// expandGridLineShorthand expands grid-area, grid-row or grid-column into
// its longhands, in its order. An omitted value copies the value at from[i]
// when that is a lone <custom-ident>, and is auto otherwise. An invalid
// value sets nothing. Mirrors GridArea::ParseShorthand
// (core/css/properties/shorthands/shorthands_custom.cc:3620-3690) and
// ConsumeGridItemPositionShorthand (css_parsing_utils.cc:7569-7595) @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func expandGridLineShorthand(style *Style, value string, longhands []string, from []int) {
	parts := strings.Split(value, "/")
	if len(parts) > len(longhands) {
		return
	}
	lines := make([]GridLine, len(longhands))
	values := make([]string, len(longhands))
	for i, part := range parts {
		l, ok := ParseGridLine(part)
		if !ok {
			return
		}
		lines[i], values[i] = l, strings.TrimSpace(part)
	}
	for i := len(parts); i < len(longhands); i++ {
		if src := lines[from[i]]; src.IsCustomIdent() {
			lines[i], values[i] = src, values[from[i]]
		} else {
			lines[i], values[i] = GridLine{Auto: true}, "auto"
		}
	}
	for i, prop := range longhands {
		style.Set(prop, values[i])
	}
}

// JustifyItems represents the justify-items property value for grid
type JustifyItems string

const (
	JustifyItemsStart   JustifyItems = "start"
	JustifyItemsEnd     JustifyItems = "end"
	JustifyItemsCenter  JustifyItems = "center"
	JustifyItemsStretch JustifyItems = "stretch"
)

// GetJustifyItems returns the justify-items value (default: stretch)
func (s *Style) GetJustifyItems() JustifyItems {
	if val, ok := s.Get("justify-items"); ok {
		switch val {
		case "start":
			return JustifyItemsStart
		case "end":
			return JustifyItemsEnd
		case "center":
			return JustifyItemsCenter
		}
	}
	return JustifyItemsStretch
}

// Note: We can reuse AlignItems from flexbox for align-items in grid

// Phase 16: CSS Transforms

// Transform returns the computed `transform` list. Mirrors
// ComputedStyle::Transform(): the cascade computes it once lengths can be
// absolutized (applyTransformConversions) and `inherit` copies the parent's
// computed list (resolveInheritKeywords); a style built outside the cascade
// computes it from the property text against its own conversion data.
func (s *Style) Transform() TransformOperations {
	if s.transform != nil && s.transform.source == s.Properties["transform"] {
		return s.transform.ops
	}
	val, ok := s.Get("transform")
	if !ok {
		return TransformOperations{}
	}
	return CreateTransformOperations(val, s.cssToLengthConversionData())
}

// GetTransformOrigin returns the computed transform-origin. Mirrors
// ComputedStyle::GetTransformOrigin(), computed and inherited like Transform.
func (s *Style) GetTransformOrigin() TransformOrigin {
	if s.transformOrigin != nil && s.transformOrigin.source == s.Properties["transform-origin"] {
		return s.transformOrigin.origin
	}
	val, ok := s.Get("transform-origin")
	if !ok {
		return initialTransformOrigin
	}
	return convertTransformOrigin(val, s.cssToLengthConversionData())
}

// applyTransformConversions computes the transform and transform-origin
// values at computed-value time, the StyleBuilderConverter step
// (ConvertTransformOperations / ConvertTransformOrigin,
// style_builder_converter.cc:3269, :3276 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A value `inherit` copied for
// the current text is kept; anything else recomputes against the current
// font, so a caller that changed the text or the font (transitions) can
// re-run it.
func (s *Style) applyTransformConversions() {
	if t := s.transform; t == nil || !t.inherited || t.source != s.Properties["transform"] {
		s.transform = nil
		s.transform = &computedTransform{ops: s.Transform(), source: s.Properties["transform"]}
	}
	for i, prop := range independentTransformProperties {
		if c := s.independent[i]; c == nil || !c.inherited || c.source != s.Properties[prop] {
			s.independent[i] = &computedIndependentTransform{op: s.convertIndependentTransform(i), source: s.Properties[prop]}
		}
	}
	if o := s.transformOrigin; o == nil || !o.inherited || o.source != s.Properties["transform-origin"] {
		s.transformOrigin = nil
		s.transformOrigin = &computedTransformOrigin{origin: s.GetTransformOrigin(), source: s.Properties["transform-origin"]}
	}
}

// inheritComputedValue copies the parent's computed value for a property
// whose computed value is not its text, after inheritance or `inherit`
// copied the text: the child takes the parent's absolutized lengths, not its
// specified em (Blink's StyleBuilder ApplyInherit copies
// ComputedStyle::Transform() / GetTransformOrigin()), and the tree scope of
// a counter style name with the name.
func inheritComputedValue(style, parentStyle *Style, property string) {
	switch property {
	case "list-style-type", "content":
		*style.counterStyleNameScope(property) = *parentStyle.counterStyleNameScope(property)
	case "animation-name":
		style.animationNameTreeScope = parentStyle.animationNameTreeScope
		style.animationNameInherited = true
	case "font-size":
		// The keyword and whether the size is absolute are inherited with
		// it: StyleBuilder's ApplyInherit sets the parent's
		// FontDescription::GetSize().
		style.fontSize = computedFontSize{size: parentStyle.getSize(), source: style.Properties[property]}
	case "transform":
		style.transform = &computedTransform{ops: parentStyle.Transform(), source: style.Properties[property], inherited: true}
	case "transform-origin":
		style.transformOrigin = &computedTransformOrigin{origin: parentStyle.GetTransformOrigin(), source: style.Properties[property], inherited: true}
	case "translate", "rotate", "scale":
		for i, prop := range independentTransformProperties {
			if prop == property {
				style.independent[i] = &computedIndependentTransform{op: parentStyle.independentTransform(i), source: style.Properties[property], inherited: true}
			}
		}
	}
}

// HasTransformOperations mirrors ComputedStyle::HasTransformOperations
// (computed_style.h:2128-2130 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasTransformOperations() bool { return !s.Transform().IsEmpty() }

// parseScaleFactor parses a scale factor — an argument of scale(), scaleX(),
// scaleY(), scaleZ() or scale3d(), or a component of the scale property — as
// a unitless number or a <percentage> (pct/100); ctx resolves the relative
// lengths of a math function. Mirrors Blink's scale handling
// (core/css/resolver/transform_builder.cc:137-176 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which resolves scale factors via
// CSSPrimitiveValue::ComputeNumber for both forms, per CSS Transforms L1
// §funcdef-scale.
func parseScaleFactor(val string, ctx calcContext) (float64, bool) {
	if pct, ok := ParsePercentage(val); ok {
		return pct / 100, true
	}
	// The grammar is ConsumeNumberOrPercent's (Scale::ParseSingleValue,
	// core/css/properties/longhands/longhands_custom.cc:8777-8790 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	numberOrPercent := func(v *CSSMathFunctionValue) bool { return v.IsNumber() || v.Category() == CalcPercent }
	return parseNumberValue(strings.TrimSpace(val), ValueRangeAll, numberOrPercent, func() calcContext { return ctx })
}

// parseAngle parses an angle value and returns degrees, or nil on failure.
// Accepts the four CSS Values 3 §6.2 angle units: deg, grad, rad, turn
// (case-insensitive). Delegates to parseAngleValue (gradient.go), the one
// strict unit table (filter hue-rotate).
func parseAngle(val string) *float64 {
	deg, ok := parseAngleValue(val)
	if !ok {
		return nil
	}
	return &deg
}

// ResolveTransformOriginPx returns the computed transform-origin resolved to
// pixel offsets from the border box's top-left corner (TransformOrigin's
// Lengths against boxW x boxH; Blink's ComputedStyle::ApplyTransform
// FloatValueForLength). Keyword placement follows CSS Values 3 §6.1
// <position> (classifyOriginParts): `top 10%` is x=10%, y=top.
func (s *Style) ResolveTransformOriginPx(boxW, boxH float64) (float64, float64) {
	o := s.GetTransformOrigin()
	return o.X.ValueForLength(boxW), o.Y.ValueForLength(boxH)
}

// ResolveTransformOriginZ returns the resolved z-axis component of
// transform-origin in pixels (default 0). Per CSS Transforms L2 §6 the
// third value is a <length> only — no percentage, no keyword. Used by
// the renderer to include the z-origin shift when composing 3D
// transforms before 2D projection: 4×4 matrix becomes T(0,0,oz) * M * T(0,0,-oz).
func (s *Style) ResolveTransformOriginZ() float64 {
	return s.GetTransformOrigin().Z
}

// classifyOriginParts maps a list of <position> tokens to (xToken, yToken),
// applying CSS Values 3 §6.1's axis-classification rule: an unambiguous
// horizontal keyword (left/right) anchors the x axis; an unambiguous vertical
// keyword (top/bottom) anchors the y axis; center and lengths/percentages are
// positional. Returns "" for an axis that should fall back to center.
//
// Algorithm:
//   - 1 token: if it's a vertical keyword, assign to y; otherwise x.
//   - 2 tokens: if either token is an unambiguous axis keyword, that token
//     locks its axis; the other token fills the remaining axis. Otherwise
//     the tokens stay in source order (x first, y second).
//   - 3 tokens: same as 2-token logic, with the third (z) token discarded.
func classifyOriginParts(parts []string) (xPart, yPart string) {
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		if isVerticalKeyword(parts[0]) {
			return "", parts[0]
		}
		return parts[0], ""
	}
	first, second := parts[0], parts[1]
	switch {
	case isHorizontalKeyword(first):
		return first, second
	case isVerticalKeyword(first):
		return second, first
	case isHorizontalKeyword(second):
		return second, first
	case isVerticalKeyword(second):
		return first, second
	default:
		return first, second
	}
}

// isHorizontalKeyword reports whether val names an x-axis position keyword.
func isHorizontalKeyword(val string) bool {
	switch strings.TrimSpace(val) {
	case "left", "right":
		return true
	}
	return false
}

// isVerticalKeyword reports whether val names a y-axis position keyword.
func isVerticalKeyword(val string) bool {
	switch strings.TrimSpace(val) {
	case "top", "bottom":
		return true
	}
	return false
}

// BackfaceVisibility represents the `backface-visibility` property
// (CSS Transforms L2 §11). Mirrors Blink's EBackfaceVisibility enum at
// third_party/blink/renderer/core/style/computed_style_constants.h
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type BackfaceVisibility int

const (
	BackfaceVisibilityVisible BackfaceVisibility = iota
	BackfaceVisibilityHidden
)

// GetBackfaceVisibility returns the backface-visibility value (default: visible).
func (s *Style) GetBackfaceVisibility() BackfaceVisibility {
	if val, ok := s.Get("backface-visibility"); ok {
		if val == "hidden" {
			return BackfaceVisibilityHidden
		}
	}
	return BackfaceVisibilityVisible
}

// TransformStyle represents the `transform-style` property (CSS Transforms L2
// §10). `preserve-3d` means descendants share this element's 3D rendering
// context; `flat` (default) means descendants are flattened into the element's
// plane before being painted. Mirrors Blink's ETransformStyle3D at
// third_party/blink/renderer/core/style/computed_style_constants.h
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type TransformStyle int

const (
	TransformStyleFlat TransformStyle = iota
	TransformStylePreserve3D
)

// GetTransformStyle returns the transform-style value (default: flat).
func (s *Style) GetTransformStyle() TransformStyle {
	if val, ok := s.Get("transform-style"); ok {
		if val == "preserve-3d" {
			return TransformStylePreserve3D
		}
	}
	return TransformStyleFlat
}

// UsedTransformStyle3D returns the used value of `transform-style`: a
// specified `preserve-3d` is overridden to `flat` by any grouping property
// (CSS Transforms 2 §grouping-property-values). Mirrors Blink's
// ComputedStyle::UsedTransformStyle3D (core/style/computed_style.h:2131-2144
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Stacking-context and
// containing-block decisions keep the specified value (GetTransformStyle),
// as Blink's CalculateIsStackingContextWithoutContainment and
// LayoutObject::ComputeIsFixedContainer do.
func (s *Style) UsedTransformStyle3D() TransformStyle {
	if s.GetTransformStyle() == TransformStyleFlat {
		return TransformStyleFlat
	}
	if s.HasGroupingPropertyForUsedTransformStyle3D() {
		return TransformStyleFlat
	}
	return TransformStylePreserve3D
}

// Preserves3D mirrors Blink's ComputedStyle::Preserves3D
// (computed_style.h:2145-2147 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) Preserves3D() bool {
	return s.UsedTransformStyle3D() != TransformStyleFlat
}

// HasGroupingPropertyForUsedTransformStyle3D reports whether a grouping
// property forces this style's used transform-style to flat: any grouping
// property, or overflow other than visible on either axis. Mirrors Blink's
// ComputedStyle::HasGroupingPropertyForUsedTransformStyle3D
// (computed_style.h:2264-2267 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasGroupingPropertyForUsedTransformStyle3D() bool {
	return s.HasGroupingProperty(s.HasBoxReflect()) || !s.IsOverflowVisibleAlongBothAxes()
}

// HasGroupingProperty mirrors Blink's ComputedStyle::HasGroupingProperty
// (computed_style.h:2216-2226 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the stacking grouping properties, plus a non-auto `clip` on an
// out-of-flow box.
func (s *Style) HasGroupingProperty(hasBoxReflection bool) bool {
	if s.HasStackingGroupingProperty(hasBoxReflection) {
		return true
	}
	return s.GetClipRect() != nil && s.HasOutOfFlowPosition()
}

// HasStackingGroupingProperty mirrors Blink's
// ComputedStyle::HasStackingGroupingProperty (computed_style.h:2230-2259 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the grouping properties that
// also create stacking contexts.
func (s *Style) HasStackingGroupingProperty(hasBoxReflection bool) bool {
	return s.HasNonInitialOpacity() ||
		s.HasNonInitialFilter() ||
		hasBoxReflection ||
		s.HasClipPath() ||
		s.HasIsolation() ||
		s.HasMask() ||
		s.HasBlendMode() ||
		s.HasNonInitialBackdropFilter() ||
		s.hasNonNoneValue("view-transition-name")
}

// IsOverflowVisibleAlongBothAxes mirrors Blink's
// ComputedStyle::IsOverflowVisibleAlongBothAxes (computed_style.h:1961-1965
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsOverflowVisibleAlongBothAxes() bool {
	return s.GetOverflowX() == OverflowVisible && s.GetOverflowY() == OverflowVisible
}

// HasOutOfFlowPosition mirrors Blink's ComputedStyle::HasOutOfFlowPosition
// (computed_style.h:1572 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasOutOfFlowPosition() bool {
	p := s.GetPosition()
	return p == PositionAbsolute || p == PositionFixed
}

// HasNonInitialOpacity mirrors Blink's ComputedStyle::HasNonInitialOpacity
// (computed_style.h:2205-2208 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasNonInitialOpacity() bool {
	return s.GetOpacity() < 1 || s.HasCurrentOpacityAnimation() || s.HasWillChangeProperty("opacity")
}

// HasNonInitialFilter mirrors Blink's ComputedStyle::HasNonInitialFilter
// (computed_style.h:2192-2194 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasNonInitialFilter() bool {
	return len(s.GetFilter()) > 0 || s.HasWillChangeProperty("filter")
}

// HasNonInitialBackdropFilter mirrors Blink's
// ComputedStyle::HasNonInitialBackdropFilter (computed_style.h:2198-2201 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasNonInitialBackdropFilter() bool {
	return len(s.GetBackdropFilter()) > 0 || s.HasWillChangeProperty("backdrop-filter")
}

// HasClipPath mirrors Blink's ComputedStyle::HasClipPath: any computed
// clip-path other than none, including shapes GetClipPath does not model.
func (s *Style) HasClipPath() bool {
	return s.hasNonNoneValue("clip-path")
}

// HasIsolation mirrors Blink's ComputedStyle::HasIsolation
// (computed_style.h:1821 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasIsolation() bool {
	return s.GetIsolation() != "auto"
}

// HasMask mirrors Blink's ComputedStyle::HasMask (computed_style.h:1149 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the mask-image layers
// louis14 models.
func (s *Style) HasMask() bool {
	mi := s.GetMaskImage()
	return mi != "" && mi != "none"
}

// HasBlendMode mirrors Blink's ComputedStyle::HasBlendMode
// (computed_style.h:1533 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) HasBlendMode() bool {
	bm := s.GetMixBlendMode()
	return bm != MixBlendModeNormal && bm != ""
}

// HasBoxReflect reports a non-none -webkit-box-reflect (Blink's
// ComputedStyle::BoxReflect() != nullptr).
func (s *Style) HasBoxReflect() bool {
	return s.hasNonNoneValue("-webkit-box-reflect")
}

// hasNonNoneValue reports whether property is set to something other than
// `none`.
func (s *Style) hasNonNoneValue(property string) bool {
	v, ok := s.Get(property)
	v = strings.TrimSpace(v)
	return ok && v != "" && v != "none"
}

// GetPerspective returns the `perspective` property distance in px and whether
// it is set (false for the default `none` or a negative value; 0 is set and
// clamps to the 1px minimum, per Blink ComputedStyle::HasPerspective). The
// perspective property establishes a 3D perspective for the element's
// children — a child's transform composes with this perspective matrix
// (about perspective-origin) before projecting to screen. CSS Transforms L2
// §6 "Perspective".
func (s *Style) GetPerspective() (float64, bool) {
	val, ok := s.Get("perspective")
	if !ok {
		return 0, false
	}
	val = strings.TrimSpace(strings.ToLower(val))
	if val == "" || val == "none" {
		return 0, false
	}
	d, parsed := s.GetLengthForVal(val)
	if !parsed || d < 0 {
		// Blink: HasPerspective() is Perspective() >= 0 — only a negative
		// value means "no perspective"; 0 IS set (computed_style.h @ 5e86b772).
		return 0, false
	}
	// CSS Transforms L2 §6: sub-1px perspective values (including 0) are
	// clamped to 1px so the perspective matrix is still applied. Blink:
	// UsedPerspective() = max(1.0f, Perspective()).
	if d < 1 {
		d = 1
	}
	return d, true
}

// ResolvePerspectiveOriginPx resolves `perspective-origin` to pixel offsets
// within the element's box (default `50% 50%` = center). Mirrors
// ResolveTransformOriginPx; perspective-origin uses the same <position> syntax
// but has no z-component.
func (s *Style) ResolvePerspectiveOriginPx(boxW, boxH float64) (float64, float64) {
	origin := initialTransformOrigin
	if val, ok := s.Get("perspective-origin"); ok {
		origin = convertTransformOrigin(val, s.cssToLengthConversionData())
	}
	return origin.X.ValueForLength(boxW), origin.Y.ValueForLength(boxH)
}

// Phase 24: Background image support

// ParseURLValue extracts the URL from a CSS url(...) value.
// Handles url(path), url('path'), url("path").
// Returns the URL string and true if valid, or "", false otherwise.
func ParseURLValue(val string) (string, bool) {
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "url(") || !strings.HasSuffix(val, ")") {
		return "", false
	}
	inner := val[4 : len(val)-1]
	inner = strings.TrimSpace(inner)
	// Remove quotes if present
	inner = CSSStringValue(inner)
	if inner == "" {
		return "", false
	}
	return inner, true
}

// GetBackgroundImage returns the background-image URL if set.
// Checks both background-image and the background shorthand.
// Handles CSS multiple background layers (comma-separated) by extracting the first url().
// Also handles image-set() / -webkit-image-set() by extracting the first candidate URL.
func (s *Style) GetBackgroundImage() (string, bool) {
	if val, ok := s.Get("background-image"); ok {
		lowerVal := strings.ToLower(val)

		// Handle image-set() / -webkit-image-set() — select first URL candidate
		if strings.Contains(lowerVal, "image-set(") {
			if url, ok := extractImageSetFirstURL(val); ok {
				return url, true
			}
		}

		// For multi-layer values like "url(img.svg), linear-gradient(...)",
		// use extractFirstURL which correctly handles nested parens.
		// ParseURLValue would greedily match from url( to the last ).
		if strings.Contains(val, ",") {
			if url, ok := extractFirstURL(val); ok {
				return url, true
			}
		}
		if url, ok := ParseURLValue(val); ok {
			return url, true
		}
	}
	return "", false
}

// extractFirstURL extracts the URL from the first url() function in a value
// that may contain multiple comma-separated background layers.
func extractFirstURL(val string) (string, bool) {
	idx := strings.Index(val, "url(")
	if idx < 0 {
		return "", false
	}
	// Find matching closing paren
	depth := 0
	for i := idx + 4; i < len(val); i++ {
		if val[i] == '(' {
			depth++
		} else if val[i] == ')' {
			if depth == 0 {
				urlPart := val[idx : i+1]
				return ParseURLValue(urlPart)
			}
			depth--
		}
	}
	return "", false
}

// extractImageSetFirstURL extracts the first URL from an image-set() or -webkit-image-set() expression.
// image-set(url("a.png") 1x, url("b.png") 2x)  → "a.png"
// image-set("a.png" 1x, "b.png" 2x)             → "a.png"  (bare string, no url() wrapper)
// image-set(url("a.avif") type("image/avif"), url("b.jpg") type("image/jpeg")) → "a.avif"
// Returns the extracted URL string (without url() wrapper) and true on success.
func extractImageSetFirstURL(val string) (string, bool) {
	lower := strings.ToLower(val)

	// Find "image-set(" or "-webkit-image-set("
	setIdx := strings.Index(lower, "image-set(")
	if setIdx < 0 {
		return "", false
	}
	// Advance past "image-set("
	innerStart := setIdx + len("image-set(")

	// Find the matching close paren for the image-set() call
	innerEnd := matchClosingParen(val, innerStart-1)
	if innerEnd < 0 {
		return "", false
	}

	// inner is the content inside image-set(...)
	inner := val[innerStart:innerEnd]

	// Split into comma-separated candidates respecting nested parens
	entries := SplitTopLevelCommas(inner)
	if len(entries) == 0 {
		return "", false
	}

	// Use the first entry
	first := strings.TrimSpace(entries[0])

	// Each entry has the form: url("path") <descriptor>  OR  "path" <descriptor>
	// where <descriptor> is 1x / 2x / type("...") etc.
	// We need to strip the trailing descriptor token(s) that come after the URL/string.

	// Case 1: entry starts with url(...)
	if strings.HasPrefix(strings.ToLower(first), "url(") {
		// Extract just the url(...) portion
		urlEnd := matchClosingParen(first, len("url"))
		if urlEnd < 0 {
			return "", false
		}
		urlPart := first[:urlEnd+1]
		return ParseURLValue(urlPart)
	}

	// Case 2: bare quoted string — e.g. "img-1x.png" 1x
	first = strings.TrimSpace(first)
	// Strip trailing descriptor tokens (anything after the closing quote)
	if len(first) > 0 && (first[0] == '"' || first[0] == '\'') {
		if urlStr, _, closed := consumeStringToken(first[1:], first[0]); closed {
			return urlStr, true
		}
	}

	return "", false
}

// FillLayer represents one layer in a multi-layer background (or mask).
// Linked list: head = topmost CSS layer (painted last), tail = bottommost.
// Mirrors Blink's FillLayer (third_party/blink/renderer/core/style/fill_layer.h).
type FillLayer struct {
	Next *FillLayer // next layer toward bottom; nil = bottommost

	Image    *CSSImageValue // typed url() ref, nil = none (LOU-138 phase 7)
	Gradient string         // raw gradient string, empty = none
	Repeat   BackgroundRepeat
	// PositionX/PositionY and BackgroundXOrigin/BackgroundYOrigin mirror
	// FillLayer::PositionX/Y and BackgroundX/YOrigin (core/style/
	// fill_layer.h:72-80 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each
	// position is measured from its origin edge. Initial: 0% from left/top
	// (fill_layer.h:295-300).
	PositionX         Length
	PositionY         Length
	BackgroundXOrigin BackgroundEdgeOrigin
	BackgroundYOrigin BackgroundEdgeOrigin
	Size              BackgroundSize
	Origin            BackgroundOriginType
	Clip              BackgroundClipType
	Attachment        BackgroundAttachmentType

	// Per-property "set" flags — true if explicitly specified for this layer.
	ImageSet      bool
	RepeatSet     bool
	PositionSet   bool
	SizeSet       bool
	OriginSet     bool
	ClipSet       bool
	AttachmentSet bool
}

// IsBottomLayer returns true if this is the last layer (background-color applies here).
func (fl *FillLayer) IsBottomLayer() bool { return fl.Next == nil }

// Len returns the number of layers in the list.
func (fl *FillLayer) Len() int {
	n := 0
	for cur := fl; cur != nil; cur = cur.Next {
		n++
	}
	return n
}

// AnyLayerHasImage reports whether any layer in the list carries an image
// (url() or gradient). Nil-safe: an absent list has no image. Mirrors
// FillLayer::AnyLayerHasImage (core/style/fill_layer.h:235-238, computed in
// fill_layer.cc:386,404 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (fl *FillLayer) AnyLayerHasImage() bool {
	for cur := fl; cur != nil; cur = cur.Next {
		if cur.Image != nil || cur.Gradient != "" {
			return true
		}
	}
	return false
}

// AnyLayerHasFixedAttachmentImage reports whether any layer with an image
// has `background-attachment: fixed`. Mirrors
// FillLayer::AnyLayerHasFixedAttachmentImage (core/style/fill_layer.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (fl *FillLayer) AnyLayerHasFixedAttachmentImage() bool {
	for cur := fl; cur != nil; cur = cur.Next {
		if (cur.Image != nil || cur.Gradient != "") && cur.Attachment == BackgroundAttachmentFixed {
			return true
		}
	}
	return false
}

// IterateReverse calls fn for each layer from bottom to top (Blink paint order).
func (fl *FillLayer) IterateReverse(fn func(*FillLayer)) {
	if fl == nil {
		return
	}
	if fl.Next != nil {
		fl.Next.IterateReverse(fn)
	}
	fn(fl)
}

// FillUnsetProperties repeats each property's specified values over the
// layers that did not specify it, cycling through the set prefix of the list
// (CSS Backgrounds 3 §2.2: a shorter longhand list is repeated to match the
// number of background-image layers). Mirrors Blink's
// FillLayer::FillUnsetProperties (core/style/fill_layer.cc:209-354 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which runs one such loop per
// property. A property that no layer sets keeps its initial value; in Blink
// layers are constructed with those, louis14 assigns them here.
func (fl *FillLayer) FillUnsetProperties() {
	if fl == nil {
		return
	}
	fl.fillUnsetFromPattern(func(l *FillLayer) bool { return l.PositionSet },
		func(dst, src *FillLayer) {
			dst.PositionX, dst.PositionY = src.PositionX, src.PositionY
			dst.BackgroundXOrigin, dst.BackgroundYOrigin = src.BackgroundXOrigin, src.BackgroundYOrigin
		})
	fl.fillUnsetFromPattern(func(l *FillLayer) bool { return l.AttachmentSet },
		func(dst, src *FillLayer) { dst.Attachment = src.Attachment })
	fl.fillUnsetFromPattern(func(l *FillLayer) bool { return l.ClipSet },
		func(dst, src *FillLayer) { dst.Clip = src.Clip })
	fl.fillUnsetFromPattern(func(l *FillLayer) bool { return l.OriginSet },
		func(dst, src *FillLayer) { dst.Origin = src.Origin })
	fl.fillUnsetFromPattern(func(l *FillLayer) bool { return l.RepeatSet },
		func(dst, src *FillLayer) { dst.Repeat = src.Repeat })
	fl.fillUnsetFromPattern(func(l *FillLayer) bool { return l.SizeSet },
		func(dst, src *FillLayer) { dst.Size = src.Size })

	// Properties no layer specified (the head is unset only then): initial
	// values.
	for cur := fl; cur != nil; cur = cur.Next {
		if !fl.RepeatSet {
			cur.Repeat = BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}
		}
		if !fl.PositionSet {
			cur.PositionX, cur.BackgroundXOrigin = Length{}, BackgroundEdgeOriginLeft
			cur.PositionY, cur.BackgroundYOrigin = Length{}, BackgroundEdgeOriginTop
		}
		if !fl.SizeSet {
			cur.Size = BackgroundSize{}
		}
		if !fl.OriginSet {
			cur.Origin = BackgroundOriginPaddingBox
		}
		if !fl.ClipSet {
			cur.Clip = BackgroundClipBorderBox
		}
		if !fl.AttachmentSet {
			cur.Attachment = BackgroundAttachmentScroll
		}
	}
}

// fillUnsetFromPattern is one per-property loop of Blink's
// FillLayer::FillUnsetProperties (fill_layer.cc:211-228 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): find the first layer without
// the property set; if it is not the head, copy values into it and every
// later layer from the set prefix, wrapping to the head on reaching it.
func (fl *FillLayer) fillUnsetFromPattern(isSet func(*FillLayer) bool, copyValue func(dst, src *FillLayer)) {
	curr := fl
	for curr != nil && isSet(curr) {
		curr = curr.Next
	}
	if curr == nil || curr == fl {
		return
	}
	for pattern := fl; curr != nil; curr = curr.Next {
		copyValue(curr, pattern)
		pattern = pattern.Next
		if pattern == curr || pattern == nil {
			pattern = fl
		}
	}
}

// CullEmptyLayers removes trailing layers that have no image or gradient.
// Keeps at least one layer (the head) even if empty.
func (fl *FillLayer) CullEmptyLayers() *FillLayer {
	if fl == nil {
		return nil
	}
	// Always keep the head. Cull from the tail.
	fl.Next = fl.Next.cullEmpty()
	return fl
}

func (fl *FillLayer) cullEmpty() *FillLayer {
	if fl == nil {
		return nil
	}
	fl.Next = fl.Next.cullEmpty()
	if !fl.ImageSet && fl.Gradient == "" && fl.Image == nil {
		return fl.Next
	}
	return fl
}

// BackgroundRepeatType represents a per-axis background-repeat value.
// Mirrors Blink's EFillRepeat (kNoRepeatFill / kRepeatFill / kRoundFill /
// kSpaceFill) at third_party/blink/renderer/core/style/style_background_data.h
// @ 4883d11fef. The two-value shorthand (e.g. "repeat-x" / "space round") is
// expanded into BackgroundRepeat.X and BackgroundRepeat.Y.
type BackgroundRepeatType string

const (
	BackgroundRepeatRepeat   BackgroundRepeatType = "repeat"
	BackgroundRepeatNoRepeat BackgroundRepeatType = "no-repeat"
	BackgroundRepeatRepeatX  BackgroundRepeatType = "repeat-x"
	BackgroundRepeatRepeatY  BackgroundRepeatType = "repeat-y"
	BackgroundRepeatSpace    BackgroundRepeatType = "space"
	BackgroundRepeatRound    BackgroundRepeatType = "round"
)

// BackgroundRepeat holds the per-axis background-repeat values after
// shorthand expansion. Each axis is one of repeat/no-repeat/space/round.
type BackgroundRepeat struct {
	X BackgroundRepeatType
	Y BackgroundRepeatType
}

// ExpandRepeatShorthand turns a one- or two-value background-repeat token
// list into per-axis values.
//   - "repeat-x" → (repeat, no-repeat)
//   - "repeat-y" → (no-repeat, repeat)
//   - single value v → (v, v)
//   - "v1 v2"   → (v1, v2)
//
// Returns the default (repeat, repeat) for an unrecognized first token.
func ExpandRepeatShorthand(val string) BackgroundRepeat {
	val = strings.TrimSpace(val)
	if val == "" {
		return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}
	}
	parts := strings.Fields(val)
	if len(parts) == 0 {
		return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}
	}
	first, ok := parseAxisRepeatKeyword(parts[0])
	if !ok {
		// Handle the single-token shorthands first.
		switch strings.ToLower(parts[0]) {
		case "repeat-x":
			return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatNoRepeat}
		case "repeat-y":
			return BackgroundRepeat{X: BackgroundRepeatNoRepeat, Y: BackgroundRepeatRepeat}
		}
		return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}
	}
	if len(parts) == 1 {
		// "repeat-x" / "repeat-y" already handled above; single axis keyword
		// applies to both axes.
		return BackgroundRepeat{X: first, Y: first}
	}
	second, ok := parseAxisRepeatKeyword(parts[1])
	if !ok {
		return BackgroundRepeat{X: first, Y: first}
	}
	return BackgroundRepeat{X: first, Y: second}
}

// parseAxisRepeatKeyword parses a single per-axis repeat keyword.
// Accepts repeat / no-repeat / space / round (not the repeat-x / repeat-y
// shorthand tokens — those are expanded by ExpandRepeatShorthand).
func parseAxisRepeatKeyword(val string) (BackgroundRepeatType, bool) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "repeat":
		return BackgroundRepeatRepeat, true
	case "no-repeat":
		return BackgroundRepeatNoRepeat, true
	case "space":
		return BackgroundRepeatSpace, true
	case "round":
		return BackgroundRepeatRound, true
	}
	return BackgroundRepeatRepeat, false
}

// BackgroundAttachmentType represents the background-attachment property value.
type BackgroundAttachmentType string

const (
	BackgroundAttachmentScroll BackgroundAttachmentType = "scroll" // default
	BackgroundAttachmentFixed  BackgroundAttachmentType = "fixed"
	BackgroundAttachmentLocal  BackgroundAttachmentType = "local"
)

// GetBackgroundAttachment returns the background-attachment value (default: scroll)
func (s *Style) GetBackgroundAttachment() BackgroundAttachmentType {
	if val, ok := s.Get("background-attachment"); ok {
		switch strings.TrimSpace(strings.ToLower(val)) {
		case "fixed":
			return BackgroundAttachmentFixed
		case "local":
			return BackgroundAttachmentLocal
		default:
			return BackgroundAttachmentScroll
		}
	}
	return BackgroundAttachmentScroll
}

// GetBackgroundRepeat returns the per-axis background-repeat value
// (default: repeat on both axes). Accepts the full CSS Backgrounds 3 §3.5
// shorthand: single keyword, two keywords (x then y), or "repeat-x" /
// "repeat-y".
func (s *Style) GetBackgroundRepeat() BackgroundRepeat {
	if val, ok := s.Get("background-repeat"); ok {
		return ExpandRepeatShorthand(val)
	}
	return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}
}

// BackgroundEdgeOrigin is the edge a fill layer's position is measured from.
// Mirrors Blink's BackgroundEdgeOrigin (core/style/
// computed_style_constants.h:336 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type BackgroundEdgeOrigin int

const (
	BackgroundEdgeOriginTop BackgroundEdgeOrigin = iota
	BackgroundEdgeOriginRight
	BackgroundEdgeOriginBottom
	BackgroundEdgeOriginLeft
)

// mapFillPosition sets fl's PositionX/Y and BackgroundX/YOrigin from one
// layer of a background-position value. louis14 stores background-position
// as one longhand, so the value is consumed here by consumePosition
// (Blink's ConsumePosition, css_parsing_utils.cc:2649, with the three-value
// form that background permits) and each axis mapped as
// CSSToStyleMap::MapFillPositionX/Y (core/css/resolver/
// css_to_style_map.cc:200-238 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// maps the background-position-x/-y longhands. The longhand is not
// validated at declaration time, so this read is lenient: unitless numbers
// are px (UnitlessQuirk::kAllow) and an unparseable value is the initial
// 0% 0% from the left/top edges.
func (fl *FillLayer) mapFillPosition(val string, ctx calcContext) {
	fl.PositionX, fl.BackgroundXOrigin = Length{}, BackgroundEdgeOriginLeft
	fl.PositionY, fl.BackgroundYOrigin = Length{}, BackgroundEdgeOriginTop
	x, y, ok := consumePosition(newComponentStream(val), true, true)
	if !ok {
		return
	}
	lx, ox, okX := mapFillPositionAxis(x, "left", "right", ctx)
	ly, oy, okY := mapFillPositionAxis(y, "top", "bottom", ctx)
	if okX && okY {
		fl.PositionX, fl.BackgroundXOrigin = lx, ox
		fl.PositionY, fl.BackgroundYOrigin = ly, oy
	}
}

// MapFillPosition sets fl's position from the element's
// background-position value (see mapFillPosition).
func (s *Style) MapFillPosition(fl *FillLayer) {
	val, _ := s.Get("background-position")
	fl.mapFillPosition(val, s.cssToLengthConversionData())
}

// mapFillPositionAxis maps one consumed axis: an edge + offset pair (the
// CSSValuePair PositionFromThreeOrFourValues builds) keeps the offset as the
// Length and the edge as the origin; anything else is ConvertPositionLength
// from the near edge.
func mapFillPositionAxis(a positionAxis, edgeFor0, edgeFor100 string, ctx calcContext) (Length, BackgroundEdgeOrigin, bool) {
	if isUnitlessNonZeroNumber(a.offset) {
		a.offset += "px" // UnitlessQuirk::kAllow: a bare number is px
	}
	origin := backgroundEdgeOrigin(edgeFor0)
	if a.edge != "" && a.offset != "" {
		l, ok := convertLength(a.offset, ctx)
		return l, backgroundEdgeOrigin(a.edge), ok
	}
	l, ok := convertPositionLength(a, edgeFor0, edgeFor100, ctx)
	return l, origin, ok
}

// backgroundEdgeOrigin converts an edge keyword to its BackgroundEdgeOrigin
// (CSSIdentifierValue::ConvertTo<BackgroundEdgeOrigin>).
func backgroundEdgeOrigin(edge string) BackgroundEdgeOrigin {
	switch edge {
	case "right":
		return BackgroundEdgeOriginRight
	case "bottom":
		return BackgroundEdgeOriginBottom
	case "top":
		return BackgroundEdgeOriginTop
	}
	return BackgroundEdgeOriginLeft
}

// BackgroundSize represents a parsed background-size value
type BackgroundSize struct {
	// Width and Height are the lengths when HasWidth / HasHeight; otherwise
	// that dimension is auto. A 0 length is not auto: Blink's FillSize keeps
	// a LengthSize whose auto is distinct (fill_layer.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	Width, Height       Length
	HasWidth, HasHeight bool
	Cover               bool
	Contain             bool
}

// GetBackgroundSize parses the background-size property.
// Returns the parsed size with cover/contain flags or explicit dimensions.
func (s *Style) GetBackgroundSize() BackgroundSize {
	val, ok := s.Get("background-size")
	if !ok {
		return BackgroundSize{} // auto auto
	}
	return parseSizeValue(val, s.cssToLengthConversionData())
}

// ComputedBackgroundSize serializes the computed background-size, one item
// per background layer. The images count the layers, and the size list is
// repeated or cut to match (FillLayer::CullEmptyLayers and
// FillUnsetProperties, core/style/fill_layer.cc:356 and :209). Mirrors
// ComputedStyleUtils::BackgroundSizeOrMaskSize over ValueForFillSize
// (core/css/properties/computed_style_utils.cc:277 and :256), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. A math function with a
// percentage reads as written: louis14 does not serialize a CalculationValue.
func (s *Style) ComputedBackgroundSize() string {
	sizes := []string{"auto"}
	if val, ok := s.Get("background-size"); ok {
		sizes = SplitTopLevelCommas(val)
	}
	ctx := s.cssToLengthConversionData()
	items := make([]string, s.backgroundLayerCount())
	for i := range items {
		items[i] = valueForFillSize(sizes[i%len(sizes)], ctx)
	}
	return strings.Join(items, ", ")
}

// valueForFillSize serializes one background-size item: a keyword, the width
// alone when the height is auto, or the width and height.
func valueForFillSize(item string, ctx calcContext) string {
	size := parseSizeValue(item, ctx)
	switch {
	case size.Cover:
		return "cover"
	case size.Contain:
		return "contain"
	}
	parts := splitTopLevelFields(item)
	component := func(i int, l Length, set bool) string {
		if !set {
			return "auto"
		}
		// A Length does not tell 0% from 0px.
		if pct, ok := ParsePercentage(parts[i]); ok {
			return formatNum(pct) + "%"
		}
		return lengthCSSText(l)
	}
	width := component(0, size.Width, size.HasWidth)
	if !size.HasHeight {
		return width
	}
	return width + " " + component(1, size.Height, true)
}

// BackgroundClipType represents the background-clip property value
type BackgroundClipType string

const (
	BackgroundClipBorderBox  BackgroundClipType = "border-box"
	BackgroundClipPaddingBox BackgroundClipType = "padding-box"
	BackgroundClipContentBox BackgroundClipType = "content-box"
)

// GetBackgroundClip returns the background-clip value (default: border-box)
func (s *Style) GetBackgroundClip() BackgroundClipType {
	if val, ok := s.Get("background-clip"); ok {
		switch strings.TrimSpace(val) {
		case "padding-box":
			return BackgroundClipPaddingBox
		case "content-box":
			return BackgroundClipContentBox
		case "border-box":
			return BackgroundClipBorderBox
		}
	}
	return BackgroundClipBorderBox
}

// BackgroundOriginType represents the background-origin property value.
type BackgroundOriginType string

const (
	BackgroundOriginBorderBox  BackgroundOriginType = "border-box"
	BackgroundOriginPaddingBox BackgroundOriginType = "padding-box" // default
	BackgroundOriginContentBox BackgroundOriginType = "content-box"
)

// GetBackgroundOrigin returns the background-origin value (default: padding-box).
func (s *Style) GetBackgroundOrigin() BackgroundOriginType {
	if val, ok := s.Get("background-origin"); ok {
		switch strings.TrimSpace(strings.ToLower(val)) {
		case "border-box":
			return BackgroundOriginBorderBox
		case "content-box":
			return BackgroundOriginContentBox
		default:
			return BackgroundOriginPaddingBox
		}
	}
	return BackgroundOriginPaddingBox
}

// backgroundLayerCount is the number of background-image items, one if there
// are none.
func (s *Style) backgroundLayerCount() int {
	val, _ := s.Get("background-image")
	return len(SplitTopLevelCommas(val))
}

// GetBackgroundColorClip returns the background-clip value for background-color.
// Per CSS spec, this is the clip of the bottom-most image layer, cycling clip values.
func (s *Style) GetBackgroundColorClip() BackgroundClipType {
	clipVal, clipOK := s.Get("background-clip")
	if !clipOK {
		return BackgroundClipBorderBox
	}

	clipParts := SplitTopLevelCommas(clipVal)
	if len(clipParts) == 0 {
		return BackgroundClipBorderBox
	}

	// The bottom layer's clip is at index (layers-1) % len(clipParts).
	idx := (s.backgroundLayerCount() - 1) % len(clipParts)
	if c, ok := parseClipValue(clipParts[idx]); ok {
		return c
	}
	return BackgroundClipBorderBox
}

// parseRepeatValue parses a single per-layer background-repeat value.
// The value may be one or two axis keywords (e.g. "repeat", "space round"),
// or the "repeat-x" / "repeat-y" shorthand. Returns the expanded per-axis
// pair and whether the value was a valid background-repeat token.
func parseRepeatValue(val string) (BackgroundRepeat, bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}, false
	}
	parts := strings.Fields(val)
	if len(parts) == 0 {
		return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}, false
	}
	// Validate every token before accepting (so unknown tokens don't
	// silently fall through to "repeat repeat").
	if len(parts) == 1 {
		switch strings.ToLower(parts[0]) {
		case "repeat-x", "repeat-y":
			return ExpandRepeatShorthand(val), true
		}
		if _, ok := parseAxisRepeatKeyword(parts[0]); !ok {
			return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}, false
		}
		return ExpandRepeatShorthand(val), true
	}
	// len(parts) >= 2: both tokens must be axis keywords (not the
	// repeat-x / repeat-y shorthands, which are single-token only).
	for _, p := range parts[:2] {
		if _, ok := parseAxisRepeatKeyword(p); !ok {
			return BackgroundRepeat{X: BackgroundRepeatRepeat, Y: BackgroundRepeatRepeat}, false
		}
	}
	return ExpandRepeatShorthand(val), true
}

// parseSizeValue parses a single background-size value; a missing second
// value or `auto` leaves that dimension auto. Mirrors ConsumeBackgroundSize
// (core/css/properties/css_parsing_utils.cc:5182 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and CSSToStyleMap::MapFillSize
// (core/css/resolver/css_to_style_map.cc:155 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func parseSizeValue(val string, ctx calcContext) (size BackgroundSize) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "cover":
		return BackgroundSize{Cover: true}
	case "contain":
		return BackgroundSize{Contain: true}
	}
	parts := splitTopLevelFields(val)
	component := func(i int) (Length, bool) {
		if i >= len(parts) {
			return Length{}, false
		}
		return fillSizeLength(parts[i], ctx)
	}
	size.Width, size.HasWidth = component(0)
	size.Height, size.HasHeight = component(1)
	return size
}

// fillSizeLength converts one background-size component; ok is false for
// auto. The range is non-negative: a math function below zero is zero
// (CalculationValue::Evaluate, platform/geometry/calculation_value.cc:49-51
// @ feb46ee808abee961e9321277b70b55697d3f8ad). One with a percentage is
// clamped where it is resolved.
func fillSizeLength(tok string, ctx calcContext) (Length, bool) {
	if strings.EqualFold(tok, "auto") {
		return Length{}, false
	}
	l, ok := convertLength(tok, ctx)
	if !ok {
		// convertLength takes only the literal "0" as a unitless zero; the
		// declaration parser takes any spelling of it.
		v, err := strconv.ParseFloat(tok, 64)
		return Length{}, err == nil && v == 0
	}
	// NaN is zero and an infinity is bounded by what a LayoutUnit holds.
	// Blink's CSS length range ends two pixels short of that
	// (CSSPrimitiveValue::ClampToCSSLengthRange, css_primitive_value.cc:46-66
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	l.Fixed = max(0, min(clampDouble(l.Fixed), layoutunit.IntMax))
	return l, true
}

// parseClipValue parses a single background-clip value.
func parseClipValue(val string) (BackgroundClipType, bool) {
	switch strings.TrimSpace(val) {
	case "padding-box":
		return BackgroundClipPaddingBox, true
	case "content-box":
		return BackgroundClipContentBox, true
	case "border-box":
		return BackgroundClipBorderBox, true
	}
	return BackgroundClipBorderBox, false
}

// parseBgOriginValue parses a single background-origin value.
func parseBgOriginValue(val string) (BackgroundOriginType, bool) {
	switch strings.TrimSpace(strings.ToLower(val)) {
	case "border-box":
		return BackgroundOriginBorderBox, true
	case "content-box":
		return BackgroundOriginContentBox, true
	case "padding-box":
		return BackgroundOriginPaddingBox, true
	}
	return BackgroundOriginPaddingBox, false
}

// GetBackgroundLayers builds a FillLayer linked list from the style's background
// longhand properties. Layer count is determined by background-image (the longest
// longhand). Other longhands cycle. Mirrors Blink's FillLayer construction.
func (s *Style) GetBackgroundLayers() *FillLayer {
	imgVal, _ := s.Get("background-image")
	if imgVal == "" || imgVal == "none" {
		return nil
	}

	// Split background-image by commas (depth-aware) to get layer count.
	imgParts := SplitTopLevelCommas(imgVal)
	if len(imgParts) == 0 {
		return nil
	}

	// Split other longhands.
	var repeatParts, posParts, sizeParts, clipParts, originParts, attachParts []string
	if v, ok := s.Get("background-repeat"); ok {
		repeatParts = SplitTopLevelCommas(v)
	}
	if v, ok := s.Get("background-position"); ok {
		posParts = SplitTopLevelCommas(v)
	}
	if v, ok := s.Get("background-size"); ok {
		sizeParts = SplitTopLevelCommas(v)
	}
	if v, ok := s.Get("background-clip"); ok {
		clipParts = SplitTopLevelCommas(v)
	}
	if v, ok := s.Get("background-origin"); ok {
		originParts = SplitTopLevelCommas(v)
	}
	if v, ok := s.Get("background-attachment"); ok {
		attachParts = SplitTopLevelCommas(v)
	}

	ctx := s.cssToLengthConversionData()

	// Build linked list head→tail (head = topmost CSS layer = first in declaration).
	var head, prev *FillLayer
	for i, imgStr := range imgParts {
		layer := &FillLayer{}

		// Image: check for url() or gradient
		imgStr = strings.TrimSpace(imgStr)
		if imgStr != "none" && imgStr != "" {
			if IsGradient(imgStr) {
				layer.Gradient = imgStr
				layer.ImageSet = true
			} else if url, ok := ParseURLValue(imgStr); ok {
				// ctx.RewriteURLs has already resolved this URL against the
				// stylesheet's BaseDir; both URLData fields hold the
				// absolute form. CSSOM serialization will see absolute
				// until Phase 7+ threads ctx into FillLayer parsing.
				layer.Image = &CSSImageValue{Data: URLData{Relative: url, Absolute: url}}
				layer.ImageSet = true
			} else if strings.Contains(strings.ToLower(imgStr), "image-set(") {
				if url, ok := extractImageSetFirstURL(imgStr); ok {
					layer.Image = &CSSImageValue{Data: URLData{Relative: url, Absolute: url}}
					layer.ImageSet = true
				}
			}
		}

		// Repeat
		if i < len(repeatParts) {
			if r, ok := parseRepeatValue(repeatParts[i]); ok {
				layer.Repeat = r
				layer.RepeatSet = true
			}
		}

		// Position
		if i < len(posParts) {
			layer.mapFillPosition(posParts[i], ctx)
			layer.PositionSet = true
		}

		// Size
		if i < len(sizeParts) {
			layer.Size = parseSizeValue(sizeParts[i], ctx)
			layer.SizeSet = true
		}

		// Clip
		if i < len(clipParts) {
			if c, ok := parseClipValue(clipParts[i]); ok {
				layer.Clip = c
				layer.ClipSet = true
			}
		}

		// Origin
		if i < len(originParts) {
			if o, ok := parseBgOriginValue(originParts[i]); ok {
				layer.Origin = o
				layer.OriginSet = true
			}
		}

		// Attachment
		if i < len(attachParts) {
			switch strings.TrimSpace(strings.ToLower(attachParts[i])) {
			case "fixed":
				layer.Attachment = BackgroundAttachmentFixed
				layer.AttachmentSet = true
			case "local":
				layer.Attachment = BackgroundAttachmentLocal
				layer.AttachmentSet = true
			case "scroll":
				layer.Attachment = BackgroundAttachmentScroll
				layer.AttachmentSet = true
			}
		}

		if head == nil {
			head = layer
		} else {
			prev.Next = layer
		}
		prev = layer
	}

	if head != nil {
		head.FillUnsetProperties()
		head = head.CullEmptyLayers()
	}

	return head
}

// IsGradient returns true if the value looks like a CSS gradient function.
func IsGradient(val string) bool {
	lower := strings.ToLower(strings.TrimSpace(val))
	for _, prefix := range []string{"linear-gradient(", "radial-gradient(", "repeating-linear-gradient(", "repeating-radial-gradient(", "conic-gradient(", "repeating-conic-gradient("} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// Phase 23: List styling

// ListStyleType is a computed list-style-type: `none`, the name of a counter
// style, or the value of a <string> (ListStyleTypeIsString tells the last
// two apart), as Blink's ListStyleTypeData holds it
// (core/style/list_style_type_data.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ListStyleType string

// The list-style-type keywords layout asks for by name. Every other
// predefined counter style is known only to the UA counter style map
// (uaCounterStyleRules).
const (
	ListStyleTypeNone             ListStyleType = "none"
	ListStyleTypeDisc             ListStyleType = "disc"
	ListStyleTypeCircle           ListStyleType = "circle"
	ListStyleTypeSquare           ListStyleType = "square"
	ListStyleTypeDisclosureOpen   ListStyleType = "disclosure-open"
	ListStyleTypeDisclosureClosed ListStyleType = "disclosure-closed"
)

// ListStyleTypeTreeScope returns the tree scope the counter style name of
// list-style-type is looked up from; nil is the document's. See the field.
func (s *Style) ListStyleTypeTreeScope() *html.TreeScope { return s.listStyleTypeTreeScope }

// ContentTreeScope is ListStyleTypeTreeScope for the counter style names of
// content's counter() and counters().
func (s *Style) ContentTreeScope() *html.TreeScope { return s.contentTreeScope }

// counterStyleNameScope returns where s holds the tree scope the counter
// style names of longhand are looked up from, nil when longhand is neither
// list-style-type nor content.
func (s *Style) counterStyleNameScope(longhand string) **html.TreeScope {
	switch longhand {
	case "list-style-type":
		return &s.listStyleTypeTreeScope
	case "content":
		return &s.contentTreeScope
	}
	return nil
}

// GetListStyleType returns the list-style-type value (default: disc): a
// <string>'s value with its quotes stripped and its escapes decoded (so
// "2.\A0 \A0 " is "2." and two NBSPs, css-pseudo marker-word-spacing-ref),
// `none` in lower case, and a counter style name as counterStyleReference
// reads it.
func (s *Style) GetListStyleType() ListStyleType {
	val, ok := s.Get("list-style-type")
	switch {
	case !ok:
		return ListStyleTypeDisc
	case isQuotedStringValue(val):
		return ListStyleType(CSSStringValue(val))
	case strings.EqualFold(val, string(ListStyleTypeNone)):
		return ListStyleTypeNone
	}
	return ListStyleType(counterStyleReference(val))
}

// ListStyleTypeIsString reports whether list-style-type is a <string>
// (ListStyleTypeData::IsString).
func (s *Style) ListStyleTypeIsString() bool {
	val, ok := s.Get("list-style-type")
	return ok && isQuotedStringValue(val)
}

// GetListStylePosition returns the list-style-position value.
// Returns "outside" (default) or "inside".
func (s *Style) GetListStylePosition() string {
	if val, ok := s.Get("list-style-position"); ok {
		if val == "inside" {
			return "inside"
		}
	}
	return "outside"
}

// Phase 25: clip-path, filter, mix-blend-mode, mask-image

// ClipPathType represents the type of clip-path shape
type ClipPathType string

const (
	ClipPathNone    ClipPathType = "none"
	ClipPathCircle  ClipPathType = "circle"
	ClipPathEllipse ClipPathType = "ellipse"
	ClipPathPolygon ClipPathType = "polygon"
	// ClipPathInset is the inset() basic shape. Mirrors Blink's
	// BasicShapeInset (core/style/basic_shapes.h).
	ClipPathInset ClipPathType = "inset"
	// ClipPathReference is the `url(#id)` variant. Carries a
	// document-fragment id resolved at paint time against the SVG
	// resource registry. Mirrors Blink's ReferenceClipPathOperation
	// (core/style/clip_path_operation.h).
	ClipPathReference ClipPathType = "url"
)

// ClipPath represents a parsed clip-path value.
// Pixel values are stored directly. Percentage values (0-100) are stored
// in the Pct variants and the corresponding px field is set to -1.
type ClipPath struct {
	Type   ClipPathType
	Radius float64   // circle radius in px (-1 = default closest-side or use RadiusPct)
	Rx, Ry float64   // ellipse radii in px (-1 = default or use RxPct/RyPct)
	Cx, Cy float64   // center position in px (-1 = default center or use CxPct/CyPct)
	Points []float64 // polygon points [x1, y1, x2, y2, ...] in px or pct (see PointsPct)

	// Percentage flags — when true, the corresponding value is a percentage (0-100).
	RadiusPct float64 // circle radius as percentage (-1 = not set)
	RxPct     float64 // ellipse rx as percentage (-1 = not set)
	RyPct     float64 // ellipse ry as percentage (-1 = not set)
	CxPct     float64 // center x as percentage (-1 = not set)
	CyPct     float64 // center y as percentage (-1 = not set)
	PointsPct []bool  // per-coordinate: true = percentage, false = px

	// inset() offsets from the reference box edges, order top, right,
	// bottom, left (BasicShapeInset top_/right_/bottom_/left_). InsetsPct
	// marks a percentage (0-100): top/bottom resolve against the box
	// height, right/left against its width.
	Insets    [4]float64
	InsetsPct [4]bool
	// inset() `round` corner radii, order TL, TR, BR, BL
	// (BasicShapeInset *_radius_). InsetRadiiPct[i] = {Rx is %, Ry is %}:
	// Rx resolves against the box width, Ry against its height.
	InsetRadii    EllipticalRadii
	InsetRadiiPct [4][2]bool

	// ReferenceID is the fragment id of a `url(#id)` clip-path
	// reference (without the leading `#`). Populated only when Type
	// is ClipPathReference. Resolved by the SVG resource registry at
	// paint time. Mirrors Blink's ReferenceClipPathOperation::url().
	ReferenceID string
}

// GetClipPath parses the clip-path property
func (s *Style) GetClipPath() *ClipPath {
	val, ok := s.Get("clip-path")
	if !ok || val == "none" {
		return nil
	}
	val = strings.TrimSpace(val)

	if strings.HasPrefix(val, "circle(") {
		return parseClipPathCircle(val)
	}
	if strings.HasPrefix(val, "ellipse(") {
		return parseClipPathEllipse(val)
	}
	if strings.HasPrefix(val, "polygon(") {
		return parseClipPathPolygon(val)
	}
	if strings.HasPrefix(val, "inset(") {
		return parseClipPathInset(val)
	}
	if strings.HasPrefix(val, "url(") {
		return parseClipPathReference(val)
	}
	return nil
}

// parseClipPathInset parses `inset( <length-percentage>{1,4} [ round
// <'border-radius'> ]? )` (CSS Shapes 1 §3.1). The insets expand like
// margin (TRBL) and the radii like the border-radius shorthand, as Blink's
// ConsumeBasicShapeInset does (core/css/properties/css_parsing_utils.cc).
// Returns nil when the arguments are invalid, which leaves the property
// without a clip like any other invalid clip-path value.
func parseClipPathInset(val string) *ClipPath {
	parts := splitShorthandParts(extractParens(val, "inset"))
	var radiusParts []string
	if i := slices.Index(parts, "round"); i >= 0 {
		parts, radiusParts = parts[:i], parts[i+1:]
		if len(radiusParts) == 0 {
			return nil
		}
	}
	if len(parts) < 1 || len(parts) > 4 {
		return nil
	}
	cp := &ClipPath{Type: ClipPathInset, RadiusPct: -1, RxPct: -1, RyPct: -1, CxPct: -1, CyPct: -1}
	for i, p := range expandFourValues(parts) {
		v, pct, ok := parseClipPathValue(p)
		if !ok {
			return nil
		}
		cp.Insets[i], cp.InsetsPct[i] = v, pct
	}
	if radiusParts == nil {
		return cp
	}
	// Re-join before splitting on `/`: a glued `10px/5px` survives
	// splitShorthandParts as a single token.
	hParts, vParts := radiusParts, radiusParts
	if hHalf, vHalf, hasSlash := splitOnSlashOutsideParens(strings.Join(radiusParts, " ")); hasSlash {
		hParts = splitShorthandParts(strings.TrimSpace(hHalf))
		vParts = splitShorthandParts(strings.TrimSpace(vHalf))
	}
	if len(hParts) < 1 || len(hParts) > 4 || len(vParts) < 1 || len(vParts) > 4 {
		return nil
	}
	h, v := expandFourValues(hParts), expandFourValues(vParts)
	for i := range h {
		rx, rxPct, okX := parseClipPathValue(h[i])
		ry, ryPct, okY := parseClipPathValue(v[i])
		if !okX || !okY || rx < 0 || ry < 0 {
			return nil
		}
		cp.InsetRadii[i] = EllipticalRadius{Rx: rx, Ry: ry}
		cp.InsetRadiiPct[i] = [2]bool{rxPct, ryPct}
	}
	return cp
}

// parseClipPathReference parses the `url(#id)` clip-path variant.
// Returns a ClipPath with Type=ClipPathReference and the fragment id
// stripped of the leading `#`. Non-fragment URLs (`url(file.svg#id)`)
// are accepted but only the fragment portion is kept — louis14's
// document fragment resolution is in-document only (same as Blink's
// LookupSVGElementById which scans the current TreeScope).
//
// Returns nil when the value isn't a parseable url() or carries no id.
func parseClipPathReference(val string) *ClipPath {
	if !strings.HasPrefix(val, "url(") || !strings.HasSuffix(val, ")") {
		return nil
	}
	inner := val[4 : len(val)-1]
	inner = strings.TrimSpace(inner)
	// A quoted reference is its string's value.
	inner = CSSStringValue(inner)
	if inner == "" {
		return nil
	}
	// Extract the fragment after the `#`. If absent, treat the whole
	// value as the id — being lenient covers `url(myMask)` which
	// authors sometimes write (Blink ignores it as a malformed URL,
	// but accepting it matches what the existing mask-image parser
	// implicitly does for the same syntax).
	id := inner
	if i := strings.Index(inner, "#"); i >= 0 {
		id = inner[i+1:]
	}
	if id == "" {
		return nil
	}
	return &ClipPath{
		Type:        ClipPathReference,
		ReferenceID: id,
		RadiusPct:   -1, RxPct: -1, RyPct: -1, CxPct: -1, CyPct: -1,
	}
}

// ClipRect represents a parsed CSS clip: rect(top, right, bottom, left) value.
// All values are in pixels, relative to the element's border box top-left corner.
// The clip property is purely physical (CSS Writing Modes §7.6).
type ClipRect struct {
	Top    float64
	Right  float64
	Bottom float64
	Left   float64
}

// GetClipRect parses the legacy CSS clip: rect(top, right, bottom, left) property.
// Returns nil if clip is not set or is "auto".
func (s *Style) GetClipRect() *ClipRect {
	val, ok := s.Get("clip")
	if !ok || val == "auto" || val == "none" {
		return nil
	}
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "rect(") || !strings.HasSuffix(val, ")") {
		return nil
	}
	inner := val[5 : len(val)-1]
	// rect() values can be separated by commas or spaces
	inner = strings.ReplaceAll(inner, ",", " ")
	parts := strings.Fields(inner)
	if len(parts) != 4 {
		return nil
	}
	cr := &ClipRect{}
	if parts[0] == "auto" {
		cr.Top = 0
	} else if v, ok := s.GetLengthForVal(parts[0]); ok {
		cr.Top = v
	} else {
		return nil
	}
	if parts[1] == "auto" {
		cr.Right = -1 // sentinel: use element width
	} else if v, ok := s.GetLengthForVal(parts[1]); ok {
		cr.Right = v
	} else {
		return nil
	}
	if parts[2] == "auto" {
		cr.Bottom = -1 // sentinel: use element height
	} else if v, ok := s.GetLengthForVal(parts[2]); ok {
		cr.Bottom = v
	} else {
		return nil
	}
	if parts[3] == "auto" {
		cr.Left = 0
	} else if v, ok := s.GetLengthForVal(parts[3]); ok {
		cr.Left = v
	} else {
		return nil
	}
	return cr
}

// parseClipPathValue parses a length or percentage for clip-path.
// Returns (value, isPercent, ok). Percentages are returned as 0-100.
func parseClipPathValue(s string) (float64, bool, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		numStr := strings.TrimSuffix(s, "%")
		if v, err := strconv.ParseFloat(numStr, 64); err == nil {
			return v, true, true
		}
		return 0, false, false
	}
	if v, ok := ParseLength(s); ok {
		return v, false, true
	}
	return 0, false, false
}

func parseClipPathCircle(val string) *ClipPath {
	// circle() or circle(radius) or circle(radius at cx cy)
	inner := extractParens(val, "circle")
	cp := &ClipPath{Type: ClipPathCircle, Radius: -1, Cx: -1, Cy: -1, RadiusPct: -1, RxPct: -1, RyPct: -1, CxPct: -1, CyPct: -1}
	if inner == "" {
		return cp // defaults
	}
	parts := strings.SplitN(inner, " at ", 2)
	radiusPart := strings.TrimSpace(parts[0])
	if radiusPart != "" && radiusPart != "closest-side" && radiusPart != "farthest-side" {
		if v, isPct, ok := parseClipPathValue(radiusPart); ok {
			if isPct {
				cp.RadiusPct = v
			} else {
				cp.Radius = v
			}
		}
	}
	if len(parts) == 2 {
		parseClipPathPosition(strings.TrimSpace(parts[1]), cp)
	}
	return cp
}

func parseClipPathEllipse(val string) *ClipPath {
	// ellipse(rx ry at cx cy)
	inner := extractParens(val, "ellipse")
	cp := &ClipPath{Type: ClipPathEllipse, Rx: -1, Ry: -1, Cx: -1, Cy: -1, RadiusPct: -1, RxPct: -1, RyPct: -1, CxPct: -1, CyPct: -1}
	if inner == "" {
		return cp
	}
	parts := strings.SplitN(inner, " at ", 2)
	radii := strings.Fields(strings.TrimSpace(parts[0]))
	if len(radii) >= 2 {
		if v, isPct, ok := parseClipPathValue(radii[0]); ok {
			if isPct {
				cp.RxPct = v
			} else {
				cp.Rx = v
			}
		}
		if v, isPct, ok := parseClipPathValue(radii[1]); ok {
			if isPct {
				cp.RyPct = v
			} else {
				cp.Ry = v
			}
		}
	}
	if len(parts) == 2 {
		parseClipPathPosition(strings.TrimSpace(parts[1]), cp)
	}
	return cp
}

func parseClipPathPolygon(val string) *ClipPath {
	// polygon(x1 y1, x2 y2, ...)
	inner := extractParens(val, "polygon")
	cp := &ClipPath{Type: ClipPathPolygon, RadiusPct: -1, RxPct: -1, RyPct: -1, CxPct: -1, CyPct: -1}
	if inner == "" {
		return cp
	}
	// Skip optional fill-rule (nonzero, evenodd)
	if strings.HasPrefix(inner, "nonzero,") || strings.HasPrefix(inner, "evenodd,") {
		inner = inner[strings.Index(inner, ",")+1:]
	}
	pairs := strings.Split(inner, ",")
	for _, pair := range pairs {
		coords := strings.Fields(strings.TrimSpace(pair))
		if len(coords) >= 2 {
			xVal, xPct, xOk := parseClipPathValue(coords[0])
			yVal, yPct, yOk := parseClipPathValue(coords[1])
			if xOk && yOk {
				cp.Points = append(cp.Points, xVal, yVal)
				cp.PointsPct = append(cp.PointsPct, xPct, yPct)
			}
		}
	}
	return cp
}

// extractParens extracts the content between parentheses for a function like "circle(...)"
func extractParens(val, funcName string) string {
	start := len(funcName) + 1 // skip "funcName("
	end := strings.LastIndex(val, ")")
	if end <= start {
		return ""
	}
	return strings.TrimSpace(val[start:end])
}

// parsePosition parses "cx cy" values, setting -1 for "center" keyword
func parsePosition(pos string, cx, cy *float64) {
	fields := strings.Fields(pos)
	if len(fields) >= 1 {
		if fields[0] == "center" {
			*cx = -1
		} else if v, ok := ParseLength(fields[0]); ok {
			*cx = v
		}
	}
	if len(fields) >= 2 {
		if fields[1] == "center" {
			*cy = -1
		} else if v, ok := ParseLength(fields[1]); ok {
			*cy = v
		}
	}
}

// parseClipPathPosition parses "cx cy" for clip-path, supporting percentages.
func parseClipPathPosition(pos string, cp *ClipPath) {
	fields := strings.Fields(pos)
	if len(fields) >= 1 {
		if fields[0] == "center" {
			cp.Cx = -1
		} else if v, isPct, ok := parseClipPathValue(fields[0]); ok {
			if isPct {
				cp.CxPct = v
				cp.Cx = -1 // signal to use CxPct
			} else {
				cp.Cx = v
			}
		}
	}
	if len(fields) >= 2 {
		if fields[1] == "center" {
			cp.Cy = -1
		} else if v, isPct, ok := parseClipPathValue(fields[1]); ok {
			if isPct {
				cp.CyPct = v
				cp.Cy = -1 // signal to use CyPct
			} else {
				cp.Cy = v
			}
		}
	}
}

// ResolveClipPath resolves a ClipPath's default values and percentages
// against a box's border-box dimensions. Returns absolute pixel coordinates.
func (cp *ClipPath) ResolveClipPath(boxWidth, boxHeight float64) *ClipPath {
	resolved := *cp
	// Copy slices so we don't mutate the original.
	if len(cp.Points) > 0 {
		resolved.Points = make([]float64, len(cp.Points))
		copy(resolved.Points, cp.Points)
	}

	// Resolve center position.
	if resolved.CxPct >= 0 {
		resolved.Cx = resolved.CxPct / 100 * boxWidth
	} else if resolved.Cx < 0 {
		resolved.Cx = boxWidth / 2
	}
	if resolved.CyPct >= 0 {
		resolved.Cy = resolved.CyPct / 100 * boxHeight
	} else if resolved.Cy < 0 {
		resolved.Cy = boxHeight / 2
	}

	switch cp.Type {
	case ClipPathCircle:
		if resolved.RadiusPct >= 0 {
			// Per spec, percentage radius for circle() is relative to
			// sqrt(width^2 + height^2) / sqrt(2).
			resolved.Radius = resolved.RadiusPct / 100 * math.Sqrt(boxWidth*boxWidth+boxHeight*boxHeight) / math.Sqrt(2)
		} else if resolved.Radius < 0 {
			// closest-side: distance from center to closest edge
			resolved.Radius = math.Min(
				math.Min(resolved.Cx, boxWidth-resolved.Cx),
				math.Min(resolved.Cy, boxHeight-resolved.Cy),
			)
		}
	case ClipPathEllipse:
		if resolved.RxPct >= 0 {
			resolved.Rx = resolved.RxPct / 100 * boxWidth
		} else if resolved.Rx < 0 {
			resolved.Rx = boxWidth / 2
		}
		if resolved.RyPct >= 0 {
			resolved.Ry = resolved.RyPct / 100 * boxHeight
		} else if resolved.Ry < 0 {
			resolved.Ry = boxHeight / 2
		}
	case ClipPathInset:
		// BasicShapeInset::GetPath (basic_shapes.cc:352-373 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): top/bottom against
		// the box height, left/right and every Rx against its width, Ry
		// against its height.
		for i := range resolved.Insets {
			if resolved.InsetsPct[i] {
				ref := boxHeight
				if i == 1 || i == 3 {
					ref = boxWidth
				}
				resolved.Insets[i] = resolved.Insets[i] / 100 * ref
			}
		}
		for i := range resolved.InsetRadii {
			if resolved.InsetRadiiPct[i][0] {
				resolved.InsetRadii[i].Rx = resolved.InsetRadii[i].Rx / 100 * boxWidth
			}
			if resolved.InsetRadiiPct[i][1] {
				resolved.InsetRadii[i].Ry = resolved.InsetRadii[i].Ry / 100 * boxHeight
			}
		}
	case ClipPathPolygon:
		for i := 0; i < len(resolved.Points)-1; i += 2 {
			if i < len(resolved.PointsPct) && resolved.PointsPct[i] {
				resolved.Points[i] = resolved.Points[i] / 100 * boxWidth
			}
			if i+1 < len(resolved.PointsPct) && resolved.PointsPct[i+1] {
				resolved.Points[i+1] = resolved.Points[i+1] / 100 * boxHeight
			}
		}
	}
	return &resolved
}

// FilterFunction represents a single CSS filter function
type FilterFunction struct {
	Name  string  // "opacity", "contrast", "grayscale", "blur", "drop-shadow", "url", etc.
	Value float64 // The function argument (0-1 for opacity, 0-N for contrast, etc.)

	// drop-shadow specific fields.
	ShadowOffsetX float64
	ShadowOffsetY float64
	ShadowBlur    float64
	ShadowColor   Color
	// ShadowUseCurrentColor is true when the drop-shadow color is omitted or
	// the literal "currentcolor"; the painter resolves it from the element's
	// computed color. Mirrors CSS Filter Effects: drop-shadow's color
	// defaults to currentColor, not black.
	ShadowUseCurrentColor bool

	// URL is set for a url(#id) reference filter (Name == "url").
	// URL.Absolute is the parse-time-resolved form consumers should fetch;
	// URL.Relative preserves the original `url()` inner value.
	URL URLData
}

// GetFilter parses the filter property and returns filter functions. The
// stored value has already been resolved at CSS-parse time by
// ParserContext.RewriteURLs (LOU-138 phase 2), so parseFilterList here
// is purely tokenization — no URL resolution.
func (s *Style) GetFilter() []FilterFunction {
	val, ok := s.Get("filter")
	if !ok || val == "none" {
		return nil
	}
	return parseFilterList(val)
}

// parseFilterList parses a CSS <filter-value-list> — a whitespace-separated
// list of filter functions and/or url() references. Shared by GetFilter and
// GetBackdropFilter. url() inners come in pre-resolved (the stylesheet's
// ParserContext.RewriteURLs ran at CSS-parse time) so both URLData fields
// hold the absolute form. Matches Blink's `CSSUrlData` parse-time
// resolution (`core/css/css_url_data.cc:82-95` @ chromium-main
// bf955d02bf0b0c67868b2e62359c0af199af9acc).
func parseFilterList(val string) []FilterFunction {
	var filters []FilterFunction
	val = strings.TrimSpace(val)
	for len(val) > 0 {
		val = strings.TrimSpace(val)
		parenIdx := strings.Index(val, "(")
		if parenIdx < 0 {
			break
		}
		name := strings.ToLower(strings.TrimSpace(val[:parenIdx]))
		if name == "url" {
			// A url() stage tokenizes as a lone url() does (ConsumeURL). A
			// malformed one makes the whole list invalid, as Blink's
			// ConsumeFilterFunctionList stops there and the declaration then
			// fails (css_parsing_utils.cc:3993-4017 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			u, rest, ok := ConsumeURL(val)
			if !ok {
				return nil
			}
			filters = append(filters, FilterFunction{Name: "url", URL: URLData{Relative: u, Absolute: u}})
			val = rest
			continue
		}
		// Find matching close paren (handles nested parens like rgb() in drop-shadow).
		closeIdx := findMatchingParen(val[parenIdx:])
		if closeIdx < 0 {
			break
		}
		arg := strings.TrimSpace(val[parenIdx+1 : parenIdx+closeIdx])
		switch name {
		case "drop-shadow":
			filters = append(filters, parseDropShadowFunction(arg))
		case "blur":
			// blur() takes an optional <length>; default 0.
			filters = append(filters, FilterFunction{Name: name, Value: parseLengthValue(arg)})
		case "hue-rotate":
			// hue-rotate takes an optional <angle>; default 0.
			ff := FilterFunction{Name: name}
			if a := parseAngle(arg); a != nil {
				ff.Value = *a
			}
			filters = append(filters, ff)
		default:
			// grayscale/sepia/saturate/invert/opacity/brightness/contrast:
			// optional <number> or <percentage>. Per Filter Effects 1 the
			// argument may be omitted: brightness/contrast/opacity/saturate
			// default to 1, grayscale/sepia/invert also default to 1.
			value := 1.0
			if arg != "" {
				if pct, ok := ParsePercentage(arg); ok {
					value = pct / 100.0
				} else if f, err := strconv.ParseFloat(strings.TrimSpace(arg), 64); err == nil {
					value = f
				}
			}
			filters = append(filters, FilterFunction{Name: name, Value: value})
		}
		val = val[parenIdx+closeIdx+1:]
	}
	return filters
}

// parseDropShadowFunction parses a drop-shadow() argument:
// [<color>?] <offset-x> <offset-y> <blur-radius>? [<color>?]. Per spec the
// color defaults to currentColor.
func parseDropShadowFunction(arg string) FilterFunction {
	ff := FilterFunction{Name: "drop-shadow", ShadowUseCurrentColor: true}
	parts := splitFilterArgs(arg)
	// A leading or trailing token may be a color. Identify color tokens by
	// attempting to parse them; lengths fail ParseColor.
	isColorTok := func(tok string) bool {
		t := strings.TrimSpace(tok)
		if strings.EqualFold(t, "currentcolor") {
			return true
		}
		_, ok := ParseColor(t)
		return ok
	}
	// Pull off a leading color.
	if len(parts) > 0 && isColorTok(parts[0]) {
		if !strings.EqualFold(strings.TrimSpace(parts[0]), "currentcolor") {
			if c, ok := ParseColor(strings.TrimSpace(parts[0])); ok {
				ff.ShadowColor = c
				ff.ShadowUseCurrentColor = false
			}
		}
		parts = parts[1:]
	}
	// Pull off a trailing color. rgb()/rgba()/hsl() come through splitFilterArgs
	// as a single token, so a trailing color is the last token only.
	if len(parts) > 2 && isColorTok(parts[len(parts)-1]) {
		last := strings.TrimSpace(parts[len(parts)-1])
		if !strings.EqualFold(last, "currentcolor") {
			if c, ok := ParseColor(last); ok {
				ff.ShadowColor = c
				ff.ShadowUseCurrentColor = false
			}
		}
		parts = parts[:len(parts)-1]
	}
	// Remaining: offset-x offset-y [blur].
	if len(parts) >= 2 {
		ff.ShadowOffsetX = parseLengthValue(parts[0])
		ff.ShadowOffsetY = parseLengthValue(parts[1])
	}
	if len(parts) >= 3 {
		ff.ShadowBlur = parseLengthValue(parts[2])
	}
	return ff
}

// findMatchingParen finds the matching closing paren for an opening paren at s[0].
// Returns the index of the matching ')' relative to s, or -1 if not found.
func findMatchingParen(s string) int {
	depth := 0
	for i, ch := range s {
		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitFilterArgs splits a drop-shadow argument string into parts,
// handling rgb()/rgba() color function arguments.
func splitFilterArgs(s string) []string {
	var parts []string
	s = strings.TrimSpace(s)
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ', '\t':
			if depth == 0 && i > start {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			} else if depth == 0 {
				start = i + 1
			}
		case ',':
			// Inside rgb(), commas are part of the color
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if start < len(s) {
		parts = append(parts, strings.TrimSpace(s[start:]))
	}
	return parts
}

// MixBlendMode represents the mix-blend-mode property value
type MixBlendMode string

const (
	MixBlendModeNormal     MixBlendMode = "normal"
	MixBlendModeDifference MixBlendMode = "difference"
	MixBlendModeMultiply   MixBlendMode = "multiply"
	MixBlendModeScreen     MixBlendMode = "screen"
	MixBlendModeOverlay    MixBlendMode = "overlay"
	MixBlendModeDarken     MixBlendMode = "darken"
	MixBlendModeLighten    MixBlendMode = "lighten"
)

// GetMixBlendMode returns the mix-blend-mode value (default: normal)
func (s *Style) GetMixBlendMode() MixBlendMode {
	if val, ok := s.Get("mix-blend-mode"); ok {
		switch val {
		case "difference":
			return MixBlendModeDifference
		case "multiply":
			return MixBlendModeMultiply
		case "screen":
			return MixBlendModeScreen
		case "overlay":
			return MixBlendModeOverlay
		case "darken":
			return MixBlendModeDarken
		case "lighten":
			return MixBlendModeLighten
		}
	}
	return MixBlendModeNormal
}

// TextOverflowType represents the text-overflow CSS property.
// Mirrors Blink's TextOverflow enum in
// third_party/blink/renderer/core/style/computed_style_constants.h @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type TextOverflowType int

const (
	TextOverflowClip TextOverflowType = iota
	TextOverflowEllipsis
	TextOverflowString
)

// GetTextOverflow returns the text-overflow type (default: clip).
// CSS UI 4 §6.2 allows `clip | ellipsis | <string>`. When the property
// value is a string literal, this returns TextOverflowString; the
// actual replacement string is available via GetTextOverflowString().
func (s *Style) GetTextOverflow() TextOverflowType {
	val, ok := s.Get("text-overflow")
	if !ok {
		return TextOverflowClip
	}
	switch val {
	case "ellipsis":
		return TextOverflowEllipsis
	case "clip":
		return TextOverflowClip
	}
	// Anything else that looks like a quoted string literal (the parser
	// preserves the surrounding quotes) is a custom replacement string.
	if isQuotedStringValue(val) {
		return TextOverflowString
	}
	return TextOverflowClip
}

// GetTextOverflowString returns the replacement string used when
// text-overflow is a <string>. Empty when the property is not set to a
// string. Surrounding quotes are stripped and CSS string escapes
// (\xxxx, \\, \") are resolved.
func (s *Style) GetTextOverflowString() string {
	val, ok := s.Get("text-overflow")
	if !ok || !isQuotedStringValue(val) {
		return ""
	}
	return CSSStringValue(val)
}

// isQuotedStringValue reports whether val is a CSS <string> token
// (single- or double-quoted, length ≥ 2).
func isQuotedStringValue(val string) bool {
	if len(val) < 2 {
		return false
	}
	q := val[0]
	if q != '"' && q != '\'' {
		return false
	}
	return val[len(val)-1] == q
}

// CSSStringValue is the value of a quoted CSS <string> token, its escapes
// resolved (consumeStringToken), as Blink reads a CSSStringValue's Value():
// a declaration stores a string as serializeString writes it, escapes and
// all (unescapeCSSKeepingURLs). Anything else is returned as is.
func CSSStringValue(val string) string {
	if !isQuotedStringValue(val) {
		return val
	}
	if value, n, ok := consumeStringToken(val[1:], val[0]); ok && 1+n == len(val) {
		return value
	}
	return val
}

// GetWordBreak returns the word-break value (default: "normal")
func (s *Style) GetWordBreak() string {
	if val, ok := s.Get("word-break"); ok {
		return val
	}
	return "normal"
}

// GetOverflowWrap returns the overflow-wrap value (default: "normal").
// Also checks the legacy word-wrap alias.
func (s *Style) GetOverflowWrap() string {
	if val, ok := s.Get("overflow-wrap"); ok {
		return val
	}
	if val, ok := s.Get("word-wrap"); ok {
		return val
	}
	return "normal"
}

// BoxDecorationBreak represents the box-decoration-break CSS property.
// slice (default): decorations are treated as belonging to the whole element —
//
//	block-start appears only on the first fragment, block-end only on the last.
//
// clone: each fragment is an independent decorated box — all four borders
//
//	appear on every fragment, backgrounds repeat on each fragment.
type BoxDecorationBreak int

const (
	BoxDecorationBreakSlice BoxDecorationBreak = iota
	BoxDecorationBreakClone
)

// GetBoxDecorationBreak returns the box-decoration-break value (default: slice).
// Also checks the -webkit-box-decoration-break vendor-prefixed alias.
func (s *Style) GetBoxDecorationBreak() BoxDecorationBreak {
	if val, ok := s.Get("box-decoration-break"); ok {
		if val == "clone" {
			return BoxDecorationBreakClone
		}
		return BoxDecorationBreakSlice
	}
	if val, ok := s.Get("-webkit-box-decoration-break"); ok {
		if val == "clone" {
			return BoxDecorationBreakClone
		}
	}
	return BoxDecorationBreakSlice
}

// ObjectFit represents the object-fit CSS property
type ObjectFit int

const (
	ObjectFitFill ObjectFit = iota
	ObjectFitContain
	ObjectFitCover
	ObjectFitNone
	ObjectFitScaleDown
)

// GetTextWrap answers what callers ask of the text-wrap shorthand: "nowrap"
// when text-wrap-mode is, else the text-wrap-style, "normal" for auto.
func (s *Style) GetTextWrap() string {
	if s.GetTextWrapMode() == TextWrapModeNowrap {
		return "nowrap"
	}
	if style := s.GetTextWrapStyle(); style != TextWrapStyleAuto {
		return string(style)
	}
	return "normal"
}

// GetObjectFit returns the object-fit value (default: fill)
func (s *Style) GetObjectFit() ObjectFit {
	if val, ok := s.Get("object-fit"); ok {
		switch val {
		case "contain":
			return ObjectFitContain
		case "cover":
			return ObjectFitCover
		case "none":
			return ObjectFitNone
		case "scale-down":
			return ObjectFitScaleDown
		}
	}
	return ObjectFitFill
}

// ImageOrientation returns the computed image-orientation: whether images
// respect their EXIF orientation. Mirrors ComputedStyle::ImageOrientation
// with StyleBuilderConverter::ConvertImageOrientation
// (style_builder_converter.cc:3429-3436 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): none is
// kDoNotRespectImageOrientation, anything else (the initial from-image) is
// kRespectImageOrientation (css_properties.json5:4038-4052).
func (s *Style) ImageOrientation() graphics.RespectImageOrientationEnum {
	if v, ok := s.Get("image-orientation"); ok && strings.EqualFold(strings.TrimSpace(v), "none") {
		return graphics.DoNotRespectImageOrientation
	}
	return graphics.RespectImageOrientation
}

// InitialObjectPosition is object-position's initial value,
// LengthPoint(Length::Percent(50), Length::Percent(50))
// (css_properties.json5:4625 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// ComputedStyleInitialValues::InitialObjectPosition).
var InitialObjectPosition = LengthPoint{X: Length{Percent: 50}, Y: Length{Percent: 50}}

// ObjectPosition returns the computed object-position. Mirrors
// ComputedStyle::ObjectPosition, whose value StyleBuilderConverter::
// ConvertPosition builds (style_builder_converter.cc:2471 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) from the CSSValuePair
// ObjectPosition::ParseSingleValue consumed (longhands_custom.cc:7317). The
// declaration was validated by isValidObjectPositionValue; a value that still
// fails to parse (e.g. after var() substitution) is the initial value.
func (s *Style) ObjectPosition() LengthPoint {
	val, ok := s.Get("object-position")
	if !ok {
		return InitialObjectPosition
	}
	stream := newComponentStream(val)
	x, y, ok := consumePosition(stream, false, false)
	if !ok || !stream.atEnd() {
		return InitialObjectPosition
	}
	ctx := s.cssToLengthConversionData()
	lx, okX := convertPositionLength(x, "left", "right", ctx)
	ly, okY := convertPositionLength(y, "top", "bottom", ctx)
	if !okX || !okY {
		return InitialObjectPosition
	}
	return LengthPoint{X: lx, Y: ly}
}

// convertPositionLength converts one axis of a consumed <position> to a
// Length. Mirrors StyleBuilderConverter::ConvertPositionLength<cssValueFor0,
// cssValueFor100> (style_builder_converter.h:542 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an edge + offset pair is the
// offset from the near edge, or 100% minus it from the far edge; a lone
// keyword is 0%, 100% or 50% (center); otherwise the <length-percentage>.
func convertPositionLength(a positionAxis, edgeFor0, edgeFor100 string, ctx calcContext) (Length, bool) {
	if a.offset != "" && a.edge != "" {
		l, ok := convertLength(a.offset, ctx)
		if a.edge == edgeFor100 {
			l = l.SubtractFromOneHundredPercent()
		}
		return l, ok
	}
	switch a.edge {
	case edgeFor0:
		return Length{Percent: 0}, true
	case edgeFor100:
		return Length{Percent: 100}, true
	case "center":
		return Length{Percent: 50}, true
	}
	return convertLength(a.offset, ctx)
}

// AspectRatio represents a parsed aspect-ratio CSS value
type AspectRatio struct {
	Width  float64 // Numerator (e.g., 16 in 16/9)
	Height float64 // Denominator (e.g., 9 in 16/9)
	IsSet  bool    // True if aspect-ratio has a <ratio>
	// Auto is true for `auto && <ratio>` (EAspectRatioType::kAutoAndRatio):
	// a replaced element with a natural ratio uses that instead
	// (BlockNode::GetReplacedAspectRatio).
	Auto bool
}

// GetAspectRatio parses the aspect-ratio property: `auto`, `<ratio>`, or
// `auto && <ratio>` in either order. Formats of <ratio>: "16/9", "16 / 9",
// "1.5".
func (s *Style) GetAspectRatio() AspectRatio {
	val, ok := s.Get("aspect-ratio")
	if !ok {
		return AspectRatio{}
	}
	auto := false
	var rest []string
	for _, f := range strings.Fields(val) {
		if !auto && strings.EqualFold(f, "auto") {
			auto = true
			continue
		}
		rest = append(rest, f)
	}
	val = strings.Join(rest, " ")
	if val == "" {
		return AspectRatio{}
	}
	// Try "W / H" or "W/H" format
	if idx := strings.Index(val, "/"); idx >= 0 {
		wStr := strings.TrimSpace(val[:idx])
		hStr := strings.TrimSpace(val[idx+1:])
		w, errW := strconv.ParseFloat(wStr, 64)
		h, errH := strconv.ParseFloat(hStr, 64)
		if errW == nil && errH == nil && w > 0 && h > 0 {
			return AspectRatio{Width: w, Height: h, IsSet: true, Auto: auto}
		}
	}
	// Try single number (e.g., "1.5" means 1.5/1)
	if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil && f > 0 {
		return AspectRatio{Width: f, Height: 1, IsSet: true, Auto: auto}
	}
	return AspectRatio{}
}

// GetMaskImage returns the mask-image property value.
//
// Resolution order (matches CSS Masking 1 §6.2 + the SVG `mask`
// presentation attribute):
//
//  1. `mask-image` longhand
//  2. `-webkit-mask-image` vendor longhand
//  3. `mask` shorthand (covers the SVG presentation attribute case:
//     `<rect mask="url(#m)"/>` cascades into `mask: url(#m)`, which
//     the CSS Masking shorthand expands to `mask-image: url(#m)`).
//     We treat the raw shorthand value as the image source — Phase 5
//     doesn't yet parse the full shorthand grammar, but the SVG
//     reftests in scope only ever use the `url(#…)` form, which is
//     a valid single-image mask-image value.
func (s *Style) GetMaskImage() string {
	if val, ok := s.Get("mask-image"); ok {
		return val
	}
	// Also check -webkit-mask-image
	if val, ok := s.Get("-webkit-mask-image"); ok {
		return val
	}
	if val, ok := s.Get("mask"); ok && val != "" && val != "none" {
		return val
	}
	return "none"
}

// GetTabSize returns the tab-size property value.
// Returns (value, isLength) where:
//   - isLength=true: value is a pixel length (e.g., tab-size: 80px → 80.0)
//   - isLength=false: value is a character count (e.g., tab-size: 4 → 4.0)
//
// Default is 8 characters (isLength=false).
func (s *Style) GetTabSize() (float64, bool) {
	if val, ok := s.Get("tab-size"); ok {
		val = strings.TrimSpace(val)
		// A unitless math function is a <number>: a space count, clamped to
		// tab-size's non-negative range (TabSize::ParseSingleValue kNonNegative,
		// CSSMathFunctionValue::ClampToPermittedRange,
		// core/css/properties/longhands/longhands_custom.cc:9892-9905,
		// core/css/css_math_function_value.cc:190-202 @
		// 5992657f556bcd9d207a4aca187488462f027cab).
		if isUnitlessMath(val) {
			if num, ok2 := EvalMathFunction(val, s.cssToLengthConversionData()); ok2 {
				return math.Max(num, 0), false
			}
		}
		// A number (a character count) is tried first, as TabSize::
		// ParseSingleValue does (core/css/properties/longhands/
		// longhands_custom.cc:9970-9982 @
		// feb46ee808abee961e9321277b70b55697d3f8ad),
		// so a unitless 0 is a count of 0.
		if num, err := strconv.ParseFloat(val, 64); err == nil {
			return num, false // isLength=false
		}
		// Otherwise a length (px, em, etc.)
		if length, ok2 := s.GetLengthForVal(val); ok2 {
			return length, true // isLength=true
		}
	}
	return 8, false // Default: 8 characters
}

// GetBackdropFilter parses the backdrop-filter property and returns filter
// functions. Phase 2 of LOU-138 makes the stored value already-absolute —
// see GetFilter for the idempotency rationale.
func (s *Style) GetBackdropFilter() []FilterFunction {
	val, ok := s.Get("backdrop-filter")
	if !ok || val == "none" || val == "" {
		return nil
	}
	// backdrop-filter accepts the same <filter-value-list> as filter.
	return parseFilterList(val)
}

// IsBackdropRoot mirrors the predicate enumerated in CSS Filter Effects 2 §3.5
// (https://drafts.csswg.org/filter-effects-2/#BackdropRoot). An element forms
// a Backdrop Root when any of these hold:
//   - filter is not "none"
//   - opacity is < 1
//   - mask, mask-image, mask-border, or clip-path is not "none"
//   - backdrop-filter is not "none"
//   - mix-blend-mode is not "normal"
//   - will-change names any property whose non-initial value would itself
//     create a Backdrop Root
//   - a current or in-effect animation of opacity, filter or backdrop-filter,
//     whatever its value: Blink makes it a compositing reason
//     (compositing_reason_finder.cc:576-588 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the element's effect node
//     is a render surface
//
// The root element is also a Backdrop Root, but that is handled separately
// by the renderer (the canvas itself is the implicit backdrop), so it is not
// reported here.
//
// Notably, transform, perspective, z-index, and fixed/sticky positioning DO
// NOT create a Backdrop Root — the spec deliberately excludes them so a
// transformed ancestor still lets a descendant's backdrop-filter sample
// further-up ancestors. This is what distinguishes Backdrop Root from the
// general stacking-context predicate.
//
// Mirrors Blink's `ComputedStyle::IsBackdropRoot()` /
// `effect_paint_property_node.cc::DetermineBackdropRoot()` at Chromium
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (s *Style) IsBackdropRoot() bool {
	if s.HasNonInitialOpacity() || s.HasNonInitialFilter() || s.HasNonInitialBackdropFilter() ||
		s.hasCurrentFilterOrBackdropFilterAnimation() {
		return true
	}
	if s.HasMask() {
		return true
	}
	// HasClipPath uses a raw lookup so unparsed shape values (e.g.
	// `clip-path: inset(-100%)`) still report as Backdrop Root creators.
	if s.HasClipPath() {
		return true
	}
	if s.HasBlendMode() {
		return true
	}
	// will-change: any property that would itself form a backdrop-root
	// when set to a non-initial value (per spec). We consult a small
	// dedicated set rather than the broader stacking-context will-change
	// set because backdrop-root has a narrower trigger list (transform/
	// z-index/position-related properties are intentionally excluded).
	wc := s.GetWillChangeData()
	if wc != nil {
		for lh := range wc.Longhands {
			if willChangeBackdropRootSet[lh] {
				return true
			}
		}
	}
	return false
}

// willChangeBackdropRootSet enumerates the resolved longhands whose
// non-initial value would, on their own, create a backdrop-root per the
// trigger list in IsBackdropRoot. Sourced from CSS Filter Effects 2 §3.5 and
// the implementation in Blink at
// `effect_paint_property_node.cc::DetermineBackdropRoot()`
// (4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
var willChangeBackdropRootSet = map[string]bool{
	"opacity":         true,
	"filter":          true,
	"backdrop-filter": true,
	"mask":            true,
	"mask-image":      true,
	"mask-border":     true,
	"clip-path":       true,
	"mix-blend-mode":  true,
}

// GetBorderImageSource returns the border-image-source value.
func (s *Style) GetBorderImageSource() string {
	if v, ok := s.Get("border-image-source"); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// GetIsolation returns the isolation property value (default: "auto")
func (s *Style) GetIsolation() string {
	if val, ok := s.Get("isolation"); ok {
		return val
	}
	return "auto"
}

// GetWillChange returns the list of property names specified in will-change.
// Returns nil for "will-change: auto" or if not specified.
func (s *Style) GetWillChange() []string {
	val, ok := s.Get("will-change")
	if !ok || val == "" || val == "auto" {
		return nil
	}
	parts := strings.Split(val, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && p != "auto" {
			result = append(result, p)
		}
	}
	return result
}

// GetTextDecorationStyle returns the text-decoration-style value (default: "solid")
func (s *Style) GetTextDecorationStyle() string {
	if val, ok := s.Get("text-decoration-style"); ok {
		return val
	}
	return "solid"
}

// GetTextDecorationThickness returns the text-decoration-thickness value in pixels (default: 1)
func (s *Style) GetTextDecorationThickness() float64 {
	if val, ok := s.Get("text-decoration-thickness"); ok {
		if val == "auto" || val == "from-font" {
			return 1
		}
		if length, ok := s.GetLengthForVal(val); ok {
			return length
		}
	}
	return 1
}

// GetHyphens returns the hyphens property value.
// Values: "none", "manual", "auto".
// Default is "manual" (CSS default for HTML content).
// "auto" enables heuristic English syllable hyphenation in the line breaker.
func (s *Style) GetHyphens() string {
	if val, ok := s.Get("hyphens"); ok {
		val = strings.TrimSpace(strings.ToLower(val))
		switch val {
		case "none", "manual", "auto":
			return val
		}
	}
	return "manual"
}

// GetLineBreak returns the line-break property value (CSS Text 3 §5.5).
// Values: "auto", "loose", "normal", "strict", "anywhere"; default "auto".
// "anywhere" maps to character-level breaking that ignores UAX#14
// prohibitions — Blink LineBreaker::SetCurrentStyleForce turns
// LineBreak::kAnywhere into LineBreakType::kBreakCharacter
// (line_breaker.cc:4559-4563 @ 43cee02dc59fdad798675a735737510ecf0c9064).
func (s *Style) GetLineBreak() string {
	if val, ok := s.Get("line-break"); ok {
		val = strings.TrimSpace(strings.ToLower(val))
		switch val {
		case "auto", "loose", "normal", "strict", "anywhere":
			return val
		}
	}
	return "auto"
}

// GetTextEmphasisStyle returns the text-emphasis-style value.
func (s *Style) GetTextEmphasisStyle() string {
	v, _ := s.Get("text-emphasis-style")
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return "none"
	}
	return v
}

// GetTextEmphasisColor returns the text-emphasis color (defaults to currentColor).
func (s *Style) GetTextEmphasisColor() Color {
	return s.VisitedDependentColor("text-emphasis-color")
}

// GetTextFillColor returns the used -webkit-text-fill-color, the color text
// glyphs are filled with: the property's color, its initial currentcolor
// being this element's color. Mirrors WebkitTextFillColor::
// ColorIncludingFallback (core/css/properties/longhands/
// longhands_custom.cc:12106-12117 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextFillColor() Color {
	return s.VisitedDependentColor("-webkit-text-fill-color")
}

// GetTextEmphasisPosition returns where emphasis marks appear: `auto`, the
// initial value (ComputedStyleInitialValues::InitialTextEmphasisPosition with
// TextEmphasisPositionAuto, which ComputedStyle::
// GetTextEmphasisLineLogicalSide resolves, core/style/computed_style.cc:
// 2089-2112 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), when unset.
func (s *Style) GetTextEmphasisPosition() string {
	v, _ := s.Get("text-emphasis-position")
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return "auto"
	}
	return v
}

// GetTextEmphasisLineLogicalOver resolves the text-emphasis-position keyword
// combination through the writing mode and returns true when the mark paints
// on the kOver line-logical side, false for kUnder.
//
// Mirrors Blink's ComputedStyle::GetTextEmphasisLineLogicalSide()
// (third_party/blink/renderer/core/style/computed_style.cc @ Chromium SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Per CSS Text Decor §3.4 the
// position keywords resolve as:
//
//   - horizontal writing modes:       over → kOver, under → kUnder
//   - vertical-rl / vertical-lr /
//     sideways-rl:                    right → kOver, left → kUnder
//   - sideways-lr:                    left  → kOver, right → kUnder
//
// kOver means "above the inline progression line" — in horizontal-tb that is
// physically above the text; in vertical-rl/-lr/sideways-rl it is physically
// to the right of the text column; in sideways-lr it is physically to the
// left of the column.
func (s *Style) GetTextEmphasisLineLogicalOver(isHorizontal, isSidewaysLR bool) bool {
	pos := s.GetTextEmphasisPosition()
	// `auto` and any value missing an axis keyword default to kOver per
	// Blink's resolver — over for horizontal-tb (kUnder for macrolanguage
	// Chinese, which layout.TextEmphasisLineLogicalOver adds) and right (= kOver) for the vertical
	// modes including sideways-rl; sideways-lr resolves auto to kUnder
	// in Blink, but the WPT auto/default tests pin only the horizontal
	// and vertical-rl defaults.
	if pos == "auto" {
		if isSidewaysLR {
			return false
		}
		return true
	}
	hasOver := strings.Contains(pos, "over")
	hasUnder := strings.Contains(pos, "under")
	hasRight := strings.Contains(pos, "right")
	hasLeft := strings.Contains(pos, "left")
	if isHorizontal {
		// If neither over nor under is present (e.g. only `right`/`left`),
		// fall back to kOver — matches Blink's behavior of treating the
		// missing axis as its default.
		if !hasOver && !hasUnder {
			return true
		}
		return hasOver
	}
	if isSidewaysLR {
		// sideways-lr flips: left → kOver. If neither right nor left is
		// present, fall back to kUnder (sideways-lr's default).
		if !hasRight && !hasLeft {
			return false
		}
		return !hasRight
	}
	// vertical-rl, vertical-lr, sideways-rl: right → kOver. If neither
	// right nor left is present (e.g. only `over`/`under`), fall back to
	// kOver — vertical's "auto" default.
	if !hasRight && !hasLeft {
		return true
	}
	return hasRight
}

// GetTextEmphasisMark returns the actual character to use as emphasis mark.
// Returns "" if no emphasis should be drawn.
//
// `isHorizontal` selects the writing-mode-dependent default mark for bare
// `filled`/`open` values. Per CSS Text Decor §3.4.4 and Blink's
// `ComputedStyle::TextEmphasisMarkString()` at Chromium SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f: `filled` (with no shape) is
// "filled circle" (U+25CF) in horizontal writing modes and "filled sesame"
// (U+FE45) in vertical writing modes; `open` mirrors with U+25CB / U+FE46.
// Explicit shape keywords (e.g. `filled dot`, `open triangle`) override the
// writing-mode default.
func (s *Style) GetTextEmphasisMark(isHorizontal bool) string {
	style := s.GetTextEmphasisStyle()
	if style == "none" || style == "" {
		return ""
	}

	// Custom string: "x" or 'x' (quoted string)
	if isQuotedStringValue(style) {
		return CSSStringValue(style)
	}

	// Standard shapes
	filled := true
	if strings.Contains(style, "open") {
		filled = false
	}

	shape := "circle" // default
	if strings.Contains(style, "double-circle") {
		shape = "double-circle"
	} else if strings.Contains(style, "sesame") {
		shape = "sesame"
	} else if strings.Contains(style, "triangle") {
		shape = "triangle"
	} else if strings.Contains(style, "dot") {
		shape = "dot"
	} else if strings.Contains(style, "circle") {
		shape = "circle"
	}
	// If only "filled" or "open" (no shape specified), default to circle for
	// horizontal writing modes and sesame for vertical writing modes.
	if style == "filled" {
		filled = true
		if isHorizontal {
			shape = "circle"
		} else {
			shape = "sesame"
		}
	} else if style == "open" {
		filled = false
		if isHorizontal {
			shape = "circle"
		} else {
			shape = "sesame"
		}
	}

	switch shape {
	case "dot":
		if filled {
			return "\u2022" // •
		}
		return "\u25e6" // ◦
	case "circle":
		if filled {
			return "\u25cf" // ●
		}
		return "\u25cb" // ○
	case "double-circle":
		if filled {
			return "\u25c9" // ◉
		}
		return "\u25ce" // ◎
	case "triangle":
		if filled {
			return "\u25b2" // ▲
		}
		return "\u25b3" // △
	case "sesame":
		if filled {
			return "\ufe45" // ﹅
		}
		return "\ufe46" // ﹆
	default:
		if filled {
			return "\u25cf" // ●
		}
		return "\u25cb" // ○
	}
}

// ScrollbarColorValue holds the thumb and track colors for scrollbar-color.
type ScrollbarColorValue struct {
	Thumb  Color
	Track  Color
	IsAuto bool
}

// GetScrollbarColor returns the scrollbar-color value.
// Returns IsAuto=true for "auto" or when unset.
func (s *Style) GetScrollbarColor() ScrollbarColorValue {
	v, ok := s.Get("scrollbar-color")
	if !ok {
		return ScrollbarColorValue{IsAuto: true}
	}
	v = strings.TrimSpace(v)
	if v == "" || v == "auto" {
		return ScrollbarColorValue{IsAuto: true}
	}
	// auto | <color>{2}: exactly two colors.
	parts := splitComponentValues(v)
	if len(parts) == 2 {
		// Each <color> resolves currentColor against this element's color
		// (StyleBuilderConverter::ConvertScrollbarColor,
		// style_builder_converter.cc:3775 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		thumbColor, thumbOk := s.ResolvedColor(parts[0])
		trackColor, trackOk := s.ResolvedColor(parts[1])
		if thumbOk && trackOk {
			return ScrollbarColorValue{Thumb: thumbColor, Track: trackColor}
		}
	}
	return ScrollbarColorValue{IsAuto: true}
}

// ScrollbarGutter is the computed scrollbar-gutter value as flags. Mirrors
// Blink's ScrollbarGutter (core/style/computed_style_constants.h:521-526 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ScrollbarGutter uint8

const (
	ScrollbarGutterAuto      ScrollbarGutter = 0x0
	ScrollbarGutterStable    ScrollbarGutter = 0x1
	ScrollbarGutterBothEdges ScrollbarGutter = 0x2
)

// ScrollbarGutter returns the computed scrollbar-gutter value, the flags
// StyleBuilderConverter::ConvertScrollbarGutter builds
// (core/css/resolver/style_builder_converter.cc:3792-3809 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; consumeScrollbarGutter). The
// declaration was validated when it was parsed, so only an unset or
// unresolved value is not one of the grammar's; it is the initial auto.
func (s *Style) ScrollbarGutter() ScrollbarGutter {
	v, _ := s.Get("scrollbar-gutter")
	if v == "" {
		return ScrollbarGutterAuto
	}
	gutter, _ := consumeScrollbarGutter(v)
	return gutter
}

// IsScrollbarGutterAuto / IsScrollbarGutterStable /
// IsScrollbarGutterBothEdges mirror the ComputedStyle predicates
// (core/style/computed_style.h:762-770 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsScrollbarGutterAuto() bool {
	return s.ScrollbarGutter() == ScrollbarGutterAuto
}

func (s *Style) IsScrollbarGutterStable() bool {
	return s.ScrollbarGutter()&ScrollbarGutterStable != 0
}

func (s *Style) IsScrollbarGutterBothEdges() bool {
	return s.ScrollbarGutter()&ScrollbarGutterBothEdges != 0
}

// GetScrollbarWidth returns the scrollbar-width keyword (default: "auto").
// Possible values: "auto", "thin", "none".
func (s *Style) GetScrollbarWidth() string {
	v, ok := s.Get("scrollbar-width")
	if !ok {
		return "auto"
	}
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return "auto"
	}
	return v
}

// ----- will-change canonical value model -------------------------------------
//
// The WillChange type mirrors Blink's StyleWillChangeData
// (third_party/blink/renderer/core/style/style_will_change_data.h @ SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
//
// Side-effect predicates (containing-block, stacking-context, transform-related)
// must all flow through this single resolved model; never re-parse the raw
// will-change string at the call site. The Blink comment is load-bearing:
// "The bitset only contains resolved longhand CSSPropertyID(s). No aliases."
//
// louis14 keys CSS by property *name* rather than enum id, so the bitset is
// modeled as map[string]bool. Aliases and shorthand idents are normalized at
// parse time so consumers can query by longhand name only.

// WillChange is the resolved, parsed view of the `will-change` property.
//
// Field correspondence with Blink's StyleWillChangeData:
//
//	Values                   ↔ values                       (raw idents, source order)
//	Longhands                ↔ resolved_longhand_ids        (resolved longhand names only)
//	HasScrollPosition        ↔ has_scroll_position_value
//	HasTransformProperty     ↔ has_transform_property       (narrow: only "transform")
//	HasAnyTransformProperty  ↔ has_any_transform_property   (broad set)
type WillChange struct {
	// Values preserves the raw ident list in source order, lowercased and
	// trimmed. Used for serialization parity with getComputedStyle().
	Values []string
	// Longhands is the set of resolved longhand property names named by
	// `will-change` after alias normalization and shorthand expansion.
	// No aliases. No shorthands. (Mirrors Blink's resolved_longhand_ids
	// CSSBitset comment.) The empty-map case is distinct from a nil
	// *WillChange — nil means `auto` / unset / empty, while an empty map
	// (rare) means only `auto` or `scroll-position` tokens were present.
	Longhands map[string]bool
	// HasScrollPosition is true if `scroll-position` appeared. This is
	// not a real longhand — Blink keeps it as a separate bool.
	HasScrollPosition bool
	// HasTransformProperty is the narrow hint: true iff the literal
	// `transform` longhand was named. Mirrors Blink's
	// HasWillChangeTransformProperty() — see computed_style.h:1287.
	HasTransformProperty bool
	// HasAnyTransformProperty is the broad hint: true iff any of
	// `transform`, `translate`, `scale`, `rotate`, `perspective`,
	// `offset-path`, `transform-style`, `offset-position` was named.
	// This is what HasTransformRelatedProperty() folds in
	// (computed_style.h:2266) and what ComputeIsFixedContainer reads
	// via HasWillChangeAnyTransformProperty() at layout_object.cc:1888.
	HasAnyTransformProperty bool
}

// willChangeBroadTransformSet is the set of resolved longhands that
// contribute to the "any transform property" hint, mirroring Blink's
// has_any_transform_property field. Source: the union enumerated in
// HasPropertyThatCreatesStackingContext's transform-related members
// (computed_style.cc:1319) intersected with the transform-related
// properties tested in HasTransformRelatedProperty (computed_style.h:2266).
var willChangeBroadTransformSet = map[string]bool{
	"transform":       true,
	"translate":       true,
	"scale":           true,
	"rotate":          true,
	"perspective":     true,
	"offset-path":     true,
	"transform-style": true,
	"offset-position": true,
}

// propertyAliases maps a property name to the property it is an alias for
// (alias_for entries, third_party/blink/renderer/core/css/
// css_properties.json5 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// resolved through ResolveCSSPropertyID wherever a property is named: the
// declaration parser, the CSSOM, @supports, getComputedStyle,
// transition-property, will-change and keyframes. Partial: not every Blink
// alias is listed.
var propertyAliases = map[string]string{
	"-webkit-perspective": "perspective",
	"-webkit-transform":   "transform",
	"-webkit-filter":      "filter",
	// Gap legacy names (css_properties.json5:10927-10938).
	"grid-column-gap": "column-gap",
	"grid-row-gap":    "row-gap",
	"grid-gap":        "gap",
	// `-webkit-mask-box-image-source` is the legacy alias for
	// `mask-border-source`; Blink's SC set lists kWebkitMaskBoxImageSource
	// as its OWN longhand, not a `mask-border-source` alias, so we keep it
	// untouched here.
}

// scopeFrameOf is s's styleScopeFrame when it is node's (a frame caches one
// element's activations), nil otherwise; nil-safe.
func (s *Style) scopeFrameOf(node *html.Node) *styleScopeFrame {
	if s == nil || s.scopeFrame == nil || s.scopeFrame.element != node {
		return nil
	}
	return s.scopeFrame
}

// ResolveCSSPropertyID returns name's alias_for target when name is an
// alias (propertyAliases), and name itself otherwise: Blink's
// ResolveCSSPropertyID, which the parser and the CSSOM apply to an
// unresolved property (e.g. core/css/parser/css_parser.cc:197 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ResolveCSSPropertyID(name string) string {
	if target, isAlias := propertyAliases[name]; isAlias {
		return target
	}
	return name
}

// willChangeShorthandExpansion maps shorthand idents to the set of
// longhand idents they expand to FOR THE PURPOSES OF WILL-CHANGE
// SIDE EFFECTS. This is not the full shorthand-to-longhand table — only
// the longhands that influence will-change predicates (the rest are
// inert side-effect-wise and can be dropped from the resolved set).
//
// Blink's general shorthand expander runs in the cascade and would
// expand `mask` to mask-image, mask-mode, mask-position, mask-clip,
// mask-origin, mask-size, mask-composite, and (depending on flags)
// mask-repeat. Of those, only mask-image and -webkit-mask-box-image-source
// appear in HasPropertyThatCreatesStackingContext (computed_style.cc:1319).
// So `mask` expands here to {mask-image, -webkit-mask-box-image-source}.
var willChangeShorthandExpansion = map[string][]string{
	"mask": {"mask-image", "-webkit-mask-box-image-source"},
}

// willChangeStackingContextSet is the canonical set of resolved longhands
// that, when named in `will-change`, cause the element to establish a
// stacking context per CSS Will Change Level 1 §3. Mirrors Blink's
// HasPropertyThatCreatesStackingContext at computed_style.cc:1319 verbatim:
//
//	kOpacity, kTransform, kTransformStyle, kPerspective, kTranslate,
//	kRotate, kScale, kOffsetPath, kOffsetPosition, kMaskImage,
//	kWebkitMaskBoxImageSource, kClipPath, kWebkitBoxReflect, kFilter,
//	kBackdropFilter, kPosition, kMixBlendMode, kIsolation, kContain,
//	kViewTransitionName,
//	kZIndex (only if allows_z_index — gated separately in
//	WillChangeCreatesStackingContext).
var willChangeStackingContextSet = map[string]bool{
	"opacity":                       true,
	"transform":                     true,
	"transform-style":               true,
	"perspective":                   true,
	"translate":                     true,
	"rotate":                        true,
	"scale":                         true,
	"offset-path":                   true,
	"offset-position":               true,
	"mask-image":                    true,
	"-webkit-mask-box-image-source": true,
	"clip-path":                     true,
	"-webkit-box-reflect":           true,
	"filter":                        true,
	"backdrop-filter":               true,
	"position":                      true,
	"mix-blend-mode":                true,
	"isolation":                     true,
	"contain":                       true,
	"view-transition-name":          true,
	// "z-index" is handled by the allowsZIndex gate in the predicate.
}

// GetWillChangeData parses the `will-change` property into the canonical
// resolved value model. Returns nil for `auto`, unset, empty, or for any
// declaration that contains only non-longhand-resolving tokens (none of
// which currently exist in the spec — but be defensive).
//
// This is the single source of truth for will-change side-effect predicates.
// Phases 2-5 route all consumers through it; the legacy GetWillChange()
// []string accessor is left intact for callers that need raw idents.
func (s *Style) GetWillChangeData() *WillChange {
	val, ok := s.Get("will-change")
	if !ok {
		return nil
	}
	val = strings.TrimSpace(val)
	if val == "" || val == "auto" {
		return nil
	}
	parts := strings.Split(val, ",")
	wc := &WillChange{
		Values:    make([]string, 0, len(parts)),
		Longhands: make(map[string]bool, len(parts)),
	}
	for _, p := range parts {
		ident := strings.TrimSpace(strings.ToLower(p))
		if ident == "" || ident == "auto" {
			continue
		}
		wc.Values = append(wc.Values, ident)
		// scroll-position is a special non-longhand keyword.
		if ident == "scroll-position" {
			wc.HasScrollPosition = true
			continue
		}
		ident = ResolveCSSPropertyID(ident)
		// Shorthand expansion: replace the shorthand ident with its
		// SC/CB-relevant longhand set.
		if longs, isShorthand := willChangeShorthandExpansion[ident]; isShorthand {
			for _, lh := range longs {
				wc.Longhands[lh] = true
			}
			continue
		}
		// Otherwise treat as a longhand-or-unknown ident; record it.
		// Unknown idents (e.g. `foo-bar`) are kept in the set so a future
		// property expansion picks them up automatically — they won't
		// match any predicate set, so they are inert.
		wc.Longhands[ident] = true
	}
	// Cache predicate flags at parse time so consumers are O(1).
	wc.HasTransformProperty = wc.Longhands["transform"]
	for lh := range wc.Longhands {
		if willChangeBroadTransformSet[lh] {
			wc.HasAnyTransformProperty = true
			break
		}
	}
	// An entry that named only `auto` / `scroll-position` and nothing
	// else still produces a non-nil *WillChange (Blink does too — the
	// HasWillChangeScrollPosition() accessor depends on it). The nil
	// case is reserved for the auto/unset/empty-value paths above.
	return wc
}

// HasWillChangeProperty mirrors Blink's
// ComputedStyle::HasWillChangeProperty(CSSPropertyID id)
// (computed_style.h:1278). Returns true iff the named *resolved longhand*
// property appears in the will-change ident list.
//
// `name` MUST be a longhand property name. Shorthand or alias inputs
// return false (Blink DCHECKs this; we silently return false).
func (s *Style) HasWillChangeProperty(name string) bool {
	wc := s.GetWillChangeData()
	if wc == nil {
		return false
	}
	return wc.Longhands[name]
}

// HasWillChangeScrollPosition mirrors
// ComputedStyle::HasWillChangeScrollPosition() (computed_style.h:1284).
func (s *Style) HasWillChangeScrollPosition() bool {
	wc := s.GetWillChangeData()
	return wc != nil && wc.HasScrollPosition
}

// HasWillChangeTransformProperty is the narrow hint: only the literal
// `transform` longhand. Mirrors
// ComputedStyle::HasWillChangeTransformProperty() (computed_style.h:1287).
func (s *Style) HasWillChangeTransformProperty() bool {
	wc := s.GetWillChangeData()
	return wc != nil && wc.HasTransformProperty
}

// HasWillChangeAnyTransformProperty is the broad hint covering every
// transform-related longhand (transform, translate, scale, rotate,
// perspective, offset-path, transform-style, offset-position). Mirrors
// ComputedStyle::HasWillChangeAnyTransformProperty()
// (computed_style.h:1290), which folds into HasTransformRelatedProperty()
// at computed_style.h:2266 and is consulted by ComputeIsFixedContainer
// at layout_object.cc:1888.
func (s *Style) HasWillChangeAnyTransformProperty() bool {
	wc := s.GetWillChangeData()
	return wc != nil && wc.HasAnyTransformProperty
}

// WillChangeCreatesStackingContext mirrors Blink's static helper
// HasPropertyThatCreatesStackingContext(WillChange(), allows_z_index)
// at computed_style.cc:1319, called from
// CalculateIsStackingContextWithoutContainment at computed_style.cc:2927.
//
// The `allowsZIndex` parameter gates the kZIndex contribution per Blink:
// only positioned-or-flex/grid items have AllowsZIndex set
// (style_adjuster.cc:1246-1251 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a static-position non-flex/grid box
// with `will-change: z-index` does NOT establish a stacking context.
//
// Returns false for `auto`/unset.
func (s *Style) WillChangeCreatesStackingContext(allowsZIndex bool) bool {
	wc := s.GetWillChangeData()
	if wc == nil {
		return false
	}
	if allowsZIndex && wc.Longhands["z-index"] {
		return true
	}
	for lh := range wc.Longhands {
		if willChangeStackingContextSet[lh] {
			return true
		}
	}
	return false
}

// willChangeFixedContainingBlockSet is the canonical set of resolved
// longhands that, when named in `will-change`, cause the element to
// establish a containing block for FIXED-positioned descendants per CSS
// Will Change Level 1 §2.2. These are the properties that — when applied
// non-initially — would themselves create a CB for fixed descendants
// (transform-family + clip-path + mask-image + contain; the filter and
// backdrop-filter hints are HasNonInitialFilter and
// HasNonInitialBackdropFilter). Mirrors
// Blink's ComputeIsFixedContainer
// (layout_object.cc:1849-1900 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// `position` is intentionally excluded: `will-change: position` mimics
// position: relative, which establishes a CB for abs-pos but NOT fixed
// (ComputeIsAbsoluteContainer, layout_object.cc:1902-1912).
var willChangeFixedContainingBlockSet = map[string]bool{
	"transform":                     true,
	"perspective":                   true,
	"translate":                     true,
	"rotate":                        true,
	"scale":                         true,
	"offset-path":                   true,
	"offset-position":               true,
	"transform-style":               true,
	"clip-path":                     true,
	"mask-image":                    true,
	"-webkit-mask-box-image-source": true,
	"contain":                       true,
	"view-transition-name":          true,
}

// WillChangeEstablishesFixedContainingBlock reports whether the element's
// `will-change` value, other than a filter or backdrop-filter hint, makes
// it a containing block for fixed-position (and so all positioned)
// descendants per CSS Will Change Level 1 §2.2. The two filter hints are
// HasNonInitialFilter and HasNonInitialBackdropFilter, which the caller
// tests apart because the document element is excepted from them.
//
// Returns false for `auto`/unset.
func (s *Style) WillChangeEstablishesFixedContainingBlock() bool {
	wc := s.GetWillChangeData()
	if wc == nil {
		return false
	}
	for lh := range wc.Longhands {
		if willChangeFixedContainingBlockSet[lh] {
			return true
		}
	}
	return false
}

// willChangeInlineApplicableSet is the subset of CB-establishing properties
// whose effect actually applies to a non-replaced inline box. Inlines are
// not "transformable elements" per CSS Transforms §3, so the transform
// family (transform, perspective, translate, rotate, scale, offset-path,
// offset-position, transform-style) never establishes a CB on an inline
// even via will-change — see WPT will-change-transform-inline.html.
// `contain` does not apply to inlines either. `view-transition-name` and
// `position` likewise don't make an inline a CB on their own.
//
// Filter, backdrop-filter, clip-path, and mask-image DO apply to inlines.
var willChangeInlineApplicableSet = map[string]bool{
	"filter":                        true,
	"backdrop-filter":               true,
	"clip-path":                     true,
	"mask-image":                    true,
	"-webkit-mask-box-image-source": true,
}

// WillChangeEstablishesInlineContainingBlock reports whether `will-change`
// makes a non-replaced inline a containing block: it names a property of
// willChangeInlineApplicableSet, which, unlike the fixed set, holds the
// filter hints. The transform-family/contain exclusion mirrors WPT's
// will-change-transform-inline.html assertion that
// `will-change: transform` on a `<span>` does NOT create a CB.
func (s *Style) WillChangeEstablishesInlineContainingBlock() bool {
	wc := s.GetWillChangeData()
	if wc == nil {
		return false
	}
	for lh := range wc.Longhands {
		if willChangeInlineApplicableSet[lh] {
			return true
		}
	}
	return false
}

// SplitTopLevelCommas splits s at its top-level commas (indexTopLevel:
// outside every block, string and escape), each part trimmed of CSS
// whitespace, an escaped trailing space kept (trimCSSSpace): a
// comma-separated CSS list value (background layers, shadows, transitions,
// font-family, @font-face src, function arguments) and the selector-list
// splitter (e.g. rules, :is()/:where()/:not()/:has() arguments, @scope
// bounds, :nth-child(of S)). Its escape and block-stack handling is therefore
// load-bearing for selectors too: CSSSelectorParser::
// ConsumeComplexSelectorList splits only at commas left at the top level of
// the token stream (core/css/parser/css_selector_parser.cc:311-359 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func SplitTopLevelCommas(s string) []string {
	var parts []string
	for {
		i := indexTopLevel(s, ',')
		if i < 0 {
			return append(parts, trimCSSSpace(s))
		}
		parts = append(parts, trimCSSSpace(s[:i]))
		s = s[i+1:]
	}
}

// splitTopLevelFields splits s on whitespace runs that are not nested inside
// parentheses or quotes (so "steps(2, end)" stays one token).
func splitTopLevelFields(s string) []string {
	var fields []string
	depth := 0
	start := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		isSpace := isCSSWhitespace(c)
		switch {
		case c == '"' || c == '\'':
			if start < 0 {
				start = i
			}
			i, _ = stringTokenEnd(s, i)
			continue
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 && isSpace {
			if start >= 0 {
				fields = append(fields, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		fields = append(fields, s[start:])
	}
	return fields
}

// isAnimationTimingFunctionToken reports whether a token in the `animation`
// shorthand is an <easing-function>.
func isAnimationTimingFunctionToken(tok string) bool {
	t := strings.ToLower(tok)
	switch t {
	case "linear", "ease", "ease-in", "ease-out", "ease-in-out",
		"step-start", "step-end":
		return true
	}
	return strings.HasPrefix(t, "steps(") || strings.HasPrefix(t, "cubic-bezier(") ||
		strings.HasPrefix(t, "linear(")
}

// isAnimationDirectionToken reports whether a token is an <animation-direction>.
func isAnimationDirectionToken(tok string) bool {
	switch strings.ToLower(tok) {
	case "normal", "reverse", "alternate", "alternate-reverse":
		return true
	}
	return false
}

// isAnimationFillModeToken reports whether a token is an <animation-fill-mode>.
func isAnimationFillModeToken(tok string) bool {
	switch strings.ToLower(tok) {
	case "none", "forwards", "backwards", "both":
		return true
	}
	return false
}

// isAnimationPlayStateToken reports whether a token is an <animation-play-state>.
func isAnimationPlayStateToken(tok string) bool {
	switch strings.ToLower(tok) {
	case "running", "paused":
		return true
	}
	return false
}

// isTimeToken reports whether a token is a CSS <time> value.
func isTimeToken(tok string) bool {
	t := strings.ToLower(tok)
	if strings.HasSuffix(t, "ms") {
		_, err := strconv.ParseFloat(t[:len(t)-2], 64)
		return err == nil
	}
	if strings.HasSuffix(t, "s") {
		_, err := strconv.ParseFloat(t[:len(t)-1], 64)
		return err == nil
	}
	return false
}

// expandAnimationShorthand decomposes the `animation` shorthand into its 8
// longhands per CSS Animations §4 (the <single-animation># grammar). Each
// comma-separated <single-animation> contributes one entry to each longhand
// list; omitted components reset to their initial value. The first <time> in a
// <single-animation> is the duration, the second is the delay.
func expandAnimationShorthand(style *Style, value string) {
	items := SplitTopLevelCommas(value)
	var names, durations, timingFns, delays, iterCounts, directions, fillModes, playStates []string
	for _, item := range items {
		item = strings.TrimSpace(item)
		// Per-animation initial values (CSS Animations §4 / §3.x).
		name := "none"
		duration := "0s"
		timingFn := "ease"
		delay := "0s"
		iterCount := "1"
		direction := "normal"
		fillMode := "none"
		playState := "running"

		sawDuration := false
		sawTiming := false
		sawIterCount := false
		sawDirection := false
		sawFillMode := false
		sawPlayState := false
		sawName := false

		for _, tok := range splitTopLevelFields(item) {
			switch {
			case isTimeToken(tok):
				if !sawDuration {
					duration = tok
					sawDuration = true
				} else {
					delay = tok
				}
			case isAnimationTimingFunctionToken(tok):
				if !sawTiming {
					timingFn = tok
					sawTiming = true
				}
			case isAnimationDirectionToken(tok) && !sawDirection:
				// "normal" is also a fill-mode-adjacent keyword but direction
				// owns it; fill-mode "none" is distinct. Order: direction first.
				direction = tok
				sawDirection = true
			case isAnimationFillModeToken(tok) && !sawFillMode &&
				!(strings.EqualFold(tok, "none") && !sawName):
				// "none" is ambiguous: it is both a fill-mode and the
				// keyframes-name "none". Treat a lone "none" as the name (the
				// common case: `animation: anim` vs `animation: none`); only a
				// "none" appearing after the name is the fill-mode.
				fillMode = tok
				sawFillMode = true
			case isAnimationPlayStateToken(tok) && !sawPlayState:
				playState = tok
				sawPlayState = true
			case isNumberToken(tok) && !sawIterCount:
				iterCount = tok
				sawIterCount = true
			case strings.EqualFold(tok, "infinite") && !sawIterCount:
				iterCount = "infinite"
				sawIterCount = true
			default:
				// <keyframes-name> (or "none" meaning no animation).
				if !sawName {
					name = tok
					sawName = true
				}
			}
		}
		names = append(names, name)
		durations = append(durations, duration)
		timingFns = append(timingFns, timingFn)
		delays = append(delays, delay)
		iterCounts = append(iterCounts, iterCount)
		directions = append(directions, direction)
		fillModes = append(fillModes, fillMode)
		playStates = append(playStates, playState)
	}
	style.Set("animation-name", strings.Join(names, ", "))
	style.Set("animation-duration", strings.Join(durations, ", "))
	style.Set("animation-timing-function", strings.Join(timingFns, ", "))
	style.Set("animation-delay", strings.Join(delays, ", "))
	style.Set("animation-iteration-count", strings.Join(iterCounts, ", "))
	style.Set("animation-direction", strings.Join(directions, ", "))
	style.Set("animation-fill-mode", strings.Join(fillModes, ", "))
	style.Set("animation-play-state", strings.Join(playStates, ", "))
}

// isNumberToken reports whether tok is a plain number (no unit).
func isNumberToken(tok string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(tok), 64)
	return err == nil
}

// =============================================================================
// CSS Text Decoration 3 — AppliedTextDecoration model
//
// Mirrors Blink's `core/style/applied_text_decoration.{h,cc}` at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. The class fields lines_/style_/
// color_/thickness_/underline_offset_ (h:43-47) are reproduced here as
// AppliedTextDecoration.Lines/Style/Color (+HasColor)/Thickness/UnderlineOffset.
// The vector typedef `AppliedTextDecorationVector` (h:50) maps to []AppliedTextDecoration.
//
// Per CSS Text Decor 3 §2 (https://www.w3.org/TR/css-text-decor-3/#line-decoration)
// text-decoration is NOT inherited; instead, each box that establishes a text
// decoration appends a new entry to the parent's accumulated vector. A child
// cannot remove an ancestor's entry — `text-decoration-line: none` simply
// contributes nothing.
// =============================================================================

// TextDecorationLine is a bitfield of the lines that an AppliedTextDecoration
// contributes. Mirrors Blink's `TextDecorationLine` enum (kTextDecorationLineBits
// in applied_text_decoration.h:43).
type TextDecorationLine uint8

const (
	TextDecorationLineNone        TextDecorationLine = 0
	TextDecorationLineUnderline   TextDecorationLine = 1 << 0
	TextDecorationLineOverline    TextDecorationLine = 1 << 1
	TextDecorationLineLineThrough TextDecorationLine = 1 << 2
	// "blink" is a valid keyword in the syntax that has no visual effect; not
	// represented in the bitfield because Blink produces no glyphs for it
	// (computed value: keyword retained for serialization only; ignored here).
)

// Has reports whether the bitfield contains the given line bit.
func (l TextDecorationLine) Has(bit TextDecorationLine) bool { return l&bit != 0 }

// IsNone reports whether no lines are set.
func (l TextDecorationLine) IsNone() bool { return l == TextDecorationLineNone }

// TextUnderlinePosition enumerates the value-type of a text-underline-position.
// Mirrors Blink's `ETextUnderlinePosition` enum consumed by
// TextDecorationOffset::ComputeUnderlineOffset (text_decoration_offset.cc
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
type TextUnderlinePosition uint8

const (
	TextUnderlinePositionAuto     TextUnderlinePosition = 0 // auto (default), from-font (not yet plumbed)
	TextUnderlinePositionFromFont TextUnderlinePosition = 1 // from-font (falls back to auto until FontMetrics plumbed)
	TextUnderlinePositionUnder    TextUnderlinePosition = 2 // under = block-end
)

// TextDecorationThicknessKind enumerates the value-type of a
// text-decoration-thickness. Mirrors the auto / from-font / <length-percentage>
// branches in Blink's `TextDecorationThickness` value type.
type TextDecorationThicknessKind uint8

const (
	TextDecorationThicknessAuto     TextDecorationThicknessKind = 0
	TextDecorationThicknessFromFont TextDecorationThicknessKind = 1
	TextDecorationThicknessLength   TextDecorationThicknessKind = 2
)

// TextDecorationThickness is the resolved thickness for one AppliedTextDecoration.
// Kind=Length carries Value in absolute pixels: percentages are resolved at
// cascade time against the computed (pre-`font-size-adjust`) font-size — see
// GetTextDecorationThicknessResolved. ValueIsPercent is deprecated post-C55
// and always false on values returned by this package; the field is retained
// to avoid an exported-symbol structural change (CLAUDE.md §4).
// Mirrors Blink's `TextDecorationThickness` value type (lines_/style_ siblings
// in applied_text_decoration.h:46 @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
type TextDecorationThickness struct {
	Kind           TextDecorationThicknessKind
	Value          float64
	ValueIsPercent bool // deprecated; always false post-C55 (percent resolved at cascade)
}

// TextDecorationInset is the resolved text-decoration-inset value for an
// AppliedTextDecoration. InlineStart and InlineEnd trim the inline-start and
// inline-end edges of the decoration rect (positive = shrink the line;
// negative = extend it beyond the text run). Mirrors the CSS Text Decor L4
// `text-decoration-inset` longhand (Mozilla-authored WPT tests; Blink at the
// pinned SHA has not shipped this property — semantics from the spec draft
// and WPT reference files).
type TextDecorationInset struct {
	InlineStart float64 // pixels; 0 = no inset on the start side
	InlineEnd   float64 // pixels; 0 = no inset on the end side
}

// AppliedTextDecoration is one decoration entry on the accumulated vector that
// each element carries (see Style.AppliedTextDecorations). Mirrors Blink's
// class of the same name at applied_text_decoration.h:18-48 (SHA pinned above).
//
// Fields in 1:1 correspondence with Blink:
//
//	Lines           ↔ lines_ (bitfield)         applied_text_decoration.h:43
//	Style           ↔ style_ ("solid"/"double"/"dotted"/"dashed"/"wavy")  :44
//	Color           ↔ color_                    applied_text_decoration.h:45
//	Thickness       ↔ thickness_                applied_text_decoration.h:46
//	UnderlineOffset ↔ underline_offset_         applied_text_decoration.h:47
//
// Inset has no Blink counterpart (L4 not-yet-shipped); we carry it as a
// louis14-native field. HasColor=false means "currentcolor" — the resolver
// freezes the resolved color at append-time so a descendant cannot change it.
type AppliedTextDecoration struct {
	Lines             TextDecorationLine
	Style             string // solid | double | dotted | dashed | wavy
	Color             Color  // valid only when HasColor
	HasColor          bool   // false = currentcolor at the originating element
	Thickness         TextDecorationThickness
	UnderlineOffset   float64               // resolved pixels (0 = auto/initial)
	UnderlinePosition TextUnderlinePosition // SourceStyle's; in a highlight layer's entry, the layer's own
	Inset             TextDecorationInset
	// SourceStyle is the style the painters read the decorating box's
	// direction and font from: Blink's DecoratingBox::Style
	// (core/paint/decorating_box.h:56 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The cascade sets it to the
	// style of the element that contributed the entry, and layout to that of
	// the decorating box on the line where that is another one
	// (computeDecoratingBoxMetadataPerLine). A highlight layer's entry, built
	// at paint time (render.highlightPartDecorations), carries the text
	// fragment's style instead.
	SourceStyle *Style

	// Decorating-box fragment-continuity metadata (LOU-149 Phase 4). Mirrors
	// Blink's `InlinePaintContext::DecoratingBoxList` + `OffsetFromDecoratingBox`
	// (core/paint/inline_paint_context.h:20-26, text_decoration_info.cc:583-596
	// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). louis14 stores the
	// resolved per-fragment extent directly here because we don't carry a
	// paint-time context object. HasDecoratingBox=false → painter falls back
	// to fragment-local geometry (LOU-142 behavior).
	//
	// DecoratingBoxOffsetX and DecoratingBoxWidth are coordinate-system-
	// independent: the offset is expressed RELATIVE TO this text fragment's
	// own start. The painter resolves the absolute logical-start as
	// (box.X + DecoratingBoxOffsetX). This avoids the layout/paint axis
	// translation that line-box-local coords would otherwise need.
	HasDecoratingBox     bool    // false → DecoratingBoxOffsetX/Width unset; painter uses fragment-local extent
	DecoratingBoxOffsetX float64 // signed offset from this fragment's start (box.X) to the decorating box's logical-start edge; ≤ 0 (decoration starts at or before this fragment)
	DecoratingBoxWidth   float64 // total inline-content width across all fragments of this decorating box on this row
	IsFirstFragment      bool    // the visually first fragment on the first line of the decorating box; every one with IsClone
	IsLastFragment       bool    // the visually last fragment on the last line of the decorating box; every one with IsClone
	JoinedAtLeft         bool    // the decorating box's fragment physically left of this one on the line ends where this one starts
	JoinedAtRight        bool    // the decorating box's fragment physically right of this one on the line starts where this one ends

	// OffsetFromDecoratingBox is how far, toward the block-end, the
	// decorating box's baseline sits from this fragment's own: Blink's
	// ResolvedDecoration::offset_from_decorating_box
	// (core/paint/text_decoration_info.cc:246-249, :325-335 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Set with or without
	// HasDecoratingBox; 0 in a vertical writing mode (:201-208).
	OffsetFromDecoratingBox float64

	// DecoratingBoxScale is what text-fit scales the decorating box's font
	// by, for a horizontal text it scales: Blink's UsedFont::ScalingFactor of
	// the DecoratingBox (FragmentItem::GetUsedFont, core/layout/inline/
	// fragment_item.cc:821-840 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// 0 is the scale of the text itself.
	DecoratingBoxScale float64

	// declaringStyle is the style whose text-decoration-thickness and
	// text-underline-offset Thickness and UnderlineOffset are, which
	// SourceStyle need not be.
	declaringStyle *Style

	// IsClone caches whether the originating decoration-establishing element
	// resolved `box-decoration-break: clone`. With clone, every fragment is
	// its own logical edge for inset trimming — text-decoration-inset
	// applies at BOTH ends of every fragment, not just the outer
	// decorating-box edges. Set at cascade time
	// (OwnTextDecorationContribution) and consulted by the layout-
	// side multi-fragment stamper to keep IsFirstFragment / IsLastFragment
	// both true on every fragment of a clone decoration. Mirrors
	// Blink's BoxDecorationData::SidesToInclude returning "all sides" on
	// every fragment when box-decoration-break: clone is resolved.
	IsClone bool
}

// AtTextFitScale is td with the percentages of its thickness and its underline
// offset taken of a used font whose computed size is fontScale times that of
// SourceStyle and that is painted at paintScale times that.
func (td AppliedTextDecoration) AtTextFitScale(fontScale, paintScale float64) AppliedTextDecoration {
	if s := td.declaringStyle; s != nil && td.SourceStyle != nil {
		fontSize := td.SourceStyle.GetFontSize() * fontScale
		td.Thickness = s.textDecorationThicknessAt(fontSize * paintScale)
		td.UnderlineOffset = s.textUnderlineOffsetAt(fontSize, paintScale)
	}
	return td
}

// GetAppliedTextDecorations returns the accumulated decoration vector for this
// element (Phase 1: populated by ResolveAppliedTextDecorations during cascade).
// Returns nil if there are no active decorations for this element.
func (s *Style) GetAppliedTextDecorations() []AppliedTextDecoration {
	return s.AppliedTextDecorations
}

// ParseTextDecorationLine parses the `text-decoration-line` value (a
// space-separated list of underline/overline/line-through/blink/none). Returns
// the bitfield. Invalid combinations (e.g. duplicate blink, unknown token) map
// to None per CSS Text Decor §2.1. The "blink" keyword is accepted as valid
// syntax but contributes no bit (it never paints).
func ParseTextDecorationLine(value string) TextDecorationLine {
	v := strings.TrimSpace(strings.ToLower(value))
	if v == "" || v == "none" {
		return TextDecorationLineNone
	}
	var result TextDecorationLine
	seen := map[string]bool{}
	for _, tok := range strings.Fields(v) {
		if seen[tok] {
			// Duplicate keyword → entire value invalid.
			return TextDecorationLineNone
		}
		seen[tok] = true
		switch tok {
		case "underline":
			result |= TextDecorationLineUnderline
		case "overline":
			result |= TextDecorationLineOverline
		case "line-through":
			result |= TextDecorationLineLineThrough
		case "blink":
			// Valid but contributes no bit.
		case "none":
			// "none" combined with any other token is invalid per spec.
			return TextDecorationLineNone
		default:
			return TextDecorationLineNone
		}
	}
	return result
}

// SerializeTextDecorationLine renders a TextDecorationLine bitfield back to
// canonical CSS text. Used so the parsed longhand can round-trip through the
// Style.Properties map (which is `map[string]string`).
func SerializeTextDecorationLine(l TextDecorationLine) string {
	if l == TextDecorationLineNone {
		return "none"
	}
	parts := make([]string, 0, 3)
	if l.Has(TextDecorationLineUnderline) {
		parts = append(parts, "underline")
	}
	if l.Has(TextDecorationLineOverline) {
		parts = append(parts, "overline")
	}
	if l.Has(TextDecorationLineLineThrough) {
		parts = append(parts, "line-through")
	}
	return strings.Join(parts, " ")
}

// GetTextDecorationLine returns the parsed text-decoration-line longhand for
// this element (default: none).
func (s *Style) GetTextDecorationLine() TextDecorationLine {
	if val, ok := s.Get("text-decoration-line"); ok {
		return ParseTextDecorationLine(val)
	}
	return TextDecorationLineNone
}

// GetTextDecorationThicknessResolved returns the parsed thickness longhand as
// a TextDecorationThickness value. Mirrors Blink's `TextDecorationThickness`
// value computation. Unlike the legacy GetTextDecorationThickness which always
// returns float64, this preserves the auto/from-font keywords and percentage
// units that Phase 2 (TextDecorationInfo) needs.
func (s *Style) GetTextDecorationThicknessResolved() TextDecorationThickness {
	return s.textDecorationThicknessAt(s.GetFontSize())
}

// textDecorationThicknessAt is GetTextDecorationThicknessResolved with the
// percentages, in a calc() too, of usedSize, the size text-fit paints the used
// font at.
func (s *Style) textDecorationThicknessAt(usedSize float64) TextDecorationThickness {
	val, ok := s.Get("text-decoration-thickness")
	if !ok {
		return TextDecorationThickness{Kind: TextDecorationThicknessAuto}
	}
	v := strings.TrimSpace(strings.ToLower(val))
	switch v {
	case "", "auto":
		return TextDecorationThickness{Kind: TextDecorationThicknessAuto}
	case "from-font":
		return TextDecorationThickness{Kind: TextDecorationThicknessFromFont}
	}
	// Length, percent, or calc() — all resolve to absolute pixels here against
	// the element's *computed* (pre-`font-size-adjust`) font-size. Mirrors
	// Blink's `text_decoration_info.cc::ComputeDecorationThickness` @ SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f: it calls
	// `FloatValueForLength(thickness_length, used_font.UsedSize())` where
	// `UsedSize() = ComputedSize() * text_fit_scaling_factor_` and
	// `ComputedSize()` is the specified size adjusted for minimum-font-size
	// and zoom only — NOT for `font-size-adjust`. Storing percent unresolved
	// and resolving against `GetUsedFontSize()` at paint time (the post-adjust
	// size) drifts under CSS Fonts 5 §1.7.3 (test:
	// text-decoration-thickness-percent-001 with `font-size-adjust: 0.25/1.25`).
	if l, ok := s.resolveLengthOrPercent("text-decoration-thickness", usedSize, false); ok {
		return TextDecorationThickness{
			Kind:  TextDecorationThicknessLength,
			Value: l,
		}
	}
	return TextDecorationThickness{Kind: TextDecorationThicknessAuto}
}

// GetTextDecorationInset returns the resolved text-decoration-inset value
// for this element. Per CSS Text Decor L4 §"text-decoration-skip-inset-property"
// the value is `auto` or one or two `<length-percentage>`s — one value applies
// to both inline edges, two values are inline-start and inline-end. Percent
// and calc() resolve against the element's font-size. Negative values extend
// the decoration beyond the text run.
func (s *Style) GetTextDecorationInset() TextDecorationInset {
	val, ok := s.Get("text-decoration-inset")
	if !ok {
		return TextDecorationInset{}
	}
	// splitShorthandParts is paren-aware; strings.Fields would mis-split a
	// value like `calc(1em + 2px) 0` into four tokens.
	parts := splitShorthandParts(val)
	if len(parts) == 1 && strings.EqualFold(parts[0], "auto") {
		return TextDecorationInset{}
	}
	ctx := s.cssToLengthConversionData()
	fontSize := ctx.fontSize
	// parseInset resolves one <length-percentage> component. Bare % and
	// math functions whose % terms also resolve against font-size (per CSS Text
	// Decor L4 §text-decoration-skip-inset-property); all other units route
	// through parseLengthFullWithCh so ch/ex/cap etc. use measured font metrics.
	parseInset := func(raw string) (float64, bool) {
		v := strings.TrimSpace(raw)
		if strings.HasSuffix(v, "%") {
			if pct, ok := ParsePercentage(v); ok {
				return pct / 100.0 * fontSize, true
			}
			return 0, false
		}
		if IsMathFunction(v) {
			pctCtx := ctx
			pctCtx.percentBase = fontSize
			pctCtx.percentResolvesToZero = fontSize == 0 // calc(N%) → 0 when font-size:0
			return EvalMathFunction(v, pctCtx)
		}
		return parseLengthFullWithCh(v, ctx)
	}
	switch len(parts) {
	case 1:
		if px, ok := parseInset(parts[0]); ok {
			return TextDecorationInset{InlineStart: px, InlineEnd: px}
		}
	case 2:
		start, ok1 := parseInset(parts[0])
		end, ok2 := parseInset(parts[1])
		if ok1 && ok2 {
			return TextDecorationInset{InlineStart: start, InlineEnd: end}
		}
	}
	return TextDecorationInset{}
}

// TextDecorationSkipSpaces is the resolved text-decoration-skip-spaces value
// for an element. SkipStart/SkipEnd indicate whether decoration painting
// should skip leading/trailing whitespace at the start/end of the line.
// Mirrors CSS Text Decor L4 §"text-decoration-skip-spaces-property".
// Blink at the pinned SHA still implements the L3 behavior (always skip at
// line edges); louis14 follows the same default so existing browser tests
// match.
type TextDecorationSkipSpaces struct {
	SkipStart bool
	SkipEnd   bool
}

// GetTextDecorationSkipSpaces returns the resolved text-decoration-skip-spaces
// value for this element. Per CSS Text Decor L4 the syntax is
// `none | all | <[ start || end || space-all ]>`. Initial per CSS Text Decor 4
// is "auto"; Chrome interprets "auto" as no-skip (the UA may skip but is not
// required to), so the unset and explicit-auto cases both return no-skip.
func (s *Style) GetTextDecorationSkipSpaces() TextDecorationSkipSpaces {
	val, ok := s.Get("text-decoration-skip-spaces")
	if !ok {
		// CSS Text Decor 4 §text-decoration-skip-spaces initial value is
		// "auto". Chrome interprets "auto" as no-skip (the UA may skip but
		// is not required to). WPT text-decoration-skip-spaces-* tests
		// explicitly set "start end" rather than relying on the default,
		// per the stylesheet comment: "Theoretically not needed, as that's
		// the default behavior per L3" — which reveals L3 vs L4 divergence.
		// Defaulting to no-skip (empty struct) matches Chrome and lets
		// text-decoration-inset references that use &nbsp; to extend
		// underlines work correctly (if skip-end were true, the NBSP chars
		// would be trimmed, making the reference underlines shorter than
		// the test underlines).
		return TextDecorationSkipSpaces{}
	}
	v := strings.TrimSpace(strings.ToLower(val))
	switch v {
	case "", "auto":
		// "auto" is the initial value; match the unset default (no-skip).
		return TextDecorationSkipSpaces{}
	case "none":
		return TextDecorationSkipSpaces{}
	case "all":
		return TextDecorationSkipSpaces{SkipStart: true, SkipEnd: true}
	}
	var out TextDecorationSkipSpaces
	for _, tok := range strings.Fields(v) {
		switch tok {
		case "start":
			out.SkipStart = true
		case "end":
			out.SkipEnd = true
		}
	}
	return out
}

// TextDecorationSkipInk represents the resolved text-decoration-skip-ink value.
// CSS Text Decor 4 §1.1.5 defines two values:
//   - auto (default): the decoration line skips over the glyph extents of
//     under/overlines (not line-through).
//   - none: the decoration line paints straight through, ignoring glyphs.
//
// Mirrors Blink's `ETextDecorationSkipInk` enum at
// `third_party/blink/renderer/core/style/computed_style_constants.h`
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type TextDecorationSkipInk int

const (
	// TextDecorationSkipInkAuto is the default — skip over glyph extents.
	TextDecorationSkipInkAuto TextDecorationSkipInk = iota
	// TextDecorationSkipInkNone disables the skip; decoration paints through glyphs.
	TextDecorationSkipInkNone
)

// GetTextDecorationSkipInk returns the resolved text-decoration-skip-ink value.
// Per CSS Text Decor 4 §1.1.5 the initial value is `auto`.
func (s *Style) GetTextDecorationSkipInk() TextDecorationSkipInk {
	val, ok := s.Get("text-decoration-skip-ink")
	if !ok {
		return TextDecorationSkipInkAuto
	}
	switch strings.TrimSpace(strings.ToLower(val)) {
	case "none":
		return TextDecorationSkipInkNone
	case "auto", "":
		return TextDecorationSkipInkAuto
	}
	return TextDecorationSkipInkAuto
}

// GetTextCombineUpright returns true iff text-combine-upright is set to "all".
// Per CSS Writing Modes 3 §9, the initial value is `none`.
// Mirrors Blink's ComputedStyle::TextCombineUpright() at
// core/style/computed_style_base.h @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (s *Style) GetTextCombineUpright() bool {
	val, ok := s.Get("text-combine-upright")
	if !ok {
		return false
	}
	return strings.TrimSpace(strings.ToLower(val)) == "all"
}

// OwnTextDecorationContribution returns the element's own contribution
// to its AppliedTextDecorations vector — i.e. the `AppliedTextDecoration` that
// would be *appended* to the parent's resolved vector, if any. Returns false
// if `text-decoration-line` is none/empty (the element contributes nothing).
//
// Mirrors Blink's style-builder behavior described in the Phase 1 vetting log:
// "When a box that 'establishes' a text decoration is encountered, the style
// builder appends a new AppliedTextDecoration to the inherited vector."
func (s *Style) OwnTextDecorationContribution() (AppliedTextDecoration, bool) {
	line := s.GetTextDecorationLine()
	if line.IsNone() {
		return AppliedTextDecoration{}, false
	}
	td := AppliedTextDecoration{
		Lines:             line,
		Style:             s.GetTextDecorationStyle(),
		Thickness:         s.GetTextDecorationThicknessResolved(),
		UnderlineOffset:   s.GetTextUnderlineOffset(),
		UnderlinePosition: s.GetTextUnderlinePosition(),
		Inset:             s.GetTextDecorationInset(),
		// Cascade-time defaults assume a single, unfragmented inline. Layout
		// (LOU-149 Item 2) overwrites these per fragment when it knows better.
		IsFirstFragment: true,
		IsLastFragment:  true,
		IsClone:         s.GetBoxDecorationBreak() == BoxDecorationBreakClone,
		SourceStyle:     s,
		declaringStyle:  s,
	}
	if c, ok := s.GetTextDecorationColor(); ok {
		td.Color = c
		td.HasColor = true
	} else {
		// `text-decoration-color: currentcolor` (the initial value) resolves
		// to THIS element's text fill color, which is its `color` unless
		// -webkit-text-fill-color says otherwise, at the moment the
		// contribution is recorded (ComputedStyle::
		// DecorationColorIncludingFallback, core/style/computed_style.cc:
		// 2465-2484 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; louis14 has
		// no -webkit-text-stroke, whose color Blink prefers when the stroke
		// has a width). Mirrors Blink's StyleBuilder, which freezes the
		// resolved color onto the AppliedTextDecoration entry at append-time
		// so a descendant cannot retroactively change the ancestor's stroke
		// color.
		td.Color = s.GetTextFillColor()
		td.HasColor = true
	}
	return td, true
}

// ResolveAppliedTextDecorations populates s.AppliedTextDecorations by appending
// this element's own contribution (if any) to the parent's resolved vector.
// Mirrors Blink's `StyleBuilder` path where a box that establishes a text
// decoration appends to the inherited vector
// (applied_text_decoration.h:18-50, SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
//
// The `node` argument is the DOM element this style belongs to (may be nil for
// pseudo-elements / synthetic root). It is consulted only to classify
// replaced elements via html.IsReplacedElement (the replaced-tag list plus
// the <img> layout disposition).
//
// CSS Text Decor 4 §1.3 propagation boundaries (the "Phase 4 wiring" the
// original Phase 1 comment promised):
//
//   - Atomic inline-level boxes (CSS Display 3 §2.2: inline-block,
//     inline-flex, inline-grid, inline-table, inline list-item, AND every
//     replaced element regardless of computed display) form a new
//     formatting context that an ancestor's propagating decoration does
//     NOT cross into. Inherited vector is reset to empty before the
//     element's own contribution is appended.
//
//   - Out-of-flow descendants (float, position:absolute/fixed) leave the
//     in-flow box tree; the ancestor decoration doesn't follow them.
//     Inherited vector is reset to empty.
//
//   - display:contents elements generate NO box (the element disappears
//     from the box tree). Per spec they neither inherit propagating
//     decorations as a normal style nor contribute one to descendants —
//     the decoration on a `display:contents` element is a no-op for
//     line-decoration painting. We keep the parent's vector intact (so
//     descendants' inheritance via their own ResolveAppliedTextDecorations
//     call sees the grandparent's accumulation) and skip own contribution.
//
// Note: nested block-level descendants (e.g. a block inside an underlined
// block) DO continue to accumulate; that case has no boundary because the
// inner block is still in-flow and not atomic — verified by
// text-decoration-propagation-04 (a passing test that exercises three
// levels of block nesting with overlapping decorations).
func (s *Style) ResolveAppliedTextDecorations(parent *Style, node *html.Node) {
	var inherited []AppliedTextDecoration
	if parent != nil {
		inherited = parent.AppliedTextDecorations
	}

	// display:contents: keep inherited as-is, skip own contribution.
	// The element has no box, so it neither establishes a propagating
	// decoration nor breaks an ancestor's propagation.
	if s.GetDisplay() == DisplayContents {
		if len(inherited) == 0 {
			s.AppliedTextDecorations = nil
		} else {
			s.AppliedTextDecorations = append([]AppliedTextDecoration(nil), inherited...)
		}
		return
	}

	// Propagation boundaries: an atomic inline, replaced, or out-of-flow
	// descendant gets a fresh empty inherited vector. Its own contribution
	// (if any) still applies — atomic inlines can themselves establish a
	// decoration that propagates inside their own formatting context.
	if isPropagationBoundary(s, node) {
		inherited = nil
	}

	own, hasOwn := s.OwnTextDecorationContribution()
	if !hasOwn {
		// Element contributes nothing — vector is exactly the (post-reset) parent's.
		if len(inherited) == 0 {
			s.AppliedTextDecorations = nil
		} else {
			s.AppliedTextDecorations = append([]AppliedTextDecoration(nil), inherited...)
		}
		return
	}
	combined := make([]AppliedTextDecoration, 0, len(inherited)+1)
	combined = append(combined, inherited...)
	combined = append(combined, own)
	s.AppliedTextDecorations = combined
}

// isPropagationBoundary reports whether the element with style s and DOM
// node node forms a boundary that an ancestor's text-decoration does not
// cross (CSS Text Decor 4 §1.3). The boundary set is:
//
//   - atomic inline-level boxes (style.IsAtomicInlineDisplay)
//   - replaced elements (html.IsReplacedElement) — atomic inline-level
//     per CSS Display 3 §2.2 even when their computed display says inline.
//     An <img> showing fallback content is not replaced: in Blink it keeps
//     computed display inline, so StopPropagateTextDecorations
//     (style_adjuster.cc:384-390 @ d4ecdfed88f962439247c2ad36b8fe47805b1520)
//     lets an ancestor's decoration reach its alt text. Its display is
//     remapped to inline-block only after this runs (AdjustHostStyle).
//   - out-of-flow boxes (float != none, position: absolute|fixed)
//   - ruby-text boxes (`builder.Display() == EDisplay::kRubyText`): a ruby
//     annotation is not decorated by the line its base is on.
//
// Mirrors blink::StopPropagateTextDecorations (third_party/blink/renderer/
// core/css/resolver/style_adjuster.cc:384-390 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which AdjustComputedStyle
// consults to clear the base text decoration data (:1278-1284). Its media
// UA shadow boundary case has no louis14 counterpart.
//
// display:contents is handled separately by ResolveAppliedTextDecorations
// (it is NOT a boundary — it keeps the parent vector intact).
func isPropagationBoundary(s *Style, node *html.Node) bool {
	if s.IsAtomicInlineDisplay() {
		return true
	}
	if node != nil && html.IsReplacedElement(node) {
		return true
	}
	switch s.GetPosition() {
	case PositionAbsolute, PositionFixed:
		return true
	}
	if s.IsFloating() {
		return true
	}
	return s.GetDisplay() == DisplayRubyText
}
