package android

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

type axmlAttr struct {
	name     uint32
	dataType byte
	strVal   uint32
	intVal   uint32
}

type axmlBuilder struct {
	utf8  bool
	strs  []string
	index map[string]uint32
}

func newAXMLBuilder(utf8Pool bool) *axmlBuilder {
	return &axmlBuilder{utf8: utf8Pool, index: map[string]uint32{}}
}

func (b *axmlBuilder) str(s string) uint32 {
	if idx, ok := b.index[s]; ok {
		return idx
	}
	idx := uint32(len(b.strs))
	b.strs = append(b.strs, s)
	b.index[s] = idx
	return idx
}

func (b *axmlBuilder) strAttr(name, value string) axmlAttr {
	return axmlAttr{name: b.str(name), dataType: 0x03, strVal: b.str(value)}
}

func (b *axmlBuilder) intAttr(name string, value uint32) axmlAttr {
	return axmlAttr{name: b.str(name), dataType: 0x10, intVal: value}
}

func (b *axmlBuilder) start(name string, attrs ...axmlAttr) []byte {
	nameIdx := b.str(name)
	chunk := make([]byte, 36+20*len(attrs))
	binary.LittleEndian.PutUint16(chunk[0:], 0x0102)
	binary.LittleEndian.PutUint16(chunk[2:], 16)
	binary.LittleEndian.PutUint32(chunk[4:], uint32(len(chunk)))
	binary.LittleEndian.PutUint32(chunk[16:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(chunk[20:], nameIdx)
	binary.LittleEndian.PutUint16(chunk[24:], 20)
	binary.LittleEndian.PutUint16(chunk[26:], 20)
	binary.LittleEndian.PutUint16(chunk[28:], uint16(len(attrs)))
	for i, a := range attrs {
		off := 36 + i*20
		binary.LittleEndian.PutUint32(chunk[off:], 0xFFFFFFFF)
		binary.LittleEndian.PutUint32(chunk[off+4:], a.name)
		binary.LittleEndian.PutUint32(chunk[off+8:], 0xFFFFFFFF)
		binary.LittleEndian.PutUint16(chunk[off+12:], 8)
		chunk[off+15] = a.dataType
		value := a.strVal
		if a.dataType != 0x03 {
			value = a.intVal
		}
		binary.LittleEndian.PutUint32(chunk[off+16:], value)
	}
	return chunk
}

func (b *axmlBuilder) end(name string) []byte {
	nameIdx := b.str(name)
	chunk := make([]byte, 24)
	binary.LittleEndian.PutUint16(chunk[0:], 0x0103)
	binary.LittleEndian.PutUint16(chunk[2:], 16)
	binary.LittleEndian.PutUint32(chunk[4:], uint32(len(chunk)))
	binary.LittleEndian.PutUint32(chunk[16:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(chunk[20:], nameIdx)
	return chunk
}

func (b *axmlBuilder) stringPool() []byte {
	var data []byte
	offsets := make([]uint32, 0, len(b.strs))
	for _, s := range b.strs {
		offsets = append(offsets, uint32(len(data)))
		if b.utf8 {
			// Android UTF-8 pools store the UTF-16 length followed by the
			// UTF-8 byte length before the string bytes.
			data = append(data, byte(utf16Length(s)))
			data = append(data, byte(len(s)))
			data = append(data, s...)
			data = append(data, 0)
		} else {
			units := utf16.Encode([]rune(s))
			data = binary.LittleEndian.AppendUint16(data, uint16(len(units)))
			for _, u := range units {
				data = binary.LittleEndian.AppendUint16(data, u)
			}
			data = binary.LittleEndian.AppendUint16(data, 0)
		}
	}
	stringsStart := 28 + 4*len(b.strs)
	size := stringsStart + len(data)
	chunk := make([]byte, size)
	binary.LittleEndian.PutUint16(chunk[0:], 0x0001)
	binary.LittleEndian.PutUint16(chunk[2:], 28)
	binary.LittleEndian.PutUint32(chunk[4:], uint32(size))
	binary.LittleEndian.PutUint32(chunk[8:], uint32(len(b.strs)))
	flags := uint32(0)
	if b.utf8 {
		flags = 0x100
	}
	binary.LittleEndian.PutUint32(chunk[16:], flags)
	binary.LittleEndian.PutUint32(chunk[20:], uint32(stringsStart))
	for i, off := range offsets {
		binary.LittleEndian.PutUint32(chunk[28+i*4:], off)
	}
	copy(chunk[stringsStart:], data)
	return chunk
}

func (b *axmlBuilder) document(chunks [][]byte) []byte {
	pool := b.stringPool()
	inner := make([]byte, 0, len(pool))
	inner = append(inner, pool...)
	for _, c := range chunks {
		inner = append(inner, c...)
	}
	doc := make([]byte, 8, 8+len(inner))
	binary.LittleEndian.PutUint16(doc[0:], 0x0003)
	binary.LittleEndian.PutUint16(doc[2:], 8)
	binary.LittleEndian.PutUint32(doc[4:], uint32(8+len(inner)))
	return append(doc, inner...)
}

func utf16Length(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func sampleManifest(utf8 bool) []byte {
	b := newAXMLBuilder(utf8)
	var chunks [][]byte
	addLauncherFilter := func() {
		chunks = append(chunks,
			b.start("intent-filter"),
			b.start("action", b.strAttr("name", "android.intent.action.MAIN")),
			b.end("action"),
			b.start("category", b.strAttr("name", "android.intent.category.LAUNCHER")),
			b.end("category"),
			b.end("intent-filter"),
		)
	}

	chunks = append(chunks, b.start("manifest"), b.start("application"))

	// Launcher activity with a fixed portrait orientation.
	chunks = append(chunks, b.start("activity",
		b.strAttr("name", ".Main"),
		b.strAttr("screenOrientation", "portrait")))
	addLauncherFilter()
	chunks = append(chunks, b.end("activity"))

	// Launcher activity with explicit unspecified orientation (flexible).
	chunks = append(chunks, b.start("activity",
		b.strAttr("name", ".Flex"),
		b.strAttr("screenOrientation", "unspecified")))
	addLauncherFilter()
	chunks = append(chunks, b.end("activity"))

	// Launcher alias that inherits its target's orientation.
	chunks = append(chunks, b.start("activity-alias",
		b.strAttr("name", ".Alias"),
		b.strAttr("targetActivity", ".Main")))
	addLauncherFilter()
	chunks = append(chunks, b.end("activity-alias"))

	// Alias chain.
	chunks = append(chunks, b.start("activity-alias",
		b.strAttr("name", ".Alias2"),
		b.strAttr("targetActivity", ".Alias")))
	chunks = append(chunks, b.end("activity-alias"))

	// MAIN without LAUNCHER must not be treated as launcher.
	chunks = append(chunks,
		b.start("activity", b.strAttr("name", ".OnlyMain"), b.strAttr("screenOrientation", "landscape")),
		b.start("intent-filter"),
		b.start("action", b.strAttr("name", "android.intent.action.MAIN")),
		b.end("action"),
		b.end("intent-filter"),
		b.end("activity"),
	)

	// LAUNCHER without MAIN must not be treated as launcher either.
	chunks = append(chunks,
		b.start("activity", b.strAttr("name", ".OnlyLauncher"), b.strAttr("screenOrientation", "landscape")),
		b.start("intent-filter"),
		b.start("category", b.strAttr("name", "android.intent.category.LAUNCHER")),
		b.end("category"),
		b.end("intent-filter"),
		b.end("activity"),
	)

	// Separate filters do not combine into MAIN+LAUNCHER.
	chunks = append(chunks,
		b.start("activity", b.strAttr("name", ".SplitFilters"), b.strAttr("screenOrientation", "portrait")),
		b.start("intent-filter"),
		b.start("action", b.strAttr("name", "android.intent.action.MAIN")),
		b.end("action"),
		b.end("intent-filter"),
		b.start("intent-filter"),
		b.start("category", b.strAttr("name", "android.intent.category.LAUNCHER")),
		b.end("category"),
		b.end("intent-filter"),
		b.end("activity"),
	)

	// Integer enum orientation.
	chunks = append(chunks,
		b.start("activity", b.strAttr("name", ".Enum"), b.intAttr("screenOrientation", 6)),
		b.end("activity"),
	)

	chunks = append(chunks, b.end("application"), b.end("manifest"))
	return b.document(chunks)
}

func activityByName(t *testing.T, activities []manifestActivity, name string) manifestActivity {
	t.Helper()
	for _, a := range activities {
		if a.name == name {
			return a
		}
	}
	t.Fatalf("activity %q not found in %+v", name, activities)
	return manifestActivity{}
}

func checkSampleManifest(t *testing.T, activities []manifestActivity) {
	t.Helper()
	if len(activities) != 8 {
		t.Fatalf("got %d activities, want 8: %+v", len(activities), activities)
	}
	main := activityByName(t, activities, ".Main")
	if main.orientation != "portrait" || !main.launcher {
		t.Errorf(".Main = %+v", main)
	}
	if main.target != "" {
		t.Errorf(".Main has no targetActivity attribute but target = %q", main.target)
	}
	flex := activityByName(t, activities, ".Flex")
	if flex.orientation != "unspecified" || !flex.launcher {
		t.Errorf(".Flex = %+v", flex)
	}
	if flex.target != "" {
		t.Errorf(".Flex has no targetActivity attribute but target = %q", flex.target)
	}
	enum := activityByName(t, activities, ".Enum")
	if enum.orientation != "sensorLandscape" {
		t.Errorf(".Enum orientation = %q, want sensorLandscape", enum.orientation)
	}
	if enum.target != "" {
		t.Errorf(".Enum has no targetActivity attribute but target = %q", enum.target)
	}
	alias := activityByName(t, activities, ".Alias")
	if alias.target != ".Main" || !alias.launcher {
		t.Errorf(".Alias = %+v", alias)
	}
	alias2 := activityByName(t, activities, ".Alias2")
	if alias2.target != ".Alias" || alias2.launcher {
		t.Errorf(".Alias2 = %+v", alias2)
	}
	if activityByName(t, activities, ".OnlyMain").launcher {
		t.Errorf(".OnlyMain should not be a launcher")
	}
	if activityByName(t, activities, ".OnlyLauncher").launcher {
		t.Errorf(".OnlyLauncher should not be a launcher")
	}
	if activityByName(t, activities, ".SplitFilters").launcher {
		t.Errorf(".SplitFilters should not be a launcher")
	}
}

func TestParseManifestLauncherAliasAndIntentFilter(t *testing.T) {
	for _, utf8 := range []bool{true, false} {
		name := "utf16"
		if utf8 {
			name = "utf8"
		}
		t.Run(name, func(t *testing.T) {
			activities, err := parseManifestActivities(sampleManifest(utf8))
			if err != nil {
				t.Fatalf("parseManifestActivities: %v", err)
			}
			checkSampleManifest(t, activities)

			// Resolver component paths (explicit and shorthand) resolve to the
			// same activities.
			if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.Main") {
				t.Fatal(".Main should be fixed orientation")
			}
			if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.Alias") {
				t.Fatal(".Alias should inherit fixed orientation from .Main")
			}
			if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.Alias2") {
				t.Fatal(".Alias2 should inherit fixed orientation through alias chain")
			}
			if activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.Flex") {
				t.Fatalf(".Flex should stay flexible: %+v", activityByName(t, activities, ".Flex"))
			}
			if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/com.example.app.Main") {
				t.Fatal("fully qualified component should resolve to .Main")
			}
			if !activityUsesFixedOrientation(activities, "com.example.app", "") {
				t.Fatal("empty resolver component should fall back to first launcher (.Main)")
			}
			if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/com.example.app.Enum") {
				t.Fatal(".Enum sensorLandscape should be fixed orientation")
			}
		})
	}
}

func TestParseManifestMalformedNeverPanics(t *testing.T) {
	if _, err := parseManifestActivities(nil); err == nil {
		t.Fatal("nil manifest should fail")
	}
	if _, err := parseManifestActivities([]byte("not xml")); err == nil {
		t.Fatal("garbage manifest should fail")
	}
	full := sampleManifest(true)
	for n := 0; n < len(full); n += 7 {
		_, _ = parseManifestActivities(full[:n])
	}
	// Corrupt chunk sizes and counts must be bounded and not panic.
	bad := append([]byte(nil), full...)
	if len(bad) > 20 {
		binary.LittleEndian.PutUint32(bad[38:42], 0xFFFFFFFF)
	}
	_, _ = parseManifestActivities(bad)

	shortPool := make([]byte, 28)
	binary.LittleEndian.PutUint16(shortPool[0:], 0x0001)
	binary.LittleEndian.PutUint16(shortPool[2:], 28)
	binary.LittleEndian.PutUint32(shortPool[4:], 28)
	binary.LittleEndian.PutUint32(shortPool[8:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(shortPool[20:], 0xFFFFFFFF)
	if got := parseXMLStringPool(shortPool); len(got) != 0 {
		t.Fatalf("malformed string pool returned entries: %#v", got)
	}
}
