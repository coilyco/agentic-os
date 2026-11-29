// A build stamp in the top left of every screen until v1, so a screenshot names its build
// (COI-4028). Set this to false to take it away.
export const SHOW_BUILD_STAMP = true;

/** "client sha // daemon version", or the client's alone with no daemon to ask. */
export function stampText(build: string, daemon: string | undefined): string {
  return daemon ? `${build} // ${daemon}` : build;
}
