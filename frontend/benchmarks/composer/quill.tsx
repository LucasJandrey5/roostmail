import { useEffect, useRef } from "react";
import Quill from "quill/core";
import Bold from "quill/formats/bold";
import Italic from "quill/formats/italic";
import Underline from "quill/formats/underline";
import Link from "quill/formats/link";
import List from "quill/formats/list";
import "quill/dist/quill.core.css";

Quill.register({
  "formats/bold": Bold,
  "formats/italic": Italic,
  "formats/underline": Underline,
  "formats/link": Link,
  "formats/list": List,
});

export default function Candidate({
  onChange,
}: {
  onChange: (value: unknown) => void;
}) {
  const host = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const root = document.createElement("div");
    host.current!.append(root);
    const editor = new Quill(root, {
      modules: { toolbar: false, history: {} },
    });
    const update = () =>
      onChange({
        json: editor.getContents(),
        html: editor.getSemanticHTML(),
        text: editor.getText(),
      });
    editor.on("text-change", update);
    return () => {
      editor.off("text-change", update);
      root.remove();
    };
  }, [onChange]);
  return <div ref={host} />;
}
