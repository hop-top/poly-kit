# Policy identity reference

> Reference for how `hop.top/kit/go/runtime/policy` (and the Rust port,
> `hop_top_kit::policy`) resolves the principal a rule is evaluated
> against, and how it fails closed. For hosts wiring the policy engine
> into a CLI or a served surface.

Policy-gated operations are never allowed because of the caller's
environment or a lookup failure.

## No env role by default

`DefaultPrincipalResolver` reads only `ContextPrincipalKey` on ctx. With
none, the principal is anonymous (`source: "none"`, empty id and role).

`KIT_POLICY_ROLE` and `$USER` are read only when the host passes
`policy.WithEnvPrincipal()` (Rust: `EngineBuilder::env_principal()`);
the principal then has `source: "env"`, and ctx still wins over env.
The environment is self-asserted by whoever launched the process, so
treat that option as single-user CLI convenience.

## Server mode

A host that serves other callers passes `policy.WithServerMode()`
(Rust: `.server_mode()`). `NewEngine` then returns an error if
`WithEnvPrincipal` is also set. Resolve the principal from the request
and put it on ctx, or install `WithPrincipalResolver`.

## Resolver errors deny

A resolver that cannot determine the principal (a failed membership
lookup) returns `Principal{Err: err}` (Rust: `Principal { err: Some(..), .. }`).
The engine then denies every veto-able topic with
`PolicyDeniedError{PolicyName: policy.ReasonPrincipalResolution}`
(`kit.principal-resolution`), even when no rule matches. Never fall back
to an env-derived principal on lookup error.

A resolver panic is recovered and denied the same way in Go. In Rust a
panic in a resolver is not caught.

## No disable switch

kit defines no `KIT_POLICY_DISABLE` or any other way to turn the engine
off from the environment. A host that skips engine construction does so
outside kit, with no kit audit trail; do not offer that in server mode.
