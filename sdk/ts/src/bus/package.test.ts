import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const read = (path: string): string => readFileSync(new URL(path, import.meta.url), "utf8");

/** Modules an entry point loads at run time, following relative imports. */
function loaded(entry: string, seen = new Set<string>(), external = new Set<string>()): Set<string> {
  if (seen.has(entry)) return external;
  seen.add(entry);
  const source = read(entry.endsWith("kafka") ? `${entry}/index.ts` : `${entry}.ts`);
  for (const m of source.matchAll(/^(?:import|export)\s+(?!type\b)(?:[^;]*?\bfrom\s+)?"([^"]+)"/gms)) {
    const spec = m[1]!.replace(/\.js$/, "");
    if (spec.startsWith(".")) {
      const base = entry.endsWith("kafka") ? `${entry}/` : entry.slice(0, entry.lastIndexOf("/") + 1);
      loaded(new URL(spec, new URL(base, "file:///")).pathname.slice(1), seen, external);
    } else external.add(spec);
  }
  return external;
}

describe("the bus entry points", () => {
  const pkg = JSON.parse(read("../../package.json"));

  it("have kafkajs as an optional peer, never a dependency", () => {
    expect(pkg.dependencies.kafkajs).toBeUndefined();
    expect(pkg.peerDependencies.kafkajs).toBe("^2.2.4");
    expect(pkg.peerDependenciesMeta.kafkajs.optional).toBe(true);
  });

  it("load nothing but Node, and kafkajs from the Kafka entry only", () => {
    expect([...loaded("index")].filter((m) => !m.startsWith("node:"))).toEqual([]);
    expect([...loaded("kafka")].filter((m) => !m.startsWith("node:"))).toEqual(["kafkajs"]);
  });
});
