// Package stream contains adaptive video-stream sizing and scaling helpers
// used by the built-in iOS mirror viewer.
package stream

import "strings"

const (
	ProfileAuto      = "auto"
	ProfileHighFPS   = "high_fps"
	ProfileBalanced  = "balanced"
	ProfileSharp     = "sharp"
	ProfileDataSaver = "data_saver"
)

// Params describes one encoded frame configuration.
type Params struct {
	MaxDim  int // longest edge in pixels (0 = native)
	Quality int // JPEG quality 1..100
	MaxFPS  int // frame cap (0 = source rate)
}

func ValidProfile(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ProfileAuto, ProfileHighFPS, ProfileBalanced, ProfileSharp, ProfileDataSaver:
		return true
	}
	return false
}

func NormalizeProfile(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if ValidProfile(value) {
		return value
	}
	return ProfileAuto
}

// ParamsFor selects an encode configuration for a quality profile, the
// client's viewport (physical pixels, 0 if unknown) and the measured link
// bandwidth in kilobits per second (0 if not measured yet).
func ParamsFor(profile string, viewport, kbps int) Params {
	var p Params
	switch NormalizeProfile(profile) {
	case ProfileHighFPS:
		p = Params{MaxDim: 960, Quality: 58, MaxFPS: 0}
	case ProfileBalanced:
		p = Params{MaxDim: 1440, Quality: 72, MaxFPS: 0}
	case ProfileSharp:
		p = Params{MaxDim: 2048, Quality: 82, MaxFPS: 0}
	case ProfileDataSaver:
		p = Params{MaxDim: 640, Quality: 42, MaxFPS: 10}
	default: // auto
		switch {
		case kbps <= 0:
			p = Params{MaxDim: 1280, Quality: 68, MaxFPS: 0}
		// Caps align with common 20 fps VNC source rates so frames are dropped
		// in a steady pattern (5 or 10 fps) instead of beating down to half.
		case kbps < 180:
			p = Params{MaxDim: 400, Quality: 32, MaxFPS: 5}
		case kbps < 400:
			p = Params{MaxDim: 480, Quality: 38, MaxFPS: 5}
		case kbps < 900:
			p = Params{MaxDim: 640, Quality: 48, MaxFPS: 10}
		case kbps < 2200:
			p = Params{MaxDim: 800, Quality: 56, MaxFPS: 0}
		case kbps < 5000:
			p = Params{MaxDim: 1080, Quality: 64, MaxFPS: 0}
		case kbps < 10000:
			p = Params{MaxDim: 1440, Quality: 72, MaxFPS: 0}
		default:
			p = Params{MaxDim: 1920, Quality: 80, MaxFPS: 0}
		}
	}
	if viewport > 0 {
		if viewport < 320 {
			viewport = 320
		}
		if p.MaxDim > viewport {
			p.MaxDim = viewport
		}
	}
	return p
}

// Dimensions returns the scaled dimensions preserving aspect ratio so that
// the longest edge is at most maxDim.
func Dimensions(width, height, maxDim int) (int, int) {
	if width <= 0 || height <= 0 {
		return width, height
	}
	if maxDim <= 0 || (width <= maxDim && height <= maxDim) {
		return width, height
	}
	if width >= height {
		nw := maxDim
		nh := height * maxDim / width
		if nh < 1 {
			nh = 1
		}
		return nw, nh
	}
	nh := maxDim
	nw := width * maxDim / height
	if nw < 1 {
		nw = 1
	}
	return nw, nh
}

// ScaleRGBA bilinearly resamples an RGBA image. When no scaling is needed the
// input slice is returned unchanged. The result has alpha set to 255.
func ScaleRGBA(src []byte, width, height, outW, outH int) []byte {
	if outW == width && outH == height {
		return src
	}
	dst := make([]byte, outW*outH*4)
	if width <= 0 || height <= 0 || outW <= 0 || outH <= 0 {
		return dst
	}
	x0s := make([]int, outW)
	x1s := make([]int, outW)
	xf := make([]float64, outW)
	for ox := 0; ox < outW; ox++ {
		sx := (float64(ox)+0.5)*float64(width)/float64(outW) - 0.5
		if sx < 0 {
			sx = 0
		}
		maxX := float64(width - 1)
		if sx > maxX {
			sx = maxX
		}
		x0 := int(sx)
		x1 := x0 + 1
		if x1 >= width {
			x1 = width - 1
		}
		x0s[ox], x1s[ox], xf[ox] = x0, x1, sx-float64(x0)
	}
	for oy := 0; oy < outH; oy++ {
		sy := (float64(oy)+0.5)*float64(height)/float64(outH) - 0.5
		if sy < 0 {
			sy = 0
		}
		maxY := float64(height - 1)
		if sy > maxY {
			sy = maxY
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= height {
			y1 = height - 1
		}
		fy := sy - float64(y0)
		row0 := y0 * width * 4
		row1 := y1 * width * 4
		outRow := oy * outW * 4
		for ox := 0; ox < outW; ox++ {
			i00 := row0 + x0s[ox]*4
			i10 := row0 + x1s[ox]*4
			i01 := row1 + x0s[ox]*4
			i11 := row1 + x1s[ox]*4
			fx := xf[ox]
			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy
			di := outRow + ox*4
			dst[di] = clampByte(w00*float64(src[i00]) + w10*float64(src[i10]) + w01*float64(src[i01]) + w11*float64(src[i11]))
			dst[di+1] = clampByte(w00*float64(src[i00+1]) + w10*float64(src[i10+1]) + w01*float64(src[i01+1]) + w11*float64(src[i11+1]))
			dst[di+2] = clampByte(w00*float64(src[i00+2]) + w10*float64(src[i10+2]) + w01*float64(src[i01+2]) + w11*float64(src[i11+2]))
			dst[di+3] = 255
		}
	}
	return dst
}

func clampByte(v float64) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(v + 0.5)
}
