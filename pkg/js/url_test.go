package js

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// urlSnapshot is the attributes of a URL object, or the exception making or
// changing it threw.
type urlSnapshot struct {
	Want  map[string]string `json:"want"`
	Error string            `json:"error"`
}

// chromeURLTable is ../url/testdata/kurl_chrome159.json: what Chrome 159
// answers for new URL(url[, base]) and for the setters.
type chromeURLTable struct {
	Parse []struct {
		URL  string  `json:"url"`
		Base *string `json:"base"`
		urlSnapshot
	} `json:"parse"`
	Set []struct {
		URL      string `json:"url"`
		Property string `json:"property"`
		Value    string `json:"value"`
		urlSnapshot
	} `json:"set"`
}

// new URL(url[, base]) and the setters of URL answer as in Chrome 159 for
// every case of the table: the constructor (URL::Create and URL::URL,
// core/url/url.cc:45,50,61 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// DOMURL::Create and DOMURL::DOMURL, core/url/dom_url.cc:42,48,60 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the getters of
// UrlUtilsReadOnly (core/url/url_utils_read_only.cc:35-74 @ feb46ee8;
// DOMURLUtilsReadOnly, core/url/dom_url_utils_read_only.cc:34-68 @
// a9f50e52) and the setters of UrlUtils (core/url/url_utils.cc:36-164 @
// feb46ee8; DOMURLUtils, core/url/dom_url_utils.cc:36-147 @ a9f50e52).
func TestURLMatchesChrome159(t *testing.T) {
	data, err := os.ReadFile("../url/testdata/kurl_chrome159.json")
	if err != nil {
		t.Fatal(err)
	}
	var table chromeURLTable
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	doc := parseHTML(t, "")
	doc.Scripts = append(doc.Scripts, "var table = "+string(data)+`;
		function snapshot(run) {
			try {
				var u = run(), want = {};
				["href", "origin", "protocol", "username", "password", "host", "hostname", "port", "pathname", "search", "hash"]
					.forEach(function(name) { want[name] = u[name]; });
				return {want: want};
			} catch (e) {
				return {error: String(e)};
			}
		}
		var __result = JSON.stringify({
			parse: table.parse.map(function(c) {
				return snapshot(function() { return c.base === null ? new URL(c.url) : new URL(c.url, c.base); });
			}),
			set: table.set.map(function(c) {
				return snapshot(function() { var u = new URL(c.url); u[c.property] = c.value; return u; });
			}),
		});
	`)
	engine := New()
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	var got struct{ Parse, Set []urlSnapshot }
	if err := json.Unmarshal([]byte(engine.vm.Get("__result").String()), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Parse) != len(table.Parse) || len(got.Set) != len(table.Set) {
		t.Fatalf("%d parse and %d set results, want %d and %d", len(got.Parse), len(got.Set), len(table.Parse), len(table.Set))
	}
	check := func(what string, got, want urlSnapshot) {
		if got.Error != want.Error {
			t.Errorf("%s: threw %q, Chrome 159 %q", what, got.Error, want.Error)
			return
		}
		for name, w := range want.Want {
			if g := got.Want[name]; g != w {
				t.Errorf("%s: %s = %q, Chrome 159 has %q", what, name, g, w)
			}
		}
		if len(got.Want) != len(want.Want) {
			t.Errorf("%s: attributes %v, Chrome 159 has %v", what, got.Want, want.Want)
		}
	}
	for i, c := range table.Parse {
		what := fmt.Sprintf("new URL(%q)", c.URL)
		if c.Base != nil {
			what = fmt.Sprintf("new URL(%q, %q)", c.URL, *c.Base)
		}
		check(what, got.Parse[i], c.urlSnapshot)
	}
	for i, c := range table.Set {
		check(fmt.Sprintf("new URL(%q).%s = %q", c.URL, c.Property, c.Value), got.Set[i], c.urlSnapshot)
	}
}

// The URL interface object, its statics and its stringifier are Chrome
// 159's (core/url/url.idl:29-52 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :30-53 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): URL.parse and
// URL.canParse (url.cc:86-113 @ feb46ee8; DOMURL::parse and canParse,
// dom_url.cc:85-112 @ a9f50e52), the href setter that throws (URL::setHref,
// url.cc:118; DOMURL::setHref, dom_url.cc:117), toJSON, and webkitURL as
// its legacy alias.
func TestURLInterface(t *testing.T) { runChrome159Scenario(t, "url_statics") }

// A Symbol given for a string argument, attribute or dictionary member of
// URL, Location, Blob, FileReader and fetch throws a TypeError: the
// conversion is V8's ToString (NativeValueTraits<IDLStringBase>::NativeValue
// and <IDLByteStringBase>, bindings/core/v8/native_value_traits_impl.h:392
// and :325 @ feb46ee8, :411 and :344 @ a9f50e52).
func TestSymbolIsNoString(t *testing.T) { runChrome159Scenario(t, "symbol_to_string") }

// An object that does not become a string or a number is a TypeError that says
// where the conversion was. What script throws in it is not changed (LOU-1623).
func TestObjectThatIsNoPrimitive(t *testing.T) { runChrome159Scenario(t, "object_to_primitive") }

// URL.createObjectURL registers a blob under a new blob: URL of the
// document's origin, and URL.revokeObjectURL takes it away
// (URLFileAPI::createObjectURL and revokeObjectURL,
// core/fileapi/url_file_api.cc:19,39,48 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :19,31,40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; PublicURLManager::RegisterUrl,
// core/fileapi/public_url_manager.cc:179 @ feb46ee8, RegisterURL :147 @
// a9f50e52).
func TestURLCreateObjectURL(t *testing.T) { runChrome159Scenario(t, "object_url") }

// A blob: URL has the origin of the document that made it, "null" for a
// document whose origin is opaque or not known
// (BlobURL::CreatePublicURL, platform/blob/blob_url.cc:42 @
// feb46ee808abee961e9321277b70b55697d3f8ad, with BlobURL::CreateBlobURL
// :43,57 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// BlobURLStoreImpl::Register,
// storage/browser/blob/blob_url_store_impl.cc:119 @ feb46ee8).
func TestObjectURLOrigin(t *testing.T) {
	const script = `
		var u = URL.createObjectURL(new Blob(["x"]));
		log(u.replace(/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/, "UUID"));
		log(new URL(u).origin);
	`
	if got, want := runScriptAt(t, New(), testPageURL, "", script), "blob:"+testOrigin+"/UUID;"+testOrigin+";"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if got, want := runImageScript(t, New(), script), "blob:null/UUID;null;"; got != want {
		t.Errorf("no document URL: log = %q, want %q", got, want)
	}
}
