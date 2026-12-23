package css

import (
	"maps"
	"strings"
	"testing"
	"time"
)

// The declarations and rules expected in this file are the ones Chrome
// 158.0.8127.88 keeps of each sheet or style attribute, read through the
// CSSOM. They are written as louis14 stores them: nested selectors
// expanded, strings in double quotes, a comment as a space.

// declarationText is a declaration block as `property:value` items in
// order, `!important` marked by a trailing `!`. It leaves out unknown
// properties, which louis14 stores but never applies.
func declarationText(d *DeclarationResult) string {
	items := make([]string, 0, len(d.Order))
	for _, property := range d.Order {
		if !isSupportedCSSProperty(property) {
			continue
		}
		item := property + ":" + d.Declarations[property]
		if d.Important[property] {
			item += "!"
		}
		items = append(items, item)
	}
	return strings.Join(items, ";")
}

// describeRules is rules in order, as `selector{declarations}`. Neighbouring
// rules with one selector are written as one, and a rule with nothing to
// apply is left out: neither makes a difference to the cascade.
func describeRules(rules []Rule) string {
	var blocks []string
	last := ""
	for _, rule := range rules {
		declarations := declarationText(rule.DeclarationResult)
		if declarations == "" {
			continue
		}
		if n := len(blocks); n > 0 && rule.Selector.Raw == last {
			blocks[n-1] = strings.TrimSuffix(blocks[n-1], "}") + ";" + declarations + "}"
			continue
		}
		last = rule.Selector.Raw
		blocks = append(blocks, last+"{"+declarations+"}")
	}
	return strings.Join(blocks, " ")
}

// flatRulesText is describeRules of a sheet.
func flatRulesText(t *testing.T, sheet string) string {
	t.Helper()
	return describeRules(mustParseSheet(t, sheet, nil).Rules)
}

// checkFlatRules checks flatRulesText of a sheet.
func checkFlatRules(t *testing.T, sheet, want string) {
	t.Helper()
	if got := flatRulesText(t, sheet); got != want {
		t.Errorf("%s\n got %s\nwant %s", sheet, got, want)
	}
}

// TestBracedDeclarationValue checks which values holding a top-level `{}`
// block are valid for a standard property: the block has to be the whole
// value, and the value has to hold an arbitrary substitution function
// (ConsumeUnparsedValue's restricted_value, core/css/parser/
// css_variable_parser.cc:529-684 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// @supports tests the same declaration.
func TestBracedDeclarationValue(t *testing.T) {
	check := func(value, want string, supported bool) {
		t.Helper()
		if got := evaluateSupportsCondition("(color: "+value+")", nil); got != supported {
			t.Errorf("@supports (color: %s): %v, want %v", value, got, supported)
		}
		if got, want := flatRulesText(t, "p { color: red; color: "+value+"; width: 1px }"), "p{"+want+"}"; got != want {
			t.Errorf("rule body, color: %s\n got %s\nwant %s", value, got, want)
		}
		if got := declarationText(parseInlineDeclarations("color: red; color: "+value+"; width: 1px", nil)); got != want {
			t.Errorf("style attribute, color: %s\n got %s\nwant %s", value, got, want)
		}
	}

	valid := []string{
		"{ [ var(--a) ] }",
		"{var(--a)}",
		"{ var(--a); x }",
		"{ '}' var(--a) }",
		"{ url(}) var(--a) }",
		`{ \} var(--a) }`,
		`{ \{ var(--a) }`,
		"{ ! var(--a) }",
		"{ {} var(--a) }",
		"{ VAR(--a) }",
		"{ attr(x) }",
		"var(--a){}",
		"{}var(--a)",
		"([{;}] var(--a))",
		"[{ var(--a) ; }]",
		"var(--a, {})",
		"var(--a, x {} y)",
	}
	for _, value := range valid {
		stored := strings.ReplaceAll(value, "'", `"`)
		check(value, "color:"+stored+";width:1px", true)
		got := flatRulesText(t, "p { color: red; a { top: 0 } color: "+value+"}")
		if want := "p{color:red} :is(p) a{top:0} p{color:" + stored + "}"; got != want {
			t.Errorf("last in a rule body, color: %s\n got %s\nwant %s", value, got, want)
		}
	}

	invalid := []string{
		"{}",
		"red {}",
		"{} red",
		"var(--a) {}",
		"{} var(--a)",
		"{ [ var(--a) ] } ",
		"{var(--a)} x",
		"{var(--a)}{}",
		"{var(--a)} !important",
		"{var(--a)}!foo",
		"{var(--a)}!important x",
		"{ ; }",
		"{ 'var(--a)' }",
		"{ xvar(--a) }",
		"{ ) var(--a) }",
		"{ var(1px) }",
		"{ var(--a) var(1px) }",
		"{ var(--a) env(1px) }",
		"{ attr(1px) }",
		"calc(var(--a)) {}",
		"inherit {}",
		"{ 'x\n var(--a) }",
	}
	for _, value := range invalid {
		check(value, "color:red;width:1px", false)
	}
}

// TestSubstitutionFunctionArguments checks the arguments of the arbitrary
// substitution functions in a standard property's value, inside a `{}` block
// and outside one (ConsumeVariableReference, ConsumeEnvVariableReference,
// ConsumeAttributeReference, ConsumeIf and ConsumeCustomFunction,
// core/css/parser/css_variable_parser.cc:169-418 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 158's CSS.supports()
// gives these results.
func TestSubstitutionFunctionArguments(t *testing.T) {
	check := func(value string, valid bool) {
		t.Helper()
		for _, value := range []string{value, "{" + value + "}"} {
			want := "color:red"
			if valid {
				want = "color:" + value
			}
			if got := declarationText(parseInlineDeclarations("color: red; color: "+value, nil)); got != want {
				t.Errorf("color: %s\n got %s\nwant %s", value, got, want)
			}
		}
	}

	for _, tc := range []struct {
		function       string
		valid, invalid []string
	}{
		{"var",
			[]string{"--b", " --b ", "--b,", "--b, ", `--b,\;`, "--b,{;}", "--b,var(--c)"},
			[]string{"", "1px", "--", "--b c", "--b,;", "--b,!", "--b,]", "--b,var(1px)", "--b,'\n", "--b,url(a b)"}},
		{"env",
			[]string{"b", "b 1 2, 3", "b,"},
			[]string{"", "1px", "b 1.5", "b -1", "b c", "b,;"}},
		{"attr",
			[]string{"b", "b,", "b,1", "b px", "b px , 1", "b foo", "b %", "b number", "b raw-string",
				"b type(*)", "b type(<color>)", "b type( <length># | foo+ | <color> ) , 1"},
			[]string{"", "1px", "b,;", "b % ,1", "b number ", "b raw-string ,1", "b px px", "b 1px", "b foo(1)",
				"b type()", "b type(<url>)", "b type(<junk>)", "b type(inherit)", "b type(default)",
				"b type(<transform-list>+)", "b type(< length>)", "b type(<length> <color>)", "b type(<LENGTH>)",
				"b type(* c)"}},
		{"if",
			[]string{"media(print): 1", "media(junk junk): 1; else: 2;", "else:", "ELSE: 1", "(b): 1",
				"style(--b: c) and (media(print)): 1;"},
			[]string{"", "else", "b: 1", "else: 1; 2", "not media(print): !"}},
		{"--f",
			[]string{"", "1,2", "{a,b}", "{a},{ b }", "({})"},
			[]string{",", "1,", "1,,2", "{}", "{a} b", "a {b}", "--b:1", ";", "a!"}},
	} {
		for _, args := range tc.valid {
			check("var(--a) "+tc.function+"("+args+")", true)
		}
		for _, args := range tc.invalid {
			check("var(--a) "+tc.function+"("+args+")", false)
		}
	}

	for _, value := range []string{`\" var(1px)`, "var(--a) )", "var(--a) url(a b)", "foo(var(1px)) var(--a)"} {
		check(value, false)
	}
}

// TestEscapesAndURLsInValues checks that an escaped code point and an
// unquoted url() are one token each: no bracket, `;`, quote or `!` in them
// is syntax, and an escaped `important` is a priority
// (CSSTokenizer::ConsumeIdentLikeToken, core/css/parser/
// css_tokenizer.cc:374-389 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// css_parsing_utils::MaybeConsumeImportant, core/css/properties/
// css_parsing_utils.cc:10316-10341 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 158 keeps and drops the
// same declarations.
func TestEscapesAndURLsInValues(t *testing.T) {
	for style, want := range map[string]string{
		`color:red;color:var(--a) !\69mportant`:                 "color:var(--a)!",
		`color:red;color:{var(--a)}!impor\74 ant`:               "color:{var(--a)}!",
		`color:red;color:var(--a) !important!\69mportant`:       "color:red",
		`color:red;color:var(--a) \!`:                           `color:var(--a) \!`,
		`background-image:url({) var(--a);width:1px`:            "background-image:url({) var(--a);width:1px",
		`background-image:url([) var(--a) !important;width:1px`: "background-image:url([) var(--a)!;width:1px",
		`background-image:url([) var(--a`:                       "background-image:url([) var(--a)",
		`--x:url({)`:                                            "--x:url({)",
		`--x:1;--x:url({`:                                       "--x:url({)",
		`--x:1;--x:xurl({)`:                                     "--x:1",
		`--x:1;--x:a\;b`:                                        `--x:a\;b`,
		`--x:1;--x:\{`:                                          `--x:\{`,
		`--x:1;--x:a\"b`:                                        `--x:a\"b`,
		`--x:1;--x:\!`:                                          `--x:\!`,
		`color:red;color:\;var(--a)`:                            "color:red",
		`width:1px;width:calc({"var(--a)"})`:                    "width:1px",
		`content:"\!" '{'`:                                      `content:"!" "{"`,
		`--x:url(a\)`:                                           `--x:url(a\))`,
	} {
		if got := declarationText(parseInlineDeclarations(style, nil)); got != want {
			t.Errorf("%s\n got %s\nwant %s", style, got, want)
		}
	}
}

// TestURLTokensInRules checks that every scan of a sheet reads the brackets
// in an unquoted url() as part of its token, valid or bad, and those after
// any other name that ends in `url` as syntax (CSSTokenizer::
// ConsumeIdentLikeToken, core/css/parser/css_tokenizer.cc:374-389 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestURLTokensInRules(t *testing.T) {
	check := func(sheet, want string) {
		t.Helper()
		checkFlatRules(t, sheet, want)
	}

	for _, url := range []string{
		"url(a{b.png)", "url(a}b.png)", "url(a[b.png)", "URL(a{b.png)", "url( a{b.png )", `url(\){)`, `url("a{b.png")`,
		"url(a{b}.png)", "url(a/**/b.png)", "url(a/*b.png)", // no comment starts in a url token
	} {
		decl := "background-image:" + url
		check("p{"+decl+"} q{color:red}", "p{"+decl+"} q{color:red}")
		check("p{--x:"+url+";top:0} q{color:red}", "p{--x:"+url+";top:0} q{color:red}")
		check("p{"+decl+"} --> q{color:red}", "p{"+decl+"} q{color:red}") // the `-->` is at the top level
		check("p{q{"+decl+"}color:red}", ":is(p) q{"+decl+"} p{color:red}")
		check("@media all{p{"+decl+"}q{color:red}}", "p{"+decl+"} q{color:red}")
		check("@import "+url+"; q{color:red}", "q{color:red}")
		check("@supports not (foo:"+url+") {q{color:red}} p{top:0}", "q{color:red} p{top:0}")
		check("p "+url+" {top:0} q{color:red}", "q{color:red}")
		for _, prelude := range []string{"@media all", "@supports (color:red)", "@layer", "@container (width>0px)"} {
			check("p{"+prelude+"{"+decl+";}color:red;} q{top:0}", "p{"+decl+";color:red} q{top:0}")
		}
	}

	// A <bad-url-token> runs to its `)` too, and voids its declaration.
	for _, url := range []string{"url(a b{)", "url(a b{})", "url(a'{)", "url(a({)"} {
		check("p{color:red;color:"+url+";top:0} --> q{top:0}", "p{color:red;top:0} q{top:0}")
		check("p{--x:1;--x:"+url+";top:0} q{top:0}", "p{--x:1;top:0} q{top:0}")
		check("p "+url+" {top:0} q{color:red}", "q{color:red}")
		check("p{@media all{background-image:"+url+";}color:red;} q{top:0}", "p{color:red} q{top:0}")
	}

	// Each of these names only ends in `url`, so the `{` or `}` after its
	// `(` is syntax.
	for _, name := range []string{
		`\"url`, `\@url`, `\41 url`, `\\url`, `a\ url`, "#url", "@url", "1url", ".5url", "1e3url", "-url", "--url",
	} {
		check("p{color:red;foo:"+name+"({);top:1px}", "p{color:red}")
		check("p{color:red;foo:"+name+"(/*{*/);top:1px}", "p{color:red;top:1px}")
		check("p{color:red;foo:"+name+"(});top:1px} --> q{top:0}", "p{color:red;top:1px} q{top:0}")
		check("p{--x:1;--x:"+name+"({", "p{--x:"+unescapeCSS(name)+"({})}") // stored with its escapes resolved
		check("p "+name+"(}) {top:0} q{color:red}", "q{color:red}")
	}

	// Each of these ends in a name that is just `url`, which starts a
	// <url-token>.
	for _, name := range []string{
		`u\72l`, `u\72 l`, `\url`, "a url", `"a"url`, "1.url", "%url", "5%url", "+url", "-->url", "<!--url", "\\\nurl",
	} {
		check("p{color:red;foo:"+name+"({);top:1px}", "p{color:red;top:1px}")
	}
}

// TestCommentAfterColon checks that a comment right after a `:` leaves the
// pseudo-class or pseudo-element name right after it, as the tokenizer makes
// no token of a comment (CSSTokenizer::NextToken, core/css/parser/
// css_tokenizer.cc:204-213 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Whitespace there still voids the selector.
func TestCommentAfterColon(t *testing.T) {
	for sheet, want := range map[string]string{
		"a:/**/hover{top:0}":             "a:hover{top:0}",
		"a:/* x *//**/not(b){top:0}":     "a:not(b){top:0}",
		`a:/**/\hover{top:0}`:            `a:\hover{top:0}`,
		"a:hover,b:/* x */focus{top:0}":  "a:hover{top:0} b:focus{top:0}",
		"a:/**/:/**/before{top:0}":       "a{top:0}", // as a::before: Raw omits it
		"@media all{a:/**/hover{top:0}}": "a:hover{top:0}",
		"p{a:/**/hover{top:0}}":          ":is(p) a:hover{top:0}",
		"a:/**/ hover{top:0} q{top:0}":   "q{top:0}",
		"a: /**/hover{top:0} q{top:0}":   "q{top:0}",
		"p{top:/**/0}":                   "p{top:0}",
		`p{--x:a\:/**/b;--y:":/**/b"}`:   `p{--x:a\: b;--y:":/**/b"}`,
	} {
		checkFlatRules(t, sheet, want)
	}
}

// TestInvalidStandardValues checks values that are invalid for a standard
// property whatever its grammar: no grammar has a `{}` block or a closer of
// no block, and an escaped `!` is part of a name, `\!var(--a)` no var().
// Chrome 158 keeps and drops the same declarations.
func TestInvalidStandardValues(t *testing.T) {
	for _, property := range []string{"width", "color", "margin-top", "z-index", "text-align", "transform"} {
		check := func(value string, valid bool) {
			t.Helper()
			decl, want := property+":"+value, "p{top:1px}"
			if valid {
				want = "p{" + decl + ";top:1px}"
			}
			checkFlatRules(t, "p{"+decl+";top:1px}", want)
			if got := evaluateSupportsCondition("("+decl+")", nil); got != valid {
				t.Errorf("@supports (%s): %v, want %v", decl, got, valid)
			}
		}
		for _, value := range []string{
			"calc({1px})", "expression(function(){return 1}())", "foo([{}])", "foo(])", "foo(]!)",
			`\!`, `a\!b`, `\21 `, `1\!`, `\!(1px)`, `\!var(--a)`, `\21 var(--a)`, `foo(1) \!`,
		} {
			check(value, false)
		}
		for _, value := range []string{"calc({var(--a)})", "calc({1px}) attr(a)", `\! var(--a)`, `calc(\!) var(--a)`} {
			check(value, true)
		}
		// The `}` is in the unclosed block, so the rule runs on.
		for _, value := range []string{"(", "[", "({", "(1px", "foo(", "1px["} {
			checkFlatRules(t, "p{top:1px;"+property+":"+value+"}", "p{top:1px}")
		}
	}
}

// TestCDOAndCDCInValues checks that a name after `<!--` or `-->` does not
// start with its dashes: they are part of the <CDO-token> or <CDC-token>
// (CSSTokenizer::NextToken, core/css/parser/css_tokenizer.cc:194-201, and
// HyphenMinus, :89-103 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCDOAndCDCInValues(t *testing.T) {
	for _, value := range []string{"var(--a)<!--url({)", "var(--a)-->url({)", "var(--a) <!--url(a}b)"} {
		decl := "color:" + value
		if got := declarationText(parseInlineDeclarations(decl, nil)); got != decl {
			t.Errorf("style attribute\n got %s\nwant %s", got, decl)
		}
		sheet := "p{" + decl + ";--x:" + value + ";top:0} q{top:0}"
		checkFlatRules(t, sheet, sheet)
	}
}

// TestBackslashAtEndOfInput checks that a `\` that ends the input escapes
// U+FFFD (ConsumeEscape, core/css/parser/css_parser_idioms.cc:27-56 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not the token that closes what
// is still open.
func TestBackslashAtEndOfInput(t *testing.T) {
	for sheet, want := range map[string]string{
		`p{--x:url(a\`:           "p{--x:url(a\uFFFD)}",
		`p{--x:url(\`:            "p{--x:url(\uFFFD)}",
		`p{--x:url(a\\`:          `p{--x:url(a\\)}`,
		`p{--x:a\`:               "p{--x:a\uFFFD}",
		`p{--x:[\`:               "p{--x:[\uFFFD]}",
		`p{color:var(--a,url(a\`: "p{color:var(--a,url(a\uFFFD))}",
	} {
		checkFlatRules(t, sheet, want)
	}
}

// TestManyURLsParseInLinearTime guards the scans of a sheet against reading
// the text before each url( again: with this many of them that takes
// seconds, and a scan that reads each byte once takes some 50ms.
func TestManyURLsParseInLinearTime(t *testing.T) {
	const urls, limit = 40_000, 500 * time.Millisecond
	for _, url := range []string{"url({) ", `\"url(}) `, `\41 url() `, "url(a b{}) ", "url( "} {
		value := "/**/" + strings.Repeat(url, urls) // the comment gets StripComments to scan
		for _, sheet := range []string{
			"p{--x:" + value + "}", "p{--x:" + value, "p{@media all{--x:" + value + ";}color:red}", "@supports not (foo:" + value + ") {}",
		} {
			// The best of three, as another process may hold up one run.
			took := limit + 1
			for run := 0; run < 3 && took > limit; run++ {
				start := time.Now()
				mustParseSheet(t, sheet, nil)
				took = min(took, time.Since(start))
			}
			if took > limit {
				t.Fatalf("%d of %q in %.20s...: over %v", urls, url, sheet, limit)
			}
		}
	}
}

// TestBlockContents checks how a rule body divides into declarations and
// nested rules, and where parsing resumes after an invalid item
// (CSSParserImpl::ConsumeBlockContents, core/css/parser/
// css_parser_impl.cc:3035-3165 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBlockContents(t *testing.T) {
	for _, tc := range []struct{ name, sheet, want string }{
		// The declaration's end.
		{"block last in the body", "p{color:red;color:{var(--a)}}", "p{color:{var(--a)}}"},
		{"whitespace after the last block", "p{color:red;color:{var(--a)} }", "p{color:red}"},
		{"comments around the block", "p{color:red;color:/**/{/*}*/var(--a)}/**//**/;}", "p{color:{ var(--a)}}"},
		{"comment before a block", "p{color:red;color:var(--a)/**/{};}", "p{color:var(--a){}}"},
		{"important", "p{color:{var(--a)}!important}", "p{color:{var(--a)}!}"},
		{"spaces in important", "p{color:{var(--a)}/**/! important ;}", "p{color:{var(--a)}!}"},
		{"alias", "p{-webkit-transform:{ var(--a) }}", "p{transform:{ var(--a) }}"},
		{"case and escapes in the name", `p{C\6flor:{ var(--a) }}`, "p{color:{ var(--a) }}"},
		{"unknown property", "p{foo:{ var(--a) };width:1px}", "p{width:1px}"},

		// Resuming after an invalid declaration that holds a block.
		{"no semicolon after an empty block", "p{color:{} width:1px}", "p{width:1px}"},
		{"no semicolon after a block", "p{color:red;color:{var(--a)} width:1px; height:2px}", "p{color:red;width:1px;height:2px}"},
		{"nested rule after a block", "p{color:red;color:{var(--a)} a:hover{width:1px} height:2px}",
			"p{color:red} :is(p) a:hover{width:1px} p{height:2px}"},
		{"nested rule after a declaration", "p{color:{var(--a)}; a:hover{width:1px} height:2px}",
			"p{color:{var(--a)}} :is(p) a:hover{width:1px} p{height:2px}"},
		{"closer of no open block", "p{color:red;foo:({)};top:1px}", "p{color:red}"},
		{"closer of no open block, in brackets", "p{color:red;foo:[{]};top:1px}", "p{color:red}"},
		{"closer of an outer block", "p{color:red;foo:({)});top:1px} q{top:0}", "p{color:red;top:1px} q{top:0}"},
		{"invalid declaration before a nested rule", "p{width:12 .a{top:0} height:2px}", "p{height:2px}"},

		// Nested rules that start as a declaration does.
		{"type and pseudo-class", "p{a:hover{top:0} height:2px}", ":is(p) a:hover{top:0} p{height:2px}"},
		{"functional pseudo-class", "p{div:is(.x) {top:0} height:2px}", ":is(p) div:is(.x){top:0} p{height:2px}"},
		{"property name as type", "p{color:hover{width:var(--a)} height:2px}", ":is(p) color:hover{width:var(--a)} p{height:2px}"},
		{"brace in an attribute", "p{[a='{']{top:0} height:2px}", ":is(p) [a='{']{top:0} p{height:2px}"},
		{"custom property name with no colon", "p{--x .a{top:0} height:2px}", ":is(p) --x .a{top:0} p{height:2px}"},

		// Custom properties take any block.
		{"custom property", "p{--x: { a; b };--y: a {b} c;height:2px}", "p{--x:{ a; b };--y:a {b} c;height:2px}"},
		{"custom property like a selector", "p{--x:hover {width:1px} height: 2px; width: 3px}",
			"p{--x:hover {width:1px} height: 2px;width:3px}"},

		// Items that are neither.
		{"no prelude", "p{{top:0} height:2px}", "p{height:2px}"},
		{"no colon", "p{width 12 {top:0} height:2px}", "p{height:2px}"},
		{"function first", "p{f(x) {width:1px} height:2px;width:3px}", "p{width:3px}"},
		{"semicolon in a prelude's block", "p{a[b;c] {top:0} height:2px}", "p{height:2px}"},
		{"stray closer", "p{) a{top:0} height:2px}", "p{height:2px}"},
		{"unknown at-rule", "p{@foo {top:0} height:2px}", "p{height:2px}"},
		{"at-rule statement", "p{@foo a:b;height:2px}", "p{height:2px}"},

		// End of input closes every block.
		{"unclosed value", "p{color:red;color:{ var(--a) ", "p{color:{ var(--a) }}"},
		{"unclosed value, two blocks", "p{color:red;color:{ [ var(--a) ", "p{color:{ [ var(--a) ]}}"},
		{"unclosed value, no reference", "p{color:red;color:{ ", "p{color:red}"},
		{"unclosed nested rule", "p{color:red;a{width:1px", "p{color:red} :is(p) a{width:1px}"},
		{"unclosed prelude", "p{color:red;a:hover", "p{color:red}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := flatRulesText(t, tc.sheet); got != tc.want {
				t.Errorf("%s\n got %s\nwant %s", tc.sheet, got, tc.want)
			}
		})
	}
}

// TestNestedGroupRuleContents checks that a group rule in a style rule
// keeps its declarations and nested rules in source order
// (CSSParserImpl::ConsumeRuleListOrNestedDeclarationList, core/css/parser/
// css_parser_impl.cc:3174-3219 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// while one directly in @scope holds a plain rule list.
func TestNestedGroupRuleContents(t *testing.T) {
	const inner = "color:{ var(--a) };width:1px;a:hover{top:0} height:2px"
	const want = "p{color:{ var(--a) };width:1px} :is(p) a:hover{top:0} p{height:2px}"
	for prelude, inGroup := range map[string]func(Rule) bool{
		"@media all":        func(r Rule) bool { return len(r.MediaQueries) == 1 },
		"@supports (top:0)": func(Rule) bool { return true }, // evaluated at parse time
		"@layer x":          func(r Rule) bool { return r.LayerName == "x" },
	} {
		rules := mustParseSheet(t, "p{"+prelude+"{"+inner+"}}", nil).Rules
		if got := describeRules(rules); got != want {
			t.Errorf("%s\n got %s\nwant %s", prelude, got, want)
		}
		for _, rule := range rules {
			if !inGroup(rule) {
				t.Errorf("%s: rule %s left its group", prelude, rule.Selector.Raw)
			}
		}
	}
	for _, body := range []string{"color:red;b{top:0}", "color:{var(--a)};b{top:0}", "--x:hover{top:0}"} {
		sheet := "@scope (.a){@media all{" + body + " c{top:1px}}}"
		if got, want := flatRulesText(t, sheet), "*|*& c{top:1px}"; got != want {
			t.Errorf("%s\n got %s\nwant %s", sheet, got, want)
		}
	}
}

// TestDeclarationListBlocks checks the blocks that hold declarations only:
// an item that looks like a nested rule runs to its `;`.
func TestDeclarationListBlocks(t *testing.T) {
	for style, want := range map[string]string{
		"color:{var(--a)} width:1px;height:2px": "height:2px",
		"a:hover{top:0} width:1px;height:2px":   "height:2px",
		"color:red;color:{ [ var(--a)":          "color:{ [ var(--a)]}",
	} {
		if got := declarationText(parseInlineDeclarations(style, nil)); got != want {
			t.Errorf("style=%q\n got %s\nwant %s", style, got, want)
		}
	}
	sheet := mustParseSheet(t, "@keyframes k{from{color:{ var(--a) };a{b:c} width:1px;height:2px}}", nil)
	got := sheet.Keyframes["k"][0].Declarations
	if want := map[string]string{"color": "{ var(--a) }", "height": "2px"}; !maps.Equal(got, want) {
		t.Errorf("keyframe\n got %v\nwant %v", got, want)
	}
}

// TestBracedValueInvalidAtComputedValueTime checks that a valid braced value is
// invalid at computed-value time, whether or not its variable is defined,
// so the inherited color wins over the earlier declaration.
func TestBracedValueInvalidAtComputedValueTime(t *testing.T) {
	for _, declarations := range []string{
		"color:red;color:{ [ var(--a) ] }",
		"--a:red;color:red;color:{ var(--a) }",
		"--a:red;color:red;color:{var(--a)}!important",
	} {
		src := "<style>div{color:green} p{" + declarations + "}</style><div><p id=t>x</p></div>"
		if got := colorOf(t, cascadeHTML(t, src, nil), "t"); got != "green" {
			t.Errorf("p{%s}: color %q, want the inherited green", declarations, got)
		}
	}
}

// TestDeclarationIsNoSelector checks that the text of a declaration, which
// ConsumeBlockContents retries as a nested rule's prelude, is no selector:
// it has a token no selector takes, or a `:` without its pseudo-class name
// right after it (CSSSelectorParser::ConsumeSimpleSelector and
// ConsumePseudo, core/css/parser/css_selector_parser.cc:1416-1436 and
// :1586-1600 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDeclarationIsNoSelector(t *testing.T) {
	for _, sel := range []string{
		"width 12", "width:12 .a", "width: 12px", "a 50%", ".5 a", "color: a", "color:", "color: :hover",
		"color:red!x", "a % b", "a $ b", "a = b", "a / b", "a < b", "a @x b", "a 'x' b", "a url(x)", "a:url(x)", "a f(x)", "a (b)",
	} {
		if isValidSelector(sel) {
			t.Errorf("%q is a valid selector", sel)
		}
	}
	for _, sel := range []string{
		`.\31 2 a`, `#a1`, ".a-1", ".a1:hover", "a::before", "a:nth-child(2n + 1)", "[a='1'] b", "a:lang(de)", `a:\68over`,
		"*|a", "|a", "&.b", "a>b+c~d", "a:is(1, .b)", "\u00e9 b",
	} {
		if !isValidSelector(sel) {
			t.Errorf("%q is not a valid selector", sel)
		}
	}
}

// TestCustomPropertyIsNoRule checks that a style rule starting as a custom
// property's declaration is no rule of the sheet, in the cascade or the
// CSSOM (TestInsertRuleErrors has insertRule). The type selector `--x` with a
// nested `&:hover` is one.
func TestCustomPropertyIsNoRule(t *testing.T) {
	nested := flatRulesText(t, "--x{&:hover{top:0}} @media all{--x{&:hover{top:1px}}} @layer{--x{&:hover{top:2px}}}")
	if want := ":is(--x):hover{top:0;top:1px;top:2px}"; nested != want {
		t.Errorf("nested rules\n got %s\nwant %s", nested, want)
	}

	sheet := mustParseSheet(t, "--x:hover{top:0} a{top:1px} @media all{--x:hover{top:0} b{top:1px}}", nil)
	if got, want := describeRules(sheet.Rules), "a{top:1px} b{top:1px}"; got != want {
		t.Errorf("rules\n got %s\nwant %s", got, want)
	}
	if len(sheet.RuleTexts) != 2 {
		t.Errorf("%d top-level rules, want 2: %q", len(sheet.RuleTexts), sheet.RuleTexts)
	}
}
