package login

import (
	"errors"
	"net/url"
	"strings"
)

// maxReturnLen bounds a return URL: it rides a query string and a cookie-
// less state record, and nothing legitimate is longer.
const maxReturnLen = 2048

// errReturn is the one refusal a return URL gets; it says nothing about
// which rule it broke.
var errReturn = errors.New("login: return URL not allowed")

// checkReturn accepts a post-login return target and refuses an open
// redirect. It accepts a path on this host ("/app?x=1") and an absolute
// URL whose origin is exactly one of origins. It refuses everything else:
// protocol-relative ("//host"), backslash and control characters (browsers
// read "/\host" as "//host"), user info, other schemes, other origins.
func checkReturn(raw string, origins []string) (string, error) {
	if raw == "" || len(raw) > maxReturnLen {
		return "", errReturn
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return "", errReturn
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" {
		return "", errReturn
	}
	if u.Scheme == "" && u.Host == "" {
		if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
			return "", errReturn
		}
		return raw, nil
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", errReturn
	}
	origin := u.Scheme + "://" + strings.ToLower(u.Host)
	for _, o := range origins {
		if strings.EqualFold(strings.TrimSuffix(o, "/"), origin) {
			return u.String(), nil
		}
	}
	return "", errReturn
}
