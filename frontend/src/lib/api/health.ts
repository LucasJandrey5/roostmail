import { APIError } from "./auth";
import type { components } from "./schema";

export type Readiness = components["schemas"]["Readiness"];

export async function getReadiness(signal: AbortSignal): Promise<Readiness> {
  let response: Response;
  try {
    response = await fetch("/api/v1/health/ready", {
      cache: "no-store",
      signal: AbortSignal.any([signal, AbortSignal.timeout(6000)]),
    });
  } catch {
    throw new APIError(
      "The workspace could not be reached. Check the application logs and try again.",
      0,
      {},
      "health_network",
    );
  }
  if (!response.ok && response.status !== 503) {
    throw new APIError(
      "The workspace could not be reached. Check the application logs and try again.",
      0,
      {},
      "health_network",
    );
  }
  const body: unknown = await response.json().catch(() => {
    throw new APIError("Invalid readiness response.", 0, {}, "health_response");
  });
  if (
    !body ||
    typeof body !== "object" ||
    !("status" in body) ||
    !("checks" in body)
  ) {
    throw new APIError(
      "The workspace returned an unexpected response. Check connections again.",
      0,
      {},
      "health_response",
    );
  }
  const checks = body.checks;
  if (
    (body.status !== "ok" && body.status !== "unavailable") ||
    !checks ||
    typeof checks !== "object" ||
    !["postgresql", "redis", "worker"].every(
      (key) =>
        key in checks &&
        ["ok", "unavailable"].includes(
          String(checks[key as keyof typeof checks]),
        ),
    )
  ) {
    throw new APIError(
      "The workspace returned an unexpected response. Check connections again.",
      0,
      {},
      "health_response",
    );
  }
  return body as Readiness;
}
