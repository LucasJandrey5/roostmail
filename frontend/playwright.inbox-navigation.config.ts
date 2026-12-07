import { defineConfig } from "@playwright/test";
import base from "./playwright.drafts.config";
export default defineConfig({
  ...base,
  testMatch: [
    "inbox-navigation.spec.ts",
    "mail-preferences.spec.ts",
    "mail-dates.spec.ts",
  ],
});
