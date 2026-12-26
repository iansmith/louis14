package visualtest

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

// checkScript renders a page that is the corpus file name of the directory
// base, with head in it, and reports each of checks, a script expression,
// that is not true once head's scripts have run.
func checkScript(t *testing.T, base, name, head string, checks ...string) {
	t.Helper()
	var page strings.Builder
	page.WriteString(`<!doctype html><style>body{margin:0}div{width:10px;height:10px;background:red}</style>` + head)
	for i := range checks {
		fmt.Fprintf(&page, `<div id="c%d"></div>`, i)
	}
	page.WriteString("<script>\n")
	for i, check := range checks {
		fmt.Fprintf(&page, "try { if (%s) document.getElementById('c%d').style.background = 'rgb(0, 128, 0)'; } catch (e) {}\n", check, i)
	}
	page.WriteString("</script>")
	img := renderWithSettings(t, base, documentSettings(filepath.Join(base, name)), 100, 10*len(checks), page.String())
	for i, check := range checks {
		assertPixel(t, img, 5, 10*i+5, color.RGBA{0, 128, 0, 255}, check)
	}
}

// A corpus document has the URL wptserve serves its file at, and that URL's
// origin: script reads them from location, and URL resolves against them.
// No Blink analog: test-harness data.
func TestWPTDocumentURL(t *testing.T) {
	const url = topOrigin + imageOriginPath + "page.html"
	checkScript(t, imageOriginBase, "page.html", "",
		`location.href === "`+url+`"`,
		`location.origin === "`+topOrigin+`"`,
		`location.protocol === "http:" && location.host === "web-platform.test:8000" && location.pathname === "`+imageOriginPath+`page.html"`,
		`new URL("support/x.png", location.href).href === "`+topOrigin+imageOriginPath+`support/x.png"`,
		`new URL(document.createElement("img").src = "`+exifImage+`", location).origin === location.origin`,
		`Object.assign(document.createElement("img"), {src: "`+exifImage+`"}).src === "`+topOrigin+exifPath+`"`,
	)
}

// wptserve substitutes the {{…}} tokens of a file with ".sub." in its name,
// a script or a stylesheet as much as a document, so
// /common/get-host-info.sub.js names the hosts and ports of the server. No
// Blink analog: test-harness data.
func TestWPTSubScript(t *testing.T) {
	base := filepath.Join(t.TempDir(), "wpt-css3", "css-x")
	writeTestFile(t, filepath.Join(base, "tokens.sub.js"),
		`var tokens = ["{{host}}", "{{domains[www1]}}", "{{domains[www2]}}", "{{hosts[alt][]}}", "{{hosts[alt][www2]}}", "{{ports[http][1]}}", "{{ports[https][1]}}", "{{location[path]}}"].join(" ");`)
	writeTestFile(t, filepath.Join(base, "plain.js"), `var plain = "{{host}}";`)
	checkScript(t, base, "page.html", `<script src="tokens.sub.js"></script><script src="plain.js"></script>`,
		`tokens === "web-platform.test www1.web-platform.test www2.web-platform.test not-web-platform.test www2.not-web-platform.test 8001 8444 /css/css-x/tokens.sub.js"`,
		`plain === "{{host}}"`,
	)
	checkScript(t, imageOriginBase, "page.html", `<script src="/common/get-host-info.sub.js"></script>`,
		`get_host_info().ORIGIN === location.origin`,
		`get_host_info().HTTP_ORIGIN === "`+topOrigin+`"`,
		`get_host_info().HTTP_ORIGIN_WITH_DIFFERENT_PORT === "`+otherPortOrigin+`"`,
		`get_host_info().HTTP_REMOTE_ORIGIN === "http://www1.web-platform.test:8000"`,
		`get_host_info().HTTP_NOTSAMESITE_ORIGIN === "http://not-web-platform.test:8000"`,
		`get_host_info().HTTPS_ORIGIN === "https://web-platform.test:8443"`,
		`get_host_info().HTTPS_PORT2 === "8444"`,
		`get_host_info().UNAUTHENTICATED_ORIGIN === "http://www2.web-platform.test:8000"`,
		`get_host_info().HTTPS_OTHER_NOTSAMESITE_ORIGIN === "https://www2.not-web-platform.test:8443"`,
		`/^[0-9]+$/.test(get_host_info().HTTPS_PUBLIC_PORT)`,
	)
}

// A page's fetch() is answered by the server its images come from, and the
// blob of the response is an image for an <img>: under the blob: URL
// URL.createObjectURL makes and as the data: URL FileReader reads it into,
// both of the page's own origin, so image-orientation: none holds for them
// as for the file itself.
func TestScriptFetchedImage(t *testing.T) {
	const style = `<style>img{display:block;image-orientation:none;border:3px solid blue}</style>`
	want := imageOriginPage(t, style+`<img src="`+exifImage+`">`)
	for _, tc := range []struct{ name, show string }{
		{"blob: URL", `show(URL.createObjectURL(blob));`},
		{"data: URL", `const reader = new FileReader(); reader.addEventListener("load", () => show(reader.result)); reader.readAsDataURL(blob);`},
	} {
		got := imageOriginPage(t, style+`<script>
function show(src) { const img = document.createElement("img"); img.src = src; document.body.appendChild(img); }
fetch("`+exifImage+`").then(response => response.blob()).then(blob => { `+tc.show+` });
</script>`)
		if !samePixels(got, want) {
			t.Errorf("%s: not drawn as the image file", tc.name)
		}
	}
}
