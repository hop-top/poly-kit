/** Publishing: a producer for each topic, replaced after a failed send. */
import { Partitioners, type Kafka, type Producer } from "kafkajs";

import { publishError } from "../delivery";

/** A producer for one topic: a topic gone bad does not reach the others. */
interface Sender {
  producer: Producer;
  connected?: Promise<void>;
  uses: number;
  failed: boolean;
}

/** The producers of one bus. */
export function createSenders(kafka: Kafka) {
  const senders = new Map<string, Sender>();

  const sender = (topic: string): Sender => {
    let found = senders.get(topic);
    if (!found) {
      const producer = kafka.producer({
        allowAutoTopicCreation: false,
        createPartitioner: Partitioners.DefaultPartitioner,
      });
      found = { producer, uses: 0, failed: false };
      senders.set(topic, found);
    }
    return found;
  };

  const send = async (topic: string, key: string | null, value: string): Promise<void> => {
    const used = sender(topic);
    used.uses++;
    try {
      used.connected ??= used.producer.connect();
      await used.connected;
      await used.producer.send({
        topic,
        acks: -1,
        messages: [{ key, value, headers: { "content-type": "application/cloudevents+json; charset=utf-8" } }],
      });
    } catch (error) {
      // What a producer keeps after a failure is not to be trusted: the next
      // publish gets a new one.
      used.failed = true;
      if (senders.get(topic) === used) senders.delete(topic);
      throw publishError(topic, error);
    } finally {
      // Not before the other sends on it are over.
      if (--used.uses === 0 && used.failed) void used.producer.disconnect().catch(() => {});
    }
  };

  return {
    send,
    disconnect: () => Promise.all([...senders.values()].map((s) => s.producer.disconnect().catch(() => {}))),
  };
}
