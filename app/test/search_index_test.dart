import 'package:drift/drift.dart';
import 'package:drift/native.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/network/openlist_client.dart';
import 'package:yszhp_app/core/network/rate_limiter.dart';
import 'package:yszhp_app/core/storage/app_database.dart';
import 'package:yszhp_app/core/storage/storage_manager.dart';
import 'package:yszhp_app/core/utils/pinyin_utils.dart';
import 'package:yszhp_app/features/search/search_service.dart';

void main() {
  group('SQLite FTS5 trigram + pinyin + short-query hybrid search', () {
    late AppDatabase db;
    late SearchService search;

    setUp(() async {
      db = AppDatabase(NativeDatabase.memory());
      final client = OpenListClient.create(
        rateLimiter: RequestRateLimiter(minAllowedInterval: Duration.zero, minInterval: Duration.zero),
        tokenProvider: () => null,
        refreshTokenCallback: () async => null,
      );
      search = SearchService(database: db, openListClient: client);

      final samples = <(String path, String parent, String name, String subject, String ext)>[
        ('/高等数学/2024高等数学期末真题(A卷).pdf', '/高等数学', '2024高等数学期末真题(A卷).pdf', '高等数学', 'pdf'),
        ('/线性代数/线性代数知识点汇总.docx', '/线性代数', '线性代数知识点汇总.docx', '线性代数', 'docx'),
        ('/信息类/数据结构/C++实验指导书.pdf', '/信息类/数据结构', 'C++实验指导书.pdf', '信息类', 'pdf'),
        ('/中文类/复习资料/语言学概论知识梳理(期末重点).pdf', '/中文类/复习资料', '语言学概论知识梳理(期末重点).pdf', '中文类', 'pdf'),
      ];

      final companions = samples.map((s) {
        final keys = buildPinyinKeys('${s.$4} ${s.$3}');
        return FsNodesCompanion.insert(
          path: s.$1,
          parentPath: s.$2,
          name: s.$3,
          size: const Value(1024),
          isDir: const Value(false),
          subject: Value(s.$4),
          ext: Value(s.$5),
          pinyinFull: Value(keys.full),
          pinyinAbbr: Value(keys.abbr),
          cachedAt: DateTime.now(),
        );
      }).toList();

      await db.upsertFsNodesWithFts(companions);
      await db.into(db.cachedFiles).insert(
            CachedFilesCompanion.insert(
              remotePath: '/线性代数/线性代数知识点汇总.docx',
              localPath: '/tmp/xxds.docx',
              tier: StorageTierConstants.offline,
              subject: const Value('线性代数'),
              sizeBytes: const Value(1024),
              lastAccessedAt: DateTime.now(),
            ),
          );
    });

    tearDown(() async {
      await db.close();
    });

    test('matches >= 3 char terms via FTS5 trigram', () async {
      final res = await search.searchLocal('高等数');
      expect(res.length, 1);
      expect(res.first.node.name, contains('高等数学'));

      final resYear = await search.searchLocal('2024');
      expect(resYear.length, 1);
    });

    test('routes 1-2 char short terms via LIKE fallback', () async {
      final resShort = await search.searchLocal('高数');
      // "高数" 不在连续字符串“高等数学”里，但可通过拼音或连续字匹配；
      // “期末”应能命中“高等数学期末真题”和“期末重点”两份文档
      final resExam = await search.searchLocal('期末');
      expect(resExam.length, 2);
      expect(resShort, isEmpty); // 验证非子串不误报

      final resGs = await search.searchLocal('gs');
      // 命中 gaodengshuxue 中的连续片段 gs
      expect(resGs.length, 1);

      final resGdsx = await search.searchLocal('gdsx');
      expect(resGdsx.length, 1);

      final resMiss = await search.searchLocal('zz');
      expect(resMiss, isEmpty);

      final resXd = await search.searchLocal('xxds');
      expect(resXd.length, 1);
      expect(resXd.first.node.subject, '线性代数');

      final resTwoChar = await search.searchLocal('线代');
      expect(resTwoChar, isEmpty);
      final resLinear = await search.searchLocal('线性');
      expect(resLinear.length, 1);
    });

    test('supports multi-keyword AND, special punctuation, and offline filter', () async {
      final multi = await search.searchLocal('2024 期末 高等');
      expect(multi.length, 1);
      expect(multi.first.node.subject, '高等数学');

      final special = await search.searchLocal('C++');
      expect(special.length, 1);
      expect(special.first.node.subject, '信息类');

      final quoted = await search.searchLocal('期末重点)');
      expect(quoted.length, 1);

      final offlineOnly = await search.searchLocal('', onlyOffline: true);
      expect(offlineOnly.length, 1);
      expect(offlineOnly.first.node.path, '/线性代数/线性代数知识点汇总.docx');
      expect(offlineOnly.first.isOffline, isTrue);

      final filteredSubject = await search.searchLocal('期末', subjectFilter: '中文类');
      expect(filteredSubject.length, 1);
      expect(filteredSubject.first.node.subject, '中文类');
    });
  });
}
