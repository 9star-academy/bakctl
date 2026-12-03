package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/9star-academy/bakctl/internal/config"
)

func TestMenuSetupVerifyAndRestoreOlderVersion(t *testing.T) {
	a, out, errOut, dir := testApp(t)
	src := filepath.Join(dir, "source")
	if err := os.WriteFile(src, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	inputs := []string{"1", src, "docs", "1", "disk", filepath.Join(dir, "copies")}
	if schedulingAvailable() {
		inputs = append(inputs, "manual")
	}
	inputs = append(inputs, "7", "test secret", "test secret", "y", "y", "0")
	run := func(lines []string) {
		t.Helper()
		if code := a.menu(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n")); code != 0 || errOut.Len() != 0 {
			t.Fatalf("menu exit %d: %s", code, errOut)
		}
	}
	run(inputs)
	if !strings.Contains(out.String(), "验证通过") || strings.Contains(out.String(), "test secret") {
		t.Fatal(out)
	}
	if err := os.WriteFile(src, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, a, 0, "run", "docs")
	dest := filepath.Join(dir, "restored")
	run([]string{"3", "1", "2", dest, "", "y", "0"})
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != "first" {
		t.Fatalf("wrong restored version: %q, %v", data, err)
	}
}
func TestMenuAbandonedWizard(t *testing.T) {
	a, _, _, _ := testApp(t)
	for _, input := range []string{"/back\n0\n", "1\n"} {
		if code := a.menu(context.Background(), strings.NewReader(input)); code != 0 {
			t.Fatal(code)
		}
		if _, err := os.Stat(a.Config.Path()); !os.IsNotExist(err) {
			t.Fatal("abandoned setup wrote configuration")
		}
	}
}
func TestMenuLastSuccessSurvivesFailedRunOnLegacyJob(t *testing.T) {
	a, out, _, dir := testApp(t)
	setupJob(t, a, dir, "job")
	ts := time.Date(2025, 7, 1, 12, 0, 0, 0, time.Local)
	if err := a.Config.Update(func(c *config.Config) error {
		j := c.Jobs["job"]
		j.LastStatus = "SUCCESS"
		j.LastRunAt = ts
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "job.txt")); err != nil {
		t.Fatal(err)
	}
	invoke(t, a, 1, "run", "job")
	a.menu(context.Background(), strings.NewReader("0\n"))
	if !strings.Contains(out.String(), "2025-07-01 12:00:00") || !strings.Contains(out.String(), "上次失败") {
		t.Fatal(out)
	}
}
