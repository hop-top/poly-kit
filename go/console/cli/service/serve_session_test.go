package service

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/svcconfig"
	_ "hop.top/kit/go/storage/kv/sqlite"
	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/authn/login/logintest"
)

// freeAddr is a loopback address nothing listens on, so the callback URL
// the provider must know is fixed before the service binds it.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return addr
}

// sessionRoot is a root serving the api service under auth.mode: session
// against idp, sessions kept in path.
func sessionRoot(t *testing.T, idp *logintest.IdP, addr, path string, opts ...func(*cli.Root)) *cli.Root {
	t.Helper()
	opts = append([]func(*cli.Root){
		WithAPI(APIConfig{Addr: addr}),
		WithSessions(SessionsConfig{Path: path}),
	}, opts...)
	r := authRoot(t, opts...)
	for _, c := range []struct{ name, effect string }{{"secret", "read"}, {"change", "write"}} {
		name := c.name
		r.Cmd.AddCommand(&cobra.Command{
			Use: name, Short: name,
			RunE:        func(cmd *cobra.Command, _ []string) error { cmd.Print(name + " done"); return nil },
			Annotations: map[string]string{"kit/side-effect": c.effect, "kit/auth-required": "true"},
		})
	}
	for k, v := range map[string]any{
		"services.api.auth.mode":                 "session",
		"services.api.auth.session.issuer":       idp.Issuer(),
		"services.api.auth.session.client_id":    idp.ClientID,
		"services.api.auth.session.redirect_url": "http://" + addr + "/oauth/login/callback",
	} {
		r.Viper.Set(k, v)
	}
	return r
}

// csrfOf reads GET .../session with the browser's cookie: the CSRF
// token the page's script sends with writes.
func csrfOf(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	resp, err := c.Get(base + "/oauth/login/session")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var info struct {
		CSRF string `json:"csrf_token"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&info))
	return info.CSRF
}

func signedIn(t *testing.T, base string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	c := &http.Client{Jar: jar}
	resp, err := c.Get(base + "/oauth/login/authorize")
	require.NoError(t, err)
	_ = resp.Body.Close()
	u, _ := url.Parse(base)
	require.NotEmpty(t, jar.Cookies(u), "the sign-in left a session cookie")
	return c
}

func send(t *testing.T, c *http.Client, method, u string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, u, nil)
	require.NoError(t, err)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var sb strings.Builder
	buf := make([]byte, 1024)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp, sb.String()
}

func TestSessionModeEndToEnd(t *testing.T) {
	idp := logintest.New(t)
	addr := freeAddr(t)
	idp.RedirectURIs = []string{"http://" + addr + "/oauth/login/callback"}
	path := filepath.Join(t.TempDir(), "state", "sessions.db")
	rec := &auditRecorder{}
	r := sessionRoot(t, idp, addr, path, WithAuditSinks(rec.spec()))
	base, stop := serveAPI(t, r)
	defer stop()
	require.Equal(t, "http://"+addr, base)

	// Nobody signed in: refused, but the sign-in routes answer.
	resp, raw := get(t, base+"/v1/commands/secret", nil)
	body := string(raw)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, _ = send(t, noFollow, http.MethodGet, base+"/oauth/login/authorize", nil)
	assert.Equal(t, http.StatusFound, resp.StatusCode, "authorize is public")
	resp, _ = send(t, noFollow, http.MethodGet, base+"/oauth/login/session", nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "session answers, with its own 401")

	// A browser signs in; its cookie authenticates reads as the person.
	c := signedIn(t, base)
	resp, body = send(t, c, http.MethodGet, base+"/v1/commands/secret", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	assert.Contains(t, body, "secret done")
	inv, _, err := rec.last(t)
	require.NoError(t, err)
	assert.Equal(t, "user-1", inv.Meta.Caller)
	assert.Equal(t, "acme", inv.Meta.Tenant)
	assert.Equal(t, "session", inv.Meta.Extra[api.ExtraAuthMethod])
	assert.Equal(t, idp.Issuer(), inv.Meta.Extra[api.ExtraAuthIssuer])
	assert.Equal(t, idp.ClientID, inv.Meta.Extra[api.ExtraAuthAuthorizedParty])

	// A write needs the session's CSRF token.
	resp, body = send(t, c, http.MethodPost, base+"/v1/commands/change", nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, body)
	csrf := csrfOf(t, c, base)
	resp, body = send(t, c, http.MethodPost, base+"/v1/commands/change", map[string]string{login.CSRFHeader: csrf})
	assert.Equal(t, http.StatusOK, resp.StatusCode, body)

	// A bearer token of the same issuer and client authenticates too, with
	// no CSRF token, and no cookie.
	tok, err := idp.Sign(map[string]any{
		"iss": idp.Issuer(), "sub": "svc-1", "aud": idp.ClientID,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	require.NoError(t, err)
	resp, body = send(t, &http.Client{}, http.MethodPost, base+"/v1/commands/change",
		map[string]string{"Authorization": "Bearer " + tok})
	assert.Equal(t, http.StatusOK, resp.StatusCode, body)
	inv, _, err = rec.last(t)
	require.NoError(t, err)
	assert.Equal(t, "svc-1", inv.Meta.Caller)
	assert.Equal(t, "oidc", inv.Meta.Extra[api.ExtraAuthMethod])

	// The same session in another process over the same file: an mcp or
	// rpc service reads what the api service issued.
	other := sessionRoot(t, idp, addr, path)
	ts, err := ResolveServeTLS(other, APIServiceName)
	require.NoError(t, err)
	u, _ := url.Parse(base)
	var ck *http.Cookie
	for _, k := range c.Jar.Cookies(u) {
		ck = k
	}
	req, _ := http.NewRequest(http.MethodPost, "http://x/rpc", nil)
	req.AddCookie(ck)
	req.Header.Set(login.CSRFHeader, csrf)
	claims, err := ts.Auth()(req)
	require.NoError(t, err)
	assert.Equal(t, "user-1", claimsSubject(claims))

	// Logout ends it everywhere.
	resp, body = send(t, c, http.MethodPost, base+"/oauth/login/logout", map[string]string{login.CSRFHeader: csrf})
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, body)
	resp, _ = send(t, c, http.MethodGet, base+"/v1/commands/secret", nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_, err = ts.Auth()(req)
	assert.Error(t, err, "the other process no longer accepts the cookie")
}

func claimsSubject(claims any) string {
	b, _ := json.Marshal(claims)
	var c struct {
		Sub string `json:"sub"`
	}
	_ = json.Unmarshal(b, &c)
	return c.Sub
}

func TestSessionMode_StoreIsOwnerOnlyFile(t *testing.T) {
	idp := logintest.New(t)
	addr := freeAddr(t)
	idp.RedirectURIs = []string{"http://" + addr + "/oauth/login/callback"}
	path := filepath.Join(t.TempDir(), "d", "sessions.db")
	r := sessionRoot(t, idp, addr, path)
	base, stop := serveAPI(t, r)
	defer stop()
	_ = signedIn(t, base)
	assertOwnerOnly(t, path)
}

func TestSessionMode_ConfigRefusals(t *testing.T) {
	idp := logintest.New(t)
	addr := freeAddr(t)
	path := filepath.Join(t.TempDir(), "sessions.db")
	for name, tc := range map[string]struct {
		set  map[string]any
		want string
	}{
		"no issuer":       {map[string]any{"services.api.auth.session.issuer": ""}, "auth.session.issuer"},
		"no client id":    {map[string]any{"services.api.auth.session.client_id": ""}, "auth.session.client_id"},
		"no redirect":     {map[string]any{"services.api.auth.session.redirect_url": ""}, "auth.session.redirect_url"},
		"plain http idp":  {map[string]any{"services.api.auth.session.issuer": "http://idp.example.com"}, "auth.session.issuer"},
		"unknown key":     {map[string]any{"services.api.auth.session.nope": "x"}, "nope"},
		"zero idle":       {map[string]any{"services.api.auth.session.idle_ttl": "0s"}, "idle_ttl"},
		"idle > absolute": {map[string]any{"services.api.auth.session.idle_ttl": "2h", "services.api.auth.session.absolute_ttl": "1h"}, "exceeds"},
		"etcd backend":    {map[string]any{"services.api.auth.session.backend": "etcd"}, "cannot hold sessions"},
		"block under another mode": {
			map[string]any{"services.api.auth.mode": "oidc", "services.api.auth.oidc.issuer": "https://x.example"},
			"auth.session",
		},
	} {
		r := sessionRoot(t, idp, addr, path)
		for k, v := range tc.set {
			r.Viper.Set(k, v)
		}
		_, err := ResolveServeTLS(r, APIServiceName)
		if assert.Error(t, err, name) {
			assert.Contains(t, err.Error(), tc.want, name)
		}
	}
	r := sessionRoot(t, idp, addr, path)
	_, err := ResolveServeTLS(r, APIServiceName)
	require.NoError(t, err)
}

func TestSessionMode_PlaintextBeyondLoopbackIsRefused(t *testing.T) {
	idp := logintest.New(t)
	path := filepath.Join(t.TempDir(), "sessions.db")
	r := sessionRoot(t, idp, "127.0.0.1:1", path)
	ts, err := ResolveServeTLS(r, APIServiceName)
	require.NoError(t, err)
	assert.NoError(t, ts.CheckSessionTransport("127.0.0.1:8080"))
	err = ts.CheckSessionTransport("0.0.0.0:8080")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "plaintext")

	// Behind a TLS-terminating proxy the cookie is Secure, and the proxy
	// carries it.
	r.Viper.Set("services.api.auth.session.secure_cookie", true)
	ts, err = ResolveServeTLS(r, APIServiceName)
	require.NoError(t, err)
	assert.NoError(t, ts.CheckSessionTransport("0.0.0.0:8080"))

	// Another mode is not asked.
	r2 := authRoot(t)
	ts, err = ResolveServeTLS(r2, APIServiceName)
	require.NoError(t, err)
	assert.NoError(t, ts.CheckSessionTransport("0.0.0.0:8080"))
}

func TestSessionMode_ServiceRefusesToStartInPlaintextBeyondLoopback(t *testing.T) {
	idp := logintest.New(t)
	r := sessionRoot(t, idp, "0.0.0.0:0", filepath.Join(t.TempDir(), "sessions.db"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r.SetArgs([]string{"service", "start", "api"})
	err := r.Execute(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "plaintext")
}

func TestSessionStoreSettingsMirrorAPIKeys(t *testing.T) {
	idp := logintest.New(t)
	addr := freeAddr(t)
	dir := t.TempDir()

	// Kit default: sqlite under the tool's data dir.
	r := authRoot(t)
	res := tlsResolver{cfg: svcconfigNew(r), svc: "api"}
	cfg, custom, err := res.sessionStoreConfig(r)
	require.NoError(t, err)
	assert.Nil(t, custom)
	assert.Equal(t, "sqlite", cfg.Backend)
	assert.Equal(t, "sessions.db", filepath.Base(cfg.Path))
	assert.Equal(t, "tool", filepath.Base(filepath.Dir(cfg.Path)))

	// Code default, then config key by key.
	r = sessionRoot(t, idp, addr, filepath.Join(dir, "code.db"))
	res = tlsResolver{cfg: svcconfigNew(r), svc: "api"}
	cfg, _, err = res.sessionStoreConfig(r)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "code.db"), cfg.Path)
	r.Viper.Set("services.api.auth.session.path", filepath.Join(dir, "cfg.db"))
	cfg, _, err = res.sessionStoreConfig(r)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "cfg.db"), cfg.Path)
	assert.Equal(t, "sqlite", cfg.Backend, "the backend keeps its default")

	// The API key store is unaffected by the session block, and the two
	// resolve through one helper.
	keys, err := res.apiKeyStoreConfig(r)
	require.NoError(t, err)
	assert.Equal(t, "apikeys.db", filepath.Base(keys.Path))
}

func TestSessionStoreCodeOptionTakesAnySCSStore(t *testing.T) {
	idp := logintest.New(t)
	addr := freeAddr(t)
	idp.RedirectURIs = []string{"http://" + addr + "/oauth/login/callback"}
	mem := login.NewMemorySessionStore()
	r := sessionRoot(t, idp, addr, filepath.Join(t.TempDir(), "sessions.db"),
		WithSessions(SessionsConfig{Path: filepath.Join(t.TempDir(), "state.db"), Store: mem}))
	base, stop := serveAPI(t, r)
	defer stop()
	c := signedIn(t, base)
	resp, body := send(t, c, http.MethodGet, base+"/v1/commands/secret", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	all, _ := mem.All()
	assert.Len(t, all, 1, "the records live in the supplied store")
}

func svcconfigNew(r *cli.Root) svcconfig.Resolver { return svcconfig.New(r.Viper) }

func assertOwnerOnly(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "the store file")
	di, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), di.Mode().Perm(), "its directory")
}
