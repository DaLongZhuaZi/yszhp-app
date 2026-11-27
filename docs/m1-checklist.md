# M1 清单

## APK 长期规则（M1 及以后一律按此办）

1. **出包流程**：走 CI（GitHub Actions）构建，workflow 只上传 artifact，**绝不创建 GitHub Release**——暂时不发 release。`.github/workflows/android.yml` 已核对：只有 `upload-artifact`，无任何 release 步骤；不要加。
2. **包名**：`com.dalongzhuazi.yszhp`。旧名 `xyz.gyrs.yszhp.yszhp_app` 已于 2026-11-28 02:07 作废（本行是全仓唯一提及，代码与配置中已无该旧名）。
3. **签名**：release 签名走 CI 密钥——keystore + 两个 Secret（`MYGO_ANDROID_KEYSTORE_PASSWORD` / `MYGO_ANDROID_KEY_PASSWORD`），绝不进仓库、绝不打印任何值。**M1 不落地签名**：不生成 keystore、不在 `mygo.config.ts` 里配 keystore/keyAlias，M1 继续沿用 debug 签名构建。签名设计方案（keystore 如何生成、备份放哪）在 M6b 前另行报父 agent 裁决。
4. **版本管理**：从 0.0.1 开始，严格 semver（MAJOR.MINOR.PATCH；versionCode 从 1 起，随版本递增）。M1 首个包即 0.0.1：`mygo.config.ts` 的 version 为 `0.0.1`，并显式写死 `android: { versionCode: 1 }`（mygo v0.10.0 缺省时按 major×10000+minor×100+patch 从 version 推导，0.0.1 本就得出 1；显式写死是为了不依赖隐式推导）。
5. **交付**：CI 出包后只报 run 链接 + APK 大小/SHA；不发 release，不把 APK 贴到别处。

## M1 验收清单（照抄重写计划 §7 M1 验收行）

- [ ] 根目录列表与 OpenList 实际返回一致（48 为当前观测值，非契约）
- [ ] 进子目录（懒加载 + SWR 缓存秒开）
- [ ] 搜索“语言学概论”返回冒烟 PDF 所在目录项（本地 FTS 命中）
- [ ] 远程搜索兜底可用
- [ ] token 过期前 2h 自动续期
- [ ] 无网时本地缓存仍可浏览
- [ ] 本地 FTS 检索可用（≥3 词条 MATCH、1–2 短词 LIKE + 拼音）+ 远程 `/api/fs/search` 兜底
- [ ] 中文短词搜索用例（‘高数’、‘线代’、‘gs’）逐项通过
- [ ] spike 演示代码（`Greeter`/`Tick`/`Mirror.DownloadSmoke`，硬编码单节点与 380042 常量）已移除
- [ ] 包名已改为正式 identifier（`com.dalongzhuazi.yszhp`）
- [ ] 索引后台渐进构建中可用（`countIndexedNodes` 可查进度）
