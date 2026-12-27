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

// Schemas of make-video-3d: the first engine (sets of simple objects) and linked films, in which
// something in a scene carries the picture into the next one. New 3D videos are linked films when
// the installed make-video-3d knows them.
const (
	Schema3D     = "3d-1.0"
	SchemaLinked = "3d-2.0"
)

// Is3DVersion reports whether a schema_version belongs to the 3D renderer.
func Is3DVersion(v string) bool { return strings.HasPrefix(v, "3d-") }

// IsLinkedVersion reports whether a schema_version is a linked film (drawn by Blender).
func IsLinkedVersion(v string) bool { return strings.HasPrefix(v, "3d-2.") }

// IsLinked is IsLinkedVersion for script bytes.
func IsLinked(script []byte) bool { return IsLinkedVersion(schemaOf(script)) }

func schemaOf(script []byte) string {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if json.Unmarshal(script, &head) != nil {
		return ""
	}
	return head.SchemaVersion
}

// EngineOf reads the schema_version of script bytes; anything unreadable is 2D (the 2D validator
// then reports the problem as before).
func EngineOf(script []byte) Engine {
	if Is3DVersion(schemaOf(script)) {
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
