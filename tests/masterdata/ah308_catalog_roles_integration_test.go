package masterdata_test

import (
	"net/http"
	"testing"

	"github.com/MEKONG-GREEN/hop-tac-xa/contracts/htxroles"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/masterdata/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/authz/authztest"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/ids"
)

// AH-308 AC3 (KH-04): Đại diện HTX soạn được SOP (dòng KHMV-FN-01-SOP) nhưng vẫn không tạo, sửa, ẩn loại cây, giống,
// mùa vụ — dòng KHMV-FN-01 của Đại diện HTX chỉ có R. Kiểm cả tài khoản kiêm Thành viên HTX.
func TestAH308_AC3_RepresentativeCannotWriteCropCatalogs(t *testing.T) {
	if htxroles.Can(htxroles.Representative, "KHMV-FN-01", htxroles.Create) || !htxroles.Can(htxroles.Representative, "KHMV-FN-01-SOP", htxroles.Create) {
		t.Fatal("ma trận: Đại diện HTX chỉ xem KHMV-FN-01, soạn KHMV-FN-01-SOP")
	}
	f := newFixture(t)
	f.withUsage(fakeUsage{})
	tid := f.seeded()
	admin := f.caller(tid, port.RoleMasterdataAdmin)
	crop := admin.newCrop(t, "Cây để thử quyền AH-308", "false")
	v := admin.newVariety(t, "LUA", "Giống để thử quyền AH-308", "95")
	s := admin.newSeason(t, "Mùa vụ để thử quyền AH-308", nil)

	rep := roleCaller(t, f, tid, htxroles.Representative)
	both := roleCaller(t, f, tid, htxroles.Representative)
	both.token = f.iss.Sign(t, authztest.Token{Subject: both.actor, TenantID: tid, Roles: []string{htxroles.Representative, htxroles.Member}, MFA: true, OrgRef: ids.New()})
	type call struct {
		method, path string
		body         any
	}
	calls := map[string]call{
		"tạo loại cây": {http.MethodPost, cropsPath, map[string]any{"name": "Cây trái phép", "attrs": map[string]string{"is_rice": "false"}}},
		"sửa loại cây": {http.MethodPut, cropsPath + "/" + crop, map[string]any{"name": "Đổi tên cây", "attrs": map[string]string{"is_rice": "false"}}},
		"ẩn loại cây":  {http.MethodPost, cropsPath + "/" + crop + "/deactivate", map[string]any{}},
		"tạo giống":    {http.MethodPost, varietiesPath, map[string]any{"name": "Giống trái phép", "attrs": variety("LUA", "90")}},
		"sửa giống":    {http.MethodPut, varietiesPath + "/" + v, map[string]any{"name": "Đổi tên giống", "attrs": variety("LUA", "90")}},
		"ẩn giống":     {http.MethodPost, varietiesPath + "/" + v + "/deactivate", map[string]any{}},
		"tạo mùa vụ":   {http.MethodPost, seasonsPath, map[string]any{"name": "Mùa vụ trái phép", "attrs": map[string]string{}}},
		"sửa mùa vụ":   {http.MethodPut, seasonsPath + "/" + s, map[string]any{"name": "Đổi tên mùa vụ", "attrs": map[string]string{}}},
		"ẩn mùa vụ":    {http.MethodPost, seasonsPath + "/" + s + "/deactivate", map[string]any{}},
		"xóa mùa vụ":   {http.MethodPost, seasonsPath + "/" + s + "/delete", nil},
		"xóa giống":    {http.MethodPost, varietiesPath + "/" + v + "/delete", nil},
		"xóa loại cây": {http.MethodPost, cropsPath + "/" + crop + "/delete", nil},
	}
	for who, c := range map[string]caller{"Đại diện HTX": rep, "kiêm Thành viên HTX": both} {
		for what, k := range calls {
			if st, b := c.adm(k.method, k.path, k.body); st != http.StatusForbidden {
				t.Fatalf("%s %s: %d %v", who, what, st, b)
			}
		}
	}
	// Dữ liệu không đổi: vẫn đang dùng, tên cũ.
	for path, name := range map[string]string{"crop/" + crop: "Cây để thử quyền AH-308", "rice_variety/" + v: "Giống để thử quyền AH-308", "season/" + s: "Mùa vụ để thử quyền AH-308"} {
		st, b := rep.get("/v1/masterdata/catalogs/" + path)
		if st != http.StatusOK || b["name"] != name || b["active"] != true {
			t.Fatalf("%s bị đổi: %d %v", path, st, b)
		}
	}
}
