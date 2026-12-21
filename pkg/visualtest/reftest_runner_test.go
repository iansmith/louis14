package visualtest

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
)

// perReftestTimeout caps how long a single reftest may take before the
// outer wrapper marks it FAILED with a timeout sentinel. The inner worker
// goroutine continues running (Go's testing package cannot safely kill
// arbitrary goroutines), so a leaked hang costs one goroutine slot's worth
// of memory until the test binary exits. Set high enough that legitimately
// slow tests don't trip it, low enough that a hanging test in a 750-file
// region (css-multicol, css-contain) does not blow the outer region budget.
// Each hang costs perReftestTimeout seconds of wall time before the next
// test starts.
const perReftestTimeout = 30 * time.Second

// reftestOutcome is the return code from runReftestInner. The outer
// runReftest wrapper translates these into testing.T method calls on the
// test's own goroutine (t.Fatal*/t.Skip* are unsafe to call from a
// non-test goroutine per Go testing docs).
type reftestOutcome int

const (
	reftestPass  reftestOutcome = iota // test rendered and matched a reference
	reftestFail                        // test rendered but did not match (or panicked)
	reftestSkip                        // test was skipped (missing ref, dom flag, etc.)
	reftestFatal                       // unrecoverable error (file read failure)
)

// reftestResult carries the outcome of runReftestInner back to the outer
// runReftest wrapper across a channel.
type reftestResult struct {
	outcome reftestOutcome
	msg     string
}

// wptFuzzy holds the parsed WPT fuzzy annotation values.
type wptFuzzy struct {
	MaxDifference int // max allowed per-channel difference
	TotalPixels   int // max allowed number of differing pixels
}

// parseFuzzy extracts the WPT <meta name="fuzzy"> annotation from HTML content.
// Mirrors SourceFile.fuzzy / parse_ref_keyed_meta in WPT's
// tools/manifest/sourcefile.py (web-platform-tests/wpt @ a834cbae7a0a):
// the meta is found through an HTML parse, so any attribute quoting, order,
// case, or whitespace HTML accepts is honored. The content grammar is
//
//	[<ref url>:]<range>;<range>
//
// where each range is "N" or "MIN-MAX", optionally named "maxDifference=" or
// "totalPixels=". Named ranges bind by name; unnamed ones fill the remaining
// slots in maxDifference, totalPixels order. Only the upper bounds are kept.
//
// Divergences from WPT (louis14-specific): the first fuzzy meta wins and
// applies to every reference regardless of its ref-url key, and a malformed
// value yields nil (no tolerance) instead of an error.
//
// Returns nil if no well-formed fuzzy annotation is found.
func parseFuzzy(content string) *wptFuzzy {
	contents := findMetaContents(content, "fuzzy")
	if len(contents) == 0 {
		return nil
	}
	value := contents[0]
	// parse_ref_keyed_meta: item.rsplit(":", 1) — the ranges follow the
	// last colon; anything before it names a reference.
	if idx := strings.LastIndex(value, ":"); idx >= 0 {
		value = value[idx+1:]
	}

	ranges := strings.Split(value, ";")
	if len(ranges) != 2 {
		return nil
	}
	named := map[string]int{}
	var positional []int
	for _, r := range ranges {
		name := ""
		if k, v, ok := strings.Cut(r, "="); ok {
			name, r = strings.TrimSpace(k), v
			if name != "maxDifference" && name != "totalPixels" {
				return nil
			}
			if _, dup := named[name]; dup {
				return nil
			}
		}
		// "MIN-MAX" or a single "N" (MIN == MAX); keep the upper bound.
		upper := r
		if _, hi, ok := strings.Cut(r, "-"); ok {
			upper = hi
		}
		v, err := strconv.Atoi(strings.TrimSpace(upper))
		if err != nil {
			return nil
		}
		if name == "" {
			positional = append(positional, v)
		} else {
			named[name] = v
		}
	}
	slot := func(name string) int {
		if v, ok := named[name]; ok {
			return v
		}
		v := positional[0]
		positional = positional[1:]
		return v
	}
	maxDifference := slot("maxDifference")
	return &wptFuzzy{MaxDifference: maxDifference, TotalPixels: slot("totalPixels")}
}

// hasWPTFlag reports whether the HTML content has a <meta name="flags"> element
// whose content includes the given flag token (e.g. "dom", "svg", "scroll").
func hasWPTFlag(content, flag string) bool {
	for _, c := range findMetaContents(content, "flags") {
		for _, f := range strings.Fields(c) {
			if strings.EqualFold(f, flag) {
				return true
			}
		}
	}
	return false
}

// findMetaContents returns the content attribute of every <meta> whose name
// attribute equals name (case-insensitively), in tree order. Like WPT's
// SourceFile meta lookups (root.findall(".//meta[@name=...]") over an
// html5lib parse) and findRefLinks, it reads the parsed DOM, so attribute
// quoting and order are whatever HTML accepts.
func findMetaContents(content, name string) []string {
	doc, err := html.Parse(content)
	if err != nil {
		return nil
	}
	var contents []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.TagName == "meta" && strings.EqualFold(n.Attributes["name"], name) {
			if c, ok := n.Attributes["content"]; ok {
				contents = append(contents, c)
			}
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(doc.Root)
	return contents
}

// TestWPTReftests runs WPT CSS 2.1 reftests by rendering both test and reference
// HTML files and comparing the resulting images pixel-by-pixel.
func TestWPTReftests(t *testing.T) {
	testDir := filepath.Join("testdata", "wpt-css2")
	if _, err := os.Stat(testDir); os.IsNotExist(err) {
		t.Skip("no wpt-css2 testdata directory found")
	}

	// Collect test files that have a <link rel="match">
	var testFiles []string
	err := filepath.Walk(testDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".xht") {
			return nil
		}
		base := filepath.Base(path)
		if strings.HasSuffix(base, "-ref.html") || strings.HasSuffix(base, "-ref.xht") {
			return nil
		}
		if strings.Contains(path, string(filepath.Separator)+"reference"+string(filepath.Separator)) {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		if findRefLink(string(content)) != "" {
			testFiles = append(testFiles, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk test directory: %v", err)
	}

	if len(testFiles) == 0 {
		t.Skip("no WPT reftest files found with <link rel=\"match\">")
	}

	// Sort test files and move empty-inline-002.xht to the bottom
	sort.Strings(testFiles)
	for i, path := range testFiles {
		if strings.Contains(path, "empty-inline-002.xht") {
			// Move to end
			testFiles = append(append(testFiles[:i], testFiles[i+1:]...), path)
			break
		}
	}

	t.Logf("Found %d WPT reftest files", len(testFiles))

	passed, failed := 0, 0
	for _, testFile := range testFiles {
		relPath, _ := filepath.Rel(testDir, testFile)
		t.Run(relPath, func(t *testing.T) {
			if runReftest(t, testFile) {
				passed++
			} else {
				failed++
			}
		})
	}

	t.Logf("Summary: %d/%d passed, %d failed", passed, len(testFiles), failed)
}

// TestWPTCSS3Reftests runs WPT CSS3 reftests (flexbox, etc.) using the same
// comparison infrastructure as CSS2 tests.
func TestWPTCSS3Reftests(t *testing.T) {
	testDir := filepath.Join("testdata", "wpt-css3")
	if _, err := os.Stat(testDir); os.IsNotExist(err) {
		t.Skip("no wpt-css3 testdata directory found")
	}

	var testFiles []string
	err := filepath.Walk(testDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".xht") && !strings.HasSuffix(path, ".htm") && !strings.HasSuffix(path, ".xhtml") {
			return nil
		}
		base := filepath.Base(path)
		if strings.HasSuffix(base, "-ref.html") || strings.HasSuffix(base, "-ref.xht") || strings.HasSuffix(base, "-ref.htm") || strings.HasSuffix(base, "-ref.xhtml") {
			return nil
		}
		if strings.Contains(path, string(filepath.Separator)+"reference"+string(filepath.Separator)) {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		if findRefLink(string(content)) != "" {
			testFiles = append(testFiles, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk test directory: %v", err)
	}

	if len(testFiles) == 0 {
		t.Skip("no WPT CSS3 reftest files found with <link rel=\"match\">")
	}

	sort.Strings(testFiles)
	t.Logf("Found %d WPT CSS3 reftest files", len(testFiles))

	xfails, xfErr := LoadExpectedFailures(expectedFailuresPath)
	if xfErr != nil {
		t.Fatalf("failed to load expected-failure manifest: %v", xfErr)
	}

	passed, failed, xfailed := 0, 0, 0
	for _, testFile := range testFiles {
		relPath, _ := filepath.Rel(testDir, testFile)
		reason, isXfail := xfails[relPath]
		t.Run(relPath, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("REFTEST PANIC: %v", r)
					failed++
				}
			}()
			switch reportReftest(t, testFile, relPath, isXfail, reason) {
			case reftestCountPass:
				passed++
			case reftestCountXfail:
				xfailed++
			default:
				failed++
			}
		})
	}

	t.Logf("Summary: %d/%d passed, %d failed, %d xfail (expected, see %s)", passed, len(testFiles), failed, xfailed, expectedFailuresPath)
}

// reftestCount categorizes a reported reftest outcome for the summary counters.
type reftestCount int

const (
	reftestCountFail reftestCount = iota
	reftestCountPass
	reftestCountXfail
)

// reportReftest runs one reftest under the watchdog (the same execution path as
// runReftest) and translates the outcome into t.* calls on the test's own
// goroutine, applying the expected-failure policy: when isXfail, a FAIL is
// downgraded to XFAIL (the suite stays green) and a PASS is escalated to an
// error so the stale manifest entry gets removed. Factored out of the runner
// loop so css2, css3, and any future runner apply the policy identically rather
// than re-inlining the outcome switch. Must be called from the test's own
// goroutine — it may t.Skip / t.Fatal.
func reportReftest(t *testing.T, testPath, relPath string, isXfail bool, reason string) reftestCount {
	t.Helper()
	r, timedOut := watchdogResult(perReftestTimeout, func() reftestResult {
		return runReftestInner(t, testPath)
	})
	switch {
	case timedOut:
		if isXfail {
			t.Logf("XFAIL (timeout): %s — %s", relPath, reason)
			return reftestCountXfail
		}
		t.Errorf("REFTEST TIMEOUT after %v (worker goroutine leaked; see goroutine dump on test binary exit for the hang signature)", perReftestTimeout)
		return reftestCountFail
	case r.outcome == reftestSkip:
		t.Skip(r.msg)
		return reftestCountPass // unreached: t.Skip calls runtime.Goexit
	case r.outcome == reftestFatal:
		t.Fatalf("%s", r.msg)
		return reftestCountFail // unreached: t.Fatalf calls runtime.Goexit
	case r.outcome == reftestPass:
		if isXfail {
			t.Errorf("UNEXPECTED PASS: %q is listed in %s but now passes — remove it from the manifest (recorded reason: %s)", relPath, expectedFailuresPath, reason)
			return reftestCountFail
		}
		return reftestCountPass
	default: // reftestFail
		if isXfail {
			t.Logf("XFAIL: %s — %s", relPath, reason)
			return reftestCountXfail
		}
		if r.msg != "" {
			t.Errorf("%s", r.msg)
		}
		return reftestCountFail
	}
}

// runReftest renders a single test file and its reference, then compares.
// Returns true if the test passed.
//
// runReftest is a watchdog wrapper around runReftestInner: the inner work
// runs in a separate goroutine, and if it doesn't return within
// perReftestTimeout the wrapper marks the test FAILED with a timeout
// sentinel. This bounds the cost of an infinite-loop layout bug (multiple
// such hangs were known in css-multicol and css-contain regions before
// C110) so the rest of a region sweep can still complete.
//
// The inner goroutine is leaked on timeout — Go's testing package cannot
// safely kill arbitrary goroutines, and t.Fatal* / t.Skip* must be called
// from the test's own goroutine per Go docs. So runReftestInner returns
// a structured reftestResult instead of calling those methods directly;
// the outer wrapper translates the result on the calling goroutine.
func runReftest(t *testing.T, testPath string) bool {
	t.Helper()
	return runReftestWithTimeout(t, perReftestTimeout, func() reftestResult {
		return runReftestInner(t, testPath)
	})
}

// runReftestWithTimeout is the watchdog mechanism extracted for
// testability. work runs in a separate goroutine; if it doesn't return
// within timeout, runReftestWithTimeout records a timeout error on t
// and returns false. The work goroutine is leaked on timeout.
//
// Note: t.Fatal* / t.Skip* in work would be unsafe — work runs on a
// different goroutine. runReftestInner returns a reftestResult instead
// of calling those directly; the wrapper translates here on t's
// goroutine.
func runReftestWithTimeout(t *testing.T, timeout time.Duration, work func() reftestResult) bool {
	t.Helper()

	r, timedOut := watchdogResult(timeout, work)
	if timedOut {
		t.Errorf("REFTEST TIMEOUT after %v (worker goroutine leaked; see goroutine dump on test binary exit for the hang signature)", timeout)
		return false
	}
	switch r.outcome {
	case reftestPass:
		return true
	case reftestFail:
		if r.msg != "" {
			t.Errorf("%s", r.msg)
		}
		return false
	case reftestSkip:
		t.Skip(r.msg)
		return false
	case reftestFatal:
		t.Fatalf("%s", r.msg)
		return false
	}
	return false
}

// watchdogResult is the pure (T-free) watchdog: run work in a goroutine,
// return its reftestResult, or (zeroResult, true) if it didn't return
// within timeout. Decoupled from testing.T for direct unit-test coverage
// of the timeout mechanism.
func watchdogResult(timeout time.Duration, work func() reftestResult) (reftestResult, bool) {
	resultCh := make(chan reftestResult, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				resultCh <- reftestResult{
					outcome: reftestFail,
					msg:     fmt.Sprintf("REFTEST PANIC in worker: %v", r),
				}
			}
		}()
		resultCh <- work()
	}()
	select {
	case r := <-resultCh:
		return r, false
	case <-time.After(timeout):
		return reftestResult{}, true
	}
}

// runReftestInner does the actual reftest work. It MUST NOT call
// t.Fatal*, t.Skip*, or t.FailNow — those use runtime.Goexit and are
// unsafe outside the test's own goroutine. t.Log* and t.Error* are
// safe and may be called freely. Skip/Fatal outcomes are communicated
// by returning a reftestResult with the corresponding outcome; the
// outer wrapper translates them.
func runReftestInner(t *testing.T, testPath string) reftestResult {
	t.Helper()

	content, err := os.ReadFile(testPath)
	if err != nil {
		return reftestResult{reftestFatal, fmt.Sprintf("failed to read test file: %v", err)}
	}

	refHrefs := findRefLinks(string(content))
	if len(refHrefs) == 0 {
		return reftestResult{reftestSkip, "no <link rel=\"match\"> found"}
	}

	// WPT tests with flags="dom" require JavaScript DOM scripting which our
	// static renderer does not support. Skip them rather than fail incorrectly.
	if hasWPTFlag(string(content), "dom") {
		return reftestResult{reftestSkip, "requires dom scripting (flags=dom)"}
	}

	// WPT tests are designed for 800x600 minimum viewport (standard browser default).
	width, height := 800, 600

	// Render the test file once.
	tmpDir := t.TempDir()
	testPNG := filepath.Join(tmpDir, "test.png")
	testBasePath := filepath.Dir(testPath)
	testResolver := newWPTResourceResolver(testBasePath)
	testContent := ApplyWPTSubstitutions(string(content), testPath, testResolver.docRoot)

	if err := RenderHTMLToFileWithSettings(testContent, testPNG, width, height, testBasePath, documentSettings(testPath)); err != nil {
		return reftestResult{reftestFatal, fmt.Sprintf("failed to render test: %v", err)}
	}

	// Try each reference. The test passes if it matches ANY reference.
	// This handles WPT tests with multiple <link rel="match"> entries
	// where either rendering is acceptable.
	var lastResult *CompareResult
	for i, refHref := range refHrefs {
		// Resolve the reference the way every subresource of the test
		// resolves (wptResourceResolver).
		refPath, err := testResolver.filesystemPath(refHref)
		if err != nil {
			t.Logf("reference %d/%d skipped: %v", i+1, len(refHrefs), err)
			continue
		}
		if _, err := os.Stat(refPath); os.IsNotExist(err) {
			continue // Skip missing references, try next
		}

		refContent, err := os.ReadFile(refPath)
		if err != nil {
			continue
		}

		refPNG := filepath.Join(tmpDir, fmt.Sprintf("ref%d.png", i))
		refBasePath := filepath.Dir(refPath)
		refWPTRoot := findWPTRoot(refBasePath)
		refSubstituted := ApplyWPTSubstitutions(string(refContent), refPath, refWPTRoot)

		if err := RenderHTMLToFileWithSettings(refSubstituted, refPNG, width, height, refBasePath, documentSettings(refPath)); err != nil {
			continue
		}

		opts := DefaultOptions()
		opts.Tolerance = 2
		opts.MaxDifferentPercent = 0
		opts.SaveDiffImage = true
		opts.DiffImagePath = filepath.Join(tmpDir, fmt.Sprintf("diff%d.png", i))

		result, err := CompareImages(testPNG, refPNG, opts)
		if err != nil {
			continue
		}

		lastResult = result

		if result.Match {
			if result.DifferentPixels > 0 {
				pct := float64(result.DifferentPixels) / float64(result.TotalPixels) * 100
				t.Logf("REFTEST PASS (%d pixels, max diff: %d, different: %d / %.1f%%, ref %d/%d)",
					result.TotalPixels, result.MaxDifference, result.DifferentPixels, pct, i+1, len(refHrefs))
			} else {
				t.Logf("REFTEST PASS (%d pixels, max diff: %d)", result.TotalPixels, result.MaxDifference)
			}
			return reftestResult{outcome: reftestPass}
		}

		// Strict comparison failed. The WPT author's fuzzy annotation, if
		// present, is the AUTHORITATIVE tolerance: if the differences fall
		// within the author-specified bounds the render PASSES — that is the
		// author's declared allowance for anti-aliasing / rounding, and we
		// honor it rather than imposing a stricter bar on top. See LOU-197.
		fuzzy := parseFuzzy(string(content))
		if fuzzy != nil && result.MaxDifference <= fuzzy.MaxDifference && result.DifferentPixels <= fuzzy.TotalPixels {
			pct := float64(result.DifferentPixels) / float64(result.TotalPixels) * 100
			// Edge-locality is a NON-BLOCKING advisory only: for layout/text,
			// in-fuzzy diffs sitting in flat interior regions CAN hint at a real
			// bug worth a human glance, but it must never veto a render the WPT
			// author declared acceptable (e.g. filter-effects convolution
			// legitimately differs across the interior).
			if edgeResult, edgeErr := ValidateEdgeLocality(testPNG, refPNG, 2, 10); edgeErr == nil && edgeResult.InteriorPixels > 0 {
				t.Logf("ADVISORY: within WPT fuzzy [%d;%d] but %d/%d high-diff pixels are in flat interior regions (not edges) — passing per WPT author tolerance; worth a human look",
					fuzzy.MaxDifference, fuzzy.TotalPixels,
					edgeResult.InteriorPixels, edgeResult.HighDiffPixels)
			}
			t.Logf("REFTEST PASS via fuzzy [%d;%d] (%d pixels, max diff: %d, different: %d / %.1f%%, ref %d/%d)",
				fuzzy.MaxDifference, fuzzy.TotalPixels,
				result.TotalPixels, result.MaxDifference, result.DifferentPixels, pct,
				i+1, len(refHrefs))
			return reftestResult{outcome: reftestPass}
		}
	}

	// None of the references matched.
	if lastResult == nil {
		return reftestResult{reftestSkip, "no usable reference files found"}
	}

	pct := float64(lastResult.DifferentPixels) / float64(lastResult.TotalPixels) * 100
	failMsg := fmt.Sprintf("REFTEST FAIL: %d/%d pixels differ (%.1f%%, max diff: %d)",
		lastResult.DifferentPixels, lastResult.TotalPixels, pct, lastResult.MaxDifference)

	// Save images to persistent output directory for debugging
	outputDir := filepath.Join("..", "..", "output", "reftests")
	if err := os.MkdirAll(outputDir, 0755); err == nil {
		baseName := strings.TrimSuffix(filepath.Base(testPath), filepath.Ext(testPath))
		copyFile(testPNG, filepath.Join(outputDir, baseName+"_test.png"))
		// Save the last reference comparison
		lastRefIdx := len(refHrefs) - 1
		lastRefPNG := filepath.Join(tmpDir, fmt.Sprintf("ref%d.png", lastRefIdx))
		lastDiffPNG := filepath.Join(tmpDir, fmt.Sprintf("diff%d.png", lastRefIdx))
		copyFile(lastRefPNG, filepath.Join(outputDir, baseName+"_ref.png"))
		copyFile(lastDiffPNG, filepath.Join(outputDir, baseName+"_diff.png"))
		t.Logf("  saved to output/reftests/%s_*.png", baseName)
	}
	return reftestResult{reftestFail, failMsg}
}

// copyFile copies src to dst.
func copyFile(src, dst string) {
	data, err := os.ReadFile(src)
	if err != nil {
		return
	}
	os.WriteFile(dst, data, 0644)
}

// findRefLink extracts the href from <link rel="match" href="..."> in HTML content.
func findRefLink(content string) string {
	// Try parsing with our HTML parser first
	doc, err := html.Parse(content)
	if err == nil {
		if href := findRefLinkInDOM(doc.Root); href != "" {
			return href
		}
	}

	// Fallback: simple string search for <link rel="match" href="...">
	lower := strings.ToLower(content)
	idx := strings.Index(lower, `rel="match"`)
	if idx == -1 {
		idx = strings.Index(lower, `rel='match'`)
	}
	if idx == -1 {
		return ""
	}

	// Find the enclosing tag
	start := strings.LastIndex(lower[:idx], "<")
	if start == -1 {
		return ""
	}
	end := strings.Index(lower[idx:], ">")
	if end == -1 {
		return ""
	}
	tag := content[start : idx+end+1]

	// Extract href value
	for _, prefix := range []string{`href="`, `href='`} {
		hrefIdx := strings.Index(strings.ToLower(tag), prefix)
		if hrefIdx == -1 {
			continue
		}
		quote := tag[hrefIdx+5]
		rest := tag[hrefIdx+6:]
		endQuote := strings.IndexByte(rest, quote)
		if endQuote == -1 {
			continue
		}
		return rest[:endQuote]
	}
	return ""
}

// findRefLinkInDOM walks the DOM tree looking for <link rel="match" href="...">.
func findRefLinkInDOM(node *html.Node) string {
	if node.Type == html.ElementNode && node.TagName == "link" {
		if rel, ok := node.Attributes["rel"]; ok {
			if strings.ToLower(rel) == "match" {
				if href, ok := node.Attributes["href"]; ok {
					return href
				}
			}
		}
	}
	for _, child := range node.Children {
		if href := findRefLinkInDOM(child); href != "" {
			return href
		}
	}
	return ""
}

// findRefLinksInDOM walks the DOM tree collecting ALL <link rel="match" href="..."> hrefs.
// Some WPT tests have multiple match references (the test passes if it matches ANY).
func findRefLinksInDOM(node *html.Node) []string {
	var hrefs []string
	if node.Type == html.ElementNode && node.TagName == "link" {
		if rel, ok := node.Attributes["rel"]; ok {
			if strings.ToLower(rel) == "match" {
				if href, ok := node.Attributes["href"]; ok {
					hrefs = append(hrefs, href)
				}
			}
		}
	}
	for _, child := range node.Children {
		hrefs = append(hrefs, findRefLinksInDOM(child)...)
	}
	return hrefs
}

// findRefLinks extracts all hrefs from <link rel="match" href="..."> in HTML content.
// Returns all match references found. Some tests have multiple references and
// pass if they match ANY of them.
func findRefLinks(content string) []string {
	// Try parsing with our HTML parser first
	doc, err := html.Parse(content)
	if err == nil {
		if hrefs := findRefLinksInDOM(doc.Root); len(hrefs) > 0 {
			return hrefs
		}
	}

	// Fallback: simple string search (finds only the first one, same as before)
	if href := findRefLink(content); href != "" {
		return []string{href}
	}
	return nil
}

// TestListReftestResults provides a quick summary of all reftest results
// without failing. Useful for tracking progress.
func TestListReftestResults(t *testing.T) {
	testDir := filepath.Join("testdata", "wpt-css2")
	if _, err := os.Stat(testDir); os.IsNotExist(err) {
		t.Skip("no wpt-css2 testdata directory found")
	}

	var testFiles []string
	filepath.Walk(testDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".xht") {
			return nil
		}
		base := filepath.Base(path)
		if strings.HasSuffix(base, "-ref.html") || strings.HasSuffix(base, "-ref.xht") {
			return nil
		}
		if strings.Contains(path, string(filepath.Separator)+"reference"+string(filepath.Separator)) {
			return nil
		}
		content, _ := os.ReadFile(path)
		if findRefLink(string(content)) != "" {
			testFiles = append(testFiles, path)
		}
		return nil
	})

	passed, failed, skipped := 0, 0, 0
	for _, testFile := range testFiles {
		relPath, _ := filepath.Rel(testDir, testFile)
		content, _ := os.ReadFile(testFile)
		refHref := findRefLink(string(content))
		refPath, err := newWPTResourceResolver(filepath.Dir(testFile)).filesystemPath(refHref)
		if err != nil {
			t.Logf("  SKIP  %s (%v)", relPath, err)
			skipped++
			continue
		}

		if _, err := os.Stat(refPath); os.IsNotExist(err) {
			t.Logf("  SKIP  %s (ref not found)", relPath)
			skipped++
			continue
		}
		refContent, _ := os.ReadFile(refPath)

		tmpDir := t.TempDir()
		testPNG := filepath.Join(tmpDir, "test.png")
		refPNG := filepath.Join(tmpDir, "ref.png")

		testBasePath := filepath.Dir(testFile)
		refBasePath := filepath.Dir(refPath)
		RenderHTMLToFileWithSettings(string(content), testPNG, 800, 600, testBasePath, documentSettings(testFile))
		RenderHTMLToFileWithSettings(string(refContent), refPNG, 800, 600, refBasePath, documentSettings(refPath))

		result, err := CompareImages(testPNG, refPNG, DefaultOptions())
		if err != nil {
			t.Logf("  ERR   %s (%v)", relPath, err)
			failed++
			continue
		}

		if result.Match {
			t.Logf("  PASS  %s", relPath)
			passed++
		} else {
			pct := float64(result.DifferentPixels) / float64(result.TotalPixels) * 100
			t.Logf("  FAIL  %s (%d pixels / %.1f%%)", relPath, result.DifferentPixels, pct)
			failed++
		}
	}

	t.Logf("")
	t.Logf("=== REFTEST SUMMARY ===")
	t.Logf("  Total:   %d", len(testFiles))
	t.Logf("  Passed:  %d", passed)
	t.Logf("  Failed:  %d", failed)
	t.Logf("  Skipped: %d", skipped)
	t.Logf("  Pass %%:  %.0f%%", float64(passed)/float64(len(testFiles))*100)

	_ = fmt.Sprintf("placeholder") // use fmt
}

// TestReftestWatchdogTimeout asserts the per-test watchdog reports
// timeout when the worker hangs, rather than waiting forever and
// blocking the rest of the region sweep. Falsifiability of C110's
// watchdog: if the watchdog regresses (e.g. the select drops the
// time.After case), this test catches it in well under a second.
func TestReftestWatchdogTimeout(t *testing.T) {
	const watchdogTimeout = 200 * time.Millisecond

	start := time.Now()
	r, timedOut := watchdogResult(watchdogTimeout, func() reftestResult {
		select {} // block forever
	})
	elapsed := time.Since(start)

	if !timedOut {
		t.Fatalf("watchdog did not fire: got result %+v, expected timeout", r)
	}
	// Watchdog must fire close to the deadline. Allow generous slack
	// for slow CI hosts (5×).
	if elapsed < watchdogTimeout {
		t.Errorf("watchdog fired too early: %v < %v", elapsed, watchdogTimeout)
	}
	if elapsed > 5*watchdogTimeout {
		t.Errorf("watchdog took too long: %v > %v", elapsed, 5*watchdogTimeout)
	}
}

// TestReftestWatchdogPassthrough asserts the watchdog returns the
// worker's result unchanged when the worker completes before the
// deadline. Catches regressions where the watchdog forces every
// result to timeout.
func TestReftestWatchdogPassthrough(t *testing.T) {
	const watchdogTimeout = 5 * time.Second

	for _, tc := range []struct {
		name string
		want reftestResult
	}{
		{"pass", reftestResult{outcome: reftestPass}},
		{"fail", reftestResult{outcome: reftestFail, msg: "deliberate fail"}},
		{"skip", reftestResult{outcome: reftestSkip, msg: "deliberate skip"}},
		{"fatal", reftestResult{outcome: reftestFatal, msg: "deliberate fatal"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			got, timedOut := watchdogResult(watchdogTimeout, func() reftestResult {
				return tc.want
			})
			elapsed := time.Since(start)
			if timedOut {
				t.Fatalf("watchdog fired on fast worker (%v)", elapsed)
			}
			if got.outcome != tc.want.outcome || got.msg != tc.want.msg {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if elapsed > 500*time.Millisecond {
				t.Errorf("pass-through too slow: %v", elapsed)
			}
		})
	}
}

// TestReftestWatchdogPanicRecovery asserts the watchdog converts a
// worker-goroutine panic into a reftestFail result rather than
// crashing the test binary.
func TestReftestWatchdogPanicRecovery(t *testing.T) {
	const watchdogTimeout = 5 * time.Second
	got, timedOut := watchdogResult(watchdogTimeout, func() reftestResult {
		panic("boom")
	})
	if timedOut {
		t.Fatal("watchdog timed out instead of recovering panic")
	}
	if got.outcome != reftestFail {
		t.Errorf("expected reftestFail outcome on panic; got %+v", got)
	}
	if !strings.Contains(got.msg, "boom") {
		t.Errorf("expected panic message in msg; got %q", got.msg)
	}
}

func TestParseFuzzy(t *testing.T) {
	tests := []struct {
		name string
		html string
		want *wptFuzzy
	}{
		{
			name: "shorthand format",
			html: `<meta name="fuzzy" content="0-25;0-90">`,
			want: &wptFuzzy{MaxDifference: 25, TotalPixels: 90},
		},
		{
			name: "named format",
			html: `<meta name="fuzzy" content="maxDifference=0-55;totalPixels=0-299">`,
			want: &wptFuzzy{MaxDifference: 55, TotalPixels: 299},
		},
		{
			name: "named with spaces",
			html: `<meta name="fuzzy" content="maxDifference=0-1; totalPixels=0-4000">`,
			want: &wptFuzzy{MaxDifference: 1, TotalPixels: 4000},
		},
		{
			name: "single value not range",
			html: `<meta name="fuzzy" content="25;90">`,
			want: &wptFuzzy{MaxDifference: 25, TotalPixels: 90},
		},
		{
			name: "no fuzzy annotation",
			html: `<meta name="author" content="test">`,
			want: nil,
		},
		// LOU-614: WPT reads the meta through an HTML parser (html5lib in
		// tools/manifest/sourcefile.py), so every attribute syntax HTML
		// accepts must be honored, not just name-first double quotes.
		{
			name: "unquoted name",
			html: `<meta name=fuzzy content="0-5;0-150">`,
			want: &wptFuzzy{MaxDifference: 5, TotalPixels: 150},
		},
		{
			name: "unquoted content",
			html: `<meta name="fuzzy" content=0-5;0-150>`,
			want: &wptFuzzy{MaxDifference: 5, TotalPixels: 150},
		},
		{
			name: "content before name",
			html: `<meta content="0-5;0-200" name="fuzzy">`,
			want: &wptFuzzy{MaxDifference: 5, TotalPixels: 200},
		},
		{
			name: "single quotes",
			html: `<meta name='fuzzy' content='0-3;0-60'>`,
			want: &wptFuzzy{MaxDifference: 3, TotalPixels: 60},
		},
		{
			name: "uppercase and spaced attributes",
			html: "<META\n  NAME = \"FUZZY\"\n  CONTENT = \"0-120;0-10\" />",
			want: &wptFuzzy{MaxDifference: 120, TotalPixels: 10},
		},
		{
			name: "after other metas in a document",
			html: `<!DOCTYPE html><html><head><meta name="assert" content="1-2;3-4"><link rel="match" href="a-ref.html"><meta name=fuzzy content="maxDifference=0-1;totalPixels=0-40000"></head><body></body></html>`,
			want: &wptFuzzy{MaxDifference: 1, TotalPixels: 40000},
		},
		{
			// sourcefile.py binds named ranges by name, not by position.
			name: "named arguments in reverse order",
			html: `<meta name="fuzzy" content="totalPixels=0-2;maxDifference=0-1">`,
			want: &wptFuzzy{MaxDifference: 1, TotalPixels: 2},
		},
		{
			// parse_ref_keyed_meta: an optional "<ref url>:" prefix keys the
			// value to one reference; the ranges follow the last colon.
			name: "reference-keyed value",
			html: `<meta name=fuzzy content="transform3d-matrix3d-001-ref.html:0-100;0-980">`,
			want: &wptFuzzy{MaxDifference: 100, TotalPixels: 980},
		},
		{
			name: "first of several fuzzy metas wins",
			html: `<meta name="fuzzy" content="0-38; 0-400"><meta name="fuzzy" content="maxDifference=0-59; totalPixels=0-600">`,
			want: &wptFuzzy{MaxDifference: 38, TotalPixels: 400},
		},
		{
			name: "malformed value",
			html: `<meta name="fuzzy" content="0-5">`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseFuzzy(tt.html)
			if tt.want == nil {
				if got != nil {
					t.Errorf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected %+v, got nil", tt.want)
			}
			if got.MaxDifference != tt.want.MaxDifference || got.TotalPixels != tt.want.TotalPixels {
				t.Errorf("got {%d, %d}, want {%d, %d}",
					got.MaxDifference, got.TotalPixels,
					tt.want.MaxDifference, tt.want.TotalPixels)
			}
		})
	}
}

func TestHasWPTFlag(t *testing.T) {
	tests := []struct {
		name string
		html string
		flag string
		want bool
	}{
		{"quoted", `<meta name="flags" content="ahem dom">`, "dom", true},
		{"unquoted name", `<meta name=flags content="dom">`, "dom", true},
		{"content before name", `<meta content="dom" name="flags" />`, "dom", true},
		{"flag absent", `<meta name="flags" content="ahem image">`, "dom", false},
		{"no flags meta", `<meta name="assert" content="dom">`, "dom", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasWPTFlag(tt.html, tt.flag); got != tt.want {
				t.Errorf("hasWPTFlag(%q, %q) = %v, want %v", tt.html, tt.flag, got, tt.want)
			}
		})
	}
}
