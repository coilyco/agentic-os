// A viewer left in the transcript or composer sits under the seat's header.
// Moving a node drops the focus the viewer gave Close, so it is given back.
export function toBody(node: HTMLElement): () => void {
  document.body.append(node);
  queueMicrotask(() => node.querySelector<HTMLElement>(".close")?.focus());
  return () => node.remove();
}
