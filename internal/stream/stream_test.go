package stream

import "testing"

func TestParamsForAutoAdaptsQualityNotResolution(t *testing.T) {
	slow := ParamsFor(ProfileAuto, 0, 120)
	fast := ParamsFor(ProfileAuto, 0, 20000)
	if slow.Quality >= fast.Quality {
		t.Fatalf("auto quality did not scale with bandwidth: slow=%+v fast=%+v", slow, fast)
	}
	if slow.MaxDim != fast.MaxDim || slow.MaxFPS != 0 || fast.MaxFPS != 0 {
		t.Fatalf("auto should keep resolution/fps stable: slow=%+v fast=%+v", slow, fast)
	}
}

func TestParamsForViewportCapsResolution(t *testing.T) {
	p := ParamsFor(ProfileSharp, 700, 50000)
	if p.MaxDim != 700 {
		t.Fatalf("viewport cap = %d, want 700", p.MaxDim)
	}
	if tiny := ParamsFor(ProfileAuto, 100, 50000); tiny.MaxDim != 320 {
		t.Fatalf("minimum viewport cap = %d, want 320", tiny.MaxDim)
	}
}

func TestParamsForProfiles(t *testing.T) {
	hi := ParamsFor(ProfileHighFPS, 0, 500)
	data := ParamsFor(ProfileDataSaver, 0, 50000)
	if hi.MaxFPS != 0 || data.MaxFPS <= 0 || data.MaxDim >= hi.MaxDim {
		t.Fatalf("unexpected profile params: high=%+v data=%+v", hi, data)
	}
	if auto := ParamsFor(ProfileAuto, 900, 500); auto.MaxDim != 900 {
		t.Fatalf("auto should fill viewport: %+v", auto)
	}
	if NormalizeProfile("bogus") != ProfileAuto || !ValidProfile("high_fps") {
		t.Fatal("profile validation mismatch")
	}
}

func TestDimensions(t *testing.T) {
	w, h := Dimensions(1125, 2436, 720)
	if h != 720 || w != 332 {
		t.Fatalf("portrait dims = %dx%d, want 332x720", w, h)
	}
	w, h = Dimensions(2436, 1125, 720)
	if w != 720 || h != 332 {
		t.Fatalf("landscape dims = %dx%d, want 720x332", w, h)
	}
	if w, h = Dimensions(100, 200, 0); w != 100 || h != 200 {
		t.Fatalf("unbounded dims = %dx%d", w, h)
	}
}

func TestScaleRGBA(t *testing.T) {
	src := []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
		0, 0, 255, 255, 255, 255, 255, 255,
	}
	dst := ScaleRGBA(src, 2, 2, 1, 1)
	if len(dst) != 4 {
		t.Fatalf("len = %d", len(dst))
	}
	if dst[0] < 120 || dst[0] > 140 || dst[1] < 120 || dst[1] > 140 || dst[2] < 120 || dst[2] > 140 || dst[3] != 255 {
		t.Fatalf("unexpected average pixel: %v", dst)
	}
	if got := ScaleRGBA(src, 2, 2, 2, 2); &got[0] != &src[0] {
		t.Fatal("same-size scale should return the input slice")
	}
}
