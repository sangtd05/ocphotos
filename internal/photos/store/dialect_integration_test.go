package store

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func resetDialectDB(t *testing.T, db *sqlDB) {
	t.Helper()
	stmts := []string{
		"DELETE FROM album_assets",
		"DELETE FROM asset_tags",
		"DELETE FROM albums",
		"DELETE FROM assets",
		"DELETE FROM geocode",
		"DELETE FROM owner_settings",
	}
	if db.kind == dialectMySQL {
		stmts = append([]string{"SET FOREIGN_KEY_CHECKS=0"}, stmts...)
		stmts = append(stmts, "SET FOREIGN_KEY_CHECKS=1")
	}
	for _, q := range stmts {
		if _, err := db.Raw().Exec(q); err != nil {
			t.Fatalf("reset %q: %v", q, err)
		}
	}
}

func TestDialectStores(t *testing.T) {
	urls := dialectTestURLs()
	if len(urls) == 0 {
		t.Skip("set OCPHOTOS_TEST_MYSQL / OCPHOTOS_TEST_POSTGRES to run")
	}
	for name, url := range urls {
		t.Run(name, func(t *testing.T) {
			st, err := OpenURL(url)
			if err != nil {
				t.Fatalf("OpenURL: %v", err)
			}
			defer func() { _ = st.Close() }()
			resetDialectDB(t, st.db)
			ctx := context.Background()
			now := time.Unix(1798600000, 0).UTC()

			path := "/dav/spaces/s1$sp/Photos/Trip/a.jpg"
			id, changed, err := st.UpsertInSpace(ctx, "alice", path, "etag1", "a.jpg", "image", now, 1000, Space{ID: "s1$sp", Name: "Personal", Type: "personal"})
			if err != nil || !changed || id == 0 {
				t.Fatalf("upsert: id=%d changed=%v err=%v", id, changed, err)
			}
			id2, changed2, err := st.UpsertInSpace(ctx, "alice", "/dav/spaces/s1$sp/Photos/Trip/b.jpg", "etag2", "b.jpg", "image", now.Add(time.Hour), 2000, Space{ID: "s1$sp", Name: "Personal", Type: "personal"})
			if err != nil || !changed2 || id2 == 0 || id2 == id {
				t.Fatalf("upsert2: id=%d changed=%v err=%v", id2, changed2, err)
			}
			_, changed, err = st.UpsertInSpace(ctx, "alice", path, "etag1", "a.jpg", "image", now, 1000, Space{ID: "s1$sp", Name: "Personal", Type: "personal"})
			if err != nil || changed {
				t.Fatalf("upsert same: changed=%v err=%v", changed, err)
			}

			page, err := st.AssetsPage(ctx, "alice", 1<<62, 1<<62, 10, false, false, "", "")
			if err != nil || len(page) != 2 {
				t.Fatalf("page: %d err=%v", len(page), err)
			}
			found, err := st.AssetsPage(ctx, "alice", 1<<62, 1<<62, 10, false, false, "a.jpg", "")
			if err != nil || len(found) != 1 {
				t.Fatalf("search: %d err=%v", len(found), err)
			}
			if _, err := st.AssetByID(ctx, "alice", id); err != nil {
				t.Fatalf("by id: %v", err)
			}
			if _, err := st.AssetByID(ctx, "bob", id); err != sql.ErrNoRows {
				t.Fatalf("idor: %v", err)
			}

			lat, lon := 21.0, 105.8
			if err := st.SaveExif(ctx, id, ExifResult{TakenAt: &now, Width: 10, Height: 20, Camera: "Cam", Lat: &lat, Lon: &lon}); err != nil {
				t.Fatalf("exif: %v", err)
			}
			if err := st.SetFavorite(ctx, "alice", id, true); err != nil {
				t.Fatalf("fav: %v", err)
			}
			if err := st.SetArchived(ctx, "alice", id2, true); err != nil {
				t.Fatalf("archive: %v", err)
			}

			album, err := st.CreateAlbum(ctx, "alice", "Trip")
			if err != nil || album == 0 {
				t.Fatalf("album: %d err=%v", album, err)
			}
			if err := st.AddToAlbum(ctx, "alice", album, []int64{id, id2, id}); err != nil {
				t.Fatalf("add album: %v", err)
			}
			if err := st.AddToAlbum(ctx, "bob", album, []int64{id}); err != sql.ErrNoRows {
				t.Fatalf("album idor: %v", err)
			}
			albums, err := st.ListAlbums(ctx, "alice")
			if err != nil || len(albums) != 1 || albums[0].Count != 2 {
				t.Fatalf("albums: %+v err=%v", albums, err)
			}
			if err := st.RenameAlbum(ctx, "alice", album, "Trip 2026"); err != nil {
				t.Fatalf("rename: %v", err)
			}
			if err := st.RemoveFromAlbum(ctx, "alice", album, id); err != nil {
				t.Fatalf("remove from album: %v", err)
			}

			if err := st.AddTag(ctx, "alice", id, "beach"); err != nil {
				t.Fatalf("tag: %v", err)
			}
			if err := st.AddTag(ctx, "alice", id, "beach"); err != nil {
				t.Fatalf("tag dup: %v", err)
			}
			tags, err := st.AssetTags(ctx, "alice", id)
			if err != nil || len(tags) != 1 {
				t.Fatalf("asset tags: %v %v", tags, err)
			}
			if err := st.RemoveTag(ctx, "alice", id, "beach"); err != nil {
				t.Fatalf("untag: %v", err)
			}

			if err := st.SaveGeocode(ctx, 21.0, 105.8, "Hanoi"); err != nil {
				t.Fatalf("geocode: %v", err)
			}
			if err := st.SaveGeocode(ctx, 21.0, 105.8, "Hanoi VN"); err != nil {
				t.Fatalf("geocode2: %v", err)
			}
			name, ok, err := st.GetGeocode(ctx, 21.0, 105.8)
			if err != nil || !ok || name != "Hanoi VN" {
				t.Fatalf("geocode read: %q %v %v", name, ok, err)
			}
			places, err := st.PlaceClusters(ctx, "alice", 2)
			if err != nil || len(places) != 1 {
				t.Fatalf("places: %+v err=%v", places, err)
			}

			if _, err := st.SetScanRoot(ctx, "alice", "Photos"); err != nil {
				t.Fatalf("scan root: %v", err)
			}
			if _, err := st.SetScanRoots(ctx, "alice", []string{"Photos", "Camera"}); err != nil {
				t.Fatalf("scan roots: %v", err)
			}
			if _, err := st.SetIgnoredFolders(ctx, "alice", []string{"Photos/Tmp"}); err != nil {
				t.Fatalf("ignored: %v", err)
			}
			if err := st.MarkScanned(ctx, "alice", now); err != nil {
				t.Fatalf("mark scanned: %v", err)
			}
			roots, ignored, err := st.ScanRootsFor(ctx, "alice", "Fotos")
			if err != nil || len(roots) != 2 || len(ignored) != 1 {
				t.Fatalf("roots=%v ignored=%v err=%v", roots, ignored, err)
			}

			subs, err := st.Subfolders(ctx, "alice", "/dav/spaces/s1$sp/Photos/")
			if err != nil || len(subs) != 1 || subs[0].Name != "Trip" || subs[0].Count != 2 {
				t.Fatalf("subfolders: %+v err=%v", subs, err)
			}
			direct, err := st.FolderAssets(ctx, "alice", "/dav/spaces/s1$sp/Photos/Trip/")
			if err != nil || len(direct) != 2 {
				t.Fatalf("folder assets: %d err=%v", len(direct), err)
			}

			cal, err := st.Calendar(ctx, "alice", time.UTC)
			if err != nil || len(cal) != 1 {
				t.Fatalf("calendar: %+v err=%v", cal, err)
			}
			nowUTC := time.Unix(1798600000, 0).UTC()
			day, err := st.OnThisDay(ctx, "alice", nowUTC.AddDate(2, 0, 0), 0)
			if err != nil || len(day) != 2 {
				t.Fatalf("onthisday: %d err=%v", len(day), err)
			}
			month, err := st.OnThisMonth(ctx, "alice", nowUTC.AddDate(3, 0, 0), 10)
			if err != nil || len(month) != 2 {
				t.Fatalf("onthismonth: %d err=%v", len(month), err)
			}

			stats, err := st.Stats(ctx, "alice")
			if err != nil {
				t.Fatalf("stats: %+v err=%v", stats, err)
			}
			if n, ok := stats["assets"].(int64); !ok || n != 2 {
				t.Fatalf("stats assets: %+v", stats)
			}
			if _, err := st.SoftDeleteExcept(ctx, "alice", "/dav/spaces/s1$sp/Photos/Trip/", map[string]bool{"etag1": true}); err != nil {
				t.Fatalf("soft delete: %v", err)
			}
			page, err = st.AssetsPage(ctx, "alice", 1<<62, 1<<62, 10, false, false, "", "")
			if err != nil || len(page) != 1 {
				t.Fatalf("after soft delete: %d err=%v", len(page), err)
			}

			if _, err := st.db.Raw().Exec("DELETE FROM owner_settings"); err != nil {
				t.Fatalf("clear owner settings: %v", err)
			}
			if err := st.MarkScanned(ctx, "alice", time.Unix(1798612737, 0)); err != nil {
				t.Fatalf("set last scan: %v", err)
			}
			gotSettings, err := st.OwnerSettings(ctx, "alice")
			if err != nil || gotSettings.LastScanAt == nil || *gotSettings.LastScanAt != 1798612737 || len(gotSettings.ScanRoots) != 0 {
				t.Fatalf("owner settings with NULL lists: %+v err=%v", gotSettings, err)
			}
		})
	}
}
