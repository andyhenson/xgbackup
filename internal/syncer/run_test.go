package syncer

import "testing"

func TestDestFor(t *testing.T) {
	one, err := DestFor([]string{`/docs`}, `/docs`)
	if err != nil || one != "/drop" {
		t.Fatalf("one %s %v", one, err)
	}
	got, err := DestFor([]string{`/docs`, `/photos`}, `/photos`)
	if err != nil || got != "/drop/photos" {
		t.Fatalf("many %s %v", got, err)
	}
	if _, err := DestFor([]string{`/a/docs`, `/b/docs`}, `/a/docs`); err == nil {
		t.Fatal("expected duplicate folder name")
	}
}
