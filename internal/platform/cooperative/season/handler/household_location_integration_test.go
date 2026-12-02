package handler_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/pgtest"
	"github.com/MEKONG-GREEN/hop-tac-xa/migrations"
)

func (f *fixture) locationAccessRows(season string) (rows int, points int) {
	f.t.Helper()
	if err := pgtest.Get(f.t).AdminPool(f.t, migrations.PF).QueryRow(context.Background(),
		`SELECT count(*), coalesce(max(point_count), 0) FROM pf_coop.location_access WHERE tenant_id=$1 AND season_ref=$2::uuid`, f.tenant, season).Scan(&rows, &points); err != nil {
		f.t.Fatal(err)
	}
	return rows, points
}

// AH-9 (NĐ 13/2023) AC2–AC4: phản hồi vụ theo hộ và bản ghi việc không trả kinh độ/vĩ độ; tọa độ chỉ qua …/locations, mỗi
// lần đọc ghi một dòng nhật ký truy cập; ghi sổ lỗi thì không trả tọa độ; log ứng dụng không chứa tọa độ.
func TestAH9_SeasonLocationsAndAccessLog(t *testing.T) {
	f := newFixture(t)
	f.publishedSOP("AH9 OM5451", "OM5451")
	f.householdLand("2", true)
	c := f.memberA()
	gps := map[string]any{"source": "device", "lon": "106.1234567", "lat": "10.7654321", "accuracy_m": "4.5"}
	r := c.post(f.householdPath(), householdOpenBody(map[string]any{"area_ha": "0.50", "anchor_date": "2026-06-01", "gps": gps}))
	expect(t, r, http.StatusCreated, "mở vụ có GPS")
	season := str(r.body, "season", "season_ref")
	path := f.householdPath() + "/" + season
	event := str(r.body, "season", "current_event_id")
	if g := get(r.body, "season", "gps").(map[string]any); g["lon"] != nil || g["lat"] != nil || g["source"] != "device" || g["accuracy_m"] != "4.50" ||
		get(r.body, "season", "gps_missing") != false {
		t.Fatalf("phản hồi mở vụ còn tọa độ: %v", g)
	}
	tick := tickBody(3, event)
	tick["gps"] = gps
	r = c.postKey(path+"/task-completions", key(), tick)
	expect(t, r, http.StatusCreated, "tích việc có GPS")
	if g := get(r.body, "record", "gps").(map[string]any); g["lon"] != nil || g["lat"] != nil {
		t.Fatalf("bản ghi việc còn tọa độ: %v", g)
	}
	h := harvestBody(event, "3", "2026-09-20")
	h["gps"] = gps
	expect(t, c.post(path+"/harvest", h), http.StatusCreated, "khai báo có GPS")
	for _, raw := range [][]byte{c.get(path).raw, c.get(path + "/checklist").raw, c.get(f.householdPath()).raw} {
		body := string(raw)
		if strings.Contains(body, "106.1234567") || strings.Contains(body, "10.7654321") {
			t.Fatalf("phản hồi đọc còn tọa độ: %s", body)
		}
	}
	if n, _ := f.locationAccessRows(season); n != 0 {
		t.Fatalf("chưa xem vị trí mà đã có nhật ký: %d", n)
	}

	// AC3: xem vị trí trả các điểm và ghi nhật ký truy cập mỗi lần đọc.
	loc := c.get(path + "/locations")
	expect(t, loc, http.StatusOK, "xem vị trí")
	kinds := map[string]int{}
	for _, it := range list(loc.body, "items") {
		kinds[str(it, "kind")]++
		if str(it, "gps", "lon") != "106.1234567" || str(it, "gps", "lat") != "10.7654321" {
			t.Fatalf("điểm: %v", it)
		}
	}
	if kinds["season_event"] < 2 || kinds["task_record"] < 1 || kinds["harvest"] != 1 {
		t.Fatalf("loại điểm: %v", kinds)
	}
	if n, points := f.locationAccessRows(season); n != 1 || points != len(list(loc.body, "items")) {
		t.Fatalf("nhật ký truy cập: %d dòng, %d điểm", n, points)
	}
	expect(t, f.managerA().get(path+"/locations"), http.StatusOK, "Đại diện HTX xem")
	if n, _ := f.locationAccessRows(season); n != 2 {
		t.Fatalf("mỗi lần đọc một dòng: %d", n)
	}
	if r := f.memberB().get(path + "/locations"); r.status != http.StatusNotFound {
		t.Fatalf("HTX khác: %d %v", r.status, r.body)
	}
	if n, _ := f.locationAccessRows(season); n != 2 {
		t.Fatalf("HTX khác không được ghi nhật ký: %d", n)
	}

	// Đóng khi lỗi: không ghi được nhật ký thì không trả tọa độ.
	admin := pgtest.Get(t).AdminPool(t, migrations.PF)
	if _, err := admin.Exec(context.Background(), `REVOKE INSERT ON pf_coop.location_access FROM r_cooperative`); err != nil {
		t.Fatal(err)
	}
	failed := c.get(path + "/locations")
	if _, err := admin.Exec(context.Background(), `GRANT INSERT ON pf_coop.location_access TO r_cooperative`); err != nil {
		t.Fatal(err)
	}
	if failed.status < 500 || strings.Contains(string(failed.raw), "106.1234567") {
		t.Fatalf("ghi sổ lỗi vẫn trả tọa độ: %d %s", failed.status, failed.raw)
	}

	// AC4: log ứng dụng của máy chủ không chứa tọa độ.
	if logs := f.logs.String(); strings.Contains(logs, "106.1234567") || strings.Contains(logs, "10.7654321") || strings.Contains(logs, "106.123") {
		t.Fatalf("log lộ tọa độ: %s", logs)
	}
	if f.logs.String() == "" {
		t.Fatal("máy chủ test không ghi log nào — kiểm AC4 không có ý nghĩa")
	}
}
