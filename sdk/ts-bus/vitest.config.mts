import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    // Delivery tests wait on real pauses.
    testTimeout: 30_000,
  },
});
