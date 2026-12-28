import type { Bus, Event } from '../../../../sdk/ts/src/bus';

/** Publishes without holding the command up; a refused event is said. */
export function publish(bus: Bus | undefined, event: Event): void {
  bus?.publish(event).catch((error: Error) => {
    process.stderr.write(`  warning: ${error.message}\n`);
  });
}
