// The views a seat's transcript is showing under their steps, so the side panel does not
// show the same view twice. A transcript that is not on screen shows none (COI-3854).
export const inline = $state<{ ids: Record<string, string[]> }>({ ids: {} });

export function showInline(session: string, ids: string[]): void {
  inline.ids[session] = ids;
}

export const isInline = (session: string, id: string): boolean => inline.ids[session]?.includes(id) ?? false;
