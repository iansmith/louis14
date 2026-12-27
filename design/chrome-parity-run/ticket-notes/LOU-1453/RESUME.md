# LOU-1453 resume note (paused 2026-12-26 on the orchestrator's request)

- Worktree: `/home/ubuntu/.t3/worktrees/louis14/t3-3db6cd8f-6abb751177402588`
- Branch: `feat/LOU-1453-url-fetch-blob`, pushed. Head `b1087358` (WIP commit).
- Merge-base: `origin/master` = `1902243f`; baseline `/home/ubuntu/louis14/scratch/baseline-1902243f` (no `--base-tree` for the gate).
- No PR yet. No gate run yet. No `/code-review` round yet.
- Plan: `~/.claude/ticket-LOU-1453/PLAN.md` (item 8's `Engine.SetDocumentURL`/`Settings.URL` is superseded: the document URL is carried by `doc.Source.URL` plus `doc.CommitSecurityOrigin(weborigin.SecurityOrigin{})`).

## State of the tree at `b1087358`

- Builds (`go build ./...`) and vets (`./pkg/js/ ./pkg/url/`).
- `go test ./pkg/url/ -count=1`: ok.
- `go test ./pkg/js/ -count=1`: fails exactly the 14 RED tests of `1f7a85a1`, nothing else:
  `TestBlob`, `TestLocationIsTheDocumentURL`, `TestLocationMatchesChrome159`, `TestFetch`,
  `TestFetchGoesThroughThePageFetcher`, `TestFileReader`, `TestFileReaderAbort`,
  `TestImageMatchesChrome159`, `TestImageSrcIsAnAbsoluteURL`, `TestImageLoadsABlobURL`,
  `TestURLMatchesChrome159`, `TestURLInterface`, `TestURLCreateObjectURL`, `TestObjectURLOrigin`.
- `pkg/visualtest` was not re-run since the RED commit. Then its new tests failed as intended
  (`TestImageOrigin_ForcesOrientation` www1/www2 rows, `TestImageOrigin_CanvasDrawImage`,
  `TestCanvasDrawImage_LoadedImageInTheSameTask`, `TestWPTDocumentURL`, `TestWPTSubScript`,
  `TestScriptFetchedImage`), and `TestWPTReftests/display/display-inline-001.html` failed too,
  which also fails on `origin/master` `1902243f` (pre-existing, to be named in the PR).
- `/simplify` was NOT run on the WIP commit (the pause forbids subagents). It must run over
  everything since `1f7a85a1` before the implementation commit.

## Done

1. `PLAN.md`.
2. RED commit `1f7a85a1` (tests and recorded Chrome 159 data; `/simplify` done on it).
3. `pkg/url`: `kurl.go` (Blink's `KURL`), `url_canon.go` (Chromium's whole-URL canonicalizer),
   `kurl_test.go`, and in `url.go` an unexported `mode canonMode` parameter on `doPath` and
   `doPartialPathInternal`. All 96 parse cases of `testdata/kurl_chrome159.json` match.
4. `pkg/js`: `wrapper_type_info.go` (interface binding helper), `url_utils_read_only.go`,
   `url_utils.go`, `url.go` (`domURL`, constructor, `parse`, `canParse`, attributes, `toJSON`,
   `toString`, `webkitURL`), `ctx.urlType` in `dom.go`, `registerURL(ctx)` in `Engine.Execute`.

## Half done: the exact next step

`newWrapperTypeInfo` in `pkg/js/wrapper_type_info.go` throws "Please use the 'new' operator…"
when `call.NewTarget == nil`. That is wrong: goja's `new` passes a nil newTarget to a native
constructor (`_new.exec`, vm.go:4806, calls `ctor(args, nil)`; NewTarget is set only by `super()`
and `Reflect.construct`), so every `new URL(...)` throws. A native constructor made with
`vm.ToValue(func(goja.ConstructorCall) *goja.Object)` cannot tell a call from `new`.

Measured with a scratch test (deleted, not committed):
- `vm.NewProxy(target, &goja.ProxyTrapConfig{Apply:…, Construct:…})` over a target made from
  `func(goja.FunctionCall) goja.Value` is **not** a constructor (`new` → "Value is not a
  constructor"): the target must itself be a constructor (make it with
  `func(goja.ConstructorCall) *goja.Object`). With such a target the proxy route is untested.
  What did work on the proxy: `typeof` "function", own `name`/`length`/`prototype` defined on the
  proxy, the Apply trap for `URL(1)` and `window.URL(1)`, `String(URL)` =
  `function () { [native code] }`.
- A script shim compiles in goja:
  `(function(construct, notNew) { return function(a) { if (new.target === undefined) notNew(); construct(this, arguments); }; })`.
  goja supports `new.target`; `this` then comes from `new.target.prototype`, so subclassing works.

Next step: make the interface object one of these two ways (try the proxy over a constructor
target first; fall back to the shim), keep `name`, `length`, the non-writable `prototype`,
`prototype.constructor` and `Symbol.toStringTag` as now, then run
`go test ./pkg/js/ -run 'TestURLMatchesChrome159|TestURLInterface' -count=1` and fix what the
64 setter cases and the origin column show (origin goes through `pkg/weborigin`, not my file:
if it diverges for odd hosts, report rather than edit).

## Then, in order

- `blob.go`, `public_url_manager.go`, `url_file_api.go` (`createObjectURL`/`revokeObjectURL`
  statics on `ctx.urlType`), `file_reader.go` (event target through a detached stand-in node in
  `ctx.cache`, guard in `ctx.unwrapNode`), `global_fetch.go`, `fetch_manager.go`, `response.go`,
  `body.go`; `dom_location.go` (URL decomposition, `toString`, `self.location`).
- Images: `src` getter per `Element::GetURLAttribute`, `width`/`height`/`naturalWidth`/
  `naturalHeight`/`complete`, a per-Engine list of available images (a `src` set to one
  completes synchronously, load event still posted), blob URLs through `(*Engine).ImageFetcher()`,
  revoke removing availability and cache entries, `pkg/images/loader.go` taint query and cache
  removal, `canvasImageSource` with the element's own request, the canvas's computed
  `image-orientation`, and SVG `<image>` as a source.
- Runner (`pkg/visualtest`): document URL for corpus documents (touches every section: say so),
  `.sub.` substitution of fetched scripts, `www1.`/`www2.` hosts, new tokens, `ResponseMIMEType`
  on the WPT fetcher, `fetcher = jsEng.ImageFetcher()`.
- `/simplify`, build && vet && targeted tests && commit, push; the three item tests
  (`css-images/image-orientation/image-orientation-none-cross-origin{,-svg,-canvas}.html`) at 0%;
  gate `MAX_SLOTS=2 python3 scripts/wpt-gate.py <worktree> css-images css-backgrounds css-values
  css-fonts css-masking filter-effects css-ui`; PR against `master`, `link_pull_request`,
  `/code-review high <PR>` (max 3 rounds, no checkout in `~/louis14`), no merge, final report.

## For the PR text (already decided)

Left out: `URLSearchParams`/`searchParams`; Blob `stream()`/`textStream()`; FileReader
`ThrottlingController`, `DidFail`; `Request`, `Headers`, the Response constructor and its
`error`/`redirect`/`json` statics, `headers`, `clone`, `body`, `formData`; every `RequestInit`
member but `mode` and `credentials`. `createPattern` stays with PR 3. Also to mention: the
optional `ResponseMIMEType(url) string` fetcher interface (the clean form is a field on
`images.ImageResponse`, not my file), the stale `// indirect` marker of `golang.org/x/net` if
IDNA is imported, `ctx.requireArguments` in `canvas_gradient.go` (not my file) always saying
"arguments" where `requireArgumentCount` has the right plural.

## Scratch and processes

- Background processes: none were running (no gate, sweep or test run under way); none stopped.
- Scratchpad `/tmp/claude-1000/-home-ubuntu--t3-worktrees-louis14-t3-3db6cd8f-6abb751177402588/<id>/scratchpad/`
  holds the Chromium sources read (`b159/`, `pin/`), the Chrome scenario runner (`scen/run.sh`)
  and **`master-wt/`, a detached git worktree of `origin/master`**: remove it with
  `git worktree remove` before the final report. `/tmp` may be cleared by a reboot; the sources
  can be fetched again from `raw.githubusercontent.com/chromium/chromium/<SHA>/…`.
- A `cd` persists between shell commands: begin each with `cd <worktree root>`.
