package worker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToDaemonPath(t *testing.T) {
	h := &Handler{workspace: filepath.Join(string(filepath.Separator), "data", "workspace")}

	// Без HOST_WORKSPACE_DIR — как есть.
	if got := h.toDaemonPath(filepath.Join(h.workspace, "ivan", "app")); got != filepath.Join(h.workspace, "ivan", "app") {
		t.Fatalf("no translation expected, got %s", got)
	}

	h.SetHostWorkspace(filepath.Join(string(filepath.Separator), "opt", "agent-data", "workspace"))
	got := h.toDaemonPath(filepath.Join(h.workspace, "ivan", "app"))
	want := filepath.Join(string(filepath.Separator), "opt", "agent-data", "workspace", "ivan", "app")
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}

	// Вне workspace — не трогаем.
	outside := filepath.Join(string(filepath.Separator), "var", "lib", "x")
	if got := h.toDaemonPath(outside); got != outside {
		t.Fatalf("outside workspace must stay, got %s", got)
	}
}

func TestResolveVolumesRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(filepath.Join(ws, "user2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, "user2", "etc")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	h := &Handler{workspace: ws}

	task := Task{Owner: "user2", Volumes: []VolumeTask{{HostPath: "etc", Container: "/data"}}}
	if _, err := h.resolveVolumes(task); err == nil {
		t.Fatal("expected symlink escape error")
	}

	task.Volumes = []VolumeTask{{HostPath: "data", Container: "/data"}}
	vols, err := h.resolveVolumes(task)
	if err != nil {
		t.Fatal(err)
	}
	if len(vols) != 1 {
		t.Fatalf("expected 1 volume, got %d", len(vols))
	}
	if _, err := os.Stat(filepath.Join(ws, "user2", "data")); err != nil {
		t.Fatal("volume dir not created")
	}
}
