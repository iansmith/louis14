package css

import (
	"fmt"
	"testing"
)

// white-space and text-wrap are shorthands, as in Blink: white-space sets
// white-space-collapse and text-wrap-mode, text-wrap sets text-wrap-mode and
// text-wrap-style (css_properties.json5:8261 and :8285 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The values are those of WPT
// css/css-text/parsing/{white-space,white-space-shorthand,text-wrap}*.

// wrapping is what the three longhands compute to, and what the two
// shorthands are read as.
type wrapping struct {
	collapse   WhiteSpaceCollapse
	mode       TextWrapMode
	style      TextWrapStyle
	whiteSpace WhiteSpace
	textWrap   string
}

func wrappingOf(s *Style) wrapping {
	return wrapping{s.GetWhiteSpaceCollapse(), s.GetTextWrapMode(), s.GetTextWrapStyle(), s.GetWhiteSpace(), s.GetTextWrap()}
}

var (
	wsNormal      = wrapping{"collapse", "wrap", "auto", WhiteSpaceNormal, "normal"}
	wsNowrap      = wrapping{"collapse", "nowrap", "auto", WhiteSpaceNowrap, "nowrap"}
	wsPre         = wrapping{"preserve", "nowrap", "auto", WhiteSpacePre, "nowrap"}
	wsPreWrap     = wrapping{"preserve", "wrap", "auto", WhiteSpacePreWrap, "normal"}
	wsPreLine     = wrapping{"preserve-breaks", "wrap", "auto", WhiteSpacePreLine, "normal"}
	wsBreakSpaces = wrapping{"break-spaces", "wrap", "auto", WhiteSpaceBreakSpaces, "normal"}
	// preserve-breaks and break-spaces beside nowrap have no white-space
	// keyword: GetWhiteSpace keeps the collapsing, GetTextWrap the wrapping.
	wsPreLineNowrap     = wrapping{"preserve-breaks", "nowrap", "auto", WhiteSpacePreLine, "nowrap"}
	wsBreakSpacesNowrap = wrapping{"break-spaces", "nowrap", "auto", WhiteSpaceBreakSpaces, "nowrap"}

	// The same beside another text-wrap-style.
	wsNormalBalance  = wrapping{"collapse", "wrap", "balance", WhiteSpaceNormal, "balance"}
	wsNowrapBalance  = wrapping{"collapse", "nowrap", "balance", WhiteSpaceNowrap, "nowrap"}
	wsPreBalance     = wrapping{"preserve", "nowrap", "balance", WhiteSpacePre, "nowrap"}
	wsPreWrapBalance = wrapping{"preserve", "wrap", "balance", WhiteSpacePreWrap, "balance"}
)

// computedShorthand is what getComputedStyle reads: pkg/js looks shorthands
// up in the Properties map, so the cascade has to write them there.
func computedShorthand(s *Style, property string) string {
	return s.Properties[property]
}

func TestWhiteSpaceShorthand(t *testing.T) {
	for declared, tc := range map[string]struct {
		want       wrapping
		serialized string
	}{
		"normal":                 {wsNormal, "normal"},
		"nowrap":                 {wsNowrap, "nowrap"},
		"pre":                    {wsPre, "pre"},
		"PRE-WRAP":               {wsPreWrap, "pre-wrap"},
		"pre-line":               {wsPreLine, "pre-line"},
		"break-spaces":           {wsBreakSpaces, "break-spaces"},
		"collapse":               {wsNormal, "normal"},
		"wrap":                   {wsNormal, "normal"},
		"collapse wrap":          {wsNormal, "normal"},
		"collapse nowrap":        {wsNowrap, "nowrap"},
		"preserve":               {wsPreWrap, "pre-wrap"},
		"preserve wrap":          {wsPreWrap, "pre-wrap"},
		"preserve nowrap":        {wsPre, "pre"},
		"nowrap preserve":        {wsPre, "pre"},
		"wrap break-spaces":      {wsBreakSpaces, "break-spaces"},
		"preserve-breaks":        {wsPreLine, "pre-line"},
		"preserve-breaks nowrap": {wsPreLineNowrap, "preserve-breaks nowrap"},
		"nowrap preserve-breaks": {wsPreLineNowrap, "preserve-breaks nowrap"},
		"break-spaces nowrap":    {wsBreakSpacesNowrap, "break-spaces nowrap"},
	} {
		t.Run(declared, func(t *testing.T) {
			st := textPropertyStyle(t, "white-space", declared)
			if got := wrappingOf(st); got != tc.want {
				t.Errorf("computed %+v, want %+v", got, tc.want)
			}
			if got := computedShorthand(st, "white-space"); got != tc.serialized {
				t.Errorf("computed white-space %q, want %q", got, tc.serialized)
			}
			// Callers of Get compare the string with the keywords (pkg/layout),
			// so it is GetWhiteSpace's also where none names both longhands.
			if got, ok := st.Get("white-space"); !ok || got != string(tc.want.whiteSpace) {
				t.Errorf("Get(white-space) = %q, %t, want %q", got, ok, tc.want.whiteSpace)
			}
			declarations := parseDeclarations("white-space: " + declared)
			if got, _ := declarations.Value("white-space"); got != tc.serialized {
				t.Errorf("serialized %q, want %q", got, tc.serialized)
			}
		})
	}
	for _, declared := range []string{
		"auto", "normal pre", "nowrap pre-wrap", "pre-line break-spaces", "wrap pre",
		"wrap nowrap", "collapse preserve", "balance", "pretty", "collapse balance",
		"preserve balance",
	} {
		t.Run("invalid "+declared, func(t *testing.T) {
			st := textPropertyStyle(t, "white-space", "pre-wrap; white-space: "+declared)
			if got := wrappingOf(st); got != wsPreWrap {
				t.Errorf("computed %+v, want %+v", got, wsPreWrap)
			}
		})
	}
}

func TestTextWrapShorthand(t *testing.T) {
	for declared, tc := range map[string]struct {
		mode       TextWrapMode
		style      TextWrapStyle
		serialized string
		// textWrap is GetTextWrap(), which its callers ask whether lines
		// wrap and whether they are balanced.
		textWrap string
	}{
		"wrap":           {"wrap", "auto", "wrap", "normal"},
		"nowrap":         {"nowrap", "auto", "nowrap", "nowrap"},
		"auto":           {"wrap", "auto", "wrap", "normal"},
		"balance":        {"wrap", "balance", "balance", "balance"},
		"Stable":         {"wrap", "stable", "stable", "stable"},
		"pretty":         {"wrap", "pretty", "pretty", "pretty"},
		"wrap auto":      {"wrap", "auto", "wrap", "normal"},
		"wrap balance":   {"wrap", "balance", "balance", "balance"},
		"stable wrap":    {"wrap", "stable", "stable", "stable"},
		"auto nowrap":    {"nowrap", "auto", "nowrap", "nowrap"},
		"nowrap balance": {"nowrap", "balance", "nowrap balance", "nowrap"},
		"stable nowrap":  {"nowrap", "stable", "nowrap stable", "nowrap"},
	} {
		t.Run(declared, func(t *testing.T) {
			st := textPropertyStyle(t, "text-wrap", declared)
			if mode, style := st.GetTextWrapMode(), st.GetTextWrapStyle(); mode != tc.mode || style != tc.style {
				t.Errorf("computed %s %s, want %s %s", mode, style, tc.mode, tc.style)
			}
			if got := st.GetTextWrap(); got != tc.textWrap {
				t.Errorf("GetTextWrap() = %q, want %q", got, tc.textWrap)
			}
			if got := computedShorthand(st, "text-wrap"); got != tc.serialized {
				t.Errorf("computed text-wrap %q, want %q", got, tc.serialized)
			}
			declarations := parseDeclarations("text-wrap: " + declared)
			if got, _ := declarations.Value("text-wrap"); got != tc.serialized {
				t.Errorf("serialized %q, want %q", got, tc.serialized)
			}
		})
	}
	for _, declared := range []string{
		"normal", "none", "wrap nowrap", "pretty balance", "balance stable",
		"stable pretty", "delicious wrap", "5px",
	} {
		t.Run("invalid "+declared, func(t *testing.T) {
			st := textPropertyStyle(t, "text-wrap", "nowrap balance; text-wrap: "+declared)
			if mode, style := st.GetTextWrapMode(), st.GetTextWrapStyle(); mode != "nowrap" || style != "balance" {
				t.Errorf("computed %s %s, want nowrap balance", mode, style)
			}
		})
	}
}

// A shorthand and its longhands cascade as declarations of the longhands, so
// the later one wins in either direction.
func TestWhiteSpaceLaterDeclarationWins(t *testing.T) {
	for declared, want := range map[string]wrapping{
		"white-space: pre; text-wrap-mode: wrap":                wsPreWrapBalance,
		"text-wrap-mode: wrap; white-space: pre":                wsPreBalance,
		"white-space: pre-wrap; white-space-collapse: collapse": wsNormalBalance,
		"white-space-collapse: collapse; white-space: pre-wrap": wsPreWrapBalance,
		"white-space: nowrap":                                   wsNowrapBalance,
		"white-space: nowrap; text-wrap: balance":               wsNormalBalance,
		"text-wrap-mode: nowrap; text-wrap: auto":               wsNormal,
		"white-space: pre; text-wrap: stable":                   {"preserve", "wrap", "stable", WhiteSpacePreWrap, "stable"},
	} {
		t.Run(declared, func(t *testing.T) {
			// white-space leaves text-wrap-style alone: the parent's balance
			// stays unless text-wrap replaces it.
			styles := cascadeHTML(t, fmt.Sprintf(
				`<div style="text-wrap-style: balance"><p id="attr" style="%s">x</p></div>`, declared), nil)
			if got := wrappingOf(styleByID(t, styles, "attr")); got != want {
				t.Errorf("computed %+v, want %+v", got, want)
			}
		})
	}
	styles := cascadeHTML(t, `<style>.a { white-space: pre } #t { text-wrap-mode: wrap }
		.a { white-space-collapse: preserve-breaks }</style><div id="t" class="a">x</div>`, nil)
	if got := wrappingOf(styleByID(t, styles, "t")); got != wsPreLine {
		t.Errorf("across rules: computed %+v, want %+v", got, wsPreLine)
	}
}

// The longhands inherit one by one, and the CSS-wide keywords on a shorthand
// reach both.
func TestWhiteSpaceInheritance(t *testing.T) {
	styles := cascadeHTML(t, `<div style="white-space: pre">
		<p id="plain">x</p>
		<p id="mode" style="text-wrap-mode: wrap">x</p>
		<p id="collapse" style="white-space-collapse: collapse">x</p>
		<p id="initial" style="white-space: initial">x</p>
		<p id="unset" style="white-space: unset">x</p>
		<p id="inherit" style="white-space: nowrap; white-space: inherit">x</p>
		<p id="textwrap" style="text-wrap: initial">x</p></div>
		<div id="bare">x</div>`, nil)
	for id, want := range map[string]wrapping{
		"plain": wsPre, "mode": wsPreWrap, "collapse": wsNowrap, "initial": wsNormal,
		"unset": wsPre, "inherit": wsPre, "textwrap": wsPreWrap, "bare": wsNormal,
	} {
		if got := wrappingOf(styleByID(t, styles, id)); got != want {
			t.Errorf("%s: computed %+v, want %+v", id, got, want)
		}
	}
	for id, want := range map[string]string{"plain": "pre", "mode": "pre-wrap", "initial": "normal"} {
		if got := computedShorthand(styleByID(t, styles, id), "white-space"); got != want {
			t.Errorf("%s: computed white-space %q, want %q", id, got, want)
		}
	}
	for _, property := range []string{"white-space", "text-wrap"} {
		if !isSupportedCSSProperty(property) {
			t.Errorf("%s is not a supported property", property)
		}
	}
}

// A shorthand holding var() is substituted and parsed at computed-value time,
// and takes part in the cascade where it is declared.
func TestWhiteSpaceFromVar(t *testing.T) {
	styles := cascadeHTML(t, `<div style="white-space: pre; --pre: pre; --bad: bogus; --wrap: nowrap">
		<p id="good" style="--v: preserve nowrap; white-space: var(--v)">x</p>
		<p id="part" style="white-space: var(--wrap) preserve-breaks">x</p>
		<p id="overridden" style="white-space: var(--pre); text-wrap-mode: wrap">x</p>
		<p id="bad" style="white-space: normal; white-space: var(--bad)">x</p>
		<p id="textwrap" style="text-wrap: var(--wrap) balance">x</p></div>`, nil)
	for id, want := range map[string]wrapping{
		"good":       wsPre,
		"part":       wsPreLineNowrap,
		"overridden": wsPreWrap,
		"bad":        wsPre,
		"textwrap":   wsPreBalance,
	} {
		if got := wrappingOf(styleByID(t, styles, id)); got != want {
			t.Errorf("%s: computed %+v, want %+v", id, got, want)
		}
	}
	if got, _ := parseDeclarations("white-space: var(--v)").Value("white-space"); got != "var(--v)" {
		t.Errorf("serialized %q, want var(--v)", got)
	}
}

func TestWhiteSpaceSerialization(t *testing.T) {
	for declared, want := range map[string][2]string{
		"white-space: inherit":              {"inherit", ""},
		"text-wrap: unset":                  {"", "unset"},
		"white-space-collapse: preserve":    {"", ""},
		"text-wrap-mode: nowrap":            {"", ""},
		"white-space: pre; text-wrap: wrap": {"pre-wrap", "wrap"},
	} {
		declarations := parseDeclarations(declared)
		whiteSpace, _ := declarations.Value("white-space")
		textWrap, _ := declarations.Value("text-wrap")
		if got := [2]string{whiteSpace, textWrap}; got != want {
			t.Errorf("%s: white-space and text-wrap serialize as %q, want %q", declared, got, want)
		}
	}
}

// Set on a shorthand sets its longhands, for the styles built in Go.
func TestWhiteSpaceSet(t *testing.T) {
	st := NewStyle()
	if _, ok := st.Get("white-space"); ok {
		t.Error("an empty style has a white-space")
	}
	st.Set("white-space", "pre")
	if got := wrappingOf(st); got != wsPre {
		t.Errorf("computed %+v, want %+v", got, wsPre)
	}
	if got, _ := st.Get("text-wrap-mode"); got != "nowrap" {
		t.Errorf("text-wrap-mode = %q, want nowrap", got)
	}
}

// The user agent's white-space on <pre> is a declaration of both longhands,
// so an author's longhand overrides one of them.
func TestWhiteSpaceOverridesUserAgent(t *testing.T) {
	styles := cascadeHTML(t, `<style>pre { text-wrap-mode: wrap }</style><pre id="t">x</pre>`, nil)
	if got := wrappingOf(styleByID(t, styles, "t")); got != wsPreWrap {
		t.Errorf("computed %+v, want %+v", got, wsPreWrap)
	}
}
