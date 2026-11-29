// Package ollama implements the Ollama LLM adapter using a thin HTTP
// client that speaks the Ollama REST API directly, avoiding the heavy
// ollama/ollama dependency tree.
//
// Scheme: ollama
// Default base URL: http://localhost:11434
// Implements: [llm.Provider], [llm.Completer], [llm.Streamer]
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"hop.top/kit/go/ai/llm"
	llmerrors "hop.top/kit/go/ai/llm/errors"
	"hop.top/kit/go/ai/llm/internal/secret"
)

const (
	scheme         = "ollama"
	defaultBaseURL = "http://localhost:11434"
	chatEndpoint   = "/api/chat"
)

// A local runtime: OLLAMA_API_KEY is sent when set, as
// "Authorization: Bearer <key>" (ollama.com's API, an authenticating
// proxy in front of ollama), and never required. The aim catalog has no
// local ollama entry, only the hosted ollama-cloud.
func init() {
	llm.Register(scheme, New, llm.Declaration{
		Key:       &llm.ProviderKey{EnvVars: []string{"OLLAMA_API_KEY"}, Optional: true},
		Endpoints: []string{defaultBaseURL},
	})
}

// Adapter is the Ollama provider. It implements [llm.Provider],
// [llm.Completer], and [llm.Streamer].
type Adapter struct {
	baseURL string
	model   string
	apiKey  string
	client  *http.Client
}

// New creates a new Ollama adapter from resolved config.
// It is a valid [llm.Factory].
func New(cfg llm.ResolvedConfig) (llm.Provider, error) {
	base := cfg.Provider.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	base = strings.TrimRight(base, "/")

	model := cfg.Provider.Model
	if model == "" {
		return nil, fmt.Errorf("ollama: model is required")
	}

	// The key is the one the URI carries ([llm.ApplyAPIKey] puts
	// OLLAMA_API_KEY there). A blank key is no key: nothing is sent.
	var apiKey string
	if strings.TrimSpace(cfg.Provider.APIKey) != "" {
		apiKey = cfg.Provider.APIKey
	}

	return &Adapter{
		baseURL: base,
		model:   model,
		apiKey:  apiKey,
		client:  cfg.HTTPClient(),
	}, nil
}

// setHeaders sets what every request carries: the JSON content type
// and, when the adapter has a key, a bearer Authorization header.
func (a *Adapter) setHeaders(r *http.Request) {
	r.Header.Set("Content-Type", "application/json")
	if a.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+a.apiKey)
	}
}

// Close is a no-op; the adapter uses a shared HTTP client.
func (a *Adapter) Close() error { return nil }

func (a *Adapter) effectiveModel(req llm.Request) string {
	if req.Model != "" {
		return req.Model
	}
	return a.model
}

// ---------------------------------------------------------------------------
// Ollama API types
// ---------------------------------------------------------------------------

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []chatMessage  `json:"messages"`
	Stream   bool           `json:"stream"`
	Options  map[string]any `json:"options,omitempty"`
	// Format is a JSON Schema the reply must match (structured output).
	Format json.RawMessage `json:"format,omitempty"`
	// Logprobs asks for per-token log-probabilities, TopLogprobs for
	// that many alternatives each (omitted when zero).
	Logprobs    bool `json:"logprobs,omitempty"`
	TopLogprobs int  `json:"top_logprobs,omitempty"`
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Images     []string   `json:"images,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolName   string     `json:"tool_name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string       `json:"id,omitempty"`
	Function toolFunction `json:"function"`
}

// toolFunction.Arguments is a JSON object on the Ollama wire, not the
// string OpenAI uses.
type toolFunction struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type chatResponse struct {
	Message chatMessage `json:"message"`
	Done    bool        `json:"done"`
	// DoneReason is why generation ended: "stop", "length" (the output
	// limit was hit), "load" or "unload". Absent from an old daemon.
	DoneReason    string `json:"done_reason,omitempty"`
	TotalDuration int64  `json:"total_duration,omitempty"`
	EvalCount     int    `json:"eval_count,omitempty"`
	PromptEval    int    `json:"prompt_eval_count,omitempty"`
	// Logprobs is absent unless asked for, and from a daemon too old
	// to know the field: null and [] differ.
	Logprobs json.RawMessage `json:"logprobs,omitempty"`
}

// logprob is one entry of the response's logprobs; bytes are dropped.
type logprob struct {
	Token       string       `json:"token"`
	Logprob     float64      `json:"logprob"`
	TopLogprobs []topLogprob `json:"top_logprobs"`
}

type topLogprob struct {
	Token   string  `json:"token"`
	Logprob float64 `json:"logprob"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// ---------------------------------------------------------------------------
// Completer
// ---------------------------------------------------------------------------

// Complete sends a non-streaming chat request.
func (a *Adapter) Complete(
	ctx context.Context, req llm.Request,
) (llm.Response, error) {
	model := a.effectiveModel(req)
	body, err := a.buildBody(ctx, req, false)
	if err != nil {
		return llm.Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(
		ctx, http.MethodPost,
		a.baseURL+chatEndpoint, bytes.NewReader(body),
	)
	if err != nil {
		return llm.Response{}, llm.RedactURLError(err)
	}
	a.setHeaders(httpReq)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return llm.Response{}, llm.RedactURLError(err)
	}
	defer resp.Body.Close()

	if err := a.checkStatus(resp, model); err != nil {
		return llm.Response{}, err
	}

	var cr chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return llm.Response{}, fmt.Errorf("ollama: decode response: %w", err)
	}

	lps, err := mapLogprobs(req.Logprobs, cr)
	if err != nil {
		return llm.Response{}, err
	}
	return llm.Response{
		Content: cr.Message.Content,
		Role:    cr.Message.Role,
		Usage: llm.Usage{
			PromptTokens:     cr.PromptEval,
			CompletionTokens: cr.EvalCount,
			TotalTokens:      cr.PromptEval + cr.EvalCount,
		},
		FinishReason: finishReason(cr.DoneReason),
		Logprobs:     lps,
	}, nil
}

// finishReason maps Ollama's done_reason to the finish-reason words the
// other adapters use: "stop" and "length" pass through. An absent
// reason (an old daemon) is "stop"; any other value is kept verbatim.
func finishReason(doneReason string) string {
	if doneReason == "" {
		return "stop"
	}
	return doneReason
}

// SupportsLogprobs implements [llm.LogprobCompleter]: /api/chat takes
// logprobs and top_logprobs. A daemon without them ignores the fields;
// Complete then fails with a capability error, never returns none.
func (a *Adapter) SupportsLogprobs() bool { return true }

var _ llm.LogprobCompleter = (*Adapter)(nil)

// mapLogprobs maps the response's logprobs when the request asked.
// Missing from a reply that generated tokens means the daemon ignored
// the request (an old one): not supported, not "no tokens".
func mapLogprobs(want *llm.LogprobsConfig, cr chatResponse) ([]llm.TokenLogprob, error) {
	if want == nil {
		return nil, nil
	}
	if len(cr.Logprobs) == 0 || string(cr.Logprobs) == "null" {
		if cr.EvalCount == 0 {
			return nil, nil
		}
		return nil, llm.NoLogprobs(scheme)
	}
	var raw []logprob
	if err := json.Unmarshal(cr.Logprobs, &raw); err != nil {
		return nil, fmt.Errorf("ollama: decode logprobs: %w", err)
	}
	out := make([]llm.TokenLogprob, len(raw))
	for i, r := range raw {
		out[i] = llm.TokenLogprob{Token: r.Token, Logprob: r.Logprob}
		for _, t := range r.TopLogprobs {
			out[i].Top = append(out[i].Top, llm.TopLogprob{Token: t.Token, Logprob: t.Logprob})
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Streamer
// ---------------------------------------------------------------------------

// Stream sends a streaming chat request and returns a [llm.TokenIterator].
func (a *Adapter) Stream(
	ctx context.Context, req llm.Request,
) (llm.TokenIterator, error) {
	model := a.effectiveModel(req)
	body, err := a.buildBody(ctx, req, true)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(
		ctx, http.MethodPost,
		a.baseURL+chatEndpoint, bytes.NewReader(body),
	)
	if err != nil {
		return nil, llm.RedactURLError(err)
	}
	a.setHeaders(httpReq)

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, llm.RedactURLError(err)
	}

	if err := a.checkStatus(resp, model); err != nil {
		resp.Body.Close()
		return nil, err
	}

	return &streamIterator{
		reader: bufio.NewReader(resp.Body),
		body:   resp.Body,
	}, nil
}

// streamIterator reads NDJSON lines from a streaming response.
type streamIterator struct {
	reader *bufio.Reader
	body   io.ReadCloser
	done   bool
}

// Next reads the next token from the stream.
func (s *streamIterator) Next() (llm.Token, error) {
	if s.done {
		return llm.Token{}, io.EOF
	}

	line, err := s.reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		s.done = true
		if err == io.EOF {
			return llm.Token{Done: true}, nil
		}
		return llm.Token{}, err
	}

	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		// skip empty lines
		return s.Next()
	}

	var cr chatResponse
	if err := json.Unmarshal(line, &cr); err != nil {
		return llm.Token{}, fmt.Errorf("ollama: decode stream chunk: %w", err)
	}

	if cr.Done {
		s.done = true
		return llm.Token{Content: cr.Message.Content, Done: true}, nil
	}

	return llm.Token{Content: cr.Message.Content}, nil
}

// Close releases the underlying response body.
func (s *streamIterator) Close() error {
	return s.body.Close()
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (a *Adapter) buildBody(ctx context.Context, req llm.Request, stream bool) ([]byte, error) {
	if err := llm.CheckResponseFormat(req.ResponseFormat); err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	if err := llm.CheckLogprobs(req.Logprobs); err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	if stream && req.Logprobs != nil {
		return nil, llm.NoLogprobs(scheme) // chunks carry no logprobs
	}
	// No tool calls go out from here: a tool choice has no tools.
	if err := llm.CheckToolChoice(req.ToolChoice, nil); err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	msgs := make([]chatMessage, 0, len(req.Messages))
	// callNames resolves a tool result's ToolCallID to the tool_name
	// Ollama also accepts.
	callNames := map[string]string{}
	for _, m := range req.Messages {
		cm, err := mapOllamaMessage(ctx, m)
		if err != nil {
			return nil, err
		}
		if err := mapToolLinkage(m, &cm, callNames); err != nil {
			return nil, err
		}
		msgs = append(msgs, cm)
	}

	model := a.model
	if req.Model != "" {
		model = req.Model
	}

	cr := chatRequest{
		Model:    model,
		Messages: msgs,
		Stream:   stream,
	}

	if rf := req.ResponseFormat; rf != nil {
		cr.Format = rf.Schema
	}
	if lp := req.Logprobs; lp != nil {
		cr.Logprobs, cr.TopLogprobs = true, lp.TopK
	}

	// Map temperature into options.
	if req.Temperature != nil {
		cr.Options = map[string]any{"temperature": *req.Temperature}
	}

	return json.Marshal(cr)
}

// mapToolLinkage adds tool-call linkage to cm: tool_calls on an
// assistant turn, and tool_call_id plus the resolved tool_name on a
// role "tool" result. A tool message without ToolCallID passes through
// as before, since Ollama accepts one.
func mapToolLinkage(m llm.Message, cm *chatMessage, callNames map[string]string) error {
	if m.ToolCallID != "" && m.Role != "tool" {
		return fmt.Errorf("ollama: ToolCallID is valid only on role tool, got %q", m.Role)
	}
	if len(m.ToolCalls) > 0 && m.Role != "assistant" {
		return fmt.Errorf("ollama: ToolCalls are valid only on role assistant, got %q", m.Role)
	}

	if m.Role == "tool" {
		if len(m.Parts) > 0 {
			return fmt.Errorf("ollama: tool result %q carries only Content", m.ToolCallID)
		}
		cm.ToolCallID = m.ToolCallID
		cm.ToolName = callNames[m.ToolCallID]
		return nil
	}

	for _, tc := range m.ToolCalls {
		args := json.RawMessage(`{}`)
		if len(tc.Arguments) > 0 {
			if !json.Valid(tc.Arguments) {
				return fmt.Errorf("ollama: tool call %q arguments are not valid JSON", tc.ID)
			}
			args = tc.Arguments
		}
		cm.ToolCalls = append(cm.ToolCalls, toolCall{
			ID:       tc.ID,
			Function: toolFunction{Name: tc.Name, Arguments: args},
		})
		if tc.ID != "" {
			callNames[tc.ID] = tc.Name
		}
	}
	return nil
}

// mapOllamaMessage converts an llm.Message to an Ollama chatMessage.
// When Parts are present, text parts are concatenated into Content and
// image parts are base64-encoded into Images (plain base64, no data URI).
func mapOllamaMessage(ctx context.Context, m llm.Message) (chatMessage, error) {
	if len(m.Parts) == 0 {
		return chatMessage{Role: m.Role, Content: m.Content}, nil
	}

	var sb strings.Builder
	var images []string

	for _, p := range m.Parts {
		switch p.Type {
		case llm.PartTypeText:
			sb.WriteString(p.Text)

		case llm.PartTypeImage:
			if p.Source == nil {
				return chatMessage{}, fmt.Errorf("ollama: image part has nil source")
			}
			rc, err := p.Source.Reader(ctx)
			if err != nil {
				return chatMessage{}, fmt.Errorf("ollama: read image: %w", err)
			}
			raw, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return chatMessage{}, fmt.Errorf("ollama: read image bytes: %w", err)
			}
			images = append(images, base64.StdEncoding.EncodeToString(raw))

		default:
			return chatMessage{}, llmerrors.NewUnsupportedModality(string(p.Type), "ollama", nil)
		}
	}

	return chatMessage{
		Role:    m.Role,
		Content: sb.String(),
		Images:  images,
	}, nil
}

// maxErrBody caps how much of an error response is read and quoted.
const maxErrBody = 4 << 10

// detailedError adds the server's error text to a typed error. The
// typed error stays reachable with errors.As / errors.Is.
type detailedError struct {
	err    error
	detail string
}

func (e *detailedError) Error() string { return e.err.Error() + ": " + e.detail }
func (e *detailedError) Unwrap() error { return e.err }

func (a *Adapter) checkStatus(resp *http.Response, model string) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))

	// Ollama's {"error": "..."} text when present, else the raw body.
	detail := strings.TrimSpace(string(body))
	var errResp errorResponse
	if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
		detail = strings.TrimSpace(errResp.Error)
	}
	return secret.Scrub(a.statusError(resp, model, detail), secret.Of(a.apiKey))
}

func (a *Adapter) statusError(resp *http.Response, model, detail string) error {
	with := func(err error) error {
		if detail == "" {
			return err
		}
		return &detailedError{err: err, detail: detail}
	}

	if isModelNotFound(detail) {
		return with(llmerrors.NewModel(model, "ollama"))
	}

	// Map HTTP status codes to typed errors.
	switch {
	case resp.StatusCode == 401:
		return llmerrors.NewAuth("ollama", errors.New(joinDetail(resp.Status, detail)))
	case resp.StatusCode == 403:
		return llmerrors.NewPermissionDenied("ollama", errors.New(joinDetail(resp.Status, detail)))
	case resp.StatusCode == 404:
		return with(llmerrors.NewModel(model, "ollama"))
	case resp.StatusCode == 429:
		return with(llmerrors.NewRateLimit("ollama", 0))
	case resp.StatusCode >= 500:
		return with(llmerrors.NewHTTPStatusError(resp.StatusCode, resp.Status))
	default:
		return fmt.Errorf("ollama: unexpected status %d: %s", resp.StatusCode, detail)
	}
}

func joinDetail(status, detail string) string {
	if detail == "" {
		return status
	}
	return status + ": " + detail
}

func isModelNotFound(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "model") &&
		(strings.Contains(lower, "not found") ||
			strings.Contains(lower, "does not exist"))
}
