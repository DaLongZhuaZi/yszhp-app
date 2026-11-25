import 'dart:math' as math;

enum FileCategory {
  pdf,
  office,
  image,
  text,
  archive,
  audio,
  video,
  other,
}

const Set<String> _officeExtensions = <String>{
  'doc',
  'docx',
  'ppt',
  'pptx',
  'xls',
  'xlsx',
  'xlsm',
  'wps',
  'dps',
  'et',
  'odt',
  'odp',
  'ods',
  'rtf',
};

const Set<String> _imageExtensions = <String>{
  'png',
  'jpg',
  'jpeg',
  'gif',
  'webp',
  'bmp',
  'svg',
};

const Set<String> _textExtensions = <String>{
  'txt',
  'md',
  'markdown',
  'csv',
  'json',
  'xml',
  'yaml',
  'yml',
  'log',
};

const Set<String> _archiveExtensions = <String>{
  'zip',
  'rar',
  '7z',
  'tar',
  'gz',
  'bz2',
};

const Set<String> _audioExtensions = <String>{
  'mp3',
  'wav',
  'aac',
  'flac',
  'ogg',
  'm4a',
};

const Set<String> _videoExtensions = <String>{
  'mp4',
  'mkv',
  'avi',
  'mov',
  'webm',
  'flv',
  'wmv',
};

/// 提取小写文件扩展名（不含点号）。
String extractExtension(String fileName) {
  final idx = fileName.lastIndexOf('.');
  if (idx < 0 || idx == fileName.length - 1) {
    return '';
  }
  return fileName.substring(idx + 1).toLowerCase();
}

/// 去除文件扩展名。
String stripExtension(String fileName) {
  final idx = fileName.lastIndexOf('.');
  if (idx <= 0) {
    return fileName;
  }
  return fileName.substring(0, idx);
}

FileCategory classifyFileCategory(String fileName) {
  final ext = extractExtension(fileName);
  if (ext == 'pdf') return FileCategory.pdf;
  if (_officeExtensions.contains(ext)) return FileCategory.office;
  if (_imageExtensions.contains(ext)) return FileCategory.image;
  if (_textExtensions.contains(ext)) return FileCategory.text;
  if (_archiveExtensions.contains(ext)) return FileCategory.archive;
  if (_audioExtensions.contains(ext)) return FileCategory.audio;
  if (_videoExtensions.contains(ext)) return FileCategory.video;
  return FileCategory.other;
}

bool isOfficeDocument(String fileName) =>
    _officeExtensions.contains(extractExtension(fileName));

/// 为 `open_filex` 提供精确 MIME 类型。
String mimeTypeForFileName(String fileName) {
  final ext = extractExtension(fileName);
  switch (ext) {
    case 'pdf':
      return 'application/pdf';
    case 'doc':
      return 'application/msword';
    case 'docx':
      return 'application/vnd.openxmlformats-officedocument.wordprocessingml.document';
    case 'ppt':
      return 'application/vnd.ms-powerpoint';
    case 'pptx':
      return 'application/vnd.openxmlformats-officedocument.presentationml.presentation';
    case 'xls':
      return 'application/vnd.ms-excel';
    case 'xlsx':
      return 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
    case 'xlsm':
      return 'application/vnd.ms-excel.sheet.macroEnabled.12';
    case 'wps':
      return 'application/vnd.ms-works';
    case 'rtf':
      return 'application/rtf';
    case 'txt':
      return 'text/plain';
    case 'md':
    case 'markdown':
      return 'text/markdown';
    case 'csv':
      return 'text/csv';
    case 'json':
      return 'application/json';
    case 'png':
      return 'image/png';
    case 'jpg':
    case 'jpeg':
      return 'image/jpeg';
    case 'gif':
      return 'image/gif';
    case 'webp':
      return 'image/webp';
    case 'zip':
      return 'application/zip';
    case 'rar':
      return 'application/vnd.rar';
    case '7z':
      return 'application/x-7z-compressed';
    case 'mp4':
      return 'video/mp4';
    case 'mp3':
      return 'audio/mpeg';
    default:
      return '*/*';
  }
}

/// 格式化字节数为人类可读字符串。
String formatBytes(int bytes) {
  if (bytes <= 0) return '0 B';
  const units = <String>['B', 'KB', 'MB', 'GB', 'TB'];
  final digitGroups = (math.log(bytes) / math.log(1024)).floor().clamp(0, units.length - 1);
  final value = bytes / math.pow(1024, digitGroups);
  if (digitGroups == 0) {
    return '$bytes B';
  }
  return '${value.toStringAsFixed(value >= 100 ? 0 : 1)} ${units[digitGroups]}';
}

/// 格式化相对/绝对时间。
String formatDateTimeShort(DateTime? dt) {
  if (dt == null) return '-';
  final local = dt.toLocal();
  String two(int n) => n.toString().padLeft(2, '0');
  return '${local.year}-${two(local.month)}-${two(local.day)} ${two(local.hour)}:${two(local.minute)}';
}

/// 清洗本地临时分享/存储文件名中的非法字符，保留原始中文名称。
String sanitizeFileName(String name) {
  final trimmed = name.trim();
  if (trimmed.isEmpty) {
    return 'unnamed_file';
  }
  return trimmed.replaceAll(RegExp(r'[\\/:*?"<>|]'), '_');
}
