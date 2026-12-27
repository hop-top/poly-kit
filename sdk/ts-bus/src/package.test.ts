import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const read = (path: string): string => readFileSync(new URL(path, import.meta.url), "utf8");

/** Modules an entry point loads at run time, following relative imports. */
function loaded(entry: string, seen = new Set<string>()): Set<string> {
  if (seen.has(entry)) return seen;
  seen.add(entry);
  for (const m of read(`./${entry}.ts`).matchAll(/^(?:import|export)\s+(?!type\b)[^;]*?from\s+"([^"]+)"/gms)) {
    const spec = m[1]!;
    if (spec.startsWith("./")) loaded(spec.slice(2), seen);
    else seen.add(spec);
  }
  return seen;
}

describe("package", () => {
  const pkg = JSON.parse(read("../package.json"));

  it("has no runtime dependency and only the optional kafkajs peer", () => {
    expect(pkg.dependencies).toBeUndefined();
    expect(Object.keys(pkg.peerDependencies)).toEqual(["kafkajs"]);
    expect(pkg.peerDependenciesMeta.kafkajs.optional).toBe(true);
  });

  it("loads kafkajs from the Kafka entry point only", () => {
    expect(loaded("kafka")).toContain("kafkajs");
    expect([...loaded("index")].filter((m) => !/^(node:|[a-z]+$)/.test(m) || m === "kafkajs")).toEqual([]);
  });
});
