"use client";

import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type Ref,
} from "react";
import {
  ArrowLeft,
  ChevronRight,
  Inbox as InboxIcon,
  Plus,
  RefreshCw,
} from "lucide-react";
import {
  APIError,
  type FieldErrors,
  authRequest,
  leaveOnExpired,
  type User,
} from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";
import { Feedback, Field } from "@/features/auth/auth-forms";
import styles from "./inboxes.module.css";
import { InboxOverview } from "./inbox-overview";
import { ProviderWorkspace } from "@/features/providers/provider-workspace";

type Inbox = components["schemas"]["Inbox"];
type Member = components["schemas"]["InboxMember"];
type Page<T> = { items: T[]; next_cursor?: string };

export function InboxWorkspace({ user }: { user: User }) {
  const t = useTranslations();
  const searchParams = useSearchParams();
  const requestedInbox = searchParams.get("inbox");
  const requestedConnection = searchParams.get("connection");
  const [selected, setSelected] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [version, setVersion] = useState(0);
  const [focusView, setFocusView] = useState(false);
  const headingRef = useCallback(
    (node: HTMLHeadingElement | null) => {
      if (focusView) node?.focus();
    },
    [focusView],
  );
  const admin = user.role === "admin";
  useEffect(() => {
    const sync = (event?: PopStateEvent) => {
      if (event) setFocusView(true);
      setSelected(new URLSearchParams(window.location.search).get("inbox"));
      setCreating(false);
    };
    sync();
    window.addEventListener("popstate", sync);
    return () => window.removeEventListener("popstate", sync);
  }, [requestedInbox]);
  function open(id: string | null) {
    setFocusView(true);
    const url = new URL(window.location.href);
    if (id) url.searchParams.set("inbox", id);
    else url.searchParams.delete("inbox");
    window.history.pushState(null, "", url);
    setSelected(id);
    setCreating(false);
    setVersion((v) => v + 1);
  }
  if (selected)
    return (
      <InboxDetail
        key={selected}
        id={selected}
        admin={admin}
        headingRef={headingRef}
        back={() => open(null)}
      />
    );
  if (admin && requestedConnection) return <ProviderWorkspace />;
  if (creating)
    return (
      <>
        <button className={styles.back} onClick={() => open(null)}>
          <ArrowLeft size={16} aria-hidden="true" />
          {t("Inboxes.all")}
        </button>
        <div className="intro">
          <h1 ref={headingRef} tabIndex={-1}>
            {t("Inboxes.createTitle")}
          </h1>
          <p>{t("Inboxes.createIntro")}</p>
        </div>
        <InboxForm
          onSaved={(inbox) => open(inbox.id)}
          onCancel={() => open(null)}
        />
      </>
    );
  return (
    <InboxList
      key={version}
      admin={admin}
      headingRef={headingRef}
      open={open}
      create={() => {
        setFocusView(true);
        setCreating(true);
      }}
    />
  );
}

function InboxList({
  admin,
  headingRef,
  open,
  create,
}: {
  admin: boolean;
  headingRef: Ref<HTMLHeadingElement>;
  open: (id: string) => void;
  create: () => void;
}) {
  const t = useTranslations();
  const [page, setPage] = useState<Page<Inbox> | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [version, setVersion] = useState(0);
  const [pending, setPending] = useState(false);
  useEffect(() => {
    let active = true;
    authRequest<Page<Inbox>>("/inboxes")
      .then((data) => {
        if (active) {
          setPage(data);
          setError(null);
        }
      })
      .catch((e) => {
        if (active) {
          setPage(null);
          setError(leaveOnExpired(e));
        }
      });
    return () => {
      active = false;
    };
  }, [version]);
  async function more() {
    if (!page?.next_cursor || pending) return;
    setPending(true);
    setError(null);
    try {
      const next = await authRequest<Page<Inbox>>(
        `/inboxes?cursor=${page.next_cursor}`,
      );
      setPage({ ...next, items: [...page.items, ...next.items] });
    } catch (e) {
      setError(leaveOnExpired(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <div className={styles.heading}>
        <div className="intro">
          <h1 ref={headingRef} tabIndex={-1}>
            {admin ? t("Inboxes.adminTitle") : t("Inboxes.memberTitle")}
          </h1>
          <p>{admin ? t("Inboxes.adminIntro") : t("Inboxes.memberIntro")}</p>
        </div>
        <div className={styles.actions}>
          <button
            className="secondary-button"
            disabled={pending}
            onClick={() => {
              setPage(null);
              setError(null);
              setVersion((v) => v + 1);
            }}
          >
            <RefreshCw size={16} aria-hidden="true" />
            {t("Common.refresh")}
          </button>
          {admin && (
            <button className="primary-button" onClick={create}>
              <Plus size={17} aria-hidden="true" />
              {t("Inboxes.create")}
            </button>
          )}
        </div>
      </div>
      {admin && (
        <section aria-label={t("Connections.title")}>
          <ProviderWorkspace
            embedded
            refreshVersion={version}
            onChanged={() => setVersion((value) => value + 1)}
          />
        </section>
      )}
      {admin && (
        <h2 className={styles.sectionHeading}>{t("Common.inboxes")}</h2>
      )}
      <Feedback message={error} />
      {!page && !error && <p role="status">{t("Inboxes.loading")}</p>}
      {page?.items.length === 0 && (
        <section className={styles.empty}>
          <InboxIcon size={30} aria-hidden="true" />
          <h2>{admin ? t("Inboxes.firstTitle") : t("Inboxes.noAccess")}</h2>
          <p>{admin ? t("Inboxes.firstHint") : t("Inboxes.askAdmin")}</p>
          {admin && (
            <button className="secondary-button" onClick={create}>
              {t("Inboxes.addAddress")}
            </button>
          )}
        </section>
      )}
      {!!page?.items.length && (
        <>
          <ul className={styles.list} aria-label={t("Common.inboxes")}>
            {page.items.map((inbox) => (
              <li key={inbox.id}>
                <button
                  onClick={() => open(inbox.id)}
                  className={styles.inboxRow}
                >
                  <span className={styles.identity}>
                    <strong>{inbox.name}</strong>
                    {inbox.name.trim().toLowerCase() !==
                      inbox.address.toLowerCase() && (
                      <span>{inbox.address}</span>
                    )}
                  </span>
                  <span className={styles.permission}>
                    {!inbox.active
                      ? t("Common.inactive")
                      : admin
                        ? t("Common.fullAccess")
                        : inbox.can_send
                          ? t("Common.readSend")
                          : t("Common.readOnly")}
                  </span>
                  <ChevronRight size={18} aria-hidden="true" />
                </button>
              </li>
            ))}
          </ul>
          <p className={styles.note}>{t("Inboxes.deliveryHint")}</p>
        </>
      )}
      {page?.next_cursor && (
        <button className="secondary-button" disabled={pending} onClick={more}>
          {pending ? t("Common.loading") : t("Inboxes.loadMore")}
        </button>
      )}
    </>
  );
}

function InboxForm({
  inbox,
  onSaved,
  onCancel,
  bound = false,
  compact = false,
}: {
  inbox?: Inbox;
  onSaved: (inbox: Inbox) => void;
  onCancel?: () => void;
  bound?: boolean;
  compact?: boolean;
}) {
  const t = useTranslations();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  const [fields, setFields] = useState<FieldErrors>({});
  const [success, setSuccess] = useState<
    | "Inboxes.settingsSaved"
    | "Inboxes.accessRemoved"
    | "Inboxes.accessSaved"
    | ""
  >("");
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError(null);
    setFields({});
    setSuccess("");
    try {
      const result = await authRequest<Inbox>(
        inbox ? `/admin/inboxes/${inbox.id}` : "/admin/inboxes",
        inbox ? "PATCH" : "POST",
        {
          name: data.get("name"),
          address: data.get("address"),
          active: inbox ? data.get("active") === "on" : true,
        },
      );
      onSaved(result);
      setSuccess("Inboxes.settingsSaved");
    } catch (e) {
      setError(leaveOnExpired(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
    } finally {
      setPending(false);
    }
  }
  return (
    <form
      noValidate
      className={`${styles.form} ${compact ? styles.compactForm : ""}`}
      onSubmit={save}
      aria-label={inbox ? t("Inboxes.settings") : t("Inboxes.create")}
    >
      <Feedback message={error} />
      {success && <p role="status">{t(success)}</p>}
      <Field
        name="name"
        label={t("Inboxes.name")}
        defaultValue={inbox?.name}
        error={fields.name}
        hint={compact ? undefined : t("Inboxes.nameHint")}
      />
      <Field
        name="address"
        label={t("Common.emailAddress")}
        type="email"
        defaultValue={inbox?.address}
        readOnly={bound}
        error={fields.address}
        hint={compact ? undefined : t("Inboxes.addressHint")}
      />
      {inbox && (
        <div>
          <label className={styles.check}>
            <input
              type="checkbox"
              name="active"
              defaultChecked={inbox.active}
            />
            {t("Inboxes.active")}
          </label>
          <p className={styles.note}>{t("Inboxes.deactivationHint")}</p>
        </div>
      )}
      <div className={styles.actions}>
        <button className="primary-button" disabled={pending}>
          {pending
            ? t("Common.saving")
            : inbox
              ? t("Inboxes.saveSettings")
              : t("Inboxes.create")}
        </button>
        {onCancel && (
          <button
            type="button"
            className="secondary-button"
            disabled={pending}
            onClick={onCancel}
          >
            {t("Common.cancel")}
          </button>
        )}
      </div>
    </form>
  );
}

function InboxDetail({
  id,
  admin,
  headingRef,
  back,
}: {
  id: string;
  admin: boolean;
  headingRef: Ref<HTMLHeadingElement>;
  back: () => void;
}) {
  const t = useTranslations();
  const [inbox, setInbox] = useState<Inbox | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [version, setVersion] = useState(0);
  const [tab, setTab] = useState<"overview" | "settings" | "access">(
    "overview",
  );
  useEffect(() => {
    let active = true;
    async function load() {
      try {
        const result = await authRequest<Inbox>(
          `/inboxes/${encodeURIComponent(id)}`,
        );
        if (active) {
          setInbox(result);
          setError(null);
        }
      } catch (e) {
        if (active) {
          setInbox(null);
          setError(leaveOnExpired(e));
        }
      }
    }
    void load();
    const refresh = () => {
      if (document.visibilityState === "visible") void load();
    };
    const timer = window.setInterval(refresh, 30_000);
    window.addEventListener("focus", refresh);
    return () => {
      active = false;
      window.clearInterval(timer);
      window.removeEventListener("focus", refresh);
    };
  }, [id, version]);
  return (
    <>
      <button className={styles.back} onClick={back}>
        <ArrowLeft size={16} aria-hidden="true" />
        {t("Inboxes.all")}
      </button>
      <Feedback message={error} />
      {error && (
        <button
          className="secondary-button"
          onClick={() => setVersion((v) => v + 1)}
        >
          {t("Common.retry")}
        </button>
      )}
      {!inbox && !error && <p role="status">{t("Inboxes.loadingDetail")}</p>}
      {inbox && (
        <>
          <div className="intro">
            <h1 ref={headingRef} tabIndex={-1} className={styles.address}>
              {inbox.name}
            </h1>
            {inbox.name.trim().toLowerCase() !==
              inbox.address.toLowerCase() && (
              <p className={styles.address}>{inbox.address}</p>
            )}
          </div>
          {admin && (
            <nav className={styles.tabs} aria-label={t("Inboxes.sections")}>
              {(["overview", "settings", "access"] as const).map((value) => (
                <button
                  key={value}
                  aria-current={tab === value ? "page" : undefined}
                  onClick={() => setTab(value)}
                >
                  {value === "overview"
                    ? t("Common.overview")
                    : value === "settings"
                      ? t("Common.settings")
                      : t("Common.access")}
                </button>
              ))}
            </nav>
          )}
          {tab === "overview" && (
            <InboxOverview
              inbox={inbox}
              admin={admin}
              manageAccess={() => setTab("access")}
            />
          )}
          {admin && tab === "settings" && (
            <InboxForm key={inbox.id} inbox={inbox} onSaved={setInbox} />
          )}
          {admin && tab === "access" && <InboxAccess id={id} />}
        </>
      )}
    </>
  );
}

async function allMembers(id: string): Promise<Member[]> {
  const members: Member[] = [];
  let cursor = "";
  do {
    const page = await authRequest<Page<Member>>(
      `/admin/inboxes/${id}/members?limit=100${cursor ? `&cursor=${cursor}` : ""}`,
    );
    members.push(...page.items);
    cursor = page.next_cursor ?? "";
  } while (cursor);
  return members;
}

export function InboxAccess({ id }: { id: string }) {
  const t = useTranslations();
  const statusRef = useRef<HTMLParagraphElement>(null);
  const [data, setData] = useState<{ users: User[]; members: Member[] } | null>(
    null,
  );
  const [error, setError] = useState<APIError | null>(null);
  const [success, setSuccess] = useState<
    | "Inboxes.settingsSaved"
    | "Inboxes.accessRemoved"
    | "Inboxes.accessSaved"
    | ""
  >("");
  useEffect(() => {
    if (success) statusRef.current?.focus();
  }, [success]);
  const [version, setVersion] = useState(0);
  const [pending, setPending] = useState(false);
  useEffect(() => {
    let active = true;
    Promise.all([
      authRequest<{ users: User[] }>("/admin/users"),
      allMembers(id),
    ])
      .then(([users, members]) => {
        if (active) {
          setData({ users: users.users, members });
          setError(null);
        }
      })
      .catch((e) => {
        if (active) {
          setData(null);
          setError(leaveOnExpired(e));
        }
      });
    return () => {
      active = false;
    };
  }, [id, version]);
  async function update(userID: string, canSend: boolean | null) {
    if (pending) return;
    setPending(true);
    setError(null);
    setSuccess("");
    try {
      await authRequest(
        `/admin/inboxes/${id}/members/${userID}`,
        canSend === null ? "DELETE" : "PUT",
        canSend === null ? undefined : { can_send: canSend },
      );
      const members = await allMembers(id);
      setData((current) => (current ? { ...current, members } : null));
      setSuccess(
        canSend === null ? "Inboxes.accessRemoved" : "Inboxes.accessSaved",
      );
    } catch (e) {
      setError(leaveOnExpired(e));
    } finally {
      setPending(false);
    }
  }
  const available =
    data?.users.filter(
      (user) =>
        user.active &&
        user.role === "member" &&
        !data.members.some((member) => member.user_id === user.id),
    ) ?? [];
  return (
    <section aria-labelledby="inbox-access-heading">
      <h2 id="inbox-access-heading">{t("Inboxes.whoHasAccess")}</h2>
      <p className={styles.note}>{t("Inboxes.accessHint")}</p>
      <Feedback message={error} />
      {success && (
        <p ref={statusRef} role="status" tabIndex={-1}>
          {t(success)}
        </p>
      )}
      {!data && !error && <p role="status">{t("Inboxes.loadingAccess")}</p>}
      {!data && error && (
        <button
          className="secondary-button"
          onClick={() => setVersion((v) => v + 1)}
        >
          {t("Common.retry")}
        </button>
      )}
      {data && (
        <>
          {available.length > 0 ? (
            <form
              noValidate
              className={styles.grant}
              onSubmit={(e) => {
                e.preventDefault();
                const form = new FormData(e.currentTarget);
                if (!form.get("user")) {
                  setError(
                    new APIError("Choose a member.", 400, {}, "invalid_member"),
                  );
                  return;
                }
                void update(
                  String(form.get("user")),
                  form.get("permission") === "send",
                );
              }}
            >
              <div className={styles.selectField}>
                <label htmlFor="inbox-member">{t("Common.teamMember")}</label>
                <select
                  id="inbox-member"
                  name="user"
                  required
                  disabled={pending}
                >
                  <option value="">{t("Inboxes.chooseMember")}</option>
                  {available.map((user) => (
                    <option key={user.id} value={user.id}>
                      {user.name} ({user.email})
                    </option>
                  ))}
                </select>
              </div>
              <div className={styles.selectField}>
                <label htmlFor="inbox-level">{t("Inboxes.accessLevel")}</label>
                <select id="inbox-level" name="permission" disabled={pending}>
                  <option value="read">{t("Common.readOnly")}</option>
                  <option value="send">{t("Common.readSend")}</option>
                </select>
              </div>
              <button className="primary-button" disabled={pending}>
                {pending ? t("Common.saving") : t("Inboxes.grant")}
              </button>
            </form>
          ) : (
            <p className={styles.note}>
              {data.users.some((u) => u.active && u.role === "member")
                ? t("Inboxes.allAssigned")
                : t("Inboxes.inviteHint")}
            </p>
          )}
          {data.users.length === 500 && (
            <p className={styles.note}>
              {t("Inboxes.memberLimit", { count: 500 })}
            </p>
          )}
          {data.members.length === 0 ? (
            <p className={styles.note}>{t("Inboxes.noMembers")}</p>
          ) : (
            <ul
              className={styles.members}
              aria-label={t("Inboxes.assignmentCount", {
                count: data.members.length,
              })}
            >
              {data.members.map((member) => (
                <MemberRow
                  key={member.user_id}
                  member={member}
                  pending={pending}
                  update={update}
                />
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  );
}

function MemberRow({
  member,
  pending,
  update,
}: {
  member: Member;
  pending: boolean;
  update: (id: string, canSend: boolean | null) => Promise<void>;
}) {
  const t = useTranslations();
  const [canSend, setCanSend] = useState(member.can_send);
  const [removing, setRemoving] = useState(false);
  const confirmRef = useRef<HTMLButtonElement>(null);
  const removeRef = useRef<HTMLButtonElement>(null);
  const removalStarted = useRef(false);
  useEffect(() => {
    if (removalStarted.current) {
      (removing ? confirmRef : removeRef).current?.focus();
    }
  }, [removing]);
  return (
    <li className={styles.member}>
      <span className={styles.identity}>
        <strong>{member.name}</strong>
        <span>{member.email}</span>
        {!member.active && <span>{t("Inboxes.suspended")}</span>}
      </span>
      {removing ? (
        <div className={styles.actions}>
          <span>{t("Inboxes.confirmRemoval")}</span>
          <button
            className="secondary-button"
            ref={confirmRef}
            disabled={pending}
            onClick={() => void update(member.user_id, null)}
          >
            {t("Inboxes.removeAccess")}
          </button>
          <button
            className="secondary-button"
            disabled={pending}
            onClick={() => setRemoving(false)}
          >
            {t("Common.cancel")}
          </button>
        </div>
      ) : (
        <div className={styles.actions}>
          <select
            aria-label={t("Inboxes.accessFor", { name: member.name })}
            value={canSend ? "send" : "read"}
            disabled={pending || !member.active}
            onChange={(e) => setCanSend(e.target.value === "send")}
          >
            <option value="read">{t("Common.readOnly")}</option>
            <option value="send">{t("Common.readSend")}</option>
          </select>
          <button
            className="secondary-button"
            disabled={pending || !member.active || canSend === member.can_send}
            onClick={() => void update(member.user_id, canSend)}
          >
            {t("Common.save")}
          </button>
          <button
            className="secondary-button"
            ref={removeRef}
            disabled={pending}
            aria-label={t("Inboxes.removeFor", { name: member.name })}
            onClick={() => {
              removalStarted.current = true;
              setRemoving(true);
            }}
          >
            {t("Common.remove")}
          </button>
        </div>
      )}
    </li>
  );
}

export function InboxSettings({
  id,
  onSaved,
  compact = false,
}: {
  id: string;
  onSaved: () => void;
  compact?: boolean;
}) {
  const t = useTranslations("Inboxes");
  const common = useTranslations("Common");
  const [inbox, setInbox] = useState<Inbox | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void authRequest<Inbox>(
      `/inboxes/${id}`,
      "GET",
      undefined,
      controller.signal,
    )
      .then(setInbox)
      .catch((e) => {
        if (!controller.signal.aborted) setError(leaveOnExpired(e));
      });
    return () => controller.abort();
  }, [id, version]);
  return (
    <>
      <Feedback message={error} />
      {error && (
        <button
          className="secondary-button"
          onClick={() => {
            setError(null);
            setVersion((v) => v + 1);
          }}
        >
          {common("retry")}
        </button>
      )}
      {!inbox && !error && <p role="status">{t("loadingDetail")}</p>}
      {inbox && (
        <InboxForm
          inbox={inbox}
          bound
          compact={compact}
          onSaved={(value) => {
            setInbox(value);
            onSaved();
          }}
        />
      )}
    </>
  );
}
