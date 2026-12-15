// The brand stylesheet a page frame carries. A srcdoc frame has no address to link and
// its policy blocks a linked sheet, so the client inlines the palette and the controls.
// The palette stays in app.css, where the OS chrome reads it.

// Tokens that mean something only to the app's own shell.
const SHELL_ONLY = /^--(ansi-|safe-|stamp-row|top-clear|bottom-clear|gutter|seat-mark)/;

function declarations(css: string, opening: string): Record<string, string> {
  const at = css.indexOf(opening);
  if (at < 0) return {};
  const body = css.slice(at + opening.length, css.indexOf("\n}", at)).replace(/\/\*[\s\S]*?\*\//g, "");
  const kept: Record<string, string> = {};
  for (const [, name, value] of body.matchAll(/(--[\w-]+|color-scheme)\s*:\s*([^;]+);/g)) {
    if (!SHELL_ONLY.test(name!)) kept[name!] = value!.trim();
  }
  return kept;
}

/** app.css's dark and light tokens, the light laid over the dark as the cascade does. */
export function tokenMaps(appCss: string): { dark: Record<string, string>; light: Record<string, string> } {
  const dark = declarations(appCss, ":root {");
  return { dark, light: { ...dark, ...declarations(appCss, ':root[data-theme="light"] {') } };
}

const block = (tokens: Record<string, string>) => Object.entries(tokens).map(([name, value]) => `${name}:${value}`).join(";");

/** app.css's dark and light colour tokens, and fonts, without the shell's own. */
export function tokenSheet(appCss: string): string {
  const { dark, light } = tokenMaps(appCss);
  const lightOnly = Object.fromEntries(Object.entries(light).filter(([name, value]) => dark[name] !== value));
  return `:root{${block(dark)}}:root[data-theme="light"]{${block(lightOnly)}}`;
}

/** The sheet a page frame carries: the tokens, then the controls. */
export function brandSheet(appCss: string, controlsCss: string): string {
  return `${tokenSheet(appCss)}\n${controlsCss}`;
}

const POLICY = /<meta http-equiv="Content-Security-Policy"[^>]*>/;

/** The document with `sheet` after its policy, so the page's own rules win a tie. */
export function brandedDocument(doc: string, sheet: string, theme: "light" | "dark"): string {
  const meta = POLICY.exec(doc);
  if (!meta) return doc;
  const at = meta.index + meta[0].length;
  const styled = `${doc.slice(0, at)}<style data-th-brand>${sheet}</style>${doc.slice(at)}`;
  return theme === "light" ? styled.replace(/<html(?![^>]*\bdata-theme=)/i, '<html data-theme="light"') : styled;
}
