package login_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/rpc"
)

// bearerBob accepts "Bearer bob-token" as bob, the way a verifier would.
func bearerBob(r *http.Request) (any, error) {
	tok, err := authn.BearerToken(r)
	if err != nil {
		return nil, err
	}
	if tok != "bob-token" {
		return nil, errors.New("authn: invalid token")
	}
	return api.Claims{Subject: "bob", Method: authn.MethodOIDC}, nil
}

type fixture struct {
	sessions *login.Sessions
	cookie   *http.Cookie
	csrf     string
	chain    api.AuthFunc
}

func newFixture(t *testing.T, bearer api.AuthFunc) fixture {
	t.Helper()
	s, err := login.NewSessions(login.SessionConfig{Store: login.NewMemorySessionStore()})
	require.NoError(t, err)
	id, sess, err := s.Create(context.Background(), api.Claims{Subject: "alice", Method: authn.MethodSession})
	require.NoError(t, err)
	return fixture{
		sessions: s, cookie: &http.Cookie{Name: s.CookieName(), Value: id}, csrf: sess.CSRF, chain: s.Chain(bearer),
	}
}

// who runs the chain behind api.Auth, as the api router and the mcp
// HTTP gate install it, and returns what the handler saw.
func who(t *testing.T, chain api.AuthFunc, method string, mod func(*http.Request)) (status int, subject, how string) {
	t.Helper()
	h := api.Auth(chain)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := api.ClaimsFromContext(r.Context()).(api.Claims)
		subject, how = c.Subject, c.Method
	}))
	r := httptest.NewRequest(method, "/x", nil)
	mod(r)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Code, subject, how
}

func TestChain_API(t *testing.T) {
	f := newFixture(t, bearerBob)
	cookie := func(r *http.Request) { r.AddCookie(f.cookie) }
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer bob-token") }
	badBearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }
	csrf := func(r *http.Request) { r.Header.Set(login.CSRFHeader, f.csrf) }
	stale := func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: f.cookie.Name, Value: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"})
	}
	all := func(mods ...func(*http.Request)) func(*http.Request) {
		return func(r *http.Request) {
			for _, m := range mods {
				m(r)
			}
		}
	}

	cases := []struct {
		name    string
		method  string
		mod     func(*http.Request)
		status  int
		subject string
		how     string
	}{
		{"session read", "GET", cookie, 200, "alice", "session"},
		{"session read, head", "HEAD", cookie, 200, "alice", "session"},
		{"session write with the token", "POST", all(cookie, csrf), 200, "alice", "session"},
		{"session write without the token", "POST", cookie, 401, "", ""},
		{"session delete without the token", "DELETE", cookie, 401, "", ""},
		{"bearer read", "GET", bearer, 200, "bob", "oidc"},
		{"bearer write needs no token", "POST", bearer, 200, "bob", "oidc"},
		{"cookie first when both are good", "GET", all(cookie, bearer), 200, "alice", "session"},
		{"bearer carries a write the cookie could not", "POST", all(cookie, bearer), 200, "bob", "oidc"},
		{"stale cookie, good bearer", "GET", all(stale, bearer), 200, "bob", "oidc"},
		{"stale cookie alone", "GET", stale, 401, "", ""},
		{"nothing", "GET", func(*http.Request) {}, 401, "", ""},
		{"bad bearer", "GET", badBearer, 401, "", ""},
		{"good cookie, bad bearer, read", "GET", all(cookie, badBearer), 200, "alice", "session"},
	}
	for _, c := range cases {
		status, subject, how := who(t, f.chain, c.method, c.mod)
		assert.Equal(t, c.status, status, c.name)
		assert.Equal(t, c.subject, subject, c.name)
		assert.Equal(t, c.how, how, c.name)
	}
}

func TestChain_RefusalNamesTheCookieFailure(t *testing.T) {
	f := newFixture(t, bearerBob)
	staleCookie := &http.Cookie{Name: f.cookie.Name, Value: "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"}
	for name, c := range map[string]struct {
		cookie *http.Cookie
		method string
		want   error
	}{
		"csrf":    {f.cookie, "POST", login.ErrCSRF},
		"expired": {staleCookie, "GET", login.ErrInvalidSession},
		"none":    {nil, "GET", authn.ErrNoToken},
	} {
		r := httptest.NewRequest(c.method, "/x", nil)
		if c.cookie != nil {
			r.AddCookie(c.cookie)
		}
		_, err := f.chain(r)
		assert.ErrorIs(t, err, c.want, name)
	}
}

func TestChain_SessionOnly(t *testing.T) {
	f := newFixture(t, nil)
	r := httptest.NewRequest("GET", "/x", nil)
	r.Header.Set("Authorization", "Bearer bob-token")
	_, err := f.chain(r)
	assert.ErrorIs(t, err, login.ErrNoSession, "no bearer verifier: a bearer credential buys nothing")
}

func TestChain_BearerErrorsPassThrough(t *testing.T) {
	down := func(*http.Request) (any, error) { return nil, authn.ErrKeySetUnavailable }
	f := newFixture(t, down)
	r := httptest.NewRequest("GET", "/x", nil)
	r.Header.Set("Authorization", "Bearer x")
	_, err := f.chain(r)
	assert.ErrorIs(t, err, authn.ErrKeySetUnavailable)
}

// rpcWho calls a Connect procedure behind rpc.Authenticate(chain), which
// hands the chain a synthetic request with the call's headers and no
// method: every rpc call is a POST, so every cookie-authenticated one needs
// the token.
func rpcWho(t *testing.T, chain api.AuthFunc, hdr map[string]string) (string, error) {
	t.Helper()
	const proc = "/test.v1.Who/Say"
	ic := connect.WithInterceptors(rpc.Authenticate(chain))
	mux := http.NewServeMux()
	mux.Handle(proc, connect.NewUnaryHandler(proc,
		func(ctx context.Context, _ *connect.Request[wrapperspb.StringValue]) (*connect.Response[wrapperspb.StringValue], error) {
			c, _ := rpc.ClaimsFromContext(ctx).(api.Claims)
			return connect.NewResponse(wrapperspb.String(c.Subject + "/" + c.Method)), nil
		}, ic))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	client := connect.NewClient[wrapperspb.StringValue, wrapperspb.StringValue](ts.Client(), ts.URL+proc)
	req := connect.NewRequest(wrapperspb.String("hi"))
	for k, v := range hdr {
		req.Header().Set(k, v)
	}
	resp, err := client.CallUnary(context.Background(), req)
	if err != nil {
		return "", err
	}
	return resp.Msg.GetValue(), nil
}

func TestChain_RPC(t *testing.T) {
	f := newFixture(t, bearerBob)
	cookie := f.cookie.String()

	got, err := rpcWho(t, f.chain, map[string]string{"Cookie": cookie, login.CSRFHeader: f.csrf})
	require.NoError(t, err)
	assert.Equal(t, "alice/session", got)

	_, err = rpcWho(t, f.chain, map[string]string{"Cookie": cookie})
	require.Error(t, err, "an rpc call is a write: the cookie alone is not enough")
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	_, err = rpcWho(t, f.chain, map[string]string{"Cookie": cookie, login.CSRFHeader: "forged"})
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	got, err = rpcWho(t, f.chain, map[string]string{"Authorization": "Bearer bob-token"})
	require.NoError(t, err)
	assert.Equal(t, "bob/oidc", got, "bearer needs no token")

	got, err = rpcWho(t, f.chain, map[string]string{"Cookie": cookie, "Authorization": "Bearer bob-token"})
	require.NoError(t, err)
	assert.Equal(t, "bob/oidc", got)

	_, err = rpcWho(t, f.chain, nil)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}
