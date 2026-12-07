package local

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
	_ "modernc.org/sqlite"
)

// Library represents one user-configured local media library root.
type Library struct {
	ID             string
	Name           string
	RootPath       string
	CollectionType string // "movies" | "tvshows" | "music" | "homevideos"
	LastScanAt     int64
}

// MediaItemRow represents one indexed movie, series, audio track, or photo/video item.
type MediaItemRow struct {
	ID          string
	LibraryID   string
	Path        string
	Kind        core.Kind
	Title       string
	SortTitle   string
	Year        int
	Genres      []string
	Overview    string
	PosterPath  string
	MTimeNs     int64
	Size        int64
	IsPlayed    bool
	IsFavorite  bool
	PositionSec float64
	DurationSec float64
}

// EpisodeRow represents one indexed episode belonging to a local series.
type EpisodeRow struct {
	ID          string
	SeriesID    string
	LibraryID   string
	Path        string
	SeasonNo    int
	EpisodeNo   int
	Title       string
	MTimeNs     int64
	Size        int64
	PositionSec float64
	DurationSec float64
}

// QueryOpts configures a paginated SQLite query against local media items.
type QueryOpts struct {
	LibraryID  string
	Genre      string
	Year       int
	FilterMode string // "" | "unplayed" | "played" | "favorite"
	Search     string
	SortBy     string // "title" | "year" | "recent"
	Offset     int
	Limit      int
}

// QueryResult holds a page of MediaItemRow plus total matching count.
type QueryResult struct {
	Items []MediaItemRow
	Total int
}

// ScanStats reports incremental scan results.
type ScanStats struct {
	ScannedFiles int
	Upserted     int
	Removed      int
}

// IndexDB manages the local SQLite media index using WAL mode with strict
// single-writer / multi-reader connection pool separation.
type IndexDB struct {
	path     string
	writerDB *sql.DB
	readerDB *sql.DB
}

// OpenIndex opens (or creates) the SQLite index database at dbPath with WAL mode,
// tuned PRAGMA settings, and separated writer (1 conn) / reader (N conns) pools.
func OpenIndex(dbPath string) (*IndexDB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}

	writerDSN := buildSQLiteDSN(dbPath, false)
	wdb, err := sql.Open("sqlite", writerDSN)
	if err != nil {
		return nil, err
	}
	wdb.SetMaxOpenConns(1)
	wdb.SetMaxIdleConns(1)
	wdb.SetConnMaxLifetime(0)

	if err := initSchema(wdb); err != nil {
		_ = wdb.Close()
		return nil, err
	}

	readerDSN := buildSQLiteDSN(dbPath, true)
	rdb, err := sql.Open("sqlite", readerDSN)
	if err != nil {
		_ = wdb.Close()
		return nil, err
	}
	readConns := max(2, runtime.NumCPU())
	rdb.SetMaxOpenConns(readConns)
	rdb.SetMaxIdleConns(2)
	rdb.SetConnMaxLifetime(0)

	return &IndexDB{
		path:     dbPath,
		writerDB: wdb,
		readerDB: rdb,
	}, nil
}

func buildSQLiteDSN(dbPath string, readOnly bool) string {
	p := filepath.ToSlash(dbPath)
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		p = "/" + p
	}
	u := url.URL{
		Scheme: "file",
		Path:   p,
	}
	q := url.Values{}
	if readOnly {
		q.Set("mode", "ro")
	} else {
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "synchronous(NORMAL)")
		q.Add("_pragma", "wal_autocheckpoint(1000)")
	}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", "temp_store(MEMORY)")
	q.Add("_pragma", "cache_size(-32000)")
	q.Add("_pragma", "mmap_size(134217728)")
	u.RawQuery = q.Encode()
	return u.String()
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS local_libraries (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			root_path TEXT NOT NULL UNIQUE,
			collection_type TEXT NOT NULL,
			last_scan_at INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS media_items (
			id TEXT PRIMARY KEY,
			library_id TEXT NOT NULL REFERENCES local_libraries(id) ON DELETE CASCADE,
			path TEXT NOT NULL UNIQUE,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			sort_title TEXT NOT NULL,
			year INTEGER NOT NULL DEFAULT 0,
			genres TEXT NOT NULL DEFAULT '',
			overview TEXT NOT NULL DEFAULT '',
			poster_path TEXT NOT NULL DEFAULT '',
			mtime_ns INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT 0,
			is_played INTEGER NOT NULL DEFAULT 0,
			is_favorite INTEGER NOT NULL DEFAULT 0,
			position_sec REAL NOT NULL DEFAULT 0,
			duration_sec REAL NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS media_episodes (
			id TEXT PRIMARY KEY,
			series_id TEXT NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
			library_id TEXT NOT NULL REFERENCES local_libraries(id) ON DELETE CASCADE,
			path TEXT NOT NULL UNIQUE,
			season_no INTEGER NOT NULL DEFAULT 1,
			episode_no INTEGER NOT NULL DEFAULT 1,
			title TEXT NOT NULL,
			mtime_ns INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT 0,
			position_sec REAL NOT NULL DEFAULT 0,
			duration_sec REAL NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_media_items_lib_kind ON media_items(library_id, kind);`,
		`CREATE INDEX IF NOT EXISTS idx_media_items_lib_sort ON media_items(library_id, sort_title);`,
		`CREATE INDEX IF NOT EXISTS idx_media_items_lib_year ON media_items(library_id, year);`,
		`CREATE INDEX IF NOT EXISTS idx_media_episodes_series ON media_episodes(series_id, season_no, episode_no);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// Close runs PRAGMA optimize and closes both reader and writer connection pools.
func (d *IndexDB) Close() error {
	if d == nil {
		return nil
	}
	if d.readerDB != nil {
		_ = d.readerDB.Close()
	}
	if d.writerDB != nil {
		_, _ = d.writerDB.Exec("PRAGMA optimize")
		return d.writerDB.Close()
	}
	return nil
}

// AddLibrary registers or updates a local media library root.
func (d *IndexDB) AddLibrary(ctx context.Context, name, rootPath, colType string) (Library, error) {
	cleanPath := filepath.Clean(rootPath)
	if name == "" {
		name = filepath.Base(cleanPath)
	}
	if colType == "" {
		colType = "movies"
	}
	id := hashID("lib:" + cleanPath)
	_, err := d.writerDB.ExecContext(ctx,
		`INSERT INTO local_libraries(id, name, root_path, collection_type, last_scan_at)
		 VALUES(?, ?, ?, ?, 0)
		 ON CONFLICT(root_path) DO UPDATE SET name=excluded.name, collection_type=excluded.collection_type`,
		id, name, cleanPath, colType,
	)
	if err != nil {
		return Library{}, err
	}
	return Library{ID: id, Name: name, RootPath: cleanPath, CollectionType: colType}, nil
}

// ListLibraries returns all configured local libraries.
func (d *IndexDB) ListLibraries(ctx context.Context) ([]Library, error) {
	rows, err := d.readerDB.QueryContext(ctx,
		`SELECT id, name, root_path, collection_type, last_scan_at FROM local_libraries ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Library
	for rows.Next() {
		var l Library
		if err := rows.Scan(&l.ID, &l.Name, &l.RootPath, &l.CollectionType, &l.LastScanAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// RemoveLibrary deletes a library and cascades its indexed items/episodes.
func (d *IndexDB) RemoveLibrary(ctx context.Context, libraryID string) error {
	_, err := d.writerDB.ExecContext(ctx, `DELETE FROM local_libraries WHERE id = ?`, libraryID)
	return err
}

type fileSig struct {
	id      string
	mtimeNs int64
	size    int64
}

// ScanLibrary performs an incremental two-phase scan: filesystem & offline NFO parsing
// run outside write locks, then changes are committed in 300-row batches on writerDB.
func (d *IndexDB) ScanLibrary(ctx context.Context, libraryID string) (ScanStats, error) {
	var lib Library
	err := d.readerDB.QueryRowContext(ctx,
		`SELECT id, name, root_path, collection_type, last_scan_at FROM local_libraries WHERE id = ?`,
		libraryID,
	).Scan(&lib.ID, &lib.Name, &lib.RootPath, &lib.CollectionType, &lib.LastScanAt)
	if err != nil {
		return ScanStats{}, err
	}

	existingItems := map[string]fileSig{}
	if rows, err := d.readerDB.QueryContext(ctx, `SELECT id, path, mtime_ns, size FROM media_items WHERE library_id = ?`, libraryID); err == nil {
		for rows.Next() {
			var p string
			var s fileSig
			if rows.Scan(&s.id, &p, &s.mtimeNs, &s.size) == nil {
				existingItems[p] = s
			}
		}
		rows.Close()
	}
	existingEps := map[string]fileSig{}
	if rows, err := d.readerDB.QueryContext(ctx, `SELECT id, path, mtime_ns, size FROM media_episodes WHERE library_id = ?`, libraryID); err == nil {
		for rows.Next() {
			var p string
			var s fileSig
			if rows.Scan(&s.id, &p, &s.mtimeNs, &s.size) == nil {
				existingEps[p] = s
			}
		}
		rows.Close()
	}

	nfoCache := map[string]*NFOInfo{}
	posterCache := map[string]string{}
	getNFO := func(dir string) *NFOInfo {
		if n, ok := nfoCache[dir]; ok {
			return n
		}
		n := ReadDirNFO(dir)
		nfoCache[dir] = n
		return n
	}
	getPoster := func(dir string) string {
		if p, ok := posterCache[dir]; ok {
			return p
		}
		p := DiscoverLocalPoster(dir)
		posterCache[dir] = p
		return p
	}

	var stats ScanStats
	var itemUpserts []MediaItemRow
	var epUpserts []EpisodeRow
	seenItems := map[string]bool{}
	seenEps := map[string]bool{}
	seenSeries := map[string]bool{}

	err = filepath.WalkDir(lib.RootPath, func(p string, de fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			if de.IsDir() && p != lib.RootPath {
				return filepath.SkipDir
			}
			return nil
		}
		if de.IsDir() {
			return nil
		}

		kind, ok := classifyFile(lib.CollectionType, name)
		if !ok {
			return nil
		}
		info, err := de.Info()
		if err != nil {
			return nil
		}
		stats.ScannedFiles++
		mtimeNs := info.ModTime().UnixNano()
		size := info.Size()
		dir := filepath.Dir(p)

		// TV episodes are grouped under their series folder.
		if lib.CollectionType == "tvshows" && kind == core.KindEpisode {
			seriesDir := dir
			if isSeasonDirName(filepath.Base(dir)) && dir != lib.RootPath {
				seriesDir = filepath.Dir(dir)
			}
			seriesTitle := filepath.Base(seriesDir)
			sName, sNo, eNo, parsed := ParseEpisodeInfo(name)
			if parsed && sName != "" && seriesDir == lib.RootPath {
				seriesTitle = sName
				seriesDir = filepath.Join(lib.RootPath, sName)
			}
			if !parsed {
				sNo = 1
				eNo = 1
			}
			seriesID := hashID("series:" + lib.ID + ":" + seriesDir)
			seenItems[seriesDir] = true
			if !seenSeries[seriesDir] {
				seenSeries[seriesDir] = true
				nfo := getNFO(seriesDir)
				poster := getPoster(seriesDir)
				title := seriesTitle
				var year int
				var genres []string
				var overview string
				if nfo != nil {
					if nfo.Title != "" {
						title = nfo.Title
					}
					year = nfo.Year
					genres = nfo.Genres
					overview = nfo.OverviewOrPlot()
					if nfo.Poster != "" {
						poster = nfo.Poster
					}
				}
				itemUpserts = append(itemUpserts, MediaItemRow{
					ID:         seriesID,
					LibraryID:  lib.ID,
					Path:       seriesDir,
					Kind:       core.KindSeries,
					Title:      title,
					SortTitle:  strings.ToLower(title),
					Year:       year,
					Genres:     genres,
					Overview:   overview,
					PosterPath: poster,
				})
			}

			seenEps[p] = true
			if prev, exists := existingEps[p]; exists && prev.mtimeNs == mtimeNs && prev.size == size {
				return nil
			}
			epTitle := strings.TrimSuffix(name, filepath.Ext(name))
			epUpserts = append(epUpserts, EpisodeRow{
				ID:        hashID("ep:" + p),
				SeriesID:  seriesID,
				LibraryID: lib.ID,
				Path:      p,
				SeasonNo:  sNo,
				EpisodeNo: eNo,
				Title:     epTitle,
				MTimeNs:   mtimeNs,
				Size:      size,
			})
			return nil
		}

		seenItems[p] = true
		if prev, exists := existingItems[p]; exists && prev.mtimeNs == mtimeNs && prev.size == size {
			return nil
		}

		title := strings.TrimSuffix(name, filepath.Ext(name))
		var year int
		var genres []string
		var overview string
		poster := ""
		if kind == core.KindImage {
			poster = p
		} else {
			poster = getPoster(dir)
			if nfo := getNFO(dir); nfo != nil {
				if nfo.Title != "" {
					title = nfo.Title
				}
				year = nfo.Year
				genres = nfo.Genres
				overview = nfo.OverviewOrPlot()
				if nfo.Poster != "" {
					poster = nfo.Poster
				}
			}
		}
		itemUpserts = append(itemUpserts, MediaItemRow{
			ID:         hashID("item:" + p),
			LibraryID:  lib.ID,
			Path:       p,
			Kind:       kind,
			Title:      title,
			SortTitle:  strings.ToLower(title),
			Year:       year,
			Genres:     genres,
			Overview:   overview,
			PosterPath: poster,
			MTimeNs:    mtimeNs,
			Size:       size,
		})
		return nil
	})
	if err != nil {
		return stats, err
	}

	now := time.Now().Unix()
	const batchSize = 300
	for i := 0; i < len(itemUpserts); i += batchSize {
		end := min(i+batchSize, len(itemUpserts))
		if err := d.upsertItemsBatch(ctx, itemUpserts[i:end], now); err != nil {
			return stats, err
		}
		stats.Upserted += end - i
	}
	for i := 0; i < len(epUpserts); i += batchSize {
		end := min(i+batchSize, len(epUpserts))
		if err := d.upsertEpisodesBatch(ctx, epUpserts[i:end]); err != nil {
			return stats, err
		}
		stats.Upserted += end - i
	}

	var staleItemIDs, staleEpIDs []string
	for p, s := range existingItems {
		if !seenItems[p] {
			staleItemIDs = append(staleItemIDs, s.id)
		}
	}
	for p, s := range existingEps {
		if !seenEps[p] {
			staleEpIDs = append(staleEpIDs, s.id)
		}
	}
	if len(staleItemIDs) > 0 || len(staleEpIDs) > 0 {
		if err := d.deleteStale(ctx, staleEpIDs, staleItemIDs); err != nil {
			return stats, err
		}
		stats.Removed = len(staleItemIDs) + len(staleEpIDs)
	}

	_, _ = d.writerDB.ExecContext(ctx, `UPDATE local_libraries SET last_scan_at = ? WHERE id = ?`, now, lib.ID)
	_, _ = d.writerDB.ExecContext(ctx, `PRAGMA optimize`)
	return stats, nil
}

func (d *IndexDB) upsertItemsBatch(ctx context.Context, rows []MediaItemRow, now int64) error {
	tx, err := d.writerDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO media_items(id, library_id, path, kind, title, sort_title, year, genres, overview, poster_path, mtime_ns, size, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			title=excluded.title,
			sort_title=excluded.sort_title,
			year=excluded.year,
			genres=excluded.genres,
			overview=excluded.overview,
			poster_path=excluded.poster_path,
			mtime_ns=excluded.mtime_ns,
			size=excluded.size,
			updated_at=excluded.updated_at
	`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx,
			r.ID, r.LibraryID, r.Path, kindToString(r.Kind), r.Title, r.SortTitle,
			r.Year, strings.Join(r.Genres, ","), r.Overview, r.PosterPath, r.MTimeNs, r.Size, now,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (d *IndexDB) upsertEpisodesBatch(ctx context.Context, rows []EpisodeRow) error {
	tx, err := d.writerDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO media_episodes(id, series_id, library_id, path, season_no, episode_no, title, mtime_ns, size)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			series_id=excluded.series_id,
			season_no=excluded.season_no,
			episode_no=excluded.episode_no,
			title=excluded.title,
			mtime_ns=excluded.mtime_ns,
			size=excluded.size
	`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx,
			r.ID, r.SeriesID, r.LibraryID, r.Path, r.SeasonNo, r.EpisodeNo, r.Title, r.MTimeNs, r.Size,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (d *IndexDB) deleteStale(ctx context.Context, epIDs, itemIDs []string) error {
	tx, err := d.writerDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, id := range epIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_episodes WHERE id = ?`, id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	for _, id := range itemIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_items WHERE id = ?`, id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// QueryItems queries indexed media items via the read-only pool.
func (d *IndexDB) QueryItems(ctx context.Context, opts QueryOpts) (QueryResult, error) {
	if opts.Limit <= 0 {
		opts.Limit = 80
	}
	var conds []string
	var args []any
	if opts.LibraryID != "" {
		conds = append(conds, "library_id = ?")
		args = append(args, opts.LibraryID)
	}
	if opts.Year > 0 {
		conds = append(conds, "year = ?")
		args = append(args, opts.Year)
	}
	if opts.Genre != "" {
		conds = append(conds, "(',' || genres || ',') LIKE ?")
		args = append(args, "%,"+opts.Genre+",%")
	}
	switch opts.FilterMode {
	case "unplayed":
		conds = append(conds, "is_played = 0")
	case "played":
		conds = append(conds, "is_played = 1")
	case "favorite":
		conds = append(conds, "is_favorite = 1")
	}
	if q := strings.TrimSpace(opts.Search); q != "" {
		conds = append(conds, "(title LIKE ? OR overview LIKE ?)")
		pat := "%" + q + "%"
		args = append(args, pat, pat)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := d.readerDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM media_items"+where, args...).Scan(&total); err != nil {
		return QueryResult{}, err
	}

	orderBy := "sort_title ASC"
	switch opts.SortBy {
	case "year":
		orderBy = "year DESC, sort_title ASC"
	case "recent":
		orderBy = "updated_at DESC, sort_title ASC"
	}

	qArgs := append(append([]any(nil), args...), opts.Limit, opts.Offset)
	rows, err := d.readerDB.QueryContext(ctx,
		`SELECT id, library_id, path, kind, title, sort_title, year, genres, overview, poster_path, mtime_ns, size, is_played, is_favorite, position_sec, duration_sec
		 FROM media_items`+where+` ORDER BY `+orderBy+` LIMIT ? OFFSET ?`,
		qArgs...,
	)
	if err != nil {
		return QueryResult{}, err
	}
	defer rows.Close()

	var items []MediaItemRow
	for rows.Next() {
		r, err := scanMediaItemRow(rows)
		if err != nil {
			return QueryResult{}, err
		}
		items = append(items, r)
	}
	return QueryResult{Items: items, Total: total}, rows.Err()
}

// GetItem fetches one indexed MediaItemRow by ID.
func (d *IndexDB) GetItem(ctx context.Context, id string) (MediaItemRow, error) {
	row := d.readerDB.QueryRowContext(ctx,
		`SELECT id, library_id, path, kind, title, sort_title, year, genres, overview, poster_path, mtime_ns, size, is_played, is_favorite, position_sec, duration_sec
		 FROM media_items WHERE id = ?`, id)
	return scanMediaItemRow(row)
}

// GetSeriesEpisodes returns all episodes of a series ordered by season and episode number.
func (d *IndexDB) GetSeriesEpisodes(ctx context.Context, seriesID string) ([]EpisodeRow, error) {
	rows, err := d.readerDB.QueryContext(ctx,
		`SELECT id, series_id, library_id, path, season_no, episode_no, title, mtime_ns, size, position_sec, duration_sec
		 FROM media_episodes WHERE series_id = ? ORDER BY season_no ASC, episode_no ASC, path ASC`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EpisodeRow
	for rows.Next() {
		var e EpisodeRow
		if err := rows.Scan(&e.ID, &e.SeriesID, &e.LibraryID, &e.Path, &e.SeasonNo, &e.EpisodeNo, &e.Title, &e.MTimeNs, &e.Size, &e.PositionSec, &e.DurationSec); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListGenres returns distinct sorted genres in libraryID (or across all libraries if empty).
func (d *IndexDB) ListGenres(ctx context.Context, libraryID string) ([]string, error) {
	q := `SELECT genres FROM media_items WHERE genres != ''`
	var args []any
	if libraryID != "" {
		q += ` AND library_id = ?`
		args = append(args, libraryID)
	}
	rows, err := d.readerDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var raw string
		if rows.Scan(&raw) == nil {
			for _, g := range strings.Split(raw, ",") {
				if g = strings.TrimSpace(g); g != "" {
					seen[g] = true
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for g := range seen {
		out = append(out, g)
	}
	sort.Strings(out)
	return out, rows.Err()
}

// ListYears returns distinct descending years > 0 in libraryID.
func (d *IndexDB) ListYears(ctx context.Context, libraryID string) ([]int, error) {
	q := `SELECT DISTINCT year FROM media_items WHERE year > 0`
	var args []any
	if libraryID != "" {
		q += ` AND library_id = ?`
		args = append(args, libraryID)
	}
	q += ` ORDER BY year DESC`
	rows, err := d.readerDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var y int
		if rows.Scan(&y) == nil {
			out = append(out, y)
		}
	}
	return out, rows.Err()
}

// SetPlayed updates is_played for an indexed item via writerDB.
func (d *IndexDB) SetPlayed(ctx context.Context, itemID string, played bool) error {
	val := 0
	if played {
		val = 1
	}
	_, err := d.writerDB.ExecContext(ctx, `UPDATE media_items SET is_played = ? WHERE id = ?`, val, itemID)
	return err
}

// SetFavorite updates is_favorite for an indexed item via writerDB.
func (d *IndexDB) SetFavorite(ctx context.Context, itemID string, fav bool) error {
	val := 0
	if fav {
		val = 1
	}
	_, err := d.writerDB.ExecContext(ctx, `UPDATE media_items SET is_favorite = ? WHERE id = ?`, val, itemID)
	return err
}

// ToCoreItem converts a MediaItemRow to core.Item for Velan UI & playback.
func (r MediaItemRow) ToCoreItem() core.Item {
	sub := ""
	if r.Year > 0 {
		sub = fmt.Sprintf("%d", r.Year)
	}
	if len(r.Genres) > 0 {
		if sub != "" {
			sub += " · "
		}
		sub += r.Genres[0]
	}
	return core.Item{
		Ref: core.ItemRef{
			Source: "localdb:" + r.LibraryID,
			Kind:   r.Kind,
			ID:     r.ID,
		},
		Title:    r.Title,
		Subtitle: sub,
		Poster:   r.PosterPath,
		Overview: r.Overview,
		Tags:     r.Genres,
		Playable: r.Kind != core.KindSeries && r.Kind != core.KindImage,
		Extra: map[string]string{
			"path": r.Path,
		},
	}
}

func (n *NFOInfo) OverviewOrPlot() string {
	if n == nil {
		return ""
	}
	return n.Plot
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMediaItemRow(s rowScanner) (MediaItemRow, error) {
	var r MediaItemRow
	var kindStr, genresStr string
	var playedInt, favInt int
	if err := s.Scan(
		&r.ID, &r.LibraryID, &r.Path, &kindStr, &r.Title, &r.SortTitle,
		&r.Year, &genresStr, &r.Overview, &r.PosterPath, &r.MTimeNs, &r.Size,
		&playedInt, &favInt, &r.PositionSec, &r.DurationSec,
	); err != nil {
		return MediaItemRow{}, err
	}
	r.Kind = stringToKind(kindStr)
	r.IsPlayed = playedInt != 0
	r.IsFavorite = favInt != 0
	if genresStr != "" {
		for _, g := range strings.Split(genresStr, ",") {
			if g = strings.TrimSpace(g); g != "" {
				r.Genres = append(r.Genres, g)
			}
		}
	}
	return r, nil
}

func classifyFile(colType, name string) (core.Kind, bool) {
	switch colType {
	case "tvshows":
		if IsVideoFile(name) {
			return core.KindEpisode, true
		}
	case "music":
		if IsAudioFile(name) {
			return core.KindAudio, true
		}
	case "homevideos":
		if IsImageFile(name) {
			return core.KindImage, true
		}
		if IsVideoFile(name) {
			return core.KindFile, true
		}
	default: // "movies"
		if IsVideoFile(name) {
			return core.KindMovie, true
		}
	}
	return core.KindFile, false
}

func kindToString(k core.Kind) string {
	switch k {
	case core.KindSeries:
		return "series"
	case core.KindMovie:
		return "movie"
	case core.KindSeason:
		return "season"
	case core.KindEpisode:
		return "episode"
	case core.KindAudio:
		return "audio"
	case core.KindImage:
		return "image"
	case core.KindFolder:
		return "folder"
	default:
		return "file"
	}
}

func stringToKind(s string) core.Kind {
	switch s {
	case "series":
		return core.KindSeries
	case "movie":
		return core.KindMovie
	case "season":
		return core.KindSeason
	case "episode":
		return core.KindEpisode
	case "audio":
		return core.KindAudio
	case "image":
		return core.KindImage
	case "folder":
		return core.KindFolder
	default:
		return core.KindFile
	}
}

func isSeasonDirName(name string) bool {
	ln := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(ln, "season") || strings.HasPrefix(ln, "s0") || strings.HasPrefix(ln, "s1") ||
		(strings.HasPrefix(ln, "第") && strings.HasSuffix(ln, "季")) || ln == "specials"
}

func hashID(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:8])
}
