package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// HouseholdSOPTemplates returns active, published templates in the caller's
// tenant. Scope and crop/variety are checked again after locking the selection.
func HouseholdSOPTemplates(ctx context.Context, tx pgx.Tx, coop uuid.UUID, crop, variety string) ([]Template, error) {
	rows, err := tx.Query(ctx, "SELECT "+templateCols+` FROM pf_coop.sop_template
	 WHERE deleted_at IS NULL AND status='published' AND published_version IS NOT NULL
	 AND crop=$1 AND (variety_code IS NULL OR variety_code='' OR variety_code=$2)
	 AND (scope='system' OR (scope='htx' AND cooperative_ref=$3)) ORDER BY ref`, crop, variety, coop)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Template
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// HouseholdSeasons deliberately excludes the legacy plot DTO and its required
// plot/forecast fields. The API checks the requested cooperative before here.
func HouseholdSeasons(ctx context.Context, tx pgx.Tx, coop, hh, after uuid.UUID, status string, limit int) ([]Season, error) {
	rows, err := tx.Query(ctx, "SELECT "+seasonCols+` FROM pf_coop.season_current s
	 WHERE s.entry_kind='household' AND s.cooperative_ref=$1 AND s.household_ref=$2
	 AND s.season_ref>$3 AND ($4::text='' OR s.status=$4) ORDER BY s.season_ref LIMIT $5`, coop, hh, after, status, limit)
	if err != nil {
		return nil, err
	}
	return collectSeasons(rows)
}

// HouseholdSeasonsByTemplate liệt kê vụ nông hộ đang canh tác hoặc đã thu hoạch của HTX dùng cùng SOP gốc (AH-176).
func HouseholdSeasonsByTemplate(ctx context.Context, tx pgx.Tx, coop, template uuid.UUID, limit int) ([]Season, error) {
	rows, err := tx.Query(ctx, "SELECT "+seasonCols+` FROM pf_coop.season_current s
	 WHERE s.entry_kind='household' AND s.cooperative_ref=$1 AND s.sop_template_ref=$2 AND s.status IN ('open','completed')
	 ORDER BY s.household_ref, s.season_ref LIMIT $3`, coop, template, limit)
	if err != nil {
		return nil, err
	}
	return collectSeasons(rows)
}

// CoopHouseholdSeasons liệt kê vụ nông hộ của HTX theo season_ref (cursor), lọc trạng thái và người mở vụ (AH-140).
func CoopHouseholdSeasons(ctx context.Context, tx pgx.Tx, coop uuid.UUID, status string, openedBy, after uuid.UUID, limit int) ([]Season, error) {
	rows, err := tx.Query(ctx, "SELECT "+seasonCols+` FROM pf_coop.season_current s
	 WHERE s.entry_kind='household' AND s.cooperative_ref=$1 AND ($2::text='' OR s.status=$2)
	 AND ($3::uuid IS NULL OR s.opened_by=$3::uuid) AND s.season_ref>$4 ORDER BY s.season_ref LIMIT $5`,
		coop, status, nilIfZero(openedBy), after, limit)
	if err != nil {
		return nil, err
	}
	return collectSeasons(rows)
}

// OpenSeasonsOfHouseholds liệt kê vụ đang canh tác của HTX thuộc các nông hộ cho trước (AH-125), theo hộ rồi ngày mốc.
func OpenSeasonsOfHouseholds(ctx context.Context, tx pgx.Tx, coop uuid.UUID, households []uuid.UUID) ([]Season, error) {
	if len(households) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, "SELECT "+seasonCols+` FROM pf_coop.season_current s
	 WHERE s.entry_kind='household' AND s.cooperative_ref=$1 AND s.household_ref=ANY($2::uuid[]) AND s.status='open'
	 ORDER BY s.household_ref, s.sowing_date NULLS LAST, s.season_ref`, coop, uuidStrings(households))
	if err != nil {
		return nil, err
	}
	return collectSeasons(rows)
}
