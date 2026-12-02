// Lệnh objsync: sao lưu gia tăng kho đối tượng sang kho sao lưu (vùng thứ hai, credential riêng — mục 22), phục hồi
// ngược lại và kiểm checksum sau phục hồi. Thư viện: internal/shared/objsync. Runbook: docs/runbooks/backup.md.
//
//	objsync backup  [-label pf] [-src-prefix ""] [-dst-prefix ""] [-spool DIR] [-metrics-file PATH]
//	objsync restore [-manifest latest|<khóa>] [-spool DIR]
//	objsync verify  [-manifest latest|<khóa>]
//	objsync schedule -at HH:MM -metrics-file PATH [-utc-offset 7h] [-retry 30m] [cờ của backup]
//
// Kho chính: AG_S3_* hoặc AG_OBJSTORE_DIR (như ứng dụng). Kho sao lưu: AG_BACKUP_S3_* hoặc AG_BACKUP_OBJSTORE_DIR.
// backup dùng danh tính ghi sao lưu (backup-writer); restore/verify dùng danh tính chỉ đọc kho sao lưu
// (restore-reader). Kết quả in JSON ra stdout, không có bí mật hay dữ liệu cá nhân (chỉ khóa, kích thước, băm).
// Mã thoát: 0 thành công, 1 lỗi, 2 kiểm phát hiện sai lệch, 78 cấu hình lịch (schedule) sai.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/objstore"
	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/objsync"
)

// Tiền tố biến môi trường của hai kho.
const (
	primaryEnv = "AG_"
	backupEnv  = "AG_BACKUP_"
)

// errMismatch: kiểm sau phục hồi phát hiện sai lệch (mã thoát 2).
var errMismatch = errors.New("objsync: kho chính lệch manifest")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, os.Args[1:], func(p string) (objstore.Store, error) { return objstore.FromEnvPrefix(ctx, p) }, os.Stdout, time.Now)
	switch {
	case errors.Is(err, errMismatch):
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	case errors.Is(err, errConfig):
		fmt.Fprintln(os.Stderr, err)
		os.Exit(78)
	case err != nil:
		fmt.Fprintln(os.Stderr, "objsync:", err)
		os.Exit(1)
	}
}

type opener func(envPrefix string) (objstore.Store, error)

type backupOut struct {
	Copied      int    `json:"copied"`
	Skipped     int    `json:"skipped"`
	Bytes       int64  `json:"bytes"`
	Count       int    `json:"count"`
	TotalBytes  int64  `json:"total_bytes"`
	ManifestKey string `json:"manifest_key"`
}

type restoreOut struct {
	ManifestKey string            `json:"manifest_key"`
	Copied      int               `json:"copied,omitempty"`
	Skipped     int               `json:"skipped,omitempty"`
	Count       int               `json:"count"`
	Problems    []objsync.Problem `json:"problems"`
	Verified    bool              `json:"verified"`
}

func run(ctx context.Context, args []string, open opener, stdout io.Writer, now func() time.Time) error {
	if len(args) == 0 {
		return errors.New("thiếu lệnh: backup | restore | verify | schedule")
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet("objsync "+cmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	switch cmd {
	case "backup":
		label := fs.String("label", "", "nhãn ghi vào manifest (vd tên cụm), không chứa bí mật")
		srcPrefix := fs.String("src-prefix", "", "chỉ sao lưu khóa có tiền tố này")
		dstPrefix := fs.String("dst-prefix", "", "tiền tố trong kho sao lưu khi dùng chung bucket, vd backups/")
		spool := fs.String("spool", "", "thư mục tệp tạm")
		metrics := fs.String("metrics-file", "", "ghi chỉ số Prometheus (textfile) khi xong, vd /metrics/objsync.prom")
		if err := fs.Parse(args); err != nil {
			return err
		}
		err := backup(ctx, open, stdout, objsync.Options{SrcPrefix: *srcPrefix, DstPrefix: *dstPrefix, Label: *label, SpoolDir: *spool, Now: now().UTC()})
		if *metrics != "" {
			if werr := writeMetrics(*metrics, err == nil, now()); werr != nil && err == nil {
				err = werr
			}
		}
		return err
	case "schedule":
		cfg, err := parseSchedule(fs, args)
		if err != nil {
			return err
		}
		return runSchedule(ctx, open, stdout, now, sleepCtx, cfg)
	case "restore", "verify":
		key := fs.String("manifest", "latest", "khóa manifest trong kho sao lưu hoặc latest")
		spool := fs.String("spool", "", "thư mục tệp tạm")
		if err := fs.Parse(args); err != nil {
			return err
		}
		return restore(ctx, open, stdout, *key, *spool, cmd == "restore")
	default:
		return fmt.Errorf("lệnh không hợp lệ %q: backup | restore | verify | schedule", cmd)
	}
}

func backup(ctx context.Context, open opener, stdout io.Writer, o objsync.Options) error {
	src, err := open(primaryEnv)
	if err != nil {
		return fmt.Errorf("kho chính: %w", err)
	}
	dst, err := open(backupEnv)
	if err != nil {
		return fmt.Errorf("kho sao lưu: %w", err)
	}
	r, err := objsync.Backup(ctx, src, dst, o)
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(backupOut{Copied: r.Copied, Skipped: r.Skipped, Bytes: r.Bytes,
		Count: r.Manifest.Count, TotalBytes: r.Manifest.TotalBytes, ManifestKey: r.ManifestKey})
}

func restore(ctx context.Context, open opener, stdout io.Writer, key, spool string, copyBack bool) error {
	bak, err := open(backupEnv)
	if err != nil {
		return fmt.Errorf("kho sao lưu: %w", err)
	}
	dst, err := open(primaryEnv)
	if err != nil {
		return fmt.Errorf("kho chính: %w", err)
	}
	m, mkey, err := objsync.ReadManifest(ctx, bak, key)
	if err != nil {
		return err
	}
	out := restoreOut{ManifestKey: mkey, Count: m.Count}
	if copyBack {
		r, err := objsync.Restore(ctx, bak, dst, m, spool)
		if err != nil {
			return err
		}
		out.Copied, out.Skipped = r.Copied, r.Skipped
	}
	out.Problems, err = objsync.Verify(ctx, dst, m)
	if err != nil {
		return err
	}
	if out.Problems == nil {
		out.Problems = []objsync.Problem{}
	}
	out.Verified = len(out.Problems) == 0
	if err := json.NewEncoder(stdout).Encode(out); err != nil {
		return err
	}
	if !out.Verified {
		return fmt.Errorf("%w: %d đối tượng", errMismatch, len(out.Problems))
	}
	return nil
}

// writeMetrics ghi tệp textfile cho node-exporter (ghi tệp tạm rồi đổi tên — không để exporter đọc tệp dở).
// Lần thất bại chỉ cập nhật cờ kết quả, giữ mốc thành công cuối từ tệp cũ để cảnh báo "quá hạn" vẫn đúng.
func writeMetrics(path string, ok bool, at time.Time) error {
	last := lastSuccess(path)
	result := 0
	if ok {
		result = 1
		last = at.Unix()
	}
	body := fmt.Sprintf("# HELP agrigreen_objsync_last_run_success 1 nếu lần sao lưu kho đối tượng gần nhất thành công.\n"+
		"# TYPE agrigreen_objsync_last_run_success gauge\nagrigreen_objsync_last_run_success %d\n"+
		"# HELP agrigreen_objsync_last_run_timestamp_seconds Mốc lần chạy gần nhất.\n"+
		"# TYPE agrigreen_objsync_last_run_timestamp_seconds gauge\nagrigreen_objsync_last_run_timestamp_seconds %d\n", result, at.Unix())
	if last > 0 {
		body += fmt.Sprintf("# HELP agrigreen_objsync_last_success_timestamp_seconds Mốc lần sao lưu kho đối tượng thành công gần nhất.\n"+
			"# TYPE agrigreen_objsync_last_success_timestamp_seconds gauge\nagrigreen_objsync_last_success_timestamp_seconds %d\n", last)
	}
	return writeTextfile(path, body)
}

// writeTextfile ghi tệp chỉ số textfile cho node-exporter: tệp tạm cùng thư mục rồi đổi tên (exporter không đọc tệp dở).
func writeTextfile(path, body string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".objsync-*.tmp") // không đuôi .prom: node-exporter không đọc tệp dở
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() //nolint:gosec // tệp tạm do CreateTemp tạo trong thư mục người vận hành cấu hình
	if _, err := tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// node-exporter chạy bằng người dùng khác cần đọc được; tệp chỉ chứa số đếm, không bí mật.
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // xem trên
		return err
	}
	return os.Rename(tmp.Name(), path) //nolint:gosec // đường dẫn do người vận hành cấu hình (-metrics-file)
}

func lastSuccess(path string) int64 {
	b, err := os.ReadFile(path) //nolint:gosec // đường dẫn do người vận hành cấu hình
	if err != nil {
		return 0
	}
	var v int64
	for _, line := range strings.Split(string(b), "\n") {
		if _, err := fmt.Sscanf(line, "agrigreen_objsync_last_success_timestamp_seconds %d", &v); err == nil {
			return v
		}
	}
	return 0
}
