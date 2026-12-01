package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/objstore"
)

var vn = time.FixedZone("lich", 7*3600)

func TestScheduleDue(t *testing.T) {
	cfg := scheduleConfig{at: 90, loc: vn} // 01:30 giờ VN
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, vn)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		name          string
		now           string
		last, nextTry time.Time
		want          bool
	}{
		{"trước giờ chạy", "2026-12-02 01:29", time.Time{}, time.Time{}, false},
		{"tới giờ, chưa từng chạy", "2026-12-02 01:30", time.Time{}, time.Time{}, true},
		{"khởi động muộn chạy bù", "2026-12-02 14:00", at("2026-12-01 01:31"), time.Time{}, true},
		{"hôm nay đã thành công", "2026-12-02 03:00", at("2026-12-02 01:31"), time.Time{}, false},
		{"thành công trước giờ chạy hôm nay (chạy tay) vẫn tính", "2026-12-02 03:00", at("2026-12-02 00:10"), time.Time{}, false},
		{"đang chờ thử lại", "2026-12-02 01:45", at("2026-12-01 01:31"), at("2026-12-02 02:00"), false},
		{"hết thời gian chờ thử lại", "2026-12-02 02:00", at("2026-12-01 01:31"), at("2026-12-02 02:00"), true},
		// 18:40 UTC ngày 1 = 01:40 giờ VN ngày 2: so ngày theo giờ VN, không theo UTC.
		{"ranh giới ngày theo giờ VN", "2026-12-02 01:40", time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC), time.Time{}, true},
		{"năm mới", "2027-01-01 01:30", at("2026-12-31 01:31"), time.Time{}, true},
	} {
		if got := due(at(c.now), cfg, c.last, c.nextTry); got != c.want {
			t.Errorf("%s: due = %v, muốn %v", c.name, got, c.want)
		}
	}
}

func TestParseSchedule(t *testing.T) {
	dir := t.TempDir()
	metrics := filepath.Join(dir, "objsync.prom")
	parse := func(args ...string) (scheduleConfig, error) {
		fs := flag.NewFlagSet("schedule", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		return parseSchedule(fs, args)
	}
	cfg, err := parse("-at", "01:30", "-metrics-file", metrics, "-label", "pf")
	if err != nil || cfg.at != 90 || cfg.retry != 30*time.Minute || cfg.backup.Label != "pf" {
		t.Fatalf("hợp lệ: %+v %v", cfg, err)
	}
	if _, off := time.Unix(0, 0).In(cfg.loc).Zone(); off != 7*3600 {
		t.Fatalf("múi giờ mặc định: %d", off)
	}
	for _, at := range []string{"", "1:30", "24:00", "01:60", "0130", "01:30x", "aa:bb"} {
		_ = os.Remove(filepath.Join(dir, "objsync-scheduler.prom"))
		if _, err := parse("-at", at, "-metrics-file", metrics); !errors.Is(err, errConfig) {
			t.Fatalf("-at %q: %v", at, err)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "objsync-scheduler.prom"))
		if !strings.Contains(string(b), "agrigreen_objsync_scheduler_config_valid 0") || strings.Contains(string(b), "heartbeat") {
			t.Fatalf("-at %q: chỉ số cấu hình sai: %s", at, b)
		}
	}
	if _, err := parse("-at", "01:30"); !errors.Is(err, errConfig) {
		t.Fatalf("thiếu -metrics-file: %v", err)
	}
	if _, err := parse("-at", "01:30", "-metrics-file", metrics, "-retry", "0s"); !errors.Is(err, errConfig) {
		t.Fatalf("-retry 0: %v", err)
	}
}

// Đồng hồ giả: mỗi lần "ngủ" tiến một nhịp; dừng sau limit nhịp.
type fakeClock struct {
	t     time.Time
	ticks int
	limit int
}

func (c *fakeClock) now() time.Time { return c.t }

func (c *fakeClock) sleep(_ context.Context, d time.Duration) bool {
	c.ticks++
	c.t = c.t.Add(d)
	return c.ticks < c.limit
}

// AH-40: bộ lập lịch chạy đúng một lần mỗi ngày lúc 01:30 giờ VN, ghi nhịp sống mỗi phút; lỗi thì thử lại sau -retry
// và giữ mốc thành công cũ; khởi động lại sau giờ chạy mà hôm nay đã có bản thành công thì không chạy lại.
func TestRunSchedule(t *testing.T) {
	newLocal := func() *objstore.Local {
		s, err := objstore.NewLocal(t.TempDir(), objstore.LocalOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	primary, bak := newLocal(), newLocal()
	put(t, primary, "evidence/a.bin", "A")
	broken := true
	opens := 0
	open := func(p string) (objstore.Store, error) {
		if p == backupEnv {
			opens++
			if broken {
				return nil, errors.New("kho sao lưu không phản hồi")
			}
			return bak, nil
		}
		return primary, nil
	}
	dir := t.TempDir()
	cfg := scheduleConfig{at: 90, loc: vn, retry: 30 * time.Minute, metrics: filepath.Join(dir, "objsync.prom")}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}

	// Ngày 1: 01:00 → 03:00 giờ VN. Lần 01:30 lỗi, 02:00 thử lại cũng lỗi, sửa kho rồi 02:30 thành công, sau đó không chạy nữa.
	clk := &fakeClock{t: time.Date(2026, 12, 2, 1, 0, 0, 0, vn), limit: 120}
	sleep := func(ctx context.Context, d time.Duration) bool {
		if clk.t.Equal(time.Date(2026, 12, 2, 2, 15, 0, 0, vn)) {
			broken = false
		}
		return clk.sleep(ctx, d)
	}
	if err := runSchedule(context.Background(), open, &bytes.Buffer{}, clk.now, sleep, cfg); err != nil {
		t.Fatal(err)
	}
	if opens != 3 {
		t.Fatalf("số lần chạy ngày 1: %d, muốn 3 (01:30 lỗi, 02:00 lỗi, 02:30 xong)", opens)
	}
	success := time.Date(2026, 12, 2, 2, 30, 0, 0, vn).Unix()
	if m := read("objsync.prom"); !strings.Contains(m, "agrigreen_objsync_last_run_success 1") || lastSuccess(cfg.metrics) != success {
		t.Fatalf("chỉ số sau ngày 1: %s", m)
	}
	if h := read("objsync-scheduler.prom"); !strings.Contains(h, "agrigreen_objsync_scheduler_config_valid 1") ||
		!strings.Contains(h, "agrigreen_objsync_scheduler_heartbeat_timestamp_seconds "+
			strconv.FormatInt(time.Date(2026, 12, 2, 2, 59, 0, 0, vn).Unix(), 10)) {
		t.Fatalf("nhịp sống: %s", h)
	}

	// Khởi động lại cùng ngày (14:00): đã có bản thành công hôm nay → không chạy. Sang ngày 2 lúc 01:30 thì chạy.
	opens = 0
	clk = &fakeClock{t: time.Date(2026, 12, 2, 14, 0, 0, 0, vn), limit: 12*60 + 31}
	if err := runSchedule(context.Background(), open, &bytes.Buffer{}, clk.now, clk.sleep, cfg); err != nil {
		t.Fatal(err)
	}
	if opens != 1 || lastSuccess(cfg.metrics) != time.Date(2026, 12, 3, 1, 30, 0, 0, vn).Unix() {
		t.Fatalf("sau khởi động lại: %d lần, mốc %d", opens, lastSuccess(cfg.metrics))
	}

	// Hủy ctx (SIGTERM) → thoát êm.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runSchedule(ctx, open, &bytes.Buffer{}, clk.now, sleepCtx, cfg); err != nil {
		t.Fatal(err)
	}
}
