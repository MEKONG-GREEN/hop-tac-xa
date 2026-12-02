package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MEKONG-GREEN/hop-tac-xa/internal/shared/objstore"
)

func put(t *testing.T, s objstore.Store, key, body string) {
	t.Helper()
	b := []byte(body)
	if _, err := s.Put(context.Background(), key, bytes.NewReader(b), int64(len(b)), objstore.SHA256Hex(b), "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
}

// AH-40: sao lưu gia tăng → phục hồi vào kho chính SẠCH → kiểm checksum; tệp chỉ số cho cảnh báo sao lưu.
func TestBackupRestoreVerifyCLI(t *testing.T) {
	ctx := context.Background()
	newLocal := func() *objstore.Local {
		s, err := objstore.NewLocal(t.TempDir(), objstore.LocalOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	primary, bak := newLocal(), newLocal()
	open := func(p string) (objstore.Store, error) {
		switch p {
		case primaryEnv:
			return primary, nil
		case backupEnv:
			return bak, nil
		}
		return nil, errors.New("tiền tố lạ")
	}
	put(t, primary, "evidence/a.bin", "A")
	put(t, primary, "evidence/b.bin", "BB")
	metrics := filepath.Join(t.TempDir(), "objsync.prom")
	t0 := time.Date(2026, 11, 30, 18, 30, 0, 0, time.UTC)
	clock := func() time.Time { return t0 }

	var out bytes.Buffer
	if err := run(ctx, []string{"backup", "-label", "pf", "-metrics-file", metrics}, open, &out, clock); err != nil {
		t.Fatal(err)
	}
	var b backupOut
	if err := json.Unmarshal(out.Bytes(), &b); err != nil || b.Copied != 2 || b.Count != 2 || !strings.HasPrefix(b.ManifestKey, "manifests/objects/") {
		t.Fatalf("backup: %s %v", out.String(), err)
	}
	m, _ := os.ReadFile(metrics)
	if !strings.Contains(string(m), "agrigreen_objsync_last_run_success 1") ||
		!strings.Contains(string(m), "agrigreen_objsync_last_success_timestamp_seconds 1796063400") {
		t.Fatalf("chỉ số: %s", m)
	}

	// Lần chạy lỗi (kho sao lưu chưa cấu hình): cờ kết quả 0, giữ mốc thành công cũ.
	failOpen := func(p string) (objstore.Store, error) {
		if p == backupEnv {
			return nil, errors.New("chưa cấu hình")
		}
		return primary, nil
	}
	if err := run(ctx, []string{"backup", "-metrics-file", metrics}, failOpen, &bytes.Buffer{}, func() time.Time { return t0.Add(24 * time.Hour) }); err == nil {
		t.Fatal("phải lỗi khi thiếu kho sao lưu")
	}
	m, _ = os.ReadFile(metrics)
	if !strings.Contains(string(m), "agrigreen_objsync_last_run_success 0") ||
		!strings.Contains(string(m), "agrigreen_objsync_last_success_timestamp_seconds 1796063400") {
		t.Fatalf("chỉ số sau lỗi: %s", m)
	}

	// Phục hồi vào kho chính sạch.
	primary = newLocal()
	out.Reset()
	if err := run(ctx, []string{"restore"}, open, &out, clock); err != nil {
		t.Fatal(err)
	}
	var r restoreOut
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Copied != 2 || !r.Verified || r.ManifestKey != b.ManifestKey {
		t.Fatalf("restore: %s %v", out.String(), err)
	}

	// verify phát hiện thiếu đối tượng → errMismatch (mã thoát 2).
	primary = newLocal()
	put(t, primary, "evidence/a.bin", "A")
	out.Reset()
	if err := run(ctx, []string{"verify"}, open, &out, clock); !errors.Is(err, errMismatch) {
		t.Fatalf("verify: %v %s", err, out.String())
	}
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Verified || len(r.Problems) != 1 || r.Problems[0].Key != "evidence/b.bin" {
		t.Fatalf("verify: %s", out.String())
	}
	if err := run(ctx, nil, open, &out, clock); err == nil {
		t.Fatal("thiếu lệnh phải lỗi")
	}
}
