package handler_test

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/pgtest"
	"github.com/MEKONG-GREEN/hop-tac-xa/migrations"
)

// fakeLabels: nhãn đã che của kho định danh; hộ trong fail trả lỗi kho.
type fakeLabels struct {
	labels map[uuid.UUID]string
	fail   map[uuid.UUID]bool
}

func (l fakeLabels) Label(_ context.Context, purpose port.IdentityPurpose, ref uuid.UUID) (port.IdentityLabel, error) {
	if purpose != port.IdentityFieldSupport || l.fail[ref] {
		return port.IdentityLabel{}, errors.New("kho định danh không phản hồi")
	}
	return port.IdentityLabel{Label: l.labels[ref]}, nil
}

// AH-125 AC1–AC5: Kế hoạch mùa vụ nhóm theo nông hộ — mỗi hộ đang tham gia HTX kèm số vụ, diện tích đang canh tác trên
// diện tích đất, các vụ đang canh tác (loại cây, giống, diện tích, tiến độ, sản lượng/rơm/ngày thu hoạch dự kiến);
// lọc hộ có vụ, phân trang theo hộ; Đại diện HTX chỉ đọc; phạm vi HTX.
func TestAH125_SeasonPlansByHousehold(t *testing.T) {
	f := newFixture(t)
	f.publishedSOP("AH125 OM5451", "OM5451")
	f.householdLand("3", true)
	// Hộ 3: kho trả nhãn rỗng (không lỗi) → cũng là nhãn không có.
	f.mod.svc.Labels = fakeLabels{labels: map[uuid.UUID]string{f.h1: "Nguyễn V*** A", f.h3: ""}, fail: map[uuid.UUID]bool{f.h2: true}}
	c := f.memberA()
	pathOf := func(hh uuid.UUID) string {
		return "/v1/cooperatives/" + f.coopA.String() + "/households/" + hh.String() + "/seasons"
	}
	open := func(hh uuid.UUID, area, anchor string) (ref, event, riceT string) {
		t.Helper()
		r := c.post(pathOf(hh), householdOpenBody(map[string]any{"area_ha": area, "anchor_date": anchor}))
		expect(t, r, http.StatusCreated, "mở vụ "+anchor)
		return str(r.body, "season", "season_ref"), str(r.body, "season", "current_event_id"), str(r.body, "season", "yield_estimate", "rice_t")
	}
	refA, _, riceA := open(f.h1, "1.00", "2026-07-01")
	refB, _, _ := open(f.h1, "0.50", "2026-06-01")
	_, eventC, _ := open(f.h1, "0.25", "2026-06-15")
	refD, _, _ := open(f.h2, "0.50", "2026-06-10")
	expect(t, c.post(pathOf(f.h1)+"/"+refB+"/yield-estimates", map[string]any{"expected_seq": 1, "rice_t": "4.00"}), http.StatusOK, "nhập dự kiến B")
	// C dừng: không còn trong kế hoạch.
	var refC string
	for _, it := range list(c.get(pathOf(f.h1)).body, "items") {
		if str(it, "current_event_id") == eventC {
			refC = str(it, "season_ref")
		}
	}
	expect(t, c.post(pathOf(f.h1)+"/"+refC+"/stop", map[string]any{"expected_season_event_id": eventC, "reason": "Ruộng bị ngập nặng, dừng vụ"}), http.StatusOK, "dừng C")

	base := "/v1/cooperatives/" + f.coopA.String() + "/season-plans"
	byRef := func(body map[string]any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range list(body, "items") {
			m := it.(map[string]any)
			out[m["household_ref"].(string)] = m
		}
		return out
	}
	r := c.get(base)
	expect(t, r, http.StatusOK, "Thành viên xem kế hoạch")
	hh := byRef(r.body)
	if len(hh) != 3 || r.body["next_cursor"] != nil {
		t.Fatalf("ba hộ đang tham gia HTX A: %v", r.body)
	}
	// Thứ tự theo household_ref.
	got := []string{}
	for _, it := range list(r.body, "items") {
		got = append(got, str(it, "household_ref"))
	}
	if !sort.StringsAreSorted(got) {
		t.Fatalf("thứ tự hộ: %v", got)
	}
	// AC1: số vụ, diện tích đang canh tác / diện tích đất; AC2: dòng vụ.
	h1 := hh[f.h1.String()]
	if num(h1, "season_count") != 2 || h1["label"] != "Nguyễn V*** A" || h1["label_unavailable"] != false ||
		!decimal.RequireFromString(h1["active_area_ha"].(string)).Equal(decimal.RequireFromString("1.5")) ||
		!decimal.RequireFromString(h1["land_area_ha"].(string)).Equal(decimal.RequireFromString("3")) {
		t.Fatalf("hộ 1: %v", h1)
	}
	seasons := list(h1, "seasons")
	if len(seasons) != 2 || str(seasons[0], "season_ref") != refB || str(seasons[1], "season_ref") != refA {
		t.Fatalf("vụ của hộ 1 (theo ngày mốc, bỏ vụ đã dừng): %v", seasons)
	}
	sA, sB := seasons[1].(map[string]any), seasons[0].(map[string]any)
	if sA["crop_code"] != "LUA" || sA["variety_code"] != "OM5451" || !decimal.RequireFromString(sA["area_ha"].(string)).Equal(decimal.NewFromInt(1)) || sA["status"] != "open" ||
		sA["expected_t"] != riceA || sA["expected_source"] != "computed" || sA["expected_straw_t"] == nil ||
		sA["expected_harvest_date"] == nil || sA["anchor_date"] != "2026-07-01" {
		t.Fatalf("vụ A: %v", sA)
	}
	if p, ok := sA["progress"].(map[string]any); !ok || num(p, "total") == 0 || num(p, "done") != 0 {
		t.Fatalf("tiến độ vụ A: %v", sA["progress"])
	}
	if sB["expected_t"] != "4.00" || sB["expected_source"] != "entered" {
		t.Fatalf("vụ B dự kiến nhập: %v", sB)
	}
	// Hộ 2: kho định danh lỗi → nhãn không có, vẫn trả kế hoạch.
	h2 := hh[f.h2.String()]
	if h2["label"] != nil || h2["label_unavailable"] != true || num(h2, "season_count") != 1 || str(list(h2, "seasons")[0], "season_ref") != refD {
		t.Fatalf("hộ 2: %v", h2)
	}
	// Hộ 3 chưa có vụ: vẫn hiện, 0 vụ.
	h3 := hh[f.h3.String()]
	if num(h3, "season_count") != 0 || len(list(h3, "seasons")) != 0 || !decimal.RequireFromString(h3["active_area_ha"].(string)).IsZero() ||
		h3["label"] != nil || h3["label_unavailable"] != true {
		t.Fatalf("hộ 3: %v", h3)
	}

	// Lọc hộ có vụ.
	if got := byRef(c.get(base + "?with_seasons=true").body); len(got) != 2 || got[f.h3.String()] != nil {
		t.Fatalf("chỉ hộ có vụ: %v", got)
	}
	expect(t, c.get(base+"?with_seasons=co"), http.StatusUnprocessableEntity, "with_seasons sai")
	// limit theo hợp đồng 1..50: sai dạng hoặc ngoài khoảng → 422, không âm thầm đổi về 20.
	for _, q := range []string{"0", "51", "abc", "-1"} {
		expectCode(t, c.get(base+"?limit="+q), http.StatusUnprocessableEntity, "validation_failed", "limit="+q)
	}
	if got := list(c.get(base+"?limit=50").body, "items"); len(got) != 3 {
		t.Fatalf("limit=50: %v", got)
	}
	// Phân trang theo hộ.
	seen := map[string]bool{}
	cursor := ""
	for i := 0; i < 4; i++ {
		q := base + "?limit=1"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		p := c.get(q)
		expect(t, p, http.StatusOK, "trang")
		for _, it := range list(p.body, "items") {
			seen[str(it, "household_ref")] = true
		}
		if p.body["next_cursor"] == nil {
			break
		}
		cursor = p.body["next_cursor"].(string)
	}
	if len(seen) != 3 {
		t.Fatalf("phân trang: %v", seen)
	}
	// Hộ ngừng tham gia không hiện.
	if _, err := pgtest.Get(t).AdminPool(t, migrations.PF).Exec(context.Background(), `UPDATE pf_coop.household SET active=false WHERE tenant_id=$1 AND household_ref=$2`, f.tenant, f.h3); err != nil {
		t.Fatal(err)
	}
	if got := byRef(c.get(base).body); len(got) != 2 {
		t.Fatalf("hộ ngừng tham gia: %v", got)
	}

	// AC4: Đại diện HTX đọc được, gọi API sửa bị từ chối.
	m := f.managerA()
	expect(t, m.get(base), http.StatusOK, "Đại diện xem kế hoạch")
	expect(t, m.post(pathOf(f.h1)+"/"+refA+"/yield-estimates", map[string]any{"expected_seq": 1, "rice_t": "5.00"}), http.StatusForbidden, "Đại diện sửa dự kiến")
	expect(t, m.post(pathOf(f.h1), householdOpenBody(map[string]any{"area_ha": "0.10", "anchor_date": "2026-08-01"})), http.StatusForbidden, "Đại diện mở vụ")
	// AC5: phạm vi HTX.
	expectCode(t, f.memberB().get(base), http.StatusNotFound, "cropcycle.household_not_found", "Thành viên HTX khác")
	expect(t, f.memberNoCoop().get(base), http.StatusNotFound, "Thành viên chưa gắn HTX")
	expect(t, f.farmer(f.h1).get(base), http.StatusForbidden, "nông dân")
	expect(t, f.platformAdmin().get(base), http.StatusOK, "Admin")

	// Hộ 2 chuyển sang HTX B khi vụ D còn mở ở HTX A: kế hoạch của HTX B hiện hộ 2 với 0 vụ và 0 ha đang canh tác của
	// HTX B (tiêu đề khớp bảng vụ), dù sức chứa diện tích của hộ vẫn tính vụ D (AH-61).
	if _, err := pgtest.Get(t).AdminPool(t, migrations.PF).Exec(context.Background(), `UPDATE pf_coop.household_membership SET org_ref=$1
	  WHERE tenant_id=$2 AND household_ref=$3 AND until_date IS NULL`, f.coopB, f.tenant, f.h2); err != nil {
		t.Fatal(err)
	}
	rb := f.memberB().get("/v1/cooperatives/" + f.coopB.String() + "/season-plans")
	expect(t, rb, http.StatusOK, "kế hoạch HTX B")
	moved := byRef(rb.body)[f.h2.String()]
	if moved == nil || num(moved, "season_count") != 0 || len(list(moved, "seasons")) != 0 ||
		!decimal.RequireFromString(moved["active_area_ha"].(string)).IsZero() {
		t.Fatalf("hộ 2 sau khi chuyển HTX: %v", moved)
	}
}
