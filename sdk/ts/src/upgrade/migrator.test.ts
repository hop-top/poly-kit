import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { createMemoryBus } from '../bus';
import {
  BackupUnsupportedError,
  Migrator,
  Registry,
  abortError,
  isBackupUnsupported,
  isCanceled,
  isNotRestored,
  isVerifyError,
  readVersionFile,
  type SchemaDriver,
  type Unlock,
} from './index';

let dir: string;
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), 'migrator-test-'));
});
afterEach(() => rmSync(dir, { recursive: true, force: true }));

const tick = (ms = 5) => new Promise<void>((r) => setTimeout(r, ms));

/** An async, lockable, version-storing driver over one shared store. */
class SharedStore {
  version = '';
  log: string[] = [];
  private held = false;
  private waiters: (() => void)[] = [];

  async acquire(signal?: AbortSignal): Promise<Unlock> {
    while (this.held) {
      await new Promise<void>((resolve, reject) => {
        const onAbort = () => reject(abortError(signal as AbortSignal));
        if (signal?.aborted) return onAbort();
        signal?.addEventListener('abort', onAbort, { once: true });
        this.waiters.push(() => {
          signal?.removeEventListener('abort', onAbort);
          resolve();
        });
      });
    }
    this.held = true;
    return () => {
      this.held = false;
      this.log.push('unlock');
      this.waiters.shift()?.();
    };
  }

  driver(name = 'db'): SchemaDriver {
    return {
      name: () => name,
      storesVersion: true,
      version: async () => {
        await tick(1);
        return this.version;
      },
      setVersion: async (v) => {
        await tick(1);
        this.version = v;
      },
      backup: () => {
        throw new BackupUnsupportedError();
      },
      restore: () => {
        throw new BackupUnsupportedError();
      },
      lock: (signal) => this.acquire(signal),
    };
  }
}

function registryWith(upLog: string[], ...versions: string[]): Registry {
  const reg = new Registry();
  for (const v of versions) {
    reg.register({
      schema: 'db',
      version: v,
      up: async () => {
        upLog.push('up ' + v);
        await tick(20);
      },
    });
  }
  return reg;
}

describe('Migrator concurrency', () => {
  it('a second run awaits the first unlock, then finds nothing pending', async () => {
    const store = new SharedStore();
    const ups: string[] = [];
    const reg = registryWith(ups, '1.1.0', '1.2.0');
    const a = new Migrator('t', '1.2.0', { registry: reg, dataDir: dir });
    const b = new Migrator('t', '1.2.0', { registry: reg, dataDir: dir });
    a.addDriver(store.driver());
    b.addDriver(store.driver());

    let bDone = false;
    const first = a.run();
    await tick(2); // a holds the lock now
    const second = b.run().then(() => {
      bDone = true;
    });
    await tick(10);
    expect(bDone, 'b must still wait while a holds the lock').toBe(false);
    await first;
    await second;

    expect(ups).toEqual(['up 1.1.0', 'up 1.2.0']);
    expect(a.history()).toHaveLength(2);
    expect(b.history()).toHaveLength(0);
    expect(store.version).toBe('1.2.0');
    expect(store.log).toEqual(['unlock', 'unlock']);
  });

  it('a waiting lock fails with the signal text when the run is aborted', async () => {
    const store = new SharedStore();
    const ups: string[] = [];
    const reg = registryWith(ups, '1.1.0');
    const a = new Migrator('t', '1.1.0', { registry: reg, dataDir: dir });
    const b = new Migrator('t', '1.1.0', { registry: reg, dataDir: dir });
    a.addDriver(store.driver());
    b.addDriver(store.driver());
    const first = a.run();
    await tick(2);
    const ctl = new AbortController();
    const second = b.run(ctl.signal);
    await tick(2);
    ctl.abort();
    const err = await second.then(
      () => undefined,
      (e: unknown) => e,
    );
    expect((err as Error).message).toBe('migrate db: lock: context canceled');
    expect(isCanceled(err)).toBe(true);
    await first;
    expect(store.log).toEqual(['unlock']);
  });
});

describe('Migrator error paths', () => {
  function lockable(log: string[]): SchemaDriver {
    let version = '1.0.0';
    return {
      name: () => 'db',
      version: () => version,
      setVersion: (v) => {
        version = v;
      },
      backup: () => {},
      restore: () => {},
      lock: () => {
        log.push('lock');
        return () => {
          log.push('unlock');
        };
      },
    };
  }

  for (const thrown of ['boom', { code: 7 }, null, 42, undefined]) {
    it(`releases the lock when a migration throws ${JSON.stringify(thrown) ?? 'undefined'}`, async () => {
      const log: string[] = [];
      const reg = new Registry();
      reg.register({
        schema: 'db',
        version: '1.1.0',
        up: () => {
          throw thrown;
        },
      });
      const m = new Migrator('t', '1.1.0', { registry: reg, dataDir: dir, manualRollback: true });
      m.addDriver(lockable(log));
      const err = await m.run().then(
        () => undefined,
        (e: unknown) => e as Error,
      );
      expect(err?.message).toBe(`migrate db: up 1.1.0 failed: ${String(thrown)}`);
      expect(log).toEqual(['lock', 'unlock']);
    });
  }

  it('type guards see not restored, unsupported and verify through the run error', async () => {
    const reg = new Registry();
    reg.register({ schema: 'db', version: '1.1.0', up: () => {}, verify: () => { throw new Error('nope'); } });
    const unsupported: SchemaDriver = {
      name: () => 'db',
      version: () => '1.0.0',
      setVersion: () => {},
      backup: () => {
        throw new BackupUnsupportedError();
      },
      restore: () => {},
    };
    const m = new Migrator('t', '1.1.0', { registry: reg, dataDir: dir });
    m.addDriver(unsupported);
    const err = await m.run().then(
      () => undefined,
      (e: unknown) => e,
    );
    expect((err as Error).message).toBe(
      'migrate db: verify 1.1.0 failed: nope (rollback also failed: not restored: no backup was taken)',
    );
    expect(isNotRestored(err)).toBe(true);
    expect(isBackupUnsupported(err)).toBe(true);
    expect(isVerifyError(err)).toBe(true);
    expect(isCanceled(err)).toBe(false);
  });

  it('an aborted timeout signal reads as a deadline', async () => {
    const reg = new Registry();
    reg.register({ schema: 'db', version: '1.1.0', up: () => {} });
    const m = new Migrator('t', '1.1.0', { registry: reg, dataDir: dir });
    m.addDriver(lockable([]));
    const ctl = new AbortController();
    ctl.abort(new DOMException('slow', 'TimeoutError'));
    const err = await m.run(ctl.signal).then(
      () => undefined,
      (e: unknown) => e as Error,
    );
    expect(err?.message).toBe('migrate db: up 1.1.0 canceled: context deadline exceeded');
  });
});

describe('Migrator wiring', () => {
  it('publishes on a kit bus under a custom prefix and keeps the version file layout', async () => {
    const bus = createMemoryBus();
    const seen: string[] = [];
    await bus.subscribe('app.core.migration.#', (e) => void seen.push(e.topic), { group: 'audit' });
    const reg = new Registry();
    reg.register({ schema: 'cfg', version: '1.1.0', up: () => {} });
    let stored = '1.0.0';
    const m = new Migrator('t', 'v1.1.0', { registry: reg, dataDir: dir, publisher: bus, topicPrefix: 'app.core.migration' });
    m.addDriver({
      name: () => 'cfg',
      version: () => stored,
      setVersion: (v) => {
        stored = v;
      },
      backup: () => {},
      restore: () => {},
    });
    await m.run();
    await bus.close();
    expect(m.version).toBe('1.1.0');
    expect(seen).toEqual([
      'app.core.migration.run_started',
      'app.core.migration.started',
      'app.core.migration.applied',
      'app.core.migration.run_completed',
    ]);
    expect(await readVersionFile(dir, 'cfg')).toBe('1.1.0');
  });

  const one = (): Registry => {
    const reg = new Registry();
    reg.register({ schema: 'cfg', version: '1.1.0', up: () => {} });
    return reg;
  };
  const driver: SchemaDriver = {
    name: () => 'cfg',
    version: () => '1.0.0',
    setVersion: () => {},
    backup: () => {},
    restore: () => {},
  };

  it('warns of each event a publisher rejects, and still completes', async () => {
    const warnings: string[] = [];
    const m = new Migrator('t', '1.1.0', {
      registry: one(),
      dataDir: dir,
      publisher: { publish: () => Promise.reject(new Error('broker away')) },
      warn: (w) => warnings.push(w),
    });
    m.addDriver(driver);
    await m.run();
    expect(warnings).toHaveLength(4);
    expect(warnings[0]).toBe('warning: event kit.core.migration.run_started not published: broker away');
  });

  it('has its events taken before run settles, failed or not', async () => {
    for (const up of [() => {}, () => Promise.reject(new Error('boom'))]) {
      const taken: string[] = [];
      const reg = new Registry();
      reg.register({ schema: 'cfg', version: '1.1.0', up });
      const m = new Migrator('t', '1.1.0', {
        registry: reg,
        dataDir: dir,
        publisher: { publish: (e) => new Promise<void>((r) => setTimeout(r, 30)).then(() => void taken.push(e.topic)) },
      });
      m.addDriver(driver);
      await m.run().catch(() => {});
      expect(taken.at(-1)).toMatch(/run_(completed|failed)$/);
    }
  });

  it('warns of a topic the kit bus refuses', async () => {
    const warnings: string[] = [];
    const m = new Migrator('t', '1.1.0', {
      registry: one(),
      dataDir: dir,
      publisher: createMemoryBus(),
      topics: { applied: 'app.core.migration.apply' },
      warn: (w) => warnings.push(w),
    });
    m.addDriver(driver);
    await m.run();
    expect(warnings).toEqual([expect.stringMatching(/app\.core\.migration\.apply not published: publish refused/)]);
  });

  it.each([
    'my-app.core.migration', 'App.core.migration', 'kit.my_tool.migration', '1kit.tool.migration',
    `${'a'.repeat(120)}.core.migration`,
  ])('refuses the prefix %s, which the bus would refuse to publish', (prefix) => {
    expect(() => new Migrator('t', '1.0.0', { dataDir: dir, topicPrefix: prefix })).toThrow(TypeError);
  });

  it('takes a prefix with _ where the bus does', async () => {
    const warnings: string[] = [];
    const m = new Migrator('t', '1.1.0', {
      registry: one(),
      dataDir: dir,
      publisher: createMemoryBus(),
      topicPrefix: 'my_app.core.db_migration',
      warn: (w) => warnings.push(w),
    });
    m.addDriver(driver);
    await m.run();
    expect(warnings).toEqual([]);
  });

  it('rollbackLatest is refused outside manual mode', async () => {
    const m = new Migrator('t', '1.0.0', { dataDir: dir });
    await expect(m.rollbackLatest()).rejects.toThrow('rollback: only available in manual rollback mode');
  });
});

describe('Migrator failed up', () => {
  /** A recording driver at 1.0.0; `backup` may be unsupported. */
  function recording(backupUnsupported = false) {
    const d: { version: string; restored: boolean; driver: SchemaDriver } = {
      version: '1.0.0',
      restored: false,
      driver: {
        name: () => 'db',
        storesVersion: true,
        version: () => d.version,
        setVersion: (v: string) => {
          d.version = v;
        },
        backup: () => {
          if (backupUnsupported) throw new BackupUnsupportedError();
        },
        restore: () => {
          d.restored = true;
        },
      },
    };
    return d;
  }
  const failing = (downs: string[], upError: unknown = new Error('boom')): Registry => {
    const reg = new Registry();
    reg.register({ schema: 'db', version: '1.1.0', up: () => {}, down: () => void downs.push('1.1.0') });
    reg.register({ schema: 'db', version: '1.2.0', up: () => Promise.reject(upError), down: () => void downs.push('1.2.0') });
    return reg;
  };
  const run = (m: Migrator) =>
    m.run().then(
      () => undefined,
      (e: unknown) => e as Error,
    );

  it('restores the backup and calls no down, neither its own nor an earlier one', async () => {
    const downs: string[] = [];
    const d = recording();
    const methods: string[] = [];
    const m = new Migrator('t', '1.2.0', {
      registry: failing(downs),
      dataDir: dir,
      publisher: { publish: (e) => e.topic.endsWith('.reverted') && methods.push((e.payload as { method: string }).method) },
    });
    m.addDriver(d.driver);
    const err = await run(m);
    expect(err?.message).toContain('up 1.2.0 failed: boom');
    expect(isNotRestored(err)).toBe(false);
    expect(downs).toEqual([]);
    expect(d.restored).toBe(true);
    expect(d.version).toBe('1.0.0');
    expect(methods).toEqual(['restore']);
  });

  it('an up that fails with the abort error is a failed up: restore, no down', async () => {
    const downs: string[] = [];
    const ctl = new AbortController();
    const d = recording();
    const reg = new Registry();
    reg.register({
      schema: 'db',
      version: '1.1.0',
      up: () => {
        ctl.abort();
        throw abortError(ctl.signal);
      },
      down: () => void downs.push('1.1.0'),
    });
    const m = new Migrator('t', '1.1.0', { registry: reg, dataDir: dir });
    m.addDriver(d.driver);
    const err = await m.run(ctl.signal).then(
      () => undefined,
      (e: unknown) => e as Error,
    );
    expect(isCanceled(err)).toBe(true);
    expect(isNotRestored(err)).toBe(false);
    expect(downs).toEqual([]);
    expect(d.restored).toBe(true);
    expect(d.version).toBe('1.0.0');
  });

  it('with no backup it ends not restored at the step before, no down runs', async () => {
    const downs: string[] = [];
    const d = recording(true);
    const methods: string[] = [];
    const m = new Migrator('t', '1.2.0', {
      registry: failing(downs),
      dataDir: dir,
      publisher: { publish: (e) => e.topic.endsWith('.reverted') && methods.push('reverted') },
    });
    m.addDriver(d.driver);
    const err = await run(m);
    expect(isNotRestored(err)).toBe(true);
    expect(err?.message).toContain('up 1.2.0 failed: boom');
    expect(err?.message).toContain('(rollback also failed: not restored: no backup was taken)');
    expect(downs).toEqual([]);
    expect(d.restored).toBe(false);
    expect(d.version).toBe('1.1.0');
    expect(methods).toEqual([]);
  });

  it('a failed final verify still rolls back by down, newest first', async () => {
    const downs: string[] = [];
    const reg = new Registry();
    reg.register({ schema: 'db', version: '1.1.0', up: () => {}, down: () => void downs.push('1.1.0') });
    reg.register({ schema: 'db', version: '1.2.0', up: () => {}, down: () => void downs.push('1.2.0') });
    const d = recording();
    const m = new Migrator('t', '1.2.0', {
      registry: reg,
      dataDir: dir,
      verify: () => {
        throw new Error('bad state');
      },
    });
    m.addDriver(d.driver);
    const err = await run(m);
    expect(err?.message).toContain('final verify 1.2.0 failed: bad state');
    expect(isNotRestored(err)).toBe(false);
    expect(downs).toEqual(['1.2.0', '1.1.0']);
    expect(d.restored).toBe(false);
    expect(d.version).toBe('1.0.0');
  });
});
