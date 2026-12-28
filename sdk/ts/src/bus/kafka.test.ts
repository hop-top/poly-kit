/** The Kafka carrier's behaviour that needs no broker. */
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { inspect } from "node:util";
import { describe, expect, it, vi } from "vitest";

import { BusClosedError, PublishError, type Report } from "./bus";
import { sleep, until, wrongTypes } from "./contract.testkit";
import { createEvent, type Event } from "./event";
import { publishKind } from "./delivery";
import { createKafkaBus, kafkaConfigFromEnv } from "./kafka";

// These wait on real pauses.
vi.setConfig({ testTimeout: 30_000 });

describe("publish error kind", () => {
  const kind = (error: object) => publishKind(error);

  it.each([
    "MESSAGE_TOO_LARGE",
    "RECORD_LIST_TOO_LARGE",
    "INVALID_RECORD",
    "POLICY_VIOLATION",
    "INVALID_TOPIC_EXCEPTION",
  ])("%s is refused: the event itself will not do", (type) => {
    expect(kind({ name: "KafkaJSProtocolError", type })).toBe("refused");
  });

  it.each([
    { name: "KafkaJSNonRetriableError", cause: { code: "ECONNREFUSED" } },
    { name: "KafkaJSNumberOfRetriesExceeded", cause: { type: "LEADER_NOT_AVAILABLE" } },
    { name: "KafkaJSConnectionError", code: "ENOTFOUND" },
    { name: "KafkaJSRequestTimeoutError" },
    { name: "KafkaJSProtocolError", type: "NOT_ENOUGH_REPLICAS" },
  ])("%o is unreachable", (error) => {
    expect(kind(error)).toBe("unreachable");
  });

  it.each([
    "INVALID_TIMESTAMP",
    "CORRUPT_MESSAGE",
    "UNKNOWN_TOPIC_OR_PARTITION",
    "TOPIC_AUTHORIZATION_FAILED",
    "SOMETHING_NEW",
  ])("%s is unknown, so not final", (type) => {
    expect(kind({ name: "KafkaJSProtocolError", type })).toBe("unknown");
  });
});

describe("kafkaConfigFromEnv", () => {
  const read = (env: Record<string, string>) => kafkaConfigFromEnv({ KAFKA_BROKERS: "a:9092, b:9092", ...env });

  it("reads brokers, TLS and SASL", () => {
    expect(read({})).toEqual({ brokers: ["a:9092", "b:9092"], ssl: false });
    expect(
      read({
        KAFKA_TLS: "true",
        KAFKA_SASL_MECHANISM: "scram-sha-512",
        KAFKA_SASL_USERNAME: "u",
        KAFKA_SASL_PASSWORD: "p ",
      }),
    ).toEqual({
      brokers: ["a:9092", "b:9092"],
      ssl: { rejectUnauthorized: true },
      sasl: { mechanism: "scram-sha-512", username: "u", password: "p " },
    });
  });

  it.each([
    [{ KAFKA_BROKERS: "" }, /KAFKA_BROKERS/],
    [{ KAFKA_TLS: "s3cret" }, /KAFKA_TLS/],
    [{ KAFKA_SASL_PASSWORD: "s3cret" }, /KAFKA_SASL_MECHANISM/],
    [{ KAFKA_SASL_MECHANISM: "s3cret" }, /KAFKA_SASL_MECHANISM/],
    [{ KAFKA_SASL_MECHANISM: "PLAIN", KAFKA_SASL_PASSWORD: "s3cret" }, /KAFKA_SASL_USERNAME/],
    [{ KAFKA_SASL_MECHANISM: "PLAIN", KAFKA_SASL_USERNAME: "u" }, /KAFKA_SASL_PASSWORD/],
    [{ KAFKA_TLS_CA_FILE: "/nowhere" }, /KAFKA_TLS/],
    [{ KAFKA_TLS: "true", KAFKA_TLS_CA_FILE: "/nowhere/s3cret" }, /KAFKA_TLS_CA_FILE/],
  ])("refuses %o, naming the variable and no value", (env, message) => {
    let error = "";
    try {
      read(env as Record<string, string>);
    } catch (e) {
      error = (e as Error).message;
    }
    expect(error).toMatch(message);
    expect(error).not.toContain("s3cret");
  });

  it("refuses a CA file that holds no certificate", () => {
    const file = join(mkdtempSync(join(tmpdir(), "kit-bus-")), "ca.pem");
    writeFileSync(file, "not a certificate");
    expect(() => read({ KAFKA_TLS: "true", KAFKA_TLS_CA_FILE: file })).toThrow(/no PEM certificate/);
  });
});

describe("kafka bus options", () => {
  it("refuses a closeTimeoutMs no timer can hold", () => {
    expect(() => createKafkaBus({ brokers: ["127.0.0.1:1"], closeTimeoutMs: 2 ** 31 })).toThrow(/at most/);
  });
});

describe("kafka bus with no broker there", () => {
  const connection = { brokers: ["127.0.0.1:1"], retry: { retries: 1, initialRetryTime: 50, maxRetryTime: 100 } };
  const event = () => createEvent("kit.test.record.created", "kit.test", { n: 1 }, { subject: "secret-subject" });

  it("rejects each publish anew, with no address or payload in the error", async () => {
    const bus = createKafkaBus({ ...connection, onReport: () => {} });
    for (let i = 0; i < 2; i++) {
      const started = Date.now();
      const error = await bus.publish(event()).then(
        () => undefined,
        (e: Error) => e,
      );
      expect(error?.message).toMatch(/publish to kit\.test failed/);
      // A connect that is tried again takes the retry's pause; a kept one, none.
      expect(Date.now() - started).toBeGreaterThanOrEqual(30);
      expect(String(error?.stack) + JSON.stringify(error)).not.toMatch(/secret|127\.0\.0\.1:1/);
    }
    await bus.close();
  });

  it("refuses an attribute of the wrong type before asking any broker", async () => {
    const bus = createKafkaBus({ ...connection, onReport: () => {} });
    for (const wrong of wrongTypes) {
      const error = await bus.publish({ ...event(), ...wrong } as Event).catch((e: unknown) => e);
      expect((error as PublishError).kind, inspect(wrong)).toBe("refused");
    }
    await bus.close();
  });

  it("accepts a subscription, keeps trying, reports, and closes promptly", async () => {
    const reports: Report[] = [];
    const bus = createKafkaBus({ ...connection, onReport: (r) => reports.push(r) });
    await bus.subscribe("kit.test.#", () => {}, { group: "g", retry: { initialMs: 50, maxMs: 100 } });
    await until(() => reports.filter((r) => r.kind === "carrier_error").length >= 3);
    expect(JSON.stringify(reports)).not.toContain("127.0.0.1");
    const started = Date.now();
    await bus.close();
    expect(Date.now() - started).toBeLessThan(5000);
    const after = reports.length;
    await sleep(500);
    expect(reports.length).toBe(after);
  });

  it("says the broker was unreachable, with the cause and nothing of the event", async () => {
    const bus = createKafkaBus({ ...connection, onReport: () => {} });
    const error = (await bus.publish(event()).catch((e: unknown) => e)) as PublishError;
    expect(error).toBeInstanceOf(PublishError);
    expect(error.kind).toBe("unreachable");
    expect(error.cause).toEqual({ name: expect.stringMatching(/^KafkaJS/), code: "ECONNREFUSED" });
    await bus.close();
  });

  it("rejects ready when closed before it could join", async () => {
    const bus = createKafkaBus({ ...connection, onReport: () => {} });
    const sub = await bus.subscribe("kit.test.#", () => {}, { group: "g" });
    expect(sub.state).toBe("starting");
    const ready = sub.ready.then(
      () => "resolved",
      (e: unknown) => e,
    );
    await bus.close();
    expect(await ready).toBeInstanceOf(BusClosedError);
    expect(sub.state).toBe("closed");
  });

  it("logs nothing of kafkajs, whatever KAFKAJS_LOG_LEVEL says", async () => {
    vi.stubEnv("KAFKAJS_LOG_LEVEL", "debug");
    const spies = (["log", "info", "warn", "error", "debug"] as const).map((m) =>
      vi.spyOn(console, m).mockImplementation(() => {}),
    );
    const bus = createKafkaBus({ ...connection, onReport: () => {} });
    await bus.publish(event()).catch(() => {});
    await bus.close();
    expect(spies.flatMap((s) => s.mock.calls)).toEqual([]);
    spies.forEach((s) => s.mockRestore());
    vi.unstubAllEnvs();
  });
});
