package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sun-panel/global"

	"github.com/gin-gonic/gin"
)

func TestEnsureAssetManifest(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"index.html", "b.png", "a.jpg", "sub/c.webp", "notes.txt"} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ensureAssetManifest(dir)

	b, err := os.ReadFile(filepath.Join(dir, webBackgroundAssetManifestFile))
	if err != nil {
		t.Fatalf("manifest not written: %v", err)
	}
	var manifest webBackgroundAssetManifest
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatalf("bad manifest json: %v", err)
	}
	want := []string{"a.jpg", "b.png", "sub/c.webp"}
	if manifest.Version != 1 || !reflect.DeepEqual(manifest.Images, want) {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
}

func TestHtmlCandidatesPrefersIndex(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"home.html", "index.html", "sub/other.htm"} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := htmlCandidates(dir, 40)
	want := []string{"index.html", "home.html", "sub/other.htm"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected candidates: %v", got)
	}
}

func TestBuiltinSettingsPersistInDataDir(t *testing.T) {
	tmp := t.TempDir()
	oldDataDir := global.DataDir
	global.DataDir = tmp
	t.Cleanup(func() { global.DataDir = oldDataDir })

	api := WebBackground{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"values":{"textSize":"37","slide":true,"bad key":"ignore"}}`))
	c.Request.Header.Set("Content-Type", "application/json")
	api.SaveBuiltinSettings(c)
	if w.Code != http.StatusOK {
		t.Fatalf("save status %d body %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(builtinWebBackgroundSettingsPath()); err != nil {
		t.Fatalf("settings file not written: %v", err)
	}

	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	api.GetBuiltinSettings(c2)
	if w2.Code != http.StatusOK {
		t.Fatalf("get status %d body %s", w2.Code, w2.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Values map[string]interface{} `json:"values"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad response json: %v", err)
	}
	if resp.Code != 0 || resp.Data.Values["textSize"] != "37" || resp.Data.Values["slide"] != true {
		t.Fatalf("unexpected settings response: %s", w2.Body.String())
	}
	if _, ok := resp.Data.Values["bad key"]; ok {
		t.Fatalf("invalid key should be rejected: %s", w2.Body.String())
	}
}
