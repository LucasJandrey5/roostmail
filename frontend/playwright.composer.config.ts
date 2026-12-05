import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  testMatch: "composer-validation.spec.ts",
  workers: 2,
  use: {
    baseURL: process.env.APP_URL ?? "http://localhost:3136",
    trace: "retain-on-failure",
  },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    {
      name: "mobile",
      use: { ...devices["Pixel 7"], viewport: { width: 320, height: 740 } },
    },
  ],
});
