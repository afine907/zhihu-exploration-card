package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func TestIllustrationsServedAsFilesNotSPA(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "illustrations", "01"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>SPA</html>"), 0644); err != nil {
		t.Fatal(err)
	}
	image := []byte("RIFF1234WEBPtest-image")
	if err := os.WriteFile(filepath.Join(dir, "illustrations", "01", "cover.webp"), image, 0644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewRouter(Deps{Repo: r, WebDir: dir}))
	defer server.Close()
	response, err := http.Get(server.URL + "/illustrations/01/cover.webp")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || string(body) != string(image) || strings.Contains(response.Header.Get("Content-Type"), "text/html") {
		t.Fatal("图片路由不应返回SPA HTML")
	}
	missing, err := http.Get(server.URL + "/illustrations/01/missing.webp")
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != 404 {
		t.Fatalf("缺失图片应404，got %d", missing.StatusCode)
	}
}

func TestRootStaticFilesServedAsFilesNotSPA(t *testing.T) {
	r, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>SPA</html>"), 0644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"favicon.ico":          "\x00\x00\x01\x00icon",
		"manifest.json":        `{"name":"探索卡"}`,
		"cast_logo.svg":        `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
		"apple-touch-icon.png": "PNG",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(NewRouter(Deps{Repo: r, WebDir: dir}))
	defer server.Close()

	for name, want := range files {
		resp, err := http.Get(server.URL + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || string(body) != want || strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("%s 应作为静态文件返回，got status=%d content-type=%s body=%q", name, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
	}

	// 非文件的站内路由仍然回退 SPA，深链刷新不受影响。
	spa, err := http.Get(server.URL + "/today")
	if err != nil {
		t.Fatal(err)
	}
	spaBody, _ := io.ReadAll(spa.Body)
	spa.Body.Close()
	if spa.StatusCode != 200 || !strings.Contains(string(spaBody), "SPA") {
		t.Fatalf("未知路径应回退 SPA，got %d %q", spa.StatusCode, spaBody)
	}
}
