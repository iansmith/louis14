package visualtest

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	urlpkg "louis14/pkg/url"
	stdnet "louis14/std/net"
)

// findWPTRoot returns the WPT doc root for a document in dir: dir itself or
// its nearest ancestor named wpt-css2 or wpt-css3. Outside a corpus it falls
// back to filepath.Dir(dir).
//
// This is the harness's one doc_root derivation, the analog of the
// `--doc_root` Blink's web-test runner passes to wptserve
// (third_party/blink/tools/blinkpy/web_tests/servers/wptserve.py:99 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func findWPTRoot(dir string) string {
	for d := dir; d != "." && d != "/"; d = filepath.Dir(d) {
		if base := filepath.Base(d); base == "wpt-css2" || base == "wpt-css3" {
			return d
		}
	}
	return filepath.Dir(dir)
}

// wptMountPoint maps URL paths under urlBase to files under
// <docRoot>/<localDir>: one wptserve alias, the analog of
// RoutesBuilder.add_mount_point(url_base, path)
// (third_party/wpt_tools/wpt/tools/serve/serve.py:925 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), which get_route_builder
// (serve.py:992) registers for each config "aliases" entry.
type wptMountPoint struct {
	urlBase  string // URL path prefix, with leading and trailing "/"
	localDir string // directory relative to the doc root ("" = the root)
	// sectionsOnly leaves out wptRootDirs, which localDir holds but
	// upstream does not serve under urlBase.
	sectionsOnly bool
}

// The mount tables, most specific first; the first matching urlBase wins,
// which is wptserve's "mount points that are added later get higher
// priority" order (RoutesBuilder.get_routes, serve.py:907-914 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
//
// The tables' contents have no Blink analog: louis14's corpus is flattened.
// wpt-css3/ holds upstream /css/<section>/ at <section>/ (and
// /css/reference/ at reference/, /css/support/ at support/), and wpt-css2/
// holds upstream /css/CSS2/. Each also holds the upstream top-level
// directories it needs (wptRootDirs), and quirks/ sits beside them.
var (
	wptCSS3Mounts = []wptMountPoint{
		{urlBase: "/css/", sectionsOnly: true},
		{urlBase: "/quirks/", localDir: "../quirks"},
		{urlBase: "/"},
	}
	wptCSS2Mounts = append([]wptMountPoint{{urlBase: "/css/CSS2/"}}, wptCSS3Mounts...)
	// wptOtherMounts serves a document outside the corpus.
	wptOtherMounts = []wptMountPoint{{urlBase: "/css/"}, {urlBase: "/"}}
)

// wptRootDirs are the upstream top-level directories a corpus stores beside
// its sections. Upstream serves them at /<dir>/, so /css/<dir>/ is not found.
var wptRootDirs = []string{"common", "dom", "fonts", "images", "media", "resources"}

// inWPTRootDir reports whether the slash-separated path p is in one of them.
func inWPTRootDir(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return slices.Contains(wptRootDirs, first)
}

// wptResourceResolver maps a subresource URL referenced by a WPT document to
// the corpus file that serves it. Every harness fetcher kind (CSS, script,
// @font-face, image, document, external SVG) and the rel=match lookup go
// through it.
type wptResourceResolver struct {
	basePath string // directory of the referencing document
	docRoot  string // findWPTRoot(basePath)
	mounts   []wptMountPoint
	// urlDir is the URL path of basePath upstream, against which a relative
	// URL resolves; "" outside the corpus, where it resolves on disk.
	urlDir string
	cfg    WPTServerConfig
}

// newWPTResourceResolver returns the resolver for a document in basePath.
func newWPTResourceResolver(basePath string) wptResourceResolver {
	r := wptResourceResolver{
		basePath: basePath,
		docRoot:  findWPTRoot(basePath),
		cfg:      DefaultWPTServerConfig(),
	}
	var sectionsURL string
	if r.mounts, sectionsURL = wptCorpus(r.docRoot); sectionsURL != "" {
		r.urlDir = wptURLPath(r.docRoot, basePath)
	}
	return r
}

// wptCorpus returns the mount table of the corpus whose doc root is docRoot
// and the URL path upstream serves its sections under; wptOtherMounts and ""
// when docRoot is not a corpus.
func wptCorpus(docRoot string) (mounts []wptMountPoint, sectionsURL string) {
	switch filepath.Base(docRoot) {
	case "wpt-css2":
		return wptCSS2Mounts, "/css/CSS2/"
	case "wpt-css3":
		return wptCSS3Mounts, "/css/"
	}
	return wptOtherMounts, ""
}

// wptURLPath returns the path of the URL upstream serves file at, a file or
// a directory under docRoot: the inverse of the mount tables. Outside a
// corpus it is the path from docRoot.
func wptURLPath(docRoot, file string) string {
	rel, err := filepath.Rel(docRoot, file)
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	_, sectionsURL := wptCorpus(docRoot)
	if sectionsURL == "" || inWPTRootDir(rel) {
		sectionsURL = "/"
	}
	return path.Join(sectionsURL, rel)
}

// filesystemPath returns the corpus file for uri, the analog of wptserve's
// handlers.filesystem_path (third_party/wpt_tools/wpt/tools/wptserve/
// wptserve/handlers.py:32-50 @ d4ecdfed88f962439247c2ad36b8fe47805b1520):
// strip the mount's url_base and join the rest onto the mount's directory.
//
//   - Only the URL's path names the file: the query and fragment are
//     dropped first (filesystem_path reads request.url_parts.path).
//   - A URL on a configured WPT host is first reduced to its path
//     (stripWPTHost).
//   - In the corpus a relative URL is resolved against the document's
//     upstream URL (urlDir), as KURL does before any request is made, so
//     ".." names URL segments, not directories on disk.
//   - A root-relative path is dot-segment-normalised (path.Clean, as KURL
//     canonicalisation does before a request reaches the server:
//     KURL::Init, third_party/blink/renderer/platform/weborigin/kurl.cc:890
//     @ d4ecdfed88f962439247c2ad36b8fe47805b1520), so it cannot climb out
//     of the doc root, then mapped through the mounts.
//   - Any other absolute URL (data:, http(s), "//", file://) is an error:
//     tests do not touch the network.
//   - Outside the corpus a relative URL is joined onto basePath.
func (r wptResourceResolver) filesystemPath(uri string) (string, error) {
	if i := strings.IndexAny(uri, "?#"); i >= 0 {
		uri = uri[:i]
	}
	if rewritten, ok := stripWPTHost(uri, r.cfg); ok {
		uri = rewritten
	}
	if r.urlDir != "" && !urlpkg.IsAbsoluteURL(uri) {
		uri = path.Join(r.urlDir, uri)
	}
	if strings.HasPrefix(uri, "/") && !strings.HasPrefix(uri, "//") {
		cleaned := path.Clean(uri)
		for _, m := range r.mounts {
			rest, ok := strings.CutPrefix(cleaned, m.urlBase)
			if !ok {
				continue
			}
			if m.sectionsOnly && inWPTRootDir(rest) {
				return "", fmt.Errorf("not served: %s", cleaned)
			}
			return filepath.Join(r.docRoot, m.localDir, filepath.FromSlash(rest)), nil
		}
	}
	if urlpkg.IsAbsoluteURL(uri) {
		return "", fmt.Errorf("unsupported URI scheme: %s", uri)
	}
	return filepath.Join(r.basePath, uri), nil
}

// fetch is the resource fetcher image and @font-face loads go through:
// data: URLs are static data (stdnet.RequestResource), everything else is
// read from the corpus.
func (r wptResourceResolver) fetch(uri string) ([]byte, error) {
	return stdnet.RequestResource(r.readFile)(uri)
}

// readFile reads the corpus file that serves uri, as wptserve sends it.
func (r wptResourceResolver) readFile(uri string) ([]byte, error) {
	data, _, err := r.serve(uri)
	return data, err
}

// serve returns what wptserve answers a request for uri with, and the corpus
// file it is read from. A file with ".sub." in its name has its {{…}} tokens
// substituted: wrap_pipeline gives it the sub pipe (wptserve/handlers.py:152-155
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever it holds, a script
// or a stylesheet as much as a document. A ?pipe= of the URL is not run
// here, and the sub pipe's HTML escaping of a markup file's values is not
// done: no value of the config has a character to escape.
func (r wptResourceResolver) serve(uri string) (data []byte, file string, err error) {
	file, err = r.filesystemPath(uri)
	if err != nil {
		return nil, "", err
	}
	data, err = os.ReadFile(file)
	if err != nil {
		return nil, "", err
	}
	if strings.Contains(filepath.Base(file), ".sub.") {
		data = []byte(ApplyWPTSubstitutionsWithConfig(string(data), file, r.docRoot, r.cfg))
	}
	return data, file, nil
}

// documentURL returns the URL wptserve serves the corpus file name of the
// resolver's directory at, the directory's own URL for no name, and ""
// outside the corpus.
func (r wptResourceResolver) documentURL(name string) string {
	if r.urlDir == "" {
		return ""
	}
	if name == "" {
		return r.cfg.serverOrigin() + strings.TrimSuffix(r.urlDir, "/") + "/"
	}
	return r.cfg.serverOrigin() + path.Join(r.urlDir, name)
}
