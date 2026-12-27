import { flipOpen, loadOpen, storeOpen } from "./seat-fold";

/** The machines whose accordion is open. A machine not here is folded. */
export const folds = $state({ open: loadOpen() });

export const foldOpen = (machine: string): boolean => folds.open.includes(machine);

export function toggleFold(machine: string): void {
  folds.open = flipOpen(machine, folds.open);
  storeOpen(folds.open);
}
