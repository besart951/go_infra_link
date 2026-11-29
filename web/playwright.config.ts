import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  use: {
    baseURL: process.env.INFRALINK_WEB_URL ?? "http://127.0.0.1:5173",
  },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "touch", use: { ...devices["Pixel 7"], viewport: { width: 360, height: 800 } } },
  ],
});
