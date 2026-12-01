# LLM Client Reference

> Reference for `hop.top/kit/go/ai/llm`: provider-agnostic LLM client
> for Go. Unified interface for completions, streaming, tool calling,
> image generation, speech synthesis, transcription, and video analysis
> across providers. Config merged from llm.yaml, env and the URI, the
> URI highest.
> License: MIT.

## Install

```sh
go get hop.top/llm
```

## Provider URIs

```text
scheme://model[?param=val]
```

| Scheme | Provider | Capabilities |
|--------|----------|-------------|
| `anthropic` | Anthropic | Complete, Stream, ToolCall |
| `openai` | OpenAI | Complete, Stream, ToolCall, Image, Speech, Transcribe |
| `openrouter` | OpenRouter | Complete, Stream, ToolCall |
| `gemini`, `google` | Google Gemini | Complete, Stream, ToolCall |
| `ollama` | Ollama | Complete, Stream, Image |
| `xai` | xAI | Complete, Stream, ToolCall |
| `groq` | Groq | Complete, Stream, ToolCall |
| `together` | Together | Complete, Stream, ToolCall |
| `fireworks` | Fireworks | Complete, Stream, ToolCall |
| `deepseek` | DeepSeek | Complete, Stream, ToolCall |
| `mistral` | Mistral | Complete, Stream, ToolCall |
| `lmstudio` | LM Studio | Complete, Stream, ToolCall |
| `routellm` | RouteLLM | Complete, Stream (routed) |
| `triton` | NVIDIA Triton | Score (inference) |

### Building a URI from parts

`ParseURI` splits the query on the first `?` and each `&`, then
percent-decodes the model and every param name and value (`%XX` only:
`+` stays `+`, so a key holding one survives). An escaped separator is
text: `x%3Fbase_url%3Dhttps%3A%2F%2Fevil` is a model of that literal
name and sets no `base_url`. A malformed escape is an error, and so is
a `base_url` or credential param (`api_key`, `token`, ...) named twice.

Decoding cannot protect a URI built by concatenation: a model name
holding a raw `?base_url=...&` still adds params, and an `api_key`
after it follows `base_url` to that host. Name the parts in a
`llm.Spec` instead; nothing is concatenated:

```go
spec := llm.Spec{
    Scheme:  "openai",
    Model:   userModel, // any text
    BaseURL: "https://llm.corp.test/v1",
    APIKey:  key,
    Params:  map[string]string{"temperature": "0.2"},
}
p, err := llm.ResolveSpec(spec)        // as llm.Resolve
cfg, err := llm.LoadConfigSpec(spec)   // as llm.LoadConfig
uri, err := spec.URI()                 // escaped; feeds ApplyAPIKey etc.
```

A `Spec` resolves as the URI it renders to, with every guard of the
URI path: [where a key may go](#where-a-key-may-go), the hosted key
kept to the provider's default endpoint, the base URL checks.
`base_url` and `api_key` go in `BaseURL` and `APIKey`, not `Params`.
`ApplyAPIKey` escapes the key it adds, so one holding `&`, `?`, `#` or
`%` reaches the adapter intact.

Rust has the same parts as `llm::Spec { scheme, model, base_url, api_key,
params }` with `uri()`, `resolve_spec` and `load_config_spec` (on
`Registry` and the default registry). Rust binds the hosted key alike:
`Declaration::key_bound_to_default` is set for every `openai` adapter
scheme.

### Local servers

Local schemes default to the server's documented address, so a bare
`scheme://model` reaches a server running with stock settings:

| Scheme | Default base URL |
|--------|------------------|
| `lmstudio` | `http://localhost:1234/v1` |
| `ollama` | `http://localhost:11434` |

Point at another host or port with a host-form URI or `?base_url=`:

```text
lmstudio://gpu-box:1234/qwen2.5-7b-instruct
lmstudio://qwen2.5-7b-instruct?base_url=http://gpu-box:1234/v1
ollama://gpu-box:11434/llama3.2:3b
ollama://llama3.2:3b?base_url=http://gpu-box:11434
```

A local server behind an authenticating proxy (or ollama.com's API)
takes its key from the URI as any provider does: with `OLLAMA_API_KEY`
or `TRITON_API_KEY` set, `ApplyAPIKey` puts it on the URI and the
`ollama` and `triton` adapters send it as `Authorization: Bearer <key>`
on every request (ollama chat, streamed chat and image generation;
triton inference). Unset or [blank](#blank-keys), no `Authorization`
header is sent and nothing is required.

LM Studio serves its OpenAI-compatible API under `/v1` only, so
`lmstudio` appends `/v1` to any base URL that doesn't already end in
it: a host-form URI, `?base_url=`, a config-file `base_url` or
`LLM_BASE_URL`. `http://gpu-box:1234` and `http://gpu-box:1234/v1`
reach the same endpoint.

An `openai` host-form URI reaches a self-hosted OpenAI-compatible
server under `/v1`, where vLLM, llama.cpp's `llama-server`, TGI,
Ollama's OpenAI endpoint and LocalAI serve the API, as
`api.openai.com` does:

```text
openai://localhost:8000/meta-llama/Llama-3.1-8B-Instruct   # http://localhost:8000/v1
openai://gpu-box:8080/qwen2.5-7b-instruct                  # http://gpu-box:8080/v1
```

A host form can't carry a path: `openai://gpu-box:8000/v1/m` names the
model `v1/m`. For an API mounted anywhere else, drop the host and name
its root with `?base_url=` (which outranks the host), `LLM_BASE_URL` or
a config-file `base_url` (which a host form outranks; see
[Configuration](#configuration)). `openai` uses those as given and never
appends `/v1`, so a gateway or proxy prefix reaches the right path:

```text
openai://my-model?base_url=http://gpu-box:4000                      # LiteLLM proxy root
openai://gpt-4o?base_url=https://gateway.example/acct/gw/openai     # gateway prefix
```

Other schemes use the base URL as given, host form included.

Each scheme resolves once its adapter package is imported, blank
imports included (`_ "hop.top/kit/go/ai/llm/ollama"`).

### Aliases and catalog providers

A scheme also resolves under the aim catalog's name for the same
provider, to the same adapter, base URL and key:

| Alias | Scheme |
|-------|--------|
| `fireworks-ai` | `fireworks` |
| `togetherai` | `together` |

A provider in the aim catalog that no adapter registers by name
resolves through the adapter speaking its protocol. The `openai`
adapter speaks `openai-compatible` (most catalog providers), `openai`,
`openrouter`, `groq`, `xai`, `togetherai` and `mistral`:

```text
digitalocean://llama3.3-70b-instruct
```

The base URL is the catalog's. A `${VAR}` placeholder in it is
expanded from that environment variable, and only when the catalog
lists the variable as one of the provider's settings, not a key
(`DATABRICKS_HOST` for `databricks`). An unset variable, a placeholder
naming anything else, or a provider with no catalog base URL is an
error naming what to set; pass `?base_url=` instead. No request is
made to a guessed host.

Kit reads the catalog only from aim's on-disk cache (`llm.Default`'s
registry, `Cache().Load()`); `Resolve` never fetches it. With no cache
(offline, first run) catalog providers do not resolve; registered
schemes and their aliases are unaffected.

### Credentials in errors

A URI can carry a key (`?api_key=`), and a base URL can carry one in
its userinfo or query. No llm or adapter error echoes it: each URI or
request URL an error quotes is masked, scheme, host and model kept.
The openai-compatible and anthropic adapters reject an unparseable base
URL when the provider is created, with the URL masked, instead of on
every request.

```text
llm: invalid URI "openai/gpt-4o?api_key=REDACTED": missing scheme in URI "openai/gpt-4o?api_key=REDACTED"
```

Mask the URIs you print or log yourself the same way:

- `llm.RedactURI(uri)` replaces the value of `api_key`, `key`, `token`,
  `secret`, `password`, `signature` and names ending in `_key`,
  `_token`, `_secret` and the like, plus userinfo (`user:pass@`), with
  `REDACTED`. The URI need not parse.
- `llm.RedactURLError(err)` masks the URL net/http quotes in a
  transport error (`*url.Error`); use the error it returns.

## Quick start

```go
provider, _ := llm.Resolve("anthropic://claude-sonnet-4-5-20250514")
client := llm.NewClient(provider)

resp, _ := client.Complete(ctx, llm.Request{Messages: []llm.Message{
    {Role: "user", Content: "Hello"},
}})
fmt.Println(resp.Content)
```

## Streaming

```go
iter, _ := client.Stream(ctx, req)
defer iter.Close()
for {
    tok, err := iter.Next()
    if err != nil {
        return err // typed, see Errors; io.EOF only after Done
    }
    if tok.Done {
        break
    }
    fmt.Print(tok.Content)
}
```

The last token has `Done` set; every `Next` after it returns `io.EOF`.
`client.StreamWithTools(ctx, req, tools)` streams a tool-calling turn the
same way; once `Done` arrived, `ToolStream.Outcome()` returns the whole
turn (text, thinking blocks, tool calls, stop reason, usage). After an
error, a canceled `ctx` or `Close`, there is no outcome.

### Tool-call and usage events

Set `Request.StreamEvents` and a stream also yields, as they happen,
tool-call events in `Token.ToolCall` and usage snapshots in
`Token.Usage`. Without it a stream yields exactly what it always has.

```go
req.StreamEvents = true
st, _ := client.StreamWithTools(ctx, req, tools)
for {
    tok, err := st.Next()
    if err != nil || tok.Done {
        break
    }
    switch {
    case tok.Usage != nil:
        if tok.Usage.Cost(price) > budget {
            st.Close() // stop paying; no outcome
        }
    case tok.ToolCall != nil && tok.ToolCall.Kind == llm.ToolCallEnd:
        go run(*tok.ToolCall.Call) // complete, before the turn ends
    default:
        fmt.Print(tok.Content)
    }
}
```

| `Token` field | When | Carries |
|---------------|------|---------|
| `ToolCall`, `Kind` `ToolCallStart` | a call opens | `Index` (its position in `Outcome().ToolCalls`), `ID`, `Name` (your original name) |
| `ToolCall`, `Kind` `ToolCallDelta` | arguments stream | `Index`, `ArgumentsDelta`: a raw JSON fragment, not valid alone |
| `ToolCall`, `Kind` `ToolCallEnd` | a call is complete | `Index`, `ID`, `Name`, `Call`: exactly `Outcome().ToolCalls[Index]` |
| `Usage` | the provider reports usage | the turn's usage so far: cumulative, never a delta; the last equals `Outcome().Usage` |

Each call goes start, deltas, end; parallel calls may interleave, told
apart by `Index`. A call that started and did not end (the stream
failed, was canceled or closed) did not complete: no end event is made
up for it, and `Outcome()` reports none.

**Budgets.** Usage arrives only when the provider sends it. Anthropic
sends input and cache tokens when the message starts, so an input or
cache budget can stop a turn before any output; it sends the output
count only near the end (`message_delta`), so a running output budget
needs your own estimate from the text deltas. OpenAI sends usage once,
in a chunk after the last choice: no mid-stream budget there, and a
compatible server that ignores `stream_options` sends none. Gemini
reports usage, output count included, on every chunk, so a running
output budget needs no estimate there. kit does not estimate.

**Gemini.** `StreamWithTools`, and `Stream` with `StreamEvents`, end
the turn on the chunk with a `finishReason` (`STOP` → `stop`, also
when the turn called tools; `MAX_TOKENS` → `length`; `SAFETY` →
`content_filter`; others as sent) or, for a blocked prompt, a
`promptFeedback.blockReason`; a body ending before either is
`*llmerrors.ErrStreamTruncated`. `Stream` not opted in still ends a
body without a finish reason with `Done`. Calls carry Gemini's id, or a
synthesized `call_...`, and the thought signature in `ProviderData`, as
`CallWithTools` does; a call without `args` has nil `Arguments` and no
delta. No thinking blocks: the adapter requests no thoughts. One SSE
line is capped at 1 MiB; there are no size params.

Support: `anthropic`, `gemini`, `openai` and its schemes, `routellm`
(`Stream`, `StreamWithTools`). Mapping:

| Provider stream | Events |
|-----------------|--------|
| Anthropic | `content_block_start` (tool_use) → start; `input_json_delta` → delta; `content_block_stop` → end; usage on `message_start` (input, cache) and `message_delta` (cumulative output) |
| OpenAI | `tool_calls[i]` → start on the fragment that completes its id and name (earlier argument fragments follow it as one delta), then a delta per arguments fragment; every open call ends, in index order, on the `finish_reason` chunk; usage from the final chunk, which kit asks for (`stream_options.include_usage`) only when `StreamEvents` is set |
| Gemini | a `functionCall` part arrives whole: start, one delta (its `args`), end back to back; `usageMetadata` on every chunk → a usage event after that chunk's parts (true mid-stream usage; a count a chunk omits keeps its last value) |

## System messages

Put any number of `Role: "system"` messages anywhere in
`Request.Messages`; none is dropped.

| Adapter | Sent as |
|---------|---------|
| `anthropic` | the `system` field: every system message's `Content`, in order, joined with a blank line (`"\n\n"`); empty ones skipped |
| `openai` and its schemes, `routellm` | one `system` message each, in place |
| `gemini` / `google` | one `systemInstruction` part each, in order |

On `anthropic`, a `CacheControl` on a system message ends a system text
block there and carries that breakpoint: system messages `a` (cached),
`b`, `c` (cached, 1h), `d` go out as three blocks `a` | `b\n\nc` | `d`,
so each breakpoint caches exactly the text up to it.

## Tool calling

```go
resp, _ := client.CallWithTools(ctx, llm.Request{Messages: messages}, []llm.ToolDef{
    {Name: "weather", Description: "Get weather", Parameters: schema},
})
for _, tc := range resp.ToolCalls {
    fmt.Println(tc.Name, string(tc.Arguments))
}
```

### Returning tool results

The next request replays the model's calls, then one result per call,
linked by ID:

```go
msgs = append(msgs, llm.Message{
    Role: "assistant", Content: resp.Content, ToolCalls: resp.ToolCalls,
})
for _, tc := range resp.ToolCalls {
    msgs = append(msgs, llm.Message{
        Role: "tool", ToolCallID: tc.ID, Content: run(tc),
    })
}
resp, err = client.CallWithTools(ctx, llm.Request{Messages: msgs}, tools)
```

| Field | Role | Meaning |
|-------|------|---------|
| `ToolCalls` | `assistant` only | calls the model made; `Content` may be empty |
| `ToolCallID` | `tool` only | the `ToolCall.ID` this result answers; result text in `Content` |

Keep `resp.ToolCalls` verbatim, including `ToolCall.ProviderData`, when
you store or replay history. It holds provider-opaque state keyed by
adapter namespace, which the provider needs back on the same call.
Gemini thinking models are the case today: they put a thought signature
on the first call of each step and return 400 ("Function call is
missing a thought_signature") if it is missing from the current turn.
Each adapter reads only its own key and ignores the rest, so history
can pass between providers in a fallback chain.

Wire mapping per adapter:

| Adapter | Assistant calls | Tool result |
|---------|-----------------|-------------|
| `openai` and its schemes, `routellm` | `tool_calls` | `role: tool` + `tool_call_id` |
| `anthropic` | `tool_use` blocks | `tool_result` blocks in one `user` message per run of results |
| `gemini` / `google` | `functionCall` parts | `functionResponse` parts in one `user` content; name from the linked call; a JSON-object result is the response, other text is `{"output": ...}` |
| `ollama` | `tool_calls`, arguments as an object | `role: tool` + `tool_call_id` + `tool_name` |

- Gemini may omit call IDs; the adapter then synthesizes one
  (`call_...`), so `ToolCall.ID` is always set. Requests to Gemini carry
  no IDs: it pairs results with calls by name and order.
- Gemini thought signatures live in `ProviderData["google"]` as
  `{"thought_signature": "..."}` and go back as `thoughtSignature` on
  the same `functionCall` part. With parallel calls only the first
  carries one. A step in the current turn with no signed call (history
  built by hand or by another provider) gets Gemini's documented
  `skip_thought_signature_validator` on its first call, so the request
  is accepted, at some cost to reasoning quality; earlier turns go out
  as given.
- The router server's OpenAI-compatible endpoint maps a tool call's
  `extra_content` onto `ProviderData` unchanged.
- Adapters return an error instead of degrading: `ToolCalls` or
  `ToolCallID` on the wrong role, a result with `Parts`, arguments that
  are not valid JSON, a call without an ID (`openai`, `anthropic`), a
  result without `ToolCallID` (`openai`, `anthropic`, `gemini`), or a
  Gemini result whose ID matches no earlier call. `ollama` still accepts
  a bare `role: tool` message, as it did before.
- A tool error travels as result text; no adapter sets a provider
  error flag such as Anthropic's `is_error`.

### Tool choice

`Request.ToolChoice` constrains tool use on `CallWithTools` and
`StreamWithTools`; nil leaves the provider default.

```go
req.ToolChoice = &llm.ToolChoice{Mode: llm.ToolChoiceTool, Name: "pane.open"}
```

| Mode | `anthropic` | `openai`, `routellm` | `gemini` / `google` |
|------|-------------|----------------------|---------------------|
| `ToolChoiceAuto` | `{"type":"auto"}` | `"auto"` | `AUTO` |
| `ToolChoiceAny` (call at least one) | `{"type":"any"}` | `"required"` | `ANY` |
| `ToolChoiceNone` | `{"type":"none"}` | `"none"` | `NONE` |
| `ToolChoiceTool` + `Name` | `{"type":"tool","name":…}` | `{"type":"function","function":{"name":…}}` | `ANY` + `allowedFunctionNames` |

`Name` is the tool's `ToolDef.Name` as you defined it; the adapter sends
the provider-safe form ([Tool names](#tool-names)). Before any network
call, a request fails when `llm.CheckToolChoice` does: an unknown mode,
a choice on a call without tools (`Complete`, `Stream`, every `ollama`
call), `ToolChoiceTool` without a `Name`, a `Name` with another mode,
or a `Name` no tool has.

### Tool names

Providers restrict tool names; ids such as `pane.open` or
`capability:files.read` work as `ToolDef.Name` all the same. Each
tool-calling adapter sends a name its provider rejects in a form it
accepts, and every `ToolCall` it returns (`ToolResponse.ToolCalls`,
`StreamOutcome.ToolCalls`) carries your original name. Replayed history
is mapped the same way, so `resp.ToolCalls` goes back verbatim.

| Adapter | Accepted names |
|---------|----------------|
| `anthropic` | `^[a-zA-Z0-9_-]{1,128}$` |
| `openai` and its schemes, `routellm` | `^[a-zA-Z0-9_-]{1,64}$` |
| `gemini` / `google` | `^[a-zA-Z_][a-zA-Z0-9_.:-]{0,127}$` |

A valid name goes out unchanged. Otherwise each run of other characters
becomes one `_` (Gemini also gets a leading `_` when the name does not
start with a letter or `_`), and a name still too long, or with no
ASCII letter or digit left, is cut and ends in `_` plus 8 hex digits of
its SHA-256: `pane.open` is sent as `pane_open`, a 65-character name to
OpenAI as 55 characters + `_635361c4`. `llm.AnthropicToolNames.Sanitize`
(and the `OpenAI`, `Gemini` rules) returns what a name becomes. The
algorithm is the same in every kit SDK:
[contracts/llm-v1/tool-names.md](../../../contracts/llm-v1/tool-names.md).

Before any network call, a request fails with `*errors.ErrToolName`
(not fallbackable; `Reason`, `Name`, `Other`) when a tool name is empty
(`empty`) or not UTF-8 (`invalid_utf8`), defined twice (`duplicate`),
or maps to the same sent name as an earlier tool (`collision`, e.g.
`pane.open` and `pane:open`; `Other` is the earlier one).

Opt out of rewriting with the `tool_names` provider param:
`anthropic://claude-sonnet-4-5?tool_names=strict` sends names as given
and fails a name the provider rejects with reason `invalid`, before
sending. `tool_names=sanitize` is the default; any other value fails
`Resolve`.

### Retries

`anthropic`, `openai` (every scheme it serves) and `routellm`, through
its `openai` adapter, let their SDK retry a failed request (connection
error, 408, 409, 429, 5xx): twice by default, sleeping 0.5s then 1s
without regard to the context. The `max_retries` provider param sets
the count: `openai://gpt-4o?max_retries=0` sends each call once, with no
retry sleep. Unset keeps the SDK default. The value is a non-negative
integer; anything else fails `Resolve` (and `LoadConfig`).

Set it in the URI or in a `llm.yaml` provider block
(`providers.openai.max_retries: 0`, read by `LoadConfig`); the URI
outranks the file. The other adapters (`google`, `ollama`, `triton`)
never retry: the param is ignored there, as any param an adapter does
not read is.

Rust reads the same param (`llm::max_retries_of`) in `load_config` and in
the `openai`, `anthropic` and `routellm` adapters; a builder's
`.max_retries(n)` outranks it.

### Thinking and prompt caching

`Request.Thinking = &llm.ThinkingConfig{BudgetTokens: n}` enables
extended thinking (`anthropic`: at least 1024, below `MaxTokens`).
Thinking deltas stream as `Token.Thinking`; the blocks come back in
`Response.Thinking`, `ToolResponse.Thinking` and
`StreamOutcome.Thinking`. Replay them unchanged on the assistant
message (`Message.Thinking`) in the next turn; tool use with thinking
requires it.

`Message.CacheControl` and `ToolDef.CacheControl` mark prompt-cache
breakpoints (`TTL` "", "5m" or "1h"): on a system message its text,
otherwise its last content block. `Usage.CacheReadTokens` and
`CacheCreationTokens` report cache traffic, included in `TotalTokens`;
`Usage.Cost(llm.Price{...})` prices each kind at its own rate.

`StreamWithTools` (`llm.ToolStreamer`) streams text, then the whole
turn from `ToolStream.Outcome()`; with `Request.StreamEvents`, tool calls
and usage also stream as they happen ([Streaming](#tool-call-and-usage-events)).

## Structured output

`Request.ResponseFormat` constrains a reply to a JSON Schema; the
adapter maps it to the provider's native mode. `llm.CompleteStructured`
adds what no provider guarantees: it validates the reply locally and,
when it does not match, asks again.

```go
rf := llm.ResponseFormat{
    Name:   "verdict", // letters, digits, _ and -; default "output"
    Schema: json.RawMessage(`{"type":"object",
      "properties":{"label":{"type":"string","enum":["pass","fail"]}},
      "required":["label"],"additionalProperties":false}`),
}
res, err := llm.CompleteStructured(ctx, client, req, rf,
    llm.MaxRepairs(2)) // the default
// res.Data: validated JSON; res.Attempts; res.Usage sums every attempt

type Verdict struct {
    Label string `json:"label" jsonschema:"enum=pass,enum=fail"`
}
v, res, err := llm.CompleteInto[Verdict](ctx, client, req)
```

`CompleteInto` reflects the schema from the type
(`invopop/jsonschema`: json tags, `required` unless `omitempty`,
`additionalProperties` false, no `$ref`) and decodes the validated
reply into it. `llm.Strict()` sets `ResponseFormat.Strict` there.

**Repair loop.** On a violation the bad reply goes back as an assistant
message, followed by a user message listing the violations and asking
for corrected JSON only. After `MaxRepairs(n)` re-asks (default 2) the
call returns a `*llm.SchemaError` (`Attempts`, `Violations`, `Last`;
`errors.Is(err, llm.ErrSchemaInvalid)`) next to the result, whose
`Usage` still sums the attempts. A `SchemaError` is not fallbackable:
the model's output failed, not the transport. Any other error
(a refused request, a transport failure) is returned as is, also with
the usage spent so far.

`llm.Lenient()` strips a Markdown code fence and any prose around the
JSON value before validating, and turns the re-ask off unless
`MaxRepairs` is also given.

`llm.ValidateJSON(schema, data)` is the validator on its own: sorted
violations as `"<json pointer>: <message>"`, none when `data` conforms,
an error when the schema does not compile. Schemas compile once and are
cached by content; a `$ref` never reaches the network or the disk.
Validation always runs locally, whatever the provider enforced.

### Mapping

| Adapter | Wire |
|---------|------|
| `ollama` | `format: <schema>` on `/api/chat` |
| `openai` and its compatible schemes | `response_format: {type: json_schema, json_schema: {name, schema, strict}}` (`strict` sent only when set) |
| `anthropic` | `output_config.format: {type: json_schema, schema}` (native structured output) |
| `google` | `generationConfig.responseMimeType: application/json` and `responseJsonSchema: <schema>` |
| `routellm` | `ErrCapabilityNotSupported` (`response_format`): the routed model is not known ahead |
| `triton` | not a `Completer`: it scores, it does not complete |

`name` and `strict` only matter where the provider has them (OpenAI);
elsewhere they are ignored. Anthropic's forced tool call (one tool whose
input schema is the schema, `tool_choice` naming it) remains the way to
get a schema on a model without native structured output; it is not
what `Request.ResponseFormat` sends.

OpenAI-compatible servers without `json_schema` take the provider param
`response_format` on the URI or in `llm.yaml`:

| `response_format` | Sends |
|-------------------|-------|
| `json_schema` (default) | `response_format` json_schema |
| `json_object` | `response_format` `{"type":"json_object"}`, the schema in a system message |
| `none` | no `response_format`, the schema in a system message |

With `json_object` or `none` the repair loop is what enforces the
schema.

### Schema subset

Local validation implements JSON Schema 2020-12 (or the draft a
`$schema` names). Providers decode against a smaller subset and refuse
a schema outside it, with the adapter's own error. The portable core,
accepted by every adapter:

- root `type: object`
- `type` of `string`, `number`, `integer`, `boolean`, `null`, `object`,
  `array`
- `properties`, `required`, `additionalProperties: false`, `items`
- `enum`, `description`, `anyOf`
- nesting of the above

`pattern`, `format`, `minLength`, `minimum`, `minItems`, `oneOf`,
`allOf`, `$ref` and `$defs` are checked locally but are not portable:
a provider may refuse them or ignore them while decoding. OpenAI
`strict` additionally needs every property listed in `required` and
`additionalProperties: false` on every object; Anthropic needs
`additionalProperties: false` on objects. kit sends the schema as
given and never rewrites it.

The bus start payload reports a schema as `response_format: true`
(omitted otherwise); the schema itself is not published.

## Log-probabilities

`Request.Logprobs = &llm.LogprobsConfig{TopK: k}` asks for the
log-probability of each generated token; the reply carries them in
`Response.Logprobs`, one `TokenLogprob{Token, Logprob, Top}` per token
in order. `TopK` (0-20, `llm.MaxTopLogprobs`) also asks for the `k` most
likely alternatives at each position, best first, in `Top`; 0 asks for
the sampled token's own value alone.

```go
resp, err := client.Complete(ctx, llm.Request{
    Messages: msgs,
    Logprobs: &llm.LogprobsConfig{TopK: 5},
})
for _, t := range resp.Logprobs {
    fmt.Println(t.Token, math.Exp(t.Logprob)) // probability
}
```

`llm.LogprobCompleter` (`Completer` plus `SupportsLogprobs() bool`) is
the adapter interface; `Client.Capabilities()` lists `logprobs` for a
primary that has it.

| Adapter | Wire |
|---------|------|
| `ollama` | `logprobs: true`, `top_logprobs: k` on `/api/chat`; reply `logprobs[]` (needs a daemon that knows the fields, 0.40 does) |
| `openai` and compatible schemes | `logprobs: true`, `top_logprobs: k`; reply `choices[0].logprobs.content[]` |
| `anthropic`, `google`, `routellm` | `ErrCapabilityNotSupported` (`logprobs`), nothing sent |

A server that ignores the request (an old Ollama, a compatible server
without logprobs) answers with tokens and no logprobs: that fails with
`ErrCapabilityNotSupported` rather than returning an empty list, which
would read as "no tokens". An empty reply (no tokens) is no error.

Only `Complete` returns them. A stream or a tool-calling call with
`Logprobs` set fails with `ErrCapabilityNotSupported`; so does
`TopK` outside 0-20 before anything is sent. The OpenAI API reports
`-9999` for a token outside its top 20; kit passes values through
unchanged. Ollama's reply also spells out each token's bytes, which
`TokenLogprob` leaves out. A reasoning model's logprobs cover its
thinking tokens too, which the ollama adapter does not return as text,
so the tokens may not spell `Content`.

Logprobs spell the reply out token by token, so
`RedactResponse` leaves them out of the opt-in bus content, and the
start payload only reports the request as `logprobs: true` (omitted
otherwise).

## Errors

Adapters map provider failures to `hop.top/kit/go/ai/llm/errors`
types; `errors.IsFallbackable(err)` says whether the next provider in a
chain should be tried.

| Provider answer | Error | Fallbackable |
|-----------------|-------|--------------|
| 401, `authentication_error` | `*ErrAuth` | no |
| 403, `permission_error` | `*ErrPermissionDenied`, also matched as `*ErrAuth` | no |
| 404 | `*ErrModel` | no |
| 429 | `*ErrRateLimit` | yes |
| 5xx | `*HTTPStatusError` | yes |

A 403 means the key was accepted but may not do what was asked (no
access to the model, workspace or feature). Test for
`*ErrPermissionDenied` first to tell it from a bad key;
`errors.As(err, new(*ErrAuth))` matches both, as it did before the split.

## Fallback chains

```go
client := llm.NewClient(primary,
    llm.WithFallback(secondary),
    llm.WithFallback(tertiary),
    llm.OnFallback(func(from, to int, err error) {
        log.Printf("fallback %d→%d: %v", from, to, err)
    }),
)
```

## Multimodal

```go
// Image generation
img, _ := client.GenerateImage(ctx, llm.ImageRequest{
    Prompt: "a sunset over mountains",
})

// Speech synthesis
audio, _ := client.Synthesize(ctx, llm.SynthesizeRequest{
    Text: "Hello world", Voice: "alloy",
})

// Transcription
transcript, _ := client.Transcribe(ctx, llm.TranscribeRequest{
    Source: llm.FileSource("recording.mp3"),
})

// Media sources
llm.FileSource("path/to/file")
llm.URLSource("https://example.com/image.png")
llm.InlineSource(data, "image/png")
```

### Media URLs

A media URL may come from untrusted input, so kit never fetches one
blindly:

- Passed, not fetched, where the provider accepts a URL: Anthropic
  images and PDFs go out as `url` sources, OpenAI images as `image_url`.
  The provider downloads them; nothing leaves this process for that host.
- Fetched under a guard everywhere else (OpenAI PDFs, Gemini, Ollama,
  transcription, any caller of `Source.Reader`):
  - `http` and `https` only (no `file:`, `ftp:`, `data:`), no userinfo;
  - every address the host resolves to must be public: loopback,
    private, link-local (cloud metadata `169.254.169.254`), shared
    (`100.64.0.0/10`), documentation, reserved, unspecified and
    multicast addresses are refused, v4-mapped and NAT64 IPv6 judged
    by their IPv4;
  - the connection goes to the vetted address (the dialer re-checks
    it), so DNS rebinding cannot swap it; TLS still verifies the name;
  - no proxy, no redirects (a 3xx is `*errors.HTTPStatusError`), a
    non-2xx status is an error;
  - at most `llm.DefaultMaxMediaBytes` (32 MiB), or
    `llm.URLSource(u, llm.MediaMaxBytes(n))`; over it,
    `*errors.ErrMediaTooLarge`; 30s for the whole download;
  - `--offline` applies.
- Refusals match `errors.Is(err, llm.ErrMediaURLRefused)` and name the
  destination without query or userinfo.

There is no switch to allow private hosts. Media on a local or private
host is read by the caller and passed as `llm.FileSource` or
`llm.InlineSource`. Python and TypeScript apply the same rules (their
`anthropic` adapters also send URLs); the Rust port has no URL sources,
so it fetches nothing. Vectors: `media_fetch` in
[contracts/llm-v1](../../../contracts/llm-v1/README.md).

## Recording model calls in tests

`hop.top/kit/go/ai/llm/llmxrr` is a test-only `http.RoundTripper` over an
[xrr](https://github.com/hop-top/xrr) session. Pass it with
`llm.WithTransport`; the process default transport is never touched.

```go
tr, err := llmxrr.New("testdata/cassettes")
if err != nil { t.Fatal(err) }
p, err := llm.Resolve("openai://gpt-4o", llm.WithTransport(tr))
```

Mode follows xrr: `XRR_MODE=record|replay|passthrough`; unset is replay,
so a plain `go test` never reaches the network. An empty dir falls back to
`XRR_CASSETTE_DIR`. Record with `XRR_MODE=record go test ./...` and commit
the cassettes.

| Behaviour | Detail |
|-----------|--------|
| Stored | method, path and query, scrubbed bodies, status, content type; never request headers (`Authorization`, `x-api-key`) or the host |
| Dropped from the URL | `key`, `api_key`, `apikey`, `access_token`, `token` and similar query params |
| Masked in URLs and bodies | `sk-...`, `AIza...`, `Bearer ...`, JSON fields named `api_key`, `authorization` and similar, the provider env keys (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, ...), and any `llmxrr.WithSecrets(...)` value |
| Kept | logprobs entries (`"token"` next to `"logprob"`); any other `token` field is masked |
| Fingerprint | taken after scrubbing, so replay matches whatever key the run uses |
| Failed exchange | record refuses a transport error or non-2xx with `llmxrr.ErrRefused` and writes nothing; replay refuses a stored one with `llmxrr.ErrStoredFailure`; `llmxrr.AllowFailures()` lifts both |
| Streaming | an SSE body is read whole and replayed whole |

Guard committed cassettes with a plain test in the same package:

```go
func TestCassettesClean(t *testing.T) {
    llmxrr.AssertCassettesClean(t, "testdata/cassettes")
}
```

It runs `CheckNoSecrets` (credential shapes plus any exact values passed)
and `CheckNoFailures`; both are exported on their own.

## Strategies

`hop.top/kit/go/ai/llm/strategy` runs a model several times and combines
the answers. A `Sampler` is one call; the strategy never sees a client.

```go
s := strategy.StructuredSampler(client, req, rf, func(d json.RawMessage) string {
    var v struct{ Label string }
    _ = json.Unmarshal(d, &v)
    return v.Label // votes group by this
})
r, err := strategy.SelfConsistency(ctx, s, 5) // r.Winner, r.Shares, r.Usage
```

Set `req.Temperature` above zero, or the samples agree trivially.

| Strategy | Returns | Notes |
|----------|---------|-------|
| `SelfConsistency(ctx, s, n)` | the `Key` most samples share | tie goes to the key seen first; `Shares` are vote probabilities; `n=1` is one call |
| `Vote(cs)` | the same, over candidates you hold | no calls made |
| `BestOfN(ctx, s, n, score)` | the highest-scored candidate | tie goes to the first; the score lands in `Confidence`; scorer tokens are not in `Usage` |
| `Cascade(ctx, stages...)` | the first candidate a stage's `Accept` takes | later stages never run; none accepted returns `ErrNoneAccepted` with the last candidate |

Rules shared by all four:

- Calls run in order, one at a time; a canceled context stops before the next call.
- A sampler or scorer error ends the run. The `Result` returned with it holds the candidates and the `Usage` spent so far.
- `Result.Usage` sums every call, repair attempts and failed calls included; `Calls` counts sampler calls.
- A cascade stage error ends the cascade; to escalate on failure, wrap the sampler to return a low-confidence candidate.

Cascade and locality: a cascade orders samplers and does not know where they
run. Escalating from a local stage to a cloud one under `llm.LocalOnly` is
refused at resolve time: resolving the cloud client with `LocalOnly` fails
with `*NotLocalError` before any stage is called.

`strategy.Lookup` maps a config string to a runner: `self-consistency:5`
(N samples, default 5) and `cascade:3:0.8` (N stages, default 2, minimum
`Confidence`, default 0.8; the sampler gets the stage index and picks the
model). `BestOfN` needs a scorer, so it is code only.

For typed judgments with probabilities over a label set, use
`go/ai/judge/llmjudge` (`Votes(n)`) instead.

## Event hooks

```go
llm.NewClient(provider,
    llm.OnRequest(func(r llm.Request) { /* ... */ }),
    llm.OnResponse(func(r llm.Response, d time.Duration) { /* ... */ }),
    llm.OnError(func(err error) { /* ... */ }),
    llm.OnRoute(func(router string, score float64, model string) { /* ... */ }),
    llm.OnEvaResult(func(contract string, passed bool, violations []string) { /* ... */ }),
    llm.WithBus(eventBus),
)
```

`OnRequest` and `OnResponse` run in process, synchronously, before the
bus event, with the full request and response. They never go through the
bus, so they see content the bus events leave out.

## Bus topics

`Client` publishes 6 topics by default — non-uniform action
vocabulary on purpose, each event names the real verb:

| Topic                          | When |
|--------------------------------|------|
| `kit.ai.request.started`       | request initiated |
| `kit.ai.response.received`     | response complete |
| `kit.ai.request.errored`       | request failed |
| `kit.ai.fallback.applied`      | fallback chain advanced |
| `kit.ai.route.selected`        | router picked a model |
| `kit.ai.eva.evaluated`         | contract evaluation result |

Override the 2-segment `source.category` prefix to rebrand all
six at once (the trailing `object.action` pair is preserved):

```go
llm.NewClient(provider,
    llm.WithTopicPrefix("myapp.ai"),
)
// myapp.ai.request.started, myapp.ai.response.received, ...
```

Use `llm.WithTopics(llm.Topics{ ... })` to override individual
topics; empty fields fall back to `DefaultTopics`.

### Request and response payloads carry no content

A bus can forward events to a network peer, a log file or a database,
so `kit.ai.request.started` and `kit.ai.response.received` describe the
call without its content: no message text, tool names or arguments,
extension values, media or reply text. Every call publishes them,
media calls included; a stream publishes no `response.received`.

| `RequestStartPayload` | JSON | Value |
|-----------------------|------|-------|
| `Op` | `op` | `complete`, `stream`, `tool_call`, `stream_tools`, `image_gen`, `transcribe`, `synthesize`, `video_analyze`, `video_gen` |
| `Model` | `model` | `Request.Model`, omitted when empty |
| `Messages`, `Roles`, `Parts` | `messages`, `roles`, `parts` | message count; messages by role; multimodal parts by type |
| `ContentBytes` | `content_bytes` | UTF-8 length of message text, text parts, tool call arguments and thinking text (media not counted) |
| `Tools` | `tools` | tools offered |
| `Logprobs` | `logprobs` | `true` when the request asked for log-probabilities, omitted otherwise |
| `ResponseFormat` | `response_format` | `true` when the request set a schema, omitted otherwise; never the schema |
| `MaxTokens`, `HasTemperature`, `Thinking`, `StopSequences` | `max_tokens`, `has_temperature`, `thinking`, `stop_sequences` | settings; stop sequences counted |
| `ExtensionKeys` | `extension_keys` | `Request.Extensions` keys, sorted, never values |

| `RequestEndPayload` | JSON | Value |
|---------------------|------|-------|
| `Op` | `op` | as above |
| `Duration` | `duration_ms` | call duration |
| `FinishReason` | `finish_reason` | provider stop reason |
| `Usage` | `usage` | `prompt_tokens`, `completion_tokens`, `cache_read_tokens`, `cache_creation_tokens`, `total_tokens` |
| `ContentBytes` | `content_bytes` | UTF-8 length of reply text, text output parts, tool call arguments and thinking text |
| `ToolCalls` | `tool_calls` | calls the model made |

To publish content as well, opt in when you build the client, with a
transform you own; it gets a copy, so it may rewrite anything:

```go
r, _ := redact.NewEmbedded() // hop.top/kit/go/core/redact
client := llm.NewClient(provider, llm.WithBus(b),
    llm.WithRequestContent(llm.RedactRequest(r)),   // payload.Request
    llm.WithResponseContent(llm.RedactResponse(r)), // payload.Response
)
```

`RedactRequest` and `RedactResponse` pass every text (message content,
text parts, tool call arguments, thinking) through the redactor and
leave out what it cannot vouch for: `Extensions`, media bytes, thinking
signatures, `ProviderData`. Tool call arguments are masked fail-closed:
every JSON string, key and number on its decoded text (a secret needing
`\"` or `\u` escapes on the wire still matches; a masked number
becomes a string); each member always also in key context
(`"key":value`, `key=value`), even when the key or value alone matches,
so rules that need the key beside the value (generic API keys) replace
that value whole; members keep their order. The arguments travel as the
fixed string `"REDACTED"`, never derived from the original text, when
they are not JSON, a member still matches in key context with its value
replaced, a match in the input spans more than one token (other than a
member replaced whole), or the result still matches. Tool results, text parts and replies are plain text,
masked as written. A nil transform publishes content
unchanged; only do that on a bus you control.

## Configuration

```go
cfg, _ := llm.LoadConfig("anthropic://claude-sonnet-4-5-20250514?temperature=0.7")
```

Each field, highest precedence first:

| Field | Sources |
|-------|---------|
| `APIKey` | as [Provider keys](#provider-keys) resolves it, no secret store: URI `api_key`, `llm.yaml` `api_key` / `api_key_env`, the provider's variables, `LLM_API_KEY` (required keys only); empty when found nowhere. A [blank](#blank-keys) URI `api_key` is dropped from `URI.Params` and `Params` |
| `BaseURL` | URI `?base_url=`, URI host (`http://host:port`), `LLM_BASE_URL`, `llm.yaml` `base_url` |
| `Model` | URI model, `llm.yaml` `model` |
| `Params["max_retries"]` | URI `?max_retries=`, `llm.yaml` `max_retries`; a value that is not a non-negative integer fails `LoadConfig` |

The URI is the caller's own choice and outranks everything, as in
`llm.Resolve`, which reads the URI alone: for a URI naming its key or
endpoint, `LoadConfig` and `Resolve` agree. `LoadConfig` and
`ApplyAPIKey` agree on the key in every case.

A provider block in `{xdg.ConfigDir("hop")}/llm.yaml` may carry the key
itself or name the variable holding it:

```yaml
providers:
  openrouter:
    api_key_env: MY_OPENROUTER_KEY   # or api_key: sk-or-...
```

`LoadConfig` and `ApplyAPIKey` read `api_key`, else the variable
`api_key_env` names; [Provider keys](#provider-keys) gives both the
highest precedence after the URI's own `api_key`.

### Provider blocks and aliases

A block configures its provider under any of the provider's names, for
`LoadConfig`, key resolution and `ProviderSettingsFor` alike. Blocks
tried, first found wins and is used whole (never merged):

1. `providers.<scheme>`
2. for an alias, the registered scheme it reaches (`fireworks-ai`
   reads `providers.fireworks`)
3. aim's catalog id and curated aliases for the provider (`fireworks`
   reads `providers.fireworks-ai`, `google` reads `providers.gemini`)

A catalog provider routed by protocol skips step 2: `digitalocean`
never reads `providers.openai`, whose key and base URL belong to
another host. A scheme no adapter serves reads its own block only.

`llm.ProviderSettingsFor(uri)` returns that block as written (base
URL, model, `api_key_env`, extras, and `Block`, the key it sits under),
without the URI or `LLM_BASE_URL` layered over it and never the
`api_key` value. Use it to apply the file's `base_url` yourself, e.g.
to a fallback URI that must not inherit the primary's `LLM_BASE_URL`:

```go
if s, ok := llm.ProviderSettingsFor("fireworks-ai"); ok && s.BaseURL != "" {
    uri += "?base_url=" + s.BaseURL
}
```

## Provider keys

`llm.Resolve` reads a key from the URI's `api_key` param and nowhere
else, so a URI-form model such as `openrouter://openai/gpt-4.1-nano`
reaches its provider unauthenticated unless the key is put on the URI.
A [blank](#blank-keys) `api_key` is no key: `Resolve` drops it and the
adapter gets none.
`llm.ApplyAPIKey` does that:

```go
uri, err := llm.ApplyAPIKey(ctx, store, "openrouter://openai/gpt-4.1-nano")
switch {
case errors.Is(err, llm.ErrMissingKey):
    var missing *llm.MissingKeyError
    errors.As(err, &missing) // missing.EnvVars[0] == "OPENROUTER_API_KEY"
    // word the message and exit code your way
case err != nil:
    // uri has no scheme, or the key cannot travel in a URI
}
provider, err := llm.Resolve(uri)
```

Key sources, highest precedence first:

1. `llm.yaml` `providers.<scheme>.api_key`, then the variable
   `providers.<scheme>.api_key_env` names (other names still follow)
2. the adapter's declaration (`llm.Declaration.Key`, given at
   `Register`): google's two variables, the local runtimes
3. aim catalog facts for the provider: its key variables in catalog
   order (names ending `_KEY`, `_APIKEY`, `_PAT`, `_TOKEN`), optional
   when its base URL is on loopback; read from the on-disk cache only
4. the `<SCHEME>_API_KEY` convention, other characters folded to `_`
5. `LLM_API_KEY`, for required keys only

A URI's own `api_key` outranks all five. A [blank](#blank-keys) value
at any source counts as unset, so the next source answers. For the
registered schemes every layer agrees, cache or not:

| Scheme | Key variables, highest precedence first | Required |
|--------|------------------------------------------|----------|
| `anthropic` | `ANTHROPIC_API_KEY` | yes |
| `openai` | `OPENAI_API_KEY` | yes |
| `google`, `gemini` | `GOOGLE_API_KEY`, then `GEMINI_API_KEY` | yes |
| `openrouter` | `OPENROUTER_API_KEY` | yes |
| `groq` | `GROQ_API_KEY` | yes |
| `xai` | `XAI_API_KEY` | yes |
| `together` | `TOGETHER_API_KEY` | yes |
| `fireworks` | `FIREWORKS_API_KEY` | yes |
| `deepseek` | `DEEPSEEK_API_KEY` | yes |
| `mistral` | `MISTRAL_API_KEY` | yes |
| `ollama` | `OLLAMA_API_KEY`, sent as a bearer token | no |
| `routellm` | `ROUTELLM_API_KEY`, sent as a bearer token | no |
| `triton` | `TRITON_API_KEY`, sent as a bearer token | no |
| `lmstudio` | none | no |

An alias uses its scheme's key (`fireworks-ai` reads
`FIREWORKS_API_KEY`); a catalog provider its catalog variables
(`digitalocean` reads `DIGITALOCEAN_ACCESS_TOKEN`).

Resolution order for a required key: the secret store under each name
(nil store skips it), then the environment under each name, then
`LLM_API_KEY`. Every name is also the store key, uppercase. The google
order matches Google's genai SDK, which prefers `GOOGLE_API_KEY` when
both are set; the `google` adapter reads the environment in the same
order.

A secret-store backend failure (a locked keyring, an unreachable
vault: any error but `secret.ErrNotFound`) is not a missing key and
does not stop the search: that name counts as absent from the store,
and the next name, the environment and `LLM_API_KEY` still answer. It
is surfaced, never dropped. When no source has the key, the
`*MissingKeyError` carries it in `StoreErr` (also in its message and
reachable with `errors.Is`); when a later source supplies the key,
`ApplyAPIKey` and `SecretFor` log it as a warning on `slog.Default()`.
Store errors name keys, never values.

`ApplyAPIKey` leaves the URI unchanged when it already carries a
non-blank `api_key`. A blank one (`?api_key=`, `?api_key`, spaces) is
removed and the key resolves as if the URI named none, so
`openai://m?api_key=` with no key set returns a `*MissingKeyError`
before any request. The URI is also unchanged, a blank `api_key` aside,
when the scheme is local and its own variable is unset
(`LLM_API_KEY` is never lent to a local runtime), and when no adapter
serves the scheme and its own `llm.yaml` block names no key (kit lends
no other credential to a host it cannot reach). It needs `scheme://`; mapping a bare model id to a
scheme is the caller's policy. A required key found nowhere returns a
`*MissingKeyError` (`errors.Is(err, llm.ErrMissingKey)`, also
`secret.ErrNotFound`) listing the names consulted. Errors name
variables, never values; the returned URI holds the key, so don't log it.

### Blank keys

A key that is empty or only whitespace is no key, at every source: the
URI's `api_key` param, `llm.yaml` `api_key`, the variable `api_key_env`
names, the secret store, the provider variables and `LLM_API_KEY`. It
counts as unset: resolution moves on to the next source, a required key
blank everywhere is a `*MissingKeyError`, and nothing blank is sent (an
`Authorization: Bearer` header with no token is never valid). A blank
`api_key_env` names no variable. `ApplyAPIKey`, `ResolveAPIKey`,
`LoadConfig` and `SecretFor` agree on this for every source.

The adapters hold the same line for what reaches them directly: the
`openai` adapter sends no `Authorization` header for a blank key (and
never the SDK's own `OPENAI_API_KEY` in its place), `anthropic` refuses
a blank key and does not send a blank `ANTHROPIC_AUTH_TOKEN`,
`google` falls through a blank key to its variables, and `ollama` and
`triton` send no `Authorization` header for a blank key.

A non-blank key is used as written, surrounding whitespace included.

### Where a key may go

The `openai` adapter's schemes (`openai`, `openrouter`, `xai`, `lmstudio`,
`groq`, `together`, `fireworks`, `deepseek`, `mistral`) keep their hosted
key for their default endpoint. When the URI names another endpoint (a
host or `base_url`), or `LLM_BASE_URL` or the `llm.yaml` block's
`base_url` does, loopback included, no provider variable, secret-store
entry or `LLM_API_KEY` is lent to it: only the URI's `api_key`,
`llm.yaml` `api_key`, or the variable `llm.yaml` `api_key_env` names
resolves. No key then is not an error, as a vLLM, llama.cpp or LiteLLM
server may take none, and nothing is sent. An endpoint with the default's
origin (scheme, host, port) counts as the default. A key for such a
server:

```text
openai://m?base_url=http://gpu-box:8000/v1&api_key=<key>
```

```yaml
providers:
  openai:
    base_url: http://gpu-box:8000/v1
    api_key_env: GPU_BOX_KEY
```

Other adapters (`anthropic`, `google`, `ollama`, ...) are unchanged.
`Declaration.KeyBoundToDefault` opts an adapter in (Rust:
`Declaration::key_bound_to_default`).

A key kit resolved from `llm.yaml`, a secret store or the environment
goes to an endpoint the URI names (its `base_url` param or host form)
only when that endpoint is loopback or shares an origin with the
provider's default (`Declaration.BaseURL`, `Declaration.Endpoints`, the
catalog's base URL), `llm.yaml` `base_url` or `LLM_BASE_URL`. To use
another host, configure it in one of those, or pass `api_key` in the
URI: a key the URI carries itself is the caller's choice. Any other
case is a `*KeyEndpointError` (`errors.Is(err, llm.ErrKeyEndpoint)`)
from `ApplyAPIKey` and `LoadConfig`.

Whatever its source, a key never goes over plain `http` to a host other
than loopback: `Resolve`, `LoadConfig` and the `anthropic` adapter
refuse it (`llm.CheckKeyEndpoint`). Local servers on `localhost` or
`127.0.0.1` keep working over http. `ResolveAPIKey` and `SecretFor`
send nothing and do not check.

An endpoint that carries userinfo (`user:pass@`), a backslash, a
percent-escape, whitespace or a control character, or does not parse,
gets no credential at all (`KeyEndpointError.Malformed`). Origins are
compared on the parsed URL: scheme, lower-cased host, port (or the
scheme's default).

Credentials kit takes from the environment rather than the caller
(`ANTHROPIC_AUTH_TOKEN`, the `anthropic-workspace-id` header) follow
the same rule through `llm.CredentialsTrusted`: the `anthropic` adapter
sends them only to loopback, the default endpoint, `ANTHROPIC_BASE_URL`,
`llm.yaml` `base_url` or `LLM_BASE_URL`, and refuses the token over
plain `http` to a remote host.

The `anthropic` adapter honors a server's `Retry-After-Ms` or
`Retry-After` only for a wait in (0, 60s]; any other value falls back
to the SDK's backoff.

The `anthropic` adapter also: sends `ANTHROPIC_AUTH_TOKEN` and the
workspace header only where `llm.CredentialsTrusted` allows; follows no
redirect (a 3xx is an `HTTPStatusError`); ends a stream without
`message_stop` with `*llmerrors.ErrStreamTruncated`, never a success;
classifies an SSE `error` event by its type (`overloaded_error` as a
fallbackable 529); bounds a response body to 32 MiB and one SSE event to
8 MiB (params `max_body_bytes`, `max_event_bytes`), past which it fails
with `*llmerrors.ErrResponseTooLarge`; and scrubs its credentials from
every error message.

The `openai` adapter, and `routellm` through it: ends a stream with
`*llmerrors.ErrStreamTruncated` unless it reached `data: [DONE]` or,
for a server that closes without it, a choice carried a
`finish_reason`; maps an error chunk on a `200` stream (`{"error":
{...}}`) to an `*openai.Error` with status 0, not fallbackable; bounds
a response body to 32 MiB and one SSE event to 8 MiB (params
`max_body_bytes`, `max_event_bytes`), past which it fails with
`*llmerrors.ErrResponseTooLarge`, not retried. As `anthropic`, it
follows no redirect (a 3xx is an `HTTPStatusError`) and scrubs its key
from every error message, a response body echoing it included.

### Where a key came from

`llm.ResolveAPIKey(ctx, store, uri)` runs the same resolution as
`ApplyAPIKey` and returns a `KeyResolution`: the key (`Value`), where
it came from (`Source`), the scheme's plan (`Known`, `Key`, as
`ProviderKeyFor` gives it) and any store failure met on the way
(`StoreErr`, returned, not logged). Report a key's origin from it
instead of instrumenting the store:

```go
res, err := llm.ResolveAPIKey(ctx, store, "openrouter://openai/gpt-4.1-nano")
fmt.Println(res.Source) // "store:OPENROUTER_API_KEY"; never print res.Value
```

| `Source.Kind` | Key came from | `Source.Name` |
|---------------|---------------|---------------|
| `uri` | the URI's non-blank `api_key` param | empty |
| `config` | an `llm.yaml` block's `api_key` | `providers.<block>.api_key` |
| `store` | the secret store | the key name asked for |
| `env` | a provider variable (incl. `api_key_env`'s) | the variable |
| `fallback` | `LLM_API_KEY` | `LLM_API_KEY` |
| `""` (none) | nothing: no key needed, or none found | empty |

A required key found nowhere returns a `*MissingKeyError` beside a
resolution that still describes the scheme. `String`, `%#v` and JSON
leave `Value` out.

Lower-level helpers: `llm.ProviderKeyFor(uri)` returns the resolved
variables and whether the key is optional (`ok` false when no adapter
serves the scheme), `llm.SecretFor(ctx, store, uri)` returns the key
itself (the same chain, ignoring the URI's own `api_key`), and `llm.EnvKeyFor(uri)` returns one name (`api_key_env` when
set; for `google`/`gemini` it stays `GEMINI_API_KEY` for compatibility;
unknown schemes and `lmstudio` get `LLM_API_KEY`).

### Secret stores are synchronous

`secret.Store` (`hop.top/kit/go/storage/secret`) is a blocking,
context-aware interface: `Get(ctx, key)`. `ApplyAPIKey`, `ResolveAPIKey`
and `SecretFor` call it in the caller's goroutine with the caller's
`ctx`, one name at a time, and return when it does. There is no async
variant; in Go the caller picks the concurrency:

- bound a slow backend (a vault over the network, a keyring prompt)
  with `context.WithTimeout`; a store must return when `ctx` is done.
  A store error, cancellation included, counts that name as absent and
  is reported in `StoreErr`, as above;
- resolve keys before the hot path (at startup, or on your own
  goroutine) and hand the resulting URI to `Resolve`;
- a store that is itself asynchronous wraps its call in `Get`, waiting
  on its result or `ctx.Done()`.

### Hermetic mode

An app embedding kit that owns its configuration passes
`llm.Hermetic()` to `Resolve`; nothing ambient is read then, only the
URI counts:

```go
p, err := llm.Resolve("anthropic://claude-sonnet-4-5?api_key="+key+"&base_url="+url, llm.Hermetic())
```

| Ambient input | Ambient (default) | Hermetic |
|---------------|-------------------|----------|
| `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_WORKSPACE_ID` | read by `anthropic` | ignored |
| `llm.yaml` (`base_url` trusting env credentials), `LLM_BASE_URL` | consulted by `anthropic` | not read |
| `OPENAI_ORG_ID`, `OPENAI_PROJECT_ID` (openai SDK headers) | sent by `openai` and its schemes | not sent |
| `ROUTELLM_*` | read by `routellm` | ignored |
| aim catalog cache (catalog-only providers) | `Resolve` routes by protocol | not read: only registered schemes and curated aliases resolve |

The flag reaches the adapter as `ResolvedConfig.Hermetic`; set it
yourself when you call an adapter's `New` directly. Without a
`base_url`, an adapter uses its built-in default endpoint. `LoadConfig`,
`ApplyAPIKey`, `ResolveAPIKey` and `SecretFor` exist to read `llm.yaml`
and the environment: a hermetic app does not call them.

### HTTP transport

`llm.WithTransport(rt)` makes the adapter `Resolve` builds send its
requests through `rt`, an `http.RoundTripper`: a proxy, a record/replay
cassette, a counting fake in a test. It combines with `Hermetic()`.

```go
p, err := llm.Resolve("ollama://llama3", llm.WithTransport(rt), llm.Hermetic())
```

| Name | Role |
|------|------|
| `llm.WithTransport(rt)` | `ResolveOption`; sets `ResolvedConfig.Transport` |
| `ResolvedConfig.Transport` | the round tripper; nil keeps today's behavior |
| `(ResolvedConfig).HTTPClient()` | the client an adapter uses: `Transport` or the default, redirects refused |
| `llm.Doer`, `llm.DoerTransport(d)` | wrap anything with `Do(*http.Request)` (an `*http.Client`, a recorder) as a transport |

- Covers `anthropic`, `openai` and its schemes, `routellm` (through its
  `openai` core), `ollama` (chat and image generation), `google` /
  `gemini`, and `triton`. An adapter you write calls `cfg.HTTPClient()`
  to honor it.
- With no transport, requests go through `http.DefaultClient`'s
  transport as read at request time, then `http.DefaultTransport`; a
  process-wide proxy or recorder installed there still applies.
- Redirects are never followed, whatever the transport: the 3xx is an
  error, so a key does not move to a host the server names. The
  transport sees only the first hop.
- Body limits, key scrubbing and `Hermetic` behave as without a
  transport.
- Media URL fetches (`media_fetch.go`, for `MediaSource` URLs) do not go
  through the caller's transport: they use their own egress-restricted
  client.
- Calling an adapter's `New` directly: set `ResolvedConfig.Transport`
  yourself.

### Local-only

For a node that must not send a prompt off the machine (or, by
default, off the local network). Three pieces: read where a URI points,
classify it, and refuse anything else.

```go
// Where does this URI go? Same decision as Resolve; builds nothing.
base, err := llm.Endpoint("ollama://llama3")      // http://localhost:11434
loc, err := llm.EndpointLocality(base)            // loopback | private | remote

// Resolve refuses a non-local endpoint and guards every request.
p, err := llm.Resolve(uri, llm.LocalOnly(), llm.Hermetic())

// A chain that cannot hold a cloud provider.
c, err := llm.LocalOnlyClient(p, llm.WithFallback(q))
```

| Name | Role |
|------|------|
| `llm.Endpoint(uri, opts...)` | the base URL `Resolve` would use, highest first: `base_url` param, `host:port`, the scheme's declared default, the aim catalog; failing those, the adapter's declared `Endpoints[0]`. `ErrNoEndpoint` when none (`google://m`: the adapter picks its own default). `ParseURI` is unchanged |
| `llm.EndpointLocality(baseURL)` | `loopback`: 127.0.0.0/8, `::1`, `localhost`. `private`: RFC 1918, `fc00::/7`. `remote`: everything else, any DNS name included (never resolved; `*.local` too, as a name can resolve to anything), and CGNAT/tailnet `100.64.0.0/10`, link-local, `0.0.0.0`. Errors on a URL that is not plain http(s) |
| `llm.LocalOnly(opts...)` | `ResolveOption`: refuse a non-local endpoint with `*NotLocalError` (`errors.Is(err, llm.ErrNotLocal)`), guard the requests, mark the provider local |
| `llm.AllowPrivate(bool)` | default `true`; `false` keeps to this host |
| `llm.AllowHosts(hosts...)` | names, IPs or CIDRs accepted though not local: a tailnet, or one mDNS name (`AllowHosts("m3.local")`). Names match exactly; an allowed name's addresses are accepted |
| `llm.IsLocal(p)` | the provider has `Local() bool` returning true |
| `llm.LocalOnlyClient(primary, opts...)` | `NewClient` that refuses, with `*NotLocalError`, a primary or `WithFallback` provider not marked local |
| `llm.FilterLocal(entries)` | pool entries whose scheme's default endpoint is local; the rest come back `Enabled: false` |

`Endpoint` decides as `Resolve` does, so the base-URL leak is caught:
`openai://localhost:8000/m?base_url=https://api.openai.com/v1` is
`remote` and refused, though its host is loopback.

What `LocalOnly` holds, in order:

1. `Resolve` refuses a URI whose endpoint is not local, or names none
   kit can check.
2. Each request's URL host is checked again, on whatever transport
   carries it, a `WithTransport` one included (the check wraps it, and
   option order does not matter). This catches an endpoint an adapter
   settled on from its own environment variable; `Hermetic()` closes
   that source.
3. With no `WithTransport`, kit builds the transport and guards the
   dial: a name is resolved, every address must be loopback, private
   (unless `AllowPrivate(false)`) or allowed, and the checked address is
   the one dialed, so a name that resolves to a public address, or is
   rebound after the check, cannot connect. That transport ignores
   proxy environment variables. With a caller transport, (2) is the
   guard: the dial is the caller's.
4. Redirects are never followed.

`Resolve` with `LocalOnly` returns a provider marked local. It forwards
every capability interface (an absent one answers
`ErrCapabilityNotSupported`) and has `Unwrap() llm.Provider` for the
adapter. Build the client with `LocalOnlyClient`, which unwraps, so
`Capabilities()` and `Provider()` are the adapter's own.

Not covered:

- `PickProvider`, `PickProviderInPool`, `ResolvedConfig.Fallbacks` and the
  llm.yaml `pool` hand back names and models, not providers. Resolve each
  with `LocalOnly` before it reaches `LocalOnlyClient`. `FilterLocal`
  narrows a pool by scheme default only: it does not see a host or
  `base_url` a URI adds later. It returns the pool as long as it came,
  with non-local entries disabled, because the picker reads an empty
  pool as "accept everything"; with no pool at all, give the picker an
  explicit one.
- Media URL fetches (`MediaSource` URLs) use their own client and can
  reach a remote host: pass media as bytes.
- An adapter built by calling its `New` directly.
- A provider you write: `LocalOnlyClient` accepts one only if it has
  `Local() bool` returning true, a claim kit does not verify.

## Model registry

`aim` (`hop.top/aim`, `v0.1.0-alpha.6`) is the source of truth for model
metadata — capabilities, modalities, cost, context windows. The picker
consumes this accessor; library code calls `llm.Default(ctx)` rather than
constructing a registry directly so tests and embedders can inject custom
sources via `llm.SetDefaultRegistry`. The lazy default reuses one
`aim.NewRegistry` across calls; swapping the provider invalidates that cache.

```go
t := true
reg, err := llm.Default(ctx)
models, _ := reg.Models(ctx, aim.Filter{ToolCall: &t})
```

## Request profile and budget tier

`RequestProfile` is the consumer-facing input to `PickProvider`:
an `aim.Filter` plus `MaxInputTokens` / `MaxOutputTokens` bounds (the picker
rejects models whose context window or output limit is smaller). `BudgetTier`
(`cheap` / `balanced` / `premium`) captures the cost/capability trade-off as a
stable categorical so the surface survives upstream pricing churn; use
`ParseBudgetTier` for case-insensitive CLI input. Layering rule: consumers
derive the profile from invocation context, kit picks the provider.

```go
t := true
prof := llm.RequestProfile{
    Filter:         aim.Filter{ToolCall: &t, StructuredOutput: &t},
    MaxInputTokens: 8192,
}
```

## Picker

`PickProvider` selects a single `*aim.Model` for a profile and budget:

```go
func PickProvider(ctx context.Context, reg *aim.Registry, profile RequestProfile, budget BudgetTier) (*aim.Model, error)
```

- Filter: queries `reg.Models(ctx, profile.Filter)`, then drops candidates
  whose known `Limit.Context` / `Limit.Output` falls below the profile's
  bounds. Unknown limits (zero) pass through.
- Rank: `BudgetCheap` minimises token-weighted price
  (`0.75*Cost.Input + 0.25*Cost.Output`); `BudgetPremium` maximises
  `Limit.Context` and tiebreaks on `Cost.Input`; `BudgetBalanced` picks
  `survivors[len/2]` after the price-asc sort. For even-sized survivor
  lists this is the upper-middle entry (e.g. `len=2` picks the more
  expensive of the two). Nil-cost models are price 0 (Cheap prefers,
  Premium loses tiebreaks).
- Tiebreak: alphabetical `(Provider, ID)` makes every call deterministic.

```go
reg, _ := llm.Default(ctx)
m, err := llm.PickProvider(ctx, reg, prof, llm.BudgetBalanced)
```

Errors are sentinel + structured: `errors.Is(err, llm.ErrNoProviderMatches)`
detects the no-match case; `var nme *llm.NoMatchError; errors.As(err, &nme)`
extracts `CandidateCount` and per-model `Eliminated` reasons for logs.

## Pool configuration

A `pool` block in `llm.yaml` restricts which `(scheme, model)` pairs the
picker is allowed to pick. An empty or missing pool means "everything in
aim's registry is fair game".

```yaml
pool:
  - alias: fast
    scheme: openai
    model: gpt-4o-mini
  - alias: legacy
    scheme: openai
    model: gpt-3.5-turbo
    enabled: false
```

Resolution order is **file < env < CLI**: `LLM_POOL_DISABLE` is a comma-
separated list of aliases or `scheme:model` strings that flips matching
entries off; downstream CLIs that already parsed flags pass the same shape
to `ResolvePool` for a final layer of overrides.

```go
pool, _ := llm.LoadPool()
m, _ := llm.PickProviderInPool(ctx, reg, prof, llm.BudgetBalanced, pool)
```

Pool eliminations surface through `NoMatchError.Eliminated` with
`Stage == "pool_disabled"` so operators can distinguish "pool too narrow"
from "all pool members eliminated by budget caps".

## Tracing

`PickProvider` emits one structured `slog` event per call, gated on the
`LLM_PICKER_TRACE` environment variable. Recognised truthy values (case-
insensitive): `1`, `true`, `on`, `yes`. Anything else, including unset,
suppresses the event. Tracing also stays silent on registry-query errors —
only successful picks and `ErrNoProviderMatches` outcomes trace.

Stable keys: `picker.budget`, `picker.filter.{tool_call,reasoning,structured_output,temperature,provider,family,input,output}`,
`picker.profile.max_{input,output}_tokens`, `picker.candidate_count`,
`picker.eliminated_count`, `picker.outcome` (`matched` / `no_match`), and on
match `picker.chosen.provider` / `picker.chosen.model`. See the `picker.go`
package doc for the full list.

Sample line:

```text
level=INFO msg=llm.pick picker.budget=balanced picker.filter.tool_call=true picker.filter.reasoning=<nil> picker.filter.structured_output=<nil> picker.filter.temperature=<nil> picker.profile.max_input_tokens=8192 picker.candidate_count=12 picker.eliminated_count=3 picker.outcome=matched picker.chosen.provider=openai picker.chosen.model=gpt-4o
```

Enable programmatically before invoking the picker:

```go
os.Setenv("LLM_PICKER_TRACE", "1")
m, err := llm.PickProvider(ctx, reg, prof, llm.BudgetBalanced)
```

## Custom adapters

```go
llm.Register("myscheme", func(cfg llm.ResolvedConfig) (llm.Provider, error) {
    return &MyAdapter{model: cfg.Model}, nil
})
```

Without a declaration the scheme's key comes from the aim catalog, else
`MYSCHEME_API_KEY`. Declare what the catalog cannot know:

```go
llm.Register("myscheme", New, llm.Declaration{
    Key:       &llm.ProviderKey{EnvVars: []string{"MY_KEY", "MY_OLD_KEY"}},
    BaseURL:   "https://api.example.com/v1", // passed as cfg.Provider.BaseURL
    Protocols: []string{"my-protocol"},      // serve catalog providers speaking it
})
```

A declaration outranks the catalog. `Key` is used as given
(`&llm.ProviderKey{Optional: true}` with no names: takes no key);
`BaseURL` applies when the URI names none, aliases included; a protocol
has one claimant, and a second `Register` claiming it panics.

## Interfaces

| Interface | Methods |
|-----------|---------|
| `Provider` | Base provider |
| `Completer` | `Complete(ctx, []Message) (Response, error)` |
| `Streamer` | `Stream(ctx, []Message) (TokenIterator, error)` |
| `ToolCaller` | `CompleteWithTools(ctx, []Message, []ToolDef) (Response, error)` |
| `ImageGenerator` | `GenerateImage(ctx, ImageRequest) (ImageResponse, error)` |
| `SpeechSynthesizer` | `Synthesize(ctx, SynthesizeRequest) (SynthesizeResponse, error)` |
| `Transcriber` | `Transcribe(ctx, TranscribeRequest) (TranscribeResponse, error)` |
| `VideoAnalyzer` | `AnalyzeVideo(ctx, ...)` |
| `VideoGenerator` | `GenerateVideo(ctx, VideoGenRequest)` |

## Sub-packages

| Package | Description |
|---------|-------------|
| [anthropic/](../../../go/ai/llm/anthropic/README.md) | Anthropic Messages API adapter |
| [openai/](../../../go/ai/llm/openai/README.md) | OpenAI-compatible adapter (+ OpenRouter, xAI, Groq, etc.) |
| [google/](../../../go/ai/llm/google/README.md) | Google Gemini REST adapter |
| [ollama/](../../../go/ai/llm/ollama/README.md) | Ollama local inference adapter |
| [triton/](../../../go/ai/llm/triton/README.md) | NVIDIA Triton Inference Server scorer |
| [routellm/](../../../go/ai/llm/routellm/README.md) | RouteLLM cost-aware routing adapter |
| [router/](../../../go/ai/llm/router/README.md) | Native routing engine (BERT, intent-based) |
| [errors/](../../../go/ai/llm/errors/README.md) | Structured error types with fallback semantics |

## Pricing

`llm.PriceOf(ctx, scheme, model) (llm.Price, bool)` gives a model's USD rate per million tokens, for `Usage.Cost`.

- Source: aim catalog cache already on disk (registry from `llm.Default`; `SetDefaultRegistry` redirects it). Never fetches; no cache returns `(Price{}, false)`.
- Local schemes (`ollama`, `lmstudio`, `routellm`, `triton`, loopback catalog providers): `(Price{}, true)`.
- Unknown provider, model, or cost: `(Price{}, false)`. Curated aliases (`fireworks`) resolve.

## Related pages

- [`go-primitives.md`](go-primitives.md): `llm` and its sub-packages among the Go primitives
- [`bus-api.md`](bus-api.md): the bus `WithBus` publishes to
- [`../concepts/bus-overview.md`](../concepts/bus-overview.md): topic naming the `kit.ai.*` topics follow
