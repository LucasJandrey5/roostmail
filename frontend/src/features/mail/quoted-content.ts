// Fold only a trailing quotation. Text after a quote may be an inline answer.
// Forwarded material and quote-only messages remain visible in full.
const attribution =
  /^(?:On .+wrote:|Em .+escreveu:|Le .+écrit\s*:|El .+escribió:)$/i;
const forwarded =
  /(?:begin forwarded message|forwarded message|mensagem encaminhada|original message|mensagem original)/i;

export function splitTextQuote(text: string) {
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  let start = lines.length;
  while (
    start > 0 &&
    (!lines[start - 1].trim() || /^\s*>/.test(lines[start - 1]))
  )
    start--;
  if (!lines.slice(start).some((line) => /^\s*>/.test(line)))
    return { visible: text, quoted: "" };
  if (start === 0 || !attribution.test(lines[start - 1].trim()))
    return { visible: text, quoted: "" };
  start--;
  const visible = lines.slice(0, start).join("\n").trimEnd();
  if (!visible.trim() || forwarded.test(text))
    return { visible: text, quoted: "" };
  return { visible, quoted: lines.slice(start).join("\n") };
}

export function foldHTMLQuote(body: HTMLElement, reveal: boolean) {
  if (forwarded.test(body.textContent ?? "")) return false;
  const candidates = body.querySelectorAll<HTMLElement>(
    '.gmail_quote,.yahoo_quoted,blockquote[type="cite"],blockquote',
  );
  // Pathological nesting keeps the complete body rather than costly guessing.
  if (candidates.length > 100) return false;
  for (const quote of candidates) {
    const previous = quote.previousElementSibling;
    const marked = quote.matches(
      '.gmail_quote,.yahoo_quoted,blockquote[type="cite"]',
    );
    const attributed = attribution.test(previous?.textContent?.trim() ?? "");
    if (!marked && !attributed) continue;
    // New content after the citation, even in an outer wrapper, stays visible.
    let tail: Node = quote;
    let trailing = true;
    while (tail !== body) {
      for (let next = tail.nextSibling; next; next = next.nextSibling) {
        if (
          next.textContent?.trim() ||
          (next instanceof Element &&
            (next.matches("img") || next.querySelector("img")))
        )
          trailing = false;
      }
      if (!tail.parentNode) {
        trailing = false;
        break;
      }
      tail = tail.parentNode;
    }
    if (!trailing) continue;
    const clone = body.cloneNode(true) as HTMLElement;
    const index = Array.from(body.querySelectorAll("*")).indexOf(quote);
    const copy = clone.querySelectorAll("*")[index];
    if (attributed) copy.previousElementSibling?.remove();
    copy.remove();
    if (!clone.textContent?.trim() && !clone.querySelector("img[src]"))
      continue;
    if (!reveal) {
      if (attributed) previous?.remove();
      quote.remove();
    }
    return true;
  }
  return false;
}
