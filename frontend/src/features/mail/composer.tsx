"use client";

import {
  useCallback,
  useEffect,
  useId,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type FormEvent,
  type Ref,
} from "react";
import dynamic from "next/dynamic";
import {
  DraftAttachments,
  type AttachmentsHandle,
} from "./composition/draft-attachments";
import { richBody } from "./composition/rich-body";
import { SubmissionStatus } from "./composition/submission-status";
import { useTranslations } from "next-intl";
import { LoaderCircle, Paperclip, Trash2 } from "lucide-react";
import { APIError, leaveOnExpired } from "@/lib/api/auth";
import { Feedback } from "@/features/auth/auth-forms";
import {
  contentOf,
  type DraftContent,
  type DraftInput,
} from "@/lib/draft-recovery";
import { DraftSession } from "./composition/draft-session";
import { saveDraft } from "./composition/draft-api";
import {
  ComposerWindow,
  type WindowHandle,
} from "./composition/composer-window";
import { loadInbox, loadStatus, type Inbox } from "./api";
import { useResource } from "./use-resource";
import styles from "./composer.module.css";

const RichTextEditor = dynamic(() => import("./composition/rich-text-editor"), {
  ssr: false,
});

export type ComposerHandle = {
  reveal: () => void;
  prepareReplacement: () => Promise<boolean>;
};
export function Composer({
  inbox,
  owner,
  draftID,
  initial,
  inboxes,
  hasMore,
  loadMore,
  loadingMore,
  onOpen,
  close,
  ref,
}: {
  inbox: string;
  owner: string;
  draftID: string;
  initial?: DraftContent;
  inboxes: Inbox[];
  hasMore: boolean;
  loadMore: () => Promise<void>;
  loadingMore: boolean;
  onOpen: (id: string, inbox: string) => void;
  close: () => void;
  ref?: Ref<ComposerHandle>;
}) {
  const id = useId();
  const t = useTranslations("Compose");
  const d = useTranslations("Drafts");
  const w = useTranslations("ComposerWindow");
  const common = useTranslations("Common");
  const attachments = useTranslations("ComposeAttachments");
  const session = useMemo(
    () => new DraftSession(owner, inbox, draftID, initial),
    [owner, inbox, draftID, initial],
  );
  const state = useSyncExternalStore(
    session.subscribe,
    session.getSnapshot,
    session.getSnapshot,
  );
  const loadSource = useCallback(
    async (signal: AbortSignal) => {
      const [box, status] = await Promise.all([
        loadInbox(inbox),
        loadStatus(inbox, signal),
      ]);
      return { box, status };
    },
    [inbox],
  );
  const source = useResource(inbox, loadSource);
  const refreshSource = source.refresh;
  useEffect(() => {
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") void refreshSource();
    }, 15000);
    return () => clearInterval(timer);
  }, [refreshSource]);
  const allowed =
    source.data &&
    source.data.box.active === true &&
    (source.data.status.capabilities.can_manage_drafts ??
      source.data.box.can_send) === true;
  useEffect(() => {
    if (source.error && [401, 403, 404].includes(source.error.status))
      session.deny(source.error);
    else if (source.data && !allowed)
      session.deny(
        new APIError(
          "Draft access is no longer available.",
          403,
          {},
          "forbidden",
        ),
      );
  }, [source.error, source.data, allowed, session]);
  const canSend =
    source.data?.status.capabilities.can_send === true && !source.error;
  const [bodyRequired, setBodyRequired] = useState(false);
  const [uploadsPending, setUploadsPending] = useState(false);
  const attachmentsRef = useRef<AttachmentsHandle>(null);
  const [pending, setPending] = useState(false);
  const [sending, setSending] = useState(false);
  const [showCC, setShowCC] = useState(false);
  const [showBCC, setShowBCC] = useState(false);
  const [target, setTarget] = useState<string | null>(null);
  const [senderError, setSenderError] = useState<APIError | null>(null);
  const senderIntent = useRef<{
    inbox: string;
    id: string;
    input: DraftInput;
  } | null>(null);
  const isCurrent = () =>
    alive.current &&
    new URLSearchParams(window.location.search).get("draft") === draftID;
  const busy = useRef(false);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const frame = useRef<WindowHandle>(null);
  const form = useRef<HTMLFormElement>(null);
  const discard = useRef<HTMLDialogElement>(null);
  const cancelDiscard = useRef<HTMLButtonElement>(null);
  const senderDialog = useRef<HTMLDialogElement>(null);
  const cancelSender = useRef<HTMLButtonElement>(null);
  const cc = useRef<HTMLInputElement>(null);
  const bcc = useRef<HTMLInputElement>(null);
  useEffect(() => {
    void session.start();
    return () => session.dispose();
  }, [session]);
  useEffect(() => {
    if (state.ready)
      form.current
        ?.querySelector<HTMLInputElement>('input[name="to"]')
        ?.focus();
  }, [state.ready]);
  useEffect(() => {
    if (showCC) cc.current?.focus();
  }, [showCC]);
  useEffect(() => {
    if (showBCC) bcc.current?.focus();
  }, [showBCC]);
  useEffect(() => {
    const warn = (event: BeforeUnloadEvent) => {
      if (uploadsPending || (state.needsSave && !state.buffered)) {
        event.preventDefault();
        event.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [state.needsSave, state.buffered, uploadsPending]);
  useImperativeHandle(ref, () => ({
    reveal: () => frame.current?.reveal(),
    async prepareReplacement() {
      if (busy.current || attachmentsRef.current?.pending()) {
        frame.current?.reveal();
        return false;
      }
      const ok =
        state.denied ||
        state.submitted ||
        (!state.ready && !!state.error) ||
        (await session.flush());
      if (!ok) frame.current?.reveal();
      return ok;
    },
  }));
  async function act(action: () => Promise<void>) {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    try {
      await action();
    } finally {
      busy.current = false;
      setPending(false);
    }
  }
  async function saveAndClose() {
    if (attachmentsRef.current?.pending()) {
      frame.current?.reveal();
      return;
    }
    await act(async () => {
      if (
        state.denied ||
        state.submitted ||
        (!state.ready && !!state.error) ||
        (await session.flush())
      )
        close();
      else frame.current?.reveal();
    });
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (attachmentsRef.current?.pending()) return;
    if (!state.content.body.trim()) {
      form.current
        ?.querySelector<HTMLElement>('[contenteditable="true"]')
        ?.focus();
      setBodyRequired(true);
      return;
    }
    if (canSend)
      void act(async () => {
        setSending(true);
        try {
          await session.submit();
        } finally {
          setSending(false);
        }
      });
  }
  const choices = [source.data?.box, ...inboxes].filter(
    (box, index, all): box is Inbox =>
      !!box &&
      box.active === true &&
      box.can_send === true &&
      all.findIndex((other) => other?.id === box.id) === index,
  );
  async function changeSender() {
    if (
      !target ||
      !choices.some((box) => box.id === target) ||
      state.content.reply_message_id
    )
      return;
    await act(async () => {
      setSenderError(null);
      if (!(await session.flush())) return;
      const saved = session.getSnapshot();
      const input = {
        ...contentOf(saved.content),
        reply_message_id: "",
        version: "0",
        mutation_id: crypto.randomUUID(),
      };
      if (
        !senderIntent.current ||
        senderIntent.current.inbox !== target ||
        senderIntent.current.input.body !== input.body ||
        JSON.stringify(contentOf(senderIntent.current.input)) !==
          JSON.stringify(contentOf(input))
      )
        senderIntent.current = {
          inbox: target,
          id: crypto.randomUUID(),
          input,
        };
      const intent = senderIntent.current;
      try {
        if (saved.version !== "0")
          await saveDraft(owner, intent.inbox, intent.id, intent.input);
        senderDialog.current?.close();
        if (isCurrent()) onOpen(intent.id, intent.inbox);
      } catch (error) {
        setSenderError(leaveOnExpired(error));
      }
    });
  }
  const locked =
    pending ||
    !state.ready ||
    !source.data ||
    state.denied ||
    state.checking ||
    state.submitted;
  const title =
    state.content.subject ||
    t(state.content.reply_message_id ? "reply" : "title");
  const statusText = state.outgoing
    ? t(`states.${state.outgoing.state}`)
    : d(
        state.checking
          ? "checking"
          : state.conflict
            ? "conflict"
            : state.needsSave
              ? state.error
                ? "saveFailed"
                : "saving"
              : state.version === "0"
                ? "empty"
                : "saved",
      );
  return (
    <ComposerWindow
      ref={frame}
      title={title}
      status={
        state.error && state.denied
          ? w("accessLost")
          : sending
            ? t("submission.submitting")
            : statusText
      }
      closeDisabled={pending || state.loading || uploadsPending}
      onClose={() => void saveAndClose()}
    >
      <form ref={form} onSubmit={submit} className={styles.compositionForm}>
        <div className={styles.content}>
          {(state.loading || source.loading) && (
            <p role="status">{common("loading")}</p>
          )}
          {state.ready && !state.denied && !state.submitted && !sending && (
            <fieldset disabled={locked} className={styles.fields}>
              <div className={styles.fieldRow}>
                <label htmlFor={`${id}-from`}>{w("from")}</label>
                <select
                  id={`${id}-from`}
                  value={inbox}
                  disabled={
                    locked ||
                    uploadsPending ||
                    !!state.content.reply_message_id ||
                    state.conflict
                  }
                  onChange={(event) => {
                    setTarget(event.target.value);
                    setSenderError(null);
                    senderDialog.current?.showModal();
                    cancelSender.current?.focus();
                  }}
                >
                  {!choices.some((box) => box.id === inbox) && (
                    <option value={inbox}>
                      {source.data?.box.address ?? w("loadingSender")}
                    </option>
                  )}
                  {choices.map((box) => (
                    <option key={box.id} value={box.id}>
                      {box.name.toLowerCase() === box.address.toLowerCase()
                        ? box.address
                        : `${box.name} <${box.address}>`}
                    </option>
                  ))}
                </select>
              </div>
              {state.content.reply_message_id && (
                <p className={styles.fieldHelp}>{w("replySender")}</p>
              )}
              {hasMore && !state.content.reply_message_id && (
                <button
                  type="button"
                  className={styles.textButton}
                  disabled={loadingMore || locked}
                  onClick={() => void loadMore()}
                >
                  {w("moreSenders")}
                </button>
              )}
              <div className={styles.fieldRow}>
                <label htmlFor={`${id}-to`}>{t("to")}</label>
                <input
                  id={`${id}-to`}
                  name="to"
                  value={state.content.to_input}
                  maxLength={10000}
                  onChange={(event) =>
                    session.edit("to_input", event.target.value)
                  }
                />
                <div className={styles.recipientActions}>
                  {!(showCC || state.content.cc_input) && (
                    <button
                      type="button"
                      aria-expanded={false}
                      onClick={() => setShowCC(true)}
                    >
                      {t("cc")}
                    </button>
                  )}
                  {!(showBCC || state.content.bcc_input) && (
                    <button
                      type="button"
                      aria-expanded={false}
                      onClick={() => setShowBCC(true)}
                    >
                      {t("bcc")}
                    </button>
                  )}
                </div>
              </div>
              {(showCC || state.content.cc_input) && (
                <div className={styles.fieldRow}>
                  <label htmlFor={`${id}-cc`}>{t("cc")}</label>
                  <input
                    ref={cc}
                    id={`${id}-cc`}
                    name="cc"
                    value={state.content.cc_input}
                    maxLength={10000}
                    onChange={(event) =>
                      session.edit("cc_input", event.target.value)
                    }
                  />
                </div>
              )}
              {(showBCC || state.content.bcc_input) && (
                <div className={styles.fieldRow}>
                  <label htmlFor={`${id}-bcc`}>{t("bcc")}</label>
                  <input
                    ref={bcc}
                    id={`${id}-bcc`}
                    name="bcc"
                    value={state.content.bcc_input}
                    maxLength={10000}
                    onChange={(event) =>
                      session.edit("bcc_input", event.target.value)
                    }
                  />
                </div>
              )}
              <div className={styles.fieldRow}>
                <label htmlFor={`${id}-subject`}>{t("subject")}</label>
                <input
                  id={`${id}-subject`}
                  name="subject"
                  value={state.content.subject}
                  maxLength={998}
                  onChange={(event) =>
                    session.edit("subject", event.target.value)
                  }
                />
              </div>
              <div className={styles.bodyField}>
                <RichTextEditor
                  value={state.content}
                  disabled={locked}
                  onChange={({ document, text }) => {
                    setBodyRequired(false);
                    session.editBody(text, richBody(document));
                  }}
                />
                {bodyRequired && <p role="alert">{t("bodyRequired")}</p>}
              </div>
              <DraftAttachments
                ref={attachmentsRef}
                session={session}
                disabled={locked || state.conflict}
                onPending={setUploadsPending}
              />
            </fieldset>
          )}
          {state.needsSave && !state.buffered && (
            <p role="alert">{d("recoveryUnavailable")}</p>
          )}
          {!canSend && !state.submitted && !source.loading && (
            <p>{d("providerUnavailable")}</p>
          )}
          <Feedback message={state.error ?? source.error} />
          {source.error && (
            <button
              type="button"
              className="secondary-button"
              onClick={source.reload}
            >
              {common("retry")}
            </button>
          )}
          {state.conflict && !state.denied && (
            <div className={styles.recoveryActions}>
              <button
                type="button"
                className="secondary-button"
                disabled={pending}
                onClick={() =>
                  void act(async () => {
                    await session.reloadSaved();
                  })
                }
              >
                {d("useSaved")}
              </button>
              <button
                type="button"
                className="primary-button"
                disabled={pending}
                onClick={() =>
                  void act(async () => {
                    const copy = await session.copy();
                    if (copy && isCurrent()) onOpen(copy, inbox);
                  })
                }
              >
                {d("saveCopy")}
              </button>
            </div>
          )}
          {!state.denied && (sending || state.submitted) && (
            <SubmissionStatus
              content={state.content}
              from={source.data?.box.address ?? w("loadingSender")}
              outgoing={state.outgoing}
            />
          )}
        </div>
        <footer className={styles.footer}>
          {state.ready && !state.denied && !state.submitted && !sending && (
            <p role="status" className={styles.saveStatus}>
              {statusText}
            </p>
          )}
          <div className={styles.footerButtons}>
            {state.submitted && (
              <button
                type="button"
                className="primary-button"
                disabled={pending}
                onClick={() => void saveAndClose()}
              >
                {t("close")}
              </button>
            )}
            {state.outgoing?.state === "rejected" && (
              <button
                type="button"
                className="secondary-button"
                disabled={pending}
                onClick={() =>
                  void act(async () => {
                    const copy = await session.copy();
                    if (copy && isCurrent()) onOpen(copy, inbox);
                  })
                }
              >
                {d("saveCopy")}
              </button>
            )}
            {state.ready && !state.submitted && !state.denied && (
              <button
                className="primary-button"
                disabled={
                  pending || uploadsPending || state.conflict || !canSend
                }
              >
                {sending && (
                  <LoaderCircle
                    size={16}
                    className={styles.spinner}
                    aria-hidden="true"
                  />
                )}
                {sending
                  ? t("submission.submitting")
                  : pending
                    ? common("saving")
                    : t(state.checking ? "retry" : "send")}
              </button>
            )}
            {state.ready && !state.submitted && !state.denied && !sending && (
              <>
                <button
                  type="button"
                  className={styles.attachButton}
                  aria-label={attachments("add")}
                  title={attachments("add")}
                  aria-describedby={`${id}-attachment-limits`}
                  disabled={locked || state.conflict}
                  onClick={() => attachmentsRef.current?.openPicker()}
                >
                  <Paperclip size={18} aria-hidden="true" />
                </button>
                <span
                  id={`${id}-attachment-limits`}
                  className="visually-hidden"
                >
                  {attachments("limits")}
                </span>
              </>
            )}
            {state.error &&
              !state.denied &&
              !state.conflict &&
              !state.checking &&
              !sending &&
              !state.submitted && (
                <button
                  type="button"
                  className="secondary-button"
                  disabled={pending}
                  onClick={() =>
                    void act(async () => {
                      await session.retry();
                    })
                  }
                >
                  {d("retrySave")}
                </button>
              )}
            {!state.submitted &&
              !state.checking &&
              !sending &&
              state.ready &&
              !state.denied && (
                <button
                  type="button"
                  className={styles.discardButton}
                  title={d("discard")}
                  aria-label={d("discard")}
                  disabled={pending || state.conflict}
                  onClick={() => {
                    discard.current?.showModal();
                    cancelDiscard.current?.focus();
                  }}
                >
                  <Trash2 size={18} aria-hidden="true" />
                </button>
              )}
          </div>
        </footer>
      </form>
      <dialog
        ref={discard}
        className={styles.confirmation}
        aria-labelledby={`${id}-discard`}
      >
        <h3 id={`${id}-discard`}>{d("discardTitle")}</h3>
        <p>{d("discardHelp")}</p>
        <div className={styles.recoveryActions}>
          <button
            ref={cancelDiscard}
            type="button"
            className="secondary-button"
            onClick={() => discard.current?.close()}
          >
            {common("cancel")}
          </button>
          <button
            type="button"
            className="primary-button"
            disabled={pending}
            onClick={() =>
              void act(async () => {
                discard.current?.close();
                if (await session.discard()) close();
              })
            }
          >
            {d("discard")}
          </button>
        </div>
      </dialog>
      <dialog
        ref={senderDialog}
        className={styles.confirmation}
        aria-labelledby={`${id}-sender`}
      >
        <h3 id={`${id}-sender`}>{w("changeSender")}</h3>
        <p>
          {w("copyHelp", {
            address: choices.find((box) => box.id === target)?.address ?? "",
          })}
        </p>
        <Feedback message={senderError} />
        <Feedback message={state.error} />
        <div className={styles.recoveryActions}>
          <button
            ref={cancelSender}
            type="button"
            className="secondary-button"
            disabled={pending}
            onClick={() => senderDialog.current?.close()}
          >
            {common("cancel")}
          </button>
          <button
            type="button"
            className="primary-button"
            disabled={pending}
            onClick={() => void changeSender()}
          >
            {pending ? common("saving") : w("confirmSender")}
          </button>
        </div>
      </dialog>
    </ComposerWindow>
  );
}
