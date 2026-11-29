package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSaveKeepsSeriesKeysAfterPruneCutoff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-90 * 24 * time.Hour)
	seriesKeys := []string{
		"moe:m:/manga/2332-moi-quan-he-tua-tro-choi",
		"md:m:1a653584-126f-4775-9af8-e06e250ad829",
		"ct:m:4760",
		"docln:s:51234",
	}
	for _, k := range seriesKeys {
		s.Mark(k, old)
	}
	chapterKey := "moe:c:/manga/2332-moi-quan-he-tua-tro-choi/chapters/3"
	s.Mark(chapterKey, old)
	s.MarkAnnounced("Some Title|c3", old)

	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	for _, k := range seriesKeys {
		if !s.Seen(k) {
			t.Errorf("series key %q bị prune mất", k)
		}
	}
	if s.Seen(chapterKey) {
		t.Error("chapter key cũ phải bị prune")
	}
	if s.AnnouncedWithin("Some Title|c3", 100*24*time.Hour) {
		t.Error("announced key cũ phải bị prune")
	}
}
