import 'package:agrigreen_htx/ui/screens/season_plan_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'household_season_screen_test.dart' show householdEnv;
import 'support/test_env.dart';

Map<String, Object?> _planSeason() => {
  'season_ref': 'season-125',
  'crop_code': 'LUA',
  'variety_code': 'OM5451',
  'season_code': 'DX',
  'season_year': 2026,
  'area_ha': '1.25',
  'status': 'open',
  'current_event_id': 'event-125',
  'anchor_date': '2026-06-01',
  'expected_harvest_date': '2026-09-09',
  'progress': {
    'percent': '40.00',
    'done': 2,
    'total': 5,
    'skipped': 0,
    'due': 1,
    'overdue': 1,
  },
  'expected_t': '7.50',
  'expected_straw_t': '2.63',
  'expected_source': 'entered',
};

void main() {
  test('AH-125: định dạng ngày, số, tiêu đề khối hộ', () {
    expect(planDay('2026-09-09'), '09/09/2026');
    expect(planDay(null), '—');
    expect(planNumber('7.50', unit: ' tấn'), '7,50 tấn');
    expect(planNumber(null), '—');
    expect(
      planProgress({'percent': '40.00', 'done': 2, 'total': 5, 'skipped': 1}),
      '40,00% · 2/4 việc',
    );
    // Phần trăm null: không ghép "%" sau "—".
    expect(
      planProgress({'percent': null, 'done': 0, 'total': 0, 'skipped': 0}),
      '— · 0/0 việc',
    );
    expect(
      planHouseholdSummary({
        'season_count': 1,
        'active_area_ha': '1.25',
        'land_area_ha': '3',
      }),
      '1 vụ · 1,25 / 3 ha đang canh tác',
    );
  });

  testWidgets(
    'AH-125: Thành viên HTX xem kế hoạch theo hộ, mở hộ thấy vụ, lọc hộ có vụ, '
    'chạm vụ sang lịch việc',
    (tester) async {
      tester.view.physicalSize = const Size(800, 1800);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final env = householdEnv('htx_member');
      final base = env.server.onGet!;
      final queries = <Map<String, String>>[];
      env.server.onGet = (path, query) async {
        if (path == '/v1/cooperatives/$coopRef/season-plans') {
          queries.add({...?query});
          return {
            'items': [
              {
                'household_ref': householdRef,
                'household_code': 'HO01',
                'label': 'Hộ thử nghiệm',
                'label_unavailable': false,
                'land_area_ha': '3',
                'active_area_ha': '1.25',
                'season_count': 1,
                'seasons': [_planSeason()],
              },
              if (query?['with_seasons'] != 'true')
                {
                  'household_ref': 'hh-2',
                  'household_code': 'HO02',
                  'label': null,
                  'label_unavailable': true,
                  'land_area_ha': null,
                  'active_area_ha': '0',
                  'season_count': 0,
                  'seasons': <Object?>[],
                },
            ],
            'next_cursor': null,
          };
        }
        if (path ==
            '/v1/cooperatives/$coopRef/households/$householdRef/seasons') {
          return {
            'items': [
              {
                ..._planSeason(),
                'household_ref': householdRef,
                'gps_missing': true,
                'sop_snapshot': {
                  'name': 'SOP lúa OM5451',
                  'version_no': 1,
                  'anchor_name': 'Ngày gieo',
                  'stages': <Object?>[],
                },
              },
            ],
            'next_cursor': null,
          };
        }
        if (path.endsWith('/seasons/season-125/checklist')) {
          return {
            'season_ref': 'season-125',
            'current_event_id': 'event-125',
            'records': <Object?>[],
            'progress': {
              'as_of_date': '2026-07-01',
              'percent': '40.00',
              'done': 2,
              'total': 5,
              'skipped': 0,
              'due': 1,
              'overdue': 1,
              'stages': [
                {
                  'seq': 1,
                  'name': 'Làm đất',
                  'status': 'done',
                  'tasks': [
                    {
                      'seq': 1,
                      'name': 'Cày ải',
                      'completion_status': 'done_late',
                      'done_on': '2026-06-02',
                      // Máy chủ cho tích, nhưng màn kế hoạch chỉ xem (AC4).
                      'can_complete': true,
                      'undated': false,
                      'from_date': '2026-05-25',
                      'to_date': '2026-05-30',
                    },
                  ],
                },
              ],
            },
          };
        }
        return base(path, query);
      };
      await loginToHome(tester, env);
      await openTile(tester, 'Kế hoạch mùa vụ');
      expect(find.text('Hộ thử nghiệm'), findsOneWidget);
      expect(find.text('1 vụ · 1,25 / 3 ha đang canh tác'), findsOneWidget);
      expect(find.text('Hộ HO02'), findsOneWidget);
      // Đóng mặc định: chưa thấy dòng vụ.
      expect(find.textContaining('DX 2026'), findsNothing);
      expect(queries.first['limit'], '20');
      await tapText(tester, 'Hộ thử nghiệm');
      expect(find.textContaining('DX 2026 · LUA · OM5451'), findsOneWidget);
      expect(find.textContaining('Tiến độ 40,00% · 2/5 việc'), findsOneWidget);
      expect(find.textContaining('7,50 tấn (TV nhập)'), findsOneWidget);
      expect(find.textContaining('Rơm 2,63 tấn'), findsOneWidget);
      expect(
        find.textContaining('Thu hoạch dự kiến 09/09/2026'),
        findsOneWidget,
      );
      // Lọc hộ có vụ.
      await tapText(tester, 'Chỉ hộ có vụ');
      expect(queries.last['with_seasons'], 'true');
      expect(find.text('Hộ HO02'), findsNothing);
      // Chạm vụ → lịch việc theo giai đoạn của vụ.
      final row = find.textContaining('DX 2026 · LUA · OM5451');
      if (row.evaluate().isEmpty) await tapText(tester, 'Hộ thử nghiệm');
      await tester.tap(row);
      await settle(tester);
      expect(
        find.byType(SeasonPlanScreen, skipOffstage: false),
        findsOneWidget,
      );
      expect(find.textContaining('Làm đất'), findsWidgets);
      // AC4: lịch việc mở từ Kế hoạch mùa vụ không có thao tác ghi (mở giai
      // đoạn để thấy việc).
      await tapOn(tester, find.textContaining('Làm đất · ').last);
      expect(find.textContaining('Cày ải'), findsWidgets);
      expect(find.byType(CheckboxListTile), findsNothing);
      expect(find.textContaining('Ghi chi tiết'), findsNothing);
    },
  );
}
