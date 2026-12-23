package plugin

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for name, content := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestParseManifestValid(t *testing.T) {
	m := &Manifest{
		SchemaVersion: 1,
		ID:            "my-plugin",
		Name:          "My",
		Version:       "1.0.0",
		Proto:         1,
		Kind:          "search",
		Entry:         "my-plugin.exe",
		SHA256:        sha("x"),
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestParseManifestRejects(t *testing.T) {
	base := func() *Manifest {
		return &Manifest{
			SchemaVersion: 1,
			ID:            "ok",
			Name:          "N",
			Version:       "1.0.0",
			Proto:         1,
			Kind:          "search",
			Entry:         "a.exe",
			SHA256:        sha("x"),
		}
	}
	cases := []struct {
		name string
		mut  func(*Manifest)
	}{
		{"bad id", func(m *Manifest) { m.ID = "Bad ID" }},
		{"bad kind", func(m *Manifest) { m.Kind = "export" }},
		{"traversal", func(m *Manifest) { m.Entry = "../evil.exe" }},
		{"absolute", func(m *Manifest) { m.Entry = `C:\evil.exe` }},
		{"not exe", func(m *Manifest) { m.Entry = "a.dll" }},
		{"bad hash", func(m *Manifest) { m.SHA256 = "zz" }},
		{"proto", func(m *Manifest) { m.Proto = 0 }},
		{"reserved local", func(m *Manifest) { m.ID = "local" }},
		{"reserved meilisearch", func(m *Manifest) { m.ID = "meilisearch" }},
		{"reserved redis", func(m *Manifest) { m.ID = "redis" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			tc.mut(m)
			if err := m.Validate(); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestUnpackAndStaticScanPass(t *testing.T) {
	dir := t.TempDir()
	entry := "demo.exe"
	body := "MZ-fake-pe-payload"
	files := map[string]string{
		"manifest.json": "",
		"README.md":     "hi",
		entry:           body,
	}
	// fill manifest after we know hash
	files["manifest.json"] = `{
  "schemaVersion":1,
  "id":"demo",
  "name":"Demo",
  "version":"0.1.0",
  "proto":1,
  "kind":"search",
  "entry":"demo.exe",
  "sha256":"` + sha(body) + `"
}`
	zpath := filepath.Join(dir, "p.zip")
	writeZip(t, zpath, files)

	dest := filepath.Join(dir, "out")
	u, err := UnpackZip(zpath, dest)
	if err != nil {
		t.Fatal(err)
	}
	rep := StaticScan(u, 1)
	if !rep.AllowInstall() {
		t.Fatalf("want allow, got level=%s checks=%+v", rep.Level, rep.Checks)
	}
}

func TestUnpackRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	zpath := filepath.Join(dir, "evil.zip")
	// zip with .. path
	f, err := os.Create(zpath)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	fw, err := w.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("x"))
	_ = w.Close()
	_ = f.Close()

	_, err = UnpackZip(zpath, filepath.Join(dir, "out"))
	if err == nil {
		t.Fatal("want error for traversal")
	}
}

func TestStaticScanHashMismatch(t *testing.T) {
	dir := t.TempDir()
	body := "payload"
	files := map[string]string{
		"manifest.json": `{"schemaVersion":1,"id":"demo","name":"D","version":"1","proto":1,"kind":"search","entry":"demo.exe","sha256":"` + strings.Repeat("0", 64) + `"}`,
		"demo.exe":      body,
	}
	zpath := filepath.Join(dir, "p.zip")
	writeZip(t, zpath, files)
	u, err := UnpackZip(zpath, filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	rep := StaticScan(u, 1)
	if rep.AllowInstall() {
		t.Fatal("hash mismatch should fail")
	}
}

func TestInventoryRoundTrip(t *testing.T) {
	root := t.TempDir()
	inv := &Inventory{}
	inv.Upsert(InstalledPlugin{ID: "a", Version: "1", Dir: filepath.Join(root, "search", "a"), EntryRel: "a.exe"})
	if err := SaveInventory(root, inv); err != nil {
		t.Fatal(err)
	}
	got, err := LoadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Get("a"); !ok {
		t.Fatal("missing a")
	}
	if !got.Remove("a") {
		t.Fatal("remove")
	}
	if err := SaveInventory(root, got); err != nil {
		t.Fatal(err)
	}
}

func TestImportInstallUninstall(t *testing.T) {
	dir := t.TempDir()
	pluginsRoot := filepath.Join(dir, "plugins")
	body := "exe-bytes"
	files := map[string]string{
		"manifest.json": `{"schemaVersion":1,"id":"demo","name":"Demo","version":"1.0.0","proto":1,"kind":"search","entry":"demo.exe","sha256":"` + sha(body) + `"}`,
		"demo.exe":      body,
		"README.md":     "docs",
	}
	zpath := filepath.Join(dir, "p.zip")
	writeZip(t, zpath, files)

	opts := ImportOptions{
		PluginsRoot: pluginsRoot,
		HostProto:   1,
		// No defender in tests.
		ScanDefender: nil,
	}
	// nil ScanDefender → skipped
	res, err := PrepareZip(zpath, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer CleanupTemp(res)
	if res.Report == nil || !res.Report.AllowInstall() {
		t.Fatalf("report: %+v", res.Report)
	}
	// Explicitly skip defender
	opts.ScanDefender = nil
	if _, err := Install(res, opts); err != nil {
		t.Fatal(err)
	}
	// FindBinary via inventory
	got := FindBinary(pluginsRoot, "demo")
	if got == "" || !strings.HasSuffix(got, "demo.exe") {
		// also try search dir
		got = FindBinary(filepath.Join(pluginsRoot, "search"), "demo")
	}
	if got == "" {
		t.Fatalf("FindBinary empty, inv=%v", ListImported(pluginsRoot))
	}
	if err := Uninstall(pluginsRoot, "demo"); err != nil {
		t.Fatal(err)
	}
	if FindBinary(pluginsRoot, "demo") != "" {
		// legacy candidates might still find nothing
		if fileExists(filepath.Join(pluginsRoot, "search", "demo", "demo.exe")) {
			t.Fatal("file should be gone")
		}
	}
}

func TestFindBinaryLegacy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "redis.exe"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := FindBinary(dir, "redis"); got == "" {
		t.Fatal("want legacy hit")
	}
}
