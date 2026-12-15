// A QR code as one SVG path, so no markup is injected. Dark modules only, with the
// four-module quiet zone a scanner needs.
import qrcode from "qrcode-generator";

const QUIET = 4;

export interface QrShape {
  /** Modules per side, quiet zone included. */
  size: number;
  path: string;
}

export function qrShape(text: string): QrShape {
  const code = qrcode(0, "M");
  code.addData(text);
  code.make();
  const count = code.getModuleCount();
  let path = "";
  for (let row = 0; row < count; row++) {
    for (let column = 0; column < count; column++) {
      if (code.isDark(row, column)) path += `M${column + QUIET} ${row + QUIET}h1v1h-1z`;
    }
  }
  return { size: count + QUIET * 2, path };
}
