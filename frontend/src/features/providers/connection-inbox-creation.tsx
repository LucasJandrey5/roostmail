"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import Link from "next/link";
import { Plus } from "lucide-react";
import {
  APIError,
  authRequest,
  leaveOnExpired,
  type FieldErrors,
} from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";
import { Feedback, Field } from "@/features/auth/auth-forms";
import type { Connection } from "./api";
import styles from "./providers.module.css";

export function ConnectionInboxCreation({
  connection,
}: {
  connection: Connection;
}) {
  const t = useTranslations("Inboxes");
  const common = useTranslations("Common");
  const searchParams = useSearchParams();
  const [creating, setCreating] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  const [fields, setFields] = useState<FieldErrors>({});
  const [created, setCreated] = useState<components["schemas"]["Inbox"] | null>(
    null,
  );
  const trigger = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const busy = useRef(false);
  const restoreFocus = useRef(false);
  const available = connection.status === "connected";
  useEffect(() => {
    if (creating) form.current?.querySelector("input")?.focus();
  }, [creating]);
  useEffect(() => {
    if (!pending && !creating && restoreFocus.current) {
      trigger.current?.focus();
      restoreFocus.current = false;
    }
  }, [pending, creating]);
  function close() {
    restoreFocus.current = true;
    setCreating(false);
    setError(null);
    setFields({});
    trigger.current?.focus();
  }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy.current || !available) return;
    busy.current = true;
    setPending(true);
    setError(null);
    setFields({});
    const data = new FormData(event.currentTarget);
    try {
      const inbox = await authRequest<components["schemas"]["Inbox"]>(
        "/admin/inboxes",
        "POST",
        {
          connection_id: connection.id,
          name: data.get("name"),
          address: data.get("address"),
        },
      );
      setCreated(inbox);
      close();
    } catch (e) {
      setError(leaveOnExpired(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
    } finally {
      busy.current = false;
      setPending(false);
    }
  }
  const query = new URLSearchParams(searchParams.toString());
  query.delete("connection");
  if (created) query.set("inbox", created.id);
  return (
    <section className={styles.tabPanel} aria-label={t("create")}>
      <button
        ref={trigger}
        type="button"
        className="primary-button"
        disabled={!available || pending}
        aria-expanded={creating}
        onClick={() => {
          setCreated(null);
          if (creating) close();
          else setCreating(true);
        }}
      >
        <Plus size={17} aria-hidden="true" />
        {t("create")}
      </button>
      {!available && <p>{t("connectionRequired")}</p>}
      {created && (
        <p role="status">
          {t("createdForConnection", { name: connection.name })}{" "}
          <Link href={`/settings?${query}`}>{t("openCreated")}</Link>
        </p>
      )}
      {creating && (
        <form ref={form} onSubmit={save} noValidate aria-label={t("create")}>
          <p className={styles.inboxCreationHint}>
            {t("createForConnection", {
              name: connection.name,
              provider:
                connection.provider === "hostinger" ? "Hostinger" : "Resend",
            })}
          </p>
          <Feedback message={error} />
          <fieldset disabled={pending} className={styles.inboxFields}>
            <Field name="name" label={t("name")} error={fields.name} />
            <Field
              name="address"
              type="email"
              label={common("emailAddress")}
              error={fields.address}
            />
            <div className={styles.actions}>
              <button
                className="primary-button"
                disabled={!available || pending}
              >
                {pending ? common("saving") : t("create")}
              </button>
              <button
                type="button"
                className="secondary-button"
                onClick={close}
              >
                {common("cancel")}
              </button>
            </div>
          </fieldset>
        </form>
      )}
    </section>
  );
}
