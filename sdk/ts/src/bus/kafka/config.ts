/** How to reach the brokers, given or read from the environment. */
import { X509Certificate } from "node:crypto";
import { readFileSync } from "node:fs";
import type { ConnectionOptions } from "node:tls";
import type { SASLOptions } from "kafkajs";

import { errorSummary } from "../delivery";

export interface KafkaConnection {
  brokers: string[];
  ssl?: boolean | ConnectionOptions;
  sasl?: SASLOptions;
}

const MECHANISMS = { "PLAIN": "plain", "SCRAM-SHA-256": "scram-sha-256", "SCRAM-SHA-512": "scram-sha-512" } as const;

/**
 * Reads KAFKA_BROKERS, KAFKA_TLS, KAFKA_TLS_CA_FILE, KAFKA_SASL_MECHANISM,
 * KAFKA_SASL_USERNAME and KAFKA_SASL_PASSWORD. Errors name the variable and
 * never its value.
 */
export function kafkaConfigFromEnv(env: Record<string, string | undefined> = process.env): KafkaConnection {
  const get = (name: string): string => env[name]?.trim() ?? "";
  const fail = (message: string): never => {
    throw new Error(`kafka bus: ${message}`);
  };
  const brokers = get("KAFKA_BROKERS")
    .split(",")
    .map((b) => b.trim())
    .filter(Boolean);
  if (brokers.length === 0) fail("KAFKA_BROKERS is not set");

  const tls = get("KAFKA_TLS").toLowerCase();
  if (!["", "true", "false", "1", "0"].includes(tls)) fail("KAFKA_TLS: want true or false");
  const caFile = get("KAFKA_TLS_CA_FILE");
  const useTls = tls === "true" || tls === "1";
  if (caFile && !useTls) fail("KAFKA_TLS_CA_FILE is set but KAFKA_TLS is not true");
  const config: KafkaConnection = { brokers, ssl: useTls ? { rejectUnauthorized: true } : false };
  if (caFile) {
    let pem = "";
    try {
      pem = readFileSync(caFile, "utf8");
    } catch (error) {
      fail(`KAFKA_TLS_CA_FILE cannot be read (${errorSummary(error).errorCode ?? "error"})`);
    }
    try {
      new X509Certificate(pem);
    } catch {
      fail("KAFKA_TLS_CA_FILE holds no PEM certificate");
    }
    config.ssl = { ca: [pem], rejectUnauthorized: true };
  }

  const mechanism = get("KAFKA_SASL_MECHANISM").toUpperCase();
  const username = get("KAFKA_SASL_USERNAME");
  // Not trimmed: a password may end in a space.
  const password = env.KAFKA_SASL_PASSWORD ?? "";
  const known = Object.keys(MECHANISMS).join(", ");
  if (!mechanism) {
    if (username || password) fail(`a SASL login needs KAFKA_SASL_MECHANISM (one of ${known})`);
    return config;
  }
  if (!Object.hasOwn(MECHANISMS, mechanism)) fail(`KAFKA_SASL_MECHANISM: want one of ${known}`);
  if (!username) fail("KAFKA_SASL_MECHANISM needs KAFKA_SASL_USERNAME");
  if (!password) fail("KAFKA_SASL_MECHANISM needs KAFKA_SASL_PASSWORD");
  config.sasl = {
    mechanism: MECHANISMS[mechanism as keyof typeof MECHANISMS],
    username,
    password,
  } as SASLOptions;
  return config;
}
