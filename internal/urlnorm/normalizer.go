package urlnorm

import (
	"net"
	"net/url"
	"sort"
	"strings"
)

var trackingParams = map[string]struct{}{
	"fbclid": {}, "gclid": {}, "dclid": {}, "mc_cid": {}, "mc_eid": {},
}

// Normalize conservatively normalizes a URL according to Section 2, Correction #2:
// - Lowercase scheme and host (safe)
// - Drop fragments (#section)
// - Remove default ports (:80 for http, :443 for https)
// - Sort query parameters deterministically
// - Strip tracking parameters (utm_*, fbclid, etc.)
// - Preserves path case and trailing slashes (paths are case- and slash-sensitive)
func Normalize(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", &url.Error{Op: "normalize", URL: raw, Err: net.InvalidAddrError("unsupported URL scheme")}
	}

	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = "" // Drop fragment

	host := u.Hostname()
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		u.Host = host
	}
	u.User = nil

	// Strip tracking parameters and sort query keys
	query := u.Query()
	for key := range query {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") {
			query.Del(key)
			continue
		}
		if _, ok := trackingParams[lower]; ok {
			query.Del(key)
		}
	}

	// Deterministic parameter sorting
	if len(query) > 0 {
		keys := make([]string, 0, len(query))
		for k := range query {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		var pairs []string
		for _, k := range keys {
			vals := query[k]
			sort.Strings(vals)
			for _, v := range vals {
				pairs = append(pairs, url.QueryEscape(k)+"="+url.QueryEscape(v))
			}
		}
		u.RawQuery = strings.Join(pairs, "&")
	} else {
		u.RawQuery = ""
	}

	// Note: We do NOT trim trailing slashes from path, because /page and /page/
	// are not guaranteed to be identical on the web.
	return u.String(), nil
}
