package store

// Episode is a video's episode number (0 = none yet).
func (s *Store) Episode(videoID int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT episode FROM videos WHERE id = ?`, videoID).Scan(&n)
	return n, err
}

// SetEpisode stores a video's episode number.
func (s *Store) SetEpisode(videoID int64, n int) error {
	_, err := s.db.Exec(`UPDATE videos SET episode = ? WHERE id = ?`, n, videoID)
	return err
}

// MaxEpisode is the highest episode number given to any video (0 = none).
func (s *Store) MaxEpisode() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(episode), 0) FROM videos`).Scan(&n)
	return n, err
}

// SetAutoRender marks a video to render as soon as its script is written.
func (s *Store) SetAutoRender(videoID int64, on bool) error {
	_, err := s.db.Exec(`UPDATE videos SET auto_render = ? WHERE id = ?`, on, videoID)
	return err
}

// TakeAutoRender reports whether a video was marked to render after its script, and clears the mark.
func (s *Store) TakeAutoRender(videoID int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE videos SET auto_render = 0 WHERE id = ? AND auto_render <> 0`, videoID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SetApproved marks a video's finished render as approved by the owner, or clears the mark.
func (s *Store) SetApproved(videoID int64, on bool) error {
	at := ""
	if on {
		at = fmtTime(now())
	}
	_, err := s.db.Exec(`UPDATE videos SET approved_at = ? WHERE id = ?`, at, videoID)
	return err
}
