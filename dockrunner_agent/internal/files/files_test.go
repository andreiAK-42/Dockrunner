package files

import (
	"os"
	"path/filepath"
	"testing"
)

func symlink(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func setup(t *testing.T) (workspace, outside string) {
	t.Helper()
	base := t.TempDir()
	workspace = filepath.Join(base, "ws")
	outside = filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(workspace, "user2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	return workspace, outside
}

func TestMkdirRejectsSymlinkEscape(t *testing.T) {
	ws, outside := setup(t)
	symlink(t, outside, filepath.Join(ws, "user2", "etc"))
	if err := Mkdir(ws, "user2", "etc/testdir"); err == nil {
		t.Fatal("expected escape error")
	}
	if _, err := os.Stat(filepath.Join(outside, "testdir")); !os.IsNotExist(err) {
		t.Fatal("directory created outside workspace")
	}
}

func TestWriteRejectsSymlinkFile(t *testing.T) {
	ws, outside := setup(t)
	target := filepath.Join(outside, "proof")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	symlink(t, target, filepath.Join(ws, "user2", "sub"))
	if err := Write(ws, "user2", "sub", []byte("evil")); err == nil {
		t.Fatal("expected escape error")
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "original" {
		t.Fatal("outside file modified")
	}
}

func TestDeleteRemovesSymlinkNotTarget(t *testing.T) {
	ws, outside := setup(t)
	target := filepath.Join(outside, "proof")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, "user2", "sub")
	symlink(t, target, link)
	if err := Delete(ws, "user2", "sub"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("symlink not removed")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("target removed")
	}
}

func TestInsideSymlinkAllowed(t *testing.T) {
	ws, _ := setup(t)
	real := filepath.Join(ws, "user2", "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, real, filepath.Join(ws, "user2", "alias"))
	if err := Write(ws, "user2", "alias/f.txt", []byte("ok")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(real, "f.txt")); err != nil {
		t.Fatal("file not written through inside symlink")
	}
}

func TestPlainPathsStillWork(t *testing.T) {
	ws, _ := setup(t)
	if err := Mkdir(ws, "user2", "etc/testdir"); err != nil {
		t.Fatal(err)
	}
	if err := Write(ws, "user2", "sub", []byte("proof-by-user2")); err != nil {
		t.Fatal(err)
	}
	entries, err := List(ws, "user2", "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if err := Delete(ws, "user2", "missing"); err != nil {
		t.Fatal(err)
	}
}
