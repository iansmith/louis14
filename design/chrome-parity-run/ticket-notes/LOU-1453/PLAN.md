# LOU-1453: script classes URL, fetch, Blob, FileReader (C18, PR 2)

Branch `feat/LOU-1453-url-fetch-blob`, cut from `origin/master` `1902243f`.
Builds on PR #773 (`pkg/weborigin`, `pkg/network/cors`, `images.ImageFetcher`):
no second origin or CORS check is written here.

## Blink vetting log

Vetted on 2026-12-26 against

- Chrome 159: Chromium `feb46ee808abee961e9321277b70b55697d3f8ad` ("159"), the form ported;
- the pin: Chromium `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` ("pin").

Paths are under `third_party/blink/renderer/` unless they start with `url/` or
`storage/`. Naming differs between the two: the pin has `DOMURL`,
`DOMURLUtils`, `DOMURLUtilsReadOnly` (`core/url/dom_url*.cc`); 159 renamed
them `URL`, `UrlUtils`, `UrlUtilsReadOnly` (`core/url/url.cc`,
`url_utils.cc`, `url_utils_read_only.cc`). The 159 names are ported.

## What each test needs

All three: `/common/get-host-info.sub.js` served with its `.sub.` substitutions
(`{{host}}`, `{{ports[http][0]}}` ...), `self.location.protocol`,
`HTTP_REMOTE_ORIGIN = http://www1.web-platform.test:8000` resolved by the
runner, `img.src` read back as an absolute URL, `new URL(src).origin`.

1. `image-orientation-none-cross-origin.html`: the above, `location.origin`,
   `fetch(relative)` → `Response.blob()`, `URL.createObjectURL(blob)` as an
   `<img>` source, `new FileReader()`, `addEventListener("load")`,
   `readAsDataURL(blob)`, `result` as an `<img>` source (the blob's type must
   be the response's `image/jpeg`), five `img.onload`.
2. `image-orientation-none-cross-origin-canvas.html`: an `<img>` whose image
   is already in the cache is complete in the task that set `src`
   (`ImageLoader::ShouldLoadImmediately`); `img.width` / `img.height` of an
   image with no layout object; `drawImage` reading the canvas's computed
   `image-orientation` and always respecting orientation for an image that
   would taint the canvas.
3. `image-orientation-none-cross-origin-svg.html`: as 2, plus an SVG `<image>`
   element as a `CanvasImageSource`.

None of the three needs `createPattern`, `computedStyleMap` or an image
document (PR 3 to 5). Their sibling tests do and stay red:
`-canvas-pattern.html` (`createPattern`, PR 3) and
`-canvas-css-image-value.sub.html` (`computedStyleMap`, PR 4).

Scope note: C18 words PR 3 as "`createPattern` and the canvas rule". The
canvas and svg tests are named as this PR's, so the `drawImage` half of the
rule (`RespectImageOrientationInternal`) lands here; `createPattern` and
`CanvasPattern` stay with PR 3.

## Work items

1. **KURL** — `pkg/url/kurl.go` (new). Mirrors `platform/weborigin/kurl.cc`
   (`KURL::KURL(const KURL& base, const String& relative)`, `Init`, the
   component getters, `SetProtocol` ... `SetFragmentIdentifier`) over
   Chromium's `url/url_canon_*.cc` and `url/third_party/mozilla/url_parse.cc`,
   which `pkg/url/url.go` already ports for relative references. Placed in
   `pkg/url` (held by this lane; `pkg/weborigin` is not) rather than a new
   `pkg/weborigin` file. Adds the whole-URL canonicalizer `url.go` says it
   lacks: scheme, userinfo, host (special and non-special), port, opaque
   paths. Expected values come from Chrome 159 (`chrome159.sh dump`).
2. **URL** — `pkg/js/url.go`, `url_utils.go`, `url_utils_read_only.go` (new).
   `URL::Create` (`core/url/url.cc:45,50 @ 159`; `DOMURL::Create`
   `core/url/dom_url.cc:42,48 @ pin`), `URL::URL` (:61 / :60), `parse`,
   `canParse`, `setHref`, `toJSON`; `UrlUtilsReadOnly::href/origin/host`
   (`url_utils_read_only.cc:35,43,50 @ 159`; `dom_url_utils_read_only.cc:34,41,47 @ pin`)
   and the other getters; `UrlUtils::setProtocol ... setHash`
   (`url_utils.cc:36-... @ 159`; `dom_url_utils.cc:36-... @ pin`).
   Left out: `searchParams` (`URLSearchParams`).
3. **URL File API** — `pkg/js/url_file_api.go` (new).
   `URLFileAPI::createObjectURL` / `revokeObjectURL`
   (`core/fileapi/url_file_api.cc:19,39,48 @ 159`; `:19,31,40 @ pin`).
4. **Blob** — `pkg/js/blob.go` (new). `Blob::Create` (`core/fileapi/blob.cc:148 @ 159`,
   `:154 @ pin`), `PopulateBlobData` (:181 / :187), `ClampSliceOffsets`
   (:210 / :216), `slice` (:234 / :240), `text` (:287 / :293), `arrayBuffer`
   (:299 / :305), `bytes` (:311 / :317), `NormalizeType` (:346 / :361).
   Left out: `stream()`, `textStream()`.
5. **PublicURLManager** — `pkg/js/public_url_manager.go` (new).
   `PublicURLManager::RegisterUrl(Blob*)` (`core/fileapi/public_url_manager.cc:179 @ 159`;
   `RegisterURL(URLRegistrable*)` `:147 @ pin`), `Revoke` (:212 / :180).
   The URL is `blob:<origin>/<uuid>`, `blob:null/<uuid>` for an opaque origin
   (`BlobURL::CreatePublicURL`, `platform/blob/blob_url.cc:43-60 @ pin`; at
   159 the browser makes it, `BlobURLStoreImpl::Register`,
   `storage/browser/blob/blob_url_store_impl.cc:119`). The registry also
   answers requests for its URLs: `Engine.ImageFetcher()` returns the page's
   fetcher wrapped so a registered `blob:` URL is served from the registry and
   every other request is delegated (Blink: `BlobURLLoaderFactory`, browser
   side). Layout and paint take that fetcher from the runner.
6. **FileReader** — `pkg/js/file_reader.go` (new). `FileReader::ReadInternal`
   (`core/fileapi/file_reader.cc:272 @ 159`, `:276 @ pin`), `abort`
   (:327 / :331), `result` (:362 / :366), `DidStartLoading` (:386 / :390),
   `DidFinishLoading` (:405 / :409), `FireEvent` (:481 / :483);
   `ToDataURL` (`core/fileapi/file_reader_data.cc:19 @ both`). Events are
   posted tasks: `loadstart`, then `progress` / `load` / `loadend`.
   Left out: `ThrottlingController` (four concurrent reads), `DidFail` (a blob
   here is in memory and cannot fail to read).
7. **fetch / Response / Body** — `pkg/js/global_fetch.go`, `fetch_manager.go`,
   `response.go`, `body.go` (new). `GlobalFetch::ScopedFetcher::Fetch`
   (`core/fetch/global_fetch.cc:65 @ both`), `FetchManager::Fetch`
   (`core/fetch/fetch_manager.cc:1758 @ 159`, `:1615 @ pin`),
   `FetchManager::Loader::DidReceiveResponse` (:732 / :697), `Failed`
   (:1361 / :1296, TypeError "Failed to fetch" :317 / :312);
   `Response::type/url/redirected/status/ok/statusText`
   (`core/fetch/response.cc:465-513 @ 159`, `:457-505 @ pin`);
   `Body::arrayBuffer/blob/bytes/json/text` (`core/fetch/body.cc:264-367 @ 159`,
   `:257-360 @ pin`), `RejectInvalidConsumption` (:447 / :440). The request is
   made with the page's fetcher: `images.FetcherForDocument(...).CreateRequest`
   with mode `cors` and credentials `same-origin`, then `Fetch`; the promise
   settles in a posted task. Left out: `Request`, `Headers`,
   `Response`'s constructor, `error`, `redirect`, `json` (static), `headers`,
   `clone`, `body`, `formData`, `textStream`; every `RequestInit` member but
   `mode` and `credentials`.
   Gap: `images.ImageResponse` has no MIME type and
   `pkg/images/image_fetcher.go` is not this lane's. `pkg/js` declares an
   optional interface the fetcher may implement to report the response's
   content type; the WPT fetcher implements it (wptserve's type by extension,
   or a `header(Content-Type, …)` pipe). Without it the type is "".
8. **Location** — `pkg/js/dom_location.go`. `Location::protocol/host/hostname/port/pathname/search/origin`
   (`core/frame/location.cc:100-124 @ both`) over the document URL. The
   document URL is new state: `Engine.SetDocumentURL(url)`, set by the WPT
   runner from a new `visualtest.Settings.URL`. With no URL the getters
   answer as for a null URL.
9. **HTMLImageElement** — `pkg/js/dom.go`, `html_image_element.go`.
   `src` is `[Reflect, URL]`: `Element::GetURLAttribute` →
   `Document::CompleteURL`. `width` / `height` (`core/html/html_image_element.cc:739,760 @ 159`,
   `:632 @ pin`) with `ImageLoader::DensityCorrectedNaturalSize`
   (`core/loader/image_loader.cc:925 @ 159`); `naturalWidth` /
   `naturalHeight` (:794 / :689), `complete` (:965 / :843).
   `ImageLoader::UpdateFromElement` → `ShouldLoadImmediately`
   (`core/loader/image_loader.cc:625,732 @ 159`, `:646,752 @ pin`): an image
   in the memory cache completes in the calling task; its load event stays a
   posted task (`ImageNotifyFinished`, :773 / :793). New cache query and
   `RemoveURLFromMemoryCache` in `pkg/images/loader.go`.
10. **Canvas** — `pkg/js/canvas_rendering_context_2d.go`.
    `Canvas2DRecorderContext::RespectImageOrientationInternal`
    (`modules/canvas/canvas2d/canvas_2d_recorder_context.cc:880 @ 159`, `:856 @ pin`),
    `CanvasRenderingContext2D::RespectImageOrientation`
    (`canvas_rendering_context_2d.cc:1015 @ 159`, `:1132 @ pin`),
    `HTMLCanvasElement::RespectImageOrientation`
    (`core/html/canvas/html_canvas_element.cc:2209 @ 159`, `:2046 @ pin`),
    `ImageElementBase::WouldTaintOrigin` / `GetSourceImageForCanvas`
    (`core/html/canvas/image_element_base.cc:94,51 @ 159`, `:98,55 @ pin`);
    `SVGImageElement` is an `ImageElementBase` (`core/svg/svg_image_element.cc`).
    The image loads through the element's own request (`elementImageRequest`).
11. **Runner** — `pkg/visualtest/` (affects every section): `.sub.`
    substitution for fetched scripts and style sheets, `www1.` / `www2.`
    hosts, the document URL, the registry-wrapped fetcher;
    `pkg/resource/renderer.go` takes the wrapped fetcher too.
    no Blink analog: wptserve's behavior.

## Files

New: `pkg/url/kurl.go`, `pkg/js/{url,url_utils,url_utils_read_only,url_file_api,blob,public_url_manager,file_reader,global_fetch,fetch_manager,response,body}.go`, their tests.
Changed: `pkg/js/{dom,dom_location,html_image_element,canvas_rendering_context_2d,engine}.go`,
`pkg/images/loader.go`, `pkg/resource/renderer.go`, `pkg/visualtest/{helpers,wpt_sub,wpt_image_fetcher,wpt_filesystem_path}.go`.
No exported signature outside these changes. Estimate: about two days.
