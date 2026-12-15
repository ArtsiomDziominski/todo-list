package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.3.0", "0.2.0", 1},
		{"0.2.0", "v0.2.0", 0},
		{"0.2.9", "0.10.0", -1},
		{"1.0", "0.9.9", 1},
		{"v1.2.3-rc1", "1.2.3", 0},
		{"dev", "0.1.0", -1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if _, ok := parseVersion("dev"); ok {
		t.Error("dev — не версия")
	}
}

// fakeRelease поднимает сервер «как GitHub»: /latest, exe и .sha256.
func fakeRelease(t *testing.T, tag string, exe []byte, sum string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	name := "todo-list-" + tag + exeAssetSuffix
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			http.Error(w, "no UA", http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(ghRelease{
			Tag: tag, Body: "что нового", HTMLURL: "https://github.com/" + updateRepo + "/releases/tag/" + tag,
			Assets: []ghAsset{
				{Name: name, Size: int64(len(exe)), URL: srv.URL + "/exe"},
				{Name: name + ".sha256", Size: 80, URL: srv.URL + "/sum"},
			},
		})
	})
	mux.HandleFunc("/exe", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(exe) })
	mux.HandleFunc("/sum", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(sum + "  " + name + "\n")) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func testUpdater(srv *httptest.Server) *updater {
	return &updater{client: srv.Client(), url: srv.URL + "/latest"}
}

func TestCheckUpdate(t *testing.T) {
	newExe := []byte("new version")
	u := testUpdater(fakeRelease(t, "v0.3.0", newExe, sha(newExe)))
	ctx := context.Background()

	info := res(u.check(ctx, "0.2.0")).get(t)
	if !info.Available || info.Latest != "0.3.0" || info.Size != int64(len(newExe)) || info.Notes != "что нового" {
		t.Errorf("должно быть доступно 0.3.0: %+v", info)
	}
	if info := res(u.check(ctx, "0.3.0")).get(t); info.Available {
		t.Error("та же версия — не обновление")
	}
	if info := res(u.check(ctx, "1.0.0")).get(t); info.Available {
		t.Error("более старый релиз — не обновление")
	}
	if info := res(u.check(ctx, "dev")).get(t); !info.DevBuild || info.Available {
		t.Errorf("dev-сборка не обновляется: %+v", info)
	}
}

func TestInstallUpdate(t *testing.T) {
	newExe := []byte("new version")
	dir := t.TempDir()
	exe := filepath.Join(dir, "todo-list.exe")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}

	u := testUpdater(fakeRelease(t, "v0.3.0", newExe, sha(newExe)))
	got := res(u.install(context.Background(), "0.2.0", exe)).get(t)
	if got != "0.3.0" {
		t.Errorf("установлена %q", got)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new version" {
		t.Errorf("exe не заменён: %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old version" {
		t.Errorf("старый exe должен остаться в .old: %q", b)
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Error(".new не должен остаться")
	}
}

func TestInstallUpdateRejectsBadChecksum(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "todo-list.exe")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := testUpdater(fakeRelease(t, "v0.3.0", []byte("tampered"), sha([]byte("original"))))
	_, err := u.install(context.Background(), "0.2.0", exe)
	if err == nil || !strings.Contains(err.Error(), "контрольная сумма") {
		t.Fatalf("ожидалась ошибка контрольной суммы, получено %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old version" {
		t.Errorf("при ошибке exe трогать нельзя: %q", b)
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Error("недокачанный .new должен удаляться")
	}
}

func TestInstallRefusesSameVersion(t *testing.T) {
	newExe := []byte("x")
	u := testUpdater(fakeRelease(t, "v0.2.0", newExe, sha(newExe)))
	if _, err := u.install(context.Background(), "0.2.0", filepath.Join(t.TempDir(), "a.exe")); err == nil {
		t.Error("та же версия — устанавливать нечего")
	}
}
