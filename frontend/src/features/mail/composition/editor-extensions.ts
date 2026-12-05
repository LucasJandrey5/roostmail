import Document from "@tiptap/extension-document";
import Paragraph from "@tiptap/extension-paragraph";
import Text from "@tiptap/extension-text";
import Bold from "@tiptap/extension-bold";
import Italic from "@tiptap/extension-italic";
import Underline from "@tiptap/extension-underline";
import Link from "@tiptap/extension-link";
import { BulletList, OrderedList, ListItem } from "@tiptap/extension-list";
import History from "@tiptap/extension-history";
import HardBreak from "@tiptap/extension-hard-break";

export function allowedLink(value: string): boolean {
  try {
    const url = new URL(value);
    if (
      new TextEncoder().encode(value).length > 2048 ||
      /[\s\p{Cc}]/u.test(value)
    )
      return false;
    if (["https:", "http:"].includes(url.protocol))
      return (
        /^https?:\/\//i.test(value) &&
        !!url.hostname &&
        !url.username &&
        !url.password
      );
    return (
      url.protocol === "mailto:" &&
      !!url.pathname &&
      !/[\\]|%0[ad]/i.test(value)
    );
  } catch {
    return false;
  }
}

// Shared by production composition, the isolated proof and bundle measurement.
// Go validates this schema independently before saving and rendering email HTML.
export function editorExtensions() {
  return [
    Document,
    Paragraph,
    Text,
    Bold,
    Italic,
    Underline,
    BulletList,
    OrderedList.extend({
      addAttributes() {
        return {
          ...this.parent?.(),
          type: { default: null, parseHTML: () => null },
          start: {
            default: 1,
            parseHTML: (element: HTMLElement) => {
              const value = Number(element.getAttribute("start") ?? 1);
              return Number.isInteger(value) && value >= 1 && value <= 999999
                ? value
                : 1;
            },
          },
        };
      },
    }),
    ListItem,
    History,
    HardBreak,
    Link.extend({
      addAttributes() {
        return {
          ...this.parent?.(),
          target: { default: null, parseHTML: () => null },
          rel: {
            default: "noopener noreferrer",
            parseHTML: () => "noopener noreferrer",
          },
          class: { default: null, parseHTML: () => null },
          title: { default: null, parseHTML: () => null },
        };
      },
    }).configure({
      openOnClick: false,
      autolink: false,
      linkOnPaste: false,
      isAllowedUri: allowedLink,
      HTMLAttributes: { target: null, rel: "noopener noreferrer" },
    }),
  ];
}
