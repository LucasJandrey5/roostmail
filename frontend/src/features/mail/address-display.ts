// API addresses retain RFC quoting for parsing and replies. Only presentation
// removes the outer quotes and quoted-pair escapes from a single display name.
export function addressDisplay(value?: string | null) {
  const original = value?.trim() ?? "";
  const match = original.match(
    /^(?:"((?:[^"\\]|\\.)*)"|([^"@,;:<>]*?))\s*<([^<>]+)>$/,
  );
  if (!match) return { label: original, address: "", full: original };
  const name =
    match[1] !== undefined ? match[1].replace(/\\(.)/g, "$1") : match[2].trim();
  const address = match[3].trim();
  return {
    label: name || address,
    address,
    full: name ? `${name} <${address}>` : address,
  };
}

export function fullAddressDisplay(value: string) {
  return addressDisplay(value).full;
}

export function senderInitials(value: string) {
  const segments = new Intl.Segmenter(undefined, { granularity: "grapheme" });
  const normalized = value.normalize("NFC").trim();
  const local = normalized.includes("@")
    ? (normalized.split("@")[0] ?? normalized)
    : normalized;
  const words = local.match(/[\p{L}\p{N}]+/gu) ?? [];
  const letters = (word: string) =>
    Array.from(segments.segment(word), ({ segment }) => segment);
  if (words.length > 1 && !normalized.includes("@"))
    return `${letters(words[0]!)[0]}${letters(words.at(-1)!)[0]}`.toUpperCase();
  return letters(words[0] ?? "?")
    .slice(0, 2)
    .join("")
    .toUpperCase();
}

export function replyRecipients(replyTo: string[], from?: string | null) {
  const values = replyTo.length ? replyTo : from ? [from] : [];
  return values
    .map((value) => {
      const parsed = addressDisplay(value);
      if (parsed.address) return parsed.address;
      // An unsupported name/list must never be guessed into a recipient.
      return /^[^<>,;\s]+@[^<>,;\s]+$/.test(parsed.label) ? parsed.label : "";
    })
    .filter(Boolean)
    .join(", ");
}

export function replySubject(subject?: string | null) {
  const value = subject ?? "";
  return /^\s*re:/i.test(value)
    ? value.replace(/^\s*(?:re:\s*)+/i, "Re: ")
    : `Re: ${value}`;
}
