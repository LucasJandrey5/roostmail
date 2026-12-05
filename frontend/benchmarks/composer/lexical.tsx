import { $getRoot } from "lexical";
import { LexicalComposer } from "@lexical/react/LexicalComposer";
import { ContentEditable } from "@lexical/react/LexicalContentEditable";
import { RichTextPlugin } from "@lexical/react/LexicalRichTextPlugin";
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary";
import { HistoryPlugin } from "@lexical/react/LexicalHistoryPlugin";
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin";
import { LinkPlugin } from "@lexical/react/LexicalLinkPlugin";
import { ListPlugin } from "@lexical/react/LexicalListPlugin";
import { ListNode, ListItemNode } from "@lexical/list";
import { LinkNode } from "@lexical/link";
import { $generateHtmlFromNodes } from "@lexical/html";

export default function Candidate({
  onChange,
}: {
  onChange: (value: unknown) => void;
}) {
  return (
    <LexicalComposer
      initialConfig={{
        namespace: "benchmark",
        nodes: [ListNode, ListItemNode, LinkNode],
        onError: (error) => {
          throw error;
        },
      }}
    >
      <RichTextPlugin
        contentEditable={<ContentEditable />}
        ErrorBoundary={LexicalErrorBoundary}
      />
      <HistoryPlugin />
      <ListPlugin />
      <LinkPlugin />
      <OnChangePlugin
        onChange={(state, editor) =>
          state.read(() =>
            onChange({
              json: state.toJSON(),
              html: $generateHtmlFromNodes(editor),
              text: $getRoot().getTextContent(),
            }),
          )
        }
      />
    </LexicalComposer>
  );
}
