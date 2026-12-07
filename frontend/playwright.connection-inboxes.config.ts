import { defineConfig } from "@playwright/test";
import base from "./playwright.drafts.config";
export default defineConfig({
  ...base,
  testMatch: [
    "connection-inboxes.spec.ts",
    "connections-layout.spec.ts",
    "unified-inboxes.spec.ts",
    "workspace-routes.spec.ts",
  ],
});
