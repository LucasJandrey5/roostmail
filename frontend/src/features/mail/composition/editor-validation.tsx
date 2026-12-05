"use client";

import dynamic from "next/dynamic";
import { useState } from "react";
import { useTranslations } from "next-intl";
import type { JSONContent } from "@tiptap/core";
import type { EditorSnapshot } from "./rich-text-editor";
import styles from "./editor-validation.module.css";

const Editor = dynamic(() => import("./rich-text-editor"));

export default function EditorValidation() {
  const t = useTranslations("EditorValidation");
  const [open, setOpen] = useState(false);
  const [snapshot, setSnapshot] = useState<EditorSnapshot>();
  const [saved, setSaved] = useState<JSONContent>();
  const [generation, setGeneration] = useState(0);
  return (
    <main className={styles.page}>
      <h1>{t("title")}</h1>
      <p>{t("description")}</p>
      {!open ? (
        <button className="primary-button" onClick={() => setOpen(true)}>
          {t("open")}
        </button>
      ) : (
        <>
          <Editor
            key={generation}
            initialDocument={saved}
            onChange={setSnapshot}
          />
          <div className={styles.actions}>
            <button
              type="button"
              className="secondary-button"
              disabled={!snapshot}
              onClick={() => setSaved(structuredClone(snapshot!.document))}
            >
              {t("snapshot")}
            </button>
            <button
              type="button"
              className="secondary-button"
              disabled={!saved}
              onClick={() => setGeneration((value) => value + 1)}
            >
              {t("restore")}
            </button>
          </div>
          <p role="status">{t(saved ? "snapshotReady" : "memoryOnly")}</p>
          <details>
            <summary>{t("output")}</summary>
            <label>
              {t("html")}
              <textarea readOnly value={snapshot?.html ?? ""} rows={5} />
            </label>
            <label>
              {t("text")}
              <textarea readOnly value={snapshot?.text ?? ""} rows={4} />
            </label>
            <label>
              {t("json")}
              <textarea
                readOnly
                value={snapshot ? JSON.stringify(snapshot.document) : ""}
                rows={5}
              />
            </label>
          </details>
        </>
      )}
    </main>
  );
}
