package app

// AH-125 (FN-04.4, FN-04-EX-03, FN-04-BR-05, UX-04): Kế hoạch mùa vụ nhóm theo nông hộ. Một trang gồm các nông hộ đang
// tham gia HTX (cursor theo household_ref), mỗi hộ kèm diện tích đất, diện tích đang canh tác và các vụ đang canh tác
// với tiến độ, sản lượng, rơm, ngày thu hoạch dự kiến. Chỉ đọc (KHMV-FN-04 R): Đại diện HTX xem, không có thao tác ghi.
// Phạm vi theo HTX (KH-02): Thành viên và Đại diện HTX chỉ HTX mình; HTX khác → 404. Nhãn hộ đã che đọc qua kho định
// danh NGOÀI giao dịch; lỗi kho chỉ đánh dấu nhãn không có, không làm hỏng trang.

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/MEKONG-GREEN/hop-tac-xa/contracts/htxroles"
	memberdomain "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/member/domain"
	memberstore "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/member/store"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/domain"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/store"
)

// HouseholdLabeler đọc nhãn đã che của nông hộ (kho định danh, mục đích field_support).
type HouseholdLabeler interface {
	Label(ctx context.Context, purpose port.IdentityPurpose, ref uuid.UUID) (port.IdentityLabel, error)
}

// SeasonPlanDefaultLimit, SeasonPlanMaxLimit: số hộ mỗi trang (tải dần theo hộ, NFR-14).
const (
	SeasonPlanDefaultLimit = 20
	SeasonPlanMaxLimit     = 50
)

// SeasonPlanSeason là một vụ đang canh tác trong khối hộ.
type SeasonPlanSeason struct {
	SeasonResult
	Progress *domain.Checklist
}

// SeasonPlanHousehold là một khối hộ.
type SeasonPlanHousehold struct {
	Household        memberdomain.Household
	Label            string // nhãn đã che (dữ liệu cá nhân — không ghi log)
	LabelUnavailable bool
	ActiveAreaHa     decimal.Decimal
	Seasons          []SeasonPlanSeason
}

// SeasonPlanPage là một trang khối hộ.
type SeasonPlanPage struct {
	Items []SeasonPlanHousehold
	Next  *uuid.UUID
}

// SeasonPlans đọc một trang Kế hoạch mùa vụ theo nông hộ của HTX.
func (s *Service) SeasonPlans(ctx context.Context, coop, after uuid.UUID, limit int, withSeasons bool) (SeasonPlanPage, error) {
	if _, err := s.matrixAccess(ctx, fnPlan, htxroles.Read); err != nil {
		return SeasonPlanPage{}, err
	}
	a, err := s.householdAccess(ctx, coop, false)
	if err != nil {
		return SeasonPlanPage{}, err
	}
	if limit <= 0 || limit > SeasonPlanMaxLimit {
		limit = SeasonPlanDefaultLimit
	}
	page := SeasonPlanPage{Items: []SeasonPlanHousehold{}}
	var flat []SeasonResult
	progress := map[uuid.UUID]*domain.Checklist{}
	err = s.inTx(ctx, a.p.TenantID, func(tx pgx.Tx) error {
		hhs, err := memberstore.ListPlanHouseholds(ctx, tx, coop, after, limit+1, withSeasons)
		if err != nil {
			return err
		}
		if len(hhs) > limit {
			hhs = hhs[:limit]
			ref := hhs[len(hhs)-1].Ref
			page.Next = &ref
		}
		refs := make([]uuid.UUID, len(hhs))
		for i, h := range hhs {
			refs[i] = h.Ref
		}
		areas, err := memberstore.ActiveAreas(ctx, tx, coop, refs)
		if err != nil {
			return err
		}
		seasons, err := store.OpenSeasonsOfHouseholds(ctx, tx, coop, refs)
		if err != nil {
			return err
		}
		for _, cur := range seasons {
			flat = append(flat, SeasonResult{Season: cur})
			if list, err := s.householdChecklistTx(ctx, tx, cur, false); err == nil {
				p := list.Progress
				progress[cur.SeasonRef] = &p
			} else {
				s.logWarn("không tính được tiến độ vụ", "season_ref", cur.SeasonRef, "error", err)
			}
		}
		for _, h := range hhs {
			page.Items = append(page.Items, SeasonPlanHousehold{Household: h, ActiveAreaHa: areas[h.Ref], Seasons: []SeasonPlanSeason{}})
		}
		return nil
	})
	if err != nil {
		return SeasonPlanPage{}, err
	}
	if err := s.attachEstimates(ctx, a.p.TenantID, flat); err != nil {
		return SeasonPlanPage{}, err
	}
	at := make(map[uuid.UUID]int, len(page.Items))
	for i, it := range page.Items {
		at[it.Household.Ref] = i
	}
	for _, r := range flat {
		if i, ok := at[r.Season.HouseholdRef]; ok {
			page.Items[i].Seasons = append(page.Items[i].Seasons, SeasonPlanSeason{SeasonResult: r, Progress: progress[r.Season.SeasonRef]})
		}
	}
	for i := range page.Items {
		it := &page.Items[i]
		if s.Labels == nil {
			it.LabelUnavailable = true
			continue
		}
		l, err := s.Labels.Label(ctx, port.IdentityFieldSupport, it.Household.Ref)
		if err != nil {
			it.LabelUnavailable = true
			continue
		}
		it.Label = l.Label
	}
	return page, nil
}
