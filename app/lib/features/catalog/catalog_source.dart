import 'dart:convert';
import 'dart:io';

import 'package:dio/dio.dart';

import '../../core/config/app_config.dart';
import '../../core/network/mirror_path.dart';
import '../../core/network/openlist_client.dart';
import '../../core/storage/storage_manager.dart';
import '../../core/utils/format_utils.dart';

enum CatalogMode {
  treeManifest,
  openListOnDemand,
}

enum ManifestLoadStatus {
  updated,
  notModified,
  notFound,
  failed,
}

class CatalogNodeInput {
  const CatalogNodeInput({
    required this.path,
    required this.parentPath,
    required this.name,
    required this.size,
    required this.modified,
    required this.isDir,
    required this.subject,
    required this.ext,
    required this.fingerprint,
    required this.hashInfo,
    this.companionPdfPath,
  });

  final String path;
  final String parentPath;
  final String name;
  final int size;
  final DateTime? modified;
  final bool isDir;
  final String subject;
  final String ext;
  final String fingerprint;
  final String hashInfo;
  final String? companionPdfPath;

  CatalogNodeInput copyWith({String? companionPdfPath}) {
    return CatalogNodeInput(
      path: path,
      parentPath: parentPath,
      name: name,
      size: size,
      modified: modified,
      isDir: isDir,
      subject: subject,
      ext: ext,
      fingerprint: fingerprint,
      hashInfo: hashInfo,
      companionPdfPath: companionPdfPath ?? this.companionPdfPath,
    );
  }
}

class ManifestFetchResult {
  const ManifestFetchResult({
    required this.status,
    this.nodes = const <CatalogNodeInput>[],
    this.etag,
    this.errorMessage,
  });

  final ManifestLoadStatus status;
  final List<CatalogNodeInput> nodes;
  final String? etag;
  final String? errorMessage;
}

/// 目录「清单源」抽象：优先尝试静态压缩清单 `tree-manifest.json.gz`，
/// 返回 404 时无缝回退到 OpenList `/api/fs/list` 按需懒加载。
abstract class CatalogSource {
  Future<ManifestFetchResult> tryLoadManifest({
    required String mirrorBase,
    String? ifNoneMatch,
  });

  Future<List<CatalogNodeInput>> fetchDirectory(String path);
}

class CompositeCatalogSource implements CatalogSource {
  CompositeCatalogSource({
    required this._openListClient,
    Dio? manifestDio,
  }) : _manifestDio =
           manifestDio ??
           Dio(
             BaseOptions(
               connectTimeout: const Duration(seconds: 10),
               receiveTimeout: const Duration(seconds: 30),
             ),
           );

  final OpenListClient _openListClient;
  final Dio _manifestDio;

  @override
  Future<ManifestFetchResult> tryLoadManifest({
    required String mirrorBase,
    String? ifNoneMatch,
  }) async {
    final url = buildTreeManifestUrl(mirrorBase);
    try {
      final resp = await _manifestDio.get<List<int>>(
        url,
        options: Options(
          responseType: ResponseType.bytes,
          validateStatus: (_) => true,
          headers: <String, dynamic>{
            if (ifNoneMatch != null && ifNoneMatch.isNotEmpty)
              'If-None-Match': ifNoneMatch,
            ...AppConfig.mirrorAuthHeaders,
          },
        ),
      );

      final code = resp.statusCode ?? 0;
      if (code == 304) {
        return ManifestFetchResult(
          status: ManifestLoadStatus.notModified,
          etag: resp.headers.value('etag') ?? ifNoneMatch,
        );
      }
      if (code == 404) {
        return const ManifestFetchResult(
          status: ManifestLoadStatus.notFound,
          errorMessage: 'tree-manifest.json.gz 尚未生成 (404)',
        );
      }
      if (code != 200 || resp.data == null) {
        return ManifestFetchResult(
          status: ManifestLoadStatus.failed,
          errorMessage: '清单拉取异常 HTTP $code',
        );
      }

      final rawBytes = resp.data!;
      final jsonBytes = _isGzipBytes(rawBytes) ? gzip.decode(rawBytes) : rawBytes;
      final decoded = jsonDecode(utf8.decode(jsonBytes));
      final parsed = parseManifestJson(decoded);
      return ManifestFetchResult(
        status: ManifestLoadStatus.updated,
        nodes: linkCompanionPdfs(parsed),
        etag: resp.headers.value('etag'),
      );
    } catch (e) {
      return ManifestFetchResult(
        status: ManifestLoadStatus.failed,
        errorMessage: e.toString(),
      );
    }
  }

  @override
  Future<List<CatalogNodeInput>> fetchDirectory(String path) async {
    final normalizedParent = normalizeLogicalPath(path);
    final res = await _openListClient.listDirectory(normalizedParent);
    final nodes = <CatalogNodeInput>[];
    for (final item in res.items) {
      if (item.name.isEmpty) continue;
      final fullPath = joinLogicalPath(normalizedParent, item.name);
      nodes.add(
        CatalogNodeInput(
          path: fullPath,
          parentPath: normalizedParent,
          name: item.name,
          size: item.size,
          modified: item.modified,
          isDir: item.isDir,
          subject: extractSubject(fullPath),
          ext: item.isDir ? '' : extractExtension(item.name),
          fingerprint: StorageManager.computeFingerprint(
            size: item.size,
            modified: item.modified,
            hashInfo: item.hashInfoRaw,
          ),
          hashInfo: item.hashInfoRaw,
        ),
      );
    }
    return linkCompanionPdfs(nodes);
  }

  static bool _isGzipBytes(List<int> bytes) =>
      bytes.length >= 2 && bytes[0] == 0x1f && bytes[1] == 0x8b;

  /// 解析扁平列表或嵌套树格式的清单 JSON。
  static List<CatalogNodeInput> parseManifestJson(dynamic json) {
    if (json is List) {
      return json
          .whereType<Map<String, dynamic>>()
          .map(_fromFlatEntry)
          .where((n) => n.path != '/' && n.name.isNotEmpty)
          .toList();
    }
    if (json is Map<String, dynamic>) {
      final list = json['nodes'] ?? json['items'] ?? json['files'];
      if (list is List) {
        return list
            .whereType<Map<String, dynamic>>()
            .map(_fromFlatEntry)
            .where((n) => n.path != '/' && n.name.isNotEmpty)
            .toList();
      }
      final children = json['children'];
      if (children is List) {
        final acc = <CatalogNodeInput>[];
        for (final child in children.whereType<Map<String, dynamic>>()) {
          _walkTreeNode(child, '/', acc);
        }
        return acc;
      }
    }
    return const <CatalogNodeInput>[];
  }

  static void _walkTreeNode(
    Map<String, dynamic> node,
    String parentPath,
    List<CatalogNodeInput> acc,
  ) {
    final name = (node['name'] as String?) ?? '';
    if (name.isEmpty) return;
    final rawPath = node['path'] as String?;
    final fullPath = (rawPath != null && rawPath.isNotEmpty)
        ? normalizeLogicalPath(rawPath)
        : joinLogicalPath(parentPath, name);
    final isDir = (node['is_dir'] as bool?) ?? (node['children'] is List);
    final size = (node['size'] as num?)?.toInt() ?? 0;
    final modStr = node['modified'] as String?;
    final modified = modStr != null ? DateTime.tryParse(modStr) : null;
    final hashInfo = node['hash_info']?.toString() ?? 'null';

    acc.add(
      CatalogNodeInput(
        path: fullPath,
        parentPath: extractParentPath(fullPath),
        name: name,
        size: size,
        modified: modified,
        isDir: isDir,
        subject: extractSubject(fullPath),
        ext: isDir ? '' : extractExtension(name),
        fingerprint: StorageManager.computeFingerprint(
          size: size,
          modified: modified,
          hashInfo: hashInfo,
        ),
        hashInfo: hashInfo,
        companionPdfPath: node['companion_pdf'] as String?,
      ),
    );

    final children = node['children'];
    if (children is List) {
      for (final child in children.whereType<Map<String, dynamic>>()) {
        _walkTreeNode(child, fullPath, acc);
      }
    }
  }

  static CatalogNodeInput _fromFlatEntry(Map<String, dynamic> raw) {
    final rawPath = (raw['path'] as String?) ?? '';
    final normalized = normalizeLogicalPath(rawPath);
    final name = (raw['name'] as String?)?.isNotEmpty == true
        ? raw['name'] as String
        : extractName(normalized);
    final isDir = (raw['is_dir'] as bool?) ?? false;
    final size = (raw['size'] as num?)?.toInt() ?? 0;
    final modStr = raw['modified'] as String?;
    final modified = modStr != null ? DateTime.tryParse(modStr) : null;
    final hashInfo = raw['hash_info']?.toString() ?? raw['hashinfo']?.toString() ?? 'null';

    return CatalogNodeInput(
      path: normalized,
      parentPath: extractParentPath(normalized),
      name: name,
      size: size,
      modified: modified,
      isDir: isDir,
      subject: extractSubject(normalized),
      ext: isDir ? '' : extractExtension(name),
      fingerprint: StorageManager.computeFingerprint(
        size: size,
        modified: modified,
        hashInfo: hashInfo,
      ),
      hashInfo: hashInfo,
      companionPdfPath: raw['companion_pdf'] as String?,
    );
  }

  /// 为同目录下的 Office 文档自动匹配伴生 PDF（支持 `foo.docx.pdf` 或 `foo.pdf`）。
  static List<CatalogNodeInput> linkCompanionPdfs(List<CatalogNodeInput> nodes) {
    final pdfPathsByParentAndName = <String, Map<String, String>>{};
    for (final node in nodes) {
      if (!node.isDir && node.ext == 'pdf') {
        pdfPathsByParentAndName
            .putIfAbsent(node.parentPath, () => <String, String>{})[node.name.toLowerCase()] =
            node.path;
      }
    }

    return nodes.map((node) {
      if (node.isDir || !isOfficeDocument(node.name)) {
        return node;
      }
      if (node.companionPdfPath != null && node.companionPdfPath!.isNotEmpty) {
        return node;
      }
      final siblings = pdfPathsByParentAndName[node.parentPath];
      if (siblings == null || siblings.isEmpty) {
        return node;
      }
      final exactCompanion = '${node.name.toLowerCase()}.pdf';
      final stemCompanion = '${stripExtension(node.name).toLowerCase()}.pdf';
      final match = siblings[exactCompanion] ?? siblings[stemCompanion];
      if (match != null) {
        return node.copyWith(companionPdfPath: match);
      }
      return node;
    }).toList();
  }
}
