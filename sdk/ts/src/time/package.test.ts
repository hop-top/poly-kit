/**
 * `@hop-top/kit/time` runs in a browser as it is: importing it loads no other
 * module of this package, no dependency and no Node API. Checked on the source
 * graph and on the files the build publishes.
 */
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import * as path from 'node:path';
import { build } from 'esbuild';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

const pkgDir = path.join(__dirname, '..', '..');
const pkg = JSON.parse(readFileSync(path.join(pkgDir, 'package.json'), 'utf8')) as {
  scripts: Record<string, string>;
};

/** What a browser bundle of an entry reads, and what it could not include. */
async function graph(entry: string, root: string) {
  const result = await build({
    entryPoints: [entry],
    absWorkingDir: root,
    bundle: true,
    platform: 'browser',
    write: false,
    metafile: true,
    logLevel: 'silent',
  });
  const inputs = Object.keys(result.metafile.inputs);
  const external = Object.values(result.metafile.inputs)
    .flatMap((input) => input.imports)
    // "<runtime>" is esbuild's own helper code, not an import of ours.
    .filter((i) => i.external && i.path !== '<runtime>')
    .map((i) => i.path);
  return { inputs, external, code: result.outputFiles[0].text };
}

const NODE_GLOBALS = /\b(process|Buffer|__dirname|__filename)\b\s*[.([]/;

describe('time source', () => {
  it('imports only its own files and touches no Node global', async () => {
    const got = await graph('src/time/index.ts', pkgDir);
    expect(got.inputs.length).toBeGreaterThan(1);
    expect(got.inputs.filter((i) => !i.startsWith('src/time/'))).toEqual([]);
    expect(got.external).toEqual([]);
    expect(got.code).not.toMatch(NODE_GLOBALS);
  });
});

describe('time as built', () => {
  let out: string;

  beforeAll(() => {
    out = mkdtempSync(path.join(tmpdir(), 'kit-ts-timebuild-'));
    // The real build script, so chunk splitting is what gets published.
    const [, ...args] = pkg.scripts.build.split(/\s+/);
    execFileSync(path.join(pkgDir, 'node_modules', '.bin', 'tsup'), [...args, '--out-dir', out, '--silent'], {
      cwd: pkgDir,
      stdio: 'pipe',
    });
  }, 120_000);

  afterAll(() => { rmSync(out, { recursive: true, force: true }); });

  it('bundles for a browser from its own entry and shared chunks', async () => {
    const got = await graph('time/index.js', out);
    expect(got.inputs.filter((i) => i !== 'time/index.js' && !/^chunk-[\w-]+\.js$/.test(i))).toEqual([]);
    expect(got.external).toEqual([]);
    expect(got.code).not.toMatch(NODE_GLOBALS);
    // A chunk shared with another module would bring that module's code.
    expect(got.code).not.toMatch(/\brequire\(["']/);
    // A chunk shared with another module would bring that module's code; the
    // build marks each source file it put into one.
    const sources = got.inputs.flatMap((input) =>
      [...readFileSync(path.join(out, input), 'utf8').matchAll(/^\/\/ (src\/\S+)$/gm)].map((m) => m[1]));
    expect(sources).toContain('src/time/zone.ts');
    expect(sources.filter((source) => !source.startsWith('src/time/'))).toEqual([]);
  });
});
