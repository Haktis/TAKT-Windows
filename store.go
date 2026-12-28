package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	_ "modernc.org/sqlite"
	"strings"
	"time"
)

type Store struct{ *sql.DB }

func database(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
    PRAGMA busy_timeout=5000;
    PRAGMA foreign_keys=ON;
    PRAGMA journal_mode=WAL;
    CREATE TABLE IF NOT EXISTS sources(hash TEXT PRIMARY KEY, source BLOB NOT NULL);
    CREATE TABLE IF NOT EXISTS history(key TEXT PRIMARY KEY, hash TEXT REFERENCES sources(hash), updated INTEGER NOT NULL, item BLOB NOT NULL);
    CREATE INDEX IF NOT EXISTS recent ON history(updated DESC);
    CREATE TABLE IF NOT EXISTS routing(id TEXT PRIMARY KEY, search TEXT NOT NULL, download TEXT NOT NULL, last TEXT NOT NULL);
    CREATE TABLE IF NOT EXISTS preferences(key TEXT PRIMARY KEY, value BLOB NOT NULL);
    `)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (d *Store) save(item Item, source *Source) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if source != nil {
		b, err := json.Marshal(source)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO sources VALUES(?,?) ON CONFLICT(hash) DO UPDATE SET source=excluded.source", source.Hash, b); err != nil {
			return err
		}
	}
	item.Updated = time.Now().UnixMilli()
	b, err := json.Marshal(item)
	if err != nil {
		return err
	}
	if source != nil {
		_, err = tx.Exec("INSERT INTO history VALUES(?,?,?,?) ON CONFLICT(key) DO UPDATE SET updated=excluded.updated,item=excluded.item", item.Key, source.Hash, item.Updated, b)
	} else {
		_, err = tx.Exec("UPDATE history SET updated=?,item=? WHERE key=?", item.Updated, b, item.Key)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (d *Store) get(key string) (item Item, source Source, err error) {
	var b, c []byte
	err = d.QueryRow("SELECT item,source FROM history JOIN sources USING(hash) WHERE key=?", key).Scan(&b, &c)
	if err != nil {
		return
	}
	if err = json.Unmarshal(b, &item); err == nil {
		err = json.Unmarshal(c, &source)
	}
	return
}

// The file inspector needs the saved track list without the torrent metainfo.
func (d *Store) imports(key string) []Track {
	var data []byte
	var prev struct{ Attachments []Track }
	if d.QueryRow("SELECT item FROM history WHERE key=?", key).Scan(&data) != nil || json.Unmarshal(data, &prev) != nil {
		return nil
	}
	return prev.Attachments
}
func (d *Store) list() ([]Item, error) {
	items := []Item{}
	rows, err := d.Query("SELECT item FROM history ORDER BY updated DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		var v Item
		if err = json.Unmarshal(b, &v); err != nil {
			return nil, err
		}
		// Keep only the next episode in the summary, even for large season packs.
		if next, ok := adjacent(v.Files, v.File, 1); ok {
			v.Files = []File{next}
		} else {
			v.Files = nil
		}
		items = append(items, v)
	}
	return items, rows.Err()
}
func (d *Store) prefs(key string) Preferences {
	p := defaults()
	var b []byte
	if d.QueryRow("SELECT value FROM preferences WHERE key=''").Scan(&b) == nil {
		json.Unmarshal(b, &p)
	}
	if key != "" && d.QueryRow("SELECT value FROM preferences WHERE key=?", key).Scan(&b) == nil {
		var v Preferences
		if json.Unmarshal(b, &v) == nil {
			p.Audio = v.Audio
			p.Group = v.Group
			p.Dub = v.Dub
			p.Sub = v.Sub
		}
	}
	return p
}
func validPhosphor(s string) bool {
	if id, ok := strings.CutPrefix(s, "desktop/"); ok {
		return themeKey.MatchString(id)
	}
	_, ok := stocks[s]
	return s == "" || ok
}
func (d *Store) setPrefs(key string, p Preferences) error {
	if !oneOf(p.Design, "classic", "projector") || !oneOf(p.UIMode, "", "minimal", "ballistic") ||
		p.UIScale < 60 || p.UIScale > 110 || p.UIScale%5 != 0 ||
		p.Curvature < 25 || p.Curvature > 135 || p.Curvature%5 != 0 {
		return errors.New("Check the interface mode, scale and curvature")
	}
	if len(key) > 128 || len(p.Audio) > 64 || len(p.Dub) > 128 || len(p.Group) > 128 || len(p.Sub) > 64 ||
		!validPhosphor(p.Phosphor) ||
		!oneOf(p.Scale, "Fit", "Trim", "Fill") || !oneOf(p.Compressor, "Off", "Gentle", "Night") ||
		!oneOf(p.Language, "en", "ru") || !oneOf(p.Resolution, "", "720", "1080", "2160") {
		return errors.New("Check the player and language settings")
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = d.Exec("INSERT OR REPLACE INTO preferences VALUES(?,?)", key, b)
	return err
}
func oneOf(s string, options ...string) bool {
	for _, v := range options {
		if v == s {
			return true
		}
	}
	return false
}
