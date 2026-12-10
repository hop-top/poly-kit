# reference

Exact details per API: signatures, flags, exit codes, config shapes, wire formats. Concepts and how-tos live in the sibling sections. Each page opens with the package it documents and who it is for; [`go-primitives`](go-primitives.md) indexes every Go primitive by task.

## Contents

- **CLI factory:** [`cli-api-reference`](cli-api-reference.md) · [`ts-api-reference`](../../../sdk/ts/docs/ts-api-reference.md) · [`py-api-reference`](../../../sdk/py/docs/py-api-reference.md) · [`help-rendering`](help-rendering.md)
- **Flags and completion:** [`flag-enums`](flag-enums.md) · [`completion-api`](completion-api.md) · [`alias-api`](alias-api.md) · [`setflag-textflag-api`](setflag-textflag-api.md)
- **Console:** [`output`](output.md) · [`log-api`](log-api.md) · [`hay`](hay.md) · [`wizard-api`](wizard-api.md) · [`ps`](ps.md)
- **Config and paths:** [`config`](config.md) · [`xdg`](xdg.md)
- **Command surfaces (REST, RPC, socket wire, transports):** [`cmdsurface`](cmdsurface.md) · [`cmdreflect`](cmdreflect.md) · [`transport-api`](transport-api.md) · [`transportsvc`](transportsvc.md) · [`socket-wire`](socket-wire.md) · [`api-surfaces`](api-surfaces.md)
- **MCP:** [`mcpsdk`](mcpsdk.md) · [`mcp-tasks`](mcp-tasks.md)
- **Served middleware:** [`served-middleware`](served-middleware.md) · [`served-observability`](served-observability.md)
- **Guardrails (paths, rate, egress, dry-run, mode, provenance):** [`scope`](scope.md) · [`breaker`](breaker.md) · [`redact`](redact.md) · [`sideeffect`](sideeffect.md) · [`stage`](stage.md) · [`provenance`](provenance.md) · [`policy-identity`](policy-identity.md)
- **Conformance and parity:** [`conformance`](conformance.md) · [`compliance-api`](compliance-api.md) · [`parity-contract`](parity-contract.md)
- **Consent and telemetry:** [`consent-grants`](consent-grants.md) · [`telemetry`](telemetry.md) · [`telemetry-compliance`](telemetry-compliance.md)
- **AI and agents:** [`llm`](llm.md) · [`judge`](judge.md) · [`prompt`](prompt.md) · [`toolspec-api`](toolspec-api.md) · [`uxp`](uxp.md)
- **Bus and events:** [`bus-api`](bus-api.md) · [`domain-events`](domain-events.md) · [`notify-sinks`](notify-sinks.md)
- **Engine:** [`engine-protocol`](engine-protocol.md) · [`engine-security`](engine-security.md) · [`engine-sync`](engine-sync.md)
- **SDK long-form (detail behind each SDK README):** [`py-sdk`](../../../sdk/py/docs/py-sdk.md) · [`rs-sdk`](../../../sdk/rs/docs/rs-sdk.md) · [`php-sdk`](../../../sdk/experimental/php/docs/php-sdk.md)
- **Catalogs:** [`capability-index`](capability-index.md) · [`capability-parity`](capability-parity.md) · [`go-primitives`](go-primitives.md) · [`qmochi-charts`](qmochi-charts.md)
- **Utilities (retry, env, time parsing, JSONL, helpers):** [`util-helpers`](util-helpers.md)
