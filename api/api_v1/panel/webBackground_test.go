package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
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
