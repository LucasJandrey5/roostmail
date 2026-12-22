import { defineConfig } from "@playwright/test";
import base from "./playwright.drafts.config";
export default defineConfig({
  ...base,
  testMatch: ["mail-refresh.spec.ts", "mail-events.spec.ts"],
});
