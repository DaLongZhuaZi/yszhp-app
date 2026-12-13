import { readFileSync, writeFileSync } from "node:fs";
import { parseMygoConfig } from "./release-meta.mjs";

const { version } = parseMygoConfig(readFileSync("mygo.config.ts", "utf8"));
const metadata = `VIProductVersion "${version}.0"
VIFileVersion "${version}.0"
VIAddVersionKey "ProductName" "云上资料库"
VIAddVersionKey "FileDescription" "云上资料库安装程序"
VIAddVersionKey "ProductVersion" "${version}"
VIAddVersionKey "FileVersion" "${version}"
VIAddVersionKey "LegalCopyright" "© 云上资料库"
`;
writeFileSync("scripts/windows-brand.nsh", "\uFEFF" + metadata);
