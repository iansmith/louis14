package css

import (
	"strings"

	urlpkg "louis14/pkg/url"
)

// parseImportURL extracts the URL from an `@import` at-rule and discards
// any conditional suffix. Most callers want both pieces — see parseImport.
// This thin wrapper exists for tests and for callers that don't care about
// the media-query-list.
func parseImportURL(rule string) string {
	url, _ := parseImport(rule)
	return url
}

// parseImport extracts the URL and the trailing media-query-list (if any)
// from an `@import` at-rule. Mirrors Blink's parser-side @import handling
// at `core/css/parser/at_rule_descriptor_parser.cc` @ chromium-main
// d4ecdfed88f962439247c2ad36b8fe47805b1520 (the loose form; louis14's
// lexer doesn't emit URI tokens separately yet, so a scanner-style
// extraction is used here).
//
// Supports:
//
//	@import url("foo.css");
//	@import url(foo.css);
//	@import "foo.css";
//	@import 'foo.css';
//	@import "foo.css" screen;
//	@import "foo.css" (min-width: 1px), nonsense;
//	@import url("foo.css") (min-width: 1px);
//	@import url("foo.css") layer;
//	@import url("foo.css") layer(A);
//	@import url("foo.css") layer(A) (min-width: 1px);
//	@import url("foo.css") supports(display: block);
//
// Returns ("", "") if no URL can be extracted. The CSS Cascade 5 @import
// grammar is `<url> <layer-prefix>? <supports-condition>? <media-query-list>?`
// — louis14 strips `layer` / `layer(...)` / `supports(...)` from the
// returned mediaList so that only the media-query-list portion reaches
// ParseMediaQuerySet. layer/supports semantics are out of scope here
// (handled separately; see Rule.LayerName for layer plumbing).
//
// Relocated from pkg/html/parser.go in Phase 6 of LOU-138 — @import
// resolution moved from HTML-parse time to CSS-parse time so the
// imported sheet's URL identity survives.
func parseImport(rule string) (url, mediaList string) {
	url, suffix, ok := consumeStringOrURI(statementAtRulePrelude(rule))
	if !ok {
		return "", ""
	}
	return url, stripImportConditionPrefixes(suffix)
}

// statementAtRulePrelude strips the at-keyword (e.g. "@import") and the
// terminating `;` from a body-less at-rule, returning the trimmed prelude.
func statementAtRulePrelude(rule string) string {
	_, prelude := consumeAtKeyword(rule)
	prelude = strings.TrimSpace(prelude)
	prelude = strings.TrimSuffix(prelude, ";")
	return strings.TrimSpace(prelude)
}

// consumeStringOrURI consumes a leading url() or quoted string from s
// (already trimmed), returning its value and the trimmed remainder, as
// Blink's ConsumeStringOrURI does (core/css/parser/css_parser_impl.cc:80,
// url check :90-91 @ d4ecdfed88f962439247c2ad36b8fe47805b1520) on its
// tokenizer's url and string tokens (ConsumeURL, consumeStringToken). ok is
// false when s starts with neither, or the url() is malformed. Shared by
// @import and @namespace.
func consumeStringOrURI(s string) (value, rest string, ok bool) {
	if value, rest, ok := ConsumeURL(s); ok {
		return value, rest, true
	}
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		if value, n, ok := consumeStringToken(s[1:], s[0]); ok {
			return value, strings.TrimSpace(s[1+n:]), true
		}
	}
	return "", "", false
}

// stripImportConditionPrefixes removes the optional `layer` / `layer(...)`
// and `supports(...)` prefixes from an `@import` conditional suffix, leaving
// only the trailing media-query-list portion. Per CSS Cascade 5 §3.1, the
// @import grammar is:
//
//	@import <url> <layer-prefix>? <supports-condition>? <media-query-list>?;
//
// Layer/supports handling lives in their own subsystems; louis14 only honors
// the media-query-list here. Whitespace tolerant; case-insensitive on the
// `layer` / `supports` keywords.
func stripImportConditionPrefixes(s string) string {
	s, _ = stripImportConditionPrefixesWithSupports(s)
	return s
}

// stripImportConditionPrefixesWithSupports is like stripImportConditionPrefixes
// but also extracts and returns the supports condition (if present) as a
// separate value. Returns (mediaQueryListPart, supportsCondition).
// The supportsCondition is the condition suitable for passing to
// evaluateSupportsCondition (includes wrapping parens for declarations),
// or "" if no supports condition is present.
func stripImportConditionPrefixesWithSupports(s string) (string, string) {
	s = strings.TrimSpace(s)
	var supportsCondition string

	// Layer prefix: `layer` or `layer(name)`.
	if lower := strings.ToLower(s); strings.HasPrefix(lower, "layer") {
		rest := s[len("layer"):]
		if len(rest) == 0 {
			return "", ""
		}
		switch rest[0] {
		case '(':
			// layer(name) — find the matching ')' (no nesting expected).
			if closeIdx := strings.IndexByte(rest, ')'); closeIdx >= 0 {
				s = strings.TrimSpace(rest[closeIdx+1:])
			} else {
				return "", "" // malformed; drop the whole suffix.
			}
		case ' ', '\t', '\n':
			s = strings.TrimSpace(rest)
		default:
			// `layerfoo` or similar — not a layer prefix; leave untouched.
		}
	}
	// Supports prefix: `supports(condition)`.
	if lower := strings.ToLower(s); strings.HasPrefix(lower, "supports(") {
		// Match parens with depth tracking — supports() values may contain
		// nested parens (e.g. `supports((display: block))`).
		depth := 0
		end := -1
		for i := len("supports"); i < len(s); i++ {
			switch s[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end >= 0 {
			// Extract the condition: between "supports" and the closing )
			// This includes the opening paren for <supports-in-parens>.
			// E.g., "supports((display: block))" → "((display: block))"
			//       "supports(display: block)"  → "(display: block)"
			supportsCondition = strings.TrimSpace(s[len("supports") : end+1])
			s = strings.TrimSpace(s[end+1:])
		} else {
			return "", "" // malformed; drop the whole suffix.
		}
	}
	return s, supportsCondition
}

// resolveAtImport handles a single `@import` at-rule encountered during
// ParseStylesheet. Its URL, a string or a url() that RewriteURLs left as
// written, is completed against the importing sheet's base URL
// (StyleRuleImport::RequestStyleSheet, core/css/style_rule_import.cc:164-168
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :169-173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the imported sheet is
// fetched via the importing context's Fetcher, then parsed with a fresh
// ParserContext whose base URL is the imported sheet's own URL
// (StyleRuleImport::NotifyFinished, :122-123 @ feb46ee8, :127-128 @
// a9f50e52): url() refs inside the imported sheet resolve against the
// imported sheet's own location, not the importing sheet's.
//
// The imported Stylesheet's Rules / FontFaces / CounterStyles /
// Keyframes / LayerOrder are appended to `dst` in source order — the
// at-rule scanner has already enforced @import-before-other-rules.
//
// No-ops gracefully when:
//   - ctx is nil or ctx.Fetcher is nil (no resource lifecycle).
//   - the @import has no URL, or an empty one (a URI-less @import is
//     dropped earlier, by isValidTopLevelRule).
//   - the fetcher returns an error (imported sheet not found / load fail).
//
// Cycle detection is intentionally absent — LOU-139 owns the resource
// cache that closes that gap; no test today exercises self-importing
// sheets.
func resolveAtImport(ctx *ParserContext, atImportRule string, dst *Stylesheet) {
	if ctx == nil || ctx.Fetcher == nil {
		return
	}

	// Extract the URL using parseImport. This strips layer/supports/media
	// from the suffix to get just the media-query-list.
	// Per CSS Cascade 5 §3.1, the @import grammar is:
	//   @import <url> <layer-prefix>? <supports-condition>? <media-query-list>?;
	// Mirrors Blink's CSSImportRule supports-condition gating at
	// third_party/blink/renderer/core/css/style_rule_import.cc @ 4883d11f.
	rawURL, mediaListStr := parseImport(atImportRule)
	if rawURL == "" {
		return
	}

	// To extract the supports condition, re-read the conditional suffix
	// (everything after the URL) that parseImport stripped.
	_, suffix, _ := consumeStringOrURI(statementAtRulePrelude(atImportRule))
	_, supportsCondition := stripImportConditionPrefixesWithSupports(suffix)

	// Evaluate the supports condition. If false, skip this @import.
	if supportsCondition != "" {
		// An @import precedes every @namespace rule, so its condition is
		// parsed with no prefix declared.
		if !evaluateSupportsCondition(supportsCondition, noNamespaces) {
			// Supports condition is false; skip importing this sheet.
			return
		}
	}

	importedURL := ctx.CompleteURL(rawURL)
	if importedURL == "" {
		// No URL to request: Blink's request with the invalid URL
		// (StyleRuleImport::RequestStyleSheet, core/css/
		// style_rule_import.cc:163-169 and :192 @
		// feb46ee808abee961e9321277b70b55697d3f8ad, :168-174 and :197 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) is blocked
		// (PrepareResourceRequestForCacheAccess, platform/loader/fetch/
		// resource_request_utils.cc:260-262 @ feb46ee8, :258-260 @
		// a9f50e52).
		return
	}
	importedCSS, err := ctx.Fetcher(importedURL)
	if err != nil {
		return
	}
	importedCtx := &ParserContext{
		BaseDir: urlpkg.ResolveBaseDir(importedURL, ""),
		Fetcher: ctx.Fetcher,
	}
	imported, err := ParseStylesheet(importedCSS, importedCtx)
	if err != nil || imported == nil {
		return
	}
	// Gate each imported rule by the @import's media query list
	// (CSS Cascade 4 §3.1 "conditional import"), outside any @media or
	// nested @import list the rule already carries. The list is parsed as
	// CSSParserImpl::ConsumeImportRule parses it, with
	// MediaQueryParser::ParseMediaQuerySet (css_parser_impl.cc:1185 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); RuleMediaApplies evaluates
	// it when rules are matched. An @import with no media queries gates
	// nothing.
	if importMedia := ParseMediaQuerySet(mediaListStr); len(importMedia.QueryVector()) > 0 {
		for i := range imported.Rules {
			imported.Rules[i].MediaQueries = prependMediaQueries(importMedia, imported.Rules[i].MediaQueries)
		}
	}
	dst.Rules = append(dst.Rules, imported.Rules...)
	dst.FontFaces = append(dst.FontFaces, imported.FontFaces...)
	dst.CounterStyles = append(dst.CounterStyles, imported.CounterStyles...)
	dst.FontFeatureValues = append(dst.FontFeatureValues, imported.FontFeatureValues...)
	for _, name := range imported.LayerOrder {
		found := false
		for _, existing := range dst.LayerOrder {
			if existing == name {
				found = true
				break
			}
		}
		if !found {
			dst.LayerOrder = append(dst.LayerOrder, name)
		}
	}
	if dst.Keyframes == nil && len(imported.Keyframes) > 0 {
		dst.Keyframes = make(map[string][]KeyframeRule)
	}
	for name, frames := range imported.Keyframes {
		dst.Keyframes[name] = frames
	}
}
