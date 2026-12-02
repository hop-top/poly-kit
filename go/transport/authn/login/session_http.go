package login

import (
	"context"
	"crypto/subtle"
	"net/http"
	"time"

	"hop.top/kit/go/transport/api"
)

// CSRFHeader carries a session's CSRF token on a cookie-authenticated
// write.
const CSRFHeader = "X-CSRF-Token"

const (
	cookieName     = "session"
	hostCookieName = "__Host-session"
)

// CookieName is the session cookie's name: under the __Host- prefix when the
// cookie is Secure, which a browser refuses to take from a sibling domain or
// to set over plain http.
func (s *Sessions) CookieName() string {
	if s.secure {
		return hostCookieName
	}
	return cookieName
}

// SetCookie hands the browser the session id: HttpOnly, SameSite=Lax,
// Secure and __Host- prefixed when configured, for the time the record has
// left.
func (s *Sessions) SetCookie(w http.ResponseWriter, id string, sess Session) {
	s.m.WriteSessionCookie(context.Background(), w, id, sess.Expires)
}

// ClearCookie tells the browser to drop the cookie.
func (s *Sessions) ClearCookie(w http.ResponseWriter) {
	s.m.WriteSessionCookie(context.Background(), w, "", time.Time{})
}

// IDFrom returns the session id r carries, "" when it has none.
func (s *Sessions) IDFrom(r *http.Request) string {
	c, err := r.Cookie(s.CookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

// AuthFunc authenticates a request by its session cookie, as an
// [api.AuthFunc]: the session's [api.Claims] when the cookie names a live
// session, [ErrNoSession] when the request has no session cookie, and
// [ErrInvalidSession] when it names none that lives.
//
// A write authenticated this way must also carry the session's CSRF token in
// [CSRFHeader], or it is [ErrCSRF]: a cookie is sent by the browser whoever
// asked, a header only the page's own script can add. Every method but GET,
// HEAD and OPTIONS is a write, and so is a request with no method, which is
// what an rpc call's synthetic request has (every rpc call is a POST). The
// token is compared in constant time.
func (s *Sessions) AuthFunc() api.AuthFunc {
	return func(r *http.Request) (any, error) {
		sess, err := s.Authenticate(r)
		if err != nil {
			return nil, err
		}
		return sess.Claims, nil
	}
}

// Authenticate is [Sessions.AuthFunc] returning the whole session.
func (s *Sessions) Authenticate(r *http.Request) (Session, error) {
	id := s.IDFrom(r)
	if id == "" {
		return Session{}, ErrNoSession
	}
	sess, err := s.Lookup(r.Context(), id)
	if err != nil {
		return Session{}, err
	}
	if !safeMethod(r.Method) {
		got := r.Header.Get(CSRFHeader)
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRF)) != 1 {
			return Session{}, ErrCSRF
		}
	}
	return sess, nil
}

// safeMethod reports whether a method only reads (RFC 9110 section 9.2.1,
// less TRACE). An unset method is not safe.
func safeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}
