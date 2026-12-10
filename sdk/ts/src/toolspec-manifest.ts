/**
 * Port of Go's `toolspec.Manifest` and `BuildManifest`
 * (go/ai/toolspec/spec.go, go/ai/toolspec/cli/spec_command.go): the
 * flat, snake_case capability manifest a `<tool> spec` command emits,
 * projected from a commander tree carrying kit/* annotations.
 *
 * Byte parity with Go is pinned by
 * sdk/tests/cross-lang/fixtures/toolspec-manifest*.json.
 */

import type {
  Command as CommanderCommand,
  Option as CommanderOption,
} from "commander";
import {
  annotationsOf,
  declaredArgs,
  encodeGoJSON,
  flagChoices,
  flagTypeAndDefault,
  isBuiltin,
  isHidden,
  isRunnable,
  parseKitArgs,
  splitCSV,
  walkCommands,
  type Annotations,
} from "./toolspec-internal.js";
import { inferredDestructive } from "./sideeffect.js";

/**
 * Manifest schema version kit emits; kit owns it, adopters do not
 * declare one. 1.1 added per-command
 * fields; 1.2 adds per-flag `required` and `choices` and per-argument
 * `variadic`. Each is additive over the one before.
 */
export const LATEST_SCHEMA_VERSION = "1.2";

/** Value side_effect / idempotent carry when nothing was declared. */
export const SIDE_EFFECT_UNKNOWN = "unknown";
export const IDEMPOTENT_UNKNOWN = "unknown";

export interface ManifestArg {
  name: string;
  required?: boolean;
  /** Schema 1.2: a kit/args `name...` entry, always the last argument. */
  variadic?: boolean;
}

export interface ManifestFlag {
  name: string;
  short?: string;
  type?: string;
  description?: string;
  default?: string;
  since_version?: string;
  /** Schema 1.2: commander makeOptionMandatory (cobra MarkFlagRequired). */
  required?: boolean;
  /** Schema 1.2: commander `.choices()` (kit WithFlagEnum), in order. */
  choices?: string[];
}

export interface ManifestExample {
  title: string;
  command: string;
  output?: string;
}

export interface ManifestNextStep {
  when?: string;
  suggest: string;
  reason?: string;
}

/** One invocable command. Field order is the Go struct order. */
export interface ManifestCommand {
  path: string[];
  short: string;
  side_effect: string;
  idempotent: string;
  args?: ManifestArg[];
  flags?: ManifestFlag[];
  exit_codes?: string[];
  deprecated?: boolean;
  deprecated_since?: string;
  removal_target?: string;
  since_version?: string;
  long?: string;
  retryable: boolean;
  /** Raw JSON Schema text, embedded verbatim (Go RawJSON). */
  output_schema?: string;
  output_schema_version?: string;
  examples?: ManifestExample[];
  next_steps?: ManifestNextStep[];
  top_level_verb?: boolean;
  hierarchical?: boolean;
  passthrough?: boolean;
  destructive_token_required?: boolean;
  dry_run_supported: boolean;
  dry_run_rationale?: string;
  reserved?: boolean;
  hidden?: boolean;
}

/** Where a curated entry came from (Go toolspec.Provenance). */
export interface ManifestProvenance {
  source?: string;
  retrieved_at?: string;
  confidence?: number;
}

/** A known error output and its fix (Go toolspec.ErrorPattern). */
export interface ManifestErrorPattern {
  pattern: string;
  fix: string;
  source?: string;
  cause?: string;
  fixes?: string[];
  confidence?: number;
  provenance?: ManifestProvenance;
}

/** A canonical multi-step sequence (Go toolspec.Workflow). */
export interface ManifestWorkflow {
  name: string;
  steps: string[];
  after?: Record<string, string[]>;
  provenance?: ManifestProvenance;
}

/** How an agent discovers tool state (Go toolspec.StateIntrospection). */
export interface ManifestStateIntrospection {
  config_commands?: string[];
  env_vars?: string[];
  auth_commands?: string[];
}

export interface Manifest {
  tool: string;
  version: string;
  schema_version: string;
  commands: ManifestCommand[];
  /** Curation, carried verbatim; omitted when the tool curated nothing. */
  error_patterns?: ManifestErrorPattern[];
  workflows?: ManifestWorkflow[];
  state_introspection?: ManifestStateIntrospection;
}

export interface BuildManifestOptions {
  /** Include deprecated commands (Go --include-deprecated). */
  includeDeprecated?: boolean;
  /** Depth-1 verbs the tool reserves (Go Root.IsReserved). */
  reserved?: Iterable<string>;
  /**
   * The command being executed, if any. It gets the -h/--help flag
   * cobra adds to the executing command, as a live Go run lists.
   */
  invokedCommand?: CommanderCommand;
  /** Known error patterns (Go WithErrorPatterns). */
  errorPatterns?: ManifestErrorPattern[];
  /** Canonical workflows (Go WithWorkflows). */
  workflows?: ManifestWorkflow[];
  /** State discovery hints (Go WithStateIntrospection). */
  stateIntrospection?: ManifestStateIntrospection;
}

// --- Annotation reading (Go cmdreflect / cmdmeta) ---

function flagSince(ann: Annotations): Map<string, string> {
  const out = new Map<string, string>();
  for (const entry of (ann["kit/flag-since"] ?? "").split(",")) {
    const e = entry.trim();
    const eq = e.indexOf("=");
    if (eq < 0) continue;
    out.set(e.slice(0, eq).trim(), e.slice(eq + 1).trim());
  }
  return out;
}

/** Go's json decoding matches keys exactly first, then case-insensitively. */
function fieldOf(rec: Record<string, unknown>, name: string): unknown {
  if (name in rec) return rec[name];
  const k = Object.keys(rec).find((x) => x.toLowerCase() === name);
  return k === undefined ? undefined : rec[k];
}

/** Decode a JSON list annotation; absent or malformed yields undefined. */
function decodeList<T>(
  raw: string | undefined,
  fields: { name: string; required: boolean }[],
): T[] | undefined {
  if (!raw) return undefined;
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return undefined;
  }
  if (parsed === null) return [];
  if (!Array.isArray(parsed)) return undefined;
  const out: T[] = [];
  for (const item of parsed) {
    if (item === null) {
      out.push(Object.fromEntries(fields.filter((f) => f.required).map((f) => [f.name, ""])) as T);
      continue;
    }
    if (typeof item !== "object" || Array.isArray(item)) return undefined;
    const rec: Record<string, string> = {};
    for (const f of fields) {
      const v = fieldOf(item as Record<string, unknown>, f.name);
      if (v === undefined || v === null) {
        if (f.required) rec[f.name] = "";
        continue;
      }
      if (typeof v !== "string") return undefined;
      if (v !== "" || f.required) rec[f.name] = v;
    }
    out.push(rec as T);
  }
  return out;
}

const DRY_RUN_SIDE_EFFECTS = new Set([
  "write",
  "write-local",
  "write-shared",
  "destructive",
  "destructive-local",
  "destructive-shared",
]);

// Go cmdmeta.IsDryRunSupported: an explicit kit/dry-run wins, then an
// unannotated destructive-named leaf (inferred destructive) is supported,
// then the declared side-effect tier decides.
function dryRunSupported(name: string, ann: Annotations): boolean {
  switch (ann["kit/dry-run"]) {
    case "opted-out":
      return false;
    case "supported":
      return true;
  }
  if (inferredDestructive(name, ann)) return true;
  return DRY_RUN_SIDE_EFFECTS.has(ann["kit/side-effect"] ?? "");
}

function manifestFlags(
  cmd: CommanderCommand,
  ann: Annotations,
  withHelp: boolean,
): ManifestFlag[] | undefined {
  const since = flagSince(ann);
  const visible = (cmd.options as readonly CommanderOption[]).filter((o) => !o.hidden);
  const flags: ManifestFlag[] = [];
  for (const o of visible) {
    const name = (o.long ?? o.short ?? "").replace(/^-+/, "");
    if (name === "") continue;
    const [type, def] = flagTypeAndDefault(o);
    const f: ManifestFlag = { name };
    if (o.long && o.short) f.short = o.short.replace(/^-/, "");
    f.type = type;
    if (o.description) f.description = o.description;
    if (def !== "") f.default = def;
    const sv = since.get(name);
    if (sv) f.since_version = sv;
    if (o.mandatory) f.required = true;
    const choices = flagChoices(o);
    if (choices) f.choices = choices;
    flags.push(f);
  }
  // cobra adds -h/--help to the command it executes (and only that
  // one) before its RunE runs, so a live Go spec lists it there.
  if (withHelp && !flags.some((f) => f.name === "help")) {
    const help: ManifestFlag = { name: "help" };
    if (!flags.some((f) => f.short === "h")) help.short = "h";
    help.type = "bool";
    help.description = `help for ${cmd.name()}`;
    help.default = "false";
    flags.push(help);
  }
  flags.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  return flags.length > 0 ? flags : undefined;
}

/**
 * Declared positionals: kit/args when set (Go cmdmeta.ParseArgs:
 * `name?` optional, `name...` variadic, `name...?` both), else
 * commander's registered arguments. Keys in Go struct order.
 */
function manifestArgs(cmd: CommanderCommand, ann: Annotations): ManifestArg[] | undefined {
  const declared = parseKitArgs(ann["kit/args"]);
  const args: ManifestArg[] = declared
    ? declared.map((a) => {
        const out: ManifestArg = { name: a.name };
        if (!a.optional) out.required = true;
        if (a.variadic) out.variadic = true;
        return out;
      })
    : declaredArgs(cmd);
  return args.length > 0 ? args : undefined;
}

function manifestCommand(
  cmd: CommanderCommand,
  path: string[],
  hidden: boolean,
  reserved: boolean,
  invoked: boolean,
): ManifestCommand {
  const ann = annotationsOf(cmd);
  // commander's summary() is the one-liner when set; description()
  // then holds the long text (cobra Short / Long).
  const summary = cmd.summary();
  const short = summary || cmd.description();
  const long = summary ? cmd.description() : "";

  // Keys are inserted in Go struct order; the encoder keeps it.
  const out = {
    path,
    short,
    side_effect: ann["kit/side-effect"] || SIDE_EFFECT_UNKNOWN,
    idempotent: ann["kit/idempotent"] || IDEMPOTENT_UNKNOWN,
  } as ManifestCommand;

  const args = manifestArgs(cmd, ann);
  if (args) out.args = args;
  const flags = manifestFlags(cmd, ann, invoked);
  if (flags) out.flags = flags;
  const exitCodes = splitCSV(ann["kit/exit-codes"]);
  if (exitCodes) out.exit_codes = exitCodes;

  const deprecatedSince = ann["kit/deprecated-since"] ?? "";
  const removalTarget = ann["kit/removal-target"] ?? "";
  if (deprecatedSince || removalTarget) out.deprecated = true;
  if (deprecatedSince) out.deprecated_since = deprecatedSince;
  if (removalTarget) out.removal_target = removalTarget;
  if (ann["kit/since"]) out.since_version = ann["kit/since"];

  if (long) out.long = long;
  out.retryable = ann["kit/retryable"] === "true";
  const schema = ann["kit/output-schema"];
  if (schema) {
    out.output_schema = schema;
    if (ann["kit/output-schema-version"]) {
      out.output_schema_version = ann["kit/output-schema-version"];
    }
  }
  const examples = decodeList<ManifestExample>(ann["kit/examples"], [
    { name: "title", required: true },
    { name: "command", required: true },
    { name: "output", required: false },
  ]);
  if (examples && examples.length > 0) out.examples = examples;
  const nextSteps = decodeList<ManifestNextStep>(ann["kit/next-steps"], [
    { name: "when", required: false },
    { name: "suggest", required: true },
    { name: "reason", required: false },
  ]);
  if (nextSteps && nextSteps.length > 0) out.next_steps = nextSteps;

  if (ann["kit/top-level-verb"] === "true") out.top_level_verb = true;
  if (ann["kit/hierarchical"] === "true") out.hierarchical = true;
  if (ann["kit/passthrough"] === "true") out.passthrough = true;
  const token = ann["kit/destructive-token"];
  if (token === "required" || token === "true") out.destructive_token_required = true;
  out.dry_run_supported = dryRunSupported(cmd.name(), ann);
  if (ann["kit/dry-run-rationale"]) out.dry_run_rationale = ann["kit/dry-run-rationale"];
  if (reserved) out.reserved = true;
  if (hidden) out.hidden = true;
  return out;
}

/**
 * Project a commander tree into the Go-shaped Manifest (Go
 * BuildManifest). Lists every runnable command except framework
 * builtins (help, completion, man) and, unless includeDeprecated,
 * deprecated ones; hidden and reserved commands stay listed and say
 * so. Children are visited in name order and flags sorted by name,
 * as cobra and pflag do by default.
 *
 * @param _schemaVersion ignored; kit owns the schema version and
 * always emits LATEST_SCHEMA_VERSION.
 * @deprecated the schemaVersion parameter is ignored; kit owns the
 * schema version; will be removed in a future release.
 */
export function buildManifest(
  program: CommanderCommand,
  _schemaVersion: string,
  opts: BuildManifestOptions = {},
): Manifest {
  const m: Manifest = {
    tool: program.name(),
    version: program.version() ?? "",
    schema_version: LATEST_SCHEMA_VERSION,
    commands: [],
  };
  walkCommands(program, opts.reserved, (cmd, parent, path, reserved) => {
    const ann = annotationsOf(cmd);
    const deprecated = !!(ann["kit/deprecated-since"] || ann["kit/removal-target"]);
    if (!isRunnable(cmd) || isBuiltin(cmd, parent)) return;
    if (deprecated && !opts.includeDeprecated) return;
    m.commands.push(
      manifestCommand(cmd, path, isHidden(cmd, parent), reserved, cmd === opts.invokedCommand),
    );
  });
  if (opts.errorPatterns?.length) m.error_patterns = opts.errorPatterns.map((e) => ({ ...e }));
  if (opts.workflows?.length) m.workflows = opts.workflows.map(copyWorkflow);
  if (opts.stateIntrospection) m.state_introspection = { ...opts.stateIntrospection };
  return m;
}

/** Copy a workflow, ordering `after` keys as Go sorts map keys. */
function copyWorkflow(w: ManifestWorkflow): ManifestWorkflow {
  if (!w.after) return { ...w };
  const after: Record<string, string[]> = {};
  for (const k of Object.keys(w.after).sort()) after[k] = w.after[k]!;
  return { ...w, after };
}

/**
 * Render a Manifest exactly as Go's `output.Render(w, "json", m)`:
 * two-space indent, HTML-escaped strings, trailing newline, fields
 * in Go struct order with omitempty applied.
 */
export function renderManifestJSON(m: Manifest): string {
  return encodeGoJSON(m, 0, new Set(["output_schema"])) + "\n";
}
