import type { FsNode, SearchResultItem } from "../mygo";
import { compareLocaleNames, type WebDB } from "./db";

export interface SearchQuery {
  query: string;
  subject: string;
  onlyOffline: boolean;
  limit: number;
}

function prepare(nodes: FsNode[]) {
  return nodes.map((node) => ({
    node,
    text: `${node.name} ${node.path} ${node.subject} ${node.pinyinFull} ${node.pinyinAbbr}`.toLowerCase(),
  })).sort((a, b) => Number(b.node.isDir) - Number(a.node.isDir) ||
    a.node.path.length - b.node.path.length || compareLocaleNames(a.node.name, b.node.name));
}

export class LocalSearch {
  private generation = "";
  private prepared: ReturnType<typeof prepare> = [];

  constructor(private readonly db: WebDB) {}

  async run({ query, subject, onlyOffline, limit }: SearchQuery): Promise<SearchResultItem[]> {
    const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const filter = subject.trim();
    if (!tokens.length && !filter && !onlyOffline) return [];

    const snapshot = await this.db.readSearchSnapshot(this.generation);
    if (snapshot.nodes) {
      this.prepared = prepare(snapshot.nodes);
      this.generation = snapshot.generation;
    }
    const offline = onlyOffline
      ? new Set((await this.db.getCachedFiles()).filter((file) => file.tier === "offline").map((file) => file.remotePath))
      : null;

    const results: Array<SearchResultItem & { companionAvailable: boolean }> = [];
    for (const { node, text } of this.prepared) {
      if (filter && node.subject !== filter || offline && !offline.has(node.path) ||
          !tokens.every((token) => text.includes(token))) continue;
      results.push({ path: node.path, name: node.name, subject: node.subject, isDir: node.isDir,
        size: node.size, via: "like", source: "local", companionAvailable: Boolean(node.companionHas || node.companionPdfPath) });
      if (results.length >= (limit > 0 ? limit : 100)) break;
    }
    return results;
  }
}
