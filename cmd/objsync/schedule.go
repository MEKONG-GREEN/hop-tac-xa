package main

// AH-40 AC1: lịch sao lưu kho đối tượng hằng ngày (mặc định 01:30 giờ VN, sau neo 00:30) chạy thành service trong
// docker-compose.backup.yml thay cho cron của máy chủ — cron ngừng thì không ai biết, còn bộ lập lịch này ghi nhịp
// sống để cảnh báo BoLapLichKhoDoiTuongNgung bắt được. Cùng ngữ nghĩa với bộ lập lịch pgBackRest
// (deploy/compose/backup/agrigreen-backup-scheduler.sh): khởi động sau giờ chạy mà hôm nay chưa có bản thành công thì
// chạy bù ngay; lỗi thì thử lại sau -retry; mốc thành công cuối lấy từ tệp chỉ số nên qua được khởi động lại.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/objsync"
)

// errConfig: cấu hình lịch sai (mã thoát 78, EX_CONFIG) — không sao lưu theo lịch, chỉ số config_valid 0 → cảnh báo.
var errConfig = errors.New("objsync schedule: cấu hình lịch không hợp lệ")

// schedulerTick là chu kỳ ghi nhịp sống và xét tới giờ chạy.
const schedulerTick = time.Minute

type scheduleConfig struct {
	at      int            // phút trong ngày theo giờ địa phương
	loc     *time.Location // múi giờ cố định (Việt Nam không có giờ mùa hè; image distroless không có tzdata)
	retry   time.Duration
	metrics string // tệp chỉ số của lần sao lưu (objsync.prom); nhịp sống ghi vào objsync-scheduler.prom cùng thư mục
	backup  objsync.Options
}

func (c scheduleConfig) heartbeatPath() string {
	return filepath.Join(filepath.Dir(c.metrics), "objsync-scheduler.prom")
}

// parseSchedule đọc cờ của schedule. -at sai dạng hoặc thiếu -metrics-file → errConfig; nếu đã biết thư mục chỉ số
// thì ghi config_valid 0 trước để cảnh báo thấy được.
func parseSchedule(fs *flag.FlagSet, args []string) (scheduleConfig, error) {
	at := fs.String("at", "", "giờ chạy hằng ngày HH:MM theo -utc-offset, vd 01:30")
	offset := fs.Duration("utc-offset", 7*time.Hour, "lệch so với UTC của giờ lịch (mặc định giờ Việt Nam)")
	retry := fs.Duration("retry", 30*time.Minute, "chờ trước khi thử lại sau lần lỗi")
	metrics := fs.String("metrics-file", "", "tệp chỉ số Prometheus (textfile) của lần sao lưu, vd /metrics/objsync.prom")
	label := fs.String("label", "", "nhãn ghi vào manifest (vd tên cụm), không chứa bí mật")
	srcPrefix := fs.String("src-prefix", "", "chỉ sao lưu khóa có tiền tố này")
	dstPrefix := fs.String("dst-prefix", "", "tiền tố trong kho sao lưu khi dùng chung bucket, vd backups/")
	spool := fs.String("spool", "", "thư mục tệp tạm")
	if err := fs.Parse(args); err != nil {
		return scheduleConfig{}, err
	}
	cfg := scheduleConfig{loc: time.FixedZone("lich", int(offset.Seconds())), retry: *retry, metrics: *metrics,
		backup: objsync.Options{SrcPrefix: *srcPrefix, DstPrefix: *dstPrefix, Label: *label, SpoolDir: *spool}}
	if cfg.metrics == "" {
		return cfg, fmt.Errorf("%w: thiếu -metrics-file", errConfig)
	}
	var h, m int
	n, err := fmt.Sscanf(*at, "%d:%d", &h, &m)
	valid := err == nil && n == 2 && len(*at) == 5 && h >= 0 && h <= 23 && m >= 0 && m <= 59 &&
		*offset > -24*time.Hour && *offset < 24*time.Hour && *retry > 0
	if !valid {
		_ = writeTextfile(cfg.heartbeatPath(), schedulerMetrics(false, time.Time{}))
		return cfg, fmt.Errorf("%w: -at %q (cần HH:MM), -utc-offset %s, -retry %s", errConfig, *at, *offset, *retry)
	}
	cfg.at = h*60 + m
	return cfg, nil
}

// due: tới giờ chạy hôm nay (theo cfg.loc), hôm nay chưa có bản thành công và đã qua thời gian chờ thử lại.
func due(now time.Time, cfg scheduleConfig, lastSuccess, nextTry time.Time) bool {
	l := now.In(cfg.loc)
	if l.Hour()*60+l.Minute() < cfg.at || now.Before(nextTry) {
		return false
	}
	if lastSuccess.IsZero() {
		return true
	}
	s := lastSuccess.In(cfg.loc)
	return s.Year() != l.Year() || s.YearDay() != l.YearDay()
}

func schedulerMetrics(valid bool, heartbeat time.Time) string {
	v := 0
	if valid {
		v = 1
	}
	body := fmt.Sprintf("# HELP agrigreen_objsync_scheduler_config_valid Cấu hình lịch objsync hợp lệ.\n"+
		"# TYPE agrigreen_objsync_scheduler_config_valid gauge\nagrigreen_objsync_scheduler_config_valid %d\n", v)
	if valid {
		body += fmt.Sprintf("# HELP agrigreen_objsync_scheduler_heartbeat_timestamp_seconds Nhịp sống của bộ lập lịch objsync.\n"+
			"# TYPE agrigreen_objsync_scheduler_heartbeat_timestamp_seconds gauge\n"+
			"agrigreen_objsync_scheduler_heartbeat_timestamp_seconds %d\n", heartbeat.Unix())
	}
	return body
}

// sleepCtx chờ d hoặc tới khi ctx bị hủy; false khi bị hủy.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// runSchedule chạy tới khi ctx bị hủy (SIGTERM khi dừng container). Lỗi một lần sao lưu không dừng bộ lập lịch: kết quả
// ghi vào tệp chỉ số (cảnh báo SaoLuuKhoDoiTuongThatBai) và thử lại sau cfg.retry.
func runSchedule(ctx context.Context, open opener, stdout io.Writer, now func() time.Time,
	sleep func(context.Context, time.Duration) bool, cfg scheduleConfig) error {
	fmt.Fprintf(os.Stderr, "objsync schedule: sao lưu kho đối tượng hằng ngày %02d:%02d (UTC%s); chỉ số ở %s\n",
		cfg.at/60, cfg.at%60, now().In(cfg.loc).Format("-07:00"), filepath.Dir(cfg.metrics))
	var nextTry time.Time
	for {
		t := now()
		if err := writeTextfile(cfg.heartbeatPath(), schedulerMetrics(true, t)); err != nil {
			fmt.Fprintln(os.Stderr, "objsync schedule: không ghi được nhịp sống:", err)
		}
		var last time.Time
		if v := lastSuccess(cfg.metrics); v > 0 {
			last = time.Unix(v, 0)
		}
		if due(t, cfg, last, nextTry) {
			o := cfg.backup
			o.Now = t.UTC()
			err := backup(ctx, open, stdout, o)
			if werr := writeMetrics(cfg.metrics, err == nil, t); werr != nil && err == nil {
				err = werr
			}
			if err != nil {
				nextTry = t.Add(cfg.retry)
				fmt.Fprintf(os.Stderr, "objsync schedule: sao lưu LỖI, thử lại sau %s: %v\n", cfg.retry, err)
			} else {
				nextTry = time.Time{}
				fmt.Fprintln(os.Stderr, "objsync schedule: sao lưu kho đối tượng xong")
			}
		}
		if !sleep(ctx, schedulerTick) {
			return nil
		}
	}
}
