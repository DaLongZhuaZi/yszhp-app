// Copy pdf.js runtime assets (CJK cmaps + standard fonts) from
// node_modules into dist/ so the packaged app serves them offline.
// pdf.js loads these on demand via cMapUrl / standardFontDataUrl;
// they are NOT bundled by vite (only the worker is, via the `?url`
// import in src/pages/pdf-reader.ts). No CDN is involved anywhere.
//
// Run by `bun run build:web` after `vite build`. Idempotent: existing
// dist/cmaps and dist/standard_fonts are replaced wholesale.
import { cpSync, existsSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const pdfjs = join(root, "node_modules", "pdfjs-dist");
const dist = join(root, "dist");

for (const name of ["cmaps", "standard_fonts"]) {
  const src = join(pdfjs, name);
  const dest = join(dist, name);
  if (!existsSync(src)) {
    throw new Error(`copy-pdfjs-assets: missing ${src} (is pdfjs-dist installed?)`);
  }
  rmSync(dest, { recursive: true, force: true });
  cpSync(src, dest, { recursive: true });
  console.log(`copy-pdfjs-assets: ${name} -> dist/${name}`);
}
