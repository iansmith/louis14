package url

// This file resolves a reference against a KURL whose scheme is not special,
// on the base's parsed parts as Chromium does (url/url_canon_relative.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad, the same file at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The parts of the result are the
// base's with some replaced, not a new parse of its text: under a base
// without a path the text is the whole base with the reference after it
// ("x://h?a" and "#f" give "x://h?a?a#f", whose query is "a").
//
// url.go's functions of the same Chromium names resolve against a base as a
// document wrote it, and return text alone; a special base goes through them
// (NewKURLWithBase).

// resolveRelativeURL resolves relative, which doIsRelativeURL found relative
// to the base whose canonical text is baseSpec and whose parts are bp. Mirrors
// DoResolveRelativeUrl (url/url_canon_relative.cc:539-625 @ feb46ee8, the
// lines that are not Windows' or a file: base's): an empty relative gives the
// base without its fragment (:565-572), one that begins with two slashes or
// backslashes keeps the scheme alone (:616-619), any other is a path, a
// query or a fragment (:622-625).
func resolveRelativeURL(baseSpec string, bp parsed, relative string) (string, parsed, bool) {
	if relative == "" {
		if bp.ref.valid {
			baseSpec = baseSpec[:len(baseSpec)-len(bp.ref.text)-1]
		}
		bp.ref = component{}
		return baseSpec, bp, true
	}
	if countConsecutiveSlashesOrBackslashes(relative) >= 2 {
		return resolveRelativeHost(bp, relative)
	}
	return resolveRelativePath(baseSpec, bp, relative)
}

// resolveRelativeHost resolves relative, which begins with two slashes or
// backslashes: it is parsed as what follows a scheme that is not special,
// where only two forward slashes begin an authority, and each of its parts,
// present or not, replaces the base's. Mirrors DoResolveRelativeHost
// (url/url_canon_relative.cc:478-521 @ feb46ee8) with ReplaceNonSpecialUrl
// (url/url_canon_non_special_url.cc:213-231 @ feb46ee8), which keeps the
// base's opaque path flag and so its canonicalizer: ReplacePathUrl
// (url/url_canon_pathurl.cc:115-124 @ feb46ee8) writes no authority.
func resolveRelativeHost(bp parsed, relative string) (string, parsed, bool) {
	source := doParseAfterNonSpecialScheme(relative)
	source.scheme = bp.scheme
	if bp.hasOpaquePath {
		return doCanonicalizePathURL(source)
	}
	return doCanonicalizeNonSpecialURL(source)
}

// resolveRelativePath resolves relative, a path with a query and a fragment,
// any of them absent. Mirrors DoResolveRelativePath
// (url/url_canon_relative.cc:317-472 @ feb46ee8), which DoResolveRelativeUrl
// calls with CanonMode::kSpecialURL for every base (:622-625): a backslash of
// relative's path is a slash.
func resolveRelativePath(baseSpec string, bp parsed, relative string) (string, parsed, bool) {
	path, query, ref := parsePath(relative)
	np := bp

	// What comes before the path (:338-365): all of a base that has no path
	// ("git://host"), its query and its fragment too; the scheme alone when
	// it has no host, so that the "/." of "git:/.//a" is not copied; else
	// the base up to its path.
	var out []byte
	switch {
	case bp.path.text == "":
		out = []byte(baseSpec)
	case !bp.host.valid:
		out = append([]byte(bp.scheme.text), ':')
	default:
		pathBegin := len(baseSpec) - len(bp.path.text)
		if bp.query.valid {
			pathBegin -= len(bp.query.text) + 1
		}
		if bp.ref.valid {
			pathBegin -= len(bp.ref.text) + 1
		}
		out = []byte(baseSpec[:pathBegin])
	}

	if path != "" {
		pathBegin := len(out)
		if isSlashOrBackslash(path[0]) {
			// The path replaces the base's (:387-393).
			out = doPath(out, path, canonSpecialURL)
		} else {
			// The path goes after the base's, cut at its last slash; a
			// base without a path gets a slash first (:394-416).
			if bp.path.text == "" {
				out = append(out, '/')
			}
			out = append(out, copyToLastSlash(bp.path.text)...)
			out, _ = doPartialPathInternal(out, pathBegin, path, canonSpecialURL, false)
		}
		// "/." is no part of the path (:418-432).
		if !bp.host.valid {
			out, pathBegin = insertSlashDot(out, pathBegin)
		}
		np.path = some(string(out[pathBegin:]))
	} else {
		// The path is the base's (:443-444).
		out = append(out, bp.path.text...)
		if query == "" {
			// The query is the base's too, copied as it is, and the
			// fragment relative's (:455-466).
			if bp.query.valid {
				out = append(out, '?')
				out = append(out, bp.query.text...)
			}
			np.ref = component{}
			out = canonicalizeQueryAndRef(out, component{}, withoutDelimiter(ref), &np)
			return string(out), np, true
		}
	}
	// The query and the fragment are relative's (:433-436, :445-453).
	np.query, np.ref = component{}, component{}
	out = canonicalizeQueryAndRef(out, withoutDelimiter(query), withoutDelimiter(ref), &np)
	return string(out), np, true
}
