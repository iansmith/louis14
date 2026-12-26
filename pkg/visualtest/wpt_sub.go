package visualtest

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// WPTServerConfig carries the hostnames and ports used to substitute WPT
// "sub" template tokens and to recognise rewritable URLs in iframe/image
// src attributes. Defaults match the canonical upstream wpt-runner config.
type WPTServerConfig struct {
	PrimaryHost string
	AltHost     string
	HTTPPort    int
	HTTPPort1   int
	HTTPSPort   int
	// HTTPSPort1 and HTTPSPublicPort are ports[https][1] and
	// ports[https-public][0].
	HTTPSPort1      int
	HTTPSPublicPort int
}

// DefaultWPTServerConfig returns the canonical upstream WPT server config:
// the hosts of serve.py's ConfigBuilder (third_party/wpt_tools/wpt/tools/
// serve/serve.py:1417 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the
// ports wptrunner gives it (TestEnvironment.build_config,
// tools/wptrunner/wptrunner/environment.py:196-208 @ a9f50e52).
func DefaultWPTServerConfig() WPTServerConfig {
	return WPTServerConfig{
		PrimaryHost:     "web-platform.test",
		AltHost:         "not-web-platform.test",
		HTTPPort:        8000,
		HTTPPort1:       8001,
		HTTPSPort:       8443,
		HTTPSPort1:      8444,
		HTTPSPublicPort: 8446,
	}
}

// wptSubdomains are the subdomains every host of the server answers under,
// each with the label the host name carries: serve.py's _subdomains (:1397
// @ a9f50e52), which ConfigBuilder IDNA-encodes (wptserve/config.py:291),
// and "" for the host itself. Of the two-label products serve.py also makes
// (_make_subdomains_product) the corpus uses none; they are not listed.
var wptSubdomains = map[string]string{
	"":       "",
	"www":    "www",
	"www1":   "www1",
	"www2":   "www2",
	"天気の良い日": "xn--n8j6ds53lwwkrqhv28a",
	"élève":  "xn--lve-6lad",
}

// wptNotSubdomain is the subdomain that has a name and no server: serve.py's
// _not_subdomains (:1403 @ a9f50e52).
const wptNotSubdomain = "nonexistent"

// host returns the name of subdomain of the server's host named name ("" the
// primary host, "alt" the alternate one): config.all_domains[name][subdomain]
// (wptserve/config.py:284-312 @ a9f50e52).
func (cfg WPTServerConfig) host(name, subdomain string) (string, bool) {
	host := cfg.PrimaryHost
	switch name {
	case "":
	case "alt":
		host = cfg.AltHost
	default:
		return "", false
	}
	label, ok := wptSubdomains[subdomain]
	if subdomain == wptNotSubdomain {
		label, ok = subdomain, true
	}
	if !ok {
		return "", false
	}
	if label == "" {
		return host, true
	}
	return label + "." + host, true
}

// hosts returns every name the server answers under: config.domains_set.
func (cfg WPTServerConfig) hosts() []string {
	var hosts []string
	for _, name := range []string{"", "alt"} {
		for subdomain := range wptSubdomains {
			host, _ := cfg.host(name, subdomain)
			hosts = append(hosts, host)
		}
	}
	return hosts
}

// port returns ports[scheme][index] of the server's config.
func (cfg WPTServerConfig) port(scheme, index string) (int, bool) {
	switch scheme + " " + index {
	case "http 0":
		return cfg.HTTPPort, true
	case "http 1":
		return cfg.HTTPPort1, true
	case "https 0":
		return cfg.HTTPSPort, true
	case "https 1":
		return cfg.HTTPSPort1, true
	case "https-public 0":
		return cfg.HTTPSPublicPort, true
	}
	return 0, false
}

// serverOrigin is the origin of the URL a test page is served at.
func (cfg WPTServerConfig) serverOrigin() string {
	return "http://" + cfg.PrimaryHost + ":" + strconv.Itoa(cfg.HTTPPort)
}

var wptTokenPattern = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// wptTokenFieldPattern splits a token into its field and up to two indexes:
// name, name[a] or name[a][b].
var wptTokenFieldPattern = regexp.MustCompile(`^([a-z]+)(?:\[([^\]]*)\])?(?:\[([^\]]*)\])?$`)

// ApplyWPTSubstitutions processes WPT sub.html template tokens in the given
// content, as wptserve's sub pipe does (wptserve/pipes.py:477-508 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). testFilePath is the filesystem
// path of the source file; wptRoot is the root of the test tree.
// location[path] is the path of the URL the file is served at
// (wptURLPath). Content without "{{" tokens is returned unchanged, and so is
// a token that names nothing of the config.
func ApplyWPTSubstitutions(content, testFilePath, wptRoot string) string {
	return ApplyWPTSubstitutionsWithConfig(content, testFilePath, wptRoot, DefaultWPTServerConfig())
}

// ApplyWPTSubstitutionsWithConfig is ApplyWPTSubstitutions with an explicit
// server config.
func ApplyWPTSubstitutionsWithConfig(content, testFilePath, wptRoot string, cfg WPTServerConfig) string {
	if !strings.Contains(content, "{{") {
		return content
	}
	locationPath := ""
	if testFilePath != "" && wptRoot != "" {
		locationPath = wptURLPath(wptRoot, testFilePath)
	}
	return wptTokenPattern.ReplaceAllStringFunc(content, func(match string) string {
		parts := wptTokenFieldPattern.FindStringSubmatch(match[2 : len(match)-2])
		if parts == nil {
			return match
		}
		field, first, second := parts[1], parts[2], parts[3]
		switch field {
		case "host":
			return cfg.PrimaryHost
		case "hosts":
			if host, ok := cfg.host(first, second); ok {
				return host
			}
		case "domains":
			if host, ok := cfg.host("", first); ok && second == "" {
				return host
			}
		case "ports":
			if port, ok := cfg.port(first, second); ok {
				return strconv.Itoa(port)
			}
		case "location":
			switch first {
			case "path":
				return locationPath
			case "host":
				return cfg.PrimaryHost + ":" + strconv.Itoa(cfg.HTTPPort)
			case "server":
				return cfg.serverOrigin()
			case "scheme":
				return "http"
			}
		}
		return match
	})
}

// stripWPTHost removes a rewritable scheme+host+port prefix from uri,
// returning the path portion (with "/../" segments normalised) and true if
// the URL matched a configured WPT host. URLs that are already plain paths
// or use unrelated hosts return (uri, false).
func stripWPTHost(uri string, cfg WPTServerConfig) (string, bool) {
	orig := uri
	switch {
	case strings.HasPrefix(uri, "http://"):
		uri = uri[len("http://"):]
	case strings.HasPrefix(uri, "https://"):
		uri = uri[len("https://"):]
	case strings.HasPrefix(uri, "//"):
		uri = uri[2:]
	default:
		return orig, false
	}
	slash := strings.IndexByte(uri, '/')
	var hostport, rest string
	if slash < 0 {
		hostport, rest = uri, "/"
	} else {
		hostport, rest = uri[:slash], uri[slash:]
	}
	host := hostport
	if colon := strings.IndexByte(hostport, ':'); colon >= 0 {
		host = hostport[:colon]
	}
	if slices.Contains(cfg.hosts(), host) {
		return path.Clean(rest), true
	}
	return orig, false
}
