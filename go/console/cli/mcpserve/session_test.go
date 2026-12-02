package mcpserve_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/mcpserve"
	"hop.top/kit/go/console/cli/service"
	"hop.top/kit/go/storage/kv"
	_ "hop.top/kit/go/storage/kv/sqlite"
	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/authn/login/logintest"
)

// issueSession is what the api service does at sign-in, from another
// process: a session in the shared sqlite file, returning the cookie and
// the CSRF token the browser holds.
func issueSession(t *testing.T, path string) (cookie *http.Cookie, csrf string) {
	t.Helper()
	store, err := kv.Open(kv.Config{Backend: "sqlite", Path: path})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	s, err := login.NewSessions(login.SessionConfig{Store: login.NewKVSessionStore(store.(kv.TTLStore))})
	require.NoError(t, err)
	id, sess, err := s.Create(context.Background(), api.Claims{Subject: "alice", Tenant: "acme", Method: "session"})
	require.NoError(t, err)
	return &http.Cookie{Name: s.CookieName(), Value: id}, sess.CSRF
}

// headerTransport adds headers to every request.
type headerTransport map[string]string

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range h {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// TestMCPServiceSessionMode pins services.mcp.auth.mode: session: a
// session the api service issued, read from the shared store, is an
// established caller on the mcp HTTP transport; every MCP call is a POST,
// so the cookie alone is refused and the CSRF token completes it.
func TestMCPServiceSessionMode(t *testing.T) {
	idp := logintest.New(t)
	path := filepath.Join(t.TempDir(), "sessions.db")
	cookie, csrf := issueSession(t, path)

	_, endpoint := startMCP(t, mcpserve.Config{}, []string{"mcp", "--mcp-addr", "127.0.0.1:0"},
		service.WithSessions(service.SessionsConfig{Path: path}),
		func(r *cli.Root) {
			r.Viper.Set("services.mcp.auth.mode", "session")
			r.Viper.Set("services.mcp.auth.session.issuer", idp.Issuer())
			r.Viper.Set("services.mcp.auth.session.client_id", idp.ClientID)
			r.Viper.Set("services.mcp.auth.session.redirect_url", "http://127.0.0.1/oauth/login/callback")
		})

	dial := func(hdr headerTransport) (*mcp.ClientSession, error) {
		c := mcp.NewClient(&mcp.Implementation{Name: "cli-test", Version: "0"}, nil)
		return c.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: endpoint,
			HTTPClient: &http.Client{Transport: hdr}}, nil)
	}
	connect := func(hdr headerTransport) error {
		sess, err := dial(hdr)
		if err == nil {
			_ = sess.Close()
		}
		return err
	}
	require.Error(t, connect(nil), "no credential, no session")
	require.Error(t, connect(headerTransport{"Cookie": cookie.String()}), "a cookie write without the CSRF token")
	require.Error(t, connect(headerTransport{"Cookie": cookie.String(), login.CSRFHeader: "forged"}))

	sess, err := dial(headerTransport{"Cookie": cookie.String(), login.CSRFHeader: csrf})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })
	text, isErr := callTool(t, sess, "secret", nil)
	require.False(t, isErr, text)
	assert.Equal(t, "unlocked", text)
}

// TestMCPServiceSessionModeRefusesPlaintextBeyondLoopback: a session
// cookie must not cross the network in the clear.
func TestMCPServiceSessionModeRefusesPlaintextBeyondLoopback(t *testing.T) {
	idp := logintest.New(t)
	r := newServeRoot(t, mcpserve.With(mcpserve.Config{InsecureNoPolicy: true}),
		service.WithSessions(service.SessionsConfig{Path: filepath.Join(t.TempDir(), "sessions.db")}),
		func(r *cli.Root) {
			r.Viper.Set("services.mcp.auth.mode", "session")
			r.Viper.Set("services.mcp.auth.session.issuer", idp.Issuer())
			r.Viper.Set("services.mcp.auth.session.client_id", idp.ClientID)
			r.Viper.Set("services.mcp.auth.session.redirect_url", "http://127.0.0.1/oauth/login/callback")
		})
	mcpCommands(r)
	err := runServeArgs(t, r, []string{"serve", "mcp", "--mcp-addr", "0.0.0.0:0"}, 2*time.Second)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "plaintext")
}
