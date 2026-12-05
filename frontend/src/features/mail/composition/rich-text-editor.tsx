"use client";

import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { Extension } from "@tiptap/core";
import { Plugin } from "@tiptap/pm/state";
import {
  bodyWithinLimit,
  plainDocument,
  richBody,
  richText,
  type RichBody,
} from "./rich-body";
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import type { JSONContent } from "@tiptap/core";
import { useTranslations } from "next-intl";
import {
  Bold,
  Italic,
  Underline,
  Link,
  List,
  ListOrdered,
  Undo2,
  Redo2,
} from "lucide-react";
import { allowedLink, editorExtensions } from "./editor-extensions";
import styles from "./rich-text-editor.module.css";

export type EditorSnapshot = {
  document: JSONContent;
  html: string;
  text: string;
};

export default function RichTextEditor({
  initialDocument,
  value,
  disabled = false,
  onChange,
}: {
  initialDocument?: JSONContent;
  value?: { body: string; body_document?: RichBody | null };
  disabled?: boolean;
  onChange: (snapshot: EditorSnapshot) => void;
}) {
  const t = useTranslations("ComposeEditor");
  const compose = useTranslations("Compose");
  const id = useId();
  const toolbar = useRef<HTMLDivElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const linkInput = useRef<HTMLInputElement>(null);
  const [limitError, setLimitError] = useState(false);
  const onChangeRef = useRef(onChange);
  useEffect(() => {
    onChangeRef.current = onChange;
  }, [onChange]);
  const [url, setUrl] = useState("");
  const [linkError, setLinkError] = useState(false);
  const [tabStop, setTabStop] = useState(0);
  const editor = useEditor({
    extensions: [
      ...editorExtensions(),
      Extension.create({
        name: "bodyLimits",
        addProseMirrorPlugins() {
          return [
            new Plugin({
              filterTransaction(transaction) {
                if (
                  transaction.docChanged &&
                  !bodyWithinLimit(richBody(transaction.doc.toJSON()))
                ) {
                  setLimitError(true);
                  return false;
                }
                if (transaction.docChanged) setLimitError(false);
                return true;
              },
            }),
          ];
        },
      }),
    ],
    content: value
      ? (value.body_document?.doc ?? plainDocument(value.body))
      : (initialDocument ?? plainDocument("")),
    editable: !disabled,
    immediatelyRender: false,
    editorProps: {
      attributes: {
        role: "textbox",
        "aria-multiline": "true",
        "aria-label": value ? compose("body") : t("body"),
        spellcheck: "true",
      },
      handleKeyDown: (_view, event) => {
        if (event.altKey && event.key === "F10") {
          toolbar.current
            ?.querySelector<HTMLButtonElement>('button[tabindex="0"]')
            ?.focus();
          return true;
        }
        return false;
      },
    },
    onCreate: ({ editor }) =>
      !value &&
      onChangeRef.current({
        document: editor.getJSON(),
        html: editor.getHTML(),
        text: richText(editor.getJSON()),
      }),
    onUpdate: ({ editor }) =>
      onChangeRef.current({
        document: editor.getJSON(),
        html: editor.getHTML(),
        text: richText(editor.getJSON()),
      }),
  });
  useEffect(() => {
    editor?.setEditable(!disabled, false);
    editor?.view.dom.setAttribute("aria-disabled", String(disabled));
  }, [editor, disabled]);
  const controlledText = value?.body;
  const controlledDocument = value?.body_document;
  useEffect(() => {
    if (!editor || controlledText === undefined) return;
    const doc = controlledDocument?.doc ?? plainDocument(controlledText);
    if (JSON.stringify(editor.getJSON()) !== JSON.stringify(doc))
      editor.commands.setContent(doc, { emitUpdate: false });
  }, [editor, controlledText, controlledDocument]);
  const state = useEditorState({
    editor,
    selector: ({ editor }) => ({
      bold: editor?.isActive("bold") ?? false,
      italic: editor?.isActive("italic") ?? false,
      underline: editor?.isActive("underline") ?? false,
      link: editor?.isActive("link") ?? false,
      bullet: editor?.isActive("bulletList") ?? false,
      ordered: editor?.isActive("orderedList") ?? false,
      undo: editor?.can().undo() ?? false,
      redo: editor?.can().redo() ?? false,
    }),
  });

  function toolbarKey(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      editor?.commands.focus();
      return;
    }
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const buttons = Array.from(
      toolbar.current?.querySelectorAll<HTMLButtonElement>("button") ?? [],
    );
    const current = buttons.indexOf(
      document.activeElement as HTMLButtonElement,
    );
    const next =
      event.key === "Home"
        ? 0
        : event.key === "End"
          ? buttons.length - 1
          : (current + (event.key === "ArrowRight" ? 1 : -1) + buttons.length) %
            buttons.length;
    setTabStop(next);
    buttons[next]?.focus();
  }

  function openLink() {
    if (disabled) return;
    setUrl(String(editor?.getAttributes("link").href ?? ""));
    setLinkError(false);
    dialog.current?.showModal();
    linkInput.current?.focus();
  }

  function closeLink() {
    dialog.current?.close();
    // Return focus to the initiating control; editor commands restore selection.
    toolbar.current?.querySelector<HTMLButtonElement>("[data-link]")?.focus();
  }

  const controls = [
    {
      label: t("bold"),
      icon: Bold,
      pressed: state?.bold,
    },
    {
      label: t("italic"),
      icon: Italic,
      pressed: state?.italic,
    },
    {
      label: t("underline"),
      icon: Underline,
      pressed: state?.underline,
    },
    { label: t("link"), icon: Link, pressed: state?.link },
    {
      label: t("bulletList"),
      icon: List,
      pressed: state?.bullet,
    },
    {
      label: t("orderedList"),
      icon: ListOrdered,
      pressed: state?.ordered,
    },
    {
      label: t("undo"),
      icon: Undo2,
      unavailable: !state?.undo,
    },
    {
      label: t("redo"),
      icon: Redo2,
      unavailable: !state?.redo,
    },
  ];

  return (
    <div
      className={styles.editor}
      data-composer-editor={value ? "" : undefined}
    >
      <div
        ref={toolbar}
        role="toolbar"
        aria-label={t("formatting")}
        aria-orientation="horizontal"
        className={styles.toolbar}
        onKeyDown={toolbarKey}
      >
        {controls.map(({ label, icon: Icon, pressed, unavailable }, index) => (
          <button
            key={label}
            type="button"
            title={label}
            aria-label={label}
            aria-pressed={pressed}
            disabled={disabled}
            aria-disabled={!editor || disabled || unavailable || undefined}
            tabIndex={tabStop === index ? 0 : -1}
            data-link={index === 3 ? "" : undefined}
            onFocus={() => setTabStop(index)}
            onClick={() => {
              if (!editor || disabled || unavailable) return;
              if (index === 3) {
                openLink();
                return;
              }
              const chain = editor.chain().focus();
              switch (index) {
                case 0:
                  chain.toggleBold().run();
                  break;
                case 1:
                  chain.toggleItalic().run();
                  break;
                case 2:
                  chain.toggleUnderline().run();
                  break;
                case 4:
                  chain.toggleBulletList().run();
                  break;
                case 5:
                  chain.toggleOrderedList().run();
                  break;
                case 6:
                  chain.undo().run();
                  break;
                case 7:
                  chain.redo().run();
                  break;
              }
            }}
          >
            <Icon size={18} aria-hidden="true" />
          </button>
        ))}
      </div>
      <EditorContent editor={editor} className={styles.content} />
      <p className={styles.help}>{t("keyboardHelp")}</p>
      {limitError && (
        <p role="alert" className={styles.limitError}>
          {t("limit")}
        </p>
      )}
      {createPortal(
        <dialog
          ref={dialog}
          aria-labelledby={`${id}-title`}
          className={styles.dialog}
          onCancel={(event) => {
            event.preventDefault();
            event.stopPropagation();
            closeLink();
          }}
        >
          <form
            onSubmit={(event) => {
              event.preventDefault();
              event.stopPropagation();
              if (disabled) {
                closeLink();
                return;
              }
              if (url && !allowedLink(url)) {
                setLinkError(true);
                linkInput.current?.focus();
                return;
              }
              const chain = editor?.chain().focus().extendMarkRange("link");
              if (url) chain?.setLink({ href: url }).run();
              else chain?.unsetLink().run();
              closeLink();
            }}
          >
            <h2 id={`${id}-title`}>{t("link")}</h2>
            <label htmlFor={`${id}-url`}>{t("url")}</label>
            <input
              ref={linkInput}
              id={`${id}-url`}
              type="text"
              inputMode="url"
              value={url}
              aria-invalid={linkError || undefined}
              aria-describedby={`${id}-hint`}
              onChange={(event) => {
                setUrl(event.target.value.trim());
                setLinkError(false);
              }}
            />
            <p id={`${id}-hint`} role={linkError ? "alert" : undefined}>
              {t(linkError ? "invalidUrl" : "urlHelp")}
            </p>
            <div className={styles.actions}>
              <button
                type="button"
                className="secondary-button"
                onClick={closeLink}
              >
                {t("cancel")}
              </button>
              <button type="submit" className="primary-button">
                {t("apply")}
              </button>
            </div>
          </form>
        </dialog>,
        document.body,
      )}
    </div>
  );
}
