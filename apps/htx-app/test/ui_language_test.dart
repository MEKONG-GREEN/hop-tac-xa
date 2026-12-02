// AH-246 (UX-TP-01): chữ hiển thị trên app không có từ tiếng Anh hay viết tắt
// bị cấm. Danh sách từ cấm và danh sách viết tắt được giữ đọc từ bảng thuật ngữ
// (docs/conventions/thuat-ngu-hien-thi.md, mục "Quy tắc chữ hiển thị"), cùng
// nguồn với test của web (apps/web-htx/src/lib/uiLanguage.test.ts).
//
// Đọc mã nguồn của lib/ui (app) và lib/ui (gói agrigreen_mobile dùng chung),
// tách chuỗi bằng bộ đọc chuỗi Dart nhỏ ở dưới (bỏ chú thích, phần `${…}`,
// chuỗi thô r'…'). Một chuỗi được coi là chữ hiển thị khi:
//   - là đối số đầu của Text(…), SelectableText(…), Tag(…); hoặc
//   - là giá trị của tham số tên chữ hiển thị: labelText:, hintText:,
//     helperText:, errorText:, tooltip:, label:, title:, subtitle:, message:,
//     text:, ok:, cancel:, …Label:, …Title:, …Text:; hoặc
//   - đứng liền sau một chuỗi hiển thị (nối chuỗi kề nhau hay bằng `+`); hoặc
//   - có chữ tiếng Việt có dấu (chữ cho người đọc, ở bất cứ đâu).
// Không xét `value:`, `ValueKey(…)`, khóa map, tên route: đó là mã, không hiện.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _glossaryPath = '../../docs/conventions/thuat-ngu-hien-thi.md';
const _roots = ['lib/ui', '../../packages/agrigreen_mobile/lib/ui'];

/// Các mục trong dấu nháy ngược của dòng danh sách đậm có tiêu đề [heading].
List<String> glossaryList(String markdown, String heading) {
  final line = markdown
      .split('\n')
      .firstWhere(
        (l) => l.startsWith('- **$heading'),
        orElse: () => throw StateError('thiếu dòng "$heading" trong bảng'),
      );
  return RegExp(r'`([^`]+)`').allMatches(line).map((m) => m[1]!).toList();
}

/// Một chuỗi trong mã nguồn: vị trí bắt đầu, kết thúc và phần chữ (phần
/// `${…}`/`$tên` thay bằng khoảng trắng).
class DartString {
  DartString(this.start, this.end, this.text);
  final int start;
  final int end;
  final String text;
}

/// Bộ đọc chuỗi Dart đủ dùng cho test: bỏ chú thích, hiểu chuỗi '…', "…",
/// '''…''', """…""", chuỗi thô r'…' và phần nội suy lồng nhau.
List<DartString> dartStrings(String src) => _StringReader(src).read();

class _StringReader {
  _StringReader(this.src);
  final String src;
  final out = <DartString>[];
  static final _ident = RegExp(r'[A-Za-z_]');
  static final _word = RegExp(r'\w');

  List<DartString> read() {
    var i = 0;
    while (i < src.length) {
      if (src.startsWith('//', i)) {
        final nl = src.indexOf('\n', i);
        i = nl < 0 ? src.length : nl;
      } else if (src.startsWith('/*', i)) {
        final e = src.indexOf('*/', i + 2);
        i = e < 0 ? src.length : e + 2;
      } else if (src[i] == "'" || src[i] == '"') {
        i = _string(i, collect: true);
      } else if (src[i] == 'r' &&
          i + 1 < src.length &&
          (src[i + 1] == "'" || src[i + 1] == '"') &&
          (i == 0 || !_word.hasMatch(src[i - 1]))) {
        i = _string(i, collect: true);
      } else {
        i++;
      }
    }
    return out;
  }

  /// Đọc một chuỗi bắt đầu ở [at] (dấu nháy hoặc chữ r); trả vị trí sau chuỗi.
  int _string(int at, {required bool collect}) {
    var p = at;
    final raw = src[p] == 'r';
    if (raw) p++;
    final q = src[p];
    final close = src.startsWith(q * 3, p) ? q * 3 : q;
    p += close.length;
    final buf = StringBuffer();
    while (p < src.length && !src.startsWith(close, p)) {
      final c = src[p];
      final next = p + 1 < src.length ? src[p + 1] : '';
      if (!raw && c == r'\') {
        buf.write(next);
        p += 2;
      } else if (!raw && c == r'$' && next == '{') {
        p = _braces(p + 1);
        buf.write(' ');
      } else if (!raw && c == r'$' && _ident.hasMatch(next)) {
        p++;
        while (p < src.length && _word.hasMatch(src[p])) {
          p++;
        }
        buf.write(' ');
      } else {
        buf.write(c);
        p++;
      }
    }
    p += close.length;
    if (collect) out.add(DartString(at, p, buf.toString()));
    return p;
  }

  /// Bỏ qua khối `{…}` của nội suy (có thể chứa chuỗi lồng); trả vị trí sau `}`.
  int _braces(int at) {
    var p = at + 1;
    var depth = 1;
    while (p < src.length && depth > 0) {
      final c = src[p];
      if (c == "'" || c == '"') {
        p = _string(p, collect: false);
        continue;
      }
      if (c == '{') depth++;
      if (c == '}') depth--;
      p++;
    }
    return p;
  }
}

final _visibleCall = RegExp(r'\b(Text|SelectableText|Tag)\(\s*$');
final _visibleArg = RegExp(
  r'\b(labelText|hintText|helperText|errorText|counterText|prefixText|'
  r'suffixText|tooltip|label|title|subtitle|message|text|ok|cancel|'
  r'[a-z][A-Za-z]*(Label|Title|Text))\s*:\s*$',
);
final _vietnamese = RegExp(
  r'[àáạảãâầấậẩẫăằắặẳẵèéẹẻẽêềếệểễìíịỉĩòóọỏõôồốộổỗơờớợởỡùúụủũưừứựửữỳýỵỷỹđ]',
  caseSensitive: false,
);

/// Các chuỗi hiển thị của một tệp (xem chú thích đầu tệp).
List<DartString> visibleStrings(String src) {
  final strings = dartStrings(src);
  final out = <DartString>[];
  var prevVisible = false;
  int? prevEnd;
  for (final s in strings) {
    final from = (s.start - 80).clamp(0, s.start);
    final before = src
        .substring(from, s.start)
        .replaceAll(RegExp(r'\bconst\s+$'), '');
    final gap = prevEnd == null || prevEnd > s.start
        ? null
        : src.substring(prevEnd, s.start);
    final continues =
        prevVisible && gap != null && RegExp(r'^\s*\+?\s*$').hasMatch(gap);
    final visible =
        continues ||
        _visibleCall.hasMatch(before) ||
        _visibleArg.hasMatch(before) ||
        _vietnamese.hasMatch(s.text);
    if (visible) out.add(s);
    prevVisible = visible;
    prevEnd = s.end;
  }
  return out;
}

void main() {
  final glossary = File(_glossaryPath).readAsStringSync();
  final banned = glossaryList(glossary, 'Từ cấm trong chữ hiển thị');
  final allowed = glossaryList(glossary, 'Viết tắt và tên riêng được giữ');
  final bannedSet = {for (final w in banned) w.toLowerCase()};
  final allowedSet = {for (final w in allowed) w.toLowerCase()};

  // Cụm có dấu gạch dưới (`sync_now`) là tên kỹ thuật, không tách ra để so.
  List<String> bannedWordsIn(String text) =>
      RegExp(r'[\p{L}\p{N}_]+', unicode: true)
          .allMatches(text)
          .map((m) => m[0]!)
          .where(
            (w) =>
                !w.contains('_') &&
                !allowedSet.contains(w.toLowerCase()) &&
                bannedSet.contains(w.toLowerCase()),
          )
          .toList();

  var scanned = 0;
  List<String> scan(String name, String src) {
    final hits = <String>[];
    for (final s in visibleStrings(src)) {
      scanned++;
      for (final w in bannedWordsIn(s.text)) {
        final line = '\n'.allMatches(src.substring(0, s.start)).length + 1;
        hits.add('$name:$line "$w" trong "${s.text.trim()}"');
      }
    }
    return hits;
  }

  group('AH-246: chữ hiển thị trên app không có từ cấm (UX-TP-01)', () {
    test('bảng thuật ngữ có hai danh sách, không giao nhau', () {
      expect(banned.length, greaterThanOrEqualTo(10));
      expect(banned, containsAll(['Pending', 'Draft', 'Approve', 'Submit']));
      expect(banned, contains('QC'));
      expect(allowed, containsAll(['HTX', 'SOP', 'GPS']));
      expect(
        banned.where((w) => allowedSet.contains(w.toLowerCase())),
        isEmpty,
      );
    });

    test('bộ quét bắt chữ hiển thị, bỏ qua khóa, giá trị và chú thích', () {
      const sample = '''
// Text('Pending') trong chú thích không tính
final a = Text('Draft');
final b = TextField(decoration: InputDecoration(labelText: 'Search'));
final c = IconButton(tooltip: 'Edit', onPressed: null);
final d = RadioListTile(value: 'done', title: const Text('Xong'));
final e = ValueKey('status');
final f = Text('Đã gửi \${x.count} bản ghi, Status: ' 'OK');
final g = map['pending'];
final h = Text('Mã QR, tệp PDF, SOP của HTX, \${'Cancel'}');
final i = Text(r'Đang chờ \$Submit');
''';
      expect(scan('mẫu', sample), [
        'mẫu:2 "Draft" trong "Draft"',
        'mẫu:3 "Search" trong "Search"',
        'mẫu:4 "Edit" trong "Edit"',
        'mẫu:7 "Status" trong "Đã gửi   bản ghi, Status:"',
        'mẫu:7 "OK" trong "OK"',
        'mẫu:10 "Submit" trong "Đang chờ \$Submit"',
      ]);
    });

    test('không tệp giao diện nào có từ cấm', () {
      final hits = <String>[];
      for (final root in _roots) {
        final files =
            Directory(root)
                .listSync(recursive: true)
                .whereType<File>()
                .where((f) => f.path.endsWith('.dart'))
                .toList()
              ..sort((a, b) => a.path.compareTo(b.path));
        expect(files, isNotEmpty, reason: root);
        for (final f in files) {
          hits.addAll(scan(f.path, f.readAsStringSync()));
        }
      }
      expect(hits, isEmpty);
      // Bộ đọc chuỗi hỏng thì số chuỗi quét được tụt mạnh: chặn đạt giả.
      expect(scanned, greaterThan(800), reason: 'số chuỗi hiển thị đã quét');
    });
  });
}
