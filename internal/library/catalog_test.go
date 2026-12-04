package library

import (
	"fmt"
	"slices"
	"testing"

	"trackferry/internal/store"
)

func TestCatalogIncludesAllCreditsAndAlbums(t *testing.T) {
	rows := []store.TrackRow{
		{ID: 1, Path: "duet", Title: "合唱", Artist: "陈奕迅 feat. 張學友", Album: "现场", AlbumID: "live", AddedMS: 6, Tagged: true},
		{ID: 2, Path: "solo", Title: "独唱", Artist: "陳奕迅", Album: "现场", AlbumID: "live", AddedMS: 8, Tagged: true},
		{ID: 3, Path: "single", Title: "单曲", Artist: "周杰伦", Album: "另一张", AlbumID: "single", AddedMS: 10, Tagged: true},
	}
	lib := &Library{idx: newIndex(rows)}
	artists := lib.CatalogArtists(1, "tracks")
	if artists.Total != 3 || artists.Items[0].Tracks != 2 || !slices.ContainsFunc(artists.Items, func(artist Artist) bool {
		return artist.Name == "張學友" && artist.Tracks == 1 && artist.Cover == ""
	}) || len(lib.ArtistTracks("張學友", 24)) != 1 {
		t.Fatalf("artists = %+v", artists)
	}
	byName := lib.CatalogArtists(1, "name")
	if byName.Items[1].Name != "張學友" || byName.Items[2].Name != "周杰伦" {
		t.Fatalf("artists by name = %+v", byName)
	}
	if albums := lib.CatalogAlbums(1, "added"); albums.Total != 2 || albums.Items[0].ID != "single" {
		t.Fatalf("albums by date = %+v", albums)
	}
	if albums := lib.CatalogAlbums(1, "tracks"); albums.Items[0].ID != "live" || albums.Items[0].Tracks != 2 {
		t.Fatalf("albums by tracks = %+v", albums)
	}
}

func TestCatalogPagesHaveStableOrder(t *testing.T) {
	const total = catalogPageSize + 3
	var rows []store.TrackRow
	for number := total; number > 0; number-- {
		id := fmt.Sprint(number)
		rows = append(rows, store.TrackRow{ID: int64(number), Path: id, AlbumID: id, Album: "Album " + id, Tagged: true})
	}
	lib := &Library{idx: newIndex(rows)}
	first := lib.CatalogAlbums(1, "name")
	last := lib.CatalogAlbums(999, "name")
	if first.Total != total || first.Pages != 2 || first.Page != 1 || len(first.Items) != catalogPageSize || last.Page != 2 || len(last.Items) != 3 {
		t.Fatalf("first = %+v, last = %+v", first, last)
	}
	for number, album := range append(first.Items, last.Items...) {
		if album.ID != fmt.Sprint(number+1) {
			t.Fatalf("album at position %d = %+v", number+1, album)
		}
	}
	empty := (&Library{idx: newIndex(nil)}).CatalogArtists(999, "name")
	if empty.Page != 1 || empty.Pages != 1 || empty.Total != 0 || empty.Items == nil {
		t.Fatalf("empty = %+v", empty)
	}
}
