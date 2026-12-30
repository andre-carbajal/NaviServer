package backup

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"naviserver/internal/storage"
)

type bytesMultipartFile struct {
	*bytes.Reader
}

func (bytesMultipartFile) Close() error { return nil }

func TestUploadBackupRejectsZipSlipAndSymlink(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "bkp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mgr := NewManager(t.TempDir(), t.TempDir(), store)

	t.Run("zip slip entry rejected", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("../escape.txt")
		_, _ = w.Write([]byte("evil"))
		_ = zw.Close()

		err := mgr.UploadBackup(bytesMultipartFile{bytes.NewReader(buf.Bytes())}, "evil.zip", "", "admin")
		if err == nil {
			t.Fatal("expected zip-slip upload to be rejected")
		}
	})

	t.Run("symlink entry rejected", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		h := &zip.FileHeader{Name: "link", Method: zip.Store}
		h.SetMode(os.ModeSymlink | 0o777)
		w, _ := zw.CreateHeader(h)
		_, _ = w.Write([]byte("/etc/passwd"))
		_ = zw.Close()

		err := mgr.UploadBackup(bytesMultipartFile{bytes.NewReader(buf.Bytes())}, "symlink.zip", "", "admin")
		if err == nil {
			t.Fatal("expected symlink zip upload to be rejected")
		}
	})
}
