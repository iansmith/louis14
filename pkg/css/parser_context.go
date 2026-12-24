package css

import (
	"cmp"
	"regexp"
	"strings"

	"louis14/pkg/html"
)

// ParserContext mirrors Blink's `CSSParserContext`
// (third_party/blink/renderer/core/css/parser/css_parser_context.h:153 @
// chromium-main d4ecdfed88f962439247c2ad36b8fe47805b1520). It carries the
// base URL and the resource fetcher used during a single CSS parse and is
// intended to be immutable for that parse's lifetime.
//
// Future fields (intentionally deferred until a test demands them): Charset,
// Referrer, IsOriginClean, IsAdRelated, Mode.
//
// Methods are nil-safe: a nil receiver is treated as an empty context
// (BaseDir = "", Fetcher = nil). This lets tests pass nil for terseness
// without losing the Blink chokepoint shape — production code always
// constructs a real context.
type ParserContext struct {
	// BaseDir mirrors `CSSParserContext::base_url_`. Empty for top-level
	// documents (URLs stay relative; the renderer's fetcher resolves them
	// against its basePath); non-empty for nested documents and per-sheet
	// contexts introduced in Phase 5 of LOU-138.
	BaseDir string

	// Fetcher is the CSS resource fetcher used to resolve `@import`
	// targets at CSS-parse time. Mirrors how Blink's
	// `StyleRuleImport::NotifyFinished`
	// (core/css/style_rule_import.cc:77-82 @ d4ecdfed8) consults the
	// CSSResourceClient via `Document*`. louis14 stores the fetcher
	// directly to keep pkg/css free of pkg/html dependencies.
	//
	// nil for inline `style=""` parses and other contexts where
	// `@import` would be invalid (matches Blink's behavior — `@import`
	// only fires inside <style>/<link>-sourced sheets).
	Fetcher func(uri string) (string, error)
}

// NewParserContext returns a ParserContext with the given BaseDir.
// Fetcher is nil — callers that need @import resolution stamp the
// Fetcher field after construction (see DocumentStyleSheetContents
// in cascade.go).
func NewParserContext(baseDir string) *ParserContext {
	return &ParserContext{BaseDir: baseDir}
}

// NewParserContextFromDocument mirrors Blink's
// `CSSParserContext(const Document&)` constructor at
// core/css/parser/css_parser_context.cc:85 @ d4ecdfed8. The document's BaseDir
// becomes the base URL for inline `style=""` attributes — anything that
// shares the document's URL identity. Fetcher is left nil: inline `style=""`
// parses cannot meaningfully contain @import. The per-sheet path
// (<style>/<link>-sourced) is built by DocumentStyleSheetContents and
// stamps Fetcher = doc.CSSResourceFetcher onto each per-sheet context.
func NewParserContextFromDocument(doc *html.Document) *ParserContext {
	return NewParserContext(doc.BaseDir)
}

// baseDir returns the context's BaseDir, treating a nil receiver as empty.
func (c *ParserContext) baseDir() string {
	if c == nil {
		return ""
	}
	return c.BaseDir
}

// CompleteURL mirrors `CSSParserContext::CompleteURL` at
// core/css/parser/css_parser_context.cc:202 @ d4ecdfed8. Resolution is
// `pkg/url`'s, one path for a fixture directory (WPT fixtures) and for an
// absolute base (`https://...`, `/...`).
func (c *ParserContext) CompleteURL(raw string) string {
	return CompleteURL(raw, c.baseDir())
}

// CollectUrlData mirrors
// `core/css/properties/css_parsing_utils.cc::CollectUrlData` at line 1777 @
// d4ecdfed8. This is the single chokepoint every `url()` token must funnel
// through during a parse: the raw inner string becomes the URLData's
// Relative form, and the context-resolved form becomes Absolute.
func (c *ParserContext) CollectUrlData(raw string) URLData {
	return URLData{Relative: raw, Absolute: c.CompleteURL(raw)}
}

// invalidURL is the URL RewriteURLs writes for a url() that nothing resolves:
// about:invalid, which CSS Values and Units defines as the URL of a document
// that does not exist. It is absolute, so nothing completes it again, and no
// fetcher loads it.
const invalidURL = "about:invalid"

// cssURLs match a url(...) in each quoting variant: the URL is the second
// group, and the first is an @import before it.
var cssURLs = []struct {
	re    *regexp.Regexp
	quote string
}{
	{regexp.MustCompile(`(?i)(@import\s*)?url\(\s*"([^"]+)"\s*\)`), `"`},
	{regexp.MustCompile(`(?i)(@import\s*)?url\(\s*'([^']+)'\s*\)`), `'`},
	// No quotes, so no parentheses or quotes inside.
	{regexp.MustCompile(`(?i)(@import\s*)?url\(\s*([^)"'\s][^)]*?)\s*\)`), ``},
}

// RewriteURLs rewrites every relative `url(...)` token in cssText to its
// CompleteURL form against this context's BaseDir. Mirrors Blink's parse-time
// rewrite — each url() token in a property value funnels through
// CSSParserContext::CompleteURL before the resulting CSSUrlData is stored
// (core/css/properties/css_parsing_utils.cc::CollectUrlData :1777 @
// d4ecdfed8). louis14 applies the rewrite once at the source-text level so
// every consumer of Stylesheet.Rules / Style.Properties sees absolute URLs;
// the per-property typed-wrapper migration (Phase 7) moves the chokepoint
// down to per-token CollectUrlData calls.
//
// An @import's url() is left as written: resolveAtImport completes it, as it
// does the string form, so that it is completed once.
//
// A url() that nothing resolves (a relative reference under a data: base)
// becomes url(about:invalid): the value stays a url() whose load fails, as
// Blink's stays one with an empty absolute URL (CSSUrlData::ResolveUrl and
// CSSUrlData::MakeComputed, core/css/css_url_data.cc:124-127 and :166-169,
// the same lines @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Left as written, the reference
// would be loaded from the top fixture directory, since consumers fetch the
// rewritten text as it is. Divergence: Blink also keeps the reference for
// serialization (CSSUrlData::CssText, core/css/css_url_data.cc:236-238, the
// same lines @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which this text cannot.
//
// A url() of only white space is not url(""): it is completed like any other
// (CSSParserContext::CompleteNonEmptyURL,
// core/css/parser/css_parser_context.cc:214-219 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :212-217 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the URL parser trims it to
// an empty reference, which names the base. louis14 keeps a base as its
// directory, so it writes that.
//
// Empty / "." BaseDir is a no-op — top-level documents leave URLs relative
// for the renderer's fetcher. Already-absolute refs (scheme-prefixed, data:,
// root-relative) pass through unchanged via ResolveURL's short-circuit.
func (c *ParserContext) RewriteURLs(cssText string) string {
	baseDir := c.baseDir()
	if baseDir == "" || baseDir == "." {
		return cssText
	}
	// Most CSS rules contain no url() tokens; skip the three regex passes
	// when the text trivially has none.
	if !strings.Contains(cssText, "url(") && !strings.Contains(cssText, "URL(") {
		return cssText
	}
	return rewriteCSSURLs(cssText, func(match, uri, quote string) string {
		resolved := ResolveURL(uri, baseDir)
		switch resolved {
		case uri:
			return match
		case "":
			// An empty reference, or one nothing resolves: "." names the
			// directory of a base that is a hierarchy, "" of any other.
			resolved = cmp.Or(ResolveURL(".", baseDir), invalidURL)
		}
		return "url(" + quote + resolved + quote + ")"
	})
}

// rewriteCSSURLs walks each url(...) reference in cssText across the three
// quoting variants (double, single, none), an @import's aside, and replaces
// each with the result of fn(match, uri, quote).
func rewriteCSSURLs(cssText string, fn func(match, uri, quote string) string) string {
	for _, variant := range cssURLs {
		cssText = variant.re.ReplaceAllStringFunc(cssText, func(match string) string {
			groups := variant.re.FindStringSubmatch(match)
			if groups == nil || groups[1] != "" {
				return match
			}
			return fn(match, groups[2], variant.quote)
		})
	}
	return cssText
}
