package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/httpx"
)

// householdSeasonLocations: AH-9 — tọa độ GPS ghi nhận của vụ theo hộ; mỗi lần đọc được ghi nhật ký truy cập.
func (h Handler) householdSeasonLocations(c *gin.Context) {
	coop, hh, season, ok := taskPath(c)
	if !ok {
		return
	}
	points, err := h.Svc.SeasonLocations(c.Request.Context(), coop, hh, season)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items := make([]gin.H, 0, len(points))
	for _, p := range points {
		item := gin.H{"kind": p.Kind, "ref_id": p.RefID, "event_time": ts(p.EventTime), "gps": gpsOut(p.GPS), "action": nil, "step_seq": p.StepSeq}
		if p.Action != "" {
			item["action"] = p.Action
		}
		items = append(items, item)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items})
}
