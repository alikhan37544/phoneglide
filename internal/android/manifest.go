package android

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

type manifestActivity struct {
	name        string
	orientation string
	target      string
	launcher    bool
}

type cachedOrientation struct {
	fixed   bool
	expires time.Time
}

// AppUsesFixedOrientation reports whether the package's launcher activity
// declares a fixed orientation (for example portrait, landscape or
// sensorLandscape). Such apps cannot reflow to arbitrary window shapes, so
// PhoneGlide opens them on a fixed virtual display and scales/letterboxes the
// window instead of using a flex display (which would fight the app's
// requested rotation on resize).
//
// On any lookup/parse failure it returns false so the app falls back to the
// normal flex-display behavior.
func (d *Driver) AppUsesFixedOrientation(ctx context.Context, serial, pkg string) bool {
	if serial == "" || pkg == "" || d.ADBPath() == "" {
		return false
	}
	key := serial + "|" + pkg
	d.orientationMu.Lock()
	if cached, ok := d.orientationCache[key]; ok && time.Now().Before(cached.expires) {
		d.orientationMu.Unlock()
		return cached.fixed
	}
	d.orientationMu.Unlock()

	qctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	fixed, ok := d.queryFixedOrientation(qctx, serial, pkg)
	if !ok {
		return false
	}
	d.orientationMu.Lock()
	if d.orientationCache == nil {
		d.orientationCache = map[string]cachedOrientation{}
	}
	d.orientationCache[key] = cachedOrientation{fixed: fixed, expires: time.Now().Add(10 * time.Minute)}
	d.orientationMu.Unlock()
	return fixed
}

func (d *Driver) queryFixedOrientation(ctx context.Context, serial, pkg string) (bool, bool) {
	pathsOut, err := d.shell(ctx, serial, "pm path "+shellQuote(pkg))
	if err != nil {
		return false, false
	}
	apkPath := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(pathsOut), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "package:") {
			continue
		}
		p := strings.TrimSpace(strings.TrimPrefix(line, "package:"))
		if p == "" {
			continue
		}
		if strings.HasSuffix(strings.ToLower(p), "base.apk") {
			apkPath = p
			break
		}
		if apkPath == "" {
			apkPath = p
		}
	}
	if apkPath == "" {
		return false, false
	}

	component := ""
	if out, err := d.shell(ctx, serial, "cmd package resolve-activity --brief -a android.intent.action.MAIN -c android.intent.category.LAUNCHER "+shellQuote(pkg)); err == nil {
		lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			line := strings.TrimSpace(lines[i])
			if strings.Contains(line, "/") && strings.Contains(line, pkg) {
				component = line
				break
			}
		}
	}

	// Android ships a small unzip implementation (ziptool) on modern releases.
	// Extract only the binary AndroidManifest.xml instead of pulling the whole
	// APK over adb.
	manifest, err := d.adb(ctx, "-s", serial, "exec-out", "unzip", "-p", apkPath, "AndroidManifest.xml")
	if err != nil || len(bytesTrim(manifest)) == 0 {
		manifest, err = d.adb(ctx, "-s", serial, "exec-out", "toybox", "unzip", "-p", apkPath, "AndroidManifest.xml")
	}
	if err != nil || len(bytesTrim(manifest)) == 0 {
		return false, false
	}
	activities, err := parseManifestActivities(manifest)
	if err != nil {
		return false, false
	}
	return activityUsesFixedOrientation(activities, pkg, component), true
}

func bytesTrim(b []byte) []byte {
	start, end := 0, len(b)
	for start < end && (b[start] == ' ' || b[start] == '\n' || b[start] == '\r' || b[start] == '\t' || b[start] == 0) {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == '\n' || b[end-1] == '\r' || b[end-1] == '\t' || b[end-1] == 0) {
		end--
	}
	return b[start:end]
}

func activityUsesFixedOrientation(activities []manifestActivity, pkg, component string) bool {
	norm := func(name string) string {
		name = strings.TrimSpace(name)
		if strings.HasPrefix(name, ".") {
			return pkg + name
		}
		if name != "" && !strings.Contains(name, ".") {
			return pkg + "." + name
		}
		return name
	}
	resolved := component
	if idx := strings.Index(resolved, "/"); idx >= 0 {
		resolved = norm(resolved[idx+1:])
	} else {
		resolved = norm(resolved)
	}
	byName := map[string]int{}
	for i, a := range activities {
		if n := norm(a.name); n != "" {
			byName[n] = i
		}
	}
	match := -1
	if resolved != "" {
		if i, ok := byName[resolved]; ok {
			match = i
		} else {
			for i, a := range activities {
				if a.target != "" && norm(a.target) == resolved {
					match = i
					break
				}
			}
		}
		if match < 0 {
			return false
		}
	} else {
		for i, a := range activities {
			if a.launcher {
				match = i
				break
			}
		}
		if match < 0 {
			return false
		}
	}
	seen := map[int]bool{}
	for match >= 0 && !seen[match] {
		seen[match] = true
		a := activities[match]
		if a.orientation != "" && a.orientation != "unspecified" {
			return isFixedScreenOrientation(a.orientation)
		}
		if a.target == "" {
			break
		}
		next, ok := byName[norm(a.target)]
		if !ok {
			break
		}
		match = next
	}
	return false
}

func isFixedScreenOrientation(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "landscape", "portrait",
		"nosensor",
		"sensorlandscape", "sensorportrait",
		"reverselandscape", "reverseportrait",
		"userlandscape", "userportrait", "locked":
		return true
	default:
		return false
	}
}

// parseManifestActivities extracts <activity> and <activity-alias> names and
// android:screenOrientation values from Android's binary XML manifest.
func parseManifestActivities(data []byte) ([]manifestActivity, error) {
	if len(data) < 8 {
		return nil, errors.New("manifest too short")
	}
	var stringsPool []string
	var activities []manifestActivity
	type element struct {
		name string
		attr map[string]uint32
	}
	var stack []element
	curActivity := -1
	inFilter := false
	hasMain := false
	hasLauncher := false
	finishActivity := func() {
		if curActivity >= 0 && curActivity < len(activities) && hasMain && hasLauncher {
			activities[curActivity].launcher = true
		}
		curActivity = -1
		inFilter = false
		hasMain = false
		hasLauncher = false
	}

	u16 := func(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }
	u32 := func(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }
	strAt := func(idx uint32) string {
		if idx == 0xFFFFFFFF || int(idx) >= len(stringsPool) {
			return ""
		}
		return stringsPool[idx]
	}

	pos := 0
	for pos+8 <= len(data) {
		typ := u16(data[pos:])
		hdrSize := int(u16(data[pos+2:]))
		size := int(u32(data[pos+4:]))
		if hdrSize < 8 || size < hdrSize || pos+size > len(data) {
			break
		}
		chunk := data[pos : pos+size]
		switch typ {
		case 0x0003: // RES_XML_TYPE (outer document wrapper)
			// Inner chunks start immediately after the 8-byte XML header.
			pos += hdrSize
			continue
		case 0x0001: // RES_STRING_POOL_TYPE
			stringsPool = parseXMLStringPool(chunk)
		case 0x0102: // RES_XML_START_ELEMENT_TYPE
			if len(chunk) < 36 {
				pos += size
				continue
			}
			name := strAt(u32(chunk[20:]))
			attrStart := int(u16(chunk[24:]))
			attrSize := int(u16(chunk[26:]))
			attrCount := int(u16(chunk[28:]))
			attrs := map[string]uint32{}
			base := 16 + attrStart
			if attrSize < 20 {
				attrSize = 20
			}
			for i := 0; i < attrCount; i++ {
				off := base + i*attrSize
				if off+20 > len(chunk) {
					break
				}
				nameIdx := u32(chunk[off+4:])
				attrName := strAt(nameIdx)
				dataType := chunk[off+15]
				value := u32(chunk[off+16:])
				switch attrName {
				case "screenOrientation":
					switch dataType {
					case 0x03: // TYPE_STRING
						attrs[attrName] = value
						if s := strAt(value); s != "" {
							attrs["screenOrientationText"] = value
						}
					default:
						attrs[attrName] = value
					}
				case "name", "targetActivity":
					attrs[attrName] = value
				}
			}
			el := element{name: name, attr: attrs}
			switch name {
			case "activity", "activity-alias":
				if curActivity >= 0 {
					finishActivity()
				}
				name := strAt(attrs["name"])
				target := ""
				if idx, ok := attrs["targetActivity"]; ok {
					target = strAt(idx)
				}
				a := manifestActivity{name: name, target: target}
				if textIdx, ok := attrs["screenOrientationText"]; ok {
					a.orientation = strAt(textIdx)
				} else if val, ok := attrs["screenOrientation"]; ok {
					a.orientation = orientationFromEnum(int32(val))
				}
				activities = append(activities, a)
				curActivity = len(activities) - 1
				inFilter = false
				hasMain = false
				hasLauncher = false
			case "intent-filter":
				if curActivity >= 0 {
					inFilter = true
					hasMain = false
					hasLauncher = false
				}
			case "action":
				if inFilter && strAt(attrs["name"]) == "android.intent.action.MAIN" {
					hasMain = true
				}
			case "category":
				if inFilter && strAt(attrs["name"]) == "android.intent.category.LAUNCHER" {
					hasLauncher = true
				}
			}
			stack = append(stack, el)
		case 0x0103: // RES_XML_END_ELEMENT_TYPE
			if len(stack) > 0 {
				top := stack[len(stack)-1].name
				if top == "activity" || top == "activity-alias" {
					finishActivity()
				} else if top == "intent-filter" {
					inFilter = false
				}
				stack = stack[:len(stack)-1]
			}
		}
		pos += size
	}
	if len(stringsPool) == 0 && len(activities) == 0 {
		return nil, errors.New("not a binary AndroidManifest.xml")
	}
	return activities, nil
}

func orientationFromEnum(v int32) string {
	switch v {
	case 0:
		return "landscape"
	case 1:
		return "portrait"
	case 2:
		return "user"
	case 3:
		return "behind"
	case 4:
		return "sensor"
	case 5:
		return "nosensor"
	case 6:
		return "sensorLandscape"
	case 7:
		return "sensorPortrait"
	case 8:
		return "reverseLandscape"
	case 9:
		return "reversePortrait"
	case 10:
		return "fullSensor"
	case 11:
		return "userLandscape"
	case 12:
		return "userPortrait"
	case 13:
		return "fullUser"
	case 14:
		return "locked"
	case -1:
		return "unspecified"
	default:
		return fmt.Sprintf("unknown(%d)", v)
	}
}

func parseXMLStringPool(chunk []byte) []string {
	if len(chunk) < 28 {
		return nil
	}
	u16 := func(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }
	u32 := func(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }
	count := int(u32(chunk[8:]))
	if max := (len(chunk) - 28) / 4; count > max {
		count = max
	}
	if count < 0 {
		count = 0
	}
	flags := u32(chunk[16:])
	stringsStart := int(u32(chunk[20:]))
	if stringsStart < 0 || stringsStart > len(chunk) {
		return nil
	}
	utf8 := flags&0x100 != 0
	out := make([]string, 0, count)
	for i := 0; i < count; i++ {
		offIdx := 28 + i*4
		if offIdx+4 > len(chunk) {
			break
		}
		off := stringsStart + int(u32(chunk[offIdx:]))
		if off < 0 || off >= len(chunk) {
			out = append(out, "")
			continue
		}
		if utf8 {
			b := chunk[off:]
			// Skip the UTF-16 length prefix.
			if len(b) == 0 {
				out = append(out, "")
				continue
			}
			if b[0]&0x80 != 0 {
				if len(b) < 2 {
					out = append(out, "")
					continue
				}
				b = b[2:]
			} else {
				b = b[1:]
			}
			if len(b) == 0 {
				out = append(out, "")
				continue
			}
			var n int
			if b[0]&0x80 != 0 {
				if len(b) < 2 {
					out = append(out, "")
					continue
				}
				n = int(b[0]&0x7f)<<8 | int(b[1])
				b = b[2:]
			} else {
				n = int(b[0])
				b = b[1:]
			}
			if n > len(b) {
				n = len(b)
			}
			out = append(out, string(b[:n]))
		} else {
			b := chunk[off:]
			if len(b) < 2 {
				out = append(out, "")
				continue
			}
			n := int(u16(b))
			b = b[2:]
			if n&0x8000 != 0 {
				if len(b) < 2 {
					out = append(out, "")
					continue
				}
				n = ((n & 0x7fff) << 16) | int(u16(b))
				b = b[2:]
			}
			if n*2 > len(b) {
				n = len(b) / 2
			}
			runes := make([]uint16, n)
			for j := 0; j < n; j++ {
				runes[j] = binary.LittleEndian.Uint16(b[j*2:])
			}
			out = append(out, string(runesToUTF8(runes)))
		}
	}
	return out
}

func runesToUTF8(u []uint16) []rune {
	out := make([]rune, 0, len(u))
	for i := 0; i < len(u); i++ {
		r := rune(u[i])
		if r >= 0xD800 && r <= 0xDBFF && i+1 < len(u) {
			r2 := rune(u[i+1])
			if r2 >= 0xDC00 && r2 <= 0xDFFF {
				r = 0x10000 + ((r - 0xD800) << 10) + (r2 - 0xDC00)
				i++
			}
		}
		out = append(out, r)
	}
	return out
}
