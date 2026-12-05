import { defineConfig } from "@playwright/test";
import base from "./playwright.composer-window.config";
export default defineConfig({
  ...base,
  testMatch: [...(base.testMatch as string[]), "mail-rich-composer.spec.ts"],
});
