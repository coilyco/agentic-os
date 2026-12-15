// Machines pinned on the overview (COI-5139). Per device, like the shrunk sidebar
// (COI-4717): nothing here is a default for anyone, so a machine is pinned only by a
// person's own choice.
import { daemonOf, daemonsOf, type MachineRow } from "./machine-rows";
import { machineKey } from "./machine-seats";

const KEY = "aterm.pinned-machines.v1";

const names = (value: unknown): string[] => (Array.isArray(value) ? value.filter((each): each is string => typeof each === "string") : []);

export function parseMachinePins(text: string | null): string[] {
  try {
    return names(JSON.parse(text ?? "null"));
  } catch {
    return [];
  }
}

export function loadMachinePins(): string[] {
  try {
    return parseMachinePins(localStorage.getItem(KEY));
  } catch {
    return [];
  }
}

export function storeMachinePins(pinned: readonly string[]): void {
  try {
    if (pinned.length) localStorage.setItem(KEY, JSON.stringify(pinned));
    else localStorage.removeItem(KEY);
  } catch {
    // A device that refuses storage keeps the pins until the page reloads.
  }
}

/** Every name a machine goes by, so a route that comes or goes does not lose its pin. */
export function machineIdents(row: MachineRow): string[] {
  const daemons = daemonsOf(row).flatMap((daemon) => [daemon.host, ...daemon.also]).map(daemonOf);
  return [...new Set([...row.ids, ...daemons].filter((ident): ident is string => !!ident))];
}

export const isMachinePinned = (row: MachineRow, pinned: readonly string[]): boolean => machineIdents(row).some((ident) => pinned.includes(ident));

/** The pins after a person flips one machine. Unpinning drops every name it went by. */
export function flipMachinePin(row: MachineRow, pinned: readonly string[]): string[] {
  const idents = machineIdents(row);
  return isMachinePinned(row, pinned) ? pinned.filter((each) => !idents.includes(each)) : [...pinned, ...idents.filter((ident) => !pinned.includes(ident))];
}

export interface MachineSection {
  row: MachineRow;
  key: string;
  /** The machine this page is attached to, whose seats are the page's own. */
  attached: boolean;
  pinned: boolean;
  /** Open and not foldable: pinned, or the attached machine while none is. */
  expanded: boolean;
}

/** Pinned machines first and open, the rest fold. See "Pin a machine" in features.md. */
export function machineSections(rows: readonly MachineRow[], attached: string | null, pinned: readonly string[], answering: (row: MachineRow) => boolean): MachineSection[] {
  const listed = rows
    .map((row) => ({ row, key: machineKey(row), attached: row.ids.includes(attached ?? ""), pinned: isMachinePinned(row, pinned) }))
    .filter((each) => each.attached || each.pinned || answering(each.row));
  const anyPinned = listed.some((each) => each.pinned);
  return listed
    .map((each) => ({ ...each, expanded: each.pinned || (each.attached && !anyPinned) }))
    .sort((a, b) => Number(b.expanded) - Number(a.expanded) || Number(b.attached) - Number(a.attached) || a.row.label.localeCompare(b.row.label) || a.key.localeCompare(b.key));
}

/** False while this is the only machine, so the overview stays one flat page. */
export const hasOtherMachines = (sections: readonly MachineSection[]): boolean => sections.some((each) => !each.attached);
