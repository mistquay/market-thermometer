package store

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type MigrationBackup struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

func (s *Store) isMigrationBackup(name string) bool {
	if strings.ContainsAny(name, `/\:`) {
		return false
	}
	for _, active := range []string{s.path, s.duckPath, s.tickPath} {
		base := filepath.Base(active)
		if strings.EqualFold(name, base) || strings.EqualFold(name, base+"-wal") || strings.EqualFold(name, base+"-shm") {
			return false
		}
	}
	return strings.HasSuffix(name, ".migrated.bak") || strings.HasSuffix(name, ".migrated.bak-wal") || strings.HasSuffix(name, ".migrated.bak-shm")
}

func (s *Store) MigrationBackups() ([]MigrationBackup, error) {
	out := []MigrationBackup{}
	if s.path == ":memory:" || strings.HasPrefix(s.path, "file::memory:") {
		return out, nil
	}
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !s.isMigrationBackup(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			out = append(out, MigrationBackup{Name: entry.Name(), Bytes: info.Size()})
		}
	}
	return out, nil
}

type MigrationBackupCleanup struct {
	Deleted []string `json:"deleted"`
	Failed  []string `json:"failed"`
	Bytes   int64    `json:"bytes"`
}

func (s *Store) CleanupMigrationBackups(names []string) (MigrationBackupCleanup, error) {
	report := MigrationBackupCleanup{Deleted: []string{}, Failed: []string{}}
	if s.path == ":memory:" || strings.HasPrefix(s.path, "file::memory:") || len(names) == 0 || len(names) > 100 {
		return report, fmt.Errorf("请选择 1–100 个迁移备份")
	}
	for _, name := range names {
		if !s.isMigrationBackup(name) {
			return report, fmt.Errorf("仅允许清理数据目录中的迁移备份")
		}
	}
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return report, fmt.Errorf("无法打开数据目录")
	}
	defer root.Close()
	for _, name := range names {
		info, err := root.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			report.Failed = append(report.Failed, name)
			continue
		}
		if err := root.Remove(name); err != nil {
			report.Failed = append(report.Failed, name)
			continue
		}
		report.Bytes += info.Size()
		report.Deleted = append(report.Deleted, name)
	}
	return report, nil
}
