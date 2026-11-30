package store

// AH-9 (NĐ 13/2023, AC3): sổ ghi mỗi lần xem tọa độ GPS ghi nhận của một vụ theo hộ (pf_coop.location_access).

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const locationAccessRule = "htx.nd13.location_access.v1"

// LocationAccess là một lần xem tọa độ.
type LocationAccess struct {
	ID, TenantID, SeasonRef, CooperativeRef, HouseholdRef, ActorRef uuid.UUID
	Purpose                                                         string
	PointCount                                                      int
	EventTime, RecordedAt                                           time.Time
	Seq                                                             int64
}

// InsertLocationAccess ghi thêm một lần xem; seq, recorded_at lấy từ sổ. idem_key là mã dòng (mỗi lần đọc là một dòng).
func InsertLocationAccess(ctx context.Context, tx pgx.Tx, e *LocationAccess) error {
	return tx.QueryRow(ctx, `INSERT INTO pf_coop.location_access
 (id, tenant_id, stream_key, season_ref, cooperative_ref, household_ref, purpose, point_count, event_time, actor_ref, idem_key, rule_version)
 VALUES ($1, $2, 'location_access:' || $3::uuid::text, $3::uuid, $4, $5, $6, $7, $8, $9, $1::uuid::text, $10)
 RETURNING seq, recorded_at`,
		e.ID, e.TenantID, e.SeasonRef, e.CooperativeRef, e.HouseholdRef, e.Purpose, e.PointCount, e.EventTime, e.ActorRef, locationAccessRule).
		Scan(&e.Seq, &e.RecordedAt)
}
