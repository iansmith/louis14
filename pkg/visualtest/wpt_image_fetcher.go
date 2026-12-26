package visualtest

import (
	"net/http"
	neturl "net/url"
	"slices"
	"strings"

	"louis14/pkg/images"
	"louis14/pkg/network/cors"
	"louis14/pkg/network/mime"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
	stdnet "louis14/std/net"
)

// wptImageFetcher fetches images as Chrome does from a wptserve that has the
// resolver's corpus. One tree serves every WPT host, but a URL keeps its own
// host and port as its origin, and with the origin of the document that asks
// they give the response its type.
type wptImageFetcher struct {
	resolver wptResourceResolver
}

// CreateRequest makes a request of the test page, whose URL louis14 is not
// told. A document whose origin is known replaces the page's
// (images.FetcherForDocument).
func (f wptImageFetcher) CreateRequest(url string) images.ImageRequest {
	request := images.NewImageRequest(url)
	request.RequestorOrigin = weborigin.Create(f.resolver.cfg.serverOrigin())
	return request
}

// Fetch mirrors network::cors::CorsURLLoader::OnReceiveResponse
// (services/network/cors/cors_url_loader.cc:811 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :612 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a response without a
// redirect: the CORS check, then the response's type. The response's headers
// are those of the URL's ?pipe=; the .headers files that wptserve also reads
// (load_headers, handlers.py:169-181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) are not, and the corpus has none.
func (f wptImageFetcher) Fetch(request images.ImageRequest) (images.ImageResponse, error) {
	url := urlpkg.CompleteURL(request.URL, f.resolver.cfg.serverOrigin()+f.resolver.urlDir+"/")
	origin := request.RequestorOrigin
	corsFlag := !stdnet.IsDataURL(url) && cors.ShouldCheckCors(url, origin, request.Mode)
	if corsFlag {
		headers := wptPipeHeaders(url)
		if err := cors.CheckAccess(
			strings.Join(headers.Values("Access-Control-Allow-Origin"), ", "),
			strings.Join(headers.Values("Access-Control-Allow-Credentials"), ", "),
			request.Credentials, origin); err != nil {
			return images.ImageResponse{}, err
		}
	}
	data, err := f.resolver.fetch(request.URL)
	if err != nil {
		return images.ImageResponse{}, err
	}
	return images.ImageResponse{
		Data: data,
		Type: cors.CalculateResponseTainting(url, request.Mode, origin, corsFlag),
	}, nil
}

// ResponseMIMEType returns the Content-Type wptserve answers a request for
// url with: the header its ?pipe= sets, else the type of the file's
// extension, "application/octet-stream" for one that has none
// (FileHandler.get_headers, wptserve/handlers.py:234-238 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with guess_content_type, :24-29).
// A script's fetch() reads it (js's responseMIMETyper).
func (f wptImageFetcher) ResponseMIMEType(url string) string {
	if contentType := wptPipeHeaders(url).Get("Content-Type"); contentType != "" {
		return contentType
	}
	file, err := f.resolver.filesystemPath(url)
	if err != nil {
		return ""
	}
	if mimeType := mime.GetWellKnownMIMETypeFromFile(file); mimeType != "" {
		return mimeType
	}
	return "application/octet-stream"
}

// wptPipeHeaders returns the response headers that the header() functions of
// url's ?pipe= set; any other function is ignored. Mirrors wptserve's
// wrap_pipeline, which runs the last pipe parameter (third_party/wpt_tools/
// wpt/tools/wptserve/wptserve/handlers.py:144-166 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and header (pipes.py:176).
func wptPipeHeaders(url string) http.Header {
	headers := http.Header{}
	url, _, _ = strings.Cut(url, "#")
	_, rawQuery, _ := strings.Cut(url, "?")
	for _, function := range parseWPTPipe(wptPipe(rawQuery)) {
		if function.name != "header" || len(function.args) < 2 {
			continue
		}
		// The space around a header's value is not part of it once sent.
		name, value := function.args[0], strings.TrimSpace(function.args[1])
		if len(function.args) > 2 && (strings.EqualFold(function.args[2], "true") || function.args[2] == "1") {
			headers.Add(name, value)
		} else {
			headers.Set(name, value)
		}
	}
	return headers
}

// wptPipe returns the last pipe parameter of a URL's query that is not
// empty, "" for none. Mirrors wptserve's parse_qs (handlers.py:124-141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which keeps a parameter with a
// ";" in it; net/url drops one.
func wptPipe(rawQuery string) string {
	query, _ := neturl.ParseQuery(strings.ReplaceAll(rawQuery, ";", "%3B"))
	for _, pipe := range slices.Backward(query["pipe"]) {
		if pipe != "" {
			return pipe
		}
	}
	return ""
}

// wptPipeFunction is one function of a ?pipe= with its arguments.
type wptPipeFunction struct {
	name string
	args []string
}

// parseWPTPipe splits a ?pipe= into its functions: name(arg,arg)|name(arg),
// where a backslash escapes the next character of an argument. Mirrors
// PipeTokenizer (wptserve/pipes.py:46-111 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func parseWPTPipe(pipe string) []wptPipeFunction {
	var functions []wptPipeFunction
	for pipe != "" {
		end := strings.IndexAny(pipe, "(|")
		if end < 0 {
			return append(functions, wptPipeFunction{name: pipe})
		}
		function, delimiter := wptPipeFunction{name: pipe[:end]}, pipe[end]
		pipe = pipe[end+1:]
		if delimiter == '(' {
			function.args, pipe = parseWPTPipeArguments(pipe)
		} else if function.name == "" {
			continue // the separator after a ")"
		}
		functions = append(functions, function)
	}
	return functions
}

// parseWPTPipeArguments returns the arguments up to the ")" that ends them,
// or the end of the pipe, and what follows.
func parseWPTPipeArguments(pipe string) (args []string, rest string) {
	var arg strings.Builder
	for i := 0; i < len(pipe); i++ {
		switch c := pipe[i]; c {
		case ')':
			return append(args, arg.String()), pipe[i+1:]
		case ',':
			args = append(args, arg.String())
			arg.Reset()
		case '\\':
			if i++; i < len(pipe) {
				arg.WriteByte(unescapeWPTPipe(pipe[i]))
			}
		default:
			arg.WriteByte(c)
		}
	}
	return append(args, arg.String()), ""
}

func unescapeWPTPipe(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	}
	return c
}
