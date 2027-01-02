// COI-6454 prototype, not for merge: `?rows=a|b|c` picks a seat-row layout to view.
// It lets one build render each option for the design page. The build that follows
// Kai's pick replaces this file.
export type RowsVariant = "" | "a" | "b" | "c";

export const rowsVariant = (): RowsVariant => {
  if (typeof location === "undefined") return "";
  const asked = new URLSearchParams(location.search).get("rows");
  return asked === "a" || asked === "b" || asked === "c" ? asked : "";
};

if (typeof document !== "undefined") document.documentElement.dataset.rows = rowsVariant();

/** Every option reads "Eager Griffin", though the roster mixes hyphens and spaces. */
export const shownName = (identity: string): string => (rowsVariant() ? identity.replace(/-/g, " ") : identity);
