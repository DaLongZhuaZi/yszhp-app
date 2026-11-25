// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'app_database.dart';

// ignore_for_file: type=lint
class $FsNodesTable extends FsNodes with TableInfo<$FsNodesTable, FsNode> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $FsNodesTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _pathMeta = const VerificationMeta('path');
  @override
  late final GeneratedColumn<String> path = GeneratedColumn<String>(
    'path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _parentPathMeta = const VerificationMeta(
    'parentPath',
  );
  @override
  late final GeneratedColumn<String> parentPath = GeneratedColumn<String>(
    'parent_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _nameMeta = const VerificationMeta('name');
  @override
  late final GeneratedColumn<String> name = GeneratedColumn<String>(
    'name',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _sizeMeta = const VerificationMeta('size');
  @override
  late final GeneratedColumn<int> size = GeneratedColumn<int>(
    'size',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _modifiedMeta = const VerificationMeta(
    'modified',
  );
  @override
  late final GeneratedColumn<DateTime> modified = GeneratedColumn<DateTime>(
    'modified',
    aliasedName,
    true,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: false,
  );
  static const VerificationMeta _isDirMeta = const VerificationMeta('isDir');
  @override
  late final GeneratedColumn<bool> isDir = GeneratedColumn<bool>(
    'is_dir',
    aliasedName,
    false,
    type: DriftSqlType.bool,
    requiredDuringInsert: false,
    defaultConstraints: GeneratedColumn.constraintIsAlways(
      'CHECK ("is_dir" IN (0, 1))',
    ),
    defaultValue: const Constant(false),
  );
  static const VerificationMeta _subjectMeta = const VerificationMeta(
    'subject',
  );
  @override
  late final GeneratedColumn<String> subject = GeneratedColumn<String>(
    'subject',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _extMeta = const VerificationMeta('ext');
  @override
  late final GeneratedColumn<String> ext = GeneratedColumn<String>(
    'ext',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _fingerprintMeta = const VerificationMeta(
    'fingerprint',
  );
  @override
  late final GeneratedColumn<String> fingerprint = GeneratedColumn<String>(
    'fingerprint',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _hashInfoMeta = const VerificationMeta(
    'hashInfo',
  );
  @override
  late final GeneratedColumn<String> hashInfo = GeneratedColumn<String>(
    'hash_info',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _companionPdfPathMeta = const VerificationMeta(
    'companionPdfPath',
  );
  @override
  late final GeneratedColumn<String> companionPdfPath = GeneratedColumn<String>(
    'companion_pdf_path',
    aliasedName,
    true,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
  );
  static const VerificationMeta _pinyinFullMeta = const VerificationMeta(
    'pinyinFull',
  );
  @override
  late final GeneratedColumn<String> pinyinFull = GeneratedColumn<String>(
    'pinyin_full',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _pinyinAbbrMeta = const VerificationMeta(
    'pinyinAbbr',
  );
  @override
  late final GeneratedColumn<String> pinyinAbbr = GeneratedColumn<String>(
    'pinyin_abbr',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _cachedAtMeta = const VerificationMeta(
    'cachedAt',
  );
  @override
  late final GeneratedColumn<DateTime> cachedAt = GeneratedColumn<DateTime>(
    'cached_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  @override
  List<GeneratedColumn> get $columns => [
    path,
    parentPath,
    name,
    size,
    modified,
    isDir,
    subject,
    ext,
    fingerprint,
    hashInfo,
    companionPdfPath,
    pinyinFull,
    pinyinAbbr,
    cachedAt,
  ];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'fs_nodes';
  @override
  VerificationContext validateIntegrity(
    Insertable<FsNode> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('path')) {
      context.handle(
        _pathMeta,
        path.isAcceptableOrUnknown(data['path']!, _pathMeta),
      );
    } else if (isInserting) {
      context.missing(_pathMeta);
    }
    if (data.containsKey('parent_path')) {
      context.handle(
        _parentPathMeta,
        parentPath.isAcceptableOrUnknown(data['parent_path']!, _parentPathMeta),
      );
    } else if (isInserting) {
      context.missing(_parentPathMeta);
    }
    if (data.containsKey('name')) {
      context.handle(
        _nameMeta,
        name.isAcceptableOrUnknown(data['name']!, _nameMeta),
      );
    } else if (isInserting) {
      context.missing(_nameMeta);
    }
    if (data.containsKey('size')) {
      context.handle(
        _sizeMeta,
        size.isAcceptableOrUnknown(data['size']!, _sizeMeta),
      );
    }
    if (data.containsKey('modified')) {
      context.handle(
        _modifiedMeta,
        modified.isAcceptableOrUnknown(data['modified']!, _modifiedMeta),
      );
    }
    if (data.containsKey('is_dir')) {
      context.handle(
        _isDirMeta,
        isDir.isAcceptableOrUnknown(data['is_dir']!, _isDirMeta),
      );
    }
    if (data.containsKey('subject')) {
      context.handle(
        _subjectMeta,
        subject.isAcceptableOrUnknown(data['subject']!, _subjectMeta),
      );
    }
    if (data.containsKey('ext')) {
      context.handle(
        _extMeta,
        ext.isAcceptableOrUnknown(data['ext']!, _extMeta),
      );
    }
    if (data.containsKey('fingerprint')) {
      context.handle(
        _fingerprintMeta,
        fingerprint.isAcceptableOrUnknown(
          data['fingerprint']!,
          _fingerprintMeta,
        ),
      );
    }
    if (data.containsKey('hash_info')) {
      context.handle(
        _hashInfoMeta,
        hashInfo.isAcceptableOrUnknown(data['hash_info']!, _hashInfoMeta),
      );
    }
    if (data.containsKey('companion_pdf_path')) {
      context.handle(
        _companionPdfPathMeta,
        companionPdfPath.isAcceptableOrUnknown(
          data['companion_pdf_path']!,
          _companionPdfPathMeta,
        ),
      );
    }
    if (data.containsKey('pinyin_full')) {
      context.handle(
        _pinyinFullMeta,
        pinyinFull.isAcceptableOrUnknown(data['pinyin_full']!, _pinyinFullMeta),
      );
    }
    if (data.containsKey('pinyin_abbr')) {
      context.handle(
        _pinyinAbbrMeta,
        pinyinAbbr.isAcceptableOrUnknown(data['pinyin_abbr']!, _pinyinAbbrMeta),
      );
    }
    if (data.containsKey('cached_at')) {
      context.handle(
        _cachedAtMeta,
        cachedAt.isAcceptableOrUnknown(data['cached_at']!, _cachedAtMeta),
      );
    } else if (isInserting) {
      context.missing(_cachedAtMeta);
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {path};
  @override
  FsNode map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return FsNode(
      path: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}path'],
      )!,
      parentPath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}parent_path'],
      )!,
      name: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}name'],
      )!,
      size: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}size'],
      )!,
      modified: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}modified'],
      ),
      isDir: attachedDatabase.typeMapping.read(
        DriftSqlType.bool,
        data['${effectivePrefix}is_dir'],
      )!,
      subject: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}subject'],
      )!,
      ext: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}ext'],
      )!,
      fingerprint: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}fingerprint'],
      )!,
      hashInfo: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}hash_info'],
      )!,
      companionPdfPath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}companion_pdf_path'],
      ),
      pinyinFull: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}pinyin_full'],
      )!,
      pinyinAbbr: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}pinyin_abbr'],
      )!,
      cachedAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}cached_at'],
      )!,
    );
  }

  @override
  $FsNodesTable createAlias(String alias) {
    return $FsNodesTable(attachedDatabase, alias);
  }
}

class FsNode extends DataClass implements Insertable<FsNode> {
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
  final String pinyinFull;
  final String pinyinAbbr;
  final DateTime cachedAt;
  const FsNode({
    required this.path,
    required this.parentPath,
    required this.name,
    required this.size,
    this.modified,
    required this.isDir,
    required this.subject,
    required this.ext,
    required this.fingerprint,
    required this.hashInfo,
    this.companionPdfPath,
    required this.pinyinFull,
    required this.pinyinAbbr,
    required this.cachedAt,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['path'] = Variable<String>(path);
    map['parent_path'] = Variable<String>(parentPath);
    map['name'] = Variable<String>(name);
    map['size'] = Variable<int>(size);
    if (!nullToAbsent || modified != null) {
      map['modified'] = Variable<DateTime>(modified);
    }
    map['is_dir'] = Variable<bool>(isDir);
    map['subject'] = Variable<String>(subject);
    map['ext'] = Variable<String>(ext);
    map['fingerprint'] = Variable<String>(fingerprint);
    map['hash_info'] = Variable<String>(hashInfo);
    if (!nullToAbsent || companionPdfPath != null) {
      map['companion_pdf_path'] = Variable<String>(companionPdfPath);
    }
    map['pinyin_full'] = Variable<String>(pinyinFull);
    map['pinyin_abbr'] = Variable<String>(pinyinAbbr);
    map['cached_at'] = Variable<DateTime>(cachedAt);
    return map;
  }

  FsNodesCompanion toCompanion(bool nullToAbsent) {
    return FsNodesCompanion(
      path: Value(path),
      parentPath: Value(parentPath),
      name: Value(name),
      size: Value(size),
      modified: modified == null && nullToAbsent
          ? const Value.absent()
          : Value(modified),
      isDir: Value(isDir),
      subject: Value(subject),
      ext: Value(ext),
      fingerprint: Value(fingerprint),
      hashInfo: Value(hashInfo),
      companionPdfPath: companionPdfPath == null && nullToAbsent
          ? const Value.absent()
          : Value(companionPdfPath),
      pinyinFull: Value(pinyinFull),
      pinyinAbbr: Value(pinyinAbbr),
      cachedAt: Value(cachedAt),
    );
  }

  factory FsNode.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return FsNode(
      path: serializer.fromJson<String>(json['path']),
      parentPath: serializer.fromJson<String>(json['parentPath']),
      name: serializer.fromJson<String>(json['name']),
      size: serializer.fromJson<int>(json['size']),
      modified: serializer.fromJson<DateTime?>(json['modified']),
      isDir: serializer.fromJson<bool>(json['isDir']),
      subject: serializer.fromJson<String>(json['subject']),
      ext: serializer.fromJson<String>(json['ext']),
      fingerprint: serializer.fromJson<String>(json['fingerprint']),
      hashInfo: serializer.fromJson<String>(json['hashInfo']),
      companionPdfPath: serializer.fromJson<String?>(json['companionPdfPath']),
      pinyinFull: serializer.fromJson<String>(json['pinyinFull']),
      pinyinAbbr: serializer.fromJson<String>(json['pinyinAbbr']),
      cachedAt: serializer.fromJson<DateTime>(json['cachedAt']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'path': serializer.toJson<String>(path),
      'parentPath': serializer.toJson<String>(parentPath),
      'name': serializer.toJson<String>(name),
      'size': serializer.toJson<int>(size),
      'modified': serializer.toJson<DateTime?>(modified),
      'isDir': serializer.toJson<bool>(isDir),
      'subject': serializer.toJson<String>(subject),
      'ext': serializer.toJson<String>(ext),
      'fingerprint': serializer.toJson<String>(fingerprint),
      'hashInfo': serializer.toJson<String>(hashInfo),
      'companionPdfPath': serializer.toJson<String?>(companionPdfPath),
      'pinyinFull': serializer.toJson<String>(pinyinFull),
      'pinyinAbbr': serializer.toJson<String>(pinyinAbbr),
      'cachedAt': serializer.toJson<DateTime>(cachedAt),
    };
  }

  FsNode copyWith({
    String? path,
    String? parentPath,
    String? name,
    int? size,
    Value<DateTime?> modified = const Value.absent(),
    bool? isDir,
    String? subject,
    String? ext,
    String? fingerprint,
    String? hashInfo,
    Value<String?> companionPdfPath = const Value.absent(),
    String? pinyinFull,
    String? pinyinAbbr,
    DateTime? cachedAt,
  }) => FsNode(
    path: path ?? this.path,
    parentPath: parentPath ?? this.parentPath,
    name: name ?? this.name,
    size: size ?? this.size,
    modified: modified.present ? modified.value : this.modified,
    isDir: isDir ?? this.isDir,
    subject: subject ?? this.subject,
    ext: ext ?? this.ext,
    fingerprint: fingerprint ?? this.fingerprint,
    hashInfo: hashInfo ?? this.hashInfo,
    companionPdfPath: companionPdfPath.present
        ? companionPdfPath.value
        : this.companionPdfPath,
    pinyinFull: pinyinFull ?? this.pinyinFull,
    pinyinAbbr: pinyinAbbr ?? this.pinyinAbbr,
    cachedAt: cachedAt ?? this.cachedAt,
  );
  FsNode copyWithCompanion(FsNodesCompanion data) {
    return FsNode(
      path: data.path.present ? data.path.value : this.path,
      parentPath: data.parentPath.present
          ? data.parentPath.value
          : this.parentPath,
      name: data.name.present ? data.name.value : this.name,
      size: data.size.present ? data.size.value : this.size,
      modified: data.modified.present ? data.modified.value : this.modified,
      isDir: data.isDir.present ? data.isDir.value : this.isDir,
      subject: data.subject.present ? data.subject.value : this.subject,
      ext: data.ext.present ? data.ext.value : this.ext,
      fingerprint: data.fingerprint.present
          ? data.fingerprint.value
          : this.fingerprint,
      hashInfo: data.hashInfo.present ? data.hashInfo.value : this.hashInfo,
      companionPdfPath: data.companionPdfPath.present
          ? data.companionPdfPath.value
          : this.companionPdfPath,
      pinyinFull: data.pinyinFull.present
          ? data.pinyinFull.value
          : this.pinyinFull,
      pinyinAbbr: data.pinyinAbbr.present
          ? data.pinyinAbbr.value
          : this.pinyinAbbr,
      cachedAt: data.cachedAt.present ? data.cachedAt.value : this.cachedAt,
    );
  }

  @override
  String toString() {
    return (StringBuffer('FsNode(')
          ..write('path: $path, ')
          ..write('parentPath: $parentPath, ')
          ..write('name: $name, ')
          ..write('size: $size, ')
          ..write('modified: $modified, ')
          ..write('isDir: $isDir, ')
          ..write('subject: $subject, ')
          ..write('ext: $ext, ')
          ..write('fingerprint: $fingerprint, ')
          ..write('hashInfo: $hashInfo, ')
          ..write('companionPdfPath: $companionPdfPath, ')
          ..write('pinyinFull: $pinyinFull, ')
          ..write('pinyinAbbr: $pinyinAbbr, ')
          ..write('cachedAt: $cachedAt')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode => Object.hash(
    path,
    parentPath,
    name,
    size,
    modified,
    isDir,
    subject,
    ext,
    fingerprint,
    hashInfo,
    companionPdfPath,
    pinyinFull,
    pinyinAbbr,
    cachedAt,
  );
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is FsNode &&
          other.path == this.path &&
          other.parentPath == this.parentPath &&
          other.name == this.name &&
          other.size == this.size &&
          other.modified == this.modified &&
          other.isDir == this.isDir &&
          other.subject == this.subject &&
          other.ext == this.ext &&
          other.fingerprint == this.fingerprint &&
          other.hashInfo == this.hashInfo &&
          other.companionPdfPath == this.companionPdfPath &&
          other.pinyinFull == this.pinyinFull &&
          other.pinyinAbbr == this.pinyinAbbr &&
          other.cachedAt == this.cachedAt);
}

class FsNodesCompanion extends UpdateCompanion<FsNode> {
  final Value<String> path;
  final Value<String> parentPath;
  final Value<String> name;
  final Value<int> size;
  final Value<DateTime?> modified;
  final Value<bool> isDir;
  final Value<String> subject;
  final Value<String> ext;
  final Value<String> fingerprint;
  final Value<String> hashInfo;
  final Value<String?> companionPdfPath;
  final Value<String> pinyinFull;
  final Value<String> pinyinAbbr;
  final Value<DateTime> cachedAt;
  final Value<int> rowid;
  const FsNodesCompanion({
    this.path = const Value.absent(),
    this.parentPath = const Value.absent(),
    this.name = const Value.absent(),
    this.size = const Value.absent(),
    this.modified = const Value.absent(),
    this.isDir = const Value.absent(),
    this.subject = const Value.absent(),
    this.ext = const Value.absent(),
    this.fingerprint = const Value.absent(),
    this.hashInfo = const Value.absent(),
    this.companionPdfPath = const Value.absent(),
    this.pinyinFull = const Value.absent(),
    this.pinyinAbbr = const Value.absent(),
    this.cachedAt = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  FsNodesCompanion.insert({
    required String path,
    required String parentPath,
    required String name,
    this.size = const Value.absent(),
    this.modified = const Value.absent(),
    this.isDir = const Value.absent(),
    this.subject = const Value.absent(),
    this.ext = const Value.absent(),
    this.fingerprint = const Value.absent(),
    this.hashInfo = const Value.absent(),
    this.companionPdfPath = const Value.absent(),
    this.pinyinFull = const Value.absent(),
    this.pinyinAbbr = const Value.absent(),
    required DateTime cachedAt,
    this.rowid = const Value.absent(),
  }) : path = Value(path),
       parentPath = Value(parentPath),
       name = Value(name),
       cachedAt = Value(cachedAt);
  static Insertable<FsNode> custom({
    Expression<String>? path,
    Expression<String>? parentPath,
    Expression<String>? name,
    Expression<int>? size,
    Expression<DateTime>? modified,
    Expression<bool>? isDir,
    Expression<String>? subject,
    Expression<String>? ext,
    Expression<String>? fingerprint,
    Expression<String>? hashInfo,
    Expression<String>? companionPdfPath,
    Expression<String>? pinyinFull,
    Expression<String>? pinyinAbbr,
    Expression<DateTime>? cachedAt,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (path != null) 'path': path,
      if (parentPath != null) 'parent_path': parentPath,
      if (name != null) 'name': name,
      if (size != null) 'size': size,
      if (modified != null) 'modified': modified,
      if (isDir != null) 'is_dir': isDir,
      if (subject != null) 'subject': subject,
      if (ext != null) 'ext': ext,
      if (fingerprint != null) 'fingerprint': fingerprint,
      if (hashInfo != null) 'hash_info': hashInfo,
      if (companionPdfPath != null) 'companion_pdf_path': companionPdfPath,
      if (pinyinFull != null) 'pinyin_full': pinyinFull,
      if (pinyinAbbr != null) 'pinyin_abbr': pinyinAbbr,
      if (cachedAt != null) 'cached_at': cachedAt,
      if (rowid != null) 'rowid': rowid,
    });
  }

  FsNodesCompanion copyWith({
    Value<String>? path,
    Value<String>? parentPath,
    Value<String>? name,
    Value<int>? size,
    Value<DateTime?>? modified,
    Value<bool>? isDir,
    Value<String>? subject,
    Value<String>? ext,
    Value<String>? fingerprint,
    Value<String>? hashInfo,
    Value<String?>? companionPdfPath,
    Value<String>? pinyinFull,
    Value<String>? pinyinAbbr,
    Value<DateTime>? cachedAt,
    Value<int>? rowid,
  }) {
    return FsNodesCompanion(
      path: path ?? this.path,
      parentPath: parentPath ?? this.parentPath,
      name: name ?? this.name,
      size: size ?? this.size,
      modified: modified ?? this.modified,
      isDir: isDir ?? this.isDir,
      subject: subject ?? this.subject,
      ext: ext ?? this.ext,
      fingerprint: fingerprint ?? this.fingerprint,
      hashInfo: hashInfo ?? this.hashInfo,
      companionPdfPath: companionPdfPath ?? this.companionPdfPath,
      pinyinFull: pinyinFull ?? this.pinyinFull,
      pinyinAbbr: pinyinAbbr ?? this.pinyinAbbr,
      cachedAt: cachedAt ?? this.cachedAt,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (path.present) {
      map['path'] = Variable<String>(path.value);
    }
    if (parentPath.present) {
      map['parent_path'] = Variable<String>(parentPath.value);
    }
    if (name.present) {
      map['name'] = Variable<String>(name.value);
    }
    if (size.present) {
      map['size'] = Variable<int>(size.value);
    }
    if (modified.present) {
      map['modified'] = Variable<DateTime>(modified.value);
    }
    if (isDir.present) {
      map['is_dir'] = Variable<bool>(isDir.value);
    }
    if (subject.present) {
      map['subject'] = Variable<String>(subject.value);
    }
    if (ext.present) {
      map['ext'] = Variable<String>(ext.value);
    }
    if (fingerprint.present) {
      map['fingerprint'] = Variable<String>(fingerprint.value);
    }
    if (hashInfo.present) {
      map['hash_info'] = Variable<String>(hashInfo.value);
    }
    if (companionPdfPath.present) {
      map['companion_pdf_path'] = Variable<String>(companionPdfPath.value);
    }
    if (pinyinFull.present) {
      map['pinyin_full'] = Variable<String>(pinyinFull.value);
    }
    if (pinyinAbbr.present) {
      map['pinyin_abbr'] = Variable<String>(pinyinAbbr.value);
    }
    if (cachedAt.present) {
      map['cached_at'] = Variable<DateTime>(cachedAt.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('FsNodesCompanion(')
          ..write('path: $path, ')
          ..write('parentPath: $parentPath, ')
          ..write('name: $name, ')
          ..write('size: $size, ')
          ..write('modified: $modified, ')
          ..write('isDir: $isDir, ')
          ..write('subject: $subject, ')
          ..write('ext: $ext, ')
          ..write('fingerprint: $fingerprint, ')
          ..write('hashInfo: $hashInfo, ')
          ..write('companionPdfPath: $companionPdfPath, ')
          ..write('pinyinFull: $pinyinFull, ')
          ..write('pinyinAbbr: $pinyinAbbr, ')
          ..write('cachedAt: $cachedAt, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

class $CachedFilesTable extends CachedFiles
    with TableInfo<$CachedFilesTable, CachedFile> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $CachedFilesTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _remotePathMeta = const VerificationMeta(
    'remotePath',
  );
  @override
  late final GeneratedColumn<String> remotePath = GeneratedColumn<String>(
    'remote_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _localPathMeta = const VerificationMeta(
    'localPath',
  );
  @override
  late final GeneratedColumn<String> localPath = GeneratedColumn<String>(
    'local_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _tierMeta = const VerificationMeta('tier');
  @override
  late final GeneratedColumn<String> tier = GeneratedColumn<String>(
    'tier',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _subjectMeta = const VerificationMeta(
    'subject',
  );
  @override
  late final GeneratedColumn<String> subject = GeneratedColumn<String>(
    'subject',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _sizeBytesMeta = const VerificationMeta(
    'sizeBytes',
  );
  @override
  late final GeneratedColumn<int> sizeBytes = GeneratedColumn<int>(
    'size_bytes',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _fingerprintMeta = const VerificationMeta(
    'fingerprint',
  );
  @override
  late final GeneratedColumn<String> fingerprint = GeneratedColumn<String>(
    'fingerprint',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _lastAccessedAtMeta = const VerificationMeta(
    'lastAccessedAt',
  );
  @override
  late final GeneratedColumn<DateTime> lastAccessedAt =
      GeneratedColumn<DateTime>(
        'last_accessed_at',
        aliasedName,
        false,
        type: DriftSqlType.dateTime,
        requiredDuringInsert: true,
      );
  static const VerificationMeta _remoteHasUpdateMeta = const VerificationMeta(
    'remoteHasUpdate',
  );
  @override
  late final GeneratedColumn<bool> remoteHasUpdate = GeneratedColumn<bool>(
    'remote_has_update',
    aliasedName,
    false,
    type: DriftSqlType.bool,
    requiredDuringInsert: false,
    defaultConstraints: GeneratedColumn.constraintIsAlways(
      'CHECK ("remote_has_update" IN (0, 1))',
    ),
    defaultValue: const Constant(false),
  );
  @override
  List<GeneratedColumn> get $columns => [
    remotePath,
    localPath,
    tier,
    subject,
    sizeBytes,
    fingerprint,
    lastAccessedAt,
    remoteHasUpdate,
  ];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'cached_files';
  @override
  VerificationContext validateIntegrity(
    Insertable<CachedFile> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('remote_path')) {
      context.handle(
        _remotePathMeta,
        remotePath.isAcceptableOrUnknown(data['remote_path']!, _remotePathMeta),
      );
    } else if (isInserting) {
      context.missing(_remotePathMeta);
    }
    if (data.containsKey('local_path')) {
      context.handle(
        _localPathMeta,
        localPath.isAcceptableOrUnknown(data['local_path']!, _localPathMeta),
      );
    } else if (isInserting) {
      context.missing(_localPathMeta);
    }
    if (data.containsKey('tier')) {
      context.handle(
        _tierMeta,
        tier.isAcceptableOrUnknown(data['tier']!, _tierMeta),
      );
    } else if (isInserting) {
      context.missing(_tierMeta);
    }
    if (data.containsKey('subject')) {
      context.handle(
        _subjectMeta,
        subject.isAcceptableOrUnknown(data['subject']!, _subjectMeta),
      );
    }
    if (data.containsKey('size_bytes')) {
      context.handle(
        _sizeBytesMeta,
        sizeBytes.isAcceptableOrUnknown(data['size_bytes']!, _sizeBytesMeta),
      );
    }
    if (data.containsKey('fingerprint')) {
      context.handle(
        _fingerprintMeta,
        fingerprint.isAcceptableOrUnknown(
          data['fingerprint']!,
          _fingerprintMeta,
        ),
      );
    }
    if (data.containsKey('last_accessed_at')) {
      context.handle(
        _lastAccessedAtMeta,
        lastAccessedAt.isAcceptableOrUnknown(
          data['last_accessed_at']!,
          _lastAccessedAtMeta,
        ),
      );
    } else if (isInserting) {
      context.missing(_lastAccessedAtMeta);
    }
    if (data.containsKey('remote_has_update')) {
      context.handle(
        _remoteHasUpdateMeta,
        remoteHasUpdate.isAcceptableOrUnknown(
          data['remote_has_update']!,
          _remoteHasUpdateMeta,
        ),
      );
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {remotePath};
  @override
  CachedFile map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return CachedFile(
      remotePath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}remote_path'],
      )!,
      localPath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}local_path'],
      )!,
      tier: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}tier'],
      )!,
      subject: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}subject'],
      )!,
      sizeBytes: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}size_bytes'],
      )!,
      fingerprint: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}fingerprint'],
      )!,
      lastAccessedAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}last_accessed_at'],
      )!,
      remoteHasUpdate: attachedDatabase.typeMapping.read(
        DriftSqlType.bool,
        data['${effectivePrefix}remote_has_update'],
      )!,
    );
  }

  @override
  $CachedFilesTable createAlias(String alias) {
    return $CachedFilesTable(attachedDatabase, alias);
  }
}

class CachedFile extends DataClass implements Insertable<CachedFile> {
  final String remotePath;
  final String localPath;
  final String tier;
  final String subject;
  final int sizeBytes;
  final String fingerprint;
  final DateTime lastAccessedAt;
  final bool remoteHasUpdate;
  const CachedFile({
    required this.remotePath,
    required this.localPath,
    required this.tier,
    required this.subject,
    required this.sizeBytes,
    required this.fingerprint,
    required this.lastAccessedAt,
    required this.remoteHasUpdate,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['remote_path'] = Variable<String>(remotePath);
    map['local_path'] = Variable<String>(localPath);
    map['tier'] = Variable<String>(tier);
    map['subject'] = Variable<String>(subject);
    map['size_bytes'] = Variable<int>(sizeBytes);
    map['fingerprint'] = Variable<String>(fingerprint);
    map['last_accessed_at'] = Variable<DateTime>(lastAccessedAt);
    map['remote_has_update'] = Variable<bool>(remoteHasUpdate);
    return map;
  }

  CachedFilesCompanion toCompanion(bool nullToAbsent) {
    return CachedFilesCompanion(
      remotePath: Value(remotePath),
      localPath: Value(localPath),
      tier: Value(tier),
      subject: Value(subject),
      sizeBytes: Value(sizeBytes),
      fingerprint: Value(fingerprint),
      lastAccessedAt: Value(lastAccessedAt),
      remoteHasUpdate: Value(remoteHasUpdate),
    );
  }

  factory CachedFile.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return CachedFile(
      remotePath: serializer.fromJson<String>(json['remotePath']),
      localPath: serializer.fromJson<String>(json['localPath']),
      tier: serializer.fromJson<String>(json['tier']),
      subject: serializer.fromJson<String>(json['subject']),
      sizeBytes: serializer.fromJson<int>(json['sizeBytes']),
      fingerprint: serializer.fromJson<String>(json['fingerprint']),
      lastAccessedAt: serializer.fromJson<DateTime>(json['lastAccessedAt']),
      remoteHasUpdate: serializer.fromJson<bool>(json['remoteHasUpdate']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'remotePath': serializer.toJson<String>(remotePath),
      'localPath': serializer.toJson<String>(localPath),
      'tier': serializer.toJson<String>(tier),
      'subject': serializer.toJson<String>(subject),
      'sizeBytes': serializer.toJson<int>(sizeBytes),
      'fingerprint': serializer.toJson<String>(fingerprint),
      'lastAccessedAt': serializer.toJson<DateTime>(lastAccessedAt),
      'remoteHasUpdate': serializer.toJson<bool>(remoteHasUpdate),
    };
  }

  CachedFile copyWith({
    String? remotePath,
    String? localPath,
    String? tier,
    String? subject,
    int? sizeBytes,
    String? fingerprint,
    DateTime? lastAccessedAt,
    bool? remoteHasUpdate,
  }) => CachedFile(
    remotePath: remotePath ?? this.remotePath,
    localPath: localPath ?? this.localPath,
    tier: tier ?? this.tier,
    subject: subject ?? this.subject,
    sizeBytes: sizeBytes ?? this.sizeBytes,
    fingerprint: fingerprint ?? this.fingerprint,
    lastAccessedAt: lastAccessedAt ?? this.lastAccessedAt,
    remoteHasUpdate: remoteHasUpdate ?? this.remoteHasUpdate,
  );
  CachedFile copyWithCompanion(CachedFilesCompanion data) {
    return CachedFile(
      remotePath: data.remotePath.present
          ? data.remotePath.value
          : this.remotePath,
      localPath: data.localPath.present ? data.localPath.value : this.localPath,
      tier: data.tier.present ? data.tier.value : this.tier,
      subject: data.subject.present ? data.subject.value : this.subject,
      sizeBytes: data.sizeBytes.present ? data.sizeBytes.value : this.sizeBytes,
      fingerprint: data.fingerprint.present
          ? data.fingerprint.value
          : this.fingerprint,
      lastAccessedAt: data.lastAccessedAt.present
          ? data.lastAccessedAt.value
          : this.lastAccessedAt,
      remoteHasUpdate: data.remoteHasUpdate.present
          ? data.remoteHasUpdate.value
          : this.remoteHasUpdate,
    );
  }

  @override
  String toString() {
    return (StringBuffer('CachedFile(')
          ..write('remotePath: $remotePath, ')
          ..write('localPath: $localPath, ')
          ..write('tier: $tier, ')
          ..write('subject: $subject, ')
          ..write('sizeBytes: $sizeBytes, ')
          ..write('fingerprint: $fingerprint, ')
          ..write('lastAccessedAt: $lastAccessedAt, ')
          ..write('remoteHasUpdate: $remoteHasUpdate')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode => Object.hash(
    remotePath,
    localPath,
    tier,
    subject,
    sizeBytes,
    fingerprint,
    lastAccessedAt,
    remoteHasUpdate,
  );
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is CachedFile &&
          other.remotePath == this.remotePath &&
          other.localPath == this.localPath &&
          other.tier == this.tier &&
          other.subject == this.subject &&
          other.sizeBytes == this.sizeBytes &&
          other.fingerprint == this.fingerprint &&
          other.lastAccessedAt == this.lastAccessedAt &&
          other.remoteHasUpdate == this.remoteHasUpdate);
}

class CachedFilesCompanion extends UpdateCompanion<CachedFile> {
  final Value<String> remotePath;
  final Value<String> localPath;
  final Value<String> tier;
  final Value<String> subject;
  final Value<int> sizeBytes;
  final Value<String> fingerprint;
  final Value<DateTime> lastAccessedAt;
  final Value<bool> remoteHasUpdate;
  final Value<int> rowid;
  const CachedFilesCompanion({
    this.remotePath = const Value.absent(),
    this.localPath = const Value.absent(),
    this.tier = const Value.absent(),
    this.subject = const Value.absent(),
    this.sizeBytes = const Value.absent(),
    this.fingerprint = const Value.absent(),
    this.lastAccessedAt = const Value.absent(),
    this.remoteHasUpdate = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  CachedFilesCompanion.insert({
    required String remotePath,
    required String localPath,
    required String tier,
    this.subject = const Value.absent(),
    this.sizeBytes = const Value.absent(),
    this.fingerprint = const Value.absent(),
    required DateTime lastAccessedAt,
    this.remoteHasUpdate = const Value.absent(),
    this.rowid = const Value.absent(),
  }) : remotePath = Value(remotePath),
       localPath = Value(localPath),
       tier = Value(tier),
       lastAccessedAt = Value(lastAccessedAt);
  static Insertable<CachedFile> custom({
    Expression<String>? remotePath,
    Expression<String>? localPath,
    Expression<String>? tier,
    Expression<String>? subject,
    Expression<int>? sizeBytes,
    Expression<String>? fingerprint,
    Expression<DateTime>? lastAccessedAt,
    Expression<bool>? remoteHasUpdate,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (remotePath != null) 'remote_path': remotePath,
      if (localPath != null) 'local_path': localPath,
      if (tier != null) 'tier': tier,
      if (subject != null) 'subject': subject,
      if (sizeBytes != null) 'size_bytes': sizeBytes,
      if (fingerprint != null) 'fingerprint': fingerprint,
      if (lastAccessedAt != null) 'last_accessed_at': lastAccessedAt,
      if (remoteHasUpdate != null) 'remote_has_update': remoteHasUpdate,
      if (rowid != null) 'rowid': rowid,
    });
  }

  CachedFilesCompanion copyWith({
    Value<String>? remotePath,
    Value<String>? localPath,
    Value<String>? tier,
    Value<String>? subject,
    Value<int>? sizeBytes,
    Value<String>? fingerprint,
    Value<DateTime>? lastAccessedAt,
    Value<bool>? remoteHasUpdate,
    Value<int>? rowid,
  }) {
    return CachedFilesCompanion(
      remotePath: remotePath ?? this.remotePath,
      localPath: localPath ?? this.localPath,
      tier: tier ?? this.tier,
      subject: subject ?? this.subject,
      sizeBytes: sizeBytes ?? this.sizeBytes,
      fingerprint: fingerprint ?? this.fingerprint,
      lastAccessedAt: lastAccessedAt ?? this.lastAccessedAt,
      remoteHasUpdate: remoteHasUpdate ?? this.remoteHasUpdate,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (remotePath.present) {
      map['remote_path'] = Variable<String>(remotePath.value);
    }
    if (localPath.present) {
      map['local_path'] = Variable<String>(localPath.value);
    }
    if (tier.present) {
      map['tier'] = Variable<String>(tier.value);
    }
    if (subject.present) {
      map['subject'] = Variable<String>(subject.value);
    }
    if (sizeBytes.present) {
      map['size_bytes'] = Variable<int>(sizeBytes.value);
    }
    if (fingerprint.present) {
      map['fingerprint'] = Variable<String>(fingerprint.value);
    }
    if (lastAccessedAt.present) {
      map['last_accessed_at'] = Variable<DateTime>(lastAccessedAt.value);
    }
    if (remoteHasUpdate.present) {
      map['remote_has_update'] = Variable<bool>(remoteHasUpdate.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('CachedFilesCompanion(')
          ..write('remotePath: $remotePath, ')
          ..write('localPath: $localPath, ')
          ..write('tier: $tier, ')
          ..write('subject: $subject, ')
          ..write('sizeBytes: $sizeBytes, ')
          ..write('fingerprint: $fingerprint, ')
          ..write('lastAccessedAt: $lastAccessedAt, ')
          ..write('remoteHasUpdate: $remoteHasUpdate, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

class $DownloadTasksTable extends DownloadTasks
    with TableInfo<$DownloadTasksTable, DownloadTask> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $DownloadTasksTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _idMeta = const VerificationMeta('id');
  @override
  late final GeneratedColumn<String> id = GeneratedColumn<String>(
    'id',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _remotePathMeta = const VerificationMeta(
    'remotePath',
  );
  @override
  late final GeneratedColumn<String> remotePath = GeneratedColumn<String>(
    'remote_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _fileNameMeta = const VerificationMeta(
    'fileName',
  );
  @override
  late final GeneratedColumn<String> fileName = GeneratedColumn<String>(
    'file_name',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _subjectMeta = const VerificationMeta(
    'subject',
  );
  @override
  late final GeneratedColumn<String> subject = GeneratedColumn<String>(
    'subject',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _tierMeta = const VerificationMeta('tier');
  @override
  late final GeneratedColumn<String> tier = GeneratedColumn<String>(
    'tier',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _statusMeta = const VerificationMeta('status');
  @override
  late final GeneratedColumn<String> status = GeneratedColumn<String>(
    'status',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _priorityMeta = const VerificationMeta(
    'priority',
  );
  @override
  late final GeneratedColumn<int> priority = GeneratedColumn<int>(
    'priority',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(1),
  );
  static const VerificationMeta _expectedSizeMeta = const VerificationMeta(
    'expectedSize',
  );
  @override
  late final GeneratedColumn<int> expectedSize = GeneratedColumn<int>(
    'expected_size',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _downloadedBytesMeta = const VerificationMeta(
    'downloadedBytes',
  );
  @override
  late final GeneratedColumn<int> downloadedBytes = GeneratedColumn<int>(
    'downloaded_bytes',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _etagMeta = const VerificationMeta('etag');
  @override
  late final GeneratedColumn<String> etag = GeneratedColumn<String>(
    'etag',
    aliasedName,
    true,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
  );
  static const VerificationMeta _modifiedMeta = const VerificationMeta(
    'modified',
  );
  @override
  late final GeneratedColumn<String> modified = GeneratedColumn<String>(
    'modified',
    aliasedName,
    true,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
  );
  static const VerificationMeta _localPathMeta = const VerificationMeta(
    'localPath',
  );
  @override
  late final GeneratedColumn<String> localPath = GeneratedColumn<String>(
    'local_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _partPathMeta = const VerificationMeta(
    'partPath',
  );
  @override
  late final GeneratedColumn<String> partPath = GeneratedColumn<String>(
    'part_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _activeMirrorMeta = const VerificationMeta(
    'activeMirror',
  );
  @override
  late final GeneratedColumn<String> activeMirror = GeneratedColumn<String>(
    'active_mirror',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _retryCountMeta = const VerificationMeta(
    'retryCount',
  );
  @override
  late final GeneratedColumn<int> retryCount = GeneratedColumn<int>(
    'retry_count',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _errorMessageMeta = const VerificationMeta(
    'errorMessage',
  );
  @override
  late final GeneratedColumn<String> errorMessage = GeneratedColumn<String>(
    'error_message',
    aliasedName,
    true,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
  );
  static const VerificationMeta _createdAtMeta = const VerificationMeta(
    'createdAt',
  );
  @override
  late final GeneratedColumn<DateTime> createdAt = GeneratedColumn<DateTime>(
    'created_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _updatedAtMeta = const VerificationMeta(
    'updatedAt',
  );
  @override
  late final GeneratedColumn<DateTime> updatedAt = GeneratedColumn<DateTime>(
    'updated_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  @override
  List<GeneratedColumn> get $columns => [
    id,
    remotePath,
    fileName,
    subject,
    tier,
    status,
    priority,
    expectedSize,
    downloadedBytes,
    etag,
    modified,
    localPath,
    partPath,
    activeMirror,
    retryCount,
    errorMessage,
    createdAt,
    updatedAt,
  ];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'download_tasks';
  @override
  VerificationContext validateIntegrity(
    Insertable<DownloadTask> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('id')) {
      context.handle(_idMeta, id.isAcceptableOrUnknown(data['id']!, _idMeta));
    } else if (isInserting) {
      context.missing(_idMeta);
    }
    if (data.containsKey('remote_path')) {
      context.handle(
        _remotePathMeta,
        remotePath.isAcceptableOrUnknown(data['remote_path']!, _remotePathMeta),
      );
    } else if (isInserting) {
      context.missing(_remotePathMeta);
    }
    if (data.containsKey('file_name')) {
      context.handle(
        _fileNameMeta,
        fileName.isAcceptableOrUnknown(data['file_name']!, _fileNameMeta),
      );
    } else if (isInserting) {
      context.missing(_fileNameMeta);
    }
    if (data.containsKey('subject')) {
      context.handle(
        _subjectMeta,
        subject.isAcceptableOrUnknown(data['subject']!, _subjectMeta),
      );
    }
    if (data.containsKey('tier')) {
      context.handle(
        _tierMeta,
        tier.isAcceptableOrUnknown(data['tier']!, _tierMeta),
      );
    } else if (isInserting) {
      context.missing(_tierMeta);
    }
    if (data.containsKey('status')) {
      context.handle(
        _statusMeta,
        status.isAcceptableOrUnknown(data['status']!, _statusMeta),
      );
    } else if (isInserting) {
      context.missing(_statusMeta);
    }
    if (data.containsKey('priority')) {
      context.handle(
        _priorityMeta,
        priority.isAcceptableOrUnknown(data['priority']!, _priorityMeta),
      );
    }
    if (data.containsKey('expected_size')) {
      context.handle(
        _expectedSizeMeta,
        expectedSize.isAcceptableOrUnknown(
          data['expected_size']!,
          _expectedSizeMeta,
        ),
      );
    }
    if (data.containsKey('downloaded_bytes')) {
      context.handle(
        _downloadedBytesMeta,
        downloadedBytes.isAcceptableOrUnknown(
          data['downloaded_bytes']!,
          _downloadedBytesMeta,
        ),
      );
    }
    if (data.containsKey('etag')) {
      context.handle(
        _etagMeta,
        etag.isAcceptableOrUnknown(data['etag']!, _etagMeta),
      );
    }
    if (data.containsKey('modified')) {
      context.handle(
        _modifiedMeta,
        modified.isAcceptableOrUnknown(data['modified']!, _modifiedMeta),
      );
    }
    if (data.containsKey('local_path')) {
      context.handle(
        _localPathMeta,
        localPath.isAcceptableOrUnknown(data['local_path']!, _localPathMeta),
      );
    } else if (isInserting) {
      context.missing(_localPathMeta);
    }
    if (data.containsKey('part_path')) {
      context.handle(
        _partPathMeta,
        partPath.isAcceptableOrUnknown(data['part_path']!, _partPathMeta),
      );
    } else if (isInserting) {
      context.missing(_partPathMeta);
    }
    if (data.containsKey('active_mirror')) {
      context.handle(
        _activeMirrorMeta,
        activeMirror.isAcceptableOrUnknown(
          data['active_mirror']!,
          _activeMirrorMeta,
        ),
      );
    }
    if (data.containsKey('retry_count')) {
      context.handle(
        _retryCountMeta,
        retryCount.isAcceptableOrUnknown(data['retry_count']!, _retryCountMeta),
      );
    }
    if (data.containsKey('error_message')) {
      context.handle(
        _errorMessageMeta,
        errorMessage.isAcceptableOrUnknown(
          data['error_message']!,
          _errorMessageMeta,
        ),
      );
    }
    if (data.containsKey('created_at')) {
      context.handle(
        _createdAtMeta,
        createdAt.isAcceptableOrUnknown(data['created_at']!, _createdAtMeta),
      );
    } else if (isInserting) {
      context.missing(_createdAtMeta);
    }
    if (data.containsKey('updated_at')) {
      context.handle(
        _updatedAtMeta,
        updatedAt.isAcceptableOrUnknown(data['updated_at']!, _updatedAtMeta),
      );
    } else if (isInserting) {
      context.missing(_updatedAtMeta);
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {id};
  @override
  DownloadTask map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return DownloadTask(
      id: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}id'],
      )!,
      remotePath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}remote_path'],
      )!,
      fileName: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}file_name'],
      )!,
      subject: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}subject'],
      )!,
      tier: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}tier'],
      )!,
      status: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}status'],
      )!,
      priority: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}priority'],
      )!,
      expectedSize: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}expected_size'],
      )!,
      downloadedBytes: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}downloaded_bytes'],
      )!,
      etag: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}etag'],
      ),
      modified: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}modified'],
      ),
      localPath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}local_path'],
      )!,
      partPath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}part_path'],
      )!,
      activeMirror: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}active_mirror'],
      )!,
      retryCount: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}retry_count'],
      )!,
      errorMessage: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}error_message'],
      ),
      createdAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}created_at'],
      )!,
      updatedAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}updated_at'],
      )!,
    );
  }

  @override
  $DownloadTasksTable createAlias(String alias) {
    return $DownloadTasksTable(attachedDatabase, alias);
  }
}

class DownloadTask extends DataClass implements Insertable<DownloadTask> {
  final String id;
  final String remotePath;
  final String fileName;
  final String subject;
  final String tier;
  final String status;
  final int priority;
  final int expectedSize;
  final int downloadedBytes;
  final String? etag;
  final String? modified;
  final String localPath;
  final String partPath;
  final String activeMirror;
  final int retryCount;
  final String? errorMessage;
  final DateTime createdAt;
  final DateTime updatedAt;
  const DownloadTask({
    required this.id,
    required this.remotePath,
    required this.fileName,
    required this.subject,
    required this.tier,
    required this.status,
    required this.priority,
    required this.expectedSize,
    required this.downloadedBytes,
    this.etag,
    this.modified,
    required this.localPath,
    required this.partPath,
    required this.activeMirror,
    required this.retryCount,
    this.errorMessage,
    required this.createdAt,
    required this.updatedAt,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['id'] = Variable<String>(id);
    map['remote_path'] = Variable<String>(remotePath);
    map['file_name'] = Variable<String>(fileName);
    map['subject'] = Variable<String>(subject);
    map['tier'] = Variable<String>(tier);
    map['status'] = Variable<String>(status);
    map['priority'] = Variable<int>(priority);
    map['expected_size'] = Variable<int>(expectedSize);
    map['downloaded_bytes'] = Variable<int>(downloadedBytes);
    if (!nullToAbsent || etag != null) {
      map['etag'] = Variable<String>(etag);
    }
    if (!nullToAbsent || modified != null) {
      map['modified'] = Variable<String>(modified);
    }
    map['local_path'] = Variable<String>(localPath);
    map['part_path'] = Variable<String>(partPath);
    map['active_mirror'] = Variable<String>(activeMirror);
    map['retry_count'] = Variable<int>(retryCount);
    if (!nullToAbsent || errorMessage != null) {
      map['error_message'] = Variable<String>(errorMessage);
    }
    map['created_at'] = Variable<DateTime>(createdAt);
    map['updated_at'] = Variable<DateTime>(updatedAt);
    return map;
  }

  DownloadTasksCompanion toCompanion(bool nullToAbsent) {
    return DownloadTasksCompanion(
      id: Value(id),
      remotePath: Value(remotePath),
      fileName: Value(fileName),
      subject: Value(subject),
      tier: Value(tier),
      status: Value(status),
      priority: Value(priority),
      expectedSize: Value(expectedSize),
      downloadedBytes: Value(downloadedBytes),
      etag: etag == null && nullToAbsent ? const Value.absent() : Value(etag),
      modified: modified == null && nullToAbsent
          ? const Value.absent()
          : Value(modified),
      localPath: Value(localPath),
      partPath: Value(partPath),
      activeMirror: Value(activeMirror),
      retryCount: Value(retryCount),
      errorMessage: errorMessage == null && nullToAbsent
          ? const Value.absent()
          : Value(errorMessage),
      createdAt: Value(createdAt),
      updatedAt: Value(updatedAt),
    );
  }

  factory DownloadTask.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return DownloadTask(
      id: serializer.fromJson<String>(json['id']),
      remotePath: serializer.fromJson<String>(json['remotePath']),
      fileName: serializer.fromJson<String>(json['fileName']),
      subject: serializer.fromJson<String>(json['subject']),
      tier: serializer.fromJson<String>(json['tier']),
      status: serializer.fromJson<String>(json['status']),
      priority: serializer.fromJson<int>(json['priority']),
      expectedSize: serializer.fromJson<int>(json['expectedSize']),
      downloadedBytes: serializer.fromJson<int>(json['downloadedBytes']),
      etag: serializer.fromJson<String?>(json['etag']),
      modified: serializer.fromJson<String?>(json['modified']),
      localPath: serializer.fromJson<String>(json['localPath']),
      partPath: serializer.fromJson<String>(json['partPath']),
      activeMirror: serializer.fromJson<String>(json['activeMirror']),
      retryCount: serializer.fromJson<int>(json['retryCount']),
      errorMessage: serializer.fromJson<String?>(json['errorMessage']),
      createdAt: serializer.fromJson<DateTime>(json['createdAt']),
      updatedAt: serializer.fromJson<DateTime>(json['updatedAt']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'id': serializer.toJson<String>(id),
      'remotePath': serializer.toJson<String>(remotePath),
      'fileName': serializer.toJson<String>(fileName),
      'subject': serializer.toJson<String>(subject),
      'tier': serializer.toJson<String>(tier),
      'status': serializer.toJson<String>(status),
      'priority': serializer.toJson<int>(priority),
      'expectedSize': serializer.toJson<int>(expectedSize),
      'downloadedBytes': serializer.toJson<int>(downloadedBytes),
      'etag': serializer.toJson<String?>(etag),
      'modified': serializer.toJson<String?>(modified),
      'localPath': serializer.toJson<String>(localPath),
      'partPath': serializer.toJson<String>(partPath),
      'activeMirror': serializer.toJson<String>(activeMirror),
      'retryCount': serializer.toJson<int>(retryCount),
      'errorMessage': serializer.toJson<String?>(errorMessage),
      'createdAt': serializer.toJson<DateTime>(createdAt),
      'updatedAt': serializer.toJson<DateTime>(updatedAt),
    };
  }

  DownloadTask copyWith({
    String? id,
    String? remotePath,
    String? fileName,
    String? subject,
    String? tier,
    String? status,
    int? priority,
    int? expectedSize,
    int? downloadedBytes,
    Value<String?> etag = const Value.absent(),
    Value<String?> modified = const Value.absent(),
    String? localPath,
    String? partPath,
    String? activeMirror,
    int? retryCount,
    Value<String?> errorMessage = const Value.absent(),
    DateTime? createdAt,
    DateTime? updatedAt,
  }) => DownloadTask(
    id: id ?? this.id,
    remotePath: remotePath ?? this.remotePath,
    fileName: fileName ?? this.fileName,
    subject: subject ?? this.subject,
    tier: tier ?? this.tier,
    status: status ?? this.status,
    priority: priority ?? this.priority,
    expectedSize: expectedSize ?? this.expectedSize,
    downloadedBytes: downloadedBytes ?? this.downloadedBytes,
    etag: etag.present ? etag.value : this.etag,
    modified: modified.present ? modified.value : this.modified,
    localPath: localPath ?? this.localPath,
    partPath: partPath ?? this.partPath,
    activeMirror: activeMirror ?? this.activeMirror,
    retryCount: retryCount ?? this.retryCount,
    errorMessage: errorMessage.present ? errorMessage.value : this.errorMessage,
    createdAt: createdAt ?? this.createdAt,
    updatedAt: updatedAt ?? this.updatedAt,
  );
  DownloadTask copyWithCompanion(DownloadTasksCompanion data) {
    return DownloadTask(
      id: data.id.present ? data.id.value : this.id,
      remotePath: data.remotePath.present
          ? data.remotePath.value
          : this.remotePath,
      fileName: data.fileName.present ? data.fileName.value : this.fileName,
      subject: data.subject.present ? data.subject.value : this.subject,
      tier: data.tier.present ? data.tier.value : this.tier,
      status: data.status.present ? data.status.value : this.status,
      priority: data.priority.present ? data.priority.value : this.priority,
      expectedSize: data.expectedSize.present
          ? data.expectedSize.value
          : this.expectedSize,
      downloadedBytes: data.downloadedBytes.present
          ? data.downloadedBytes.value
          : this.downloadedBytes,
      etag: data.etag.present ? data.etag.value : this.etag,
      modified: data.modified.present ? data.modified.value : this.modified,
      localPath: data.localPath.present ? data.localPath.value : this.localPath,
      partPath: data.partPath.present ? data.partPath.value : this.partPath,
      activeMirror: data.activeMirror.present
          ? data.activeMirror.value
          : this.activeMirror,
      retryCount: data.retryCount.present
          ? data.retryCount.value
          : this.retryCount,
      errorMessage: data.errorMessage.present
          ? data.errorMessage.value
          : this.errorMessage,
      createdAt: data.createdAt.present ? data.createdAt.value : this.createdAt,
      updatedAt: data.updatedAt.present ? data.updatedAt.value : this.updatedAt,
    );
  }

  @override
  String toString() {
    return (StringBuffer('DownloadTask(')
          ..write('id: $id, ')
          ..write('remotePath: $remotePath, ')
          ..write('fileName: $fileName, ')
          ..write('subject: $subject, ')
          ..write('tier: $tier, ')
          ..write('status: $status, ')
          ..write('priority: $priority, ')
          ..write('expectedSize: $expectedSize, ')
          ..write('downloadedBytes: $downloadedBytes, ')
          ..write('etag: $etag, ')
          ..write('modified: $modified, ')
          ..write('localPath: $localPath, ')
          ..write('partPath: $partPath, ')
          ..write('activeMirror: $activeMirror, ')
          ..write('retryCount: $retryCount, ')
          ..write('errorMessage: $errorMessage, ')
          ..write('createdAt: $createdAt, ')
          ..write('updatedAt: $updatedAt')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode => Object.hash(
    id,
    remotePath,
    fileName,
    subject,
    tier,
    status,
    priority,
    expectedSize,
    downloadedBytes,
    etag,
    modified,
    localPath,
    partPath,
    activeMirror,
    retryCount,
    errorMessage,
    createdAt,
    updatedAt,
  );
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is DownloadTask &&
          other.id == this.id &&
          other.remotePath == this.remotePath &&
          other.fileName == this.fileName &&
          other.subject == this.subject &&
          other.tier == this.tier &&
          other.status == this.status &&
          other.priority == this.priority &&
          other.expectedSize == this.expectedSize &&
          other.downloadedBytes == this.downloadedBytes &&
          other.etag == this.etag &&
          other.modified == this.modified &&
          other.localPath == this.localPath &&
          other.partPath == this.partPath &&
          other.activeMirror == this.activeMirror &&
          other.retryCount == this.retryCount &&
          other.errorMessage == this.errorMessage &&
          other.createdAt == this.createdAt &&
          other.updatedAt == this.updatedAt);
}

class DownloadTasksCompanion extends UpdateCompanion<DownloadTask> {
  final Value<String> id;
  final Value<String> remotePath;
  final Value<String> fileName;
  final Value<String> subject;
  final Value<String> tier;
  final Value<String> status;
  final Value<int> priority;
  final Value<int> expectedSize;
  final Value<int> downloadedBytes;
  final Value<String?> etag;
  final Value<String?> modified;
  final Value<String> localPath;
  final Value<String> partPath;
  final Value<String> activeMirror;
  final Value<int> retryCount;
  final Value<String?> errorMessage;
  final Value<DateTime> createdAt;
  final Value<DateTime> updatedAt;
  final Value<int> rowid;
  const DownloadTasksCompanion({
    this.id = const Value.absent(),
    this.remotePath = const Value.absent(),
    this.fileName = const Value.absent(),
    this.subject = const Value.absent(),
    this.tier = const Value.absent(),
    this.status = const Value.absent(),
    this.priority = const Value.absent(),
    this.expectedSize = const Value.absent(),
    this.downloadedBytes = const Value.absent(),
    this.etag = const Value.absent(),
    this.modified = const Value.absent(),
    this.localPath = const Value.absent(),
    this.partPath = const Value.absent(),
    this.activeMirror = const Value.absent(),
    this.retryCount = const Value.absent(),
    this.errorMessage = const Value.absent(),
    this.createdAt = const Value.absent(),
    this.updatedAt = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  DownloadTasksCompanion.insert({
    required String id,
    required String remotePath,
    required String fileName,
    this.subject = const Value.absent(),
    required String tier,
    required String status,
    this.priority = const Value.absent(),
    this.expectedSize = const Value.absent(),
    this.downloadedBytes = const Value.absent(),
    this.etag = const Value.absent(),
    this.modified = const Value.absent(),
    required String localPath,
    required String partPath,
    this.activeMirror = const Value.absent(),
    this.retryCount = const Value.absent(),
    this.errorMessage = const Value.absent(),
    required DateTime createdAt,
    required DateTime updatedAt,
    this.rowid = const Value.absent(),
  }) : id = Value(id),
       remotePath = Value(remotePath),
       fileName = Value(fileName),
       tier = Value(tier),
       status = Value(status),
       localPath = Value(localPath),
       partPath = Value(partPath),
       createdAt = Value(createdAt),
       updatedAt = Value(updatedAt);
  static Insertable<DownloadTask> custom({
    Expression<String>? id,
    Expression<String>? remotePath,
    Expression<String>? fileName,
    Expression<String>? subject,
    Expression<String>? tier,
    Expression<String>? status,
    Expression<int>? priority,
    Expression<int>? expectedSize,
    Expression<int>? downloadedBytes,
    Expression<String>? etag,
    Expression<String>? modified,
    Expression<String>? localPath,
    Expression<String>? partPath,
    Expression<String>? activeMirror,
    Expression<int>? retryCount,
    Expression<String>? errorMessage,
    Expression<DateTime>? createdAt,
    Expression<DateTime>? updatedAt,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (id != null) 'id': id,
      if (remotePath != null) 'remote_path': remotePath,
      if (fileName != null) 'file_name': fileName,
      if (subject != null) 'subject': subject,
      if (tier != null) 'tier': tier,
      if (status != null) 'status': status,
      if (priority != null) 'priority': priority,
      if (expectedSize != null) 'expected_size': expectedSize,
      if (downloadedBytes != null) 'downloaded_bytes': downloadedBytes,
      if (etag != null) 'etag': etag,
      if (modified != null) 'modified': modified,
      if (localPath != null) 'local_path': localPath,
      if (partPath != null) 'part_path': partPath,
      if (activeMirror != null) 'active_mirror': activeMirror,
      if (retryCount != null) 'retry_count': retryCount,
      if (errorMessage != null) 'error_message': errorMessage,
      if (createdAt != null) 'created_at': createdAt,
      if (updatedAt != null) 'updated_at': updatedAt,
      if (rowid != null) 'rowid': rowid,
    });
  }

  DownloadTasksCompanion copyWith({
    Value<String>? id,
    Value<String>? remotePath,
    Value<String>? fileName,
    Value<String>? subject,
    Value<String>? tier,
    Value<String>? status,
    Value<int>? priority,
    Value<int>? expectedSize,
    Value<int>? downloadedBytes,
    Value<String?>? etag,
    Value<String?>? modified,
    Value<String>? localPath,
    Value<String>? partPath,
    Value<String>? activeMirror,
    Value<int>? retryCount,
    Value<String?>? errorMessage,
    Value<DateTime>? createdAt,
    Value<DateTime>? updatedAt,
    Value<int>? rowid,
  }) {
    return DownloadTasksCompanion(
      id: id ?? this.id,
      remotePath: remotePath ?? this.remotePath,
      fileName: fileName ?? this.fileName,
      subject: subject ?? this.subject,
      tier: tier ?? this.tier,
      status: status ?? this.status,
      priority: priority ?? this.priority,
      expectedSize: expectedSize ?? this.expectedSize,
      downloadedBytes: downloadedBytes ?? this.downloadedBytes,
      etag: etag ?? this.etag,
      modified: modified ?? this.modified,
      localPath: localPath ?? this.localPath,
      partPath: partPath ?? this.partPath,
      activeMirror: activeMirror ?? this.activeMirror,
      retryCount: retryCount ?? this.retryCount,
      errorMessage: errorMessage ?? this.errorMessage,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (id.present) {
      map['id'] = Variable<String>(id.value);
    }
    if (remotePath.present) {
      map['remote_path'] = Variable<String>(remotePath.value);
    }
    if (fileName.present) {
      map['file_name'] = Variable<String>(fileName.value);
    }
    if (subject.present) {
      map['subject'] = Variable<String>(subject.value);
    }
    if (tier.present) {
      map['tier'] = Variable<String>(tier.value);
    }
    if (status.present) {
      map['status'] = Variable<String>(status.value);
    }
    if (priority.present) {
      map['priority'] = Variable<int>(priority.value);
    }
    if (expectedSize.present) {
      map['expected_size'] = Variable<int>(expectedSize.value);
    }
    if (downloadedBytes.present) {
      map['downloaded_bytes'] = Variable<int>(downloadedBytes.value);
    }
    if (etag.present) {
      map['etag'] = Variable<String>(etag.value);
    }
    if (modified.present) {
      map['modified'] = Variable<String>(modified.value);
    }
    if (localPath.present) {
      map['local_path'] = Variable<String>(localPath.value);
    }
    if (partPath.present) {
      map['part_path'] = Variable<String>(partPath.value);
    }
    if (activeMirror.present) {
      map['active_mirror'] = Variable<String>(activeMirror.value);
    }
    if (retryCount.present) {
      map['retry_count'] = Variable<int>(retryCount.value);
    }
    if (errorMessage.present) {
      map['error_message'] = Variable<String>(errorMessage.value);
    }
    if (createdAt.present) {
      map['created_at'] = Variable<DateTime>(createdAt.value);
    }
    if (updatedAt.present) {
      map['updated_at'] = Variable<DateTime>(updatedAt.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('DownloadTasksCompanion(')
          ..write('id: $id, ')
          ..write('remotePath: $remotePath, ')
          ..write('fileName: $fileName, ')
          ..write('subject: $subject, ')
          ..write('tier: $tier, ')
          ..write('status: $status, ')
          ..write('priority: $priority, ')
          ..write('expectedSize: $expectedSize, ')
          ..write('downloadedBytes: $downloadedBytes, ')
          ..write('etag: $etag, ')
          ..write('modified: $modified, ')
          ..write('localPath: $localPath, ')
          ..write('partPath: $partPath, ')
          ..write('activeMirror: $activeMirror, ')
          ..write('retryCount: $retryCount, ')
          ..write('errorMessage: $errorMessage, ')
          ..write('createdAt: $createdAt, ')
          ..write('updatedAt: $updatedAt, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

class $FavoritesTable extends Favorites
    with TableInfo<$FavoritesTable, Favorite> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $FavoritesTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _remotePathMeta = const VerificationMeta(
    'remotePath',
  );
  @override
  late final GeneratedColumn<String> remotePath = GeneratedColumn<String>(
    'remote_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _nameMeta = const VerificationMeta('name');
  @override
  late final GeneratedColumn<String> name = GeneratedColumn<String>(
    'name',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _isDirMeta = const VerificationMeta('isDir');
  @override
  late final GeneratedColumn<bool> isDir = GeneratedColumn<bool>(
    'is_dir',
    aliasedName,
    false,
    type: DriftSqlType.bool,
    requiredDuringInsert: false,
    defaultConstraints: GeneratedColumn.constraintIsAlways(
      'CHECK ("is_dir" IN (0, 1))',
    ),
    defaultValue: const Constant(false),
  );
  static const VerificationMeta _subjectMeta = const VerificationMeta(
    'subject',
  );
  @override
  late final GeneratedColumn<String> subject = GeneratedColumn<String>(
    'subject',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _sizeMeta = const VerificationMeta('size');
  @override
  late final GeneratedColumn<int> size = GeneratedColumn<int>(
    'size',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _createdAtMeta = const VerificationMeta(
    'createdAt',
  );
  @override
  late final GeneratedColumn<DateTime> createdAt = GeneratedColumn<DateTime>(
    'created_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  @override
  List<GeneratedColumn> get $columns => [
    remotePath,
    name,
    isDir,
    subject,
    size,
    createdAt,
  ];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'favorites';
  @override
  VerificationContext validateIntegrity(
    Insertable<Favorite> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('remote_path')) {
      context.handle(
        _remotePathMeta,
        remotePath.isAcceptableOrUnknown(data['remote_path']!, _remotePathMeta),
      );
    } else if (isInserting) {
      context.missing(_remotePathMeta);
    }
    if (data.containsKey('name')) {
      context.handle(
        _nameMeta,
        name.isAcceptableOrUnknown(data['name']!, _nameMeta),
      );
    } else if (isInserting) {
      context.missing(_nameMeta);
    }
    if (data.containsKey('is_dir')) {
      context.handle(
        _isDirMeta,
        isDir.isAcceptableOrUnknown(data['is_dir']!, _isDirMeta),
      );
    }
    if (data.containsKey('subject')) {
      context.handle(
        _subjectMeta,
        subject.isAcceptableOrUnknown(data['subject']!, _subjectMeta),
      );
    }
    if (data.containsKey('size')) {
      context.handle(
        _sizeMeta,
        size.isAcceptableOrUnknown(data['size']!, _sizeMeta),
      );
    }
    if (data.containsKey('created_at')) {
      context.handle(
        _createdAtMeta,
        createdAt.isAcceptableOrUnknown(data['created_at']!, _createdAtMeta),
      );
    } else if (isInserting) {
      context.missing(_createdAtMeta);
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {remotePath};
  @override
  Favorite map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return Favorite(
      remotePath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}remote_path'],
      )!,
      name: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}name'],
      )!,
      isDir: attachedDatabase.typeMapping.read(
        DriftSqlType.bool,
        data['${effectivePrefix}is_dir'],
      )!,
      subject: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}subject'],
      )!,
      size: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}size'],
      )!,
      createdAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}created_at'],
      )!,
    );
  }

  @override
  $FavoritesTable createAlias(String alias) {
    return $FavoritesTable(attachedDatabase, alias);
  }
}

class Favorite extends DataClass implements Insertable<Favorite> {
  final String remotePath;
  final String name;
  final bool isDir;
  final String subject;
  final int size;
  final DateTime createdAt;
  const Favorite({
    required this.remotePath,
    required this.name,
    required this.isDir,
    required this.subject,
    required this.size,
    required this.createdAt,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['remote_path'] = Variable<String>(remotePath);
    map['name'] = Variable<String>(name);
    map['is_dir'] = Variable<bool>(isDir);
    map['subject'] = Variable<String>(subject);
    map['size'] = Variable<int>(size);
    map['created_at'] = Variable<DateTime>(createdAt);
    return map;
  }

  FavoritesCompanion toCompanion(bool nullToAbsent) {
    return FavoritesCompanion(
      remotePath: Value(remotePath),
      name: Value(name),
      isDir: Value(isDir),
      subject: Value(subject),
      size: Value(size),
      createdAt: Value(createdAt),
    );
  }

  factory Favorite.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return Favorite(
      remotePath: serializer.fromJson<String>(json['remotePath']),
      name: serializer.fromJson<String>(json['name']),
      isDir: serializer.fromJson<bool>(json['isDir']),
      subject: serializer.fromJson<String>(json['subject']),
      size: serializer.fromJson<int>(json['size']),
      createdAt: serializer.fromJson<DateTime>(json['createdAt']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'remotePath': serializer.toJson<String>(remotePath),
      'name': serializer.toJson<String>(name),
      'isDir': serializer.toJson<bool>(isDir),
      'subject': serializer.toJson<String>(subject),
      'size': serializer.toJson<int>(size),
      'createdAt': serializer.toJson<DateTime>(createdAt),
    };
  }

  Favorite copyWith({
    String? remotePath,
    String? name,
    bool? isDir,
    String? subject,
    int? size,
    DateTime? createdAt,
  }) => Favorite(
    remotePath: remotePath ?? this.remotePath,
    name: name ?? this.name,
    isDir: isDir ?? this.isDir,
    subject: subject ?? this.subject,
    size: size ?? this.size,
    createdAt: createdAt ?? this.createdAt,
  );
  Favorite copyWithCompanion(FavoritesCompanion data) {
    return Favorite(
      remotePath: data.remotePath.present
          ? data.remotePath.value
          : this.remotePath,
      name: data.name.present ? data.name.value : this.name,
      isDir: data.isDir.present ? data.isDir.value : this.isDir,
      subject: data.subject.present ? data.subject.value : this.subject,
      size: data.size.present ? data.size.value : this.size,
      createdAt: data.createdAt.present ? data.createdAt.value : this.createdAt,
    );
  }

  @override
  String toString() {
    return (StringBuffer('Favorite(')
          ..write('remotePath: $remotePath, ')
          ..write('name: $name, ')
          ..write('isDir: $isDir, ')
          ..write('subject: $subject, ')
          ..write('size: $size, ')
          ..write('createdAt: $createdAt')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode =>
      Object.hash(remotePath, name, isDir, subject, size, createdAt);
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is Favorite &&
          other.remotePath == this.remotePath &&
          other.name == this.name &&
          other.isDir == this.isDir &&
          other.subject == this.subject &&
          other.size == this.size &&
          other.createdAt == this.createdAt);
}

class FavoritesCompanion extends UpdateCompanion<Favorite> {
  final Value<String> remotePath;
  final Value<String> name;
  final Value<bool> isDir;
  final Value<String> subject;
  final Value<int> size;
  final Value<DateTime> createdAt;
  final Value<int> rowid;
  const FavoritesCompanion({
    this.remotePath = const Value.absent(),
    this.name = const Value.absent(),
    this.isDir = const Value.absent(),
    this.subject = const Value.absent(),
    this.size = const Value.absent(),
    this.createdAt = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  FavoritesCompanion.insert({
    required String remotePath,
    required String name,
    this.isDir = const Value.absent(),
    this.subject = const Value.absent(),
    this.size = const Value.absent(),
    required DateTime createdAt,
    this.rowid = const Value.absent(),
  }) : remotePath = Value(remotePath),
       name = Value(name),
       createdAt = Value(createdAt);
  static Insertable<Favorite> custom({
    Expression<String>? remotePath,
    Expression<String>? name,
    Expression<bool>? isDir,
    Expression<String>? subject,
    Expression<int>? size,
    Expression<DateTime>? createdAt,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (remotePath != null) 'remote_path': remotePath,
      if (name != null) 'name': name,
      if (isDir != null) 'is_dir': isDir,
      if (subject != null) 'subject': subject,
      if (size != null) 'size': size,
      if (createdAt != null) 'created_at': createdAt,
      if (rowid != null) 'rowid': rowid,
    });
  }

  FavoritesCompanion copyWith({
    Value<String>? remotePath,
    Value<String>? name,
    Value<bool>? isDir,
    Value<String>? subject,
    Value<int>? size,
    Value<DateTime>? createdAt,
    Value<int>? rowid,
  }) {
    return FavoritesCompanion(
      remotePath: remotePath ?? this.remotePath,
      name: name ?? this.name,
      isDir: isDir ?? this.isDir,
      subject: subject ?? this.subject,
      size: size ?? this.size,
      createdAt: createdAt ?? this.createdAt,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (remotePath.present) {
      map['remote_path'] = Variable<String>(remotePath.value);
    }
    if (name.present) {
      map['name'] = Variable<String>(name.value);
    }
    if (isDir.present) {
      map['is_dir'] = Variable<bool>(isDir.value);
    }
    if (subject.present) {
      map['subject'] = Variable<String>(subject.value);
    }
    if (size.present) {
      map['size'] = Variable<int>(size.value);
    }
    if (createdAt.present) {
      map['created_at'] = Variable<DateTime>(createdAt.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('FavoritesCompanion(')
          ..write('remotePath: $remotePath, ')
          ..write('name: $name, ')
          ..write('isDir: $isDir, ')
          ..write('subject: $subject, ')
          ..write('size: $size, ')
          ..write('createdAt: $createdAt, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

class $RecentItemsTable extends RecentItems
    with TableInfo<$RecentItemsTable, RecentItem> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $RecentItemsTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _remotePathMeta = const VerificationMeta(
    'remotePath',
  );
  @override
  late final GeneratedColumn<String> remotePath = GeneratedColumn<String>(
    'remote_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _nameMeta = const VerificationMeta('name');
  @override
  late final GeneratedColumn<String> name = GeneratedColumn<String>(
    'name',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _subjectMeta = const VerificationMeta(
    'subject',
  );
  @override
  late final GeneratedColumn<String> subject = GeneratedColumn<String>(
    'subject',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _sizeMeta = const VerificationMeta('size');
  @override
  late final GeneratedColumn<int> size = GeneratedColumn<int>(
    'size',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _extMeta = const VerificationMeta('ext');
  @override
  late final GeneratedColumn<String> ext = GeneratedColumn<String>(
    'ext',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: false,
    defaultValue: const Constant(''),
  );
  static const VerificationMeta _lastOpenedAtMeta = const VerificationMeta(
    'lastOpenedAt',
  );
  @override
  late final GeneratedColumn<DateTime> lastOpenedAt = GeneratedColumn<DateTime>(
    'last_opened_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _lastPageMeta = const VerificationMeta(
    'lastPage',
  );
  @override
  late final GeneratedColumn<int> lastPage = GeneratedColumn<int>(
    'last_page',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(1),
  );
  static const VerificationMeta _totalPagesMeta = const VerificationMeta(
    'totalPages',
  );
  @override
  late final GeneratedColumn<int> totalPages = GeneratedColumn<int>(
    'total_pages',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  @override
  List<GeneratedColumn> get $columns => [
    remotePath,
    name,
    subject,
    size,
    ext,
    lastOpenedAt,
    lastPage,
    totalPages,
  ];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'recent_items';
  @override
  VerificationContext validateIntegrity(
    Insertable<RecentItem> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('remote_path')) {
      context.handle(
        _remotePathMeta,
        remotePath.isAcceptableOrUnknown(data['remote_path']!, _remotePathMeta),
      );
    } else if (isInserting) {
      context.missing(_remotePathMeta);
    }
    if (data.containsKey('name')) {
      context.handle(
        _nameMeta,
        name.isAcceptableOrUnknown(data['name']!, _nameMeta),
      );
    } else if (isInserting) {
      context.missing(_nameMeta);
    }
    if (data.containsKey('subject')) {
      context.handle(
        _subjectMeta,
        subject.isAcceptableOrUnknown(data['subject']!, _subjectMeta),
      );
    }
    if (data.containsKey('size')) {
      context.handle(
        _sizeMeta,
        size.isAcceptableOrUnknown(data['size']!, _sizeMeta),
      );
    }
    if (data.containsKey('ext')) {
      context.handle(
        _extMeta,
        ext.isAcceptableOrUnknown(data['ext']!, _extMeta),
      );
    }
    if (data.containsKey('last_opened_at')) {
      context.handle(
        _lastOpenedAtMeta,
        lastOpenedAt.isAcceptableOrUnknown(
          data['last_opened_at']!,
          _lastOpenedAtMeta,
        ),
      );
    } else if (isInserting) {
      context.missing(_lastOpenedAtMeta);
    }
    if (data.containsKey('last_page')) {
      context.handle(
        _lastPageMeta,
        lastPage.isAcceptableOrUnknown(data['last_page']!, _lastPageMeta),
      );
    }
    if (data.containsKey('total_pages')) {
      context.handle(
        _totalPagesMeta,
        totalPages.isAcceptableOrUnknown(data['total_pages']!, _totalPagesMeta),
      );
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {remotePath};
  @override
  RecentItem map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return RecentItem(
      remotePath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}remote_path'],
      )!,
      name: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}name'],
      )!,
      subject: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}subject'],
      )!,
      size: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}size'],
      )!,
      ext: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}ext'],
      )!,
      lastOpenedAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}last_opened_at'],
      )!,
      lastPage: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}last_page'],
      )!,
      totalPages: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}total_pages'],
      )!,
    );
  }

  @override
  $RecentItemsTable createAlias(String alias) {
    return $RecentItemsTable(attachedDatabase, alias);
  }
}

class RecentItem extends DataClass implements Insertable<RecentItem> {
  final String remotePath;
  final String name;
  final String subject;
  final int size;
  final String ext;
  final DateTime lastOpenedAt;
  final int lastPage;
  final int totalPages;
  const RecentItem({
    required this.remotePath,
    required this.name,
    required this.subject,
    required this.size,
    required this.ext,
    required this.lastOpenedAt,
    required this.lastPage,
    required this.totalPages,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['remote_path'] = Variable<String>(remotePath);
    map['name'] = Variable<String>(name);
    map['subject'] = Variable<String>(subject);
    map['size'] = Variable<int>(size);
    map['ext'] = Variable<String>(ext);
    map['last_opened_at'] = Variable<DateTime>(lastOpenedAt);
    map['last_page'] = Variable<int>(lastPage);
    map['total_pages'] = Variable<int>(totalPages);
    return map;
  }

  RecentItemsCompanion toCompanion(bool nullToAbsent) {
    return RecentItemsCompanion(
      remotePath: Value(remotePath),
      name: Value(name),
      subject: Value(subject),
      size: Value(size),
      ext: Value(ext),
      lastOpenedAt: Value(lastOpenedAt),
      lastPage: Value(lastPage),
      totalPages: Value(totalPages),
    );
  }

  factory RecentItem.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return RecentItem(
      remotePath: serializer.fromJson<String>(json['remotePath']),
      name: serializer.fromJson<String>(json['name']),
      subject: serializer.fromJson<String>(json['subject']),
      size: serializer.fromJson<int>(json['size']),
      ext: serializer.fromJson<String>(json['ext']),
      lastOpenedAt: serializer.fromJson<DateTime>(json['lastOpenedAt']),
      lastPage: serializer.fromJson<int>(json['lastPage']),
      totalPages: serializer.fromJson<int>(json['totalPages']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'remotePath': serializer.toJson<String>(remotePath),
      'name': serializer.toJson<String>(name),
      'subject': serializer.toJson<String>(subject),
      'size': serializer.toJson<int>(size),
      'ext': serializer.toJson<String>(ext),
      'lastOpenedAt': serializer.toJson<DateTime>(lastOpenedAt),
      'lastPage': serializer.toJson<int>(lastPage),
      'totalPages': serializer.toJson<int>(totalPages),
    };
  }

  RecentItem copyWith({
    String? remotePath,
    String? name,
    String? subject,
    int? size,
    String? ext,
    DateTime? lastOpenedAt,
    int? lastPage,
    int? totalPages,
  }) => RecentItem(
    remotePath: remotePath ?? this.remotePath,
    name: name ?? this.name,
    subject: subject ?? this.subject,
    size: size ?? this.size,
    ext: ext ?? this.ext,
    lastOpenedAt: lastOpenedAt ?? this.lastOpenedAt,
    lastPage: lastPage ?? this.lastPage,
    totalPages: totalPages ?? this.totalPages,
  );
  RecentItem copyWithCompanion(RecentItemsCompanion data) {
    return RecentItem(
      remotePath: data.remotePath.present
          ? data.remotePath.value
          : this.remotePath,
      name: data.name.present ? data.name.value : this.name,
      subject: data.subject.present ? data.subject.value : this.subject,
      size: data.size.present ? data.size.value : this.size,
      ext: data.ext.present ? data.ext.value : this.ext,
      lastOpenedAt: data.lastOpenedAt.present
          ? data.lastOpenedAt.value
          : this.lastOpenedAt,
      lastPage: data.lastPage.present ? data.lastPage.value : this.lastPage,
      totalPages: data.totalPages.present
          ? data.totalPages.value
          : this.totalPages,
    );
  }

  @override
  String toString() {
    return (StringBuffer('RecentItem(')
          ..write('remotePath: $remotePath, ')
          ..write('name: $name, ')
          ..write('subject: $subject, ')
          ..write('size: $size, ')
          ..write('ext: $ext, ')
          ..write('lastOpenedAt: $lastOpenedAt, ')
          ..write('lastPage: $lastPage, ')
          ..write('totalPages: $totalPages')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode => Object.hash(
    remotePath,
    name,
    subject,
    size,
    ext,
    lastOpenedAt,
    lastPage,
    totalPages,
  );
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is RecentItem &&
          other.remotePath == this.remotePath &&
          other.name == this.name &&
          other.subject == this.subject &&
          other.size == this.size &&
          other.ext == this.ext &&
          other.lastOpenedAt == this.lastOpenedAt &&
          other.lastPage == this.lastPage &&
          other.totalPages == this.totalPages);
}

class RecentItemsCompanion extends UpdateCompanion<RecentItem> {
  final Value<String> remotePath;
  final Value<String> name;
  final Value<String> subject;
  final Value<int> size;
  final Value<String> ext;
  final Value<DateTime> lastOpenedAt;
  final Value<int> lastPage;
  final Value<int> totalPages;
  final Value<int> rowid;
  const RecentItemsCompanion({
    this.remotePath = const Value.absent(),
    this.name = const Value.absent(),
    this.subject = const Value.absent(),
    this.size = const Value.absent(),
    this.ext = const Value.absent(),
    this.lastOpenedAt = const Value.absent(),
    this.lastPage = const Value.absent(),
    this.totalPages = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  RecentItemsCompanion.insert({
    required String remotePath,
    required String name,
    this.subject = const Value.absent(),
    this.size = const Value.absent(),
    this.ext = const Value.absent(),
    required DateTime lastOpenedAt,
    this.lastPage = const Value.absent(),
    this.totalPages = const Value.absent(),
    this.rowid = const Value.absent(),
  }) : remotePath = Value(remotePath),
       name = Value(name),
       lastOpenedAt = Value(lastOpenedAt);
  static Insertable<RecentItem> custom({
    Expression<String>? remotePath,
    Expression<String>? name,
    Expression<String>? subject,
    Expression<int>? size,
    Expression<String>? ext,
    Expression<DateTime>? lastOpenedAt,
    Expression<int>? lastPage,
    Expression<int>? totalPages,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (remotePath != null) 'remote_path': remotePath,
      if (name != null) 'name': name,
      if (subject != null) 'subject': subject,
      if (size != null) 'size': size,
      if (ext != null) 'ext': ext,
      if (lastOpenedAt != null) 'last_opened_at': lastOpenedAt,
      if (lastPage != null) 'last_page': lastPage,
      if (totalPages != null) 'total_pages': totalPages,
      if (rowid != null) 'rowid': rowid,
    });
  }

  RecentItemsCompanion copyWith({
    Value<String>? remotePath,
    Value<String>? name,
    Value<String>? subject,
    Value<int>? size,
    Value<String>? ext,
    Value<DateTime>? lastOpenedAt,
    Value<int>? lastPage,
    Value<int>? totalPages,
    Value<int>? rowid,
  }) {
    return RecentItemsCompanion(
      remotePath: remotePath ?? this.remotePath,
      name: name ?? this.name,
      subject: subject ?? this.subject,
      size: size ?? this.size,
      ext: ext ?? this.ext,
      lastOpenedAt: lastOpenedAt ?? this.lastOpenedAt,
      lastPage: lastPage ?? this.lastPage,
      totalPages: totalPages ?? this.totalPages,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (remotePath.present) {
      map['remote_path'] = Variable<String>(remotePath.value);
    }
    if (name.present) {
      map['name'] = Variable<String>(name.value);
    }
    if (subject.present) {
      map['subject'] = Variable<String>(subject.value);
    }
    if (size.present) {
      map['size'] = Variable<int>(size.value);
    }
    if (ext.present) {
      map['ext'] = Variable<String>(ext.value);
    }
    if (lastOpenedAt.present) {
      map['last_opened_at'] = Variable<DateTime>(lastOpenedAt.value);
    }
    if (lastPage.present) {
      map['last_page'] = Variable<int>(lastPage.value);
    }
    if (totalPages.present) {
      map['total_pages'] = Variable<int>(totalPages.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('RecentItemsCompanion(')
          ..write('remotePath: $remotePath, ')
          ..write('name: $name, ')
          ..write('subject: $subject, ')
          ..write('size: $size, ')
          ..write('ext: $ext, ')
          ..write('lastOpenedAt: $lastOpenedAt, ')
          ..write('lastPage: $lastPage, ')
          ..write('totalPages: $totalPages, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

class $ReadingProgressTable extends ReadingProgress
    with TableInfo<$ReadingProgressTable, ReadingProgressData> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $ReadingProgressTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _remotePathMeta = const VerificationMeta(
    'remotePath',
  );
  @override
  late final GeneratedColumn<String> remotePath = GeneratedColumn<String>(
    'remote_path',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _lastPageMeta = const VerificationMeta(
    'lastPage',
  );
  @override
  late final GeneratedColumn<int> lastPage = GeneratedColumn<int>(
    'last_page',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(1),
  );
  static const VerificationMeta _totalPagesMeta = const VerificationMeta(
    'totalPages',
  );
  @override
  late final GeneratedColumn<int> totalPages = GeneratedColumn<int>(
    'total_pages',
    aliasedName,
    false,
    type: DriftSqlType.int,
    requiredDuringInsert: false,
    defaultValue: const Constant(0),
  );
  static const VerificationMeta _updatedAtMeta = const VerificationMeta(
    'updatedAt',
  );
  @override
  late final GeneratedColumn<DateTime> updatedAt = GeneratedColumn<DateTime>(
    'updated_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  @override
  List<GeneratedColumn> get $columns => [
    remotePath,
    lastPage,
    totalPages,
    updatedAt,
  ];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'reading_progress';
  @override
  VerificationContext validateIntegrity(
    Insertable<ReadingProgressData> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('remote_path')) {
      context.handle(
        _remotePathMeta,
        remotePath.isAcceptableOrUnknown(data['remote_path']!, _remotePathMeta),
      );
    } else if (isInserting) {
      context.missing(_remotePathMeta);
    }
    if (data.containsKey('last_page')) {
      context.handle(
        _lastPageMeta,
        lastPage.isAcceptableOrUnknown(data['last_page']!, _lastPageMeta),
      );
    }
    if (data.containsKey('total_pages')) {
      context.handle(
        _totalPagesMeta,
        totalPages.isAcceptableOrUnknown(data['total_pages']!, _totalPagesMeta),
      );
    }
    if (data.containsKey('updated_at')) {
      context.handle(
        _updatedAtMeta,
        updatedAt.isAcceptableOrUnknown(data['updated_at']!, _updatedAtMeta),
      );
    } else if (isInserting) {
      context.missing(_updatedAtMeta);
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {remotePath};
  @override
  ReadingProgressData map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return ReadingProgressData(
      remotePath: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}remote_path'],
      )!,
      lastPage: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}last_page'],
      )!,
      totalPages: attachedDatabase.typeMapping.read(
        DriftSqlType.int,
        data['${effectivePrefix}total_pages'],
      )!,
      updatedAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}updated_at'],
      )!,
    );
  }

  @override
  $ReadingProgressTable createAlias(String alias) {
    return $ReadingProgressTable(attachedDatabase, alias);
  }
}

class ReadingProgressData extends DataClass
    implements Insertable<ReadingProgressData> {
  final String remotePath;
  final int lastPage;
  final int totalPages;
  final DateTime updatedAt;
  const ReadingProgressData({
    required this.remotePath,
    required this.lastPage,
    required this.totalPages,
    required this.updatedAt,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['remote_path'] = Variable<String>(remotePath);
    map['last_page'] = Variable<int>(lastPage);
    map['total_pages'] = Variable<int>(totalPages);
    map['updated_at'] = Variable<DateTime>(updatedAt);
    return map;
  }

  ReadingProgressCompanion toCompanion(bool nullToAbsent) {
    return ReadingProgressCompanion(
      remotePath: Value(remotePath),
      lastPage: Value(lastPage),
      totalPages: Value(totalPages),
      updatedAt: Value(updatedAt),
    );
  }

  factory ReadingProgressData.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return ReadingProgressData(
      remotePath: serializer.fromJson<String>(json['remotePath']),
      lastPage: serializer.fromJson<int>(json['lastPage']),
      totalPages: serializer.fromJson<int>(json['totalPages']),
      updatedAt: serializer.fromJson<DateTime>(json['updatedAt']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'remotePath': serializer.toJson<String>(remotePath),
      'lastPage': serializer.toJson<int>(lastPage),
      'totalPages': serializer.toJson<int>(totalPages),
      'updatedAt': serializer.toJson<DateTime>(updatedAt),
    };
  }

  ReadingProgressData copyWith({
    String? remotePath,
    int? lastPage,
    int? totalPages,
    DateTime? updatedAt,
  }) => ReadingProgressData(
    remotePath: remotePath ?? this.remotePath,
    lastPage: lastPage ?? this.lastPage,
    totalPages: totalPages ?? this.totalPages,
    updatedAt: updatedAt ?? this.updatedAt,
  );
  ReadingProgressData copyWithCompanion(ReadingProgressCompanion data) {
    return ReadingProgressData(
      remotePath: data.remotePath.present
          ? data.remotePath.value
          : this.remotePath,
      lastPage: data.lastPage.present ? data.lastPage.value : this.lastPage,
      totalPages: data.totalPages.present
          ? data.totalPages.value
          : this.totalPages,
      updatedAt: data.updatedAt.present ? data.updatedAt.value : this.updatedAt,
    );
  }

  @override
  String toString() {
    return (StringBuffer('ReadingProgressData(')
          ..write('remotePath: $remotePath, ')
          ..write('lastPage: $lastPage, ')
          ..write('totalPages: $totalPages, ')
          ..write('updatedAt: $updatedAt')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode => Object.hash(remotePath, lastPage, totalPages, updatedAt);
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is ReadingProgressData &&
          other.remotePath == this.remotePath &&
          other.lastPage == this.lastPage &&
          other.totalPages == this.totalPages &&
          other.updatedAt == this.updatedAt);
}

class ReadingProgressCompanion extends UpdateCompanion<ReadingProgressData> {
  final Value<String> remotePath;
  final Value<int> lastPage;
  final Value<int> totalPages;
  final Value<DateTime> updatedAt;
  final Value<int> rowid;
  const ReadingProgressCompanion({
    this.remotePath = const Value.absent(),
    this.lastPage = const Value.absent(),
    this.totalPages = const Value.absent(),
    this.updatedAt = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  ReadingProgressCompanion.insert({
    required String remotePath,
    this.lastPage = const Value.absent(),
    this.totalPages = const Value.absent(),
    required DateTime updatedAt,
    this.rowid = const Value.absent(),
  }) : remotePath = Value(remotePath),
       updatedAt = Value(updatedAt);
  static Insertable<ReadingProgressData> custom({
    Expression<String>? remotePath,
    Expression<int>? lastPage,
    Expression<int>? totalPages,
    Expression<DateTime>? updatedAt,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (remotePath != null) 'remote_path': remotePath,
      if (lastPage != null) 'last_page': lastPage,
      if (totalPages != null) 'total_pages': totalPages,
      if (updatedAt != null) 'updated_at': updatedAt,
      if (rowid != null) 'rowid': rowid,
    });
  }

  ReadingProgressCompanion copyWith({
    Value<String>? remotePath,
    Value<int>? lastPage,
    Value<int>? totalPages,
    Value<DateTime>? updatedAt,
    Value<int>? rowid,
  }) {
    return ReadingProgressCompanion(
      remotePath: remotePath ?? this.remotePath,
      lastPage: lastPage ?? this.lastPage,
      totalPages: totalPages ?? this.totalPages,
      updatedAt: updatedAt ?? this.updatedAt,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (remotePath.present) {
      map['remote_path'] = Variable<String>(remotePath.value);
    }
    if (lastPage.present) {
      map['last_page'] = Variable<int>(lastPage.value);
    }
    if (totalPages.present) {
      map['total_pages'] = Variable<int>(totalPages.value);
    }
    if (updatedAt.present) {
      map['updated_at'] = Variable<DateTime>(updatedAt.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('ReadingProgressCompanion(')
          ..write('remotePath: $remotePath, ')
          ..write('lastPage: $lastPage, ')
          ..write('totalPages: $totalPages, ')
          ..write('updatedAt: $updatedAt, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

class $SyncMetaTable extends SyncMeta
    with TableInfo<$SyncMetaTable, SyncMetaData> {
  @override
  final GeneratedDatabase attachedDatabase;
  final String? _alias;
  $SyncMetaTable(this.attachedDatabase, [this._alias]);
  static const VerificationMeta _keyMeta = const VerificationMeta('key');
  @override
  late final GeneratedColumn<String> key = GeneratedColumn<String>(
    'key',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _valueMeta = const VerificationMeta('value');
  @override
  late final GeneratedColumn<String> value = GeneratedColumn<String>(
    'value',
    aliasedName,
    false,
    type: DriftSqlType.string,
    requiredDuringInsert: true,
  );
  static const VerificationMeta _updatedAtMeta = const VerificationMeta(
    'updatedAt',
  );
  @override
  late final GeneratedColumn<DateTime> updatedAt = GeneratedColumn<DateTime>(
    'updated_at',
    aliasedName,
    false,
    type: DriftSqlType.dateTime,
    requiredDuringInsert: true,
  );
  @override
  List<GeneratedColumn> get $columns => [key, value, updatedAt];
  @override
  String get aliasedName => _alias ?? actualTableName;
  @override
  String get actualTableName => $name;
  static const String $name = 'sync_meta';
  @override
  VerificationContext validateIntegrity(
    Insertable<SyncMetaData> instance, {
    bool isInserting = false,
  }) {
    final context = VerificationContext();
    final data = instance.toColumns(true);
    if (data.containsKey('key')) {
      context.handle(
        _keyMeta,
        key.isAcceptableOrUnknown(data['key']!, _keyMeta),
      );
    } else if (isInserting) {
      context.missing(_keyMeta);
    }
    if (data.containsKey('value')) {
      context.handle(
        _valueMeta,
        value.isAcceptableOrUnknown(data['value']!, _valueMeta),
      );
    } else if (isInserting) {
      context.missing(_valueMeta);
    }
    if (data.containsKey('updated_at')) {
      context.handle(
        _updatedAtMeta,
        updatedAt.isAcceptableOrUnknown(data['updated_at']!, _updatedAtMeta),
      );
    } else if (isInserting) {
      context.missing(_updatedAtMeta);
    }
    return context;
  }

  @override
  Set<GeneratedColumn> get $primaryKey => {key};
  @override
  SyncMetaData map(Map<String, dynamic> data, {String? tablePrefix}) {
    final effectivePrefix = tablePrefix != null ? '$tablePrefix.' : '';
    return SyncMetaData(
      key: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}key'],
      )!,
      value: attachedDatabase.typeMapping.read(
        DriftSqlType.string,
        data['${effectivePrefix}value'],
      )!,
      updatedAt: attachedDatabase.typeMapping.read(
        DriftSqlType.dateTime,
        data['${effectivePrefix}updated_at'],
      )!,
    );
  }

  @override
  $SyncMetaTable createAlias(String alias) {
    return $SyncMetaTable(attachedDatabase, alias);
  }
}

class SyncMetaData extends DataClass implements Insertable<SyncMetaData> {
  final String key;
  final String value;
  final DateTime updatedAt;
  const SyncMetaData({
    required this.key,
    required this.value,
    required this.updatedAt,
  });
  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    map['key'] = Variable<String>(key);
    map['value'] = Variable<String>(value);
    map['updated_at'] = Variable<DateTime>(updatedAt);
    return map;
  }

  SyncMetaCompanion toCompanion(bool nullToAbsent) {
    return SyncMetaCompanion(
      key: Value(key),
      value: Value(value),
      updatedAt: Value(updatedAt),
    );
  }

  factory SyncMetaData.fromJson(
    Map<String, dynamic> json, {
    ValueSerializer? serializer,
  }) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return SyncMetaData(
      key: serializer.fromJson<String>(json['key']),
      value: serializer.fromJson<String>(json['value']),
      updatedAt: serializer.fromJson<DateTime>(json['updatedAt']),
    );
  }
  @override
  Map<String, dynamic> toJson({ValueSerializer? serializer}) {
    serializer ??= driftRuntimeOptions.defaultSerializer;
    return <String, dynamic>{
      'key': serializer.toJson<String>(key),
      'value': serializer.toJson<String>(value),
      'updatedAt': serializer.toJson<DateTime>(updatedAt),
    };
  }

  SyncMetaData copyWith({String? key, String? value, DateTime? updatedAt}) =>
      SyncMetaData(
        key: key ?? this.key,
        value: value ?? this.value,
        updatedAt: updatedAt ?? this.updatedAt,
      );
  SyncMetaData copyWithCompanion(SyncMetaCompanion data) {
    return SyncMetaData(
      key: data.key.present ? data.key.value : this.key,
      value: data.value.present ? data.value.value : this.value,
      updatedAt: data.updatedAt.present ? data.updatedAt.value : this.updatedAt,
    );
  }

  @override
  String toString() {
    return (StringBuffer('SyncMetaData(')
          ..write('key: $key, ')
          ..write('value: $value, ')
          ..write('updatedAt: $updatedAt')
          ..write(')'))
        .toString();
  }

  @override
  int get hashCode => Object.hash(key, value, updatedAt);
  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is SyncMetaData &&
          other.key == this.key &&
          other.value == this.value &&
          other.updatedAt == this.updatedAt);
}

class SyncMetaCompanion extends UpdateCompanion<SyncMetaData> {
  final Value<String> key;
  final Value<String> value;
  final Value<DateTime> updatedAt;
  final Value<int> rowid;
  const SyncMetaCompanion({
    this.key = const Value.absent(),
    this.value = const Value.absent(),
    this.updatedAt = const Value.absent(),
    this.rowid = const Value.absent(),
  });
  SyncMetaCompanion.insert({
    required String key,
    required String value,
    required DateTime updatedAt,
    this.rowid = const Value.absent(),
  }) : key = Value(key),
       value = Value(value),
       updatedAt = Value(updatedAt);
  static Insertable<SyncMetaData> custom({
    Expression<String>? key,
    Expression<String>? value,
    Expression<DateTime>? updatedAt,
    Expression<int>? rowid,
  }) {
    return RawValuesInsertable({
      if (key != null) 'key': key,
      if (value != null) 'value': value,
      if (updatedAt != null) 'updated_at': updatedAt,
      if (rowid != null) 'rowid': rowid,
    });
  }

  SyncMetaCompanion copyWith({
    Value<String>? key,
    Value<String>? value,
    Value<DateTime>? updatedAt,
    Value<int>? rowid,
  }) {
    return SyncMetaCompanion(
      key: key ?? this.key,
      value: value ?? this.value,
      updatedAt: updatedAt ?? this.updatedAt,
      rowid: rowid ?? this.rowid,
    );
  }

  @override
  Map<String, Expression> toColumns(bool nullToAbsent) {
    final map = <String, Expression>{};
    if (key.present) {
      map['key'] = Variable<String>(key.value);
    }
    if (value.present) {
      map['value'] = Variable<String>(value.value);
    }
    if (updatedAt.present) {
      map['updated_at'] = Variable<DateTime>(updatedAt.value);
    }
    if (rowid.present) {
      map['rowid'] = Variable<int>(rowid.value);
    }
    return map;
  }

  @override
  String toString() {
    return (StringBuffer('SyncMetaCompanion(')
          ..write('key: $key, ')
          ..write('value: $value, ')
          ..write('updatedAt: $updatedAt, ')
          ..write('rowid: $rowid')
          ..write(')'))
        .toString();
  }
}

abstract class _$AppDatabase extends GeneratedDatabase {
  _$AppDatabase(QueryExecutor e) : super(e);
  $AppDatabaseManager get managers => $AppDatabaseManager(this);
  late final $FsNodesTable fsNodes = $FsNodesTable(this);
  late final $CachedFilesTable cachedFiles = $CachedFilesTable(this);
  late final $DownloadTasksTable downloadTasks = $DownloadTasksTable(this);
  late final $FavoritesTable favorites = $FavoritesTable(this);
  late final $RecentItemsTable recentItems = $RecentItemsTable(this);
  late final $ReadingProgressTable readingProgress = $ReadingProgressTable(
    this,
  );
  late final $SyncMetaTable syncMeta = $SyncMetaTable(this);
  @override
  Iterable<TableInfo<Table, Object?>> get allTables =>
      allSchemaEntities.whereType<TableInfo<Table, Object?>>();
  @override
  List<DatabaseSchemaEntity> get allSchemaEntities => [
    fsNodes,
    cachedFiles,
    downloadTasks,
    favorites,
    recentItems,
    readingProgress,
    syncMeta,
  ];
}

typedef $$FsNodesTableCreateCompanionBuilder = FsNodesCompanion Function({
  required String path,
  required String parentPath,
  required String name,
  Value<int> size,
  Value<DateTime?> modified,
  Value<bool> isDir,
  Value<String> subject,
  Value<String> ext,
  Value<String> fingerprint,
  Value<String> hashInfo,
  Value<String?> companionPdfPath,
  Value<String> pinyinFull,
  Value<String> pinyinAbbr,
  required DateTime cachedAt,
  Value<int> rowid,
});
typedef $$FsNodesTableUpdateCompanionBuilder = FsNodesCompanion Function({
  Value<String> path,
  Value<String> parentPath,
  Value<String> name,
  Value<int> size,
  Value<DateTime?> modified,
  Value<bool> isDir,
  Value<String> subject,
  Value<String> ext,
  Value<String> fingerprint,
  Value<String> hashInfo,
  Value<String?> companionPdfPath,
  Value<String> pinyinFull,
  Value<String> pinyinAbbr,
  Value<DateTime> cachedAt,
  Value<int> rowid,
});

class $$FsNodesTableFilterComposer
    extends Composer<_$AppDatabase, $FsNodesTable> {
  $$FsNodesTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get path => $composableBuilder(
    column: $table.path,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get parentPath => $composableBuilder(
    column: $table.parentPath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get name => $composableBuilder(
    column: $table.name,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get size => $composableBuilder(
    column: $table.size,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get modified => $composableBuilder(
    column: $table.modified,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<bool> get isDir => $composableBuilder(
    column: $table.isDir,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get ext => $composableBuilder(
    column: $table.ext,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get fingerprint => $composableBuilder(
    column: $table.fingerprint,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get hashInfo => $composableBuilder(
    column: $table.hashInfo,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get companionPdfPath => $composableBuilder(
    column: $table.companionPdfPath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get pinyinFull => $composableBuilder(
    column: $table.pinyinFull,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get pinyinAbbr => $composableBuilder(
    column: $table.pinyinAbbr,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get cachedAt => $composableBuilder(
    column: $table.cachedAt,
    builder: (column) => ColumnFilters(column),
  );
}

class $$FsNodesTableOrderingComposer
    extends Composer<_$AppDatabase, $FsNodesTable> {
  $$FsNodesTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get path => $composableBuilder(
    column: $table.path,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get parentPath => $composableBuilder(
    column: $table.parentPath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get name => $composableBuilder(
    column: $table.name,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get size => $composableBuilder(
    column: $table.size,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get modified => $composableBuilder(
    column: $table.modified,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<bool> get isDir => $composableBuilder(
    column: $table.isDir,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get ext => $composableBuilder(
    column: $table.ext,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get fingerprint => $composableBuilder(
    column: $table.fingerprint,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get hashInfo => $composableBuilder(
    column: $table.hashInfo,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get companionPdfPath => $composableBuilder(
    column: $table.companionPdfPath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get pinyinFull => $composableBuilder(
    column: $table.pinyinFull,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get pinyinAbbr => $composableBuilder(
    column: $table.pinyinAbbr,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get cachedAt => $composableBuilder(
    column: $table.cachedAt,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$FsNodesTableAnnotationComposer
    extends Composer<_$AppDatabase, $FsNodesTable> {
  $$FsNodesTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get path =>
      $composableBuilder(column: $table.path, builder: (column) => column);

  GeneratedColumn<String> get parentPath => $composableBuilder(
    column: $table.parentPath,
    builder: (column) => column,
  );

  GeneratedColumn<String> get name =>
      $composableBuilder(column: $table.name, builder: (column) => column);

  GeneratedColumn<int> get size =>
      $composableBuilder(column: $table.size, builder: (column) => column);

  GeneratedColumn<DateTime> get modified =>
      $composableBuilder(column: $table.modified, builder: (column) => column);

  GeneratedColumn<bool> get isDir =>
      $composableBuilder(column: $table.isDir, builder: (column) => column);

  GeneratedColumn<String> get subject =>
      $composableBuilder(column: $table.subject, builder: (column) => column);

  GeneratedColumn<String> get ext =>
      $composableBuilder(column: $table.ext, builder: (column) => column);

  GeneratedColumn<String> get fingerprint => $composableBuilder(
    column: $table.fingerprint,
    builder: (column) => column,
  );

  GeneratedColumn<String> get hashInfo =>
      $composableBuilder(column: $table.hashInfo, builder: (column) => column);

  GeneratedColumn<String> get companionPdfPath => $composableBuilder(
    column: $table.companionPdfPath,
    builder: (column) => column,
  );

  GeneratedColumn<String> get pinyinFull => $composableBuilder(
    column: $table.pinyinFull,
    builder: (column) => column,
  );

  GeneratedColumn<String> get pinyinAbbr => $composableBuilder(
    column: $table.pinyinAbbr,
    builder: (column) => column,
  );

  GeneratedColumn<DateTime> get cachedAt =>
      $composableBuilder(column: $table.cachedAt, builder: (column) => column);
}

class $$FsNodesTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $FsNodesTable,
          FsNode,
          $$FsNodesTableFilterComposer,
          $$FsNodesTableOrderingComposer,
          $$FsNodesTableAnnotationComposer,
          $$FsNodesTableCreateCompanionBuilder,
          $$FsNodesTableUpdateCompanionBuilder,
          (FsNode, BaseReferences<_$AppDatabase, $FsNodesTable, FsNode>),
          FsNode,
          PrefetchHooks Function()
        > {
  $$FsNodesTableTableManager(_$AppDatabase db, $FsNodesTable table)
    : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$FsNodesTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$FsNodesTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$FsNodesTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> path = const Value.absent(),
                Value<String> parentPath = const Value.absent(),
                Value<String> name = const Value.absent(),
                Value<int> size = const Value.absent(),
                Value<DateTime?> modified = const Value.absent(),
                Value<bool> isDir = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<String> ext = const Value.absent(),
                Value<String> fingerprint = const Value.absent(),
                Value<String> hashInfo = const Value.absent(),
                Value<String?> companionPdfPath = const Value.absent(),
                Value<String> pinyinFull = const Value.absent(),
                Value<String> pinyinAbbr = const Value.absent(),
                Value<DateTime> cachedAt = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => FsNodesCompanion(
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
                companionPdfPath: companionPdfPath,
                pinyinFull: pinyinFull,
                pinyinAbbr: pinyinAbbr,
                cachedAt: cachedAt,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String path,
                required String parentPath,
                required String name,
                Value<int> size = const Value.absent(),
                Value<DateTime?> modified = const Value.absent(),
                Value<bool> isDir = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<String> ext = const Value.absent(),
                Value<String> fingerprint = const Value.absent(),
                Value<String> hashInfo = const Value.absent(),
                Value<String?> companionPdfPath = const Value.absent(),
                Value<String> pinyinFull = const Value.absent(),
                Value<String> pinyinAbbr = const Value.absent(),
                required DateTime cachedAt,
                Value<int> rowid = const Value.absent(),
              }) => FsNodesCompanion.insert(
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
                companionPdfPath: companionPdfPath,
                pinyinFull: pinyinFull,
                pinyinAbbr: pinyinAbbr,
                cachedAt: cachedAt,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$FsNodesTable, FsNode>(table),
                  BaseReferences<_$AppDatabase, $FsNodesTable, FsNode>(
                    db,
                    table,
                    e,
                  ),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$FsNodesTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $FsNodesTable,
      FsNode,
      $$FsNodesTableFilterComposer,
      $$FsNodesTableOrderingComposer,
      $$FsNodesTableAnnotationComposer,
      $$FsNodesTableCreateCompanionBuilder,
      $$FsNodesTableUpdateCompanionBuilder,
      (FsNode, BaseReferences<_$AppDatabase, $FsNodesTable, FsNode>),
      FsNode,
      PrefetchHooks Function()
    >;
typedef $$CachedFilesTableCreateCompanionBuilder =
    CachedFilesCompanion Function({
      required String remotePath,
      required String localPath,
      required String tier,
      Value<String> subject,
      Value<int> sizeBytes,
      Value<String> fingerprint,
      required DateTime lastAccessedAt,
      Value<bool> remoteHasUpdate,
      Value<int> rowid,
    });
typedef $$CachedFilesTableUpdateCompanionBuilder =
    CachedFilesCompanion Function({
      Value<String> remotePath,
      Value<String> localPath,
      Value<String> tier,
      Value<String> subject,
      Value<int> sizeBytes,
      Value<String> fingerprint,
      Value<DateTime> lastAccessedAt,
      Value<bool> remoteHasUpdate,
      Value<int> rowid,
    });

class $$CachedFilesTableFilterComposer
    extends Composer<_$AppDatabase, $CachedFilesTable> {
  $$CachedFilesTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get localPath => $composableBuilder(
    column: $table.localPath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get tier => $composableBuilder(
    column: $table.tier,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get sizeBytes => $composableBuilder(
    column: $table.sizeBytes,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get fingerprint => $composableBuilder(
    column: $table.fingerprint,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get lastAccessedAt => $composableBuilder(
    column: $table.lastAccessedAt,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<bool> get remoteHasUpdate => $composableBuilder(
    column: $table.remoteHasUpdate,
    builder: (column) => ColumnFilters(column),
  );
}

class $$CachedFilesTableOrderingComposer
    extends Composer<_$AppDatabase, $CachedFilesTable> {
  $$CachedFilesTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get localPath => $composableBuilder(
    column: $table.localPath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get tier => $composableBuilder(
    column: $table.tier,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get sizeBytes => $composableBuilder(
    column: $table.sizeBytes,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get fingerprint => $composableBuilder(
    column: $table.fingerprint,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get lastAccessedAt => $composableBuilder(
    column: $table.lastAccessedAt,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<bool> get remoteHasUpdate => $composableBuilder(
    column: $table.remoteHasUpdate,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$CachedFilesTableAnnotationComposer
    extends Composer<_$AppDatabase, $CachedFilesTable> {
  $$CachedFilesTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => column,
  );

  GeneratedColumn<String> get localPath =>
      $composableBuilder(column: $table.localPath, builder: (column) => column);

  GeneratedColumn<String> get tier =>
      $composableBuilder(column: $table.tier, builder: (column) => column);

  GeneratedColumn<String> get subject =>
      $composableBuilder(column: $table.subject, builder: (column) => column);

  GeneratedColumn<int> get sizeBytes =>
      $composableBuilder(column: $table.sizeBytes, builder: (column) => column);

  GeneratedColumn<String> get fingerprint => $composableBuilder(
    column: $table.fingerprint,
    builder: (column) => column,
  );

  GeneratedColumn<DateTime> get lastAccessedAt => $composableBuilder(
    column: $table.lastAccessedAt,
    builder: (column) => column,
  );

  GeneratedColumn<bool> get remoteHasUpdate => $composableBuilder(
    column: $table.remoteHasUpdate,
    builder: (column) => column,
  );
}

class $$CachedFilesTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $CachedFilesTable,
          CachedFile,
          $$CachedFilesTableFilterComposer,
          $$CachedFilesTableOrderingComposer,
          $$CachedFilesTableAnnotationComposer,
          $$CachedFilesTableCreateCompanionBuilder,
          $$CachedFilesTableUpdateCompanionBuilder,
          (
            CachedFile,
            BaseReferences<_$AppDatabase, $CachedFilesTable, CachedFile>,
          ),
          CachedFile,
          PrefetchHooks Function()
        > {
  $$CachedFilesTableTableManager(_$AppDatabase db, $CachedFilesTable table)
    : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$CachedFilesTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$CachedFilesTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$CachedFilesTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> remotePath = const Value.absent(),
                Value<String> localPath = const Value.absent(),
                Value<String> tier = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<int> sizeBytes = const Value.absent(),
                Value<String> fingerprint = const Value.absent(),
                Value<DateTime> lastAccessedAt = const Value.absent(),
                Value<bool> remoteHasUpdate = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => CachedFilesCompanion(
                remotePath: remotePath,
                localPath: localPath,
                tier: tier,
                subject: subject,
                sizeBytes: sizeBytes,
                fingerprint: fingerprint,
                lastAccessedAt: lastAccessedAt,
                remoteHasUpdate: remoteHasUpdate,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String remotePath,
                required String localPath,
                required String tier,
                Value<String> subject = const Value.absent(),
                Value<int> sizeBytes = const Value.absent(),
                Value<String> fingerprint = const Value.absent(),
                required DateTime lastAccessedAt,
                Value<bool> remoteHasUpdate = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => CachedFilesCompanion.insert(
                remotePath: remotePath,
                localPath: localPath,
                tier: tier,
                subject: subject,
                sizeBytes: sizeBytes,
                fingerprint: fingerprint,
                lastAccessedAt: lastAccessedAt,
                remoteHasUpdate: remoteHasUpdate,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$CachedFilesTable, CachedFile>(table),
                  BaseReferences<_$AppDatabase, $CachedFilesTable, CachedFile>(
                    db,
                    table,
                    e,
                  ),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$CachedFilesTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $CachedFilesTable,
      CachedFile,
      $$CachedFilesTableFilterComposer,
      $$CachedFilesTableOrderingComposer,
      $$CachedFilesTableAnnotationComposer,
      $$CachedFilesTableCreateCompanionBuilder,
      $$CachedFilesTableUpdateCompanionBuilder,
      (
        CachedFile,
        BaseReferences<_$AppDatabase, $CachedFilesTable, CachedFile>,
      ),
      CachedFile,
      PrefetchHooks Function()
    >;
typedef $$DownloadTasksTableCreateCompanionBuilder =
    DownloadTasksCompanion Function({
      required String id,
      required String remotePath,
      required String fileName,
      Value<String> subject,
      required String tier,
      required String status,
      Value<int> priority,
      Value<int> expectedSize,
      Value<int> downloadedBytes,
      Value<String?> etag,
      Value<String?> modified,
      required String localPath,
      required String partPath,
      Value<String> activeMirror,
      Value<int> retryCount,
      Value<String?> errorMessage,
      required DateTime createdAt,
      required DateTime updatedAt,
      Value<int> rowid,
    });
typedef $$DownloadTasksTableUpdateCompanionBuilder =
    DownloadTasksCompanion Function({
      Value<String> id,
      Value<String> remotePath,
      Value<String> fileName,
      Value<String> subject,
      Value<String> tier,
      Value<String> status,
      Value<int> priority,
      Value<int> expectedSize,
      Value<int> downloadedBytes,
      Value<String?> etag,
      Value<String?> modified,
      Value<String> localPath,
      Value<String> partPath,
      Value<String> activeMirror,
      Value<int> retryCount,
      Value<String?> errorMessage,
      Value<DateTime> createdAt,
      Value<DateTime> updatedAt,
      Value<int> rowid,
    });

class $$DownloadTasksTableFilterComposer
    extends Composer<_$AppDatabase, $DownloadTasksTable> {
  $$DownloadTasksTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get id => $composableBuilder(
    column: $table.id,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get fileName => $composableBuilder(
    column: $table.fileName,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get tier => $composableBuilder(
    column: $table.tier,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get status => $composableBuilder(
    column: $table.status,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get priority => $composableBuilder(
    column: $table.priority,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get expectedSize => $composableBuilder(
    column: $table.expectedSize,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get downloadedBytes => $composableBuilder(
    column: $table.downloadedBytes,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get etag => $composableBuilder(
    column: $table.etag,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get modified => $composableBuilder(
    column: $table.modified,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get localPath => $composableBuilder(
    column: $table.localPath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get partPath => $composableBuilder(
    column: $table.partPath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get activeMirror => $composableBuilder(
    column: $table.activeMirror,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get retryCount => $composableBuilder(
    column: $table.retryCount,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get errorMessage => $composableBuilder(
    column: $table.errorMessage,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get createdAt => $composableBuilder(
    column: $table.createdAt,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get updatedAt => $composableBuilder(
    column: $table.updatedAt,
    builder: (column) => ColumnFilters(column),
  );
}

class $$DownloadTasksTableOrderingComposer
    extends Composer<_$AppDatabase, $DownloadTasksTable> {
  $$DownloadTasksTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get id => $composableBuilder(
    column: $table.id,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get fileName => $composableBuilder(
    column: $table.fileName,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get tier => $composableBuilder(
    column: $table.tier,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get status => $composableBuilder(
    column: $table.status,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get priority => $composableBuilder(
    column: $table.priority,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get expectedSize => $composableBuilder(
    column: $table.expectedSize,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get downloadedBytes => $composableBuilder(
    column: $table.downloadedBytes,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get etag => $composableBuilder(
    column: $table.etag,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get modified => $composableBuilder(
    column: $table.modified,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get localPath => $composableBuilder(
    column: $table.localPath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get partPath => $composableBuilder(
    column: $table.partPath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get activeMirror => $composableBuilder(
    column: $table.activeMirror,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get retryCount => $composableBuilder(
    column: $table.retryCount,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get errorMessage => $composableBuilder(
    column: $table.errorMessage,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get createdAt => $composableBuilder(
    column: $table.createdAt,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get updatedAt => $composableBuilder(
    column: $table.updatedAt,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$DownloadTasksTableAnnotationComposer
    extends Composer<_$AppDatabase, $DownloadTasksTable> {
  $$DownloadTasksTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get id =>
      $composableBuilder(column: $table.id, builder: (column) => column);

  GeneratedColumn<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => column,
  );

  GeneratedColumn<String> get fileName =>
      $composableBuilder(column: $table.fileName, builder: (column) => column);

  GeneratedColumn<String> get subject =>
      $composableBuilder(column: $table.subject, builder: (column) => column);

  GeneratedColumn<String> get tier =>
      $composableBuilder(column: $table.tier, builder: (column) => column);

  GeneratedColumn<String> get status =>
      $composableBuilder(column: $table.status, builder: (column) => column);

  GeneratedColumn<int> get priority =>
      $composableBuilder(column: $table.priority, builder: (column) => column);

  GeneratedColumn<int> get expectedSize => $composableBuilder(
    column: $table.expectedSize,
    builder: (column) => column,
  );

  GeneratedColumn<int> get downloadedBytes => $composableBuilder(
    column: $table.downloadedBytes,
    builder: (column) => column,
  );

  GeneratedColumn<String> get etag =>
      $composableBuilder(column: $table.etag, builder: (column) => column);

  GeneratedColumn<String> get modified =>
      $composableBuilder(column: $table.modified, builder: (column) => column);

  GeneratedColumn<String> get localPath =>
      $composableBuilder(column: $table.localPath, builder: (column) => column);

  GeneratedColumn<String> get partPath =>
      $composableBuilder(column: $table.partPath, builder: (column) => column);

  GeneratedColumn<String> get activeMirror => $composableBuilder(
    column: $table.activeMirror,
    builder: (column) => column,
  );

  GeneratedColumn<int> get retryCount => $composableBuilder(
    column: $table.retryCount,
    builder: (column) => column,
  );

  GeneratedColumn<String> get errorMessage => $composableBuilder(
    column: $table.errorMessage,
    builder: (column) => column,
  );

  GeneratedColumn<DateTime> get createdAt =>
      $composableBuilder(column: $table.createdAt, builder: (column) => column);

  GeneratedColumn<DateTime> get updatedAt =>
      $composableBuilder(column: $table.updatedAt, builder: (column) => column);
}

class $$DownloadTasksTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $DownloadTasksTable,
          DownloadTask,
          $$DownloadTasksTableFilterComposer,
          $$DownloadTasksTableOrderingComposer,
          $$DownloadTasksTableAnnotationComposer,
          $$DownloadTasksTableCreateCompanionBuilder,
          $$DownloadTasksTableUpdateCompanionBuilder,
          (
            DownloadTask,
            BaseReferences<_$AppDatabase, $DownloadTasksTable, DownloadTask>,
          ),
          DownloadTask,
          PrefetchHooks Function()
        > {
  $$DownloadTasksTableTableManager(_$AppDatabase db, $DownloadTasksTable table)
    : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$DownloadTasksTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$DownloadTasksTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$DownloadTasksTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> id = const Value.absent(),
                Value<String> remotePath = const Value.absent(),
                Value<String> fileName = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<String> tier = const Value.absent(),
                Value<String> status = const Value.absent(),
                Value<int> priority = const Value.absent(),
                Value<int> expectedSize = const Value.absent(),
                Value<int> downloadedBytes = const Value.absent(),
                Value<String?> etag = const Value.absent(),
                Value<String?> modified = const Value.absent(),
                Value<String> localPath = const Value.absent(),
                Value<String> partPath = const Value.absent(),
                Value<String> activeMirror = const Value.absent(),
                Value<int> retryCount = const Value.absent(),
                Value<String?> errorMessage = const Value.absent(),
                Value<DateTime> createdAt = const Value.absent(),
                Value<DateTime> updatedAt = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => DownloadTasksCompanion(
                id: id,
                remotePath: remotePath,
                fileName: fileName,
                subject: subject,
                tier: tier,
                status: status,
                priority: priority,
                expectedSize: expectedSize,
                downloadedBytes: downloadedBytes,
                etag: etag,
                modified: modified,
                localPath: localPath,
                partPath: partPath,
                activeMirror: activeMirror,
                retryCount: retryCount,
                errorMessage: errorMessage,
                createdAt: createdAt,
                updatedAt: updatedAt,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String id,
                required String remotePath,
                required String fileName,
                Value<String> subject = const Value.absent(),
                required String tier,
                required String status,
                Value<int> priority = const Value.absent(),
                Value<int> expectedSize = const Value.absent(),
                Value<int> downloadedBytes = const Value.absent(),
                Value<String?> etag = const Value.absent(),
                Value<String?> modified = const Value.absent(),
                required String localPath,
                required String partPath,
                Value<String> activeMirror = const Value.absent(),
                Value<int> retryCount = const Value.absent(),
                Value<String?> errorMessage = const Value.absent(),
                required DateTime createdAt,
                required DateTime updatedAt,
                Value<int> rowid = const Value.absent(),
              }) => DownloadTasksCompanion.insert(
                id: id,
                remotePath: remotePath,
                fileName: fileName,
                subject: subject,
                tier: tier,
                status: status,
                priority: priority,
                expectedSize: expectedSize,
                downloadedBytes: downloadedBytes,
                etag: etag,
                modified: modified,
                localPath: localPath,
                partPath: partPath,
                activeMirror: activeMirror,
                retryCount: retryCount,
                errorMessage: errorMessage,
                createdAt: createdAt,
                updatedAt: updatedAt,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$DownloadTasksTable, DownloadTask>(table),
                  BaseReferences<
                    _$AppDatabase,
                    $DownloadTasksTable,
                    DownloadTask
                  >(db, table, e),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$DownloadTasksTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $DownloadTasksTable,
      DownloadTask,
      $$DownloadTasksTableFilterComposer,
      $$DownloadTasksTableOrderingComposer,
      $$DownloadTasksTableAnnotationComposer,
      $$DownloadTasksTableCreateCompanionBuilder,
      $$DownloadTasksTableUpdateCompanionBuilder,
      (
        DownloadTask,
        BaseReferences<_$AppDatabase, $DownloadTasksTable, DownloadTask>,
      ),
      DownloadTask,
      PrefetchHooks Function()
    >;
typedef $$FavoritesTableCreateCompanionBuilder = FavoritesCompanion Function({
  required String remotePath,
  required String name,
  Value<bool> isDir,
  Value<String> subject,
  Value<int> size,
  required DateTime createdAt,
  Value<int> rowid,
});
typedef $$FavoritesTableUpdateCompanionBuilder = FavoritesCompanion Function({
  Value<String> remotePath,
  Value<String> name,
  Value<bool> isDir,
  Value<String> subject,
  Value<int> size,
  Value<DateTime> createdAt,
  Value<int> rowid,
});

class $$FavoritesTableFilterComposer
    extends Composer<_$AppDatabase, $FavoritesTable> {
  $$FavoritesTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get name => $composableBuilder(
    column: $table.name,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<bool> get isDir => $composableBuilder(
    column: $table.isDir,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get size => $composableBuilder(
    column: $table.size,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get createdAt => $composableBuilder(
    column: $table.createdAt,
    builder: (column) => ColumnFilters(column),
  );
}

class $$FavoritesTableOrderingComposer
    extends Composer<_$AppDatabase, $FavoritesTable> {
  $$FavoritesTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get name => $composableBuilder(
    column: $table.name,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<bool> get isDir => $composableBuilder(
    column: $table.isDir,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get size => $composableBuilder(
    column: $table.size,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get createdAt => $composableBuilder(
    column: $table.createdAt,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$FavoritesTableAnnotationComposer
    extends Composer<_$AppDatabase, $FavoritesTable> {
  $$FavoritesTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => column,
  );

  GeneratedColumn<String> get name =>
      $composableBuilder(column: $table.name, builder: (column) => column);

  GeneratedColumn<bool> get isDir =>
      $composableBuilder(column: $table.isDir, builder: (column) => column);

  GeneratedColumn<String> get subject =>
      $composableBuilder(column: $table.subject, builder: (column) => column);

  GeneratedColumn<int> get size =>
      $composableBuilder(column: $table.size, builder: (column) => column);

  GeneratedColumn<DateTime> get createdAt =>
      $composableBuilder(column: $table.createdAt, builder: (column) => column);
}

class $$FavoritesTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $FavoritesTable,
          Favorite,
          $$FavoritesTableFilterComposer,
          $$FavoritesTableOrderingComposer,
          $$FavoritesTableAnnotationComposer,
          $$FavoritesTableCreateCompanionBuilder,
          $$FavoritesTableUpdateCompanionBuilder,
          (Favorite, BaseReferences<_$AppDatabase, $FavoritesTable, Favorite>),
          Favorite,
          PrefetchHooks Function()
        > {
  $$FavoritesTableTableManager(_$AppDatabase db, $FavoritesTable table)
    : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$FavoritesTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$FavoritesTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$FavoritesTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> remotePath = const Value.absent(),
                Value<String> name = const Value.absent(),
                Value<bool> isDir = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<int> size = const Value.absent(),
                Value<DateTime> createdAt = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => FavoritesCompanion(
                remotePath: remotePath,
                name: name,
                isDir: isDir,
                subject: subject,
                size: size,
                createdAt: createdAt,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String remotePath,
                required String name,
                Value<bool> isDir = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<int> size = const Value.absent(),
                required DateTime createdAt,
                Value<int> rowid = const Value.absent(),
              }) => FavoritesCompanion.insert(
                remotePath: remotePath,
                name: name,
                isDir: isDir,
                subject: subject,
                size: size,
                createdAt: createdAt,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$FavoritesTable, Favorite>(table),
                  BaseReferences<_$AppDatabase, $FavoritesTable, Favorite>(
                    db,
                    table,
                    e,
                  ),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$FavoritesTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $FavoritesTable,
      Favorite,
      $$FavoritesTableFilterComposer,
      $$FavoritesTableOrderingComposer,
      $$FavoritesTableAnnotationComposer,
      $$FavoritesTableCreateCompanionBuilder,
      $$FavoritesTableUpdateCompanionBuilder,
      (Favorite, BaseReferences<_$AppDatabase, $FavoritesTable, Favorite>),
      Favorite,
      PrefetchHooks Function()
    >;
typedef $$RecentItemsTableCreateCompanionBuilder =
    RecentItemsCompanion Function({
      required String remotePath,
      required String name,
      Value<String> subject,
      Value<int> size,
      Value<String> ext,
      required DateTime lastOpenedAt,
      Value<int> lastPage,
      Value<int> totalPages,
      Value<int> rowid,
    });
typedef $$RecentItemsTableUpdateCompanionBuilder =
    RecentItemsCompanion Function({
      Value<String> remotePath,
      Value<String> name,
      Value<String> subject,
      Value<int> size,
      Value<String> ext,
      Value<DateTime> lastOpenedAt,
      Value<int> lastPage,
      Value<int> totalPages,
      Value<int> rowid,
    });

class $$RecentItemsTableFilterComposer
    extends Composer<_$AppDatabase, $RecentItemsTable> {
  $$RecentItemsTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get name => $composableBuilder(
    column: $table.name,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get size => $composableBuilder(
    column: $table.size,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get ext => $composableBuilder(
    column: $table.ext,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get lastOpenedAt => $composableBuilder(
    column: $table.lastOpenedAt,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get lastPage => $composableBuilder(
    column: $table.lastPage,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get totalPages => $composableBuilder(
    column: $table.totalPages,
    builder: (column) => ColumnFilters(column),
  );
}

class $$RecentItemsTableOrderingComposer
    extends Composer<_$AppDatabase, $RecentItemsTable> {
  $$RecentItemsTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get name => $composableBuilder(
    column: $table.name,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get subject => $composableBuilder(
    column: $table.subject,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get size => $composableBuilder(
    column: $table.size,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get ext => $composableBuilder(
    column: $table.ext,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get lastOpenedAt => $composableBuilder(
    column: $table.lastOpenedAt,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get lastPage => $composableBuilder(
    column: $table.lastPage,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get totalPages => $composableBuilder(
    column: $table.totalPages,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$RecentItemsTableAnnotationComposer
    extends Composer<_$AppDatabase, $RecentItemsTable> {
  $$RecentItemsTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => column,
  );

  GeneratedColumn<String> get name =>
      $composableBuilder(column: $table.name, builder: (column) => column);

  GeneratedColumn<String> get subject =>
      $composableBuilder(column: $table.subject, builder: (column) => column);

  GeneratedColumn<int> get size =>
      $composableBuilder(column: $table.size, builder: (column) => column);

  GeneratedColumn<String> get ext =>
      $composableBuilder(column: $table.ext, builder: (column) => column);

  GeneratedColumn<DateTime> get lastOpenedAt => $composableBuilder(
    column: $table.lastOpenedAt,
    builder: (column) => column,
  );

  GeneratedColumn<int> get lastPage =>
      $composableBuilder(column: $table.lastPage, builder: (column) => column);

  GeneratedColumn<int> get totalPages => $composableBuilder(
    column: $table.totalPages,
    builder: (column) => column,
  );
}

class $$RecentItemsTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $RecentItemsTable,
          RecentItem,
          $$RecentItemsTableFilterComposer,
          $$RecentItemsTableOrderingComposer,
          $$RecentItemsTableAnnotationComposer,
          $$RecentItemsTableCreateCompanionBuilder,
          $$RecentItemsTableUpdateCompanionBuilder,
          (
            RecentItem,
            BaseReferences<_$AppDatabase, $RecentItemsTable, RecentItem>,
          ),
          RecentItem,
          PrefetchHooks Function()
        > {
  $$RecentItemsTableTableManager(_$AppDatabase db, $RecentItemsTable table)
    : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$RecentItemsTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$RecentItemsTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$RecentItemsTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> remotePath = const Value.absent(),
                Value<String> name = const Value.absent(),
                Value<String> subject = const Value.absent(),
                Value<int> size = const Value.absent(),
                Value<String> ext = const Value.absent(),
                Value<DateTime> lastOpenedAt = const Value.absent(),
                Value<int> lastPage = const Value.absent(),
                Value<int> totalPages = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => RecentItemsCompanion(
                remotePath: remotePath,
                name: name,
                subject: subject,
                size: size,
                ext: ext,
                lastOpenedAt: lastOpenedAt,
                lastPage: lastPage,
                totalPages: totalPages,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String remotePath,
                required String name,
                Value<String> subject = const Value.absent(),
                Value<int> size = const Value.absent(),
                Value<String> ext = const Value.absent(),
                required DateTime lastOpenedAt,
                Value<int> lastPage = const Value.absent(),
                Value<int> totalPages = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => RecentItemsCompanion.insert(
                remotePath: remotePath,
                name: name,
                subject: subject,
                size: size,
                ext: ext,
                lastOpenedAt: lastOpenedAt,
                lastPage: lastPage,
                totalPages: totalPages,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$RecentItemsTable, RecentItem>(table),
                  BaseReferences<_$AppDatabase, $RecentItemsTable, RecentItem>(
                    db,
                    table,
                    e,
                  ),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$RecentItemsTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $RecentItemsTable,
      RecentItem,
      $$RecentItemsTableFilterComposer,
      $$RecentItemsTableOrderingComposer,
      $$RecentItemsTableAnnotationComposer,
      $$RecentItemsTableCreateCompanionBuilder,
      $$RecentItemsTableUpdateCompanionBuilder,
      (
        RecentItem,
        BaseReferences<_$AppDatabase, $RecentItemsTable, RecentItem>,
      ),
      RecentItem,
      PrefetchHooks Function()
    >;
typedef $$ReadingProgressTableCreateCompanionBuilder =
    ReadingProgressCompanion Function({
      required String remotePath,
      Value<int> lastPage,
      Value<int> totalPages,
      required DateTime updatedAt,
      Value<int> rowid,
    });
typedef $$ReadingProgressTableUpdateCompanionBuilder =
    ReadingProgressCompanion Function({
      Value<String> remotePath,
      Value<int> lastPage,
      Value<int> totalPages,
      Value<DateTime> updatedAt,
      Value<int> rowid,
    });

class $$ReadingProgressTableFilterComposer
    extends Composer<_$AppDatabase, $ReadingProgressTable> {
  $$ReadingProgressTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get lastPage => $composableBuilder(
    column: $table.lastPage,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<int> get totalPages => $composableBuilder(
    column: $table.totalPages,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get updatedAt => $composableBuilder(
    column: $table.updatedAt,
    builder: (column) => ColumnFilters(column),
  );
}

class $$ReadingProgressTableOrderingComposer
    extends Composer<_$AppDatabase, $ReadingProgressTable> {
  $$ReadingProgressTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get lastPage => $composableBuilder(
    column: $table.lastPage,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<int> get totalPages => $composableBuilder(
    column: $table.totalPages,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get updatedAt => $composableBuilder(
    column: $table.updatedAt,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$ReadingProgressTableAnnotationComposer
    extends Composer<_$AppDatabase, $ReadingProgressTable> {
  $$ReadingProgressTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get remotePath => $composableBuilder(
    column: $table.remotePath,
    builder: (column) => column,
  );

  GeneratedColumn<int> get lastPage =>
      $composableBuilder(column: $table.lastPage, builder: (column) => column);

  GeneratedColumn<int> get totalPages => $composableBuilder(
    column: $table.totalPages,
    builder: (column) => column,
  );

  GeneratedColumn<DateTime> get updatedAt =>
      $composableBuilder(column: $table.updatedAt, builder: (column) => column);
}

class $$ReadingProgressTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $ReadingProgressTable,
          ReadingProgressData,
          $$ReadingProgressTableFilterComposer,
          $$ReadingProgressTableOrderingComposer,
          $$ReadingProgressTableAnnotationComposer,
          $$ReadingProgressTableCreateCompanionBuilder,
          $$ReadingProgressTableUpdateCompanionBuilder,
          (
            ReadingProgressData,
            BaseReferences<
              _$AppDatabase,
              $ReadingProgressTable,
              ReadingProgressData
            >,
          ),
          ReadingProgressData,
          PrefetchHooks Function()
        > {
  $$ReadingProgressTableTableManager(
    _$AppDatabase db,
    $ReadingProgressTable table,
  ) : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$ReadingProgressTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$ReadingProgressTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$ReadingProgressTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> remotePath = const Value.absent(),
                Value<int> lastPage = const Value.absent(),
                Value<int> totalPages = const Value.absent(),
                Value<DateTime> updatedAt = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => ReadingProgressCompanion(
                remotePath: remotePath,
                lastPage: lastPage,
                totalPages: totalPages,
                updatedAt: updatedAt,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String remotePath,
                Value<int> lastPage = const Value.absent(),
                Value<int> totalPages = const Value.absent(),
                required DateTime updatedAt,
                Value<int> rowid = const Value.absent(),
              }) => ReadingProgressCompanion.insert(
                remotePath: remotePath,
                lastPage: lastPage,
                totalPages: totalPages,
                updatedAt: updatedAt,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$ReadingProgressTable, ReadingProgressData>(
                    table,
                  ),
                  BaseReferences<
                    _$AppDatabase,
                    $ReadingProgressTable,
                    ReadingProgressData
                  >(db, table, e),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$ReadingProgressTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $ReadingProgressTable,
      ReadingProgressData,
      $$ReadingProgressTableFilterComposer,
      $$ReadingProgressTableOrderingComposer,
      $$ReadingProgressTableAnnotationComposer,
      $$ReadingProgressTableCreateCompanionBuilder,
      $$ReadingProgressTableUpdateCompanionBuilder,
      (
        ReadingProgressData,
        BaseReferences<
          _$AppDatabase,
          $ReadingProgressTable,
          ReadingProgressData
        >,
      ),
      ReadingProgressData,
      PrefetchHooks Function()
    >;
typedef $$SyncMetaTableCreateCompanionBuilder = SyncMetaCompanion Function({
  required String key,
  required String value,
  required DateTime updatedAt,
  Value<int> rowid,
});
typedef $$SyncMetaTableUpdateCompanionBuilder = SyncMetaCompanion Function({
  Value<String> key,
  Value<String> value,
  Value<DateTime> updatedAt,
  Value<int> rowid,
});

class $$SyncMetaTableFilterComposer
    extends Composer<_$AppDatabase, $SyncMetaTable> {
  $$SyncMetaTableFilterComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnFilters<String> get key => $composableBuilder(
    column: $table.key,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<String> get value => $composableBuilder(
    column: $table.value,
    builder: (column) => ColumnFilters(column),
  );

  ColumnFilters<DateTime> get updatedAt => $composableBuilder(
    column: $table.updatedAt,
    builder: (column) => ColumnFilters(column),
  );
}

class $$SyncMetaTableOrderingComposer
    extends Composer<_$AppDatabase, $SyncMetaTable> {
  $$SyncMetaTableOrderingComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  ColumnOrderings<String> get key => $composableBuilder(
    column: $table.key,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<String> get value => $composableBuilder(
    column: $table.value,
    builder: (column) => ColumnOrderings(column),
  );

  ColumnOrderings<DateTime> get updatedAt => $composableBuilder(
    column: $table.updatedAt,
    builder: (column) => ColumnOrderings(column),
  );
}

class $$SyncMetaTableAnnotationComposer
    extends Composer<_$AppDatabase, $SyncMetaTable> {
  $$SyncMetaTableAnnotationComposer({
    required super.$db,
    required super.$table,
    super.joinBuilder,
    super.$addJoinBuilderToRootComposer,
    super.$removeJoinBuilderFromRootComposer,
  });
  GeneratedColumn<String> get key =>
      $composableBuilder(column: $table.key, builder: (column) => column);

  GeneratedColumn<String> get value =>
      $composableBuilder(column: $table.value, builder: (column) => column);

  GeneratedColumn<DateTime> get updatedAt =>
      $composableBuilder(column: $table.updatedAt, builder: (column) => column);
}

class $$SyncMetaTableTableManager
    extends
        RootTableManager<
          _$AppDatabase,
          $SyncMetaTable,
          SyncMetaData,
          $$SyncMetaTableFilterComposer,
          $$SyncMetaTableOrderingComposer,
          $$SyncMetaTableAnnotationComposer,
          $$SyncMetaTableCreateCompanionBuilder,
          $$SyncMetaTableUpdateCompanionBuilder,
          (
            SyncMetaData,
            BaseReferences<_$AppDatabase, $SyncMetaTable, SyncMetaData>,
          ),
          SyncMetaData,
          PrefetchHooks Function()
        > {
  $$SyncMetaTableTableManager(_$AppDatabase db, $SyncMetaTable table)
    : super(
        TableManagerState(
          db: db,
          table: table,
          createFilteringComposer: () =>
              $$SyncMetaTableFilterComposer($db: db, $table: table),
          createOrderingComposer: () =>
              $$SyncMetaTableOrderingComposer($db: db, $table: table),
          createComputedFieldComposer: () =>
              $$SyncMetaTableAnnotationComposer($db: db, $table: table),
          updateCompanionCallback:
              ({
                Value<String> key = const Value.absent(),
                Value<String> value = const Value.absent(),
                Value<DateTime> updatedAt = const Value.absent(),
                Value<int> rowid = const Value.absent(),
              }) => SyncMetaCompanion(
                key: key,
                value: value,
                updatedAt: updatedAt,
                rowid: rowid,
              ),
          createCompanionCallback:
              ({
                required String key,
                required String value,
                required DateTime updatedAt,
                Value<int> rowid = const Value.absent(),
              }) => SyncMetaCompanion.insert(
                key: key,
                value: value,
                updatedAt: updatedAt,
                rowid: rowid,
              ),
          withReferenceMapper: (p0) => p0
              .map(
                (e) => (
                  e.readTable<$SyncMetaTable, SyncMetaData>(table),
                  BaseReferences<_$AppDatabase, $SyncMetaTable, SyncMetaData>(
                    db,
                    table,
                    e,
                  ),
                ),
              )
              .toList(),
          prefetchHooksCallback: null,
        ),
      );
}

typedef $$SyncMetaTableProcessedTableManager =
    ProcessedTableManager<
      _$AppDatabase,
      $SyncMetaTable,
      SyncMetaData,
      $$SyncMetaTableFilterComposer,
      $$SyncMetaTableOrderingComposer,
      $$SyncMetaTableAnnotationComposer,
      $$SyncMetaTableCreateCompanionBuilder,
      $$SyncMetaTableUpdateCompanionBuilder,
      (
        SyncMetaData,
        BaseReferences<_$AppDatabase, $SyncMetaTable, SyncMetaData>,
      ),
      SyncMetaData,
      PrefetchHooks Function()
    >;

class $AppDatabaseManager {
  final _$AppDatabase _db;
  $AppDatabaseManager(this._db);
  $$FsNodesTableTableManager get fsNodes =>
      $$FsNodesTableTableManager(_db, _db.fsNodes);
  $$CachedFilesTableTableManager get cachedFiles =>
      $$CachedFilesTableTableManager(_db, _db.cachedFiles);
  $$DownloadTasksTableTableManager get downloadTasks =>
      $$DownloadTasksTableTableManager(_db, _db.downloadTasks);
  $$FavoritesTableTableManager get favorites =>
      $$FavoritesTableTableManager(_db, _db.favorites);
  $$RecentItemsTableTableManager get recentItems =>
      $$RecentItemsTableTableManager(_db, _db.recentItems);
  $$ReadingProgressTableTableManager get readingProgress =>
      $$ReadingProgressTableTableManager(_db, _db.readingProgress);
  $$SyncMetaTableTableManager get syncMeta =>
      $$SyncMetaTableTableManager(_db, _db.syncMeta);
}
