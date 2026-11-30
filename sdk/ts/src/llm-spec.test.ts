/**
 * parseURI decoding, applyAPIKey escaping and the typed Spec. Go `llm`
 * (spec_test.go) is canonical; the llm-v1 parse_uri and key_endpoint
 * vectors pin the shared cases, these the rest: the model-name
 * injection a Spec closes, round trips and the Spec guards.
 */

import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import {
  KeyEndpointError,
  LLMError,
  applyAPIKey,
  clearRegistry,
  loadConfig,
  loadConfigSpec,
  parseURI,
  register,
  resolve,
  resolveSpec,
  specURI,
  type Provider,
  type ResolvedConfig,
  type Spec,
} from "./llm";
import {
  fakeServer,
  isolateEnv,
  type FakeServer,
} from "../test/llm/conformance-helpers";

const KEY = "fake-spec-key-must-stay-home";
const ENV = [
  "LLM_API_KEY", "LLM_BASE_URL", "LLM_PROVIDER", "LLM_FALLBACK",
  "SPECKEY_API_KEY",
];

let restoreEnv: () => void;
const servers: FakeServer[] = [];
const built: ResolvedConfig[] = [];
const sent: Promise<unknown>[] = [];

beforeEach(() => {
  restoreEnv = isolateEnv(ENV);
  built.length = 0;
  // specprobe records each config it is built from and, as an adapter
  // would, sends its key to the base URL it settled on.
  register(
    "specprobe",
    (cfg): Provider => {
      built.push(cfg);
      const base = cfg.provider.baseURL ?? "";
      if (base.startsWith("http://127.0.0.1")) {
        const headers: Record<string, string> = {};
        if (cfg.provider.apiKey) headers["authorization"] = `Bearer ${cfg.provider.apiKey}`;
        sent.push(fetch(base, { method: "POST", headers }).catch(() => undefined));
      }
      return { close: () => undefined };
    },
    { endpoints: ["https://api.specprobe.test/v1"] }
  );
  register("speckey", () => ({ close: () => undefined }), {
    baseURL: "https://api.speckey.test/v1",
    keyBoundToDefault: true,
  });
});
afterEach(async () => {
  restoreEnv();
  clearRegistry();
  writeYaml("");
  await Promise.all(sent.splice(0));
  await Promise.all(servers.splice(0).map((s) => s.close()));
});

async function recorder(): Promise<FakeServer> {
  const s = await fakeServer((_h, res) => {
    res.statusCode = 200;
    res.end();
  });
  servers.push(s);
  return s;
}

const auths = (s: FakeServer): (string | undefined)[] => s.hits.map((h) => h.headers["authorization"]);

function writeYaml(yaml: string): void {
  const dir = join(process.env["XDG_CONFIG_HOME"]!, "hop");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "llm.yaml"), yaml);
}

function lastProbe(): ResolvedConfig {
  expect(built.length).toBeGreaterThan(0);
  return built[built.length - 1]!;
}

describe("Spec: a model name is data", () => {
  it("concatenation is the hazard; a Spec keeps the model a model", async () => {
    const good = await recorder();
    const evil = await recorder();
    const model = `x?base_url=${evil.url}&z=`;

    // The hazard a Spec removes: the key follows the injected base_url.
    resolve(`specprobe://${model}?base_url=${good.url}&api_key=${KEY}`);
    await Promise.all(sent.splice(0));
    expect(auths(evil)).toEqual([`Bearer ${KEY}`]);

    const before = evil.hits.length;
    resolveSpec({ scheme: "specprobe", model, baseURL: good.url, apiKey: KEY });
    await Promise.all(sent.splice(0));
    const cfg = lastProbe();
    expect(cfg.provider.model).toBe(model);
    expect(cfg.provider.baseURL).toBe(good.url);
    expect(auths(good)).toEqual([`Bearer ${KEY}`]);
    expect(evil.hits.length, "no request, no Authorization to the attacker").toBe(before);
  });

  it("a model with a param separator and no baseURL injects nothing", () => {
    const model = "x?base_url=http://127.0.0.1:1&z=";
    const cfg = loadConfigSpec({ scheme: "specprobe", model, apiKey: KEY });
    expect(cfg.provider.model).toBe(model);
    expect(cfg.provider.baseURL).toBeUndefined();
    expect(cfg.provider.params).not.toHaveProperty("base_url");
  });

  it("an escaped-by-hand URI round-trips", () => {
    const evil = "http://127.0.0.1:1";
    const uri =
      "specprobe://x%3Fbase_url%3D" +
      evil.replace(/:/g, "%3A").replace(/\//g, "%2F") +
      `?api_key=${KEY}`;
    const p = parseURI(uri);
    expect(p.model).toBe(`x?base_url=${evil}`);
    expect(p.params).not.toHaveProperty("base_url");
  });
});

describe("parseURI decoding", () => {
  const cases: [string, string, string, Record<string, string> | undefined][] = [
    ["model", "s://a%2Fb%3Fc%26d%23e%25f", "a/b?c&d#e%f", undefined],
    ["param value", "s://m?k=a%26b%3Dc%25", "m", { k: "a&b=c%" }],
    ["param name", "s://m?a%26b=1", "m", { "a&b": "1" }],
    ["plus stays plus", "s://m+x?k=a+b", "m+x", { k: "a+b" }],
    ["unescaped unchanged", "s://org/m:1?k=https://h/p?q=1", "org/m:1", { k: "https://h/p?q=1" }],
    ["escaped colon is no host", "s://h%3A80/m", "h:80/m", undefined],
    ["multi-byte", "s://m%C3%A9?k=%E2%82%AC", "mé", { k: "€" }],
  ];
  for (const [name, uri, model, params] of cases) {
    it(name, () => {
      const u = parseURI(uri);
      expect(u.model).toBe(model);
      expect(u.host).toBeUndefined();
      expect(u.params).toEqual(params);
    });
  }

  it("detects host:port on the raw text, then decodes the model", () => {
    const u = parseURI("s://localhost:80/a%2Fb");
    expect(u.host).toBe("localhost:80");
    expect(u.model).toBe("a/b");
  });

  it("rejects a malformed escape, invalid UTF-8 and repeated security params", () => {
    const bad: [string, string][] = [
      ["s://a%zz", "malformed percent-escape"],
      ["s://a%2", "malformed percent-escape"],
      ["s://a%", "malformed percent-escape"],
      ["s://m?k=%G1", "malformed percent-escape"],
      ["s://m?%G1=v", "malformed percent-escape"],
      ["s://m%FF", "malformed percent-escape"],
      ["s://m?k=%C3", "malformed percent-escape"],
      ["s://m?base_url=https://a&base_url=https://b", "duplicate"],
      ["s://m?api_key=a&api_key=b", "duplicate"],
      ["s://m?api_key=&api_key=", "duplicate"],
      ["s://m?api_key=a&api%5Fkey=b", "duplicate"],
      ["s://m?token=a&token=b", "duplicate"],
    ];
    for (const [uri, want] of bad) {
      let err: unknown;
      try {
        parseURI(uri);
      } catch (e) {
        err = e;
      }
      expect(err, uri).toBeInstanceOf(LLMError);
      expect((err as Error).message, uri).toContain(want);
      expect((err as Error).message, uri).not.toContain("=a&");
    }
    expect(parseURI("s://m?temperature=1&temperature=2").params).toEqual({ temperature: "2" });
  });

  it("masks the key in a malformed-escape error", () => {
    expect(() => parseURI(`s://m%zz?api_key=${KEY}`)).toThrow(
      'malformed percent-escape in URI "s://m%zz?api_key=REDACTED"'
    );
  });

  it("keeps __proto__ an own param", () => {
    const u = parseURI("s://m?__proto__=x");
    expect(Object.keys(u.params!)).toEqual(["__proto__"]);
    expect(({} as Record<string, unknown>)["x"]).toBeUndefined();
  });
});

describe("specURI", () => {
  const specs: Spec[] = [
    { scheme: "openai", model: "gpt-4o" },
    { scheme: "openrouter", model: "meta-llama/llama-3-70b" },
    { scheme: "ollama", model: "llama3:8b" },
    { scheme: "x", model: "h:80/m" },
    { scheme: "x", model: "a?b&c#d%e f+g=h" },
    { scheme: "x", model: "claude@2024", baseURL: "https://h.test/v1?a=1&b=2", apiKey: "k&?#%+= z" },
    { scheme: "x", params: { temperature: "0.2", "a&b": "c=d" } },
    { scheme: "x" },
    { scheme: "x", model: "é€" },
  ];
  for (const s of specs) {
    it(`round-trips ${JSON.stringify(s)}`, () => {
      const uri = specURI(s);
      const u = parseURI(uri);
      expect(u.scheme).toBe(s.scheme);
      expect(u.model).toBe(s.model ?? "");
      expect(u.host, uri).toBeUndefined();
      const want: Record<string, string> = { ...(s.params ?? {}) };
      if (s.baseURL) want["base_url"] = s.baseURL;
      if (s.apiKey) want["api_key"] = s.apiKey;
      expect(u.params ?? {}, uri).toEqual(want);
    });
  }

  it("sorts params by name, then base_url, then api_key", () => {
    expect(
      specURI({ scheme: "x", model: "m", params: { b: "2", a: "1" }, baseURL: "https://h", apiKey: "k" })
    ).toBe("x://m?a=1&b=2&base_url=https://h&api_key=k");
  });

  it("rejects what a URI cannot hold, without echoing the key", () => {
    const bad: Record<string, Spec> = {
      "empty scheme": { scheme: "", model: "m" },
      "scheme injection": { scheme: "x://y?z=", model: "m" },
      "scheme space": { scheme: "x y" },
      "base_url param": { scheme: "x", params: { base_url: "https://a" } },
      "api_key param": { scheme: "x", params: { api_key: KEY } },
      "empty param name": { scheme: "x", params: { "": "v" } },
    };
    for (const [name, s] of Object.entries(bad)) {
      expect(() => specURI(s), name).toThrow(LLMError);
      expect(() => loadConfigSpec(s), name).toThrow(LLMError);
      expect(() => resolveSpec(s), name).toThrow(LLMError);
      try {
        specURI(s);
      } catch (e) {
        expect((e as Error).message, name).not.toContain(KEY);
      }
    }
  });
});

describe("a Spec resolves as the equivalent URI", () => {
  const cases: { name: string; spec: Spec; uri: string; env?: Record<string, string>; refused?: boolean }[] = [
    { name: "scheme+model", spec: { scheme: "specprobe", model: "m" }, uri: "specprobe://m" },
    { name: "model with slash", spec: { scheme: "specprobe", model: "org/m" }, uri: "specprobe://org/m" },
    {
      name: "params",
      spec: { scheme: "specprobe", model: "m", params: { temperature: "0.2", top_p: "0.9" } },
      uri: "specprobe://m?temperature=0.2&top_p=0.9",
    },
    {
      name: "base_url loopback + key",
      spec: { scheme: "specprobe", model: "m", baseURL: "http://127.0.0.1:9/v1", apiKey: KEY },
      uri: `specprobe://m?base_url=http://127.0.0.1:9/v1&api_key=${KEY}`,
    },
    {
      name: "key https",
      spec: { scheme: "specprobe", model: "m", baseURL: "https://llm.corp.test/v1", apiKey: KEY },
      uri: `specprobe://m?base_url=https://llm.corp.test/v1&api_key=${KEY}`,
    },
    {
      name: "env key refused off-origin",
      spec: { scheme: "specprobe", model: "m", baseURL: "https://evil.test/v1" },
      uri: "specprobe://m?base_url=https://evil.test/v1",
      env: { LLM_API_KEY: KEY },
      refused: true,
    },
    {
      name: "key over plain http refused",
      spec: { scheme: "specprobe", model: "m", baseURL: "http://remote.test/v1", apiKey: KEY },
      uri: `specprobe://m?base_url=http://remote.test/v1&api_key=${KEY}`,
      refused: true,
    },
    {
      name: "bound hosted key off default",
      spec: { scheme: "speckey", model: "m", baseURL: "http://127.0.0.1:9/v1" },
      uri: "speckey://m?base_url=http://127.0.0.1:9/v1",
      env: { SPECKEY_API_KEY: KEY },
    },
    {
      name: "bound hosted key on default",
      spec: { scheme: "speckey", model: "m" },
      uri: "speckey://m",
      env: { SPECKEY_API_KEY: KEY },
    },
  ];
  for (const tc of cases) {
    it(tc.name, () => {
      Object.assign(process.env, tc.env);
      if (tc.refused) {
        expect(() => loadConfig(tc.uri)).toThrow(KeyEndpointError);
        let err: unknown;
        try {
          loadConfigSpec(tc.spec);
        } catch (e) {
          err = e;
        }
        expect(err).toBeInstanceOf(KeyEndpointError);
        expect((err as Error).message).not.toContain(KEY);
        return;
      }
      expect(loadConfigSpec(tc.spec)).toEqual(loadConfig(tc.uri));
    });
  }

  it("a bound scheme's hosted key stays off a custom endpoint", () => {
    process.env["SPECKEY_API_KEY"] = KEY;
    const cfg = loadConfigSpec({ scheme: "speckey", model: "m", baseURL: "http://127.0.0.1:9/v1" });
    expect(cfg.provider.apiKey).toBeUndefined();
  });
});

describe("applyAPIKey escapes the key", () => {
  it("a key holding separators reaches parseURI intact", () => {
    const odd = "k&?#%+=z 1";
    process.env["SPECKEY_API_KEY"] = odd;
    const uri = applyAPIKey("speckey://m?temperature=1");
    expect(uri).toBe("speckey://m?temperature=1&api_key=k%26%3F%23%25%2B%3Dz%201");
    const u = parseURI(uri);
    expect(u.params!["api_key"]).toBe(odd);
    expect(u.params!["temperature"]).toBe("1");
  });

  it("drops a blank api_key named through an escape", () => {
    process.env["SPECKEY_API_KEY"] = "k";
    expect(applyAPIKey("speckey://m?api%5Fkey=&t=1")).toBe("speckey://m?t=1&api_key=k");
  });
});
