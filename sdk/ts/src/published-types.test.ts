/**
 * Consumer-side type-check of the published declarations.
 *
 * The package's own `tsc` run only ever sees `src/`; what adopters get is
 * the bundled `dist/*.d.ts` that tsup emits. The bundler can drop imports
 * or turn a type into a value while rolling declarations into shared
 * chunks, and neither `src/` type-checking nor `skipLibCheck: true`
 * consumers would notice. This test builds the package into a staged
 * `node_modules/@hop-top/kit`, then type-checks a consumer importing
 * every `exports` subpath with `skipLibCheck: false` under each
 * `moduleResolution` mode adopters use. node16 is the exception: kit's
 * CommonJS declarations import ESM-only commander, which node16 reports
 * as TS1479 in the declarations themselves, so node16 consumers need
 * `skipLibCheck` (the documented migration is nodenext or bundler).
 */
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import * as path from 'node:path';
import * as ts from 'typescript';

const pkgDir = path.join(__dirname, '..');
const pkg = JSON.parse(readFileSync(path.join(pkgDir, 'package.json'), 'utf8')) as {
  name: string;
  exports: Record<string, unknown>;
  scripts: Record<string, string>;
};

// Inside the package rather than the OS temp dir: the staged package's
// declarations import commander, zod, @types/node and friends, which
// only resolve from a path under sdk/ts/node_modules' reach.
const stageDir = path.join(pkgDir, `.consumer-types-${process.pid}`);
const stagedPkgDir = path.join(stageDir, 'node_modules', ...pkg.name.split('/'));

type Mode = Pick<ts.CompilerOptions, 'module' | 'moduleResolution' | 'skipLibCheck'>;

const modes: Record<string, Mode> = {
  // node10 ignores `exports`; subpaths resolve only through `typesVersions`.
  node10: { module: ts.ModuleKind.CommonJS, moduleResolution: ts.ModuleResolutionKind.Node10, skipLibCheck: false },
  // Resolution only: TS1479 on commander inside the declarations is expected.
  node16: { module: ts.ModuleKind.Node16, moduleResolution: ts.ModuleResolutionKind.Node16, skipLibCheck: true },
  nodenext: { module: ts.ModuleKind.NodeNext, moduleResolution: ts.ModuleResolutionKind.NodeNext, skipLibCheck: false },
  bundler: { module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler, skipLibCheck: false },
};

/** Consumer source: one namespace import per exports subpath, plus typed uses. */
function consumerSource(): string {
  const specs = Object.keys(pkg.exports).map((k) => (k === '.' ? pkg.name : `${pkg.name}/${k.slice(2)}`));
  const imports = specs.map((s, i) => `import * as m${i} from '${s}';`).join('\n');
  return `${imports}
import type { CliError } from '${pkg.name}/output';
import { output } from '${pkg.name}';
import { createLogger, type Logger } from '${pkg.name}/log';
import { completionCommand, generateBashCompletion } from '${pkg.name}/completion';
import { CompletionRegistry, staticValues, type Completer } from '${pkg.name}/completion-values';
import { loadToolSpec, type ToolSpec } from '${pkg.name}/toolspec';
import { Factor, formatReport, type Report } from '${pkg.name}/compliance';
import { compliance, completion, completionValues, log, toolspec } from '${pkg.name}';

// Types re-exported through the root barrel's namespaces must stay types.
export const viaSubpath: CliError | null = output.wrapError(new Error('x'), output.CODE_GENERIC, output.EXIT_GENERIC);
export const viaNamespace: output.CliError | null = viaSubpath;

// Named symbols adopters import; pinned so dropping a subpath from the
// exports map (which also drops it from the loop above) still fails.
export const logger: Logger = createLogger();
export const logNs: log.Logger = log.createLogger();
export const completionFns = [completionCommand, generateBashCompletion, completion.generateZshCompletion];
export const completer: Completer = staticValues('a');
export const registry: completionValues.CompletionRegistry = new CompletionRegistry();
export const loadSpec: (p: string) => ToolSpec = loadToolSpec;
export const loadSpecNs: (p: string) => toolspec.ToolSpec = toolspec.loadToolSpec;
export const report = (r: Report): string => formatReport(r, 'json');
export const factor: compliance.Factor = Factor.SelfDescribing;
export const all = [${specs.map((_, i) => `m${i}`).join(', ')}];
`;
}

describe('published declarations', () => {
  const files: string[] = [];

  beforeAll(() => {
    rmSync(stageDir, { recursive: true, force: true });
    mkdirSync(stagedPkgDir, { recursive: true });
    copyFileSync(path.join(pkgDir, 'package.json'), path.join(stagedPkgDir, 'package.json'));

    // Run the real build script, redirected into the staged package.
    const [bin, ...args] = pkg.scripts.build.split(/\s+/);
    expect(bin).toBe('tsup');
    execFileSync(
      path.join(pkgDir, 'node_modules', '.bin', 'tsup'),
      [...args, '--out-dir', path.join(stagedPkgDir, 'dist'), '--silent'],
      { cwd: pkgDir, stdio: 'pipe' },
    );

    // Own package.json: without it the consumer's nearest manifest is
    // sdk/ts's, and a self-reference import would resolve the package
    // to ./dist instead of the staged build.
    writeFileSync(path.join(stageDir, 'package.json'), '{ "name": "consumer", "private": true }\n');

    // Both module formats: .mts is an ESM consumer, .cts a CJS one.
    const src = consumerSource();
    for (const ext of ['mts', 'cts']) {
      const file = path.join(stageDir, `consumer.${ext}`);
      writeFileSync(file, src);
      files.push(file);
    }
  }, 120_000);

  afterAll(() => { rmSync(stageDir, { recursive: true, force: true }); });

  // Runtime resolution through the package `exports` map, outside any test alias.
  it.each(Object.keys(pkg.exports))('%s resolves and loads from the built package', (key) => {
    const req = createRequire(files[1]);
    const spec = key === '.' ? pkg.name : `${pkg.name}/${key.slice(2)}`;
    expect(typeof req(spec)).toBe('object');
  });

  // A fresh Node process: what requiring these from the built package pulls in.
  it('./bus loads no dependency, and ./bus/kafka only kafkajs', () => {
    const probe = `
      const outside = () => [...new Set(Object.keys(require.cache)
        .filter((file) => !file.startsWith(${JSON.stringify(stagedPkgDir)}))
        .map((file) => file.split(/node_modules[\\/]/).pop().split(/[\\/]/)[0]))];
      const bus = require('${pkg.name}/bus');
      const alone = outside();
      const kafka = require('${pkg.name}/bus/kafka');
      const closed = kafka.createKafkaBus({ brokers: ['127.0.0.1:1'] });
      closed.close()
        .then(() => closed.publish(bus.createEvent('kit.test.record.created', 'kit.test', 1)))
        .catch((error) => console.log(JSON.stringify({
          alone, withKafka: outside(), sameError: error instanceof bus.BusClosedError,
        })));
    `;
    const out = execFileSync(process.execPath, ['-e', probe], { cwd: stageDir, encoding: 'utf8' });
    expect(JSON.parse(out)).toEqual({ alone: [], withKafka: ['kafkajs'], sameError: true });
  });

  it('the memory bus never keeps a process alive for a retry', () => {
    const script = `
      const { createMemoryBus, createEvent } = require('${pkg.name}/bus');
      const bus = createMemoryBus({ onReport: () => {} });
      bus.subscribe('kit.test.#', () => { console.log('called'); throw new Error('nope'); },
        { group: 'g', retry: { initialMs: 60000 } });
      bus.publish(createEvent('kit.test.record.created', 'kit.test', 1));
    `;
    const out = execFileSync(process.execPath, ['-e', script], { cwd: stageDir, encoding: 'utf8', timeout: 20_000 });
    expect(out).toBe('called\n');
  });

  it.each(Object.entries(modes).map(([name, m]) => [name, m.skipLibCheck] as const))(
    'type-check clean (moduleResolution %s, skipLibCheck %s)', (mode) => {
    const program = ts.createProgram(files, {
      ...modes[mode],
      target: ts.ScriptTarget.ES2022,
      strict: true,
      noEmit: true,
      // `tsc --init` default; node16/nodenext imply it. Without it a
      // node10 consumer trips on zod's own default imports (TS1259).
      esModuleInterop: true,
      types: ['node'],
      typeRoots: [path.join(pkgDir, 'node_modules', '@types')],
    });
    const diagnostics = ts.getPreEmitDiagnostics(program);
    const report = ts.formatDiagnostics(diagnostics, {
      getCanonicalFileName: (f) => f,
      getCurrentDirectory: () => stageDir,
      getNewLine: () => '\n',
    });
    expect(report).toBe('');
  }, 60_000);
});
