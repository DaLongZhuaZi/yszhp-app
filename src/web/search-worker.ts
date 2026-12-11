import { WebDB } from "./db";
import { LocalSearch, type SearchQuery } from "./local-search";

const db = new WebDB();
const search = new LocalSearch(db);
// 串行更新 Worker 的搜索缓存，确保先前请求不会回写过期世代。
let queue = Promise.resolve();
self.addEventListener("message", (event: MessageEvent<{ id: number; query: SearchQuery }>) => {
  const { id, query } = event.data;
  queue = queue.then(async () => {
    try {
      if (!(await db.usesPersistentStorage())) throw new Error("搜索索引存储不可用");
      self.postMessage({ id, results: await search.run(query) });
    } catch {
      self.postMessage({ id, error: true });
    }
  });
});
