package js

import (
	"maps"
	"slices"
	"strings"

	"louis14/pkg/css"
)

// This file has what computedStyleMap() needs of Blink's property table,
// core/css/css_properties.json5 @ feb46ee808abee961e9321277b70b55697d3f8ad:
// the names Chrome 159 has (the runtime flags of the table leave some out;
// testdata/chrome159/computed_style_map_names.txt is Chrome's own answer) and
// which of them have typed values. louis14 has no value for many.

// cssPropertyKind is what a name is the name of.
type cssPropertyKind uint8

const (
	unknownProperty cssPropertyKind = iota
	// typedLonghand is a longhand with values that have a type of their own
	// (`typedom_types`).
	typedLonghand
	// unsupportedLonghand is a longhand every value of which is a
	// CSSStyleValue: one without `typedom_types`, and one whose computed
	// value is always a list or a pair (the border-image and the rule ones).
	unsupportedLonghand
	// cssShorthand is CSSProperty::IsShorthand (`longhands`).
	cssShorthand
	// cssDescriptor is a name only at-rules have (`is_property: false`): no
	// element has a value of it.
	cssDescriptor
)

// aliasTargets has the property each alias stands for (`alias_for`), but for
// the aliases css.ResolveCSSPropertyID knows. The declaration parser does not
// know these: package css keeps their declarations under the alias
// (declaredName).
var aliasTargets = func() map[string]string {
	targets := map[string]string{}
	for _, alias := range strings.Fields(`
		-epub-caption-side:caption-side -epub-text-combine:-webkit-text-combine
		-epub-text-emphasis:text-emphasis -epub-text-emphasis-color:text-emphasis-color
		-epub-text-emphasis-style:text-emphasis-style -epub-text-orientation:-webkit-text-orientation
		-epub-text-transform:text-transform -epub-word-break:word-break
		-epub-writing-mode:-webkit-writing-mode -webkit-align-content:align-content
		-webkit-align-items:align-items -webkit-align-self:align-self -webkit-animation:animation
		-webkit-animation-delay:animation-delay -webkit-animation-direction:animation-direction
		-webkit-animation-duration:animation-duration -webkit-animation-fill-mode:animation-fill-mode
		-webkit-animation-iteration-count:animation-iteration-count -webkit-animation-name:animation-name
		-webkit-animation-play-state:animation-play-state
		-webkit-animation-timing-function:animation-timing-function -webkit-app-region:app-region
		-webkit-appearance:appearance -webkit-backface-visibility:backface-visibility
		-webkit-background-clip:background-clip -webkit-background-origin:background-origin
		-webkit-background-size:background-size -webkit-border-after:border-block-end
		-webkit-border-after-color:border-block-end-color -webkit-border-after-style:border-block-end-style
		-webkit-border-after-width:border-block-end-width -webkit-border-before:border-block-start
		-webkit-border-before-color:border-block-start-color
		-webkit-border-before-style:border-block-start-style
		-webkit-border-before-width:border-block-start-width
		-webkit-border-bottom-left-radius:border-bottom-left-radius
		-webkit-border-bottom-right-radius:border-bottom-right-radius -webkit-border-end:border-inline-end
		-webkit-border-end-color:border-inline-end-color -webkit-border-end-style:border-inline-end-style
		-webkit-border-end-width:border-inline-end-width -webkit-border-radius:border-radius
		-webkit-border-start:border-inline-start -webkit-border-start-color:border-inline-start-color
		-webkit-border-start-style:border-inline-start-style
		-webkit-border-start-width:border-inline-start-width
		-webkit-border-top-left-radius:border-top-left-radius
		-webkit-border-top-right-radius:border-top-right-radius -webkit-box-shadow:box-shadow
		-webkit-box-sizing:box-sizing -webkit-clip-path:clip-path -webkit-column-count:column-count
		-webkit-column-gap:column-gap -webkit-column-rule:column-rule
		-webkit-column-rule-color:column-rule-color -webkit-column-rule-style:column-rule-style
		-webkit-column-rule-width:column-rule-width -webkit-column-span:column-span
		-webkit-column-width:column-width -webkit-columns:columns -webkit-flex:flex
		-webkit-flex-basis:flex-basis -webkit-flex-direction:flex-direction -webkit-flex-flow:flex-flow
		-webkit-flex-grow:flex-grow -webkit-flex-shrink:flex-shrink -webkit-flex-wrap:flex-wrap
		-webkit-font-feature-settings:font-feature-settings -webkit-hyphenate-character:hyphenate-character
		-webkit-justify-content:justify-content -webkit-logical-height:block-size
		-webkit-logical-width:inline-size -webkit-margin-after:margin-block-end
		-webkit-margin-before:margin-block-start -webkit-margin-end:margin-inline-end
		-webkit-margin-start:margin-inline-start -webkit-mask:mask -webkit-mask-clip:mask-clip
		-webkit-mask-composite:mask-composite -webkit-mask-image:mask-image -webkit-mask-origin:mask-origin
		-webkit-mask-position:mask-position -webkit-mask-repeat:mask-repeat -webkit-mask-size:mask-size
		-webkit-max-logical-height:max-block-size -webkit-max-logical-width:max-inline-size
		-webkit-min-logical-height:min-block-size -webkit-min-logical-width:min-inline-size
		-webkit-opacity:opacity -webkit-order:order -webkit-padding-after:padding-block-end
		-webkit-padding-before:padding-block-start -webkit-padding-end:padding-inline-end
		-webkit-padding-start:padding-inline-start
		-webkit-perspective-origin:perspective-origin -webkit-print-color-adjust:print-color-adjust
		-webkit-shape-image-threshold:shape-image-threshold -webkit-shape-margin:shape-margin
		-webkit-shape-outside:shape-outside -webkit-text-emphasis:text-emphasis
		-webkit-text-emphasis-color:text-emphasis-color
		-webkit-text-emphasis-position:text-emphasis-position
		-webkit-text-emphasis-style:text-emphasis-style -webkit-text-size-adjust:text-size-adjust
		-webkit-transform-origin:transform-origin
		-webkit-transform-style:transform-style -webkit-transition:transition
		-webkit-transition-delay:transition-delay -webkit-transition-duration:transition-duration
		-webkit-transition-property:transition-property
		-webkit-transition-timing-function:transition-timing-function -webkit-user-select:user-select
		word-wrap:overflow-wrap`) {
		name, target, _ := strings.Cut(alias, ":")
		targets[name] = target
	}
	return targets
}()

// aliasesOf has the aliases of a property in aliasTargets.
var aliasesOf = func() map[string][]string {
	aliases := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(aliasTargets)) {
		aliases[aliasTargets[name]] = append(aliases[aliasTargets[name]], name)
	}
	return aliases
}()

// resolveCSSPropertyID returns the property name is an alias for, and name
// itself when it is none.
func resolveCSSPropertyID(name string) string {
	name = css.ResolveCSSPropertyID(name)
	if target, isAlias := aliasTargets[name]; isAlias {
		return target
	}
	return name
}

// cssPropertyKinds has the kind of every property name of Chrome 159 that is
// not an alias.
var cssPropertyKinds = func() map[string]cssPropertyKind {
	kinds := map[string]cssPropertyKind{}
	for kind, names := range map[cssPropertyKind]string{
		typedLonghand: `
		accent-color alignment-baseline anchor-name anchor-scope animation-composition animation-delay
		animation-direction animation-duration animation-fill-mode animation-iteration-count animation-name
		animation-play-state animation-timeline animation-timing-function backdrop-filter
		backface-visibility background-attachment background-blend-mode background-clip background-color
		background-image background-origin background-size baseline-shift baseline-source block-size
		border-block-end-color border-block-end-style border-block-end-width border-block-start-color
		border-block-start-style border-block-start-width border-bottom-color border-bottom-left-radius
		border-bottom-right-radius border-bottom-style border-bottom-width border-collapse
		border-end-end-radius border-end-start-radius border-image-source border-inline-end-color
		border-inline-end-style border-inline-end-width border-inline-start-color border-inline-start-style
		border-inline-start-width border-left-color border-left-style border-left-width border-right-color
		border-right-style border-right-width border-shape border-start-end-radius border-start-start-radius
		border-top-color border-top-left-radius border-top-right-radius border-top-style border-top-width
		bottom box-shadow box-sizing break-after break-before break-inside caption-side caret-animation
		caret-color caret-shape clear clip clip-path clip-rule color color-interpolation
		color-interpolation-filters color-rendering column-count column-fill column-gap column-height
		column-rule-break column-rule-inset-cap-end column-rule-inset-cap-start
		column-rule-inset-junction-end column-rule-inset-junction-start column-rule-visibility-items
		column-span column-width column-wrap contain contain-intrinsic-block-size
		contain-intrinsic-inline-size container-name container-type content-visibility counter-increment
		counter-reset counter-set cursor cx cy d direction display dominant-baseline dynamic-range-limit
		empty-cells field-sizing fill-opacity fill-rule filter flex-basis flex-direction flex-grow
		flex-line-count flex-shrink flex-wrap float flood-color flood-opacity font-feature-settings
		font-kerning font-language-override font-optical-sizing font-palette font-size font-size-adjust
		font-stretch font-style font-synthesis-small-caps font-synthesis-style font-synthesis-weight
		font-variant-alternates font-variant-caps font-variant-east-asian font-variant-emoji
		font-variant-ligatures font-variant-numeric font-variant-position font-variation-settings
		font-weight forced-color-adjust frame-sizing grid-auto-columns grid-auto-flow grid-auto-rows
		grid-column-end grid-column-start grid-row-end grid-row-start grid-template-areas
		grid-template-columns grid-template-rows height hyphens image-rendering inline-size inset-block-end
		inset-block-start inset-inline-end inset-inline-start interactivity interpolate-size isolation left
		letter-spacing lighting-color line-break line-height list-style-image list-style-position
		margin-block-end margin-block-start margin-bottom margin-inline-end margin-inline-start margin-left
		margin-right margin-top margin-trim marker-end marker-mid marker-start mask-type math-depth
		math-shift math-style max-block-size max-height max-inline-size max-width min-block-size min-height
		min-inline-size min-width mix-blend-mode object-fit object-position object-view-box offset-anchor
		offset-distance offset-path offset-position offset-rotate opacity order orphans outline-color
		outline-offset outline-style outline-width overflow-anchor overflow-wrap overflow-x overflow-y
		overlay overscroll-behavior-x overscroll-behavior-y padding-block-end padding-block-start
		padding-bottom padding-inline-end padding-inline-start padding-left padding-right padding-top page
		paint-order perspective perspective-origin pointer-events position position-anchor position-area
		position-try-fallbacks position-try-order position-visibility quotes r reading-flow reading-order
		resize right row-gap row-rule-break row-rule-inset-cap-end row-rule-inset-cap-start
		row-rule-inset-junction-end row-rule-inset-junction-start row-rule-visibility-items rule-overlap rx
		ry scroll-axis-lock scroll-behavior scroll-margin-block-end scroll-margin-block-start
		scroll-margin-bottom scroll-margin-inline-end scroll-margin-inline-start scroll-margin-left
		scroll-margin-right scroll-margin-top scroll-marker-group scroll-padding-block-end
		scroll-padding-block-start scroll-padding-bottom scroll-padding-inline-end
		scroll-padding-inline-start scroll-padding-left scroll-padding-right scroll-padding-top
		scroll-snap-align scroll-snap-stop scroll-snap-type scroll-target-group scrollbar-gutter
		scrollbar-width shape-image-threshold shape-margin shape-outside shape-rendering stop-color
		stop-opacity stroke-dasharray stroke-dashoffset stroke-linecap stroke-linejoin stroke-miterlimit
		stroke-opacity stroke-width tab-size table-layout text-align text-align-last text-anchor
		text-autospace text-box-trim text-combine-upright text-decoration-color text-decoration-inset
		text-decoration-line text-decoration-skip-ink text-decoration-style text-decoration-thickness
		text-emphasis-color text-indent text-justify text-orientation text-overflow text-rendering
		text-shadow text-size-adjust text-spacing-trim text-transform text-underline-offset
		text-underline-position text-wrap-mode text-wrap-style timeline-trigger-source top touch-action
		transform transform-box transform-style transition-behavior transition-delay transition-duration
		transition-property transition-timing-function trigger-scope unicode-bidi user-select
		vector-effect vertical-align view-transition-class view-transition-group view-transition-name
		view-transition-scope visibility white-space-collapse widows width will-change word-break
		word-spacing writing-mode x y z-index`,
		unsupportedLonghand: `
		-webkit-border-horizontal-spacing -webkit-border-image -webkit-border-vertical-spacing
		-webkit-box-align -webkit-box-decoration-break -webkit-box-direction -webkit-box-flex
		-webkit-box-ordinal-group -webkit-box-orient -webkit-box-pack -webkit-box-reflect
		-webkit-font-smoothing -webkit-line-break -webkit-line-clamp -webkit-locale
		-webkit-mask-box-image-outset -webkit-mask-box-image-repeat -webkit-mask-box-image-slice
		-webkit-mask-box-image-source -webkit-mask-box-image-width -webkit-mask-position-x
		-webkit-mask-position-y -webkit-perspective-origin-x -webkit-perspective-origin-y
		-webkit-rtl-ordering -webkit-ruby-position -webkit-tap-highlight-color -webkit-text-combine
		-webkit-text-decorations-in-effect -webkit-text-fill-color -webkit-text-orientation
		-webkit-text-security -webkit-text-stroke-color -webkit-text-stroke-width -webkit-transform-origin-x
		-webkit-transform-origin-y -webkit-transform-origin-z -webkit-user-drag -webkit-user-modify
		-webkit-writing-mode align-content align-items align-self all animation-range-end
		animation-range-start animation-trigger app-region appearance aspect-ratio background-position-x
		background-position-y background-repeat border-image-outset border-image-repeat border-image-slice
		border-image-width box-decoration-break buffered-rendering color-scheme column-rule-color
		column-rule-style column-rule-width contain-intrinsic-height contain-intrinsic-width content
		corner-bottom-left-shape corner-bottom-right-shape corner-end-end-shape corner-end-start-shape
		corner-start-end-shape corner-start-start-shape corner-top-left-shape corner-top-right-shape fill
		font-family hyphenate-character hyphenate-limit-chars image-orientation initial-letter
		interest-delay-end interest-delay-start justify-content justify-items justify-self list-style-type
		mask-clip mask-composite mask-image mask-mode mask-origin mask-repeat mask-size overflow-block
		overflow-clip-margin overflow-inline overscroll-behavior-block overscroll-behavior-inline
		page-margin-safety page-orientation print-color-adjust rotate row-rule-color row-rule-style
		row-rule-width ruby-align ruby-overhang ruby-position scale scroll-initial-target
		scroll-timeline-axis scroll-timeline-name scrollbar-color size speak stroke text-box-edge
		text-emphasis-position text-emphasis-style text-fit timeline-scope
		timeline-trigger-activation-range-end timeline-trigger-activation-range-start
		timeline-trigger-active-range-end timeline-trigger-active-range-start timeline-trigger-name
		transform-origin translate view-timeline-axis view-timeline-inset view-timeline-name window-drag
		zoom`,
		cssShorthand: `
		-webkit-column-break-after -webkit-column-break-before -webkit-column-break-inside
		-webkit-mask-box-image -webkit-text-stroke animation animation-range background background-position
		border border-block border-block-color border-block-end border-block-start border-block-style
		border-block-width border-bottom border-color border-image border-inline border-inline-color
		border-inline-end border-inline-start border-inline-style border-inline-width border-left
		border-radius border-right border-spacing border-style border-top border-width column-rule
		column-rule-inset column-rule-inset-cap column-rule-inset-end column-rule-inset-junction
		column-rule-inset-start columns contain-intrinsic-size container corner-block-end-shape
		corner-block-start-shape corner-bottom-shape corner-inline-end-shape corner-inline-start-shape
		corner-left-shape corner-right-shape corner-shape corner-top-shape flex flex-flow font
		font-synthesis font-variant gap grid grid-area grid-column grid-row grid-template inset inset-block
		inset-inline interest-delay list-style margin margin-block margin-inline marker mask mask-position
		offset outline overflow overscroll-behavior padding padding-block padding-inline page-break-after
		page-break-before page-break-inside place-content place-items place-self position-try row-rule
		row-rule-inset row-rule-inset-cap row-rule-inset-end row-rule-inset-junction row-rule-inset-start
		rule rule-break rule-color rule-inset rule-inset-cap rule-inset-end rule-inset-junction
		rule-inset-start rule-style rule-visibility-items rule-width scroll-margin scroll-margin-block
		scroll-margin-inline scroll-padding scroll-padding-block scroll-padding-inline scroll-timeline
		text-box text-decoration text-emphasis text-wrap timeline-trigger timeline-trigger-activation-range
		timeline-trigger-active-range transition view-timeline white-space`,
		cssDescriptor: `
		additive-symbols ascent-override base-palette descent-override fallback font-display inherits
		initial-value line-gap-override navigation negative override-colors pad prefix range result
		size-adjust speak-as src suffix symbols syntax system types unicode-range`,
	} {
		for _, name := range strings.Fields(names) {
			kinds[name] = kind
		}
	}
	return kinds
}()

// propertySet returns the set of the space-separated names.
func propertySet(names string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(names) {
		set[name] = true
	}
	return set
}

var (
	// computableShorthands are the shorthands that are computable
	// properties (`computable: true`), and uncomputableLonghands the
	// longhands that are not (`computable: false`): an iteration has the
	// computable ones.
	computableShorthands = propertySet(`
		-webkit-mask-box-image background-position contain-intrinsic-size font-variant mask-position
		text-decoration`)
	uncomputableLonghands = propertySet(`
		-webkit-perspective-origin-x -webkit-perspective-origin-y -webkit-transform-origin-x
		-webkit-transform-origin-y -webkit-transform-origin-z all background-position-x
		background-position-y page page-margin-safety page-orientation size`)

	// imageProperties are the longhands whose url() is an image
	// (`typedom_types` with "Image").
	imageProperties = []string{"background-image", "border-image-source", "list-style-image", "shape-outside"}

	// repeatedProperties are the typed longhands with CSSProperty::
	// IsRepeated (`separator`): a list of them is that many values. The two
	// grid-auto-* lists are separated by spaces, the others by commas.
	repeatedProperties = propertySet(`
		animation-composition animation-delay animation-direction animation-duration animation-fill-mode
		animation-iteration-count animation-name animation-play-state animation-timeline
		animation-timing-function background-attachment background-blend-mode background-clip
		background-image background-origin background-size timeline-trigger-source transition-behavior
		transition-delay transition-duration transition-timing-function`)
	spaceSeparatedProperties = propertySet(`grid-auto-columns grid-auto-rows`)

	// colorProperties take a <color>, whose one typed keyword is currentcolor
	// (CreateStyleValueWithPropertyInternal, core/css/cssom/
	// style_value_factory.cc:110-141 @ feb46ee8). The properties of a <color>
	// without typed values are not here.
	colorProperties = propertySet(`
		accent-color background-color border-bottom-color border-left-color border-right-color
		border-top-color caret-color color flood-color lighting-color outline-color stop-color
		text-decoration-color text-emphasis-color`)

	// listProperties are the typed longhands whose computed value is a list or
	// a pair even when it is one identifier, with the keywords that stand
	// alone. CreateStyleValueWithPropertyInternal (style_value_factory.cc:77 @
	// feb46ee808abee961e9321277b70b55697d3f8ad) takes no value out of the
	// lists of these, as it does for touch-action (:268), and CreateStyleValue
	// (:58) has no type for a list; of will-change it takes auto (:277).
	// testdata/chrome159/computed_style_map_keywords.txt has Chrome's types.
	listProperties = map[string]map[string]bool{
		"anchor-name":             propertySet("none"),
		"anchor-scope":            propertySet("all none"),
		"counter-increment":       propertySet("none"),
		"counter-reset":           propertySet("none"),
		"counter-set":             propertySet("none"),
		"font-variant-alternates": propertySet("normal"),
		"grid-template-columns":   propertySet("none"),
		"grid-template-rows":      propertySet("none"),
		"offset-path":             propertySet("none"),
		"paint-order":             propertySet("normal"),
		"position-try-fallbacks":  propertySet("none"),
		"position-visibility":     propertySet("always"),
		"scroll-marker-group":     propertySet("none"),
		"scroll-snap-align":       nil,
		"text-decoration-inset":   propertySet("auto"),
		"trigger-scope":           propertySet("all none"),
		"view-transition-class":   propertySet("none"),
		"will-change":             propertySet("auto"),
	}
)
