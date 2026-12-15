package store

import "time"

// Post records that a video was posted on a platform.
type Post struct {
	VideoID  int64
	Platform string
	PostedAt time.Time
	URL      string
}

// SetPost records (or updates) the post of a video on a platform.
func (s *Store) SetPost(p Post) error {
	if p.PostedAt.IsZero() {
		p.PostedAt = now()
	}
	_, err := s.db.Exec(`INSERT INTO posts (video_id, platform, posted_at, url) VALUES (?,?,?,?)
		ON CONFLICT(video_id, platform) DO UPDATE SET url = excluded.url`,
		p.VideoID, p.Platform, fmtTime(p.PostedAt), p.URL)
	return err
}

// DeletePost forgets the post of a video on a platform.
func (s *Store) DeletePost(videoID int64, platform string) error {
	_, err := s.db.Exec(`DELETE FROM posts WHERE video_id = ? AND platform = ?`, videoID, platform)
	return err
}

// ListPosts returns the posts of a video (videoID > 0) or of every video (0), oldest first.
func (s *Store) ListPosts(videoID int64) ([]Post, error) {
	q, args := `SELECT video_id, platform, posted_at, url FROM posts`, []any{}
	if videoID > 0 {
		q += ` WHERE video_id = ?`
		args = append(args, videoID)
	}
	rows, err := s.db.Query(q+` ORDER BY posted_at, platform`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Post
	for rows.Next() {
		var p Post
		var at string
		if err := rows.Scan(&p.VideoID, &p.Platform, &at, &p.URL); err != nil {
			return nil, err
		}
		p.PostedAt = parseTime(at)
		out = append(out, p)
	}
	return out, rows.Err()
}
