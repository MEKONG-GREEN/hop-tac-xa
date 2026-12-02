package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/app"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/platform/cooperative/season/domain"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/httpx"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/problem"
)

// seasonPlans: AH-125 — Kế hoạch mùa vụ nhóm theo nông hộ (chỉ đọc), tải dần theo hộ.
func (h Handler) seasonPlans(c *gin.Context) {
	coop, ok := calendarRef(c, "ref")
	if !ok {
		return
	}
	after, _, ok := cursor(c)
	if !ok {
		return
	}
	// limit kiểm chặt theo hợp đồng (1..50): sai dạng hoặc ngoài khoảng → 422, không âm thầm đổi về mặc định.
	limit := 0
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > app.SeasonPlanMaxLimit {
			httpx.Fail(c, problem.Validation.WithField("limit", "số nguyên từ 1 đến "+strconv.Itoa(app.SeasonPlanMaxLimit)))
			return
		}
		limit = n
	}
	withSeasons := false
	if v := c.Query("with_seasons"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			httpx.Fail(c, problem.Validation.WithField("with_seasons", "true hoặc false"))
			return
		}
		withSeasons = b
	}
	page, err := h.Svc.SeasonPlans(c.Request.Context(), coop, after, limit, withSeasons)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store") // nhãn hộ đã che vẫn là dữ liệu cá nhân
	items := make([]gin.H, 0, len(page.Items))
	for _, it := range page.Items {
		hh := it.Household
		var land *string
		if hh.CultivatedAreaHa != nil {
			v := hh.CultivatedAreaHa.String()
			land = &v
		}
		seasons := make([]gin.H, 0, len(it.Seasons))
		for _, sp := range it.Seasons {
			s := sp.Season
			var expectedDate *string
			if !s.ExpectedHarvestDate.IsZero() {
				v := domain.FormatDay(s.ExpectedHarvestDate)
				expectedDate = &v
			}
			row := gin.H{"season_ref": s.SeasonRef, "crop_code": s.CropCode, "variety_code": s.VarietyCode, "season_code": s.SeasonCode,
				"season_year": s.SeasonYear, "area_ha": s.AreaHa.String(), "status": s.Status, "current_event_id": s.CurrentEventID,
				"anchor_date": domain.FormatDay(s.SowingDate), "expected_harvest_date": expectedDate, "progress": nil,
				"expected_t": nil, "expected_straw_t": nil, "expected_source": nil}
			if p := sp.Progress; p != nil {
				row["progress"] = gin.H{"percent": p.Percent, "done": p.Done, "total": p.Total, "skipped": p.Skipped, "due": p.Due, "overdue": p.Overdue}
			}
			if e := sp.Estimate; e != nil {
				rice := e.Rice()
				row["expected_t"] = tonnesPtr(&rice)
				row["expected_straw_t"] = tonnesPtr(e.Straw())
				row["expected_source"] = "computed"
				if e.EnteredRice != nil {
					row["expected_source"] = "entered"
				}
			}
			seasons = append(seasons, row)
		}
		item := gin.H{"household_ref": hh.Ref, "household_code": hh.Code, "label": nil, "label_unavailable": it.LabelUnavailable,
			"land_area_ha": land, "active_area_ha": it.ActiveAreaHa.String(), "season_count": len(seasons), "seasons": seasons}
		if it.Label != "" {
			item["label"] = it.Label
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": next(page.Next)})
}
