package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIBackupHistoryAndExactRestore(t *testing.T) {
	a, out, _, dir := testApp(t)
	setupJob(t, a, dir, "app")
	setupJob(t, a, dir, "app_db")
	invoke(t, a, 0, "run", "app")
	stored := filepath.Join(dir, "remote", "dbs")
	entries, err := os.ReadDir(stored)
	if err != nil || len(entries) != 1 {
		t.Fatalf("first backup: %v, %v", entries, err)
	}
	first := "dbs/" + entries[0].Name()
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("new version"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, a, 0, "run", "app")
	invoke(t, a, 0, "run", "app_db")
	entries, err = os.ReadDir(stored)
	if err != nil || len(entries) != 3 {
		t.Fatalf("backup artifacts: %v, %v", entries, err)
	}
	var second, other string
	for _, entry := range entries {
		key := "dbs/" + entry.Name()
		switch {
		case key == first:
		case strings.HasPrefix(key, "dbs/app_db_"):
			other = key
		default:
			second = key
		}
	}

	out.Reset()
	invoke(t, a, 0, "backups", "app")
	history := out.String()
	firstIndex, secondIndex := strings.Index(history, first), strings.Index(history, second)
	if second == "" || other == "" || secondIndex < 0 || firstIndex <= secondIndex || strings.Contains(history, other) {
		t.Fatalf("unexpected backup history: %q", history)
	}
	for _, tc := range []struct {
		name, want string
		flags      []string
	}{
		{"selected", "source app", []string{"--backup", first}},
		{"latest", "new version", nil},
	} {
		dest := filepath.Join(dir, tc.name)
		invoke(t, a, 0, append([]string{"restore", "app", "--to", dest}, tc.flags...)...)
		got, err := os.ReadFile(dest)
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s: got %q (%v), want %q", tc.name, got, err, tc.want)
		}
	}
	for _, key := range []string{other, "dbs/app_20200101_000000.bak.gz.enc", ""} {
		dest := filepath.Join(dir, "rejected")
		invoke(t, a, 1, "restore", "app", "--to", dest, "--backup", key)
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			t.Fatalf("rejected backup %q published a destination: %v", key, err)
		}
	}
}

func TestExecuteRecoversWithoutUsableConfig(t *testing.T) {
	a, _, _, dir := testApp(t)
	source := filepath.Join(dir, "source.txt")
	if err := os.WriteFile(source, []byte("offsite data"), 0600); err != nil {
		t.Fatal(err)
	}
	remote := filepath.Join(dir, "remote")
	invoke(t, a, 0, "target", "add", "local", "--type", "local", "--path", remote)
	invoke(t, a, 0, "add", "job", "--src", source, "--to", "local")
	invoke(t, a, 0, "run", "job")
	entries, err := os.ReadDir(remote)
	if err != nil || len(entries) != 1 {
		t.Fatalf("backup artifacts: %v, %v", entries, err)
	}
	for _, lost := range []string{source, a.Config.Path()} {
		if err := os.Remove(lost); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"missing", "corrupt"} {
		t.Run(name, func(t *testing.T) {
			cfg := filepath.Join(dir, name+".json")
			if name == "corrupt" {
				if err := os.WriteFile(cfg, []byte("invalid JSON"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("BAKCTL_CONFIG", cfg)
			dest := filepath.Join(dir, name+"-restored.txt")
			out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
			args := []string{"recover", "--file", filepath.Join(remote, entries[0].Name()), "--to", dest}
			if code := Execute(context.Background(), "test", out, errOut, args); code != 0 {
				t.Fatalf("recover exit=%d stdout=%q stderr=%q", code, out, errOut)
			}
			got, err := os.ReadFile(dest)
			if err != nil || string(got) != "offsite data" {
				t.Fatalf("recovered bytes = %q, %v", got, err)
			}
			data, err := os.ReadFile(cfg)
			if name == "missing" && !os.IsNotExist(err) || name == "corrupt" && (err != nil || string(data) != "invalid JSON") {
				t.Fatal("recovery modified the configuration")
			}
		})
	}
}
