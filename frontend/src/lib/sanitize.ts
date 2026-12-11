/**
 * Renders chapter HTML safely. Chapter content comes from the local editor,
 * but project files can be imported from anywhere, so anything reaching
 * dangerouslySetInnerHTML goes through this allow list first.
 *
 * Remote images (http/https) are never loaded: fetching them would leak the
 * reader's IP address and reading times to an external server, breaking the
 * promise that Lexor works 100% locally. Links may still point anywhere.
 */

const ALLOWED_TAGS = new Set([
  "P", "BR", "STRONG", "B", "EM", "I", "U", "S", "SPAN", "DIV",
  "H1", "H2", "H3", "H4", "BLOCKQUOTE", "UL", "OL", "LI",
  "A", "IMG", "HR", "FIGURE", "FIGCAPTION", "CODE", "PRE",
]);

const ALLOWED_ATTRS: Record<string, Set<string>> = {
  A: new Set(["href"]),
  IMG: new Set(["src", "alt"]),
};

function safeUrl(value: string): string | null {
  const trimmed = value.trim();
  const url = trimmed.toLowerCase();
  if (url.startsWith("//")) return null;
  if (url.startsWith("https://") || url.startsWith("http://") || url.startsWith("mailto:")) {
    return trimmed;
  }
  if (url.startsWith("#") || url.startsWith("/")) return trimmed;
  return null;
}

/** Image sources are restricted to local references; remote URLs are dropped. */
function safeImgSrc(value: string): string | null {
  const trimmed = value.trim();
  // URL parsers strip tabs/newlines and turn "\" into "/", so "/\host" or
  // "/<tab>/host" resolve as protocol-relative remote URLs. Check the
  // normalized form so those variants cannot slip through as "local" paths.
  const normalized = trimmed.replace(/[\t\n\r]/g, "").replace(/\\/g, "/").toLowerCase();
  if (normalized.startsWith("//")) return null;
  if (normalized.startsWith("#") || normalized.startsWith("/")) return trimmed;
  return null;
}

function sanitizeNode(node: Node): Node | null {
  if (node.nodeType === Node.TEXT_NODE) return document.createTextNode(node.textContent || "");
  if (node.nodeType !== Node.ELEMENT_NODE) return null;

  const source = node as HTMLElement;
  const tag = source.tagName.toUpperCase();
  if (!ALLOWED_TAGS.has(tag)) {
    // Unknown elements keep their textual content only.
    const fragment = document.createDocumentFragment();
    for (const child of Array.from(source.childNodes)) {
      const clean = sanitizeNode(child);
      if (clean) fragment.appendChild(clean);
    }
    return fragment;
  }

  const clean = document.createElement(tag);
  const allowed = ALLOWED_ATTRS[tag];
  if (allowed) {
    for (const name of allowed) {
      const value = source.getAttribute(name);
      if (!value) continue;
      const url = name === "src" ? safeImgSrc(value) : safeUrl(value);
      if (url) clean.setAttribute(name, url);
    }
    if (tag === "A") clean.setAttribute("rel", "noopener noreferrer");
  }
  for (const child of Array.from(source.childNodes)) {
    const cleanChild = sanitizeNode(child);
    if (cleanChild) clean.appendChild(cleanChild);
  }
  return clean;
}

/** Extracts plain text from HTML, used for bookmark excerpts. */
export function htmlToText(html: string): string {
  const template = document.createElement("template");
  template.innerHTML = html;
  for (const br of template.content.querySelectorAll("br")) {
    br.replaceWith("\n");
  }
  return (template.content.textContent || "").replace(/\s+/g, " ").trim();
}

/** Returns a safe HTML string for rendering inside the app. */
export function sanitizeHtml(html: string): string {
  if (!html) return "";
  const template = document.createElement("template");
  template.innerHTML = html;
  const fragment = document.createDocumentFragment();
  for (const child of Array.from(template.content.childNodes)) {
    const clean = sanitizeNode(child);
    if (clean) fragment.appendChild(clean);
  }
  const holder = document.createElement("div");
  holder.appendChild(fragment);
  return holder.innerHTML;
}
