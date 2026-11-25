import 'package:pinyin/pinyin.dart';

class PinyinIndexKeys {
  const PinyinIndexKeys({
    required this.full,
    required this.abbr,
  });

  final String full;
  final String abbr;
}

/// 生成用于 SQLite FTS5 / LIKE 检索的全拼与首字母索引键（全小写仅保留字母数字）。
PinyinIndexKeys buildPinyinKeys(String input) {
  if (input.trim().isEmpty) {
    return const PinyinIndexKeys(full: '', abbr: '');
  }

  final fullStr = _safeFullPinyin(input);
  final abbrStr = _safeShortPinyin(input);

  return PinyinIndexKeys(
    full: _normalizeAlnum(fullStr),
    abbr: _normalizeAlnum(abbrStr),
  );
}

String _safeFullPinyin(String input) {
  try {
    return PinyinHelper.getPinyin(
      input,
      separator: '',
      format: PinyinFormat.WITHOUT_TONE,
    );
  } catch (_) {
    final buf = StringBuffer();
    for (final rune in input.runes) {
      final ch = String.fromCharCode(rune);
      if (ChineseHelper.isChinese(ch)) {
        final arr = PinyinHelper.convertToPinyinArray(
          ch,
          PinyinFormat.WITHOUT_TONE,
        );
        if (arr.isNotEmpty) {
          buf.write(arr.first);
        }
      } else {
        buf.write(ch);
      }
    }
    return buf.toString();
  }
}

String _safeShortPinyin(String input) {
  try {
    return PinyinHelper.getShortPinyin(input);
  } catch (_) {
    final buf = StringBuffer();
    for (final rune in input.runes) {
      final ch = String.fromCharCode(rune);
      if (ChineseHelper.isChinese(ch)) {
        final arr = PinyinHelper.convertToPinyinArray(
          ch,
          PinyinFormat.WITHOUT_TONE,
        );
        if (arr.isNotEmpty && arr.first.isNotEmpty) {
          buf.write(arr.first.substring(0, 1));
        }
      } else {
        buf.write(ch);
      }
    }
    return buf.toString();
  }
}

String _normalizeAlnum(String raw) {
  return raw.toLowerCase().replaceAll(RegExp(r'[^a-z0-9]'), '');
}
