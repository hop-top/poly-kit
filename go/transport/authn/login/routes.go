package login

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"hop.top/kit/go/transport/api"
)

// defaultReturn is where a sign-in with no return_to ends.
const defaultReturn = "/"

// SignIn starts the session of a person [Config] verified: it renews any
// session the browser came with (scs deletes the old id and issues a fresh
// one, carrying nothing over), sets its cookie and redirects to the return
// URL (or "/"). Config uses it as the default [Config.OnLogin]; a host that
// wraps its own OnLogin calls it from there.
//
// Never reusing the old id is what defeats session fixation: a cookie
// planted in the browser before the sign-in is dead after it.
func (s *Sessions) SignIn(w http.ResponseWriter, r *http.Request, id Identity) error {
	sid, sess, err := s.start(r.Context(), s.IDFrom(r), id.Claims)
	if err != nil {
		return err
	}
	s.SetCookie(w, sid, sess)
	to := id.ReturnURL
	if to == "" {
		to = defaultReturn
	}
	http.Redirect(w, r, to, http.StatusFound)
	return nil
}

// sessionInfo is what GET .../session answers: who the cookie is, and the
// CSRF token the page's script sends with its writes.
type sessionInfo struct {
	Subject   string    `json:"sub"`
	Tenant    string    `json:"tenant,omitempty"`
	Scopes    []string  `json:"scopes,omitempty"`
	CSRFToken string    `json:"csrf_token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// mountSessionRoutes registers the routes that read and end a session.
// They authenticate by the cookie themselves, so a service may let them
// past its bearer guard.
func (s *Sessions) mountSessionRoutes(r *api.Router, base string) {
	r.Handle(http.MethodGet, base+"/session", s.handleSession)
	r.Handle(http.MethodPost, base+"/logout", s.handleLogout)
}

func (s *Sessions) handleSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sess, err := s.Authenticate(r)
	if err != nil {
		s.refuse(w, err)
		return
	}
	api.JSON(w, http.StatusOK, sessionInfo{
		Subject: sess.Claims.Subject, Tenant: sess.Claims.Tenant, Scopes: sess.Claims.Scopes,
		CSRFToken: sess.CSRF,
		ExpiresAt: sess.Expires,
	})
}

// handleLogout ends the session: the record is deleted, so the cookie is
// dead even if the browser keeps it. A cookie that names no live session is
// answered the same way (there is nothing left to end, and no token to
// check); a live one needs its CSRF token.
func (s *Sessions) handleLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	_, err := s.Authenticate(r)
	switch {
	case err == nil, errors.Is(err, ErrNoSession), errors.Is(err, ErrInvalidSession):
	default:
		s.refuse(w, err)
		return
	}
	if id := s.IDFrom(r); id != "" {
		if err := s.Delete(r.Context(), id); err != nil {
			api.Error(w, http.StatusServiceUnavailable, &api.APIError{
				Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "session store unavailable",
			})
			return
		}
	}
	s.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// refuse answers a failed session authentication with fixed text.
func (s *Sessions) refuse(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrCSRF):
		api.Error(w, http.StatusForbidden, &api.APIError{
			Status: http.StatusForbidden, Code: "csrf_required", Message: "CSRF token required",
		})
	case errors.Is(err, ErrNoSession), errors.Is(err, ErrInvalidSession):
		api.WriteUnauthenticated(w, "", "not signed in")
	default:
		api.Error(w, http.StatusServiceUnavailable, &api.APIError{
			Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "session store unavailable",
		})
	}
}

// routeBase is the path the sign-in routes live under: {prefix}/{name}.
func (c Config) routeBase() string {
	prefix := strings.TrimSpace(c.Prefix)
	if prefix == "" {
		prefix = "/oauth"
	}
	for len(prefix) > 1 && strings.HasSuffix(prefix, "/") {
		prefix = prefix[:len(prefix)-1]
	}
	return prefix + "/" + c.name()
}
