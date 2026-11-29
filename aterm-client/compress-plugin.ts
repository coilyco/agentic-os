// A gzip twin beside each text file the build writes, for a daemon to send when the
// browser accepts it (COI-4030, daemon half COI-4034). About 1 MB off a cold load.
import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { gzipSync } from "node:zlib";
import type { Plugin } from "vite";

const TEXT = /\.(js|css|html|json|svg|webmanifest|txt)$/;
// Below this a gzip header and a second request cost more than they save.
const SMALLEST = 1024;

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

export function gzipTwins(): Plugin {
  let outDir = "";
  return {
    name: "aterm-gzip-twins",
    apply: "build",
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir);
    },
    // After every other plugin, so the service worker it writes is compressed too.
    closeBundle: {
      order: "post",
      sequential: true,
      handler() {
        for (const path of walk(outDir)) {
          if (!TEXT.test(path)) continue;
          const bytes = readFileSync(path);
          if (bytes.length >= SMALLEST) writeFileSync(`${path}.gz`, gzipSync(bytes, { level: 9 }));
        }
      },
    },
  };
}
