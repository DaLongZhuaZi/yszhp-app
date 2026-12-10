import { cpSync, existsSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const pdfjs = join(root, "node_modules", "pdfjs-dist");
const outIdx = process.argv.indexOf("--out");
const outDirName = outIdx >= 0 && process.argv[outIdx + 1] ? process.argv[outIdx + 1] : "dist";
const dist = join(root, outDirName);

for (const name of ["cmaps", "standard_fonts", "wasm", "iccs"]) {
  const src = join(pdfjs, name);
  const dest = join(dist, name);
  if (!existsSync(src)) {
    throw new Error(`copy-pdfjs-assets: missing ${src} (is pdfjs-dist installed?)`);
  }
  rmSync(dest, { recursive: true, force: true });
  cpSync(src, dest, { recursive: true });
  console.log(`copy-pdfjs-assets: ${name} -> ${outDirName}/${name}`);
}
