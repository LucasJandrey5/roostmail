import { asAPIError, leaveOnExpired, type APIError } from "@/lib/api/auth";
import {
  clearDraftRecovery,
  draftRecoveryEpoch,
  contentOf,
  emptyDraft,
  readRecoveries,
  removeRecovery,
  writeRecovery,
  type DraftContent,
  type DraftInput,
} from "@/lib/draft-recovery";
import {
  discardDraft,
  listDrafts,
  loadDraft,
  saveDraft,
  sendDraft,
  type Draft,
} from "./draft-api";

export type ComposeAttachment = NonNullable<Draft["attachments"]>[number];
type Snapshot = {
  attachments: ComposeAttachment[];
  content: DraftContent;
  version: string;
  loading: boolean;
  ready: boolean;
  needsSave: boolean;
  buffered: boolean;
  conflict: boolean;
  denied: boolean;
  checking: boolean;
  submitted: boolean;
  outgoing: Draft["outgoing"];
  error: APIError | null;
};
const same = (a: DraftContent, b: DraftContent) =>
  JSON.stringify(contentOf(a)) === JSON.stringify(contentOf(b));

// One serialized save lane. Retrying a lost response always reuses the exact
// operation, while newer keystrokes stay separately in the per-tab buffer.
export class DraftSession {
  private state: Snapshot = {
    attachments: [],
    content: emptyDraft(),
    version: "0",
    loading: true,
    ready: false,
    needsSave: false,
    buffered: true,
    conflict: false,
    denied: false,
    checking: false,
    submitted: false,
    outgoing: null,
    error: null,
  };
  private listeners = new Set<() => void>();
  private operation?: DraftInput;
  private sendVersion?: string;
  private job?: Promise<boolean>;
  private timer?: ReturnType<typeof setTimeout>;
  private generation = 0;
  private active = false;
  private attempts = 0;
  private epoch = draftRecoveryEpoch();
  constructor(
    readonly owner: string,
    readonly inbox: string,
    readonly id: string,
    private initial?: DraftContent,
  ) {}
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };
  getSnapshot = () => this.state;
  private update(patch: Partial<Snapshot>) {
    this.state = { ...this.state, ...patch };
    for (const listener of this.listeners) listener();
  }
  private buffer() {
    if (this.epoch !== draftRecoveryEpoch()) return;
    const buffered = writeRecovery({
      owner: this.owner,
      inbox: this.inbox,
      id: this.id,
      version: this.state.version,
      content: this.state.content,
      operation: this.operation,
      sendVersion: this.sendVersion,
      updatedAt: new Date().toISOString(),
      attachments: this.state.attachments.filter((row) =>
        (this.state.content.attachment_ids ?? []).includes(row.id),
      ),
    });
    this.update({ buffered });
  }
  private removeBuffer() {
    removeRecovery(this.owner, this.inbox, this.id);
  }
  private fail(error: unknown, conflict = true) {
    const failure = leaveOnExpired(error);
    const denied = [401, 403, 404].includes(failure.status);
    if (denied) {
      clearDraftRecovery(this.owner, this.inbox);
      this.operation = undefined;
    }
    this.update({
      error: failure,
      denied,
      ...(denied
        ? { content: emptyDraft(), attachments: [], needsSave: false }
        : {}),
      conflict:
        !denied &&
        (this.state.conflict ||
          (conflict && failure.code === "mail_state_conflict")),
    });
    return failure;
  }
  deny(error: unknown) {
    this.fail(error);
    this.update({ loading: false });
  }
  async start() {
    this.epoch = draftRecoveryEpoch();
    clearTimeout(this.timer);
    this.update({ loading: true, ready: false, error: null });
    const generation = ++this.generation;
    this.active = true;
    const local = readRecoveries(this.owner, this.inbox).find(
      (row) => row.id === this.id,
    );
    try {
      let draft: Draft | undefined;
      try {
        draft = await loadDraft(this.owner, this.inbox, this.id);
      } catch (e) {
        if (asAPIError(e).status !== 404) throw e;
        // A 404 can also mean revoked access. Prove inbox/send authority before
        // displaying any local recovery for a never-saved client UUID.
        await listDrafts(this.owner, this.inbox);
      }
      if (generation !== this.generation || this.epoch !== draftRecoveryEpoch())
        return;
      if (draft?.state === "submitted") {
        this.operation = undefined;
        this.sendVersion = undefined;
        this.removeBuffer();
        this.update({
          content: contentOf(draft),
          attachments: draft.attachments ?? [],
          version: draft.version,
          loading: false,
          ready: true,
          submitted: true,
          outgoing: draft.outgoing,
          checking: false,
          needsSave: false,
        });
        this.poll();
      } else {
        this.operation = local?.operation;
        this.sendVersion = local?.sendVersion;
        const conflict =
          !!local &&
          !this.operation &&
          local.version !== (draft?.version ?? "0");
        this.update({
          attachments: local?.attachments ?? draft?.attachments ?? [],
          content:
            local?.content ??
            (draft ? contentOf(draft) : (this.initial ?? emptyDraft())),
          version: local?.version ?? draft?.version ?? "0",
          loading: false,
          ready: true,
          needsSave:
            (!!local || (!draft && !!this.initial)) && !this.sendVersion,
          checking: !!this.sendVersion,
          submitted: false,
          outgoing: null,
          conflict,
          error: null,
        });
        if (local || this.initial) this.buffer();
        this.schedule();
      }
    } catch (error) {
      if (generation === this.generation) {
        this.update({ loading: false });
        this.fail(error);
      }
    }
  }
  edit(
    field: Exclude<keyof DraftContent, "body_document" | "attachment_ids">,
    value: string,
  ) {
    this.editContent({ [field]: value });
  }
  editBody(body: string, document: DraftContent["body_document"]) {
    this.editContent({ body, body_document: document });
  }
  async ensureSaved(): Promise<boolean> {
    if (this.state.version === "0") this.editContent({});
    return this.flush();
  }
  addAttachment(file: ComposeAttachment) {
    if (this.state.denied || this.state.submitted) return;
    this.update({
      attachments: [
        ...this.state.attachments.filter((row) => row.id !== file.id),
        file,
      ],
    });
    this.editContent({
      attachment_ids: [
        ...(this.state.content.attachment_ids ?? []).filter(
          (id) => id !== file.id,
        ),
        file.id,
      ],
    });
  }
  removeAttachment(id: string) {
    this.editContent({
      attachment_ids: (this.state.content.attachment_ids ?? []).filter(
        (value) => value !== id,
      ),
    });
  }
  private editContent(patch: Partial<DraftContent>) {
    if (
      !this.state.ready ||
      this.state.loading ||
      this.state.denied ||
      this.state.submitted ||
      this.state.checking
    )
      return;
    this.update({
      content: { ...this.state.content, ...patch },
      needsSave: true,
    });
    this.buffer();
    this.schedule();
  }
  private schedule(delay = 1000) {
    clearTimeout(this.timer);
    if (
      !this.active ||
      this.state.denied ||
      this.state.conflict ||
      this.state.checking ||
      !this.state.needsSave
    )
      return;
    this.timer = setTimeout(() => {
      void this.flush();
    }, delay);
  }
  async retry() {
    if (!this.state.ready) {
      await this.start();
      return;
    }
    await this.flush();
  }
  async flush(): Promise<boolean> {
    if (this.epoch !== draftRecoveryEpoch()) {
      this.update({
        denied: true,
        content: emptyDraft(),
        attachments: [],
        needsSave: false,
      });
      return false;
    }
    if (
      !this.state.ready ||
      this.state.loading ||
      this.state.denied ||
      this.state.conflict
    )
      return false;
    if (!this.state.needsSave || this.state.submitted || this.state.checking)
      return true;
    if (this.job) {
      const ok = await this.job;
      return ok && this.state.needsSave ? this.flush() : ok;
    }
    this.job = this.saveOne().finally(() => {
      this.job = undefined;
    });
    const ok = await this.job;
    return ok && this.state.needsSave ? this.flush() : ok;
  }
  private async saveOne(): Promise<boolean> {
    this.operation ??= {
      ...this.state.content,
      version: this.state.version,
      mutation_id: crypto.randomUUID(),
    };
    const operation = this.operation;
    this.buffer();
    try {
      const draft = await saveDraft(this.owner, this.inbox, this.id, operation);
      if (this.epoch !== draftRecoveryEpoch()) {
        this.update({
          denied: true,
          content: emptyDraft(),
          attachments: [],
          needsSave: false,
        });
        return false;
      }
      this.operation = undefined;
      this.attempts = 0;
      const needsSave = !same(this.state.content, operation);
      this.update({
        version: draft.version,
        needsSave,
        error: null,
        conflict: false,
        attachments: Array.from(
          new Map(
            [...this.state.attachments, ...(draft.attachments ?? [])].map(
              (file) => [file.id, file],
            ),
          ).values(),
        ).filter((file) =>
          (this.state.content.attachment_ids ?? []).includes(file.id),
        ),
      });
      if (needsSave) this.buffer();
      else {
        this.removeBuffer();
        this.update({ buffered: true });
      }
      return true;
    } catch (e) {
      const failure = this.fail(e);
      if ([400, 413].includes(failure.status)) {
        this.operation = undefined;
        this.buffer();
      }
      if (![400, 401, 403, 404, 409, 413].includes(failure.status))
        this.schedule(Math.min(30000, 2000 * 2 ** this.attempts++));
      return false;
    }
  }
  private poll() {
    clearTimeout(this.timer);
    if (
      !this.active ||
      !this.state.submitted ||
      !this.state.outgoing ||
      !["queued", "dispatching"].includes(this.state.outgoing.state)
    )
      return;
    this.timer = setTimeout(
      async () => {
        try {
          const draft = await loadDraft(this.owner, this.inbox, this.id);
          if (!this.active || this.epoch !== draftRecoveryEpoch()) return;
          this.update({ outgoing: draft.outgoing, error: null });
          this.poll();
        } catch (error) {
          this.fail(error, false);
          if (!this.state.denied) this.poll();
        }
      },
      this.state.error ? 5000 : 2000,
    );
  }
  async submit(): Promise<boolean> {
    if (this.state.submitted || !(await this.flush())) return false;
    this.sendVersion ??= this.state.version;
    this.update({ checking: true, error: null });
    this.buffer();
    try {
      const draft = await sendDraft(
        this.owner,
        this.inbox,
        this.id,
        this.sendVersion,
      );
      if (this.epoch !== draftRecoveryEpoch()) return false;
      this.update({
        submitted: true,
        checking: false,
        version: draft.version,
        outgoing: draft.outgoing,
        error: null,
      });
      this.removeBuffer();
      this.poll();
      return true;
    } catch (error) {
      const failure = this.fail(error);
      if ([400, 403, 404, 409, 413].includes(failure.status)) {
        this.sendVersion = undefined;
        this.update({ checking: false });
        // Keep a local edit only for a genuine version conflict. A source or
        // validation rejection did not submit the saved server revision.
        if (this.state.conflict) this.buffer();
        else this.removeBuffer();
      }
      return false;
    }
  }
  async discard(): Promise<boolean> {
    if (!(await this.flush())) return false;
    if (this.state.version === "0") {
      this.removeBuffer();
      return true;
    }
    try {
      await discardDraft(this.owner, this.inbox, this.id, this.state.version);
      this.removeBuffer();
      this.update({ needsSave: false });
      return true;
    } catch (error) {
      this.fail(error);
      return false;
    }
  }
  async copy(): Promise<string | null> {
    const id = crypto.randomUUID();
    try {
      await saveDraft(this.owner, this.inbox, id, {
        ...this.state.content,
        version: "0",
        mutation_id: crypto.randomUUID(),
      });
      this.removeBuffer();
      this.update({ needsSave: false });
      return id;
    } catch (error) {
      this.fail(error, false);
      return null;
    }
  }
  async reloadSaved() {
    this.removeBuffer();
    this.operation = undefined;
    this.sendVersion = undefined;
    clearTimeout(this.timer);
    this.update({
      loading: true,
      needsSave: false,
      conflict: false,
      checking: false,
      error: null,
    });
    await this.start();
  }
  dispose() {
    this.active = false;
    ++this.generation;
    clearTimeout(this.timer);
    // Navigation can finish a save, but can never initiate email submission.
    if (
      !this.state.loading &&
      this.state.needsSave &&
      !this.state.conflict &&
      !this.state.denied
    )
      void this.flush();
  }
}
