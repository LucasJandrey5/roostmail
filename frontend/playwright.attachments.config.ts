import { defineConfig } from "@playwright/test";
import base from "./playwright.rich-composer.config";
export default defineConfig({
  ...base,
  testMatch: [
    ...(base.testMatch as string[]),
    "mail-compose-attachments.spec.ts",
    "mail-composer-feedback.spec.ts",
  ],
});
