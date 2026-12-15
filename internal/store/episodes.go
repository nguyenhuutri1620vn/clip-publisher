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
