import { clearDraftRecovery } from "@/lib/draft-recovery";
import type { components } from "./schema";

export type User = components["schemas"]["User"];
export type Invitation = components["schemas"]["Invitation"];
export type LoginAttempt = components["schemas"]["LoginAttempt"];
export type AuthContext = components["schemas"]["AuthContext"];
export type MFAState = components["schemas"]["MFAState"];
export type FieldError = components["schemas"]["FieldError"];
export type FieldErrors = Record<string, FieldError>;

export class APIError extends Error {
  constructor(
    message: string,
    public status: number,
    public fields: Record<string, string> = {},
    public code = "request_failed",
    public fieldErrors: FieldErrors = {},
  ) {
    super(message);
  }
}

async function send<T>(path: string, options: RequestInit = {}): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, {
      ...options,
      credentials: "same-origin",
      cache: "no-store",
      signal: options.signal
        ? AbortSignal.any([options.signal, AbortSignal.timeout(12_000)])
        : AbortSignal.timeout(12_000),
    });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new APIError(
      "The workspace could not be reached. Please try again.",
      0,
      {},
      error instanceof DOMException && error.name === "TimeoutError"
        ? "request_timeout"
        : "network_error",
    );
  }
  if (!response.ok) {
    if (response.status === 401) clearDraftRecovery();
    const body: unknown = await response.json().catch(() => null);
    if (
      body &&
      typeof body === "object" &&
      "message" in body &&
      typeof body.message === "string"
    ) {
      const fields: Record<string, string> = {};
      if ("fields" in body && body.fields && typeof body.fields === "object") {
        for (const [key, value] of Object.entries(body.fields)) {
          if (typeof value === "string") fields[key] = value;
        }
      }
      throw new APIError(
        body.message,
        response.status,
        fields,
        "code" in body && typeof body.code === "string"
          ? body.code
          : "request_failed",
        "field_errors" in body ? parseFieldErrors(body.field_errors) : {},
      );
    }
    throw new APIError(
      "The request could not be completed. Please try again.",
      response.status,
    );
  }
  if (response.status === 204) return undefined as T;
  return response.json().catch(() => {
    throw new APIError(
      "Invalid JSON response.",
      response.status,
      {},
      "unexpected_response",
    );
  }) as Promise<T>;
}

async function loadAuthContext(): Promise<AuthContext> {
  const value = await send<AuthContext>("/auth/context");
  if (
    !value ||
    typeof value.initialized !== "boolean" ||
    typeof value.csrf_token !== "string" ||
    (value.mfa !== null &&
      (!value.mfa ||
        typeof value.mfa.required !== "boolean" ||
        typeof value.mfa.enrolled !== "boolean" ||
        !["ready", "verify", "enroll"].includes(value.mfa.state))) ||
    (value.user !== null && value.mfa === null) ||
    (value.user !== null &&
      (!value.user ||
        typeof value.user.id !== "string" ||
        typeof value.user.name !== "string" ||
        typeof value.user.email !== "string" ||
        !["admin", "member"].includes(value.user.role)))
  )
    throw new APIError(
      "The workspace returned an unexpected response. Please reload.",
      0,
      {},
      "unexpected_response",
    );
  return value;
}

let pendingContext: Promise<AuthContext> | null = null;
export function getAuthContext(): Promise<AuthContext> {
  pendingContext ??= loadAuthContext().finally(() => {
    pendingContext = null;
  });
  return pendingContext;
}

export async function authRequest<T>(
  path: string,
  method = "GET",
  body?: unknown,
  signal?: AbortSignal,
  canSend?: () => boolean,
  expectedActor?: string,
): Promise<T> {
  if (method === "GET") return send<T>(path, { signal });
  const context = await getAuthContext();
  signal?.throwIfAborted();
  if (expectedActor && context.user?.id !== expectedActor) {
    clearDraftRecovery();
    throw new APIError("Account changed.", 403, {}, "draft_account_changed");
  }
  if (canSend && !canSend())
    throw new DOMException("Request no longer applies", "AbortError");
  return send<T>(path, {
    signal,
    method,
    headers: {
      "Content-Type": "application/json",
      "X-CSRF-Token": context.csrf_token,
    },
    body: JSON.stringify(body ?? {}),
  });
}

export function asAPIError(error: unknown): APIError {
  return error instanceof APIError ? error : new APIError("Request failed.", 0);
}

function parseFieldErrors(value: unknown): FieldErrors {
  if (!value || typeof value !== "object") return {};
  return Object.fromEntries(
    Object.entries(value).flatMap(([name, field]) => {
      if (
        !field ||
        typeof field !== "object" ||
        !("code" in field) ||
        typeof field.code !== "string"
      )
        return [];
      const params =
        "params" in field && field.params && typeof field.params === "object"
          ? Object.fromEntries(
              Object.entries(field.params).filter(
                (entry): entry is [string, number] =>
                  typeof entry[1] === "number" &&
                  Number.isInteger(entry[1]) &&
                  entry[1] >= 0 &&
                  entry[1] <= 10000,
              ),
            )
          : {};
      return [[name, { code: field.code, params }]];
    }),
  );
}

export function leaveOnExpired(error: unknown): APIError {
  if (error instanceof APIError && error.code === "mfa_required") {
    clearDraftRecovery();
    window.location.replace("/");
    return error;
  }
  if (error instanceof APIError && error.status === 401) {
    window.location.replace("/login");
    return new APIError("Session expired.", 401, {}, "session_expired");
  }
  return asAPIError(error);
}
