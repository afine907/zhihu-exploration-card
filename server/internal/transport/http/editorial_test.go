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
