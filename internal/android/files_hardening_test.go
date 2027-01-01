package android

import (
	"path"
	"strings"
	"testing"
)

func TestNormalizeSharedPathSpacesAndControlChars(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"/sdcard/My Files/photo 1.jpg", "/sdcard/My Files/photo 1.jpg", false},
		{"/storage/emulated/0/My Files/a b.txt", "/sdcard/My Files/a b.txt", false},
		{"/sdcard/folder with spaces/", "/sdcard/folder with spaces", false},
		{"/sdcard/trailing space ", "/sdcard/trailing space ", false},
		{" /sdcard/leading-space", "", true},
		{"/sdcard/leading-control\x01name", "", true},
		{"/sdcard/tab\tname", "", true},
		{"/sdcard/cr\rname", "", true},
		{"/sdcard/lf\nname", "", true},
		{"/sdcard/unit\x1fsep", "", true},
		{"/sdcard/nul\x00byte", "", true},
		{"/sdcard/..", "", true},
		{"/sdcard/", "/sdcard", false},
		{"/storage/emulated/0", "/sdcard", false},
		{"/storage/emulated/0/", "/sdcard", false},
	}
	for _, tc := range cases {
		got, err := NormalizeSharedPath(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("NormalizeSharedPath(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && got != tc.want {
			t.Errorf("NormalizeSharedPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseLSSpacesDotfilesAndSymlinks(t *testing.T) {
	out := "total 40\r\n" +
		"drwxrws--- 4 u0_a0 media_rw 3452 2026-12-25 09:23 My Folder\r\n" +
		"-rw-rw---- 1 u0_a0 media_rw 21902 2026-12-30 20:42 my photo.jpg\r\n" +
		"-rw-rw---- 1 u0_a0 media_rw 396 2026-11-19 10:05 .hidden\r\n" +
		"drwxrwx--- 2 u0_a0 media_rw 3452 2026-12-25 09:23 .hidden dir\r\n" +
		"lrwxrwxrwx 1 root root 21 2026-12-25 09:23 my link -> /storage/self/primary\r\n" +
		"-rw-rw---- 1 u0_a0 media_rw 10 2026-12-30 20:42 report -> final.txt\r\n" +
		"-rw-rw---- 1 u0_a0 media_rw 11 2026-12-30 20:42:01 timed.txt\r\n" +
		"lrwxrwxrwx 1 root root 9 2026-12-30 20:42 dashed -> target -> second\r\n" +
		"-r-------- 1 u0_a0 media_rw 0 2026-12-30 20:42 unreadable\r\n" +
		"not a valid ls line\r\n" +
		"drwxrws--- 4 u0_a0 media_rw 3452 2026-12-25 09:23 .\r\n" +
		"drwxrws--- 4 u0_a0 media_rw 3452 2026-12-25 09:23 ..\r\n"

	entries := ParseLS(out, "/sdcard")
	wantNames := map[string]struct {
		dir  bool
		size int64
	}{
		"My Folder":           {true, 3452},
		".hidden dir":         {true, 3452},
		".hidden":             {false, 396},
		"dashed":              {false, 9},
		"my link":             {false, 21},
		"my photo.jpg":        {false, 21902},
		"report -> final.txt": {false, 10},
		"timed.txt":           {false, 11},
		"unreadable":          {false, 0},
	}
	if len(entries) != len(wantNames) {
		t.Fatalf("got %d entries, want %d: %+v", len(entries), len(wantNames), entries)
	}
	for _, e := range entries {
		want, ok := wantNames[e.Name]
		if !ok {
			t.Errorf("unexpected entry %+v", e)
			continue
		}
		if e.IsDir != want.dir || e.Size != want.size {
			t.Errorf("entry %q = dir:%v size:%d, want dir:%v size:%d", e.Name, e.IsDir, e.Size, want.dir, want.size)
		}
		if wantPath := path.Join("/sdcard", e.Name); e.Path != wantPath {
			t.Errorf("entry %q path = %q, want %q", e.Name, e.Path, wantPath)
		}
	}
	for _, e := range entries {
		if e.Name == "My Folder" || e.Name == ".hidden dir" {
			if e.Modified != "2026-12-25 09:23" {
				t.Errorf("dir %q modified = %q", e.Name, e.Modified)
			}
		}
		if e.Name == "timed.txt" && e.Modified != "2026-12-30 20:42" {
			t.Errorf("timed.txt modified = %q", e.Modified)
		}
	}
	// Directories sort before files, then case-insensitively by name.
	for i := 1; i < len(entries); i++ {
		prev, cur := entries[i-1], entries[i]
		if prev.IsDir != cur.IsDir {
			if !prev.IsDir {
				t.Fatalf("files sorted before directories: %+v", entries)
			}
			continue
		}
		if strings.ToLower(prev.Name) > strings.ToLower(cur.Name) {
			t.Fatalf("entries not sorted at %d: %q before %q", i, prev.Name, cur.Name)
		}
	}
	// Sanity check that the expected order matches ParseLS' contract.
	wantOrder := []string{".hidden dir", "My Folder", ".hidden", "dashed", "my link", "my photo.jpg", "report -> final.txt", "timed.txt", "unreadable"}
	gotOrder := make([]string, len(entries))
	for i, e := range entries {
		gotOrder[i] = e.Name
	}
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("got %d entries, want %d", len(gotOrder), len(wantOrder))
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("entry order = %v, want %v", gotOrder, wantOrder)
		}
	}
}
