package login_test

import (
	"fmt"
	"net/http"

	"hop.top/kit/go/transport/api"
	"hop.top/kit/go/transport/authn"
	"hop.top/kit/go/transport/authn/login"
	"hop.top/kit/go/transport/cmdsurface"
)

// A host that signs people in through its OpenID provider, holds them as
// sessions, and guards its own routes with one chain: the session cookie,
// then a bearer token of the same issuer.
func Example() {
	sessions, err := login.NewSessions(login.SessionConfig{
		Store:  login.NewMemorySessionStore(), // login.NewKVSessionStore(kv) to survive a restart
		Secure: true,
	})
	if err != nil {
		panic(err)
	}
	cfg := login.Config{
		Issuer:        "https://login.example.com",
		ClientID:      "web",
		RedirectURL:   "https://app.example.com/oauth/login/callback",
		ReturnOrigins: []string{"https://app.example.com"},
		Sessions:      sessions,
	}

	bearer, err := authn.NewOIDC(cfg.Issuer, authn.Remote{}, authn.Options{Audience: []string{cfg.ClientID}})
	if err != nil {
		panic(err)
	}
	router := api.NewRouter(api.WithOuterMiddleware(api.Auth(sessions.Chain(bearer.AuthFunc()))))
	router.Handle(http.MethodGet, "/api/me", func(w http.ResponseWriter, r *http.Request) {
		who, _ := api.IdentityOf(api.ClaimsFromContext(r.Context()))
		fmt.Fprintln(w, who)
	})

	// The sign-in routes answer before a session exists, so a real host
	// mounts them outside the guard (a kit service does this for them).
	open := api.NewRouter()
	if err := login.Mount(open, cfg, cmdsurface.NewInMemoryPKCEStateStore()); err != nil {
		panic(err)
	}
	for _, r := range cfg.Routes() {
		fmt.Println(r.Method, r.Path)
	}
	// Output:
	// GET /oauth/login/authorize
	// GET /oauth/login/callback
	// GET /oauth/login/session
	// POST /oauth/login/logout
}
