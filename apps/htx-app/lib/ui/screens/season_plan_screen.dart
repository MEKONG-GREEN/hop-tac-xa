import 'package:agrigreen_mobile/data/sync/sync_api.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../application/household_season_service.dart';
import '../providers.dart';
import 'household_checklist_screen.dart';

/// Ngày `YYYY-MM-DD` → `dd/mm/yyyy`; trống → "—".
String planDay(Object? iso) {
  final m = RegExp(r'^(\d{4})-(\d{2})-(\d{2})$').firstMatch('${iso ?? ''}');
  return m == null ? '—' : '${m[3]}/${m[2]}/${m[1]}';
}

/// Số thập phân dạng chuỗi của máy chủ hiển thị kiểu Việt Nam (dấu phẩy).
String planNumber(Object? v, {String unit = ''}) =>
    v == null ? '—' : '${'$v'.replaceAll('.', ',')}$unit';

/// Tiến độ vụ: "40% · 2/5 việc"; phần trăm null (chưa có việc tính được) thì
/// chỉ "—" trước số việc, không ghép "%".
String planProgress(Map<dynamic, dynamic> p) {
  final percent = p['percent'] == null ? '—' : '${planNumber(p['percent'])}%';
  final counted = (p['total'] as num? ?? 0) - (p['skipped'] as num? ?? 0);
  return '$percent · ${p['done'] ?? 0}/$counted việc';
}

/// AC1: tiêu đề khối hộ — số vụ và diện tích đang canh tác trên diện tích đất.
String planHouseholdSummary(HouseholdJson h) =>
    '${h['season_count'] ?? 0} vụ · ${planNumber(h['active_area_ha'])} / '
    '${planNumber(h['land_area_ha'])} ha đang canh tác';

/// AH-125 (FN-04.4, UX-04, KH-07): Kế hoạch mùa vụ nhóm theo nông hộ cho Thành
/// viên HTX. Mỗi hộ một thẻ thu gọn (đóng mặc định), tải dần theo trang; mở thẻ
/// thấy các vụ đang canh tác; chạm vụ để xem lịch việc theo giai đoạn với ngày
/// dự kiến so với ngày thực tế (màn checklist có sẵn). Cần mạng.
class SeasonPlanScreen extends ConsumerStatefulWidget {
  const SeasonPlanScreen({super.key});
  @override
  ConsumerState<SeasonPlanScreen> createState() => _SeasonPlanScreenState();
}

class _SeasonPlanScreenState extends ConsumerState<SeasonPlanScreen> {
  final _items = <HouseholdJson>[];
  String? _coop, _next, _error;
  bool _loading = true, _withSeasons = false, _end = false;

  HouseholdSeasonService get _service => ref.services.crop.householdSeasons;

  @override
  void initState() {
    super.initState();
    _reload();
  }

  Future<void> _reload() async {
    setState(() {
      _items.clear();
      _next = null;
      _end = false;
      _error = null;
    });
    await _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final coop = _coop ??= await ref.services.profile.cooperativeRef();
      if (coop == null || coop.isEmpty) {
        throw StateError('Chưa có HTX trong phiên.');
      }
      final page = await _service.seasonPlans(
        coop,
        cursor: _next,
        withSeasons: _withSeasons,
      );
      if (!mounted) return;
      setState(() {
        _items.addAll(page.items);
        _next = page.next;
        _end = page.next == null || page.next!.isEmpty;
      });
    } on NetworkException {
      if (mounted) {
        setState(
          () => _error = 'Cần mạng để xem kế hoạch. Thử lại khi có mạng.',
        );
      }
    } catch (e) {
      if (mounted) setState(() => _error = 'Không tải được kế hoạch: $e');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _openSeason(String household, HouseholdJson plan) async {
    final coop = _coop;
    if (coop == null) return;
    try {
      final seasons = await _service.seasons(coop, household);
      final season = seasons
          .where((s) => s['season_ref'] == plan['season_ref'])
          .firstOrNull;
      if (!mounted) return;
      if (season == null) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Vụ không còn trong danh sách.')),
        );
        return;
      }
      await Navigator.of(context).push<void>(
        MaterialPageRoute(
          builder: (_) => HouseholdChecklistScreen(
            service: _service,
            coop: coop,
            household: household,
            season: season,
            // AC4: màn Kế hoạch mùa vụ chỉ xem; ghi việc làm ở màn Quản
            // lý nông hộ.
            canWrite: false,
          ),
        ),
      );
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text('Không mở được vụ: $e')));
    }
  }

  Widget _season(String household, HouseholdJson s) {
    final p = s['progress'] as Map?;
    final progress = p == null ? '—' : planProgress(p);
    final entered = s['expected_source'] == 'entered' ? ' (TV nhập)' : '';
    return ListTile(
      key: ValueKey('plan-season-${s['season_ref']}'),
      title: Text(
        '${s['season_code']} ${s['season_year']} · ${s['crop_code']} · '
        '${s['variety_code']}',
      ),
      subtitle: Text(
        'Diện tích ${planNumber(s['area_ha'], unit: ' ha')} · Tiến độ $progress\n'
        'Sản lượng dự kiến ${planNumber(s['expected_t'], unit: ' tấn')}$entered'
        ' · Rơm ${planNumber(s['expected_straw_t'], unit: ' tấn')}\n'
        'Thu hoạch dự kiến ${planDay(s['expected_harvest_date'])}',
      ),
      isThreeLine: true,
      trailing: const Icon(Icons.chevron_right),
      onTap: () => _openSeason(household, s),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Kế hoạch mùa vụ'),
        actions: [
          IconButton(
            onPressed: _loading ? null : _reload,
            icon: const Icon(Icons.refresh),
            tooltip: 'Tải lại',
          ),
        ],
      ),
      body: ListView(
        children: [
          SwitchListTile(
            title: const Text('Chỉ hộ có vụ'),
            value: _withSeasons,
            onChanged: _loading
                ? null
                : (v) {
                    _withSeasons = v;
                    _reload();
                  },
          ),
          if (_error != null)
            ListTile(
              leading: const Icon(Icons.cloud_off),
              title: Text(_error!),
              trailing: TextButton(
                onPressed: _load,
                child: const Text('Thử lại'),
              ),
            ),
          if (!_loading && _error == null && _items.isEmpty)
            const ListTile(title: Text('Không có nông hộ phù hợp.')),
          for (final h in _items)
            Card(
              child: ExpansionTile(
                key: ValueKey('plan-household-${h['household_ref']}'),
                title: Text(
                  '${h['label'] ?? 'Hộ ${h['household_code'] ?? ''}'}',
                ),
                subtitle: Text(planHouseholdSummary(h)),
                children: [
                  if ((h['seasons'] as List? ?? const []).isEmpty)
                    const ListTile(title: Text('Hộ chưa có vụ đang canh tác.')),
                  for (final s in (h['seasons'] as List? ?? const []))
                    if (s is Map)
                      _season(
                        '${h['household_ref']}',
                        s.cast<String, Object?>(),
                      ),
                ],
              ),
            ),
          if (_loading)
            const Padding(
              padding: EdgeInsets.all(16),
              child: Center(child: CircularProgressIndicator()),
            ),
          if (!_loading && !_end && _error == null)
            Center(
              child: TextButton(
                onPressed: _load,
                child: const Text('Tải thêm'),
              ),
            ),
        ],
      ),
    );
  }
}
