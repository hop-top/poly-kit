package mcpsdk

// The tool descriptor (description and inputSchema) and the mapping
// of call arguments back onto flags and positional arguments come
// from cmdsurface (MCPToolDescription, MCPInputSchema,
// MCPSplitArguments), the same functions the hand-rolled surface
// uses: the two live servers cannot publish different schemas for
// one leaf. The wire protocol, by contrast, is never duplicated
// here — it is entirely the SDK's.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	taskext "hop.top/mcp-tasks"

	"hop.top/kit/go/transport/cmdsurface"
)

// toolFor renders one bridge leaf as an SDK tool descriptor named
// name: by default the dotted leaf path (e.g. "widget.add"),
// identical to the hand-rolled surface so clients can switch
// implementations without re-learning tool names. The destructive
// hint mirrors the bridge's safety classification.
func toolFor(leaf *cmdsurface.Leaf, name string) *mcp.Tool {
	destructive := leaf.Class.Destructive
	return &mcp.Tool{
		Name:        name,
		Description: cmdsurface.MCPToolDescription(leaf),
		InputSchema: cmdsurface.MCPInputSchema(leaf),
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive},
	}
}

// toolHandler binds one leaf to an SDK ToolHandler. Per call it:
//
//  1. Builds the call's provenance (see [WithCallMeta]).
//  2. Applies the auth gate for kit/auth-required leaves (see
//     [WithAuthenticated]; by default the Established of the call's
//     Meta, never an Authorization header).
//  3. Decodes the raw arguments into Invocation.Flags and, for a
//     leaf that declares positional arguments, its "args" array into
//     Invocation.Args (cmdsurface.MCPSplitArguments); flag values
//     are forwarded as-is and re-rendered by the bridge at apply
//     time. A malformed or short "args" is an isError result.
//  4. Admits the call through Bridge.Admit: surface enablement,
//     invocability, the destructive policy ceiling and the permission
//     gate, each refusal audited.
//  5. For a kit/requires-confirmation leaf, only then applies the
//     confirmation gate (the X-Confirm-Token header, or an accepted
//     elicitation with [WithConfirmationElicitation]): a person is
//     never asked about a call a machine gate refuses.
//  6. Runs the admission — Admission.Run, or Admission.Stream for a
//     call carrying a progress token — which audits the outcome.
//
// Error mapping matches the hand-rolled surface's contract: a leaf
// that is unknown or no longer enabled is a protocol error; policy
// blocks, runner failures, and non-zero exit codes are isError
// results so the calling model can read and react to them.
//
// When the tasks binding names the leaf task-eligible and the client
// declares the tasks extension for the request, the call diverts onto
// the SEP-2663 task path (after the auth gate, which applies to every
// path): destructive policy and confirmation are enforced at task
// creation, and the admitted call runs detached on the Runner.
func (s *Surface) toolHandler(leaf *cmdsurface.Leaf) mcp.ToolHandler {
	b, tb := s.b, s.tasks
	path := append([]string(nil), leaf.Path...)
	cls := leaf.Class
	name := s.toolName(leaf.Path)
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		inv := cmdsurface.Invocation{Path: path, Meta: s.callMeta(ctx, req)}
		inv.Meta.IdempotencyKey = callIdempotencyKey(req, inv.Meta.IdempotencyKey)

		if !s.authenticated(ctx, req, &inv.Meta) && cls.AuthRequired {
			b.Audit(ctx, inv, cmdsurface.Result{},
				fmt.Errorf("%w: authentication required", cmdsurface.ErrAuthRefused))
			return errorResult("authentication required"), nil
		}
		if tb != nil && tb.eligible[name] && taskext.ClientDeclares(req) {
			return tb.invokeAsTask(ctx, b, leaf, req, headerOf(req), inv.Meta)
		}
		var err error
		inv.Flags, inv.Args, err = decodeArguments(leaf, req.Params.Arguments)
		if err != nil {
			if errors.Is(err, errMalformedArguments) {
				return nil, err
			}
			return errorResult(err.Error()), nil
		}

		// Every machine gate answers before anything else happens:
		// resolution, enablement, invocability, the destructive
		// ceiling, the permission gate. A refusal is audited by the
		// bridge.
		adm, err := b.Admit(ctx, inv)
		if err != nil {
			if isUncallable(err) {
				return nil, err
			}
			return refusalResult(err), nil
		}

		// Only then is a person asked: a caller a machine gate refuses
		// never sees a prompt. A replay runs nothing, so nobody is
		// asked about it.
		if cls.RequiresConfirmation && !adm.Replayed() {
			if res := s.confirmGate(ctx, req, leaf, inv); res != nil {
				adm.Abandon()
				return res, nil
			}
		}

		// A progress token opts the call into progressive delivery:
		// the runner streams and each output line becomes an MCP
		// progress notification on the requesting session.
		if token := req.Params.GetProgressToken(); token != nil {
			return streamAdmitted(ctx, adm, req, token)
		}

		res, err := adm.Run(ctx)
		if err != nil {
			return runErrorResult(err), nil
		}
		return renderResult(res), nil
	}
}

// streamAdmitted runs an admitted call through Admission.Stream,
// forwarding one MCP progress notification per output line to the
// requesting session and returning the terminal Result as the call
// result. The gates have already answered in Bridge.Admit; a progress
// token changes how the call is observed and nothing about whether it
// may run.
func streamAdmitted(ctx context.Context, adm *cmdsurface.Admission, req *mcp.CallToolRequest, token any) (*mcp.CallToolResult, error) {
	events := make(chan cmdsurface.Event, 16)
	errc := make(chan error, 1)
	go func() { errc <- adm.Stream(ctx, events) }()

	var res *cmdsurface.Result
	var progress float64
	for ev := range events {
		switch ev.Kind {
		case "done":
			if r, ok := ev.Data.(*cmdsurface.Result); ok {
				res = r
			}
		case "stdout", "stderr":
			progress++
			line, _ := ev.Data.(string)
			if ev.Kind == "stderr" {
				line = "[stderr] " + line
			}
			// Best-effort: a notification the client misses does not
			// fail the call.
			_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
				ProgressToken: token,
				Progress:      progress,
				Message:       line,
			})
		}
	}
	if err := <-errc; err != nil {
		if isUncallable(err) {
			return nil, err
		}
		return runErrorResult(err), nil
	}
	if res == nil {
		return errorResult("streaming produced no result"), nil
	}
	return renderResult(*res), nil
}

// isUncallable reports whether err means the tool cannot be called
// at all (as opposed to a call that ran and failed).
func isUncallable(err error) bool {
	return errors.Is(err, cmdsurface.ErrUnknownCommand) ||
		errors.Is(err, cmdsurface.ErrSurfaceNotEnabled)
}

// renderResult maps a bridge Result onto the SDK result type. Layout
// matches the hand-rolled surface: stdout is the first text block,
// stderr (when present) a second block tagged "[stderr] ", and a
// non-zero exit code sets isError. Structured Data rides in the
// SDK-native structuredContent field rather than a third text block.
//
// A caller that selected structured output gets an empty Stdout (Data
// repeats it), so the first text block then carries the compact JSON
// of Data: a tool returning structuredContent SHOULD also return the
// serialized JSON in a TextContent block, for hosts that read only
// content (MCP 2025-06-18, Tools: Structured Content). A non-empty
// Stdout is kept as is.
func renderResult(res cmdsurface.Result) *mcp.CallToolResult {
	text := res.Stdout
	if text == "" && res.Data != nil {
		if encoded, err := json.Marshal(res.Data); err == nil {
			text = string(encoded)
		}
	}
	content := []mcp.Content{&mcp.TextContent{Text: text}}
	if res.Stderr != "" {
		content = append(content, &mcp.TextContent{Text: "[stderr] " + res.Stderr})
	}
	out := &mcp.CallToolResult{
		Content: content,
		IsError: res.ExitCode != 0,
	}
	if res.Data != nil {
		out.StructuredContent = res.Data
	}
	markReplayed(out, res.Replayed)
	return out
}

// runErrorResult is the isError result of a run that failed. A run
// its per-command deadline cut short is the deadline_exceeded
// refusal: its text starts with the code, and _meta carries it (see
// [refusalResult]).
func runErrorResult(err error) *mcp.CallToolResult { return refusalResult(err) }

// errorResult returns an isError tool result carrying msg as its
// single text block.
func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		IsError: true,
	}
}

// toolName renders a leaf path as its MCP tool name, joined with the
// configured separator (see [WithToolNameSeparator]).
func (s *Surface) toolName(path []string) string { return joinToolName(path, s.cfg.toolSep) }

// joinToolName joins a leaf path into a tool name with sep.
func joinToolName(path []string, sep string) string { return strings.Join(path, sep) }

// checkToolNameSeparator refuses an empty separator and, for any but
// the default, a leaf path segment containing it: such a tool name
// would not map back to one leaf.
func checkToolNameSeparator(b *cmdsurface.Bridge, sep string) error {
	if sep == "" {
		return errors.New("mcpsdk: WithToolNameSeparator: empty separator")
	}
	if sep == defaultToolNameSeparator {
		return nil
	}
	for _, leaf := range b.Leaves() {
		for _, seg := range leaf.Path {
			if strings.Contains(seg, sep) {
				return fmt.Errorf("mcpsdk: WithToolNameSeparator: command %q in %q contains separator %q",
					seg, leaf.PathKey(), sep)
			}
		}
	}
	return nil
}

// errMalformedArguments marks arguments that are not a JSON object:
// a protocol error rather than a tool result.
var errMalformedArguments = errors.New("invalid arguments")

// decodeArguments decodes a call's raw arguments object and splits it
// into flags and positional arguments for leaf. Arguments that are
// not a JSON object wrap errMalformedArguments; any other error is
// the caller's to correct from an isError result.
func decodeArguments(leaf *cmdsurface.Leaf, raw json.RawMessage) (map[string]any, []string, error) {
	var arguments map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &arguments); err != nil {
			return nil, nil, fmt.Errorf("%w: %w", errMalformedArguments, err)
		}
	}
	return cmdsurface.MCPSplitArguments(leaf, arguments)
}
