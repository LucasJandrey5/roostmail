import type { JSONContent } from "@tiptap/core";
import type { components } from "@/lib/api/schema";

export type RichBody = components["schemas"]["MailRichDocument"];

// Shared with the Go renderer's text contract. Markup is generated only in Go.
export function richText(node: JSONContent): string {
  const parts = (node.content ?? []).map(richText);
  switch (node.type) {
    case "doc":
      return parts.join("\n\n");
    case "paragraph":
      return parts.join("");
    case "listItem":
      return parts.join("\n");
    case "bulletList":
    case "orderedList":
      return parts
        .map(
          (part, i) =>
            (node.type === "orderedList"
              ? `${(node.attrs?.start ?? 1) + i}. `
              : "- ") + part.replaceAll("\n", "\n  "),
        )
        .join("\n");
    case "hardBreak":
      return "\n";
    case "text":
      return node.text ?? "";
    default:
      return "";
  }
}
export function plainDocument(text: string): JSONContent {
  // Preserve legacy line endings and text exactly until the user edits it.
  return {
    type: "doc",
    content: text.split("\n\n").map((paragraph) => ({
      type: "paragraph",
      content: paragraph
        ? paragraph
            .split("\n")
            .flatMap((line, i) => [
              ...(i ? [{ type: "hardBreak" }] : []),
              ...(line ? [{ type: "text", text: line }] : []),
            ])
        : [],
    })),
  };
}
export function richBody(doc: JSONContent): RichBody {
  // The editor has the same restricted schema as MailRichNode. This cast keeps
  // Tiptap's generic extension types out of the generated transport contract.
  return { version: 1, doc: doc as RichBody["doc"] };
}
export function bodyWithinLimit(body: RichBody): boolean {
  const bytes = new TextEncoder();
  let count = 0;
  function bounded(node: JSONContent, depth: number): boolean {
    return (
      ++count <= 2048 &&
      depth <= 12 &&
      (node.content ?? []).every((child) => bounded(child, depth + 1))
    );
  }
  return (
    bounded(body.doc, 0) &&
    bytes.encode(richText(body.doc)).length <= 49152 &&
    bytes.encode(JSON.stringify(body)).length <= 262144
  );
}
