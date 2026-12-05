import { build } from "esbuild";
import { gzipSync, brotliCompressSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import { readFile } from "node:fs/promises";

const directory = fileURLToPath(new URL(".", import.meta.url));
const rows = [];
for (const name of ["tiptap", "lexical", "quill"]) {
  const result = await build({
    absWorkingDir: directory,
    entryPoints: [`${name}.tsx`],
    bundle: true,
    minify: true,
    format: "esm",
    platform: "browser",
    target: "es2022",
    jsx: "automatic",
    write: false,
    outfile: "candidate.js",
    metafile: true,
    define: { "process.env.NODE_ENV": '"production"' },
    external: ["react", "react-dom", "react/jsx-runtime", "react-dom/client"],
  });
  const outputs = result.outputFiles.map((file) => ({
    type: file.path.endsWith(".css") ? "css" : "js",
    bytes: file.contents.length,
    gzip_bytes: gzipSync(file.contents).length,
    brotli_bytes: brotliCompressSync(file.contents).length,
  }));
  rows.push({
    candidate: name,
    outputs,
    totals: outputs.reduce(
      (sum, file) => ({
        bytes: sum.bytes + file.bytes,
        gzip_bytes: sum.gzip_bytes + file.gzip_bytes,
        brotli_bytes: sum.brotli_bytes + file.brotli_bytes,
      }),
      { bytes: 0, gzip_bytes: 0, brotli_bytes: 0 },
    ),
    bundled_modules: Object.keys(result.metafile.inputs).length,
  });
}
const dependencies = JSON.parse(
  await readFile(new URL("package.json", import.meta.url), "utf8"),
).devDependencies;
const tiptap = JSON.parse(
  await readFile(new URL("../../package.json", import.meta.url), "utf8"),
).dependencies["@tiptap/react"];
console.log(
  JSON.stringify(
    {
      node: process.version,
      versions: {
        tiptap,
        lexical: dependencies.lexical,
        quill: dependencies.quill,
        esbuild: dependencies.esbuild,
      },
      method:
        "Minified ES2022 ESM; React external and identical; editor, lists, links, history, JSON/HTML/text output included; no product toolbar; Quill core CSS included; not a Next.js route transfer measurement.",
      candidates: rows,
    },
    null,
    2,
  ),
);
