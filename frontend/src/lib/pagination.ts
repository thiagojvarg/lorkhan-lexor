/**
 * A4 pagination for the chapter editor.
 *
 * The editable root (`.page-stack`) holds one or more `.a4-page` children.
 * Chapter content is stored as plain blocks (no page wrappers): pages are a
 * presentation detail, so saving always strips them back out.
 */

const BLOCK_TAGS = new Set([
  "P", "DIV", "H1", "H2", "H3", "H4", "H5", "H6",
  "BLOCKQUOTE", "UL", "OL", "LI", "PRE", "HR",
  "FIGURE", "TABLE", "SECTION", "ARTICLE",
]);

export type CaretPos = {
  block: Element;
  textOffset: number;
};

function isBlock(node: Node): boolean {
  return node.nodeType === Node.ELEMENT_NODE && BLOCK_TAGS.has((node as HTMLElement).tagName);
}

function isPage(node: Node): boolean {
  return node.nodeType === Node.ELEMENT_NODE && (node as HTMLElement).classList.contains("a4-page");
}

/** Parses chapter HTML into detached top-level block elements. */
import { sanitizeHtml } from "./sanitize";

export function parseBlocks(html: string): Node[] {
  const template = document.createElement("template");
  template.innerHTML = sanitizeHtml(html || "");
  const blocks: Node[] = [];
  let inline: Node[] = [];

  const flushInline = () => {
    if (inline.length === 0) return;
    const p = document.createElement("p");
    for (const node of inline) p.appendChild(node);
    blocks.push(p);
    inline = [];
  };

  for (const node of Array.from(template.content.childNodes)) {
    if (node.nodeType === Node.TEXT_NODE && !(node.textContent || "").trim()) continue;
    if (isBlock(node)) {
      flushInline();
      blocks.push(node);
    } else {
      inline.push(node);
    }
  }
  flushInline();

  if (blocks.length === 0) blocks.push(emptyParagraph());
  return blocks;
}

function emptyParagraph(): HTMLElement {
  const p = document.createElement("p");
  p.appendChild(document.createElement("br"));
  return p;
}

/** Collects the current top-level blocks living inside the page stack. */
export function collectBlocks(stack: HTMLElement): Node[] {
  const blocks: Node[] = [];
  for (const page of Array.from(stack.querySelectorAll(".a4-page"))) {
    for (const child of Array.from(page.childNodes)) {
      if (child.nodeType === Node.TEXT_NODE && !(child.textContent || "").trim()) continue;
      blocks.push(child);
    }
  }
  if (blocks.length === 0) blocks.push(emptyParagraph());
  return blocks;
}

function nodeHtml(node: Node): string {
  if (node.nodeType === Node.ELEMENT_NODE) return (node as HTMLElement).outerHTML;
  const holder = document.createElement("div");
  holder.appendChild(node.cloneNode(true));
  return holder.innerHTML;
}

/** The save format: plain block HTML without any page wrappers. */
export function getBlocksHtml(stack: HTMLElement): string {
  return collectBlocks(stack).map(nodeHtml).join("");
}

/** Usable content height of one A4 page (total height minus padding). */
function pageContentHeight(page: HTMLElement): number {
  const style = getComputedStyle(page);
  const padTop = parseFloat(style.paddingTop) || 0;
  const padBottom = parseFloat(style.paddingBottom) || 0;
  const rect = page.getBoundingClientRect();
  const height = rect.height || page.offsetHeight || page.clientHeight;
  return height - padTop - padBottom;
}

/** Height of a single block including its vertical margins. */
function blockHeight(node: Node): number {
  if (node.nodeType !== Node.ELEMENT_NODE) return 0;
  const el = node as HTMLElement;
  const style = getComputedStyle(el);
  return el.offsetHeight + (parseFloat(style.marginTop) || 0) + (parseFloat(style.marginBottom) || 0);
}

function createPage(stack: HTMLElement): HTMLElement {
  const page = document.createElement("div");
  page.className = "a4-page";
  if (stack.dataset.placeholder) page.dataset.placeholder = stack.dataset.placeholder;
  stack.appendChild(page);
  return page;
}

/**
 * Rebuilds the page stack from the given blocks, filling each A4 page until
 * the content height is reached. Blocks are moved, never cloned, so DOM node
 * references (and therefore caret restoration) stay valid.
 *
 * Every block is measured once in a single batched pass (all appends first,
 * then one read pass) and the pages are filled with plain arithmetic.
 * Re-measuring the whole page after each insertion forces a synchronous
 * layout per block, which froze the editor on long chapters.
 */
export function paginate(stack: HTMLElement, blocks: Node[]): void {
  const source = blocks.length > 0 ? blocks : [emptyParagraph()];
  stack.textContent = "";
  const first = createPage(stack);

  for (const block of source) first.appendChild(block);
  const heights = source.map(blockHeight);
  let maxContent = pageContentHeight(first);
  if (!Number.isFinite(maxContent) || maxContent <= 0) maxContent = 900;

  let page = first;
  let used = 0;
  for (let i = 0; i < source.length; i++) {
    if (page.children.length > 0 && used + heights[i] > maxContent) {
      page = createPage(stack);
      used = 0;
    }
    page.appendChild(source[i]);
    used += heights[i];
    if (page.children.length === 1 && heights[i] > maxContent) {
      // A single block taller than A4 (e.g. a big image) cannot be split:
      // let the page grow instead of clipping its content.
      page.style.height = "auto";
    }
  }
  if (stack.querySelectorAll(".a4-page").length === 0) {
    createPage(stack);
  }
  updateEmptyState(stack);
}

/** Toggles the placeholder class used by the first empty page. */
export function updateEmptyState(stack: HTMLElement): void {
  const empty = (stack.textContent || "").trim() === "";
  stack.classList.toggle("is-empty", empty);
}

function topLevelBlock(stack: HTMLElement, node: Node): Element | null {
  let current: Node | null = node;
  while (current) {
    const parent: Node | null = current.parentNode;
    if (parent && (parent === stack || isPage(parent))) return current as Element;
    current = parent;
  }
  return null;
}

/** Captures the caret as a block reference plus a plain text offset. */
export function extractCaret(stack: HTMLElement): CaretPos | null {
  const selection = document.getSelection();
  if (!selection || selection.rangeCount === 0) return null;
  const range = selection.getRangeAt(0);
  if (!stack.contains(range.startContainer)) return null;
  const block = topLevelBlock(stack, range.startContainer);
  if (!block) return null;

  const before = document.createRange();
  before.selectNodeContents(block);
  try {
    before.setEnd(range.startContainer, range.startOffset);
  } catch {
    return { block, textOffset: 0 };
  }
  return { block, textOffset: before.toString().length };
}

type TextPosition = { node: Node; offset: number };

function locate(root: Node, offset: number): TextPosition {
  let remaining = offset;
  let fallback: TextPosition | null = null;
  let found: TextPosition | null = null;

  const walk = (node: Node): void => {
    if (found) return;
    if (node.nodeType === Node.TEXT_NODE) {
      const length = (node.textContent || "").length;
      if (remaining <= length) {
        found = { node, offset: remaining };
        return;
      }
      remaining -= length;
      fallback = { node, offset: length };
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    for (const child of Array.from(node.childNodes)) {
      walk(child);
      if (found) return;
    }
    if (node === root && !fallback) fallback = { node: root, offset: root.childNodes.length };
  };

  walk(root);
  return found ?? fallback ?? { node: root, offset: 0 };
}

/**
 * Restores a caret captured before pagination. When no position is given the
 * call is a no-op, so loading a chapter never steals the focus.
 */
export function restoreCaret(stack: HTMLElement, position: CaretPos | null): void {
  if (!position || !position.block.isConnected) return;
  const target = locate(position.block, position.textOffset);
  const selection = document.getSelection();
  if (!selection) return;
  const range = document.createRange();
  try {
    range.setStart(target.node, target.offset);
    range.collapse(true);
  } catch {
    range.selectNodeContents(position.block);
    range.collapse(false);
  }
  selection.removeAllRanges();
  selection.addRange(range);
  stack.focus({ preventScroll: true });
}
