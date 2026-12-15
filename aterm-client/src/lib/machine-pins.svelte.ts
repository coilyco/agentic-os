import type { MachineRow } from "./machine-rows";
import { flipMachinePin, loadMachinePins, storeMachinePins } from "./machine-pins";

/** This device's pinned machines (COI-5139), read once and kept until flipped. */
export const machinePins = $state<{ list: string[] }>({ list: loadMachinePins() });

export function toggleMachinePin(row: MachineRow): void {
  machinePins.list = flipMachinePin(row, machinePins.list);
  storeMachinePins(machinePins.list);
}
