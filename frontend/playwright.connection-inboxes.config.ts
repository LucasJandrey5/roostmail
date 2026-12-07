import { defineConfig } from "@playwright/test";
import base from "./playwright.drafts.config";
export default defineConfig({
  ...base,
  testMatch: ["connection-inboxes.spec.ts", "connections-layout.spec.ts"],
});
