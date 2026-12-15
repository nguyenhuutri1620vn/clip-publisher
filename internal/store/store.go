// Package store keeps the app's state in a local SQLite file.
package store

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaV1 string

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (and migrates) the database at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if v < 1 {
		if _, err := s.db.Exec(schemaV1); err != nil {
			return fmt.Errorf("migrate v1: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 1"); err != nil {
			return err
		}
		v = 1
	}
	if v < 2 {
		// v2: remember the process group of a running job so a crash can be cleaned up.
		if _, err := s.db.Exec("ALTER TABLE jobs ADD COLUMN pid INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("migrate v2: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 2"); err != nil {
			return err
		}
	}
	if v < 3 {
		// v3: when the heavy files of a video were last cleaned up ("" = never / rendered since).
		if _, err := s.db.Exec("ALTER TABLE videos ADD COLUMN cleaned_at TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("migrate v3: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 3"); err != nil {
			return err
		}
	}
	if v < 4 {
		// v4: what the ffprobe check of a finished render found, one warning per line ("" = fine).
		if _, err := s.db.Exec("ALTER TABLE renders ADD COLUMN checks TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("migrate v4: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 4"); err != nil {
			return err
		}
	}
	if v < 5 {
		// v5: the music (file name, "" = none) and music volume a render was made with; a
		// volume of 0 means "not recorded" (renders from before v5).
		for _, q := range []string{
			"ALTER TABLE renders ADD COLUMN music TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE renders ADD COLUMN music_volume REAL NOT NULL DEFAULT 0",
		} {
			if _, err := s.db.Exec(q); err != nil {
				return fmt.Errorf("migrate v5: %w", err)
			}
		}
		if _, err := s.db.Exec("PRAGMA user_version = 5"); err != nil {
			return err
		}
	}
	if v < 6 {
		// v6: the episode number shown in the post caption ("Ep 44 | …"); 0 = none yet.
		if _, err := s.db.Exec("ALTER TABLE videos ADD COLUMN episode INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("migrate v6: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 6"); err != nil {
			return err
		}
	}
	if v < 7 {
		// v7: render as soon as the script is written (videos imported from a folder).
		if _, err := s.db.Exec("ALTER TABLE videos ADD COLUMN auto_render INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("migrate v7: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 7"); err != nil {
			return err
		}
	}
	if v < 8 {
		// v8: when the owner approved the finished video ("" = not approved).
		if _, err := s.db.Exec("ALTER TABLE videos ADD COLUMN approved_at TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("migrate v8: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 8"); err != nil {
			return err
		}
	}
	if v < 9 {
		// v9: where each video was posted by hand (FR-5.6), one row per platform.
		if _, err := s.db.Exec(`CREATE TABLE posts (
			video_id  INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
			platform  TEXT NOT NULL,
			posted_at TEXT NOT NULL,
			url       TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (video_id, platform)
		)`); err != nil {
			return fmt.Errorf("migrate v9: %w", err)
		}
		if _, err := s.db.Exec("PRAGMA user_version = 9"); err != nil {
			return err
		}
	}
	return nil
}

const timeFmt = time.RFC3339Nano

func now() time.Time { return time.Now().UTC() }

func fmtTime(t time.Time) string { return t.UTC().Format(timeFmt) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(timeFmt, s)
	return t
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
