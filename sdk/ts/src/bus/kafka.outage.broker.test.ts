/**
 * Stopped brokers and logins, against the brokers of test/bus/brokers.sh;
 * each block is skipped without its variables. Run without file parallelism:
 * these stop brokers other tests use.
 *
 *   KIT_BUS_KAFKA_STOP/START  shell commands stopping and starting the first
 *                             broker; adds the outage tests
 *   KIT_BUS_KAFKA_STOP2/START2
 *                             the same for a second broker of the cluster;
 *                             adds the leaderless tests
 *   KIT_BUS_KAFKA_TLS_BROKERS, KIT_BUS_KAFKA_CA_FILE,
 *   KIT_BUS_KAFKA_USERNAME, KIT_BUS_KAFKA_PASSWORD
 *                             a SASL over TLS listener; adds the login tests
 */
import { execSync } from "node:child_process";
import { afterEach, describe, expect, it } from "vitest";

import type { Bus, PublishError } from "./bus";
import { sleep, until } from "./contract.testkit";
import type { Event } from "./event";
import { kafkaConfigFromEnv } from "./kafka";
import { brokers, closeAll, E, event, open, prefix, reports, untilUp, value } from "./kafka.testkit";

describe.skipIf(brokers.length === 0)("[broker] kafka carrier", { timeout: 120_000 }, () => {
  describe.skipIf(!E.KIT_BUS_KAFKA_STOP2 || !E.KIT_BUS_KAFKA_START2)("a leaderless topic", () => {
    const start = () => execSync(E.KIT_BUS_KAFKA_START2!, { stdio: "ignore" });
    afterEach(async () => {
      start();
      await untilUp(2);
      await closeAll();
    }, 300_000);

    it("does not stop publishing to or consuming from the healthy ones", async () => {
      const [a, b, c] = [await prefix(), await prefix(3, { on: 2 }), await prefix()];
      const bus = open();
      const got: string[] = [];
      for (const p of [a, b]) {
        const sub = await bus.subscribe(`${p}.#`, (e) => void got.push(`${p} ${value(e)}`), {
          group: `${p}.g`,
          retry: { initialMs: 200, maxMs: 1000 },
        });
        await sub.ready;
      }
      await bus.publish(event(a, 1));
      await bus.publish(event(b, 1));
      await until(() => got.length === 2);
      execSync(E.KIT_BUS_KAFKA_STOP2!, { stdio: "ignore" });
      // Until the cluster has noticed.
      await sleep(20_000);
      // The healthy ones first: a first use refreshes what a producer knows.
      await bus.publish(event(c, 1));
      await bus.publish(event(a, 2));
      const error = (await bus.publish(event(b, 2)).catch((x: unknown) => x)) as PublishError;
      expect(error?.kind).toBe("unreachable");
      await until(() => got.includes(`${a} 2`), 60_000);

      start();
      const end = Date.now() + 90_000;
      for (;;) {
        try {
          await bus.publish(event(b, 3));
          break;
        } catch (e) {
          if (Date.now() > end) throw e;
          await sleep(500);
        }
      }
      await until(() => got.includes(`${b} 3`), 90_000);
    }, 600_000);
  });

  describe.skipIf(!E.KIT_BUS_KAFKA_STOP || !E.KIT_BUS_KAFKA_START)("broker away", () => {
    const stop = () => execSync(E.KIT_BUS_KAFKA_STOP!, { stdio: "ignore" });
    const start = () => execSync(E.KIT_BUS_KAFKA_START!, { stdio: "ignore" });
    const publishEventually = async (bus: Bus, e: Event) => {
      const end = Date.now() + 90_000;
      for (;;) {
        try {
          return await bus.publish(e);
        } catch (error) {
          if (Date.now() > end) throw error;
          await sleep(500);
        }
      }
    };
    afterEach(async () => {
      start();
      if (E.KIT_BUS_KAFKA_START2) execSync(E.KIT_BUS_KAFKA_START2, { stdio: "ignore" });
      await untilUp();
      if (E.KIT_BUS_KAFKA_START2) await untilUp(2);
      await closeAll();
    }, 300_000);

    it("at start and again later is survived by the same bus", async () => {
      const p = await prefix(3);
      stop();
      const bus = open();
      const got: number[] = [];
      await bus.subscribe(`${p}.#`, (e) => void got.push(value(e)), {
        group: `${p}.g`,
        retry: { initialMs: 200, maxMs: 1000 },
      });
      await expect(bus.publish(event(p, 1))).rejects.toThrow(/publish to/);
      await expect(bus.publish(event(p, 1))).rejects.toThrow(/publish to/);
      start();
      await publishEventually(bus, event(p, 2));
      await until(() => got.includes(2), 90_000);

      stop();
      await expect(bus.publish(event(p, 3))).rejects.toThrow(/publish to/);
      await sleep(20_000);
      start();
      await publishEventually(bus, event(p, 4));
      await until(() => got.includes(4), 90_000);
      expect(got).not.toContain(1);
      expect(got).not.toContain(3);
      expect(reports.some((r) => r.kind === "carrier_error")).toBe(true);
    }, 900_000);

    it("does not keep a hanging handler from being reported at close", async () => {
      const p = await prefix(1);
      const bus = open({ closeTimeoutMs: 1000 });
      let calls = 0;
      await bus.subscribe(
        `${p}.#`,
        () => {
          calls++;
          return new Promise<void>(() => {});
        },
        { group: `${p}.g`, slowAfterMs: 300 },
      );
      await bus.publish(event(p, 1));
      await until(() => calls === 1 && reports.some((r) => r.kind === "handler_slow"));
      // Both brokers: the group's coordinator may be on either, and a consumer
      // whose only partition is paused hears of no other loss.
      stop();
      if (E.KIT_BUS_KAFKA_STOP2) execSync(E.KIT_BUS_KAFKA_STOP2, { stdio: "ignore" });
      try {
        // The consumer has died and is between two lives.
        await until(() => reports.some((r) => r.kind === "carrier_error"), 200_000);
        await bus.close();
        expect(reports.filter((r) => r.kind === "abandoned")).toHaveLength(1);
      } finally {
        start();
      }
    }, 600_000);

    it("does not stop a close", async () => {
      const p = await prefix(1);
      const bus = open();
      const sub = await bus.subscribe(`${p}.#`, () => {}, { group: `${p}.g` });
      await sub.ready;
      await bus.publish(event(p, 1));
      stop();
      await sleep(3000);
      const started = Date.now();
      await bus.close();
      console.log(`close with the broker away: ${Date.now() - started} ms`);
      expect(Date.now() - started).toBeLessThan(60_000);
    }, 600_000);
  });

  describe.skipIf(!E.KIT_BUS_KAFKA_TLS_BROKERS)("SASL over TLS", () => {
    const connection = (mechanism: string, password = E.KIT_BUS_KAFKA_PASSWORD!) =>
      kafkaConfigFromEnv({
        KAFKA_BROKERS: E.KIT_BUS_KAFKA_TLS_BROKERS,
        KAFKA_TLS: "true",
        KAFKA_TLS_CA_FILE: E.KIT_BUS_KAFKA_CA_FILE,
        KAFKA_SASL_MECHANISM: mechanism,
        KAFKA_SASL_USERNAME: E.KIT_BUS_KAFKA_USERNAME,
        KAFKA_SASL_PASSWORD: password,
      });
    afterEach(closeAll);

    it.each(["SCRAM-SHA-512", "SCRAM-SHA-256", "PLAIN"])("publishes and receives with %s", async (mechanism) => {
      const p = await prefix(1);
      const bus = open(connection(mechanism));
      const got: Event[] = [];
      await bus.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g` });
      await bus.publish(event(p, 1));
      await until(() => got.length === 1);
    });

    it("refuses a wrong password and an unknown authority, saying neither", async () => {
      const p = await prefix(1);
      const { ssl: _ssl, ...rest } = connection("PLAIN");
      for (const options of [connection("PLAIN", "wrong-secret"), { ...rest, ssl: true }]) {
        const error = await open(options)
          .publish(event(p, 1))
          .then(
            () => undefined,
            (e: Error) => e,
          );
        expect(error?.message).toMatch(/publish to .* failed/);
        expect(String(error?.stack)).not.toMatch(/wrong-secret/);
      }
    });
  });
});
