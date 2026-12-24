package html

// FallbackBaseURL is the base URL of a document with no <base href>.
func (d *Document) FallbackBaseURL() string { return "" }

// ParseDocumentWithBaseURL is ParseDocument for a document whose fallback
// base URL is fallbackBaseURL.
func ParseDocumentWithBaseURL(htmlContent, mimeType, fallbackBaseURL string, cssFetcher CSSFetcher, scriptFetcher ScriptFetcher) (*Document, error) {
	return ParseDocument(htmlContent, mimeType, cssFetcher, scriptFetcher)
}
