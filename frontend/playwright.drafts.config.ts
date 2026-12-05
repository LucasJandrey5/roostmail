import { defineConfig, devices } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  testMatch: ["mail-drafts.spec.ts", "hostinger.spec.ts"],
  workers: 2,
  expect: { timeout: 15000 },
  use: {
    baseURL: process.env.APP_URL ?? "http://127.0.0.1:3138",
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
