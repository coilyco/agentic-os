// The contract's host_name, checked before accounts is asked, which has the last word.
export const HOST_NAME_MAX = 64;

/** Why a host name would be refused, or null when it fits. */
export function hostNameProblem(name: string): string | null {
  const length = [...name].length;
  if (length === 0) return "A host name needs at least one character.";
  if (length > HOST_NAME_MAX) return `A host name is at most ${HOST_NAME_MAX} characters.`;
  if (/\p{Cc}/u.test(name)) return "A host name cannot hold control characters.";
  if (name.trim() !== name) return "A host name cannot start or end with a space.";
  return null;
}
