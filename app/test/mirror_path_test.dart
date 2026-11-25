import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/network/mirror_path.dart';

void main() {
  group('mirror_path', () {
    test('normalizes logical paths and rejects traversal', () {
      expect(normalizeLogicalPath(''), '/');
      expect(normalizeLogicalPath('///'), '/');
      expect(normalizeLogicalPath('中文类//复习资料/'), '/中文类/复习资料');
      expect(normalizeLogicalPath('/信息类/数据结构.pdf'), '/信息类/数据结构.pdf');

      expect(() => normalizeLogicalPath('/中文类/../etc/passwd'), throwsArgumentError);
      expect(() => normalizeLogicalPath('/./secret'), throwsArgumentError);
      expect(() => joinLogicalPath('/中文类', '../hack'), throwsArgumentError);
    });

    test('extracts subject, parent, and name correctly', () {
      const path = '/中文类/复习资料/语言学概论知识梳理(期末重点).pdf';
      expect(extractSubject(path), '中文类');
      expect(extractParentPath(path), '/中文类/复习资料');
      expect(extractName(path), '语言学概论知识梳理(期末重点).pdf');
      expect(extractSubject('/'), '');
      expect(extractParentPath('/中文类'), '/');
    });

    test('builds mirror download URL with per-segment encoding', () {
      final url = buildMirrorDownloadUrl(
        'https://dl.superterra.online:7443/',
        '/中文类/复习资料/文学概论 期末复习资料 (1).doc',
      );
      expect(
        url,
        'https://dl.superterra.online:7443/dl/%E4%B8%AD%E6%96%87%E7%B1%BB/%E5%A4%8D%E4%B9%A0%E8%B5%84%E6%96%99/%E6%96%87%E5%AD%A6%E6%A6%82%E8%AE%BA%20%E6%9C%9F%E6%9C%AB%E5%A4%8D%E4%B9%A0%E8%B5%84%E6%96%99%20(1).doc',
      );
      expect(
        buildTreeManifestUrl('https://dl.superterra.online:7443/'),
        'https://dl.superterra.online:7443/dl/tree-manifest.json.gz',
      );
    });

    test('builds kkFileView Base64 URL properly', () {
      const rawFileUrl = 'https://dl.superterra.online:7443/dl/test.docx';
      final previewUrl = buildKkFileViewUrl(rawFileUrl);
      final expectedEb = Uri.encodeComponent(base64Encode(utf8.encode(rawFileUrl)));
      expect(previewUrl, 'https://kkfile.gyrs.xyz/onlinePreview?url=$expectedEb');
    });

    test('share links never contain temporary sign or openlist_ts', () {
      const path = '/中文类/复习资料/美学原理.docx';
      final web = buildShareWebUrl(path);
      final deep = buildDeepLinkUrl(path);

      expect(web.contains('sign='), isFalse);
      expect(web, startsWith('https://yszhp.gyrs.xyz/'));
      expect(deep, startsWith('yszhp://open?path='));

      final stripped = stripSignFromUrl(
        'https://yszhp.gyrs.xyz/d/test.pdf?sign=secret123&openlist_ts=999',
      );
      expect(stripped, 'https://yszhp.gyrs.xyz/d/test.pdf');
    });
  });
}
