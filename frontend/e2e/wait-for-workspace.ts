import { expect, request } from "@playwright/test";

export default async function waitForWorkspace() {
  const client = await request.newContext({
    baseURL: process.env.APP_URL ?? "http://localhost:3100",
    timeout: 5000,
  });
  try {
    await expect
      .poll(
        async () => {
          try {
            return (await client.get("/api/v1/health/ready")).status();
          } catch {
            return 0;
          }
        },
        {
          message:
            "Start the workspace with make dev before running browser tests.",
          timeout: 120_000,
          intervals: [500, 1000, 2000],
        },
      )
      .toBe(200);
  } finally {
    await client.dispose();
  }
}
