package rpcserve_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/rpcserve"
	"hop.top/kit/go/console/cli/service"
	"hop.top/kit/go/storage/kv"
	_ "hop.top/kit/go/storage/kv/sqlite"
	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/authn/login/logintest"
)

// TestRPCServiceSessionMode pins services.rpc.auth.mode: session over
// every protocol: a session the api service issued, read from the shared
// store, is an established caller; an rpc call is a POST, so the cookie
// alone is Unauthenticated and the CSRF token completes it.
func TestRPCServiceSessionMode(t *testing.T) {
	idp := logintest.New(t)
	path := filepath.Join(t.TempDir(), "sessions.db")
	store, err := kv.Open(kv.Config{Backend: "sqlite", Path: path})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	s, err := login.NewSessions(login.SessionConfig{Store: login.NewKVSessionStore(store.(kv.TTLStore))})
	require.NoError(t, err)
	id, sess, err := s.Create(context.Background(), api.Claims{Subject: "alice", Tenant: "acme", Method: "session"})
	require.NoError(t, err)
	cookie := (&http.Cookie{Name: s.CookieName(), Value: id}).String()

	_, base := startRPC(t, rpcserve.With(rpcserve.Config{}), []string{"rpc", "--rpc-addr", "127.0.0.1:0"},
		service.WithSessions(service.SessionsConfig{Path: path}),
		func(r *cli.Root) {
			r.Viper.Set("services.rpc.auth.mode", "session")
			r.Viper.Set("services.rpc.auth.session.issuer", idp.Issuer())
			r.Viper.Set("services.rpc.auth.session.client_id", idp.ClientID)
			r.Viper.Set("services.rpc.auth.session.redirect_url", "http://127.0.0.1/oauth/login/callback")
		})

	for _, proto := range protocols {
		t.Run(proto.name, func(t *testing.T) {
			c := client(base, proto)
			resp, err := c.Invoke(t.Context(), call("secret",
				http.Header{"Cookie": {cookie}, login.CSRFHeader: {sess.CSRF}}))
			require.NoError(t, err)
			assert.Equal(t, "unlocked", resp.Msg.GetStdout())

			_, err = c.Invoke(t.Context(), call("ping", http.Header{"Cookie": {cookie}}))
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "cookie without the CSRF token")
			_, err = c.Invoke(t.Context(), call("ping", http.Header{"Cookie": {cookie}, login.CSRFHeader: {"forged"}}))
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			_, err = c.Invoke(t.Context(), call("ping", nil))
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "no credential")
		})
	}
}

// TestRPCServiceSessionModeRefusesPlaintextBeyondLoopback: a session
// cookie must not cross the network in the clear.
func TestRPCServiceSessionModeRefusesPlaintextBeyondLoopback(t *testing.T) {
	idp := logintest.New(t)
	r := newServeRoot(t, rpcserve.With(rpcserve.Config{InsecureNoPolicy: true}),
		service.WithSessions(service.SessionsConfig{Path: filepath.Join(t.TempDir(), "sessions.db")}),
		func(r *cli.Root) {
			r.Viper.Set("services.rpc.auth.mode", "session")
			r.Viper.Set("services.rpc.auth.session.issuer", idp.Issuer())
			r.Viper.Set("services.rpc.auth.session.client_id", idp.ClientID)
			r.Viper.Set("services.rpc.auth.session.redirect_url", "http://127.0.0.1/oauth/login/callback")
		})
	rpcCommands(r)
	err := runServeArgs(t, r, []string{"serve", "rpc", "--rpc-addr", "0.0.0.0:0"}, 2*time.Second)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "plaintext")
}
