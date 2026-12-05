import { defineConfig } from "@playwright/test";
import base from "./playwright.drafts.config";
export default defineConfig({
  ...base,
  testMatch: [
    "mail-composer-window.spec.ts",
    "mail-drafts.spec.ts",
    "hostinger.spec.ts",
    "mail-preferences.spec.ts",
  ],
});
