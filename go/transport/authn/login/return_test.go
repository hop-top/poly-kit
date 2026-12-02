package login

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckReturn(t *testing.T) {
	origins := []string{"https://app.example.com", "http://localhost:3000/"}
	cases := []struct {
		raw  string
		want string // "" = refused
	}{
		{"/", "/"},
		{"/dashboard?tab=2", "/dashboard?tab=2"},
		{"https://app.example.com/home", "https://app.example.com/home"},
		{"HTTPS://APP.EXAMPLE.COM/home", "https://APP.EXAMPLE.COM/home"},
		{"http://localhost:3000/x", "http://localhost:3000/x"},

		{"", ""},
		{"dashboard", ""}, // relative to nothing
		{"//", ""},
		{"///evil.example", ""},
		{"//evil.example/x", ""},      // protocol-relative
		{"/\\evil.example", ""},       // browsers read this as //evil.example
		{"\\\\evil.example", ""},      //
		{"https://evil.example/", ""}, // other origin
		{"https://app.example.com.evil.example", ""},
		{"https://app.example.com@evil.example/", ""}, // user info
		{"https://user:pw@app.example.com/", ""},
		{"http://app.example.com/", ""},       // scheme is part of the origin
		{"https://app.example.com:8443/", ""}, // so is the port
		{"javascript:alert(1)", ""},
		{"data:text/html,x", ""},
		{"mailto:a@b.example", ""},
		{"/ok\r\nSet-Cookie: x=1", ""}, // header splitting
		{"/ok\x00", ""},
		{"/" + strings.Repeat("a", maxReturnLen), ""},
	}
	for _, c := range cases {
		got, err := checkReturn(c.raw, origins)
		if c.want == "" {
			assert.Error(t, err, "%q", c.raw)
			assert.Empty(t, got, "%q", c.raw)
			continue
		}
		assert.NoError(t, err, "%q", c.raw)
		assert.Equal(t, c.want, got, "%q", c.raw)
	}
}
