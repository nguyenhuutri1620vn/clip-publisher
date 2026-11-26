package artgen

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// LogFile is the append-only drawing log inside a video's artwork folder.
const LogFile = "artwork.jsonl"

type logEntry struct {
	Time string `json:"time"`
	Result
}

// AppendLog appends one line for r to dir/artwork.jsonl.
func AppendLog(dir string, r Result) error {
	b, err := json.Marshal(logEntry{Time: time.Now().UTC().Format(time.RFC3339), Result: r})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, LogFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ReadLog returns one result per spec name (the newest entry wins), in first-seen order.
// A missing log is empty; unreadable lines are skipped.
func ReadLog(dir string) ([]Result, error) {
	f, err := os.Open(filepath.Join(dir, LogFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var order []string
	byName := map[string]Result{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e logEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Spec.Name == "" {
			continue
		}
		if _, seen := byName[e.Spec.Name]; !seen {
			order = append(order, e.Spec.Name)
		}
		byName[e.Spec.Name] = e.Result
	}
	out := make([]Result, 0, len(order))
	for _, n := range order {
		out = append(out, byName[n])
	}
	return out, sc.Err()
}
