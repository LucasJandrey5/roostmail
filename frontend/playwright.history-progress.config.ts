import { defineConfig } from "@playwright/test";
import base from "./playwright.drafts.config";
export default defineConfig({
  ...base,
  testMatch: ["history-progress.spec.ts"],
});
