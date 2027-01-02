package android

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestParsePackagePathsWithEqualsInPath(t *testing.T) {
	out := "Error: warning\npackage:/data/app/~~abc==/com.example.one-xyz==/base.apk=com.example.one\npackage:/data/app/plain/base.apk=com.example.two\npackage:/data/app/plain/base.apk=com.example.two\n"
	got := ParsePackagePaths(out)
	if len(got) != 2 {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	if got[0].Package != "com.example.one" || got[0].Path != "/data/app/~~abc==/com.example.one-xyz==/base.apk" {
		t.Fatalf("first entry = %+v", got[0])
	}
	if got[1].Package != "com.example.two" {
		t.Fatalf("second entry = %+v", got[1])
	}
}

func TestParseAppLabelLiteral(t *testing.T) {
	strings := []string{"application", "label", "My Test App"}
	// Build a UTF-8 string pool chunk.
	var data []byte
	offsets := make([]uint32, len(strings))
	for i, s := range strings {
		offsets[i] = uint32(len(data))
		// utf16 length, utf8 length, bytes, NUL
		data = append(data, 0, byte(len(s)))
		data = append(data, []byte(s)...)
		data = append(data, 0)
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	spSize := 28 + 4*len(strings) + len(data)
	sp := make([]byte, 28, spSize)
	binary.LittleEndian.PutUint16(sp[0:], chunkStringPool)
	binary.LittleEndian.PutUint16(sp[2:], 28)
	binary.LittleEndian.PutUint32(sp[4:], uint32(spSize))
	binary.LittleEndian.PutUint32(sp[8:], uint32(len(strings)))
	binary.LittleEndian.PutUint32(sp[16:], 0x100) // UTF-8
	binary.LittleEndian.PutUint32(sp[20:], uint32(28+4*len(strings)))
	for _, o := range offsets {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], o)
		sp = append(sp, b[:]...)
	}
	sp = append(sp, data...)

	// Start-element chunk for <application android:label="My Test App">.
	el := make([]byte, 16+20+20)
	binary.LittleEndian.PutUint16(el[0:], chunkXMLStartElem)
	binary.LittleEndian.PutUint16(el[2:], 16)
	binary.LittleEndian.PutUint32(el[4:], uint32(len(el)))
	binary.LittleEndian.PutUint32(el[16:], 0xffffffff)
	binary.LittleEndian.PutUint32(el[20:], 0) // "application"
	binary.LittleEndian.PutUint16(el[24:], 20)
	binary.LittleEndian.PutUint16(el[26:], 20)
	binary.LittleEndian.PutUint16(el[28:], 1)
	ao := 36
	binary.LittleEndian.PutUint32(el[ao:], 0xffffffff)
	binary.LittleEndian.PutUint32(el[ao+4:], 1) // "label"
	binary.LittleEndian.PutUint32(el[ao+8:], 2) // raw string index
	el[ao+15] = valueTypeString
	binary.LittleEndian.PutUint32(el[ao+16:], 2)

	manifest := make([]byte, 8)
	binary.LittleEndian.PutUint16(manifest[0:], chunkXML)
	binary.LittleEndian.PutUint16(manifest[2:], 8)
	manifest = append(manifest, sp...)
	manifest = append(manifest, el...)
	binary.LittleEndian.PutUint32(manifest[4:], uint32(len(manifest)))
	if got := ParseAppLabel(manifest, nil); got != "My Test App" {
		t.Fatalf("ParseAppLabel literal = %q", got)
	}
}

func TestDecodeResourceTableBytes(t *testing.T) {
	raw := []byte("resource-table-bytes")
	if got, ok := decodeResourceTableBytes(raw); !ok || string(got) != string(raw) {
		t.Fatalf("raw decode = %q ok=%v", got, ok)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if got, ok := decodeResourceTableBytes(buf.Bytes()); !ok || string(got) != string(raw) {
		t.Fatalf("gzip decode = %q ok=%v", got, ok)
	}
	if _, ok := decodeResourceTableBytes(buf.Bytes()[:2]); ok {
		t.Fatal("truncated gzip stream should fail")
	}
}

func TestLabelCacheCorruptQuarantinedAndPreserved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	path := filepath.Join(dir, "android_app_labels.json")
	original := `{"com.good":{"path":"/a.apk","label":"Good"},"com.bad":{"path":"/b.apk","label":"Broken`
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Driver{labels: map[string]labelCacheEntry{}}
	d.loadLabelCache()
	if LabelCacheError() == nil {
		t.Fatal("expected label cache load error")
	}
	d.labelsMu.Lock()
	good := d.labels["com.good"].Label
	d.labelsMu.Unlock()
	if good != "Good" {
		t.Fatalf("salvaged label = %q want Good", good)
	}
	matches, _ := filepath.Glob(path + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected one quarantine file, got %#v", matches)
	}
	if data, err := os.ReadFile(matches[0]); err != nil || string(data) != original {
		t.Fatalf("quarantined content = %q err=%v", data, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt cache should have been moved: %v", err)
	}

	d.labelsMu.Lock()
	d.labels["com.new"] = labelCacheEntry{Path: "/c.apk", Label: "New"}
	d.labelsMu.Unlock()
	d.saveLabelCache()
	if err := LabelCacheError(); err != nil {
		t.Fatalf("save after quarantine failed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fresh cache missing: %v", err)
	}
	if still, _ := filepath.Glob(path + ".corrupt-*"); len(still) != 1 {
		t.Fatalf("quarantine copy disappeared: %#v", still)
	}
	d2 := &Driver{labels: map[string]labelCacheEntry{}}
	d2.loadLabelCache()
	if err := LabelCacheError(); err != nil {
		t.Fatalf("reload of fresh cache failed: %v", err)
	}
	d2.labelsMu.Lock()
	got := d2.labels["com.new"].Label
	d2.labelsMu.Unlock()
	if got != "New" {
		t.Fatalf("reloaded label = %q want New", got)
	}
}

func TestLabelCacheUnreadableRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	path := filepath.Join(dir, "android_app_labels.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	d := &Driver{labels: map[string]labelCacheEntry{}}
	d.loadLabelCache()
	if LabelCacheError() == nil {
		t.Fatal("expected error reading label cache path")
	}
	d.labelsMu.Lock()
	d.labels["com.x"] = labelCacheEntry{Path: "/x.apk", Label: "X"}
	d.labelsMu.Unlock()
	d.saveLabelCache()
	if LabelCacheError() == nil {
		t.Fatal("save must refuse to overwrite unreadable cache path")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("unreadable cache path should be preserved: info=%v err=%v", info, err)
	}
}
