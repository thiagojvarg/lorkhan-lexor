/**
 * Faithful TypeScript port of internal/textutil (StripHTML + counters).
 *
 * The editor footer must report the exact same word/character statistics the
 * backend stores on save, so this mirrors Go semantics precisely: block tags
 * become newlines (both opening and closing), scripts/styles are dropped,
 * known entities are decoded and whitespace follows unicode.IsSpace.
 */

const BLOCK_TAGS = new Set([
  "p", "div", "br", "hr", "li",
  "h1", "h2", "h3", "h4", "h5", "h6",
  "blockquote", "pre", "tr", "section", "article", "header", "footer",
  "figure", "figcaption", "ul", "ol", "table",
]);

type ParsedTag = { name: string; end: number; selfClosing: boolean };

/** Bytes Go's unicode.IsSpace accepts for the 0-255 range used in tag scans. */
function isSpaceByte(c: number): boolean {
  return (
    c === 9 || c === 10 || c === 11 || c === 12 || c === 13 || c === 32 ||
    c === 0x85 || c === 0xa0
  );
}

/** Go unicode.IsSpace over a code point (CountWords semantics). */
function isGoSpace(cp: number): boolean {
  return isSpaceByte(cp);
}

/** Mirrors textutil.parseTag. `end` is -1 for unterminated tags. */
function parseTag(s: string, i: number): ParsedTag {
  let j = i + 1;
  if (j < s.length && (s[j] === "/" || s[j] === "!" || s[j] === "?")) j++;
  const start = j;
  while (j < s.length) {
    const c = s.charCodeAt(j);
    if (s[j] === ">" || s[j] === "/" || isSpaceByte(c)) break;
    j++;
  }
  const name = s.slice(start, j);

  let quote = "";
  while (j < s.length) {
    const c = s[j];
    if (quote) {
      if (c === quote) quote = "";
      j++;
      continue;
    }
    if (c === "'" || c === '"') {
      quote = c;
      j++;
      continue;
    }
    if (c === ">") {
      const trimmed = s.slice(i + 1, j).trim();
      return { name, end: j + 1, selfClosing: trimmed.endsWith("/") };
    }
    j++;
  }
  return { name, end: -1, selfClosing: false };
}

/** Mirrors textutil.decodeEntity (null = not decodable). */
function decodeEntity(entity: string): string | null {
  switch (entity) {
    case "amp": return "&";
    case "lt": return "<";
    case "gt": return ">";
    case "quot": return "\"";
    case "apos":
    case "#39": return "'";
    case "nbsp": return " ";
    case "ndash": return "–";
    case "mdash": return "—";
    case "hellip": return "…";
  }
  const hex = /^#x([0-9a-fA-F]+)$/.exec(entity);
  if (hex) {
    const n = Number.parseInt(hex[1], 16);
    if (n > 0 && n <= 0x10ffff) return String.fromCodePoint(n);
    return null;
  }
  const dec = /^#([0-9]+)$/.exec(entity);
  if (dec) {
    const n = Number.parseInt(dec[1], 10);
    if (n > 0 && n <= 0x10ffff) return String.fromCodePoint(n);
  }
  return null;
}

function decodeEntities(s: string): string {
  if (!s.includes("&")) return s;
  let out = "";
  let i = 0;
  while (i < s.length) {
    const c = s[i];
    if (c !== "&") {
      out += c;
      i++;
      continue;
    }
    const end = s.indexOf(";", i);
    if (end < 0 || end - i > 10) {
      out += c;
      i++;
      continue;
    }
    const decoded = decodeEntity(s.slice(i + 1, end));
    if (decoded !== null) {
      out += decoded;
      i = end + 1;
      continue;
    }
    out += c;
    i++;
  }
  return out;
}

/** Removes markup exactly like textutil.StripHTML. */
export function stripHtml(html: string): string {
  let out = "";
  let i = 0;
  while (i < html.length) {
    const c = html[i];
    if (c !== "<") {
      out += c;
      i++;
      continue;
    }
    if (html.startsWith("<!--", i)) {
      const end = html.indexOf("-->", i);
      if (end < 0) break;
      i = end + 3;
      continue;
    }
    if (html.startsWith("<!", i) || html.startsWith("<?", i)) {
      const end = html.indexOf(">", i);
      if (end < 0) break;
      i = end + 1;
      continue;
    }
    const tag = parseTag(html, i);
    if (tag.end < 0) {
      out += html.slice(i);
      break;
    }
    i = tag.end;
    const name = tag.name.toLowerCase();
    if (name === "script" || name === "style") {
      if (tag.selfClosing) continue;
      const idx = html.slice(i).toLowerCase().indexOf("</" + name);
      if (idx < 0) break;
      const gt = html.indexOf(">", i + idx);
      if (gt < 0) break;
      i = gt + 1;
      continue;
    }
    if (BLOCK_TAGS.has(name)) out += "\n";
  }
  return decodeEntities(out);
}

/** Whitespace-delimited word runs (textutil.CountWords). */
export function countWords(plain: string): number {
  let words = 0;
  let inWord = false;
  for (const ch of plain) {
    if (isGoSpace(ch.codePointAt(0) ?? 32)) {
      inWord = false;
      continue;
    }
    if (!inWord) {
      words++;
      inWord = true;
    }
  }
  return words;
}

/** Code-point count, including spaces (textutil.CountCharacters). */
export function countCharacters(plain: string): number {
  let n = 0;
  for (const _ of plain) n++;
  return n;
}
