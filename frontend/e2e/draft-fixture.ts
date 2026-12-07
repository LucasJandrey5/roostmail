import { randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";
import type { components } from "../src/lib/api/schema";
import { a } from "./mail-fixture";
type Draft = components["schemas"]["MailDraft"];
type Input = components["schemas"]["MailDraftInput"];
type Stored = Draft & { mutation: string; discarded?: boolean };

export class DraftServer {
  rows = new Map<string, Stored>();
  saves: Input[] = [];
  sendAttempts: Record<string, unknown>[] = [];
  remoteIntents = 0;
  uploads = new Map<
    string,
    { id: string; filename: string; size: number; bytes: Buffer }
  >();
  uploadAttempts: string[] = [];
  failUpload = false;
  interruptUploadOnce = false;
  delayUpload = 0;
  failSave = false;
  interruptSaveOnce = false;
  interruptSendOnce = false;
  denied = false;
  delaySave = 0;
  delaySend = 0;
  outcome: "accepted" | "uncertain" | "queued" | "rejected" = "accepted";
  async attach(page: Page) {
    await page.route("**/api/v1/inboxes/*/drafts**", async (route) => {
      const path = new URL(route.request().url()).pathname.split("/");
      const inbox = path[4],
        id = path[6],
        method = route.request().method();
      const fail = (status: number, code: string) =>
        route.fulfill({
          status,
          json: {
            code,
            message: "Synthetic draft operation failed.",
            fields: null,
          },
        });
      if (this.denied) return fail(403, "forbidden");
      if (method !== "GET")
        expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
      const serial = (row: Stored): Draft => {
        const { mutation: _mutation, discarded: _discarded, ...value } = row;
        void _mutation;
        void _discarded;
        return {
          ...value,
          attachments: (value.attachment_ids ?? []).map((id) => {
            const file = this.uploads.get(id)!;
            return { id: file.id, filename: file.filename, size: file.size };
          }),
        };
      };
      if (!id)
        return route.fulfill({
          json: {
            owner_id: a,
            inbox_id: inbox,
            next_cursor: null,
            items: [...this.rows.values()]
              .filter(
                (row) =>
                  row.inbox_id === inbox &&
                  !row.discarded &&
                  !["accepted", "sent", "delivered"].includes(
                    row.outgoing?.state ?? "",
                  ),
              )
              .map((row) => ({
                id: row.id,
                subject: row.subject,
                to_input: row.to_input,
                state: row.state,
                updated_at: row.updated_at,
              })),
          },
        });
      let row = this.rows.get(id);
      if (row && row.inbox_id !== inbox) return fail(404, "mail_not_found");
      if (path[7] === "attachments") {
        if (!row || row.discarded) return fail(404, "mail_not_found");
        const attachmentID = path[8];
        if (method === "GET") {
          const file = this.uploads.get(attachmentID);
          return file && row.attachment_ids?.includes(attachmentID)
            ? route.fulfill({
                body: file.bytes,
                contentType: "application/octet-stream",
                headers: {
                  "content-disposition": `attachment; filename*=UTF-8''${encodeURIComponent(file.filename)}`,
                },
              })
            : fail(404, "mail_not_found");
        }
        if (method !== "PUT" || row.state !== "active")
          return fail(409, "mail_state_conflict");
        this.uploadAttempts.push(attachmentID);
        if (this.failUpload) return fail(503, "service_unavailable");
        const raw = route.request().postDataBuffer()!;
        const headerEnd = raw.indexOf("\r\n\r\n");
        const boundary = route
          .request()
          .headers()
          ["content-type"].split("boundary=")[1];
        const filename = /filename="([^"]*)"/.exec(
          raw.subarray(0, headerEnd).toString("utf8"),
        )![1];
        const bytes = raw.subarray(
          headerEnd + 4,
          raw.indexOf(`\r\n--${boundary}`, headerEnd + 4),
        );
        const file = { id: attachmentID, filename, size: bytes.length, bytes };
        const old = this.uploads.get(attachmentID);
        if (old && (!old.bytes.equals(bytes) || old.filename !== filename))
          return fail(409, "mail_state_conflict");
        this.uploads.set(attachmentID, file);
        if (this.delayUpload)
          await new Promise((resolve) => setTimeout(resolve, this.delayUpload));
        if (this.interruptUploadOnce) {
          this.interruptUploadOnce = false;
          return route.abort("failed");
        }
        return route.fulfill({
          json: { id: file.id, filename: file.filename, size: file.size },
        });
      }
      if (method === "GET")
        return row && !row.discarded
          ? route.fulfill({ json: serial(row) })
          : fail(404, "mail_not_found");
      if (method === "PUT") {
        const input = route.request().postDataJSON() as Input;
        this.saves.push(structuredClone(input));
        if (this.failSave) return fail(503, "service_unavailable");
        if (row?.discarded || row?.state === "submitted")
          return fail(409, "mail_state_conflict");
        if (row?.mutation === input.mutation_id) {
          const {
            version: _version,
            mutation_id: _mutation,
            ...content
          } = input;
          void _version;
          void _mutation;
          if (
            Object.entries(content).some(
              ([key, value]) =>
                JSON.stringify(row?.[key as keyof Stored]) !==
                JSON.stringify(value),
            )
          )
            return fail(409, "mail_state_conflict");
        } else {
          if ((row?.version ?? "0") !== input.version)
            return fail(409, "mail_state_conflict");
          const { mutation_id, version, ...content } = input;
          const timestamp = new Date().toISOString();
          row = {
            ...content,
            id,
            owner_id: a,
            inbox_id: inbox,
            version: String(Number(version) + 1),
            mutation: mutation_id,
            state: "active",
            outgoing: null,
            created_at: row?.created_at ?? timestamp,
            updated_at: timestamp,
          };
          this.rows.set(id, row);
        }
        if (this.delaySave)
          await new Promise((resolve) => setTimeout(resolve, this.delaySave));
        if (this.interruptSaveOnce) {
          this.interruptSaveOnce = false;
          return route.abort("failed");
        }
        return route.fulfill({ json: serial(row!) });
      }
      if (!row || row.discarded) return fail(404, "mail_not_found");
      if (method === "DELETE") {
        if (row.version !== route.request().postDataJSON().version)
          return fail(409, "mail_state_conflict");
        row.discarded = true;
        row.body = "";
        row.body_document = null;
        return route.fulfill({ status: 204 });
      }
      if (method === "POST" && path[7] === "send") {
        const version = route.request().postDataJSON().version;
        const list = (value: string) =>
          value
            .split(/[,;\n]/)
            .map((v) => v.trim())
            .filter(Boolean);
        this.sendAttempts.push({
          request_id: row.id,
          to: list(row.to_input),
          cc: list(row.cc_input),
          bcc: list(row.bcc_input),
          subject: row.subject,
          text: row.body,
          ...(row.reply_message_id
            ? { reply_message_id: row.reply_message_id }
            : {}),
        });
        if (row.state === "active") {
          if (row.version !== version) return fail(409, "mail_state_conflict");
          row.state = "submitted";
          row.version = String(Number(version) + 1);
          ++this.remoteIntents;
          row.outgoing = {
            id: randomUUID(),
            state: this.outcome,
            error_code:
              this.outcome === "uncertain" ? "hostinger_send_uncertain" : "",
            created_at: row.created_at,
            updated_at: row.updated_at,
          };
        }
        if (this.interruptSendOnce) {
          this.interruptSendOnce = false;
          return route.abort("failed");
        }
        if (this.delaySend)
          await new Promise((resolve) => setTimeout(resolve, this.delaySend));
        return route.fulfill({ status: 202, json: serial(row) });
      }
      return fail(405, "method_not_allowed");
    });
  }
}
