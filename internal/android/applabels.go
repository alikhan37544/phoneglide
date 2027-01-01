package android

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/alikhan37544/phoneglide/internal/fileutil"
	"github.com/alikhan37544/phoneglide/internal/winproc"
)

// Minimal Android binary XML + resources.arsc reader used to resolve the
// application label ("android:label") without host-side aapt/SDK tools.

const (
	chunkStringPool   = 0x0001
	chunkTable        = 0x0002
	chunkXML          = 0x0003
	chunkXMLStartElem = 0x0102

	chunkTablePackage = 0x0200
	chunkTableType    = 0x0201

	valueTypeReference = 0x01
	valueTypeString    = 0x03

	typeFlagSparse   = 0x01
	typeFlagOffset16 = 0x02
)

var errBadResourceData = errors.New("malformed Android resource data")

func le16(b []byte, off int) (uint16, bool) {
	if off < 0 || off+2 > len(b) {
		return 0, false
	}
	return binary.LittleEndian.Uint16(b[off:]), true
}

func le32(b []byte, off int) (uint32, bool) {
	if off < 0 || off+4 > len(b) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b[off:]), true
}

// parseStringPool reads a ResStringPool chunk starting at off and returns its
// strings plus the offset immediately after the chunk.
func parseStringPool(b []byte, off int) ([]string, int, error) {
	typ, ok := le16(b, off)
	if !ok || typ != chunkStringPool {
		return nil, 0, errBadResourceData
	}
	hdr, ok := le16(b, off+2)
	if !ok || hdr < 28 {
		return nil, 0, errBadResourceData
	}
	chunkSize, ok := le32(b, off+4)
	if !ok || chunkSize < uint32(hdr) || off+int(chunkSize) > len(b) {
		return nil, 0, errBadResourceData
	}
	strCount, ok := le32(b, off+8)
	if !ok || strCount > 1_000_000 {
		return nil, 0, errBadResourceData
	}
	flags, _ := le32(b, off+16)
	strStart, ok := le32(b, off+20)
	if !ok {
		return nil, 0, errBadResourceData
	}
	utf8 := flags&0x100 != 0
	out := make([]string, 0, strCount)
	for i := uint32(0); i < strCount; i++ {
		o := off + int(hdr) + int(i)*4
		so, ok := le32(b, o)
		if !ok {
			return nil, 0, errBadResourceData
		}
		p := off + int(strStart) + int(so)
		if p < 0 || p >= len(b) {
			return nil, 0, errBadResourceData
		}
		var s string
		if utf8 {
			// UTF-16 length (possibly 2 bytes), then UTF-8 byte length.
			x := b[p]
			p++
			if x&0x80 != 0 {
				if p >= len(b) {
					return nil, 0, errBadResourceData
				}
				p++
			}
			if p >= len(b) {
				return nil, 0, errBadResourceData
			}
			n := int(b[p])
			p++
			if n&0x80 != 0 {
				if p >= len(b) {
					return nil, 0, errBadResourceData
				}
				n = ((n & 0x7f) << 8) | int(b[p])
				p++
			}
			if p+n > len(b) {
				return nil, 0, errBadResourceData
			}
			s = string(b[p : p+n])
		} else {
			n, ok := le16(b, p)
			if !ok {
				return nil, 0, errBadResourceData
			}
			p += 2
			length := int(n)
			if n&0x8000 != 0 {
				lo, ok := le16(b, p)
				if !ok {
					return nil, 0, errBadResourceData
				}
				p += 2
				length = (int(n&0x7fff) << 16) | int(lo)
			}
			if length < 0 || p+length*2 > len(b) {
				return nil, 0, errBadResourceData
			}
			u16 := make([]uint16, length)
			for j := 0; j < length; j++ {
				u16[j] = binary.LittleEndian.Uint16(b[p+j*2:])
			}
			s = string(utf16.Decode(u16))
		}
		out = append(out, s)
	}
	return out, off + int(chunkSize), nil
}

// parseManifestLabel returns either the literal label string, or a resource id
// reference when the label is defined in resources.arsc.
func parseManifestLabel(manifest []byte) (literal string, ref uint32, ok bool) {
	typ, ok := le16(manifest, 0)
	if !ok || typ != chunkXML {
		return "", 0, false
	}
	hdr, ok := le16(manifest, 2)
	if !ok || hdr < 8 {
		return "", 0, false
	}
	total, ok := le32(manifest, 4)
	if !ok || int(total) > len(manifest) || total < uint32(hdr) {
		return "", 0, false
	}
	var strings []string
	off := int(hdr)
	for off+8 <= int(total) {
		ct, ok := le16(manifest, off)
		if !ok {
			return "", 0, false
		}
		ch, ok := le16(manifest, off+2)
		if !ok {
			return "", 0, false
		}
		cs, ok := le32(manifest, off+4)
		if !ok || cs < 8 || off+int(cs) > len(manifest) || ch < 8 {
			return "", 0, false
		}
		switch ct {
		case chunkStringPool:
			pool, next, err := parseStringPool(manifest, off)
			if err == nil {
				strings = pool
				if next > off {
					off = next
					continue
				}
			}
		case chunkXMLStartElem:
			if len(strings) == 0 {
				return "", 0, false
			}
			nameIdx, _ := le32(manifest, off+20)
			if int(nameIdx) >= len(strings) || strings[nameIdx] != "application" {
				break
			}
			attrStart, ok1 := le16(manifest, off+24)
			attrSize, ok2 := le16(manifest, off+26)
			attrCount, ok3 := le16(manifest, off+28)
			if !ok1 || !ok2 || !ok3 || attrSize < 20 {
				return "", 0, false
			}
			base := off + 16 + int(attrStart)
			for i := 0; i < int(attrCount); i++ {
				ao := base + i*int(attrSize)
				if ao+20 > off+int(cs) || ao+20 > len(manifest) {
					break
				}
				attrNameIdx, _ := le32(manifest, ao+4)
				if int(attrNameIdx) >= len(strings) || strings[attrNameIdx] != "label" {
					continue
				}
				raw, _ := le32(manifest, ao+8)
				dataType := manifest[ao+15]
				data, _ := le32(manifest, ao+16)
				if raw != 0xffffffff && int(raw) < len(strings) && strings[raw] != "" {
					return strings[raw], 0, true
				}
				switch dataType {
				case valueTypeString:
					if int(data) < len(strings) && strings[data] != "" {
						return strings[data], 0, true
					}
				case valueTypeReference:
					if data != 0 {
						return "", data, true
					}
				}
				return "", 0, false
			}
			return "", 0, false
		}
		off += int(cs)
	}
	return "", 0, false
}

type resourceTable struct {
	data       []byte
	globalPool []string
	packages   []resourcePackage
}

type resourcePackage struct {
	id    uint32
	types []resourceType
}

type resourceType struct {
	id         byte
	flags      byte
	entryCount uint32
	entryStart uint32
	hdrSize    int
	chunkOff   int
	chunkSize  uint32
	defaultCfg bool
}

func parseResourceTable(data []byte) (*resourceTable, error) {
	typ, ok := le16(data, 0)
	if !ok || typ != chunkTable {
		return nil, errBadResourceData
	}
	total, ok := le32(data, 4)
	if !ok || int(total) > len(data) || total < 12 {
		return nil, errBadResourceData
	}
	t := &resourceTable{data: data}
	off := 12
	for off+8 <= int(total) {
		ct, _ := le16(data, off)
		ch, _ := le16(data, off+2)
		cs, ok := le32(data, off+4)
		if !ok || cs < 8 || off+int(cs) > len(data) {
			break
		}
		if ct == chunkStringPool && len(t.globalPool) == 0 {
			if pool, _, err := parseStringPool(data, off); err == nil {
				t.globalPool = pool
			}
		} else if ct == chunkTablePackage {
			if pkg, err := parseResourcePackage(data, off, int(cs), int(ch)); err == nil {
				t.packages = append(t.packages, pkg)
			}
		}
		off += int(cs)
	}
	if len(t.globalPool) == 0 {
		return nil, errBadResourceData
	}
	return t, nil
}

func parseResourcePackage(data []byte, off, size, hdrSize int) (resourcePackage, error) {
	if hdrSize < 284 || off+size > len(data) {
		return resourcePackage{}, errBadResourceData
	}
	id, ok := le32(data, off+8)
	if !ok {
		return resourcePackage{}, errBadResourceData
	}
	pkg := resourcePackage{id: id}
	coff := off + hdrSize
	end := off + size
	for coff+8 <= end {
		ct, _ := le16(data, coff)
		ch, _ := le16(data, coff+2)
		cs, ok := le32(data, coff+4)
		if !ok || cs < 8 || coff+int(cs) > end {
			break
		}
		if ct == chunkTableType && ch >= 20 && coff+int(cs) <= len(data) {
			tid := data[coff+8]
			flags := data[coff+9]
			entryCount, _ := le32(data, coff+12)
			entryStart, _ := le32(data, coff+16)
			cfgSize, _ := le32(data, coff+20)
			rt := resourceType{
				id:         tid,
				flags:      flags,
				entryCount: entryCount,
				entryStart: entryStart,
				hdrSize:    int(ch),
				chunkOff:   coff,
				chunkSize:  cs,
				defaultCfg: isDefaultConfig(data, coff+20, int(cfgSize)),
			}
			pkg.types = append(pkg.types, rt)
		}
		coff += int(cs)
	}
	return pkg, nil
}

func isDefaultConfig(data []byte, off, size int) bool {
	if size < 4 || off+size > len(data) {
		return false
	}
	// The first 4 bytes are config.size; a default configuration is all zeros
	// after that.
	for i := off + 4; i < off+size; i++ {
		if data[i] != 0 {
			return false
		}
	}
	return true
}

func (t *resourceTable) entryOffset(rt resourceType, index uint32) (uint32, bool) {
	base := rt.chunkOff + rt.hdrSize
	if rt.flags&typeFlagSparse != 0 {
		// Sparse entries are (uint16 index, uint16 offset-in-4-byte-units).
		for i := uint32(0); i < rt.entryCount; i++ {
			o := base + int(i)*4
			idx, ok1 := le16(t.data, o)
			val, ok2 := le16(t.data, o+2)
			if !ok1 || !ok2 {
				return 0, false
			}
			if uint32(idx) == index {
				return uint32(val) * 4, true
			}
			if uint32(idx) > index {
				return 0, false
			}
		}
		return 0, false
	}
	if rt.flags&typeFlagOffset16 != 0 {
		o := base + int(index)*2
		v, ok := le16(t.data, o)
		if !ok || v == 0xffff {
			return 0, false
		}
		return uint32(v) * 4, true
	}
	o := base + int(index)*4
	v, ok := le32(t.data, o)
	if !ok || v == 0xffffffff {
		return 0, false
	}
	return v, true
}

func (t *resourceTable) resolveString(resID uint32, depth int) (string, bool) {
	if depth > 8 || resID == 0 {
		return "", false
	}
	pkgID := resID >> 24
	typeID := byte((resID >> 16) & 0xff)
	entryIdx := resID & 0xffff
	for _, pkg := range t.packages {
		if pkg.id != pkgID {
			continue
		}
		var fallback string
		for _, rt := range pkg.types {
			if rt.id != typeID {
				continue
			}
			entryOff, ok := t.entryOffset(rt, entryIdx)
			if !ok {
				continue
			}
			ep := rt.chunkOff + int(rt.entryStart) + int(entryOff)
			if ep+8 > rt.chunkOff+int(rt.chunkSize) || ep+8 > len(t.data) {
				continue
			}
			entrySize, _ := le16(t.data, ep)
			flags, _ := le16(t.data, ep+2)
			if flags&0x0001 != 0 { // complex/map entry: not a simple string
				continue
			}
			if entrySize < 8 || ep+int(entrySize)+8 > len(t.data) {
				continue
			}
			valOff := ep + int(entrySize)
			dataType := t.data[valOff+3]
			data, _ := le32(t.data, valOff+4)
			var label string
			switch dataType {
			case valueTypeString:
				if int(data) < len(t.globalPool) {
					label = t.globalPool[data]
				}
			case valueTypeReference:
				if s, ok := t.resolveString(data, depth+1); ok {
					label = s
				}
			}
			if label == "" {
				continue
			}
			if rt.defaultCfg {
				return label, true
			}
			if fallback == "" {
				fallback = label
			}
		}
		if fallback != "" {
			return fallback, true
		}
	}
	return "", false
}

// ParseAppLabel parses AndroidManifest.xml and resources.arsc bytes extracted
// from an APK and returns the human-readable application label.
func ParseAppLabel(manifest, arsc []byte) string {
	literal, ref, ok := parseManifestLabel(manifest)
	if !ok {
		return ""
	}
	if literal != "" {
		return cleanLabel(literal)
	}
	table, err := parseResourceTable(arsc)
	if err != nil {
		return ""
	}
	if s, ok := table.resolveString(ref, 0); ok {
		return cleanLabel(s)
	}
	return ""
}

func cleanLabel(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

type labelCacheEntry struct {
	Path  string `json:"path"`
	Label string `json:"label"`
}

var (
	labelCacheErrMu   sync.Mutex
	labelCacheLastErr error
	// labelCacheBlockedPaths tracks cache files whose load failed fatally (an
	// unreadable file or a corrupt file that could not be quarantined) so a
	// later save does not overwrite them.
	labelCacheBlockedPaths sync.Map
)

// LabelCacheError returns the most recent app-label cache load/save error, if
// any. Errors are also logged.
func LabelCacheError() error {
	labelCacheErrMu.Lock()
	defer labelCacheErrMu.Unlock()
	return labelCacheLastErr
}

func setLabelCacheError(err error) {
	labelCacheErrMu.Lock()
	labelCacheLastErr = err
	labelCacheErrMu.Unlock()
	if err != nil {
		log.Printf("phoneglide: %v", err)
	}
}

func labelCacheFile() string {
	dir, err := fileutil.ConfigDirPath()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "android_app_labels.json")
}

func decodeLabelCache(data []byte) (map[string]labelCacheEntry, error) {
	var raw map[string]labelCacheEntry
	if err := json.Unmarshal(data, &raw); err == nil {
		if raw == nil {
			raw = map[string]labelCacheEntry{}
		}
		return raw, nil
	} else {
		return salvageLabelCache(data), err
	}
}

// salvageLabelCache recovers complete package entries from a truncated JSON
// object so good labels survive alongside the quarantined original.
func salvageLabelCache(data []byte) map[string]labelCacheEntry {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil
	}
	out := map[string]labelCacheEntry{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			break
		}
		key, ok := keyTok.(string)
		if !ok {
			break
		}
		var entry labelCacheEntry
		if err := dec.Decode(&entry); err != nil {
			break
		}
		out[key] = entry
	}
	return out
}

func (d *Driver) loadLabelCache() {
	path := labelCacheFile()
	if path == "" {
		return
	}
	data, found, err := fileutil.ReadFile(path)
	if err != nil {
		loadErr := fmt.Errorf("read app label cache %s: %w", path, err)
		setLabelCacheError(loadErr)
		labelCacheBlockedPaths.Store(path, struct{}{})
		return
	}
	if !found {
		labelCacheBlockedPaths.Delete(path)
		setLabelCacheError(nil)
		return
	}
	raw, parseErr := decodeLabelCache(data)
	if parseErr != nil {
		loadErr := fileutil.NewCorruptError(path, fmt.Errorf("decode app label cache: %w", parseErr))
		setLabelCacheError(loadErr)
		if fileutil.Recovered(loadErr) {
			labelCacheBlockedPaths.Delete(path)
		} else {
			labelCacheBlockedPaths.Store(path, struct{}{})
		}
	} else {
		labelCacheBlockedPaths.Delete(path)
		setLabelCacheError(nil)
	}
	if len(raw) == 0 {
		return
	}
	d.labelsMu.Lock()
	if d.labels == nil {
		d.labels = map[string]labelCacheEntry{}
	}
	for pkg, entry := range raw {
		if pkg != "" && entry.Label != "" {
			d.labels[pkg] = entry
		}
	}
	d.labelsMu.Unlock()
}

func (d *Driver) saveLabelCache() {
	path := labelCacheFile()
	if path == "" {
		return
	}
	if _, blocked := labelCacheBlockedPaths.Load(path); blocked {
		setLabelCacheError(fmt.Errorf("save app label cache %s: original file could not be read; refusing to overwrite", path))
		return
	}
	d.labelsMu.Lock()
	data, err := json.Marshal(d.labels)
	d.labelsMu.Unlock()
	if err != nil {
		setLabelCacheError(fmt.Errorf("encode app label cache: %w", err))
		return
	}
	data = append(data, '\n')
	if existing, found, err := fileutil.ReadFile(path); err != nil {
		setLabelCacheError(fmt.Errorf("save app label cache %s: refuse to overwrite unreadable file: %w", path, err))
		return
	} else if found {
		if _, perr := decodeLabelCache(existing); perr != nil {
			cerr := fileutil.NewCorruptError(path, fmt.Errorf("decode app label cache: %w", perr))
			setLabelCacheError(cerr)
			if !fileutil.Recovered(cerr) {
				return
			}
		}
	}
	if err := fileutil.WriteAtomic(path, data, 0o600); err != nil {
		setLabelCacheError(fmt.Errorf("save app label cache %s: %w", path, err))
		return
	}
	setLabelCacheError(nil)
}

// extractApkResources pulls AndroidManifest.xml and resources.arsc from an
// APK in a single adb exec-out call, using control-byte markers.
func (d *Driver) extractApkResources(ctx context.Context, serial, apkPath string) ([]byte, []byte, bool) {
	adb := d.ADBPath()
	if adb == "" || apkPath == "" {
		return nil, nil, false
	}
	const script = `printf '\001PGM\002'; unzip -p "$1" AndroidManifest.xml 2>/dev/null; printf '\001PGR\002'; unzip -p "$1" resources.arsc 2>/dev/null; printf '\001PGE\002'`
	cmd := exec.CommandContext(ctx, adb, "-s", serial, "exec-out", "sh", "-c", script, "sh", apkPath)
	winproc.Configure(cmd, false)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil, nil, false
	}
	b := stdout.Bytes()
	markM := []byte{1, 'P', 'G', 'M', 2}
	markR := []byte{1, 'P', 'G', 'R', 2}
	markE := []byte{1, 'P', 'G', 'E', 2}
	m1 := bytes.Index(b, markM)
	m2 := bytes.Index(b, markR)
	m3 := bytes.Index(b, markE)
	if m1 < 0 || m2 < 0 || m3 < 0 || !(m1 < m2 && m2 < m3) {
		return nil, nil, false
	}
	manifest := b[m1+len(markM) : m2]
	arsc := b[m2+len(markR) : m3]
	return manifest, arsc, true
}

func (d *Driver) resolveLabels(ctx context.Context, serial string, entries []packagePath) map[string]string {
	results := make(map[string]string, len(entries))
	var missing []packagePath
	d.labelsMu.Lock()
	if d.labels == nil {
		d.labels = map[string]labelCacheEntry{}
	}
	for _, entry := range entries {
		if cached, ok := d.labels[entry.Package]; ok && cached.Label != "" && (entry.Path == "" || cached.Path == entry.Path) {
			results[entry.Package] = cached.Label
			continue
		}
		if entry.Path != "" {
			missing = append(missing, entry)
		}
	}
	d.labelsMu.Unlock()
	if len(missing) == 0 {
		return results
	}
	// Bound concurrency: each worker runs one adb exec-out for an APK's
	// manifest + resource table.
	workers := 8
	if len(missing) < workers {
		workers = len(missing)
	}
	jobs := make(chan packagePath)
	var mu sync.Mutex
	var wg sync.WaitGroup
	changed := false
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for entry := range jobs {
				if ctx.Err() != nil {
					return
				}
				manifest, arsc, ok := d.extractApkResources(ctx, serial, entry.Path)
				label := ""
				if ok {
					label = ParseAppLabel(manifest, arsc)
				}
				if label == "" {
					continue
				}
				mu.Lock()
				results[entry.Package] = label
				changed = true
				mu.Unlock()
				d.labelsMu.Lock()
				d.labels[entry.Package] = labelCacheEntry{Path: entry.Path, Label: label}
				d.labelsMu.Unlock()
			}
		}()
	}
	for _, entry := range missing {
		select {
		case jobs <- entry:
		case <-ctx.Done():
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()
	if changed {
		d.saveLabelCache()
	}
	return results
}
