package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Обновление из GitHub Releases. Релиз собирает .github/workflows/release.yml:
// в нём exe «…-windows-amd64.exe» и файл «<exe>.sha256».
//
// Установка: новый exe скачивается рядом с текущим (*.new) и сверяется
// с SHA-256; затем текущий exe переименовывается в *.old (работающий exe
// в Windows переименовать можно, а перезаписать нельзя), новый встаёт на
// его место, и приложение перезапускается. *.old удаляется при следующем
// запуске. Путь exe не меняется, поэтому автозапуск продолжает работать.

const (
	updateRepo      = "ArtsiomDziominski/todo-list"
	exeAssetSuffix  = "-windows-amd64.exe"
	maxUpdateSize   = 200 << 20 // защита от неожиданно огромного файла
	updateUserAgent = "todo-list-updater"
)

// releaseURL — адрес «последнего релиза»; TRACKER_UPDATE_URL подменяет его
// (для проверки обновления на локальном сервере).
func releaseURL() string {
	if u := os.Getenv("TRACKER_UPDATE_URL"); u != "" {
		return u
	}
	return "https://api.github.com/repos/" + updateRepo + "/releases/latest"
}

type ghAsset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

type ghRelease struct {
	Tag         string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []ghAsset `json:"assets"`
}

// UpdateInfo — результат проверки для интерфейса.
type UpdateInfo struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	Available   bool   `json:"available"`
	DevBuild    bool   `json:"devBuild"` // сборка без версии (wails dev) — не обновляется
	Notes       string `json:"notes"`
	PageURL     string `json:"pageUrl"`
	Size        int64  `json:"size"`
	PublishedAt string `json:"publishedAt"`
}

type updater struct {
	client *http.Client
	url    string
}

func newUpdater() *updater {
	return &updater{client: &http.Client{Timeout: 10 * time.Minute}, url: releaseURL()}
}

func (u *updater) latest(ctx context.Context) (ghRelease, error) {
	var rel ghRelease
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.url, nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", updateUserAgent)
	resp, err := u.client.Do(req)
	if err != nil {
		return rel, fmt.Errorf("нет связи с GitHub: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return rel, errors.New("релизов пока нет")
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return rel, errors.New("GitHub временно ограничил запросы — попробуйте позже")
	case resp.StatusCode != http.StatusOK:
		return rel, fmt.Errorf("GitHub ответил %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return rel, fmt.Errorf("не удалось разобрать ответ GitHub: %w", err)
	}
	return rel, nil
}

func (rel ghRelease) exeAsset() (exe, sum ghAsset, err error) {
	for _, a := range rel.Assets {
		if strings.HasSuffix(a.Name, exeAssetSuffix) {
			exe = a
		}
	}
	if exe.URL == "" {
		return exe, sum, fmt.Errorf("в релизе %s нет exe для Windows", rel.Tag)
	}
	for _, a := range rel.Assets {
		if a.Name == exe.Name+".sha256" {
			sum = a
		}
	}
	if sum.URL == "" {
		return exe, sum, fmt.Errorf("в релизе %s нет контрольной суммы — устанавливать непроверенный файл не буду", rel.Tag)
	}
	return exe, sum, nil
}

// check сравнивает версию релиза с current.
func (u *updater) check(ctx context.Context, current string) (UpdateInfo, error) {
	info := UpdateInfo{Current: current}
	if _, ok := parseVersion(current); !ok {
		info.DevBuild = true
		return info, nil
	}
	rel, err := u.latest(ctx)
	if err != nil {
		return info, err
	}
	info.Latest = strings.TrimPrefix(rel.Tag, "v")
	info.Notes = rel.Body
	info.PageURL = rel.HTMLURL
	if !rel.PublishedAt.IsZero() {
		info.PublishedAt = rel.PublishedAt.Format(time.RFC3339)
	}
	if rel.Draft || rel.Prerelease || compareVersions(rel.Tag, current) <= 0 {
		return info, nil
	}
	exe, _, err := rel.exeAsset()
	if err != nil {
		return info, err
	}
	info.Available, info.Size = true, exe.Size
	return info, nil
}

// install скачивает последний релиз и ставит его на место exePath.
// Возвращает версию, которая установлена.
func (u *updater) install(ctx context.Context, current, exePath string) (string, error) {
	rel, err := u.latest(ctx)
	if err != nil {
		return "", err
	}
	if compareVersions(rel.Tag, current) <= 0 {
		return "", fmt.Errorf("версия %s уже последняя", current)
	}
	exe, sum, err := rel.exeAsset()
	if err != nil {
		return "", err
	}
	want, err := u.fetchChecksum(ctx, sum.URL)
	if err != nil {
		return "", err
	}
	newPath := exePath + ".new"
	if err := u.download(ctx, exe.URL, newPath, want); err != nil {
		os.Remove(newPath)
		return "", err
	}
	if err := swapExe(exePath, newPath); err != nil {
		os.Remove(newPath)
		return "", err
	}
	return strings.TrimPrefix(rel.Tag, "v"), nil
}

func (u *updater) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", updateUserAgent)
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("не удалось скачать обновление: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("не удалось скачать обновление: %s", resp.Status)
	}
	return resp, nil
}

func (u *updater) fetchChecksum(ctx context.Context, url string) (string, error) {
	resp, err := u.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 || len(fields[0]) != 64 {
		return "", errors.New("файл контрольной суммы повреждён")
	}
	return strings.ToLower(fields[0]), nil
}

func (u *updater) download(ctx context.Context, url, dst, wantSHA string) error {
	resp, err := u.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("нет прав на запись в папку программы (%s): %w", filepath.Dir(dst), err)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxUpdateSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("загрузка прервалась: %w", err)
	}
	if n > maxUpdateSize {
		return errors.New("файл обновления слишком большой")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantSHA {
		return errors.New("контрольная сумма не совпала — файл повреждён, обновление отменено")
	}
	return nil
}

// swapExe ставит newPath на место exePath, старый exe — в exePath.old.
func swapExe(exePath, newPath string) error {
	old := exePath + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exePath, old); err != nil {
		return fmt.Errorf("не удалось заменить программу (нет прав на папку %s?): %w", filepath.Dir(exePath), err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(old, exePath) // вернуть как было
		return fmt.Errorf("не удалось заменить программу: %w", err)
	}
	return nil
}

// cleanupOldExe удаляет exe, оставшийся от прошлого обновления.
func cleanupOldExe() {
	if exe, err := exePath(); err == nil {
		_ = os.Remove(exe + ".old")
		_ = os.Remove(exe + ".new")
	}
}

// parseVersion: "v1.2.3" / "1.2.3" / "1.2.3-rc1" → [1 2 3]. "dev" — не версия.
func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// compareVersions: -1, 0, 1; нераспознанная версия считается самой старой.
func compareVersions(a, b string) int {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	switch {
	case !okA && !okB:
		return 0
	case !okA:
		return -1
	case !okB:
		return 1
	}
	for i := range va {
		if va[i] != vb[i] {
			if va[i] < vb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}
