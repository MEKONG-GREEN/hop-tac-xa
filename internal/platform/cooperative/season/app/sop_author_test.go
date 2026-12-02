package app

import (
	"errors"
	"testing"

	"github.com/MEKONG-GREEN/hop-tac-xa/contracts/htxroles"
	port "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/domain"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/store"
	partyport "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/party/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/authz"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/ids"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/problem"
)

// TestSOPAuthorAccess_AH308: quyền soạn SOP theo dòng KHMV-FN-01-SOP của bảng quyền dùng chung. Vai soạn SOP của Admin
// API toàn quyền; Đại diện HTX (kể cả kiêm Thành viên HTX) chỉ sửa SOP của mình; Thành viên HTX, vai ngoài ma trận → 403.
func TestSOPAuthorAccess_AH308(t *testing.T) {
	cases := []struct {
		roles []string
		ok    bool
		own   bool
	}{
		{[]string{port.RoleSOPAdmin}, true, false},
		{[]string{authz.RolePlatformAdmin}, true, false},
		{[]string{htxroles.Representative}, true, true},
		{[]string{htxroles.Representative, htxroles.Member}, true, true},
		{[]string{htxroles.Representative, port.RoleSOPAdmin}, true, false},
		{[]string{htxroles.Member}, false, false},
		{[]string{authz.RoleParamApprover}, false, false},
		{[]string{partyport.RoleKNOfficer}, false, false},
		{[]string{port.RoleFarmer}, false, false},
	}
	for _, c := range cases {
		p := authz.Principal{ActorRef: ids.New(), TenantID: ids.New(), OrgRef: ids.New(), Roles: c.roles}
		for _, act := range []htxroles.Action{htxroles.Create, htxroles.Update, htxroles.Delete} {
			a, err := sopAuthorAccess(nativeScopeContext(p), act)
			if !c.ok {
				if !errors.Is(err, problem.Forbidden) {
					t.Errorf("%v/%c: cần forbidden, có %v", c.roles, act, err)
				}
				continue
			}
			if err != nil || a.own != c.own {
				t.Errorf("%v/%c: own = %v err = %v, cần own = %v", c.roles, act, a.own, err, c.own)
				continue
			}
			mine := store.Template{CreatedBy: p.ActorRef, Scope: domain.ScopeSystem}
			other := store.Template{CreatedBy: ids.New(), Scope: domain.ScopeSystem}
			if a.owns(mine) != nil {
				t.Errorf("%v: phải sửa được SOP của mình", c.roles)
			}
			if err := a.owns(other); c.own != errors.Is(err, ErrSOPNotOwner) {
				t.Errorf("%v: SOP người khác → %v (own = %v)", c.roles, err, c.own)
			}
		}
	}
	// Chế độ soạn: Đại diện HTX thấy SOP của mình, SOP đã phát hành nhìn thấy được; không thấy nháp người khác hay SOP
	// riêng của HTX khác.
	org := ids.New()
	a := sopAuthor{p: authz.Principal{ActorRef: ids.New(), OrgRef: org}, own: true}
	one := 1
	for name, c := range map[string]struct {
		t    store.Template
		want bool
	}{
		"nháp của mình":                    {store.Template{CreatedBy: a.p.ActorRef}, true},
		"nháp người khác":                  {store.Template{CreatedBy: ids.New(), Scope: domain.ScopeSystem}, false},
		"hệ thống đã phát hành":            {store.Template{CreatedBy: ids.New(), Scope: domain.ScopeSystem, PublishedVersion: &one}, true},
		"riêng HTX mình":                   {store.Template{CreatedBy: ids.New(), Scope: domain.ScopeHTX, CooperativeRef: org, PublishedVersion: &one}, true},
		"riêng HTX khác":                   {store.Template{CreatedBy: ids.New(), Scope: domain.ScopeHTX, CooperativeRef: ids.New(), PublishedVersion: &one}, false},
		"nháp người khác, chưa có phạm vi": {store.Template{CreatedBy: ids.New()}, false},
	} {
		if got := a.sees(c.t); got != c.want {
			t.Errorf("%s: sees = %v, cần %v", name, got, c.want)
		}
	}
	if !(sopAuthor{}).sees(store.Template{CreatedBy: ids.New()}) {
		t.Error("vai soạn SOP của Admin thấy mọi mẫu")
	}
}
