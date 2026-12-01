package handler_test

import (
	"context"
	"net/http"
	"testing"

	port "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/pgtest"
	"github.com/MEKONG-GREEN/hop-tac-xa/migrations"
)

// Kiểm thử AH-308 (KH-04): Đại diện HTX soạn, phát hành SOP vào danh mục dùng chung qua Application API, trên
// PostgreSQL thật. Quyền theo dòng KHMV-FN-01-SOP của contracts/htxroles; "người tạo" là created_by của SOP.

const retireBody = "Lý do đủ dài để ngừng áp dụng"

// createAppSOP tạo SOP nháp qua Application API và trả (ref mẫu, id phiên bản 1).
func (c caller) createAppSOP(name string, extra map[string]any) (tmpl, ver string) {
	c.f.t.Helper()
	r := c.post(sopsPath, sopBody(name, extra))
	expect(c.f.t, r, http.StatusCreated, "tạo SOP qua App API "+name)
	return str(r.body, "ref"), str(list(r.body, "versions")[0], "id")
}

// publishApp phát hành phiên bản ver qua Application API.
func (c caller) publishApp(ver string) resp {
	c.f.t.Helper()
	r := c.post(versionsPath+ver+"/publish", nil)
	expect(c.f.t, r, http.StatusOK, "phát hành qua App API "+ver)
	return r
}

func refsOf(r resp) map[string]bool {
	out := map[string]bool{}
	for _, it := range list(r.body, "items") {
		out[str(it, "ref")] = true
	}
	return out
}

// AC1: Đại diện HTX soạn SOP mới, phát hành → "Đang áp dụng", không cần Admin duyệt; SOP luôn ở danh mục dùng chung
// (phạm vi hệ thống, không gắn HTX) nên Thành viên HTX của HTX khác chọn được khi mở vụ.
func TestAH308_AC1_ManagerPublishesSharedSOP(t *testing.T) {
	f := newFixture(t)
	a := f.managerA()
	// Gửi phạm vi riêng của HTX A: máy chủ bỏ qua, SOP của Đại diện HTX luôn dùng chung.
	r := a.post(sopsPath, sopBody("SOP lúa của Đại diện HTX A", map[string]any{"scope": "htx", "cooperative_ref": f.coopA.String()}))
	expect(t, r, http.StatusCreated, "Đại diện HTX tạo SOP")
	tmpl, ver := str(r.body, "ref"), str(list(r.body, "versions")[0], "id")
	if str(r.body, "status") != "draft" || str(r.body, "scope") != "system" || get(r.body, "cooperative_ref") != nil ||
		str(r.body, "created_by") != a.actor.String() {
		t.Fatalf("SOP mới phải là Nháp, phạm vi hệ thống, người tạo là Đại diện HTX: %s", r.raw)
	}
	// Chưa phát hành: HTX khác không thấy.
	if refsOf(f.memberB().get(sopsPath))[tmpl] {
		t.Fatal("SOP nháp không được hiện cho HTX khác")
	}
	p := a.publishApp(ver)
	if str(p.body, "status") != "published" || str(list(p.body, "versions")[0], "state") != "active" {
		t.Fatalf("phát hành xong phải Đang áp dụng: %s", p.raw)
	}
	if n := len(f.outbox(port.EventSOPPublished)); n != 1 {
		t.Fatalf("phát hành phải phát một sự kiện %s, có %d", port.EventSOPPublished, n)
	}
	for who, c := range map[string]caller{"Thành viên HTX B": f.memberB(), "Đại diện HTX B": f.managerB(), "Thành viên HTX A": f.memberA()} {
		if !refsOf(c.get(sopsPath))[tmpl] {
			t.Fatalf("%s phải thấy SOP đã phát hành trong danh mục dùng chung", who)
		}
		expect(t, c.get(sopsPath+"/"+tmpl), http.StatusOK, who+" đọc SOP")
	}
	// Thành viên HTX B mở vụ theo hộ với SOP này.
	path := "/v1/cooperatives/" + f.coopB.String() + "/households/" + f.h4.String() + "/seasons"
	o := f.memberB().post(path, householdOpenBody(map[string]any{"sop_version_id": ver}))
	expect(t, o, http.StatusCreated, "Thành viên HTX B mở vụ với SOP của Đại diện HTX A")
	if str(o.body, "season", "sop_snapshot", "version_id") != ver {
		t.Fatalf("vụ phải ghim đúng phiên bản SOP: %s", o.raw)
	}
}

// AC2: Đại diện HTX khác sửa, tạo phiên bản mới, phát hành, ngừng áp dụng hay xóa SOP không phải của mình → 403
// cropcycle.sop_not_owner, dữ liệu không đổi; Admin sửa được (tài khoản người tạo bị khóa hoặc đã nghỉ).
func TestAH308_AC2_OnlyCreatorOrAdminEdits(t *testing.T) {
	f := newFixture(t)
	a, b, adm := f.managerA(), f.managerB(), f.platformAdmin()
	draft, draftVer := a.createAppSOP("SOP nháp của Đại diện HTX A", nil)
	pub, pubVer := a.createAppSOP("SOP phát hành của Đại diện HTX A", nil)
	a.publishApp(pubVer)

	info := map[string]any{"name": "Đổi tên trái phép", "crop": "LUA", "anchor_name": "Ngày sạ"}
	content := map[string]any{"stages": sopStages(), "steps": sopSteps()}
	writes := []struct{ path, what string }{
		{sopsPath + "/" + draft + "/info", "sửa thông tin"},
		{versionsPath + draftVer + "/steps", "sửa bản nháp"},
		{versionsPath + draftVer + "/publish", "phát hành"},
		{sopsPath + "/" + draft + "/delete", "xóa"},
		{sopsPath + "/" + pub + "/versions", "tạo phiên bản mới"},
		{sopsPath + "/" + pub + "/retire", "ngừng áp dụng"},
	}
	bodies := map[string]any{"sửa thông tin": info, "sửa bản nháp": content, "ngừng áp dụng": map[string]any{"reason": retireBody}}
	for _, w := range writes {
		body := bodies[w.what]
		expectCode(t, b.post(w.path, body), http.StatusForbidden, "cropcycle.sop_not_owner", "Đại diện HTX B "+w.what)
		// Cùng luật ở Admin API (máy chủ không dựa vào bề mặt gọi).
		expectCode(t, b.adminPost(w.path, body), http.StatusForbidden, "cropcycle.sop_not_owner", "Đại diện HTX B (Admin API) "+w.what)
		// Đại diện HTX khác cùng HTX cũng không phải người tạo.
		expectCode(t, f.managerA().post(w.path, body), http.StatusForbidden, "cropcycle.sop_not_owner", "Đại diện HTX A khác "+w.what)
		expectCode(t, f.memberA().post(w.path, body), http.StatusForbidden, "forbidden", "Thành viên HTX "+w.what)
	}
	d := a.get(sopsPath + "/" + draft + "?view=authoring")
	expect(t, d, http.StatusOK, "người tạo đọc SOP nháp")
	if str(d.body, "name") != "SOP nháp của Đại diện HTX A" || str(d.body, "status") != "draft" || len(list(d.body, "versions")) != 1 {
		t.Fatalf("SOP nháp bị đổi sau các lần bị từ chối: %s", d.raw)
	}
	pv := a.get(sopsPath + "/" + pub + "?view=authoring")
	if str(pv.body, "status") != "published" || len(list(pv.body, "versions")) != 1 {
		t.Fatalf("SOP đã phát hành bị đổi sau các lần bị từ chối: %s", pv.raw)
	}

	// Người tạo làm đủ vòng đời: sửa thông tin, sửa nháp, tạo phiên bản mới, phát hành.
	expect(t, a.post(sopsPath+"/"+draft+"/info", map[string]any{"name": "SOP nháp A đã đổi tên", "crop": "LUA", "anchor_name": "Ngày sạ"}), http.StatusOK, "người tạo sửa thông tin")
	expect(t, a.post(versionsPath+draftVer+"/steps", content), http.StatusOK, "người tạo sửa nháp")
	nv := a.post(sopsPath+"/"+pub+"/versions", nil)
	expect(t, nv, http.StatusCreated, "người tạo tạo phiên bản mới")
	v2 := str(list(nv.body, "versions")[1], "id")
	a.publishApp(v2)

	// Admin sửa SOP của Đại diện HTX (tài khoản người tạo bị khóa/đã nghỉ): Admin API và Application API.
	expect(t, adm.adminPost(sopsPath+"/"+draft+"/info", map[string]any{"name": "SOP nháp A do Admin sửa", "crop": "LUA", "anchor_name": "Ngày sạ"}), http.StatusOK, "Admin sửa thông tin")
	expect(t, adm.post(versionsPath+draftVer+"/steps", content), http.StatusOK, "Admin sửa nháp (App API)")
	expect(t, adm.adminPost(versionsPath+draftVer+"/publish", nil), http.StatusOK, "Admin phát hành")
	nv = adm.adminPost(sopsPath+"/"+pub+"/versions", nil)
	expect(t, nv, http.StatusCreated, "Admin tạo phiên bản mới")
	expect(t, adm.adminPost(versionsPath+str(list(nv.body, "versions")[2], "id")+"/publish", nil), http.StatusOK, "Admin phát hành phiên bản 3")
	expect(t, adm.adminPost(sopsPath+"/"+pub+"/retire", map[string]any{"reason": retireBody}), http.StatusOK, "Admin ngừng áp dụng")
	// SOP vẫn của người tạo: Admin sửa không đổi created_by.
	if got := str(a.get(sopsPath+"/"+pub+"?view=authoring").body, "created_by"); got != a.actor.String() {
		t.Fatalf("created_by đổi sau khi Admin sửa: %s", got)
	}

	// Người tạo ngừng áp dụng và xóa SOP của mình; Admin xóa SOP nháp của Đại diện HTX.
	_, ownVer := a.createAppSOP("SOP để người tạo ngừng", nil)
	own := str(a.publishApp(ownVer).body, "ref")
	expect(t, a.post(sopsPath+"/"+own+"/retire", map[string]any{"reason": retireBody}), http.StatusOK, "người tạo ngừng áp dụng")
	del1, _ := a.createAppSOP("SOP nháp để người tạo xóa", nil)
	expect(t, a.post(sopsPath+"/"+del1+"/delete", nil), http.StatusOK, "người tạo xóa nháp")
	del2, _ := a.createAppSOP("SOP nháp để Admin xóa", nil)
	expectCode(t, b.post(sopsPath+"/"+del2+"/delete", nil), http.StatusForbidden, "cropcycle.sop_not_owner", "Đại diện HTX B xóa")
	expect(t, adm.adminPost(sopsPath+"/"+del2+"/delete", nil), http.StatusOK, "Admin xóa nháp của Đại diện HTX")
	for _, ref := range []string{del1, del2} {
		expectCode(t, a.get(sopsPath+"/"+ref+"?view=authoring"), http.StatusNotFound, "cropcycle.sop_not_found", "SOP đã xóa")
	}
}

// AC4: tên SOP trùng (sau chuẩn hóa, với SOP của bất kỳ ai) → 409 cropcycle.sop_name_taken chỉ vào ô tên.
func TestAH308_AC4_DuplicateNameRejected(t *testing.T) {
	f := newFixture(t)
	a, b := f.managerA(), f.managerB()
	tmpl, _ := a.createAppSOP("SOP trùng tên AH-308", nil)
	f.createDraft("SOP của Admin AH-308", nil)
	expectField(t, b.post(sopsPath, sopBody("  sop TRÙNG   tên ah-308 ", nil)), http.StatusConflict, "cropcycle.sop_name_taken", "name", "Đại diện HTX khác trùng tên")
	expectField(t, a.post(sopsPath, sopBody("SOP của Admin AH-308", nil)), http.StatusConflict, "cropcycle.sop_name_taken", "name", "trùng tên SOP của Admin")
	expectField(t, a.post(sopsPath+"/"+tmpl+"/info", map[string]any{"name": "sop của admin ah-308", "crop": "LUA", "anchor_name": "Ngày sạ"}),
		http.StatusConflict, "cropcycle.sop_name_taken", "name", "đổi sang tên trùng")
	expectField(t, a.post(sopsPath+"/"+tmpl+"/clone", map[string]any{"name": "SOP trùng tên AH-308"}), http.StatusConflict, "cropcycle.sop_name_taken", "name", "bản sao trùng tên")
}

// AH-308: chế độ soạn của Application API (?view=authoring). Đại diện HTX thấy SOP đang áp dụng của mọi người và mọi
// SOP mình tạo; không thấy nháp của người khác hay SOP riêng của HTX khác. Đọc mặc định (không view) giữ nguyên.
func TestAH308_AuthoringList(t *testing.T) {
	f := newFixture(t)
	a, b := f.managerA(), f.managerB()
	adminDraft, _ := f.createDraft("SOP nháp của Admin", nil)
	adminPub, _ := f.publishedSOP("SOP đang áp dụng của Admin", "")
	coopB := f.sopAdmin.adminPost(sopsPath, sopBody("SOP riêng HTX B", map[string]any{"scope": "htx", "cooperative_ref": f.coopB.String()}))
	expect(t, coopB, http.StatusCreated, "SOP riêng HTX B")
	f.publishDraft(str(list(coopB.body, "versions")[0], "id"))
	coopBRef := str(coopB.body, "ref")
	aDraft, aDraftVer := a.createAppSOP("SOP nháp A", nil)
	aPub, aPubVer := a.createAppSOP("SOP đang áp dụng A", nil)
	a.publishApp(aPubVer)
	aRet, aRetVer := a.createAppSOP("SOP đã ngừng A", nil)
	a.publishApp(aRetVer)
	expect(t, a.post(sopsPath+"/"+aRet+"/retire", map[string]any{"reason": retireBody}), http.StatusOK, "ngừng SOP A")
	bDraft, bDraftVer := b.createAppSOP("SOP nháp B", nil)
	bPub, bPubVer := b.createAppSOP("SOP đang áp dụng B", nil)
	b.publishApp(bPubVer)
	bRet, bRetVer := b.createAppSOP("SOP đã ngừng B", nil)
	b.publishApp(bRetVer)
	expect(t, b.post(sopsPath+"/"+bRet+"/retire", map[string]any{"reason": retireBody}), http.StatusOK, "ngừng SOP B")

	r := a.get(sopsPath + "?view=authoring&limit=200")
	expect(t, r, http.StatusOK, "Đại diện HTX A đọc danh sách soạn")
	seen := refsOf(r)
	for ref, want := range map[string]bool{adminPub: true, aDraft: true, aPub: true, aRet: true, bPub: true,
		adminDraft: false, bDraft: false, bRet: false, coopBRef: false} {
		if seen[ref] != want {
			t.Errorf("danh sách soạn của Đại diện HTX A: %s có mặt = %v, cần %v", ref, seen[ref], want)
		}
	}
	for _, it := range list(r.body, "items") {
		if str(it, "created_by") == "" {
			t.Fatalf("thiếu created_by: %v", it)
		}
	}
	drafts := refsOf(a.get(sopsPath + "?view=authoring&status=draft"))
	if len(drafts) != 1 || !drafts[aDraft] {
		t.Fatalf("lọc Nháp chỉ còn nháp của mình: %v", drafts)
	}
	// Đọc mặc định của Application API không đổi: chỉ SOP đã phát hành nhìn thấy được.
	def := refsOf(a.get(sopsPath + "?limit=200"))
	if def[aDraft] || def[aRet] || !def[aPub] || !def[adminPub] || def[coopBRef] {
		t.Fatalf("đọc mặc định của Đại diện HTX phải giữ như cũ: %v", def)
	}
	// Admin ở chế độ soạn thấy mọi mẫu.
	all := refsOf(f.platformAdmin().get(sopsPath + "?view=authoring&limit=200"))
	for _, ref := range []string{adminDraft, bDraft, bRet, coopBRef, aDraft} {
		if !all[ref] {
			t.Fatalf("Admin ở chế độ soạn phải thấy %s", ref)
		}
	}

	// Chi tiết: SOP của mình có bản nháp; SOP người khác chỉ bản đã phát hành; nháp người khác → 404.
	d := a.get(sopsPath + "/" + aDraft + "?view=authoring")
	expect(t, d, http.StatusOK, "đọc nháp của mình")
	if str(list(d.body, "versions")[0], "status") != "draft" {
		t.Fatalf("SOP của mình phải có bản nháp: %s", d.raw)
	}
	expectCode(t, a.get(sopsPath+"/"+bDraft+"?view=authoring"), http.StatusNotFound, "cropcycle.sop_not_found", "nháp của người khác")
	expectCode(t, a.get(sopsPath+"/"+coopBRef+"?view=authoring"), http.StatusNotFound, "cropcycle.sop_not_found", "SOP riêng HTX khác")
	nv := b.post(sopsPath+"/"+bPub+"/versions", nil)
	expect(t, nv, http.StatusCreated, "B tạo phiên bản nháp mới")
	bPubV2 := str(list(nv.body, "versions")[1], "id")
	o := a.get(sopsPath + "/" + bPub + "?view=authoring")
	expect(t, o, http.StatusOK, "đọc SOP đang áp dụng của người khác")
	if vs := list(o.body, "versions"); len(vs) != 1 || str(vs[0], "status") != "published" {
		t.Fatalf("SOP người khác chỉ hiện phiên bản đã phát hành: %s", o.raw)
	}
	expect(t, a.get(versionsPath+aDraftVer+"?view=authoring"), http.StatusOK, "phiên bản nháp của mình")
	expectCode(t, a.get(versionsPath+bDraftVer+"?view=authoring"), http.StatusNotFound, "cropcycle.sop_not_found", "phiên bản nháp của người khác")
	expectCode(t, a.get(versionsPath+bPubV2+"?view=authoring"), http.StatusNotFound, "cropcycle.sop_not_found", "bản nháp mới của SOP người khác")
	expect(t, a.get(versionsPath+bPubVer+"?view=authoring"), http.StatusOK, "phiên bản đã phát hành của người khác")

	// Nhân bản: SOP đang áp dụng của người khác được; nháp người khác, SOP riêng HTX khác → 404; bản sao luôn dùng chung.
	cl := a.post(sopsPath+"/"+adminPub+"/clone", map[string]any{"name": "Bản sao của Đại diện HTX A", "scope": "htx", "cooperative_ref": f.coopA.String()})
	expect(t, cl, http.StatusCreated, "nhân bản SOP của Admin")
	if str(cl.body, "scope") != "system" || get(cl.body, "cooperative_ref") != nil || str(cl.body, "created_by") != a.actor.String() || str(cl.body, "status") != "draft" {
		t.Fatalf("bản sao phải là nháp dùng chung của Đại diện HTX A: %s", cl.raw)
	}
	expectCode(t, a.post(sopsPath+"/"+bDraft+"/clone", map[string]any{"name": "Bản sao nháp người khác"}), http.StatusNotFound, "cropcycle.sop_not_found", "nhân bản nháp người khác")
	expectCode(t, a.post(sopsPath+"/"+coopBRef+"/clone", map[string]any{"name": "Bản sao SOP riêng HTX B"}), http.StatusNotFound, "cropcycle.sop_not_found", "nhân bản SOP riêng HTX khác")

	// Vai không soạn được: chế độ soạn bị từ chối; view lạ → 422.
	for who, c := range map[string]caller{"Thành viên HTX": f.memberA(), "cán bộ KN": f.officerA(), "param_approver": f.approver} {
		expectCode(t, c.get(sopsPath+"?view=authoring"), http.StatusForbidden, "forbidden", who+" đọc chế độ soạn")
	}
	expectField(t, a.get(sopsPath+"?view=all"), http.StatusUnprocessableEntity, "validation_failed", "view", "view lạ")
}

// AH-308: Thành viên HTX, cán bộ KN không tạo SOP; Đại diện HTX không nhập SOP từ Excel, không gắn giống ↔ SOP
// (chỉ Admin API, vai soạn SOP); tài khoản Đại diện HTX chưa gắn HTX không ghi được.
func TestAH308_RolesAndExcludedFunctions(t *testing.T) {
	f := newFixture(t)
	for who, c := range map[string]caller{"Thành viên HTX": f.memberA(), "cán bộ KN": f.officerA(), "nông dân": f.farmer(f.h1)} {
		expectCode(t, c.post(sopsPath, sopBody("SOP của "+who, nil)), http.StatusForbidden, "forbidden", who+" tạo SOP")
	}
	if r := f.managerNoCoop().post(sopsPath, sopBody("SOP của Đại diện chưa gắn HTX", nil)); r.status != http.StatusForbidden {
		t.Fatalf("Đại diện HTX chưa gắn HTX tạo SOP: %d %s", r.status, r.raw)
	}
	pub, _ := f.publishedSOP("SOP để gắn giống", "")
	a := f.managerA()
	f.seedImportCatalogs()
	wb := sopWorkbook(t, f.importTemplate(f.sopAdmin), minimalSOP("SOP Excel của Đại diện HTX"))
	expectCode(t, f.importSOP(a, wb, key()), http.StatusForbidden, "forbidden", "Đại diện HTX nhập SOP từ Excel (Admin API)")
	expectCode(t, a.adminPost("/v1/cropcycle/variety-bindings", map[string]any{"variety_code": "OM5451", "template_ref": pub}),
		http.StatusForbidden, "forbidden", "Đại diện HTX gắn giống (Admin API)")
	for _, path := range []string{"/v1/cropcycle/sop-imports", "/v1/cropcycle/variety-bindings"} {
		if r := a.post(path, map[string]any{"variety_code": "OM5451", "template_ref": pub}); r.status != http.StatusNotFound && r.status != http.StatusMethodNotAllowed {
			t.Fatalf("Application API không có route ghi %s: %d %s", path, r.status, r.raw)
		}
	}
	if n := sopCount(f); n != 1 {
		t.Fatalf("không SOP nào được tạo thêm: %d", n)
	}
}

// Mẫu nháp có created_by rỗng (dữ liệu nạp sẵn, tài khoản dịch vụ) không lọt vào danh sách đọc thường của App API hay
// danh sách soạn của Đại diện HTX khác: điều kiện "mẫu của chính mình" chỉ áp khi lọc theo một người tạo cụ thể.
func TestAH308_ZeroCreatorDraftNotListed(t *testing.T) {
	f := newFixture(t)
	tmpl, _ := f.managerA().createAppSOP("SOP nháp nạp sẵn", nil)
	ctx := context.Background()
	tx, err := pgtest.Get(t).AdminPool(t, migrations.PF).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Bỏ qua trigger bất biến created_by chỉ để dựng dữ liệu nạp sẵn.
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE pf_coop.sop_template SET created_by = '00000000-0000-0000-0000-000000000000' WHERE ref = $1`, tmpl); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for who, r := range map[string]resp{
		"Thành viên HTX A (đọc thường)": f.memberA().get(sopsPath),
		"Đại diện HTX B (chế độ soạn)":  f.managerB().get(sopsPath + "?view=authoring"),
		"Đại diện HTX A (chế độ soạn)":  f.managerA().get(sopsPath + "?view=authoring"),
	} {
		expect(t, r, http.StatusOK, who)
		if refsOf(r)[tmpl] {
			t.Fatalf("%s không được thấy SOP nháp có created_by rỗng: %s", who, r.raw)
		}
	}
}
