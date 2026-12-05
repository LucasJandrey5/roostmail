import { readFile } from "node:fs/promises";
import { parse, TYPE } from "@formatjs/icu-messageformat-parser";

function flatten(value, prefix = "") {
  return Object.fromEntries(
    Object.entries(value).flatMap(([key, entry]) => {
      const path = prefix ? `${prefix}.${key}` : key;
      return typeof entry === "string"
        ? [[path, entry]]
        : Object.entries(flatten(entry, path));
    }),
  );
}
function signature(nodes, args = new Set()) {
  for (const node of nodes) {
    if (
      [
        TYPE.argument,
        TYPE.number,
        TYPE.date,
        TYPE.time,
        TYPE.select,
        TYPE.plural,
        TYPE.tag,
      ].includes(node.type)
    ) {
      args.add(`${node.value}:${node.type}:${node.pluralType ?? ""}`);
    }
    if (node.options)
      for (const option of Object.values(node.options))
        signature(option.value, args);
    if (node.children) signature(node.children, args);
  }
  return [...args].sort().join(",");
}
const catalogs = await Promise.all(
  ["en", "pt-BR"].map(async (locale) => ({
    locale,
    messages: flatten(
      JSON.parse(
        await readFile(
          new URL(`../messages/${locale}.json`, import.meta.url),
          "utf8",
        ),
      ),
    ),
  })),
);
const base = catalogs[0].messages;
let failed = false;
for (const { locale, messages } of catalogs) {
  for (const key of new Set([...Object.keys(base), ...Object.keys(messages)])) {
    try {
      if (!(key in messages)) throw new Error("missing message");
      if (!(key in base)) throw new Error("extra message");
      if (!messages[key].trim()) throw new Error("empty message");
      if (signature(parse(base[key])) !== signature(parse(messages[key])))
        throw new Error("incompatible ICU arguments");
    } catch (error) {
      console.error(`${locale}:${key}: ${error.message}`);
      failed = true;
    }
  }
}
if (failed) process.exitCode = 1;
else
  console.log(
    `Translation checks passed: ${Object.keys(base).length} messages in ${catalogs.length} locales.`,
  );
