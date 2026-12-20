package pipeline

import (
	"encoding/json"
	"os"
	"strings"

	"clip-publisher/internal/config"
)

// Engine names the renderer of a script: make-video-free (2D, schema 2.x) or make-video-3d
// (schema "3d-…"). It is a property of the script version, so a video cannot switch engine by
// accident and the database needs no column for it.
type Engine string

const (
	Engine2D Engine = "2d"
	Engine3D Engine = "3d"
)

// Schema3D is the schema_version of 3D scripts that the app writes.
const Schema3D = "3d-1.0"

// Is3DVersion reports whether a schema_version belongs to the 3D renderer.
func Is3DVersion(v string) bool { return strings.HasPrefix(v, "3d-") }

// EngineOf reads the schema_version of script bytes; anything unreadable is 2D (the 2D validator
// then reports the problem as before).
func EngineOf(script []byte) Engine {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if json.Unmarshal(script, &head) == nil && Is3DVersion(head.SchemaVersion) {
		return Engine3D
	}
	return Engine2D
}

// EngineOfFile is EngineOf for a script on disk.
func EngineOfFile(path string) Engine {
	b, err := os.ReadFile(path)
	if err != nil {
		return Engine2D
	}
	return EngineOf(b)
}

// tool is the Python interpreter, repo folder and module of an engine.
func tool(s config.Settings, e Engine) (python, repo, module string) {
	if e == Engine3D {
		return s.Video3DPython, s.Video3DRepo, "scene3d"
	}
	return s.VideoPython, s.VideoRepo, "history_shorts"
}
