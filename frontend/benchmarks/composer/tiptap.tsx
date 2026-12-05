import { EditorContent, useEditor } from "@tiptap/react";
import { editorExtensions } from "../../src/features/mail/composition/editor-extensions";

export default function Candidate({
  onChange,
}: {
  onChange: (value: unknown) => void;
}) {
  const editor = useEditor({
    extensions: editorExtensions(),
    immediatelyRender: false,
    onUpdate: ({ editor }) =>
      onChange({
        json: editor.getJSON(),
        html: editor.getHTML(),
        text: editor.getText(),
      }),
  });
  return <EditorContent editor={editor} />;
}
