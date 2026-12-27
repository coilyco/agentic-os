/** The open seat's plain-terminal switch, shared by its menu row and its panel. */
export const plainTerminal = $state<{
  on: boolean;
  set: ((on: boolean) => void) | null;
}>({ on: false, set: null });
