package logintest

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hop.top/xrr"
	xrrhttp "hop.top/xrr/adapters/http"
)

// CassetteClient is an http.Client whose transport replays the recorded
// exchanges under dir, or records them through the live network when
// XRR_MODE=record. It is for the replayable half of a sign-in: a provider's
// discovery document and key set. An authorization code is single use and
// bound to its PKCE verifier, so the flow itself runs against [IdP], never
// from a recording.
func CassetteClient(t testing.TB, dir string) *http.Client {
	t.Helper()
	mode := xrr.Mode(os.Getenv("XRR_MODE"))
	if mode == "" {
		mode = xrr.ModeReplay
	}
	if mode == xrr.ModeRecord {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &http.Client{Transport: &cassetteTransport{
		session: xrr.NewSession(mode, xrr.NewFileCassette(filepath.Clean(dir))),
		adapter: xrrhttp.NewAdapter(),
		base:    http.DefaultTransport,
	}}
}

type cassetteTransport struct {
	session *xrr.FileSession
	adapter *xrrhttp.Adapter
	base    http.RoundTripper
}

func (c *cassetteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	resp, err := c.session.Record(req.Context(), c.adapter,
		&xrrhttp.Request{Method: req.Method, URL: req.URL.String(), Body: string(body)},
		func() (xrr.Response, error) {
			req.Body = io.NopCloser(strings.NewReader(string(body)))
			r, err := c.base.RoundTrip(req)
			if err != nil {
				return nil, err
			}
			defer func() { _ = r.Body.Close() }()
			b, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			return &xrrhttp.Response{Status: r.StatusCode, Body: string(b)}, nil
		})
	if err != nil {
		return nil, err
	}
	var status int
	var out string
	switch v := resp.(type) {
	case *xrrhttp.Response:
		status, out = v.Status, v.Body
	case *xrr.RawResponse:
		switch s := v.Payload["status"].(type) {
		case int:
			status = s
		case float64:
			status = int(s)
		}
		out, _ = v.Payload["body"].(string)
	default:
		return nil, fmt.Errorf("logintest: unexpected cassette response %T", resp)
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(out)),
		Request:    req,
	}, nil
}
