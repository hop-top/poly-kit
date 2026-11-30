/**
 * A scheme declaring keyBoundToDefault keeps its ambient key (provider
 * variable, LLM_API_KEY) for its default endpoint; a custom endpoint,
 * loopback included, gets only a key set for it. Go `llm`
 * (boundkey_test.go) is canonical; the llm-v1 key_endpoint vectors pin
 * the shared cases.
 */

import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import {
  KeyEndpointError,
  applyAPIKey,
  createLLM,
  loadConfig,
  register,
  type Provider,
} from "./llm";
import { OPENAI_SCHEMES } from "./llm-openai";
import { declarationOf } from "./llm-endpoint";
import { fakeServer, isolateEnv, type FakeServer } from "../test/llm/conformance-helpers";

const HOSTED = "fake-bound-hosted-key-must-not-leak";
const OWN = "fake-bound-endpoint-key";
const ENV = [
  "LLM_API_KEY", "LLM_BASE_URL", "LLM_PROVIDER", "LLM_FALLBACK",
  "BOUNDKEY_API_KEY", "PLAINKEY_API_KEY", "MY_COMPAT_KEY",
  "OPENAI_API_KEY", "OPENROUTER_API_KEY", "LMSTUDIO_API_KEY",
];

let restoreEnv: () => void;
const servers: FakeServer[] = [];

function stub(): Provider {
  return { close: () => undefined };
}

// Registered once: the openai schemes register on import and must stay.
// boundkey keeps its hosted key (BOUNDKEY_API_KEY, LLM_API_KEY) for its
// default endpoint; plainkey, declared alike but not bound, does not.
register("boundkey", stub, {
  baseURL: "https://api.boundkey.test/v1",
  keyBoundToDefault: true,
});
register("plainkey", stub, { baseURL: "https://api.plainkey.test/v1" });
register("unbound", stub);

beforeEach(() => {
  restoreEnv = isolateEnv(ENV);
});
afterEach(async () => {
  restoreEnv();
  writeYaml("");
  await Promise.all(servers.splice(0).map((s) => s.close()));
});

function writeYaml(yaml: string): void {
  const dir = join(process.env["XDG_CONFIG_HOME"]!, "hop");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "llm.yaml"), yaml);
}

function setup(yaml: string): void {
  writeYaml(yaml);
  process.env["BOUNDKEY_API_KEY"] = HOSTED;
  process.env["PLAINKEY_API_KEY"] = HOSTED;
  process.env["MY_COMPAT_KEY"] = OWN;
  process.env["LLM_API_KEY"] = HOSTED;
}

describe("hosted key only on the default endpoint", () => {
  const cases: { name: string; yaml?: string; envBase?: string; uri: string; want?: string }[] = [
    { name: "no endpoint", uri: "boundkey://m", want: HOSTED },
    { name: "default as base_url", uri: "boundkey://m?base_url=https://api.boundkey.test/v1", want: HOSTED },
    { name: "same origin, other path", uri: "boundkey://m?base_url=https://API.boundkey.test:443/other", want: HOSTED },
    { name: "LLM_BASE_URL same origin", envBase: "https://api.boundkey.test", uri: "boundkey://m", want: HOSTED },
    {
      name: "llm.yaml base_url same origin",
      yaml: "providers:\n  boundkey:\n    base_url: https://api.boundkey.test/v1\n",
      uri: "boundkey://m",
      want: HOSTED,
    },

    { name: "URI base_url loopback", uri: "boundkey://m?base_url=http://127.0.0.1:9/v1" },
    { name: "URI host loopback", uri: "boundkey://localhost:8000/m" },
    { name: "LLM_BASE_URL loopback", envBase: "http://127.0.0.1:9/v1", uri: "boundkey://m" },
    {
      name: "llm.yaml base_url loopback",
      yaml: "providers:\n  boundkey:\n    base_url: http://127.0.0.1:9/v1\n",
      uri: "boundkey://m",
    },
    {
      name: "llm.yaml base_url remote",
      yaml: "providers:\n  boundkey:\n    base_url: https://llm.corp.test/v1\n",
      uri: "boundkey://m",
    },
    { name: "URI base_url remote https", uri: "boundkey://m?base_url=https://llm.corp.test/v1" },
    { name: "unparseable base_url is custom", uri: "boundkey://m?base_url=nonsense" },

    {
      name: "api_key_env on custom endpoint",
      yaml: "providers:\n  boundkey:\n    api_key_env: MY_COMPAT_KEY\n",
      uri: "boundkey://m?base_url=http://127.0.0.1:9/v1",
      want: OWN,
    },
    {
      name: "llm.yaml api_key on custom endpoint",
      yaml: `providers:\n  boundkey:\n    api_key: ${OWN}\n`,
      uri: "boundkey://m?base_url=http://127.0.0.1:9/v1",
      want: OWN,
    },

    { name: "non-bound scheme, loopback base_url", uri: "plainkey://m?base_url=http://127.0.0.1:9/v1", want: HOSTED },
    { name: "non-bound scheme, LLM_BASE_URL", envBase: "http://127.0.0.1:9/v1", uri: "plainkey://m", want: HOSTED },
  ];
  for (const tc of cases) {
    it(tc.name, () => {
      setup(tc.yaml ?? "");
      if (tc.envBase) process.env["LLM_BASE_URL"] = tc.envBase;
      // "nonsense" is no endpoint a key may go to; it never carries one.
      const cfg = loadConfig(tc.uri);
      expect(cfg.provider.apiKey, "no key for a custom endpoint is no error").toBe(tc.want);

      const got = applyAPIKey(tc.uri);
      if (tc.want === undefined) expect(got).toBe(tc.uri);
      else expect(got).toContain(`api_key=${tc.want}`);
      expect(got).not.toContain(`${HOSTED}&`);
    });
  }

  it("a key in the URI outranks everything on a custom endpoint", () => {
    setup("");
    const uri = `boundkey://m?api_key=${OWN}&base_url=http://127.0.0.1:9/v1`;
    expect(applyAPIKey(uri)).toBe(uri);
    expect(loadConfig(uri).provider.apiKey).toBe(OWN);
  });

  it("a key set for a custom endpoint still obeys the endpoint guard", () => {
    setup(`providers:\n  boundkey:\n    api_key: ${OWN}\n`);
    expect(() => loadConfig("boundkey://m?base_url=https://llm.corp.test/v1")).toThrow(
      KeyEndpointError
    );
  });

  it("a scheme with no declaration is never bound", () => {
    setup("");
    expect(loadConfig("unbound://m?base_url=http://127.0.0.1:9/v1").provider.apiKey).toBe(HOSTED);
  });
});

describe("the openai-family schemes are bound to their default endpoints", () => {
  const DEFAULTS: Record<string, string> = {
    openai: "https://api.openai.com/v1",
    openrouter: "https://openrouter.ai/api/v1",
    xai: "https://api.x.ai/v1",
    lmstudio: "http://localhost:1234/v1",
    groq: "https://api.groq.com/openai/v1",
    together: "https://api.together.xyz/v1",
    fireworks: "https://api.fireworks.ai/inference/v1",
    deepseek: "https://api.deepseek.com",
    mistral: "https://api.mistral.ai/v1",
  };

  it("declares each scheme bound, with Go's default endpoint", () => {
    expect([...OPENAI_SCHEMES].sort()).toEqual(Object.keys(DEFAULTS).sort());
    for (const s of OPENAI_SCHEMES) {
      // The module registered them on import; clearRegistry has not run.
      const d = declarationOf(s);
      expect(d?.keyBoundToDefault, s).toBe(true);
      expect(d?.baseURL, s).toBe(DEFAULTS[s]);
    }
  });

  it("OPENAI_API_KEY stays off a self-hosted server and on api.openai.com", () => {
    process.env["OPENAI_API_KEY"] = HOSTED;
    process.env["LLM_API_KEY"] = HOSTED;
    expect(loadConfig("openai://m?base_url=http://127.0.0.1:9/v1").provider.apiKey).toBeUndefined();
    expect(loadConfig("openai://localhost:8000/m").provider.apiKey).toBeUndefined();
    expect(loadConfig("openai://m").provider.apiKey).toBe(HOSTED);
    expect(loadConfig("openai://m?base_url=https://api.openai.com/v1").provider.apiKey).toBe(HOSTED);
    process.env["LLM_BASE_URL"] = "http://127.0.0.1:9/v1";
    expect(loadConfig("openai://m").provider.apiKey).toBeUndefined();
  });

  it("openrouter's own key goes only to openrouter.ai", () => {
    process.env["OPENROUTER_API_KEY"] = HOSTED;
    expect(loadConfig("openrouter://a/b").provider.apiKey).toBe(HOSTED);
    expect(loadConfig("openrouter://a/b?base_url=http://127.0.0.1:9").provider.apiKey).toBeUndefined();
  });

  it("lmstudio takes no key", () => {
    process.env["LMSTUDIO_API_KEY"] = HOSTED;
    process.env["LLM_API_KEY"] = HOSTED;
    expect(loadConfig("lmstudio://m").provider.apiKey).toBeUndefined();
  });
});

describe("on the wire", () => {
  async function recorder(): Promise<FakeServer> {
    const s = await fakeServer((_h, res) => {
      res.setHeader("content-type", "application/json");
      res.end(JSON.stringify({ choices: [{ message: { role: "assistant", content: "ok" }, finish_reason: "stop" }] }));
    });
    servers.push(s);
    return s;
  }

  async function call(uri: string): Promise<void> {
    const c = createLLM(uri);
    try {
      await c.complete({ messages: [{ role: "user", content: "hi" }] });
    } finally {
      c.close();
    }
  }

  it("a self-hosted server gets no Authorization from the hosted key", async () => {
    const srv = await recorder();
    process.env["OPENAI_API_KEY"] = HOSTED;
    process.env["LLM_API_KEY"] = HOSTED;
    await call(`openai://m?base_url=${srv.url}/v1`);
    expect(srv.hits).toHaveLength(1);
    expect(srv.hits[0]!.headers["authorization"]).toBeUndefined();
  });

  it("LLM_BASE_URL does not redirect the hosted key either", async () => {
    const srv = await recorder();
    process.env["OPENAI_API_KEY"] = HOSTED;
    process.env["LLM_BASE_URL"] = `${srv.url}/v1`;
    await call("openai://m");
    expect(srv.hits).toHaveLength(1);
    expect(srv.hits[0]!.headers["authorization"]).toBeUndefined();
  });

  it("the URI's own key reaches it", async () => {
    const srv = await recorder();
    process.env["OPENAI_API_KEY"] = HOSTED;
    await call(`openai://m?api_key=${OWN}&base_url=${srv.url}/v1`);
    expect(srv.hits[0]!.headers["authorization"]).toBe(`Bearer ${OWN}`);
  });

  it("llm.yaml api_key_env reaches it", async () => {
    const srv = await recorder();
    process.env["OPENAI_API_KEY"] = HOSTED;
    process.env["MY_COMPAT_KEY"] = OWN;
    writeYaml("providers:\n  openai:\n    api_key_env: MY_COMPAT_KEY\n");
    await call(`openai://m?base_url=${srv.url}/v1`);
    expect(srv.hits[0]!.headers["authorization"]).toBe(`Bearer ${OWN}`);
  });

  it("llm.yaml api_key reaches it", async () => {
    const srv = await recorder();
    process.env["OPENAI_API_KEY"] = HOSTED;
    writeYaml(`providers:\n  openai:\n    api_key: ${OWN}\n`);
    await call(`openai://m?base_url=${srv.url}/v1`);
    expect(srv.hits[0]!.headers["authorization"]).toBe(`Bearer ${OWN}`);
  });
});
