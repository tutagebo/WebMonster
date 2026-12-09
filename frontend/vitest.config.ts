import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config";

export default mergeConfig(viteConfig, defineConfig({
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    clearMocks: true,
    restoreMocks: true,
    coverage: {
      provider: "v8",
      include: [
        "src/api.ts",
        "src/App.tsx",
        "src/app/**/*.{ts,tsx}",
        "src/components/**/*.tsx",
        "src/features/**/*.{ts,tsx}",
        "src/lib/**/*.ts",
      ],
      reporter: ["text", "html", "json-summary"],
    },
  },
}));
