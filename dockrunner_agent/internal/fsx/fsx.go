package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func ProjectDir(base, owner, app string) (string, error) {
	owner = sanitize(owner)
	app = sanitize(app)
	if owner == "" || app == "" {
		return "", errors.New("bad owner or project name")
	}
	return filepath.Join(base, owner, app), nil
}

func UserDir(base, owner string) (string, error) {
	owner = sanitize(owner)
	if owner == "" {
		return "", errors.New("bad owner name")
	}
	return filepath.Join(base, owner), nil
}

func Jail(base, owner, input string) (string, error) {
	root, err := UserDir(base, owner)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(input)
	clean = strings.TrimPrefix(clean, "/")
	abs := filepath.Join(root, clean)
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || (len(rel) > 3 && rel[:3] == ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes user folder")
	}
	return abs, nil
}

// SecureResolve — Jail плюс проверка существующих компонентов пути:
// симлинки, ведущие за пределы папки пользователя, отвергаются
// (контейнер юзера может создать симлинк на хост внутри своей папки).
func SecureResolve(base, owner, input string) (string, error) {
	abs, err := Jail(base, owner, input)
	if err != nil {
		return "", err
	}
	root, err := UserDir(base, owner)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	cur := rootReal
	parts := strings.Split(rel, string(filepath.Separator))
	for i, part := range parts {
		if part == "" || part == "." {
			continue
		}
		next := filepath.Join(cur, part)
		info, err := os.Lstat(next)
		if err != nil {
			// Несуществующий хвост не может быть симлинком.
			return filepath.Join(append([]string{cur}, parts[i:]...)...), nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			cur = next
			continue
		}
		target, err := filepath.EvalSymlinks(next)
		if err != nil {
			return "", err
		}
		if !within(rootReal, target) {
			return "", errors.New("path escapes user folder")
		}
		cur = target
	}
	return cur, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func DirSize(path string) (int64, error) {
	var size int64
	err := filepath.WalkDir(path, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() {
			if info, err := entry.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return size, err
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), ".-")
}
