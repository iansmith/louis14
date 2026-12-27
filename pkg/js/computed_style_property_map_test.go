package js

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Element.computedStyleMap() as Chrome 159 has it (core/css/cssom/
// computed_style_property_map.cc:24-134 and
// style_property_map_read_only_main_thread.cc:80-161 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the interface objects, the
// property names each method takes and the errors for the others, the order
// and the kind of the iterators, CSSKeywordValue, and what the map holds
// after the style, the display or the document of its element changed.
func TestComputedStyleMap(t *testing.T) { runChrome159Scenario(t, "computed_style_map") }

// The values of computedStyleMap(): for each property how many there are,
// the interface of each and its text (StyleValueFactory::
// CssValueToStyleValueVector, core/css/cssom/style_value_factory.cc:451 and
// CreateStyleValueWithPropertyInternal, :77 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestComputedStyleMapValues(t *testing.T) {
	runChrome159Scenario(t, "computed_style_map_values", missingStyleValues...)
}

// missingStyleValues replaces the interfaces louis14 does not have: such a
// value is a CSSStyleValue with the same text.
var missingStyleValues = []string{
	"CSSUnitValue(", "CSSStyleValue(",
	"CSSMathMax(", "CSSStyleValue(",
	"CSSMathMin(", "CSSStyleValue(",
	"CSSMathSum(", "CSSStyleValue(",
	"CSSPositionValue(", "CSSStyleValue(",
	"CSSTransformValue(", "CSSStyleValue(",
	"CSSUnparsedValue(", "CSSStyleValue(",
}

// The names Chrome 159 has a property, an alias or a descriptor for.
func TestComputedStyleMapNames(t *testing.T) { runChrome159Scenario(t, "computed_style_map_names") }

// A property declared under an alias has its value under both names, in
// getComputedStyle and in the map.
func TestComputedStyleAliases(t *testing.T) { runChrome159Scenario(t, "computed_style_aliases") }

// The computed values computedStyleMap() and getComputedStyle give for a
// declared one: lengths, colours, background-position, background-repeat,
// keywords and image-set(). The URL of a string in image-set() stays as
// declared, package css resolves only that of a url(), and so do a
// background-position with a min() that depends on the percentage and an
// infinite percentage.
func TestComputedStyleComputedValues(t *testing.T) {
	missing := append([]string{
		`url("BASE/a.png") 2dppx type`, `url("a.png") 2dppx type`,
		"(min(10%, 5px) 0px)", "(min(10%, 5px) 0)",
		"3.40282e+38%", "calc(infinity * 1%)",
	}, missingStyleValues...)
	runChrome159Scenario(t, "computed_style_computed_values", missing...)
}

// The interface of the value of every keyword a property takes. The script
// changes the document only before its first read, so all its reads share one
// layout pass: there are thousands.
func TestComputedStyleMapKeywords(t *testing.T) {
	doc := parseHTMLAt(t, scenarioDocumentURL, logMarkup)
	engine := New()
	setTestLayout(engine, doc)
	engine.SetLayoutUpdater(sync.OnceValue(engine.updateLayout))
	missing := append(differentKeywordTypes(t), missingStyleValues...)
	compareWithChrome159(t, engine, doc, "computed_style_map_keywords", missing...)
}

// differentKeywordTypes replaces the entries of the properties for which
// louis14 has another computed value than Chrome (LOU-669), and so another
// interface.
func differentKeywordTypes(t *testing.T) (missing []string) {
	louis14Types := map[string]string{}
	for interfaceName, properties := range singleKeywordTypes {
		for _, property := range strings.Fields(properties) {
			louis14Types[property] = interfaceName
		}
	}
	for _, entry := range strings.Split(strings.TrimSpace(mixedKeywordTypes), "\n") {
		property, types, _ := strings.Cut(entry, " ")
		louis14Types[property] = types
	}
	keywordLists := regexp.MustCompile(`\(([^)]*)\)`)
	recorded := strings.TrimSpace(readChrome159File(t, "computed_style_map_keywords.txt"))
	for _, entry := range strings.Split(recorded, ";") {
		property, chromeTypes, _ := strings.Cut(entry, " ")
		types, isDifferent := louis14Types[property]
		if !isDifferent {
			continue
		}
		if !strings.Contains(types, "(") {
			var keywords []string
			for _, list := range keywordLists.FindAllStringSubmatch(chromeTypes, -1) {
				keywords = append(keywords, strings.Fields(list[1])...)
			}
			slices.Sort(keywords)
			types += "(" + strings.Join(keywords, " ") + ")"
		}
		missing = append(missing, ";"+entry, ";"+property+" "+types)
	}
	return missing
}

// singleKeywordTypes has the properties for which louis14 has one interface
// for all the keywords, by that interface: undefined where it has no computed
// value.
var singleKeywordTypes = map[string]string{
	"undefined": `
		animation block-size border border-block border-block-end border-block-end-color
		border-block-end-style border-block-end-width border-block-start border-block-start-color
		border-block-start-style border-block-start-width border-bottom border-color border-image
		border-inline border-inline-end border-inline-end-color border-inline-end-style
		border-inline-end-width border-inline-start border-inline-start-color
		border-inline-start-style border-inline-start-width border-left border-right border-style
		border-top border-width color column-rule columns contain-intrinsic-block-size
		contain-intrinsic-inline-size contain-intrinsic-size flex flex-flow font font-synthesis
		font-variant gap grid grid-area grid-column grid-gap grid-row grid-template inline-size
		inset inset-block inset-block-end inset-block-start inset-inline inset-inline-end
		inset-inline-start list-style margin margin-block margin-block-end margin-block-start
		margin-inline margin-inline-end margin-inline-start max-block-size max-inline-size
		min-block-size min-inline-size outline place-content place-items place-self text-decoration
		text-emphasis`,
	"CSSKeywordValue": `
		-webkit-border-after-color -webkit-border-after-width -webkit-border-before-color
		-webkit-border-before-width -webkit-border-end-color -webkit-border-end-width
		-webkit-border-start-color -webkit-border-start-width -webkit-perspective-origin
		-webkit-animation-timing-function -webkit-text-size-adjust
		-webkit-transition-timing-function animation-timing-function baseline-shift font-stretch
		math-depth object-position offset-anchor offset-position offset-rotate
		outline-width perspective-origin text-size-adjust transition-timing-function`,
	"CSSStyleValue": `
		-webkit-perspective-origin-x -webkit-perspective-origin-y -webkit-transform-origin-x
		-webkit-transform-origin-y page-margin-safety page-orientation size timeline-trigger`,
}

// mixedKeywordTypes has the entries of louis14 with more than one interface.
const mixedKeywordTypes = `
caret-color CSSKeywordValue(auto) CSSStyleValue(currentcolor)
flex-basis CSSKeywordValue(auto content fit-content max-content min-content) CSSStyleValue(stretch)
font-weight CSSKeywordValue(bold normal) CSSStyleValue(bolder lighter)
height CSSKeywordValue(-webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content) CSSStyleValue(-webkit-fill-available stretch)
max-height CSSKeywordValue(-webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none) CSSStyleValue(-webkit-fill-available stretch)
max-width CSSKeywordValue(-webkit-fit-content -webkit-max-content -webkit-min-content fit-content max-content min-content none) CSSStyleValue(-webkit-fill-available stretch)
min-height CSSKeywordValue(-webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content) CSSStyleValue(-webkit-fill-available stretch)
min-width CSSKeywordValue(-webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content) CSSStyleValue(-webkit-fill-available stretch)
width CSSKeywordValue(-webkit-fit-content -webkit-max-content -webkit-min-content auto fit-content max-content min-content) CSSStyleValue(-webkit-fill-available stretch)
`
