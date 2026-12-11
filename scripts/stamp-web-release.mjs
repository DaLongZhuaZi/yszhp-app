import { createHash } from "node:crypto";
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const dist = process.argv[2] ?? "dist-web";
const entry = join(dist, "index.html");
const shell = readFileSync(entry, "utf8");
if (!shell.includes("</head>")) throw new Error("Web build does not contain an HTML head");
const hash = createHash("sha256").update(shell);
for (const file of readdirSync(join(dist, "assets")).sort()) {
  hash.update(file).update(readFileSync(join(dist, "assets", file)));
}
const build = hash.digest("hex").slice(0, 24);
const publishedAt = new Date().toISOString();
writeFileSync(entry, shell.replace("</head>", `  <meta name="yszhp-web-build" content="${build}">\n</head>`));
writeFileSync(join(dist, "web-version.json"), JSON.stringify({ build, publishedAt }) + "\n");
console.log("Web build " + build);
