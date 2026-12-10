const BLOCK_BYTES = 1024 * 1024;

export function strongDownloadETag(value: string | null): string {
  return value && /^"[^"]*"$/.test(value) ? value : "";
}

export function downloadRange(response: Response, offset: number, validator: string): number | null {
  if (response.status !== 206 || offset === 0 || !validator ||
      strongDownloadETag(response.headers.get("ETag")) !== validator) return null;
  const match = /^bytes (\d+)-(\d+)\/(\d+)$/.exec(response.headers.get("Content-Range") ?? "");
  if (!match) return null;
  const start = Number(match[1]), end = Number(match[2]), total = Number(match[3]);
  if (![start, end, total].every(Number.isSafeInteger) || start !== offset || end < start || end !== total - 1) return null;
  return total;
}

/** 每次提交至多一 MiB。提交成功前不报告该块已落盘。 */
export async function writeDownloadStream(
  body: ReadableStream<Uint8Array> | null, offset: number, total: number | null,
  signal: AbortSignal, commit: (position: number, block: Uint8Array<ArrayBuffer>) => Promise<void>,
): Promise<number> {
  if (!body) throw new Error("下载响应没有可读取的数据流");
  const reader = body.getReader();
  const block = new Uint8Array(BLOCK_BYTES);
  let used = 0;
  let completed = false;
  try {
    while (true) {
      signal.throwIfAborted();
      const { done, value } = await reader.read();
      signal.throwIfAborted();
      if (done) break;
      if (total !== null && offset + used + value.length > total) throw new Error("下载内容超过预期长度");
      for (let start = 0; start < value.length;) {
        const count = Math.min(block.length - used, value.length - start);
        block.set(value.subarray(start, start + count), used);
        start += count;
        used += count;
        if (used === block.length) {
          signal.throwIfAborted();
          await commit(offset, block);
          offset += used;
          used = 0;
        }
      }
    }
    if (total !== null && offset + used !== total) throw new Error("下载未完整结束，请重试");
    if (used) {
      await commit(offset, block.subarray(0, used));
      offset += used;
    }
    completed = true;
    return offset;
  } finally {
    if (!completed) await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
}
