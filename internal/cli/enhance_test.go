package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTargetTestVerifyExcludeAndListJSON(t *testing.T) {
	a, out, errOut, dir := testApp(t)
	storeDir := filepath.Join(dir, "store")
	srcDir := filepath.Join(dir, "app")
	if err := os.MkdirAll(filepath.Join(srcDir, "node_modules", "pkg"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "keep.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "debug.log"), []byte("noise"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "node_modules", "pkg", "index.js"), []byte("skip"), 0644); err != nil {
		t.Fatal(err)
	}

	invoke(t, a, 0, "target", "add", "disk", "--type", "local", "--path", storeDir)
	out.Reset()
	invoke(t, a, 0, "target", "test", "disk")
	if !strings.Contains(out.String(), "读写与删除测试通过") {
		t.Fatalf("expected target test success, got %q (err=%q)", out.String(), errOut.String())
	}

	out.Reset()
	invoke(t, a, 0, "add", "app", "--src", srcDir, "--to", "disk:app", "--exclude", "node_modules", "--exclude", "*.log")
	out.Reset()
	invoke(t, a, 0, "run", "app", "--verify")
	if !strings.Contains(out.String(), "验证通过") || strings.Contains(out.String(), "0.00 MB") {
		t.Fatalf("expected verify pass and human bytes, got %q", out.String())
	}

	restored := filepath.Join(dir, "restored")
	out.Reset()
	invoke(t, a, 0, "restore", "app", "--to", restored)
	if strings.Contains(out.String(), "解密恢复") {
		t.Fatalf("unencrypted restore should not say 解密恢复: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(restored, "keep.txt")); err != nil {
		t.Fatalf("expected keep.txt to be restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restored, "debug.log")); !os.IsNotExist(err) {
		t.Fatalf("expected debug.log to be excluded")
	}
	if _, err := os.Stat(filepath.Join(restored, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("expected node_modules to be excluded")
	}

	out.Reset()
	invoke(t, a, 0, "list", "--json")
	var views []listJobView
	if err := json.Unmarshal(out.Bytes(), &views); err != nil || len(views) != 1 || views[0].Name != "app" {
		t.Fatalf("unexpected list --json output: %q err=%v", out.String(), err)
	}
}
