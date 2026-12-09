package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateWritesSequentialFiles(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"add_menu_items", "add_tables"} {
		if err := create(dir, name); err != nil {
			t.Fatalf("create(%q) 失敗：%v", name, err)
		}
	}

	for _, want := range []string{"00001_add_menu_items.sql", "00002_add_tables.sql"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("預期會建立 %s：%v", want, err)
		}
	}
}

func TestCreateRejectsBadNames(t *testing.T) {
	for _, name := range []string{"", "add menu", "AddMenu", "../escape", "add-menu", "_leading", "trailing_"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()

			if err := create(dir, name); err == nil {
				t.Fatalf("create(%q) 應該要失敗", name)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("名稱不合法時不應該建立任何檔案，卻建立了 %d 個", len(entries))
			}
		})
	}
}

func TestCreateFailsWhenDirMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "db", "migrations")

	if err := create(missing, "add_menu_items"); err == nil {
		t.Fatal("目錄不存在時應該要失敗，避免在錯的位置建立 migration")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("不應該自動建立 %s", missing)
	}
}
