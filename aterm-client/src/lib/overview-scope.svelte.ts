import { loadAll, storeAll } from "./overview-scope";

/** Whether this device lists every seat on the Seats page, or the pinned ones. */
export const scope = $state({ all: loadAll() });

export function setShowAll(all: boolean): void {
  scope.all = all;
  storeAll(all);
}
