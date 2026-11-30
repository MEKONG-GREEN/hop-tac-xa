package app

// AH-9 (LEGAL-01, NĐ 13/2023): tọa độ GPS ghi nhận của vụ theo hộ chỉ trả qua một API riêng có ghi nhật ký truy cập
// (AC3). Các phản hồi vụ và bản ghi việc khác không còn kinh độ/vĩ độ (thu gọn dữ liệu, giữ cờ thiếu GPS và nguồn).
// Ghi sổ trong cùng giao dịch với lần đọc: ghi sổ lỗi thì không trả tọa độ (đóng khi lỗi).

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/hop-tac-xa/contracts/htxroles"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/domain"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/store"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/ids"
)

// LocationPoint là một điểm GPS ghi nhận của vụ: sự kiện vụ, bản ghi việc hoặc khai báo sản lượng.
type LocationPoint struct {
	Kind      string // season_event | task_record | harvest
	RefID     uuid.UUID
	Action    string // hành động sự kiện vụ
	StepSeq   *int   // việc của bản ghi
	EventTime time.Time
	GPS       domain.GPS
}

// SeasonLocations trả các điểm GPS ghi nhận của vụ (KHMV-FN-03-XEM R) và ghi một dòng nhật ký truy cập.
func (s *Service) SeasonLocations(ctx context.Context, coop, hh, season uuid.UUID) ([]LocationPoint, error) {
	if _, err := s.matrixAccess(ctx, fnSeasonView, htxroles.Read); err != nil {
		return nil, err
	}
	a, err := s.householdAccess(ctx, coop, false)
	if err != nil {
		return nil, err
	}
	out := []LocationPoint{}
	err = s.inTx(ctx, a.p.TenantID, func(tx pgx.Tx) error {
		cur, err := householdTaskSeason(ctx, tx, a.p.TenantID, coop, hh, season, false)
		if err != nil {
			return err
		}
		events, err := store.SeasonEvents(ctx, tx, cur.SeasonRef)
		if err != nil {
			return err
		}
		for _, e := range events {
			if e.GPS.HasPoint() {
				out = append(out, LocationPoint{Kind: "season_event", RefID: e.ID, Action: e.Action, EventTime: e.EventTime, GPS: e.GPS})
			}
		}
		logs, err := store.HouseholdTasks(ctx, tx, cur.SeasonRef)
		if err != nil {
			return err
		}
		for _, l := range logs {
			if l.GPS.HasPoint() {
				p := LocationPoint{Kind: "task_record", RefID: l.ID, EventTime: l.EventTime, GPS: l.GPS}
				if l.TaskCompletion != nil {
					seq := l.TaskCompletion.StepSeq
					p.StepSeq = &seq
				}
				out = append(out, p)
			}
		}
		if cur.HarvestID != uuid.Nil {
			h, err := store.HarvestByID(ctx, tx, cur.HarvestID)
			if err != nil {
				return err
			}
			if h != nil && h.SeasonRef == cur.SeasonRef && h.GPS.HasPoint() {
				out = append(out, LocationPoint{Kind: "harvest", RefID: h.ID, EventTime: h.EventTime, GPS: h.GPS})
			}
		}
		return store.InsertLocationAccess(ctx, tx, &store.LocationAccess{ID: ids.New(), TenantID: a.p.TenantID, SeasonRef: cur.SeasonRef,
			CooperativeRef: cur.CooperativeRef, HouseholdRef: cur.HouseholdRef, ActorRef: a.p.ActorRef, Purpose: "season_locations",
			PointCount: len(out), EventTime: s.now()})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
