// The field's half of the enrollment code. The daemon ignores case and the dash.
// tooling-aterm-client references/passkey.md, "The code field".

export const CODE_LENGTH = 8;
/** The placeholder. The daemon's alphabet has no 0, 1, o, l or i. */
export const CODE_SHAPE = "abcd-2345";

const bare = (typed: string): string => typed.toLowerCase().replace(/[^a-z0-9]/g, "");

/** What is typed, as printed. A typed dash after four characters stays for Backspace. */
export function formatEnrollCode(typed: string): string {
  const chars = bare(typed).slice(0, CODE_LENGTH);
  if (chars.length > 4) return `${chars.slice(0, 4)}-${chars.slice(4)}`;
  return chars.length === 4 && /-\s*$/.test(typed) ? `${chars}-` : chars;
}

/** A short code would spend one of the daemon's five tries. */
export const enrollCodeComplete = (typed: string): boolean => bare(typed).length === CODE_LENGTH;

/** The caret's place in `formatted`, when it sat after `typedBefore`. */
export function caretAfter(typedBefore: string, formatted: string): number {
  let left = bare(typedBefore).length;
  if (left === 0) return 0;
  for (let index = 0; index < formatted.length; index++) {
    // A dash the person just typed sits before the caret, not after it.
    if (formatted[index] !== "-" && --left === 0) return index + 1 + (/-\s*$/.test(typedBefore) && formatted[index + 1] === "-" ? 1 : 0);
  }
  return formatted.length;
}
