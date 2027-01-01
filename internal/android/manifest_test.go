package android

import "testing"

func TestActivityUsesFixedOrientation(t *testing.T) {
	activities := []manifestActivity{
		{name: "com.example.app.HomeActivity"},
		{name: ".SplashActivity", orientation: "portrait"},
		{name: ".MainActivity", orientation: "unspecified"},
	}
	if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.SplashActivity") {
		t.Fatal("portrait activity should be fixed orientation")
	}
	if activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.MainActivity") {
		t.Fatal("unspecified activity should remain flexible")
	}
	if activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/com.example.app.MainActivity") {
		t.Fatal("explicit flexible activity should not be overridden by another activity")
	}
}

func TestActivityUsesFixedOrientationNoResolverFallback(t *testing.T) {
	activities := []manifestActivity{
		{name: ".Other", orientation: "landscape", launcher: true},
	}
	if !activityUsesFixedOrientation(activities, "com.example.app", "") {
		t.Fatal("fallback should detect launcher fixed orientation when resolver failed")
	}
	activities = append(activities, manifestActivity{name: ".NonLauncher", orientation: "landscape"})
	activities[0].launcher = false
	if activityUsesFixedOrientation(activities, "com.example.app", "") {
		t.Fatal("fallback must not use a non-launcher activity orientation")
	}
}

func TestActivityAliasInheritsTargetOrientation(t *testing.T) {
	activities := []manifestActivity{
		{name: ".Main", orientation: "portrait"},
		{name: ".Home", target: ".Main"},
	}
	if !activityUsesFixedOrientation(activities, "com.example.app", "com.example.app/.Home") {
		t.Fatal("launcher alias should inherit the target activity's fixed orientation")
	}
}

func TestIsFixedScreenOrientation(t *testing.T) {
	fixed := []string{"portrait", "landscape", "userPortrait", "sensorLandscape", "reversePortrait", "nosensor", "locked"}
	for _, v := range fixed {
		if !isFixedScreenOrientation(v) {
			t.Errorf("%q should be fixed", v)
		}
	}
	flexible := []string{"", "unspecified", "user", "behind", "sensor", "fullSensor", "fullUser"}
	for _, v := range flexible {
		if isFixedScreenOrientation(v) {
			t.Errorf("%q should be flexible", v)
		}
	}
}

func TestOrientationFromEnum(t *testing.T) {
	cases := map[int32]string{
		-1: "unspecified",
		0:  "landscape",
		1:  "portrait",
		6:  "sensorLandscape",
		7:  "sensorPortrait",
		8:  "reverseLandscape",
		9:  "reversePortrait",
		11: "userLandscape",
		12: "userPortrait",
	}
	for in, want := range cases {
		if got := orientationFromEnum(in); got != want {
			t.Errorf("orientationFromEnum(%d) = %q, want %q", in, got, want)
		}
	}
}
