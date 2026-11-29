import { defineConfig } from "vite-plus";

export default defineConfig({
  fmt: {
    ignorePatterns: [".agents/skills/**"],
  },
  lint: {
    ignorePatterns: [".agents/skills/**"],
  },
});
