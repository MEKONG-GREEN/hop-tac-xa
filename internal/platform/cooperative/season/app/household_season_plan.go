package app

// AH-125 (FN-04.4, FN-04-EX-03, FN-04-BR-05, UX-04): Kế hoạch mùa vụ nhóm theo nông hộ. Một trang gồm các nông hộ đang
// tham gia HTX (cursor theo household_ref), mỗi hộ kèm diện tích đất, diện tích đang canh tác và các vụ đang canh tác
// với tiến độ, sản lượng, rơm, ngày thu hoạch dự kiến. Chỉ đọc (KHMV-FN-04 R): Đại diện HTX xem, không có thao tác ghi.
// Phạm vi theo HTX (KH-02): Thành viên và Đại diện HTX chỉ HTX mình; HTX khác → 404. Nhãn hộ đã che đọc qua kho định
// danh NGOÀI giao dịch; lỗi kho chỉ đánh dấu nhãn không có, không làm hỏng trang.

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/MEKONG-GREEN/hop-tac-xa/contracts/htxroles"
	memberdomain "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/member/domain"
	memberstore "github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/member/store"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/port"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/domain"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/store"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/problem"
)

// HouseholdLabeler đọc nhãn đã che của nông hộ (kho định danh, mục đích field_support).
type HouseholdLabeler interface {
	Label(ctx context.Context, purpose port.IdentityPurpose, ref uuid.UUID) (port.IdentityLabel, error)
}

// SeasonPlanDefaultLimit, SeasonPlanMaxLimit: số hộ mỗi trang (tải dần theo hộ, NFR-14). seasonPlanLabelWorkers: số lời
// gọi kho định danh chạy song song cho một trang.
const (
	SeasonPlanDefaultLimit = 20
	SeasonPlanMaxLimit     = 50
	seasonPlanLabelWorkers = 8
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

// SeasonPlans đọc một trang Kế hoạch mùa vụ theo nông hộ của HTX. limit ngoài 1..SeasonPlanMaxLimit là lỗi kiểm tra;
// 0 dùng mặc định.
func (s *Service) SeasonPlans(ctx context.Context, coop, after uuid.UUID, limit int, withSeasons bool) (SeasonPlanPage, error) {
	if _, err := s.matrixAccess(ctx, fnPlan, htxroles.Read); err != nil {
		return SeasonPlanPage{}, err
	}
	a, err := s.householdAccess(ctx, coop, false)
	if err != nil {
		return SeasonPlanPage{}, err
	}
	if limit == 0 {
		limit = SeasonPlanDefaultLimit
	}
	if limit < 1 || limit > SeasonPlanMaxLimit {
		return SeasonPlanPage{}, problem.Validation.WithField("limit", fmt.Sprintf("từ 1 đến %d", SeasonPlanMaxLimit))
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
		seasons, err := store.OpenSeasonsOfHouseholds(ctx, tx, coop, refs)
		if err != nil {
			return err
		}
		seasonRefs := make([]uuid.UUID, len(seasons))
		for i, cur := range seasons {
			seasonRefs[i] = cur.SeasonRef
		}
		tasks, err := store.HouseholdTasksOfSeasons(ctx, tx, seasonRefs)
		if err != nil {
			return err
		}
		for _, cur := range seasons {
			flat = append(flat, SeasonResult{Season: cur})
			// Lỗi DB làm hỏng giao dịch nên trả về; chỉ lỗi tính lịch việc (bản chụp SOP) mới bỏ qua tiến độ của vụ đó.
			actual, err := seasonHarvestDateTx(ctx, tx, cur)
			if err != nil {
				return err
			}
			if list, err := s.buildHouseholdChecklist(cur, actual, tasks[cur.SeasonRef], false); err == nil {
				p := list.Progress
				progress[cur.SeasonRef] = &p
			} else {
				s.logWarn("không tính được tiến độ vụ", "season_ref", cur.SeasonRef, "error", err)
			}
		}
		for _, h := range hhs {
			page.Items = append(page.Items, SeasonPlanHousehold{Household: h, ActiveAreaHa: decimal.Zero, Seasons: []SeasonPlanSeason{}})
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
	// Diện tích đang canh tác cộng từ chính các vụ của HTX này trong khối hộ, để tiêu đề "x vụ · a / b ha" khớp với bảng
	// vụ (sức chứa diện tích của hộ còn gồm vụ mở ở HTX cũ trước khi chuyển — AH-61).
	for _, r := range flat {
		if i, ok := at[r.Season.HouseholdRef]; ok {
			it := &page.Items[i]
			it.Seasons = append(it.Seasons, SeasonPlanSeason{SeasonResult: r, Progress: progress[r.Season.SeasonRef]})
			it.ActiveAreaHa = it.ActiveAreaHa.Add(r.Season.AreaHa)
		}
	}
	s.attachPlanLabels(ctx, page.Items)
	return page, nil
}

// attachPlanLabels gắn nhãn đã che của từng hộ, ngoài giao dịch, tối đa seasonPlanLabelWorkers lời gọi song song. Kho
// lỗi hoặc trả nhãn rỗng → LabelUnavailable.
func (s *Service) attachPlanLabels(ctx context.Context, items []SeasonPlanHousehold) {
	if s.Labels == nil {
		for i := range items {
			items[i].LabelUnavailable = true
		}
		return
	}
	sem := make(chan struct{}, seasonPlanLabelWorkers)
	var wg sync.WaitGroup
	for i := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(it *SeasonPlanHousehold) {
			defer func() { <-sem; wg.Done() }()
			l, err := s.Labels.Label(ctx, port.IdentityFieldSupport, it.Household.Ref)
			if err != nil || l.Label == "" {
				it.LabelUnavailable = true
				return
			}
			it.Label = l.Label
		}(&items[i])
	}
	wg.Wait()
}
