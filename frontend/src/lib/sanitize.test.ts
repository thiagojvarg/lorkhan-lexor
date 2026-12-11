import { describe, expect, it } from "vitest";
import { sanitizeHtml } from "./sanitize";

function imgSrc(html: string): string | null {
  const template = document.createElement("template");
  template.innerHTML = html;
  return template.content.querySelector("img")?.getAttribute("src") ?? null;
}

describe("safeImgSrc vía sanitizeHtml", () => {
  it.each([
    ["https://example.com/image.png", "https://example.com/image.png"],
    ["http://example.com/image.png", "http://example.com/image.png"],
    ["//example.com/image.png", "protocol-relative"],
    ["/\\example.com/image.png", "barra invertida simple"],
    ["\\\\example.com\\image.png", "barra invertida doble"],
    ["/\\\t/example.com/image.png", "barra invertida + tabulación"],
    ["/\t/example.com/image.png", "tabulación entre barras"],
  ])("rechaza %s (%s)", (src) => {
    const out = imgSrc(sanitizeHtml(`<img src="${src}">`));
    expect(out).toBeNull();
    expect(sanitizeHtml(`<img src="${src}">`)).not.toContain("example.com");
  });

  it.each([
    "/assets/image.png",
    "#imagen",
  ])("permite %s", (src) => {
    expect(imgSrc(sanitizeHtml(`<img src="${src}">`))).toBe(src);
  });
});

describe("política de enlaces externos sin cambios", () => {
  it.each(["https://example.com", "http://example.com", "mailto:a@b.c"])(
    "conserva href externo %s",
    (href) => {
      const out = sanitizeHtml(`<a href="${href}">x</a>`);
      expect(out).toContain(`href="${href}"`);
      expect(out).toContain('rel="noopener noreferrer"');
    },
  );

  it("rechaza href protocol-relative", () => {
    expect(sanitizeHtml(`<a href="//example.com">x</a>`)).not.toContain("example.com");
  });
});
