import { APIError, getAuthContext } from "@/lib/api/auth";
import { clearDraftRecovery, uuid } from "@/lib/draft-recovery";
import type { ComposeAttachment } from "./draft-session";

export async function uploadAttachment(
  owner: string,
  inbox: string,
  draft: string,
  id: string,
  file: File,
  signal: AbortSignal,
  progress: (value: number | null) => void,
): Promise<ComposeAttachment> {
  const auth = await getAuthContext();
  signal.throwIfAborted();
  if (auth.user?.id !== owner) {
    clearDraftRecovery();
    throw new APIError("Account changed.", 403, {}, "draft_account_changed");
  }
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    const abort = () => xhr.abort();
    signal.addEventListener("abort", abort, { once: true });
    const finish = () => signal.removeEventListener("abort", abort);
    xhr.open(
      "PUT",
      `/api/v1/inboxes/${inbox}/drafts/${draft}/attachments/${id}`,
    );
    xhr.withCredentials = true;
    xhr.timeout = 90000;
    xhr.setRequestHeader("X-CSRF-Token", auth.csrf_token);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable)
        progress(Math.min(99, Math.floor((event.loaded / event.total) * 100)));
    };
    xhr.onerror = xhr.ontimeout = () => {
      finish();
      reject(new APIError("Upload failed.", 0, {}, "network_error"));
    };
    xhr.onabort = () => {
      finish();
      reject(new DOMException("Upload canceled.", "AbortError"));
    };
    xhr.onload = () => {
      finish();
      let data: Record<string, unknown> = {};
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        /* Invalid responses fail closed. */
      }
      if (xhr.status === 401) clearDraftRecovery();
      if (xhr.status < 200 || xhr.status >= 300) {
        reject(
          new APIError(
            "Upload failed.",
            xhr.status,
            {},
            typeof data.code === "string" ? data.code : "request_failed",
          ),
        );
        return;
      }
      if (
        data.id !== id ||
        !uuid(String(data.id)) ||
        data.filename !== file.name ||
        data.size !== file.size
      ) {
        reject(
          new APIError(
            "Invalid upload response.",
            0,
            {},
            "unexpected_response",
          ),
        );
        return;
      }
      resolve(data as ComposeAttachment);
    };
    const body = new FormData();
    body.append("file", file, file.name);
    xhr.send(body);
  });
}
