package js

import (
	"crypto/rand"
	"fmt"

	"louis14/pkg/images"
	"louis14/pkg/network/cors"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

// publicURLManager holds the blob: URLs a document has registered: Blink's
// PublicURLManager (core/fileapi/public_url_manager.h and .cc, lines cited
// @ feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's registers them in the
// browser's BlobURLStore, which every document of the storage partition
// reads; here the manager is the store, so a blob: URL names a blob only in
// the document that registered it.
type publicURLManager struct {
	urls map[string]*blob
}

// registerURL mirrors PublicURLManager::RegisterUrl(Blob*) (:179;
// RegisterURL, :147) with BlobURL::CreatePublicURL
// (platform/blob/blob_url.cc:42, :43) and CreateBlobUrl
// (third_party/blink/common/blob/blob_url.cc:15 @ feb46ee8;
// BlobURL::CreateBlobURL, platform/blob/blob_url.cc:57 @ a9f50e52): a new
// URL of the document's origin, "null" for an origin that is opaque or, in
// louis14 alone, not known.
func (m *publicURLManager) registerURL(origin weborigin.SecurityOrigin, b *blob) string {
	serializedOrigin := "null"
	if !origin.IsZero() {
		serializedOrigin = origin.ToString()
	}
	url := "blob:" + serializedOrigin + "/" + generateRandomV4UUID()
	if m.urls == nil {
		m.urls = map[string]*blob{}
	}
	m.urls[url] = b
	return url
}

// revoke mirrors PublicURLManager::Revoke (:212, :180). Its test that the
// URL has the document's origin is implied here: the store holds only URLs
// this document registered.
func (m *publicURLManager) revoke(url urlpkg.KURL) {
	// Don't bother trying to revoke URLs that can't have been registered
	// anyway.
	if !url.ProtocolIs("blob") || url.HasFragmentIdentifier() {
		return
	}
	delete(m.urls, url.GetString())
}

// resolve returns the blob url names, nil when it names none. A fragment is
// not part of the name (BlobUrlRegistry::GetBlobFromUrl with
// BlobUrlUtils::ClearUrlFragment,
// storage/browser/blob/blob_url_registry.cc:187 at both SHAs).
func (m *publicURLManager) resolve(url urlpkg.KURL) *blob {
	if !url.ProtocolIs("blob") {
		return nil
	}
	url.RemoveFragmentIdentifier()
	return m.urls[url.GetString()]
}

// blobURLFetcher answers the request of a blob: URL with the blob the URL
// named when the fetcher was made, nil when it named none:
// PublicURLManager::Resolve (:234, :202), which gives a request the
// URLLoaderFactory of its blob, so that revoking the URL afterwards does not
// fail the request. The response is the blob's bytes with its type as the
// Content-Type, of the origin that registered the URL; a URL that named no
// blob is a network error.
type blobURLFetcher struct {
	blob *blob
}

func (f blobURLFetcher) CreateRequest(url string) images.ImageRequest {
	return images.NewImageRequest(url)
}

func (f blobURLFetcher) Fetch(request images.ImageRequest) (images.ImageResponse, error) {
	if f.blob == nil {
		return images.ImageResponse{}, fmt.Errorf("no blob is registered for %s", request.URL)
	}
	return images.ImageResponse{Data: f.blob.data, Type: cors.FetchResponseTypeBasic}, nil
}

// ResponseMIMEType is the responseMIMETyper of a blob: URL.
func (f blobURLFetcher) ResponseMIMEType(string) string {
	if f.blob == nil {
		return ""
	}
	return f.blob.contentType
}

// fetcherForURL returns the fetcher that loads url for the page: for a
// blob: URL the loader of the blob the document's blob URL store has for it
// now, for any other the page's fetcher, nil when it has none. It is asked
// for every image the page loads, so it reads only the scheme of a url that
// is not a blob: URL, which may be a data: URL of megabytes.
func (e *Engine) fetcherForURL(url string) images.ImageFetcher {
	if urlpkg.ProtocolIs(url, "blob") {
		return blobURLFetcher{blob: e.publicURLs.resolve(urlpkg.NewKURL(url))}
	}
	return e.imageFetcher
}

// ImageFetcher returns the fetcher layout and paint load the images of the
// page's documents through once its scripts have run: the fetcher of
// SetImageFetcher, with a blob: URL answered by the blob URL store
// (fetcherForURL). Nil for a page without a fetcher, as pkg/images tells
// such a page (ImageLoadIsAttempted): layout and paint then load only data:
// URLs, and not the blob: URL that script loads without a page fetcher
// (updateImageFromElement), which differs from Blink.
func (e *Engine) ImageFetcher() images.ImageFetcher {
	if e.imageFetcher == nil {
		return nil
	}
	return pageImageFetcher{e}
}

// pageImageFetcher is the fetcher of Engine.ImageFetcher.
type pageImageFetcher struct {
	engine *Engine
}

func (f pageImageFetcher) CreateRequest(url string) images.ImageRequest {
	// The request of a blob: URL does not depend on its blob, which Fetch
	// resolves.
	if urlpkg.ProtocolIs(url, "blob") {
		return blobURLFetcher{}.CreateRequest(url)
	}
	return f.engine.imageFetcher.CreateRequest(url)
}

func (f pageImageFetcher) Fetch(request images.ImageRequest) (images.ImageResponse, error) {
	return f.engine.fetcherForURL(request.URL).Fetch(request)
}

// generateRandomV4UUID mirrors base::Uuid::GenerateRandomV4 (base/uuid.cc:73
// at both SHAs) with AsLowercaseString (:149): 122 random bits in the
// canonical lower-case form.
func generateRandomV4UUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])  // never fails (crypto/rand)
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
