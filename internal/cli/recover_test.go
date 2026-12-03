package cli

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/9star-academy/bakctl/internal/backup"
	"github.com/9star-academy/bakctl/internal/config"
)

const recoverFixtureContent = "backup contents\n"
const recoverFixtureKey = "test-recovery-passphrase"

func makeRecoveryFixture(t *testing.T, engine *backup.Engine, dir string) string {
	t.Helper()
	src := filepath.Join(dir, "source.txt")
	if err := os.WriteFile(src, []byte(recoverFixtureContent), 0600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "backups")
	result, err := engine.RunBackup(context.Background(),
		&config.BackupJob{Name: "test", Source: src, Target: "local", EncryptKey: recoverFixtureKey},
		&config.StorageTarget{Type: "local", Path: root},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, result.FileName)
}

func assertRecoveredContent(t *testing.T, dest string) {
	t.Helper()
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != recoverFixtureContent {
		t.Fatalf("restored content = %q, error = %v", data, err)
	}
}

func TestRecoverLocalEncryptedArchive(t *testing.T) {
	dir := t.TempDir()
	engine := backup.NewEngine()
	archive := makeRecoveryFixture(t, engine, dir)
	t.Chdir(filepath.Dir(archive))
	errOut := &bytes.Buffer{}
	app := &App{Out: io.Discard, Err: errOut, Engine: engine}

	dest := filepath.Join(dir, "restored")
	args := []string{"--file", filepath.Base(archive), "--to", dest, "--key", "wrong"}
	if code := app.runRecover(context.Background(), args); code != 1 {
		t.Fatalf("wrong password exited with %d", code)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatalf("wrong password published destination: %v", err)
	}

	errOut.Reset()
	args[len(args)-1] = recoverFixtureKey
	if code := app.runRecover(context.Background(), args); code != 0 {
		t.Fatalf("recovery exited with %d: %s", code, errOut)
	}
	assertRecoveredContent(t, dest)
}

func TestRecoverLocalLegacyArchive(t *testing.T) {
	dir := t.TempDir()
	var compressed bytes.Buffer
	gzipWriter := gzip.NewWriter(&compressed)
	if _, err := gzipWriter.Write([]byte(recoverFixtureContent)); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "legacy.bak.gz")
	if err := os.WriteFile(archive, compressed.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "restored")
	errOut := &bytes.Buffer{}
	app := &App{Out: io.Discard, Err: errOut, Engine: backup.NewEngine()}
	if code := app.runRecover(context.Background(), []string{"--file", archive, "--to", dest, "--legacy-type", "raw"}); code != 0 {
		t.Fatalf("legacy recovery exited with %d: %s", code, errOut)
	}
	assertRecoveredContent(t, dest)
}

type recoverTestTransport func(*http.Request) (*http.Response, error)

func (f recoverTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestRecoverS3ExactObject(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "recovery-test-id")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "recovery-test-secret")
	dir := t.TempDir()
	engine := backup.NewEngine()
	data, err := os.ReadFile(makeRecoveryFixture(t, engine, dir))
	if err != nil {
		t.Fatal(err)
	}
	object := "prefix/子目录/backup + %.bak.gz.enc"
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	requests := 0
	http.DefaultTransport = recoverTestTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Method != http.MethodGet || req.URL.Host != "s3.example.invalid" || req.URL.Path != "/api/my-bucket/"+object || req.URL.RawQuery != "" {
			t.Errorf("unexpected recovery request: %s %s", req.Method, req.URL)
		}
		if !strings.Contains(req.Header.Get("Authorization"), "Credential=recovery-test-id/") ||
			!strings.Contains(req.Header.Get("Authorization"), "/test-region/s3/aws4_request") {
			t.Error("request was not signed using the recovery credentials and region")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	errOut := &bytes.Buffer{}
	app := &App{Out: io.Discard, Err: errOut, Engine: engine}
	dest := filepath.Join(dir, "restored")
	args := []string{"--bucket", "my-bucket", "--object", object, "--endpoint", "https://s3.example.invalid/api",
		"--region", "test-region", "--to", dest, "--key", recoverFixtureKey}
	if code := app.runRecover(context.Background(), args); code != 0 {
		t.Fatalf("S3 recovery exited with %d: %s", code, errOut)
	}
	if requests != 1 {
		t.Fatalf("recovery requested S3 %d times, want 1", requests)
	}
	assertRecoveredContent(t, dest)
}

func TestRecoverValidatesOptions(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing destination", []string{"--file", "archive"}, "--to"},
		{"missing source", []string{"--to", "restored"}, "--file"},
		{"multiple sources", []string{"--file", "archive", "--bucket", "bucket", "--object", "archive", "--to", "restored"}, "不能同时"},
		{"local with S3 options", []string{"--file", "archive", "--endpoint", "https://s3.example.invalid", "--to", "restored"}, "不能同时"},
		{"incomplete S3 source", []string{"--object", "archive", "--to", "restored"}, "--bucket"},
		{"missing S3 credentials", []string{"--bucket", "bucket", "--object", "archive", "--to", "restored"}, "AWS_ACCESS_KEY_ID"},
		{"unexpected positional argument", []string{"--file", "archive", "--to", "restored", "extra"}, "位置参数"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errOut := &bytes.Buffer{}
			app := &App{Out: io.Discard, Err: errOut}
			if code := app.runRecover(context.Background(), tc.args); code != 1 || !strings.Contains(errOut.String(), tc.want) {
				t.Fatalf("exit = %d, stderr = %q, want exit 1 and %q", code, errOut, tc.want)
			}
		})
	}
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: out}
	if code := app.runRecover(context.Background(), []string{"--help"}); code != 0 ||
		!strings.Contains(out.String(), "bakctl recover --file") || !strings.Contains(out.String(), "bakctl recover --bucket") {
		t.Fatalf("help exited with %d: %s", code, out)
	}
}
