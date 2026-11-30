package llm

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Spec is a provider named by its parts, not by a URI string. Building
// "scheme://" + model + "?base_url=" + u by hand lets a model name
// holding "?" or "&" add params of its own, among them a base_url that
// takes the API key to another host. A Spec keeps each part where it
// is: [Spec.URI] escapes them, and [ResolveSpec] and [LoadConfigSpec]
// then run the same pipeline, with the same guards (key endpoint,
// hosted key bound to its default endpoint, base URL checks), as the
// URI they stand for.
type Spec struct {
	Scheme  string
	Model   string
	BaseURL string // the base_url param; empty for the provider's own
	APIKey  string // the api_key param; empty to resolve it as ApplyAPIKey does
	// Params are the other params. base_url and api_key belong in
	// BaseURL and APIKey: naming either here is an error.
	Params map[string]string
}

// URI renders s as an escaped provider URI that [ParseURI] reads back
// as the same parts. It holds the key when APIKey is set: never log it
// (see [RedactURI]).
func (s Spec) URI() (string, error) {
	if s.Scheme == "" {
		return "", errors.New("llm: spec: empty scheme")
	}
	for _, r := range s.Scheme {
		if !schemeRune(r) {
			return "", fmt.Errorf("llm: spec: invalid scheme %q", s.Scheme)
		}
	}
	for k := range s.Params {
		switch k {
		case "":
			return "", errors.New("llm: spec: empty param name")
		case "base_url":
			return "", errors.New("llm: spec: set base_url in BaseURL, not Params")
		case "api_key":
			return "", errors.New("llm: spec: set api_key in APIKey, not Params")
		}
	}

	var q []string
	add := func(k, v string) { q = append(q, escapeParam(k)+"="+escapeParam(v)) }
	names := make([]string, 0, len(s.Params))
	for k := range s.Params {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		add(k, s.Params[k])
	}
	if s.BaseURL != "" {
		add("base_url", s.BaseURL)
	}
	if s.APIKey != "" {
		add("api_key", s.APIKey)
	}

	uri := s.Scheme + "://" + escapeModel(s.Model)
	if len(q) > 0 {
		uri += "?" + strings.Join(q, "&")
	}
	return uri, nil
}

// ResolveSpec is [Resolve] for a [Spec].
func ResolveSpec(s Spec, opts ...ResolveOption) (Provider, error) {
	return DefaultRegistry.ResolveSpec(s, opts...)
}

// ResolveSpec is [Registry.Resolve] for a [Spec].
func (r *Registry) ResolveSpec(s Spec, opts ...ResolveOption) (Provider, error) {
	uri, err := s.URI()
	if err != nil {
		return nil, err
	}
	return r.Resolve(uri, opts...)
}

// LoadConfigSpec is [LoadConfig] for a [Spec]. A zero Spec is not the
// default provider: it has no scheme, which is an error.
func LoadConfigSpec(s Spec) (ResolvedConfig, error) {
	uri, err := s.URI()
	if err != nil {
		return ResolvedConfig{}, err
	}
	return LoadConfig(uri)
}

func schemeRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
		r == '-' || r == '.' || r == '_' || r == '+'
}

// escapeModel percent-escapes everything in a model but unreserved
// characters, "/" and "@", so ":" cannot pass for a host:port and "?",
// "&", "#" and "%" stay text.
func escapeModel(s string) string { return escapeExcept(s, "/@") }

// escapeParam percent-escapes a param name or value as [ParseURI]
// decodes it: "&", "#", "%", "+" and "=" are escaped, ":" "/" "@" kept
// for readability.
func escapeParam(s string) string { return escapeExcept(s, ":/@") }

func escapeExcept(s, keep string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '-' || c == '.' || c == '_' || c == '~' || strings.IndexByte(keep, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}
