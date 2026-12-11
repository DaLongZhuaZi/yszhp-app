/** HTTP 状态明确拒绝请求时，不换节点重复请求。 */
export function terminalMirrorError(response: Response, gateway: boolean): Error | null {
  const status = response.status;
  if (status === 401) return new MirrorRequestError("登录状态失效，请重新登录后重试（HTTP 401）");
  if (status === 403) return new MirrorRequestError("没有访问权限，请检查访问凭证（HTTP 403）");
  if (status === 429) {
    const retryAfter = response.headers.get("Retry-After");
    const delay = retryAfter && /^\d{1,9}$/.test(retryAfter) ? `${Number(retryAfter)} 秒后` : "稍后";
    return new MirrorRequestError(`请求过于频繁，请${delay}重试（HTTP 429）`);
  }
  if (status === 404 && gateway) {
    return new MirrorRequestError("文件已下架或不存在（HTTP 404）");
  }
  if (status >= 400 && status < 500 && status !== 404) {
    return new MirrorRequestError(`请求失败（HTTP ${status}），请检查后重试`);
  }
  return null;
}

export class MirrorRequestError extends Error {}
