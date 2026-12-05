import createDOMPurify from "dompurify";
import { foldHTMLQuote } from "./quoted-content";

function imageURL(value: string | null) {
  if (!value) return null;
  if (
    /^data:image\/(?:png|gif|jpe?g|webp|avif);base64,[a-z\d+/=\s]+$/i.test(
      value,
    )
  )
    return value;
  try {
    const url = new URL(value);
    if (
      !["http:", "https:"].includes(url.protocol) ||
      url.username ||
      url.password ||
      url.origin === window.location.origin
    )
      return null;
    return url.href;
  } catch {
    return null;
  }
}

// CSS stays inside the opaque frame. Resource loading is restricted to explicit
// image elements; author CSS cannot import styles/fonts or issue URL requests.
function cleanDeclarations(style: CSSStyleDeclaration) {
  for (const name of Array.from(style)) {
    const value = style.getPropertyValue(name);
    if (
      name.startsWith("--") ||
      /url\s*\(|image-set\s*\(|var\s*\(|expression\s*\(|-moz-binding|behavior/i.test(
        value,
      )
    )
      style.removeProperty(name);
  }
  return style.cssText;
}
function cleanStylesheet(source: string) {
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(source);
  const rules = (list: CSSRuleList): string =>
    Array.from(list)
      .map((rule) => {
        if (rule instanceof CSSStyleRule)
          return `${rule.selectorText}{${cleanDeclarations(rule.style)}}`;
        if (rule instanceof CSSMediaRule)
          return `@media ${rule.conditionText}{${rules(rule.cssRules)}}`;
        if (rule instanceof CSSSupportsRule)
          return `@supports ${rule.conditionText}{${rules(rule.cssRules)}}`;
        return "";
      })
      .join("\n");
  return rules(sheet.cssRules);
}

export function prepareHTML(
  html: string,
  language: string,
  imageUnavailable: string,
  revealQuotes = false,
) {
  const purifier = createDOMPurify(window);
  if (!purifier.isSupported) throw new Error("HTML sanitization unavailable");
  purifier.addHook("afterSanitizeAttributes", (node) => {
    if (node instanceof HTMLElement && node.hasAttribute("style")) {
      const cleaned = cleanDeclarations(node.style);
      if (cleaned) node.setAttribute("style", cleaned);
      else node.removeAttribute("style");
    }
    if (node.nodeName === "IMG") {
      const src = imageURL(node.getAttribute("src"));
      if (src) node.setAttribute("src", src);
      else node.removeAttribute("src");
      node.setAttribute("referrerpolicy", "no-referrer");
    }
    if (node.nodeName !== "A") return;
    try {
      const url = new URL(node.getAttribute("href") ?? "");
      if (
        !["https:", "http:", "mailto:"].includes(url.protocol) ||
        url.username ||
        url.password
      )
        throw new Error("Unsupported link");
      node.setAttribute("href", url.href);
      node.setAttribute("target", "_blank");
      node.setAttribute("rel", "noopener noreferrer");
      node.setAttribute("referrerpolicy", "no-referrer");
    } catch {
      node.removeAttribute("href");
    }
  });
  const root = purifier.sanitize(html, {
    ALLOWED_TAGS: [
      "html",
      "head",
      "body",
      "style",
      "p",
      "div",
      "span",
      "br",
      "hr",
      "b",
      "strong",
      "i",
      "em",
      "u",
      "s",
      "small",
      "sub",
      "sup",
      "blockquote",
      "pre",
      "code",
      "ul",
      "ol",
      "li",
      "dl",
      "dt",
      "dd",
      "h1",
      "h2",
      "h3",
      "h4",
      "h5",
      "h6",
      "table",
      "caption",
      "thead",
      "tbody",
      "tfoot",
      "tr",
      "th",
      "td",
      "a",
      "img",
      "center",
      "font",
    ],
    ALLOWED_ATTR: [
      "href",
      "title",
      "colspan",
      "rowspan",
      "dir",
      "lang",
      "style",
      "class",
      "id",
      "src",
      "alt",
      "width",
      "height",
      "align",
      "valign",
      "bgcolor",
      "color",
      "face",
      "size",
      "border",
      "cellpadding",
      "cellspacing",
      "role",
    ],
    // Retain this passive quotation marker only on blockquotes.
    ADD_ATTR: (name, tag) => name === "type" && tag === "blockquote",
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: true,
    WHOLE_DOCUMENT: true,
    RETURN_DOM: true,
  });
  if (!root) throw new Error("HTML sanitization unavailable");
  const body = root.querySelector("body");
  if (!body) throw new Error("HTML sanitization unavailable");
  root.querySelectorAll("style").forEach((node) => {
    node.textContent = cleanStylesheet(node.textContent ?? "").replace(
      /</g,
      "\\3c ",
    );
  });
  const authorStyles = Array.from(
    root.querySelectorAll("style"),
    (node) => node.outerHTML,
  ).join("\n");
  body.querySelectorAll("style").forEach((node) => node.remove());
  const hasQuotedContent = foldHTMLQuote(body, revealQuotes);
  const textTree = body.cloneNode(true) as HTMLElement;
  textTree
    .querySelectorAll("br,p,div,li,blockquote,pre,tr,h1,h2,h3,h4,h5,h6")
    .forEach((node) => node.after(document.createTextNode("\n")));
  textTree
    .querySelectorAll("td,th")
    .forEach((node) => node.after(document.createTextNode("\t")));
  const text = (textTree.textContent ?? "").trim();
  const hasReadableContent = Boolean(text || body.querySelector("img[src]"));
  body.querySelectorAll("img:not([src])").forEach((image) => {
    const fallback = document.createElement("span");
    fallback.setAttribute("data-roostmail-image-fallback", "");
    const alt = image.getAttribute("alt")?.trim();
    fallback.textContent = alt
      ? `${imageUnavailable}: ${alt}`
      : imageUnavailable;
    image.replaceWith(fallback);
  });
  // The label enters the application-owned script as a string, never markup.
  const imageLabel = JSON.stringify(imageUnavailable).replace(/</g, "\\u003c");
  const token = crypto.randomUUID();
  const nonce = crypto.randomUUID();
  const lang = language === "pt-BR" ? "pt-BR" : "en";
  return {
    hasQuotedContent,
    text,
    hasReadableContent,
    hasContent: Boolean(
      hasReadableContent ||
      body.querySelector("[data-roostmail-image-fallback]"),
    ),
    token,
    document: `<!doctype html><html lang="${lang}"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-${nonce}'; style-src 'unsafe-inline'; img-src https: http: data:; media-src 'none'; font-src 'none'; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"><meta name="referrer" content="no-referrer"><meta name="viewport" content="width=device-width,initial-scale=1"><style>
html{color-scheme:light;color:#202020;background:#fff}body{margin:0;padding:16px;font:16px/1.65 system-ui,sans-serif;overflow-wrap:anywhere}*{box-sizing:border-box}img,table{max-width:100%}img{height:auto;object-fit:contain}pre{white-space:pre-wrap}a[href]:focus-visible{outline:2px solid currentColor;outline-offset:3px}
[data-roostmail-image-fallback]{display:inline-block;padding:6px 10px;margin:4px 0;border:1px solid #ddd;border-radius:4px;background:#f7f7f7;color:#686868;font:13px/1.5 system-ui,sans-serif;overflow-wrap:anywhere}
</style>${authorStyles}</head>${body.outerHTML}<script nonce="${nonce}">
(()=>{
  let scheduled=false;
  const report=()=>{
    scheduled=false;
    const body=document.body;
    const bounds=body.getBoundingClientRect();
    const bottomMargin=Math.max(0,parseFloat(getComputedStyle(body).marginBottom)||0);
    const height=Math.ceil(Math.max(document.documentElement.offsetHeight,bounds.bottom+scrollY+bottomMargin,bounds.top+scrollY+body.scrollHeight));
    const readable=${Boolean(text)}||Array.from(document.images).some(image=>image.naturalWidth>0);
    parent.postMessage({type:'roostmail:body-size',token:'${token}',height,ready:document.readyState==='complete',readable},'*');
  };
  const queue=()=>{if(!scheduled){scheduled=true;requestAnimationFrame(report)}};
  const unavailable=(image)=>{
    const fallback=document.createElement('span');
    fallback.setAttribute('data-roostmail-image-fallback','');
    const alt=image.getAttribute('alt')?.trim();
    fallback.textContent=${imageLabel}+(alt?': '+alt:'');
    image.replaceWith(fallback);
    queue();
  };
  document.querySelectorAll('img').forEach(image=>{
    image.addEventListener('error',()=>unavailable(image),{once:true});
    if(image.complete&&!image.naturalWidth) unavailable(image);
  });
  const observer=new ResizeObserver(queue);
  observer.observe(document.body);
  observer.observe(document.documentElement);
  addEventListener('load',queue);
  addEventListener('resize',queue);
  queue();
})()
</script></html>`,
  };
}
