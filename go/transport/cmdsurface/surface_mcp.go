package cmdsurface

// This surface and go/ai/toolspec/adapters/mcp.go emit the SAME tool
// shape — one MCP tool per leaf command, dotted names, the same
// inputSchema — from two projections: this one for live MCP exec,
// that one for the static `<tool> spec --dialect mcp` descriptor.
//
// The code is duplicated rather than shared because go/console/cli
// imports this package, so reaching for toolspec's cli walker here
// would close an import cycle. The type-mapping table below is small
// enough that duplicating it beats inverting the dependency graph;
// what keeps the two from drifting is the static/live parity test in
// surface_mcp_static_parity_test.go, not the duplication being
// harmless. Change one projection's shape and that test fails.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"hop.top/kit/go/transport/api"
)

// MCP JSON-RPC 2.0 error codes used by this surface.
const (
	mcpErrParse          = -32700
	mcpErrInvalidRequest = -32600
	mcpErrMethodNotFound = -32601
	mcpErrInvalidParams  = -32602
	mcpErrInternal       = -32603
)

// Default identity for the MCP server in initialize responses.
const (
	defaultMCPServerName    = "cmdsurface"
	defaultMCPServerVersion = "0.0.0"
	mcpProtocolVersion      = "2024-11-05"
	defaultMCPPath          = "/mcp"
)

// mcpConfig is the internal options bag set by MCPOption funcs.
type mcpConfig struct {
	path          string
	serverName    string
	serverVersion string

	// specVersionsSet / specVersions back WithMCPSpecVersions.
	// specVersionsSet distinguishes "option not supplied" (both
	// versions enabled, the default) from an explicit empty call
	// (WithMCPSpecVersions() with zero args), which is a mount-time
	// error.
	specVersionsSet bool
	specVersions    []MCPSpecVersion

	// cacheHintsSet / cacheTTL / cacheScope back WithMCPCacheHints.
	// Consumed by the modern handler (see surface_mcp_modern.go); validated
	// here at mount time so misconfiguration fails fast.
	cacheHintsSet bool
	cacheTTL      time.Duration
	cacheScope    MCPCacheScope

	// originAllowlist backs WithMCPOriginAllowlist. Empty means no
	// Origin check (default).
	originAllowlist []string

	// confirmKeySet / confirmKey back WithMCPConfirmationKey. A
	// non-empty key switches the modern tools/call confirmation
	// strategy from the X-Confirm-Token header gate to the MRTR
	// elicitation flow (surface_mcp_modern_confirm.go). confirmKeySet
	// distinguishes "option not supplied" (header gate, the default)
	// from an explicit call with an empty key, which is a mount-time
	// error.
	confirmKeySet bool
	confirmKey    []byte

	// maxBody backs WithMCPMaxBodyBytes; zero is the kit default.
	maxBody int64

	// protected / protectAuth back WithMCPProtectedResource;
	// protectSet records that the option was given at all.
	protected   *api.ProtectedResource
	protectAuth api.AuthFunc
	protectSet  bool
}

// MCPOption configures the MCP surface mounted by MountMCP.
//
// Deprecated: MCPOption configures MountMCP, which is deprecated.
type MCPOption func(*mcpConfig)

// WithMCPPath overrides the default mount path ("/mcp").
//
// Deprecated: an option of MountMCP, which is deprecated.
func WithMCPPath(path string) MCPOption {
	return func(c *mcpConfig) { c.path = path }
}

// WithMCPServerInfo sets the server identity returned by the
// `initialize` method. Defaults: name="cmdsurface", version="0.0.0".
//
// Deprecated: an option of MountMCP, which is deprecated.
func WithMCPServerInfo(name, version string) MCPOption {
	return func(c *mcpConfig) {
		c.serverName = name
		c.serverVersion = version
	}
}

// WithMCPConfirmationKey enables the MRTR elicitation-based
// confirmation flow for kit/requires-confirmation leaves on the
// modern (2026-07-28) tools/call path. The key is the HMAC-SHA-256
// secret protecting the integrity of the requestState the flow
// round-trips through the client; it must be non-empty or MountMCP
// fails. Deployments running multiple instances must give every
// instance the same key so a retry landing on any instance verifies
// state minted by any other — there is deliberately no
// generated-at-mount default, which would silently break exactly that
// cross-instance guarantee.
//
// Without this option the modern path keeps the X-Confirm-Token
// header gate for every client; with it, clients that declare the
// elicitation capability get the spec-native input_required
// round-trip while all other clients keep the header gate.
//
// Deprecated: an option of MountMCP, which is deprecated.
func WithMCPConfirmationKey(key []byte) MCPOption {
	return func(c *mcpConfig) {
		c.confirmKeySet = true
		c.confirmKey = append([]byte(nil), key...)
	}
}

// MountMCP mounts an MCP JSON-RPC HTTP handler at the given path on
// the router. It exposes one MCP tool per leaf where SurfaceMCP is
// enabled. Tool name = dotted leaf path (e.g. "widget.add").
//
// By default both the 2024-11-05 and 2026-07-28 protocol revisions
// are served from this one mount; WithMCPSpecVersions pins the
// enabled set. Every request is routed to exactly one revision's
// handler per the routing precedence in
// docs/adopters/guides/expose-cli-over-mcp.md — existing callers that sent
// no modern markers are unaffected by construction.
//
// Supported MCP methods (2024-11-05):
//
//	initialize  → server info + capabilities
//	ping        → empty result
//	tools/list  → enumerates tools with inputSchema derived from flags
//	              and declared positional arguments (kit/args)
//	tools/call  → invokes the leaf via bridge.Invoke; result rendered
//	              as MCP content blocks
//
// Behavior:
//   - Forces inv.Meta.Surface = SurfaceMCP for every call.
//   - Caps the request body at WithMCPMaxBodyBytes (default 1 MiB);
//     an oversized body gets HTTP 413 and a JSON-RPC -32600 error.
//   - Maps flags from request "arguments" into inv.Flags; values are
//     forwarded as-is (the bridge re-renders them with %v at apply
//     time, so the cobra leaf parses them as strings). A leaf that
//     declares positional arguments takes them as an "args" array of
//     strings, mapped to inv.Args in order (see MCPInputSchema).
//   - Result.Stdout becomes a text content block. Result.Stderr (if
//     any) becomes a second text block tagged "[stderr] ...". Non-zero
//     ExitCode sets isError:true.
//
// Deprecated: kit's MCP protocol layer is the official MCP Go SDK.
// Serve MCP with the mcp service (mcpserve.With in
// hop.top/kit/go/console/cli/mcpserve), or mount it on a Bridge by
// hand with mcpsdk.Mount, mcpsdk.Handler or mcpsdk.ServeStdio
// (hop.top/kit/go/transport/mcpsdk). MountMCP is frozen (fixes only)
// and is removed no earlier than kit 0.6.0; its handlers stay,
// unexported, as the generator of the cross-language MCP wire
// fixtures.
func MountMCP(b *Bridge, r *api.Router, opts ...MCPOption) error {
	if b == nil {
		return errors.New("cmdsurface: MountMCP: nil bridge")
	}
	if r == nil {
		return errors.New("cmdsurface: MountMCP: nil router")
	}
	cfg := defaultMCPConfig()
	for _, o := range opts {
		o(&cfg)
	}
	return mountMCP(b, r, cfg)
}

// defaultMCPConfig is the configuration MountMCP starts from before
// its options apply.
func defaultMCPConfig() mcpConfig {
	return mcpConfig{
		path:          defaultMCPPath,
		serverName:    defaultMCPServerName,
		serverVersion: defaultMCPServerVersion,
		cacheScope:    MCPCacheScopePrivate,
	}
}

// mountMCP validates cfg and mounts the MCP handlers on r. It is
// MountMCP past its argument checks and option parsing, and the
// entry point the cross-language wire-fixture generator
// (surface_mcp_fixtures_gen_test.go) mounts through, so the fixtures
// keep a generator once MountMCP and its options are removed. b and
// r are non-nil.
func mountMCP(b *Bridge, r *api.Router, cfg mcpConfig) error {
	enabled := mcpEnabledSet{legacy: true, modern: true}
	if cfg.specVersionsSet {
		var err error
		enabled, err = resolveMCPSpecVersions(cfg.specVersions)
		if err != nil {
			return err
		}
	}
	if cfg.cacheHintsSet {
		if cfg.cacheTTL < 0 {
			return errors.New("cmdsurface: WithMCPCacheHints: negative ttl")
		}
		switch cfg.cacheScope {
		case MCPCacheScopePublic, MCPCacheScopePrivate:
		default:
			return errors.New("cmdsurface: WithMCPCacheHints: unknown cache scope " + string(cfg.cacheScope))
		}
	}
	if cfg.confirmKeySet && len(cfg.confirmKey) == 0 {
		return errors.New("cmdsurface: WithMCPConfirmationKey: empty key")
	}
	if cfg.protectSet && (cfg.protected == nil || cfg.protectAuth == nil) {
		return errors.New("cmdsurface: WithMCPProtectedResource needs a resource and a verifier")
	}
	guard := mcpProtect(cfg)

	legacy := &mcpHandler{b: b, cfg: cfg}

	switch {
	case enabled.legacy && !enabled.modern:
		// Legacy only: mount today's handler directly. The dispatcher
		// is not in the path; markers are ignored exactly as today.
		r.Handle(http.MethodPost, cfg.path, mcpBodyLimit(b, cfg.maxBody, guard(legacy.serveHTTP)))
	case enabled.modern && !enabled.legacy:
		// Modern only: every request routes to the modern handler; no
		// special-casing of initialize (D2 does not apply when legacy
		// is not enabled at all).
		modern := newMCPModernHandler(b, cfg)
		r.Handle(http.MethodPost, cfg.path, mcpBodyLimit(b, cfg.maxBody, guard(func(w http.ResponseWriter, req *http.Request) {
			modernOnlyServeHTTP(modern, w, req)
		})))
		r.Handle(http.MethodGet, cfg.path, guard(mcp405Handler))
		r.Handle(http.MethodDelete, cfg.path, guard(mcp405Handler))
	default:
		// Both enabled (default): the era dispatcher decides per
		// request (D1-D4).
		modern := newMCPModernHandler(b, cfg)
		d := &mcpDispatcher{legacy: legacy, modern: modern}
		r.Handle(http.MethodPost, cfg.path, mcpBodyLimit(b, cfg.maxBody, guard(d.ServeHTTP)))
		r.Handle(http.MethodGet, cfg.path, guard(mcp405Handler))
		r.Handle(http.MethodDelete, cfg.path, guard(mcp405Handler))
	}
	if cfg.protected != nil {
		// The metadata document: the guard answers every method the
		// endpoint takes, and the preflight, at this path.
		for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodDelete} {
			r.Handle(m, cfg.protected.MetadataPath(), guard(http.NotFound))
		}
	}
	return nil
}

// mcpHandler holds the bridge + configuration for one mounted MCP
// endpoint. Stateless across requests; safe to share across goroutines
// (state lives on Bridge and Runner).
type mcpHandler struct {
	b   *Bridge
	cfg mcpConfig
}

// jsonRPCRequest is the decoded request envelope. We tolerate id
// being any JSON scalar — clients send numbers, strings, or null.
type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// jsonRPCError is the JSON-RPC error object.
type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// jsonRPCResponse is the response envelope. Exactly one of Result or
// Error is set on success / failure respectively.
type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

// serveHTTP is the JSON-RPC dispatcher. It decodes one request,
// routes by method, and writes one response.
func (h *mcpHandler) serveHTTP(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		writeJSONRPCError(w, nil, mcpErrInternal, "read request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var rpc jsonRPCRequest
	if err := json.Unmarshal(body, &rpc); err != nil {
		writeJSONRPCError(w, nil, mcpErrParse, "parse error: "+err.Error(), http.StatusBadRequest)
		return
	}
	if rpc.JSONRPC != "" && rpc.JSONRPC != "2.0" {
		writeJSONRPCError(w, rpc.ID, mcpErrInvalidRequest, "invalid jsonrpc version", http.StatusBadRequest)
		return
	}

	// No id member: a notification. JSON-RPC 2.0 forbids any reply,
	// so it is acknowledged with HTTP 202 and an empty body and is not
	// processed — the modern handler's V2 answer. An explicit "id":
	// null is a request and is answered (the id round-trips).
	if len(rpc.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch rpc.Method {
	case "initialize":
		h.handleInitialize(w, rpc)
	case "ping":
		// 2024-11-05 utility: the receiver MUST answer with an empty
		// result. Legacy era only; 2026-07-28 removed ping.
		writeJSONRPCResult(w, rpc.ID, map[string]any{}, http.StatusOK)
	case "tools/list":
		h.handleToolsList(w, rpc)
	case "tools/call":
		h.handleToolsCall(w, req, rpc)
	default:
		writeJSONRPCError(w, rpc.ID, mcpErrMethodNotFound, "method not found: "+rpc.Method, http.StatusOK)
	}
}

// handleInitialize returns the minimal MCP initialize response with
// protocol version, capabilities, and server identity.
func (h *mcpHandler) handleInitialize(w http.ResponseWriter, rpc jsonRPCRequest) {
	writeJSONRPCResult(w, rpc.ID, map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities": map[string]any{
			"tools": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    h.cfg.serverName,
			"version": h.cfg.serverVersion,
		},
	}, http.StatusOK)
}

// writeJSONRPCResult writes a successful JSON-RPC envelope.
func writeJSONRPCResult(w http.ResponseWriter, id json.RawMessage, result any, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

// writeJSONRPCError writes a JSON-RPC error envelope.
func writeJSONRPCError(w http.ResponseWriter, id json.RawMessage, code int, msg string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &jsonRPCError{Code: code, Message: msg},
	})
}

// toolName renders a leaf path as a dotted MCP tool name.
//
//	[]string{"widget","add"} -> "widget.add"
func toolName(path []string) string { return strings.Join(path, ".") }

// pathFromToolName splits a dotted MCP tool name back into a leaf
// path slice. Empty input returns nil.
func pathFromToolName(name string) []string {
	if name == "" {
		return nil
	}
	return strings.Split(name, ".")
}

// mcpJSONType maps a pflag type string to the corresponding JSON
// Schema primitive. Duplicated (intentionally) from
// go/ai/toolspec/adapters/mcp.go — see top-of-file comment.
func mcpJSONType(pflagType string) string {
	switch pflagType {
	case "bool":
		return "boolean"
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"count":
		return "integer"
	case "float32", "float64":
		return "number"
	case "stringArray", "stringSlice", "intSlice", "boolSlice":
		return "array"
	default:
		return "string"
	}
}

// flagProperty maps one pflag.Flag to a JSON Schema property object.
func flagProperty(f *pflag.Flag) map[string]any {
	t := mcpJSONType(f.Value.Type())
	prop := map[string]any{
		"type":        t,
		"description": f.Usage,
	}
	if t == "array" {
		prop["items"] = map[string]string{"type": "string"}
	}
	return prop
}

// isFlagRequired reports whether the cobra `MarkFlagRequired`
// annotation is set on f.
func isFlagRequired(f *pflag.Flag) bool {
	_, ok := f.Annotations[cobra.BashCompOneRequiredFlag]
	return ok
}

// collectFlags walks both inherited and local flags of cmd and
// returns the schema properties + required-name list, filtering out
// hidden / deprecated flags.
//
// Local flags override inherited ones of the same name; we ensure
// each flag is emitted exactly once.
func collectFlags(cmd *cobra.Command) (map[string]any, []string) {
	props := make(map[string]any)
	var required []string
	seen := make(map[string]bool)

	visit := func(f *pflag.Flag) {
		if f.Hidden || f.Deprecated != "" {
			return
		}
		if seen[f.Name] {
			return
		}
		seen[f.Name] = true
		props[f.Name] = flagProperty(f)
		if isFlagRequired(f) {
			required = append(required, f.Name)
		}
	}

	// Local first so locally-overridden flag annotations win.
	cmd.LocalFlags().VisitAll(visit)
	cmd.InheritedFlags().VisitAll(visit)
	return props, required
}
