package url

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// NewKURL and NewKURLWithBase give, for every parse case of
// testdata/kurl_chrome159.json, the URL Chrome 159's new URL(url[, base])
// gives, and no valid URL where that throws. The origin is not a KURL's to
// tell (SecurityOrigin's), and the table's setter cases go through script's
// URL class: pkg/js's TestURLMatchesChrome159 checks both.
func TestKURLMatchesChrome159(t *testing.T) {
	data, err := os.ReadFile("testdata/kurl_chrome159.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Parse []struct {
			URL   string
			Base  *string
			Want  map[string]string
			Error string
		}
	}
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Parse) == 0 {
		t.Fatal("no parse cases")
	}
	for _, c := range table.Parse {
		what, u := strconv.Quote(c.URL), KURL{}
		if c.Base == nil {
			u = NewKURL(c.URL)
		} else {
			what += " against " + strconv.Quote(*c.Base)
			if base := NewKURL(*c.Base); base.IsValid() {
				u = NewKURLWithBase(base, c.URL)
			}
		}
		if c.Error != "" {
			if u.IsValid() {
				t.Errorf("%s: valid, %q; Chrome 159 throws", what, u.GetString())
			}
			continue
		}
		if !u.IsValid() {
			t.Errorf("%s: not valid (%q); Chrome 159 has %q", what, u.GetString(), c.Want["href"])
			continue
		}
		host, port := u.Host(), ""
		if u.HasPort() {
			port = strconv.Itoa(int(u.Port()))
			host += ":" + port
		}
		for name, got := range map[string]string{
			"href":     u.GetString(),
			"protocol": u.Protocol() + ":",
			"username": u.User(),
			"password": u.Pass(),
			"host":     host,
			"hostname": u.Host(),
			"port":     port,
			"pathname": u.GetPath(),
			"search":   u.QueryWithLeadingQuestionMark(),
			"hash":     u.FragmentIdentifierWithLeadingNumberSign(),
		} {
			if want := c.Want[name]; got != want {
				t.Errorf("%s: %s = %q, Chrome 159 has %q", what, name, got, want)
			}
		}
	}
}

// What Location and the image loader ask a KURL besides its parts
// (KURL::StrippedForUseAsHref, BlankUrl, KURL::RemoveFragmentIdentifier and
// EqualIgnoringFragmentIdentifier, platform/weborigin/kurl.cc:159, :181,
// :738, :825 @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestKURLFragmentAndHrefHelpers(t *testing.T) {
	for url, want := range map[string]string{
		"http://user:pw@h.test/p?q#f": "http://h.test/p?q#f",
		"http://user@h.test/":         "http://h.test/",
		"http://h.test/p#f":           "http://h.test/p#f",
	} {
		if got := NewKURL(url).StrippedForUseAsHref(); got != want {
			t.Errorf("StrippedForUseAsHref of %q = %q, want %q", url, got, want)
		}
	}
	for url, want := range map[string]string{
		"http://h.test/p?q#f": "http://h.test/p?q",
		"http://h.test/p#":    "http://h.test/p",
		"http://h.test/p":     "http://h.test/p",
		"data:text/plain,a#b": "data:text/plain,a",
	} {
		u := NewKURL(url)
		u.RemoveFragmentIdentifier()
		if got := u.GetString(); got != want || u.HasFragmentIdentifier() {
			t.Errorf("%q without its fragment = %q (has one: %v), want %q", url, got, u.HasFragmentIdentifier(), want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"http://h.test/p#a", "http://h.test/p#b", true},
		{"http://h.test/p", "http://h.test/p#", true},
		{"http://h.test/p?q#a", "http://h.test/p#a", false},
		{"http://h.test/p#a", "http://h.test/q#a", false},
	} {
		if got := EqualIgnoringFragmentIdentifier(NewKURL(c.a), NewKURL(c.b)); got != c.want {
			t.Errorf("EqualIgnoringFragmentIdentifier(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	if blank := BlankURL(); !blank.IsValid() || blank.GetString() != "about:blank" {
		t.Errorf("BlankURL() = %q, valid %v; want about:blank", blank.GetString(), blank.IsValid())
	}
}

// In Chrome 159 the document of an <iframe> with a src that is about:blank here
// is empty and has the origin of the page.
func TestIsAboutBlankURL(t *testing.T) {
	for url, want := range map[string]bool{
		"about:blank":          true,
		"about:Blank":          true,
		"ABOUT:blank?q#x":      true,
		"about:blank/":         true,
		"about:blankx":         false,
		AboutSrcdocURL:         false,
		"http://a.test/blank":  false,
		"data:text/html,about": false,
		"blank":                false,
		"":                     false,
	} {
		if got := NewKURL(url).IsAboutBlankURL(); got != want {
			t.Errorf("NewKURL(%q).IsAboutBlankURL() = %v, want %v", url, got, want)
		}
	}
}

// TestProtocolIs: the function ProtocolIs (platform/weborigin/kurl.cc:880 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) answers as the scheme of the
// parsed URL does where the URL is valid, and for a text that is no URL
// too.
func TestProtocolIs(t *testing.T) {
	for _, tc := range []struct {
		url, protocol string
		want          bool
	}{
		{"data:text/plain,x", "data", true},
		{"DATA:,x", "data", true},
		{" \n\tda\tta:,x", "data", true},
		{"blob:https://a.test/1", "blob", true},
		{"blob:https://a.test/1", "https", false},
		{"https://a.test/", "http", false},
		{"http://a.test/", "https", false},
		{"data", "data", false},
		{"/data:x", "data", false},
		{"dat/a:x", "data", false},
		{":x", "data", false},
		{"", "data", false},
		{"x data:,x", "data", false},
	} {
		if got := ProtocolIs(tc.url, tc.protocol); got != tc.want {
			t.Errorf("ProtocolIs(%q, %q) = %v, want %v", tc.url, tc.protocol, got, tc.want)
		}
		if u := NewKURL(tc.url); u.IsValid() && u.ProtocolIs(tc.protocol) != tc.want {
			t.Errorf("NewKURL(%q).ProtocolIs(%q) = %v, want %v", tc.url, tc.protocol, !tc.want, tc.want)
		}
	}
}

// TestHyphenSources checks hyphenSources against the mapping: a rune that
// maps to text with a hyphen and is not listed would let hasInvalidACELabel
// miss a label that begins with "xn--".
func TestHyphenSources(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		mapped, _ := idnMapping.ToUnicode(string(r))
		if strings.Contains(mapped, "-") != strings.ContainsRune(hyphenSources, r) {
			t.Errorf("U+%04X maps to %q: hyphenSources is %q", r, mapped, hyphenSources)
		}
	}
}
