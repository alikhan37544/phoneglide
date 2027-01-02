package ios

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"unicode/utf16"
)

// parseBinaryPlist decodes the small subset of Apple's binary plist format
// needed by Native RemotePairing browse metadata. It supports the standard
// scalar, array and dictionary object types; unknown object types are skipped.
func parseBinaryPlist(data []byte) (any, error) {
	if len(data) < 40 || string(data[:8]) != "bplist00" {
		return nil, errors.New("not a binary plist")
	}
	trailer := data[len(data)-32:]
	offsetIntSize := int(trailer[6])
	objectRefSize := int(trailer[7])
	if offsetIntSize < 1 || offsetIntSize > 8 || objectRefSize < 1 || objectRefSize > 8 {
		return nil, errors.New("invalid binary plist trailer")
	}
	numObjects := binary.BigEndian.Uint64(trailer[8:16])
	topObject := binary.BigEndian.Uint64(trailer[16:24])
	offsetTableOffset := binary.BigEndian.Uint64(trailer[24:32])
	if numObjects == 0 || topObject >= numObjects {
		return nil, errors.New("invalid binary plist object table")
	}
	tableEnd := offsetTableOffset + numObjects*uint64(offsetIntSize)
	if offsetTableOffset > uint64(len(data)) || tableEnd > uint64(len(data)) {
		return nil, errors.New("binary plist offset table out of range")
	}
	p := &bplistParser{
		data:           data,
		offsetIntSize:  offsetIntSize,
		objectRefSize:  objectRefSize,
		numObjects:     numObjects,
		offsetTablePos: offsetTableOffset,
	}
	return p.parseObject(topObject, 0)
}

type bplistParser struct {
	data           []byte
	offsetIntSize  int
	objectRefSize  int
	numObjects     uint64
	offsetTablePos uint64
}

func (p *bplistParser) readUint(pos int, size int) (uint64, error) {
	if pos < 0 || size < 1 || size > 8 || pos+size > len(p.data) {
		return 0, errors.New("binary plist read out of range")
	}
	var value uint64
	for i := 0; i < size; i++ {
		value = value<<8 | uint64(p.data[pos+i])
	}
	return value, nil
}

func (p *bplistParser) objectOffset(index uint64) (int, error) {
	if index >= p.numObjects {
		return 0, errors.New("binary plist object index out of range")
	}
	pos := p.offsetTablePos + index*uint64(p.offsetIntSize)
	off, err := p.readUint(int(pos), p.offsetIntSize)
	if err != nil {
		return 0, err
	}
	if off >= uint64(len(p.data)) {
		return 0, errors.New("binary plist object offset out of range")
	}
	return int(off), nil
}

// readLength reads a marker's inline length, or the extended integer object
// that follows when the low nibble is 0xf.
func (p *bplistParser) readLength(info byte, pos int) (uint64, int, error) {
	if info != 0x0f {
		return uint64(info), pos, nil
	}
	if pos >= len(p.data) {
		return 0, pos, errors.New("binary plist length out of range")
	}
	marker := p.data[pos]
	pos++
	if marker>>4 != 0x01 {
		return 0, pos, errors.New("binary plist invalid extended length")
	}
	size := 1 << (marker & 0x0f)
	value, err := p.readUint(pos, size)
	return value, pos + size, err
}

func (p *bplistParser) parseObject(index uint64, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("binary plist nesting too deep")
	}
	off, err := p.objectOffset(index)
	if err != nil {
		return nil, err
	}
	marker := p.data[off]
	high, info := marker>>4, marker&0x0f
	pos := off + 1
	readRef := func() (uint64, error) {
		ref, err := p.readUint(pos, p.objectRefSize)
		pos += p.objectRefSize
		return ref, err
	}
	switch high {
	case 0x00:
		switch info {
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		default:
			return nil, nil
		}
	case 0x01:
		size := 1 << info
		value, err := p.readUint(pos, size)
		if err != nil {
			return nil, err
		}
		if size == 8 {
			return int64(value), nil
		}
		return uint64(value), nil
	case 0x02:
		size := 1 << info
		if size == 4 {
			value, err := p.readUint(pos, 4)
			if err != nil {
				return nil, err
			}
			return math.Float32frombits(uint32(value)), nil
		}
		if size == 8 {
			value, err := p.readUint(pos, 8)
			if err != nil {
				return nil, err
			}
			return math.Float64frombits(value), nil
		}
		return nil, nil
	case 0x03:
		return nil, nil
	case 0x04:
		length, next, err := p.readLength(info, pos)
		if err != nil {
			return nil, err
		}
		pos = next
		if pos+int(length) > len(p.data) || length > uint64(len(p.data)) {
			return nil, errors.New("binary plist data out of range")
		}
		out := make([]byte, int(length))
		copy(out, p.data[pos:pos+int(length)])
		return out, nil
	case 0x05:
		length, next, err := p.readLength(info, pos)
		if err != nil {
			return nil, err
		}
		pos = next
		if length > uint64(len(p.data)-pos) {
			return nil, errors.New("binary plist string out of range")
		}
		return string(p.data[pos : pos+int(length)]), nil
	case 0x06:
		length, next, err := p.readLength(info, pos)
		if err != nil {
			return nil, err
		}
		pos = next
		if length > uint64(len(p.data)-pos)/2 {
			return nil, errors.New("binary plist utf16 string out of range")
		}
		units := make([]uint16, int(length))
		for i := range units {
			units[i] = binary.BigEndian.Uint16(p.data[pos+2*i : pos+2*i+2])
		}
		return string(utf16.Decode(units)), nil
	case 0x08:
		size := int(info) + 1
		value, err := p.readUint(pos, size)
		if err != nil {
			return nil, err
		}
		return value, nil
	case 0x0a, 0x0c:
		length, next, err := p.readLength(info, pos)
		if err != nil {
			return nil, err
		}
		pos = next
		if length > uint64(len(p.data)-pos)/uint64(p.objectRefSize) {
			return nil, errors.New("binary plist array out of range")
		}
		out := make([]any, 0, int(length))
		for i := uint64(0); i < length; i++ {
			ref, err := readRef()
			if err != nil {
				return nil, err
			}
			value, err := p.parseObject(ref, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		return out, nil
	case 0x0d:
		length, next, err := p.readLength(info, pos)
		if err != nil {
			return nil, err
		}
		pos = next
		if length > uint64(len(p.data)-pos)/(2*uint64(p.objectRefSize)) {
			return nil, errors.New("binary plist dictionary out of range")
		}
		keys := make([]string, int(length))
		for i := range keys {
			ref, err := readRef()
			if err != nil {
				return nil, err
			}
			key, err := p.parseObject(ref, depth+1)
			if err != nil {
				return nil, err
			}
			keys[i], _ = key.(string)
		}
		out := make(map[string]any, len(keys))
		for _, key := range keys {
			ref, err := readRef()
			if err != nil {
				return nil, err
			}
			value, err := p.parseObject(ref, depth+1)
			if err != nil {
				return nil, err
			}
			if key != "" {
				out[key] = value
			}
		}
		return out, nil
	default:
		return nil, nil
	}
}

// decodeDeviceKVS extracts the stable device metadata keys from the native
// remotepairingd browse payload's deviceKVSData field.
func decodeDeviceKVS(raw any) map[string]string {
	out := map[string]string{}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if hexData, ok := v["$hex"].(string); ok {
				data, err := hex.DecodeString(strings.TrimSpace(hexData))
				if err == nil {
					if parsed, err := parseBinaryPlist(data); err == nil {
						walk(parsed)
					}
				}
				return
			}
			for key, item := range v {
				switch key {
				case "DeviceName", "ProductVersion", "ProductType", "UniqueDeviceID", "MarketingNameString", "HardwareModel":
					if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
						out[key] = strings.TrimSpace(s)
					}
				}
				walk(item)
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(raw)
	return out
}
