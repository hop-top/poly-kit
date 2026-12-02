package login

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"hop.top/kit/go/transport/authn"
)

const (
	// discoveryTTL is how long resolved endpoints are used before they are
	// fetched again.
	discoveryTTL = time.Hour
	// discoveryMinRetry is the least time between two failed fetches.
	discoveryMinRetry = 5 * time.Second
	// maxDiscoveryBytes bounds the discovery document.
	maxDiscoveryBytes = 1 << 20
	// discoveryTimeout bounds one fetch when no client is given.
	discoveryTimeout = 10 * time.Second
)

// discoverer resolves an issuer's authorization and token endpoints from
// its OpenID discovery document, on the first sign-in rather than at
// start, and again once they are an hour old.
type discoverer struct {
	issuer string
	client *http.Client
	now    func() time.Time

	mu      sync.Mutex
	ep      oauth2.Endpoint
	fetched time.Time
	failed  time.Time
	lastErr error
}

func newDiscoverer(issuer string, client *http.Client) *discoverer {
	if client == nil {
		client = &http.Client{Timeout: discoveryTimeout}
	}
	return &discoverer{issuer: issuer, client: client, now: time.Now}
}

func (d *discoverer) endpoint(ctx context.Context) (oauth2.Endpoint, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	if d.ep.AuthURL != "" && now.Sub(d.fetched) < discoveryTTL {
		return d.ep, nil
	}
	if d.lastErr != nil && now.Sub(d.failed) < discoveryMinRetry {
		return d.staleOr(d.lastErr)
	}
	ep, err := d.fetch(ctx)
	if err != nil {
		d.failed, d.lastErr = now, err
		return d.staleOr(err)
	}
	d.ep, d.fetched, d.lastErr = ep, now, nil
	return ep, nil
}

// staleOr serves the last good endpoints through an outage: a sign-in that
// worked an hour ago still has somewhere to go.
func (d *discoverer) staleOr(err error) (oauth2.Endpoint, error) {
	if d.ep.AuthURL != "" {
		return d.ep, nil
	}
	return oauth2.Endpoint{}, err
}

func (d *discoverer) fetch(ctx context.Context) (oauth2.Endpoint, error) {
	u := strings.TrimSuffix(d.issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return oauth2.Endpoint{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return oauth2.Endpoint{}, fmt.Errorf("login: discovery: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return oauth2.Endpoint{}, fmt.Errorf("login: discovery: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDiscoveryBytes+1))
	if err != nil || len(body) > maxDiscoveryBytes {
		return oauth2.Endpoint{}, fmt.Errorf("login: discovery: unreadable document")
	}
	var doc struct {
		Issuer string `json:"issuer"`
		Auth   string `json:"authorization_endpoint"`
		Token  string `json:"token_endpoint"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return oauth2.Endpoint{}, fmt.Errorf("login: discovery: %w", err)
	}
	// OpenID Connect Discovery §4.3: the document names the issuer it was
	// fetched for, or it is another provider's.
	if doc.Issuer != d.issuer {
		return oauth2.Endpoint{}, fmt.Errorf("login: discovery names issuer %q, not %q", doc.Issuer, d.issuer)
	}
	for _, e := range []struct{ name, url string }{{"authorization_endpoint", doc.Auth}, {"token_endpoint", doc.Token}} {
		if e.url == "" {
			return oauth2.Endpoint{}, fmt.Errorf("login: discovery names no %s", e.name)
		}
		if err := authn.CheckURL(e.url); err != nil {
			return oauth2.Endpoint{}, fmt.Errorf("login: discovery %s: %w", e.name, err)
		}
	}
	return oauth2.Endpoint{AuthURL: doc.Auth, TokenURL: doc.Token, AuthStyle: oauth2.AuthStyleInParams}, nil
}
