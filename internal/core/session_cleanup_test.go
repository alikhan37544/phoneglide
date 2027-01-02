package core

import (
	"testing"
	"time"

	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/model"
)

func TestPruneSessionsDedupesEndedAndCapsHistory(t *testing.T) {
	base := time.Now()
	sessions := map[string]*sessionEntry{}
	add := func(id, pkg, state string, age time.Duration) {
		sessions[id] = &sessionEntry{session: model.Session{
			ID:        id,
			DeviceID:  "android:192.168.1.18:5555",
			Driver:    model.DriverAndroid,
			Kind:      model.KindApp,
			Package:   pkg,
			State:     state,
			CreatedAt: base.Add(-age),
		}}
	}
	add("active", "com.whatsapp", model.SessionRunning, 0)
	add("ended-old", "com.whatsapp", model.SessionExited, 3*time.Minute)
	add("ended-new", "com.whatsapp", model.SessionExited, time.Minute)
	add("spotify-ended", "com.spotify.music", model.SessionExited, 2*time.Minute)
	for i := 0; i < maxEndedSessions+5; i++ {
		add("extra-"+string(rune('a'+i)), "com.app."+string(rune('a'+i)), model.SessionExited, time.Duration(10+i)*time.Minute)
	}

	c := &Core{sessions: sessions}
	c.mu.Lock()
	c.pruneSessionsLocked()
	c.mu.Unlock()

	if _, ok := c.sessions["active"]; !ok {
		t.Fatal("active session was pruned")
	}
	if _, ok := c.sessions["ended-old"]; ok {
		t.Fatal("older duplicate ended session should be removed")
	}
	if _, ok := c.sessions["ended-new"]; ok {
		t.Fatal("ended session for a package with a newer active session should be removed")
	}
	if _, ok := c.sessions["spotify-ended"]; !ok {
		t.Fatal("newest unique ended session was pruned")
	}
	ended := 0
	for _, e := range c.sessions {
		if e.session.State == model.SessionExited || e.session.State == model.SessionError {
			ended++
		}
	}
	if ended > maxEndedSessions {
		t.Fatalf("ended sessions = %d, want <= %d", ended, maxEndedSessions)
	}
	if len(c.sessions) > maxSessionsTotal {
		t.Fatalf("total sessions = %d, want <= %d", len(c.sessions), maxSessionsTotal)
	}

	removed := c.DismissEndedSessions()
	if removed != ended {
		t.Fatalf("DismissEndedSessions removed %d, want %d", removed, ended)
	}
	if _, ok := c.sessions["active"]; !ok {
		t.Fatal("dismissing ended sessions removed the active one")
	}
}

func TestRefreshRememberedDedupesPhoneThatChangedIP(t *testing.T) {
	dir := t.TempDir()
	c := testCoreWithStores(t, dir, nil)
	if err := c.remembered.Save([]connect.SavedDevice{
		{Driver: model.DriverAndroid, ID: "android:192.168.1.6", Name: "V2561", Host: "192.168.1.6", Address: "192.168.1.6:5555", LastSeen: time.Unix(100, 0).UTC()},
		{Driver: model.DriverAndroid, ID: "android:192.168.1.18", Name: "V2561", Host: "192.168.1.18", Address: "192.168.1.18:5555", LastSeen: time.Unix(200, 0).UTC()},
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.addSaved("192.168.1.6:5555"); err != nil {
		t.Fatal(err)
	}
	if err := c.addSaved("192.168.1.18:5555"); err != nil {
		t.Fatal(err)
	}
	dev := model.Device{
		ID: "android:192.168.1.18:5555", Driver: model.DriverAndroid, Name: "V2561",
		Transport: model.TransportWiFi, State: model.StateOnline,
		Address: "192.168.1.18:5555", Serial: "192.168.1.18:5555",
	}
	c.refreshRememberedObserved([]model.Device{dev})
	list := c.rememberedDevices()
	if len(list) != 1 || list[0].Address != "192.168.1.18:5555" || list[0].Name != "V2561" {
		t.Fatalf("remembered after IP change = %#v, want single V2561 at new address", list)
	}
	saved := c.savedList()
	if len(saved) != 1 || saved[0] != "192.168.1.18:5555" {
		t.Fatalf("saved endpoints after IP change = %v, want only new endpoint", saved)
	}
}
