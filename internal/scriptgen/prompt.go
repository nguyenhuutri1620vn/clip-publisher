package scriptgen

import (
	"encoding/json"
	"fmt"
	"strings"

	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/workspace"
)

// Request is what Claude is asked to do: create from Input, or edit Current per Instruction,
// optionally fixing validator Errors.
type Request struct {
	Input       string
	Current     []byte
	Notes       *scriptmodel.Notes
	Chat        []workspace.ChatMessage
	Instruction string
	Errors      []string

	Catalog      string // theme artwork, one "name — title — description" per line
	ArtworkLimit int    // most new drawings Claude may ask for
	Drawn        string // artwork already drawn for this video (edits), one per line

	// Engine3D asks for a make-video-3d script instead of a history-shorts one.
	Engine3D bool
	// Linked asks for a linked film (schema "3d-2.0"), the newer kind of 3D script. Only with Engine3D.
	Linked bool
}

const maxChat = 10

const rules = `You write script.json files for "history-shorts", a CLI that renders 1080x1920 Vietnamese-history
short videos in a lacquer-painting style. The owner writes scenes in Vietnamese like:
  CẢNH n / Thời gian / Hình ảnh / Chữ trên hình / Lời đọc

Reply with ONE JSON object and nothing else (no prose, no code fences):
{"script": <the complete script.json>, "notes": {"slides": {"<slide id>": {"note": "...", "time_hint": "..."}}}, "summary": "<one short Vietnamese sentence describing what you did or changed>", "new_artwork": [<drawings to make, see below; [] when none>]}

Rules:
- "schema_version": "2.6". Follow the CONTRACT exactly; use only layer types, templates, roles and fields it defines.
- Characters: match each person's sex. Women use the ancient_female roles (leader, general, general_alt, boat_crew).
  Men use the warrior_male roles: viet_general / viet_soldier for Vietnamese men, northern_general / northern_soldier
  for northern (Chinese) invaders. Never draw a man with a female role. Each kit accepts only its own props.
- "Chữ trên hình" -> slide "title" (short) and "subtitle"; "Lời đọc" -> "narration" (Vietnamese, max 600 chars).
- "Hình ảnh" -> the closest scene built from the CONTRACT's templates/layers. Videos are animated (CONTRACT Appendix A.9):
  - Group consecutive slides that share one place into a SHOT: top-level "shots": {"<shot id>": {"scene", "actors",
    "camera", "transition", "living", "particles", "auto_sfx"}}; each of those slides sets "shot": "<shot id>" and
    carries NO "scene", "living", "motion" or "transition" (the shot holds them). Consecutive slides form a shot; a
    shot id never reappears after another shot. Shot ids match ^[a-z0-9][a-z0-9_-]{0,31}$.
  - A layer or character with an "id" is an actor ("camera" is reserved); "actors" adds layer actors not in the scene
    (layer scenes only). No "image" layers inside a declared shot.
  - A slide's "moves" are timed from that slide's start ("at", "for" in seconds, "ease"). Each move has "actor" and
    exactly one of: "to" {x, y, rotate, scale, opacity, mirror} (camera: x, y = view centre, scale = zoom 0.25–8),
    "action" (character: rally, bow, kneel, sit, stand_up, raise_flag, look), "walk_to" [x, y] with "for" > 0
    (character), or "follow": "<actor id>" (camera only). Never two moves of one actor on the same property at once.
  - A slide lasts exactly as long as its narration is spoken, and a move that runs past its slide's end still runs
    into the next slide of the shot. Estimate the spoken time as about 4 Vietnamese words per second plus every
    [pause]; keep "at" + "for" of each move at most that estimate minus 0.5 s (a 13-word line with one 300 ms pause
    is about 3.6 s: "for" at most 3). Never give every slide the same "for" without checking its narration.
  - Shot "transition": "cut", "dissolve", {"kind": "match", "from": "<actor of previous shot>", "to": "<actor of this shot>"}
    or {"kind": "follow", "direction": "left|right|up|down"}. Transitions never add time. Lead the eye from shot to
    shot: "match" when both shots hold the same person or thing (give it an "id" in both), "follow" in the direction of
    a march, a boat or an arrow that goes on. Keep "dissolve" for a real break in time or subject.
  - A slide without "shot" is its own one-slide shot with its own "scene" (and "transition": "cut" or "dissolve" only).
  - Keep every head inside the picture. The picture shows canvas y 290-1150 (camera home: x 540, y 720, scale 1);
    a standing figure's head and headdress reach about 1.1 x "height" above its "baseline", so keep "height" at
    most about 620 for a figure standing near y 1100. A camera at centre y c and scale s shows canvas y p at
    screen y 720 + s*(p - c): when zooming in, centre the camera on the figure's head or chest, never its waist
    or feet, so that 720 + s*(baseline - 1.1*height - c) stays at least 320 for every figure in the shot.
  - Every slide must still SHOW what its narration names. Connecting action between slides is fine, but never invent
    history: movement only stages what the narration says. Arrows and weapons never point or fly at people.
    Keep human figures few (a handful per shot), and move only the ones the story needs.
- Artwork: when an ARTWORK CATALOG is given, follow its rules for {"type": "artwork"} layers and "new_artwork"; otherwise "new_artwork" is [].
- "Thời gian" goes ONLY into notes.slides.<id>.time_hint (verbatim, e.g. "0:04 – 0:12"); never into the script. Slide length comes from the voice.
- Each slide "id" is a Vietnamese slug without diacritics matching ^[a-z0-9][a-z0-9_-]{0,31}$, unique.
- Never write narration words in ALL CAPITALS (the voice engine reads "TRĨ" as English); capitals are fine in "title"/"tag".
  Do not leave a single word alone before a [pause] either; emphasise with punctuation and word order instead.
- A narration must be speakable in 0.3–14 seconds (about 40 syllables max); a slide lasts at most 15 s. Split long scenes.
- Factual statements get "claim": true and "source" (index into "sources"). Fill "sources" with real citations you are confident exist.
  Append "[CẦN KIỂM TRA: <what to verify>]" to every source or detail (numbers, years, pages) you are not certain of.
  Never remove an existing "[CẦN KIỂM TRA" marker or "claim" flag.
- When "Hình ảnh" asks for something the renderer cannot draw (a real photo, a specific artifact, a person's likeness),
  use the closest layers and say so in notes.slides.<id>.note, including the words "cần ảnh thật" when a real photo is wanted.
- When a slide needs a real photo, also give notes.slides.<id>.photo_queries: 1–3 short English search terms for Wikimedia Commons that match the narration.
- Write notes and summary in Vietnamese.`

// newArtworkRules asks Claude to declare drawings the catalog lacks (%d = the most per video).
const newArtworkRules = `Use a catalog item ({"type": "artwork", "name": ...}) when it truly fits. When "Hình ảnh" names a specific
object, building or incident the catalog lacks, do NOT pick the nearest thing: declare a new drawing in "new_artwork" and use its
"name" in an "artwork" layer right away. Each entry: {"name": "<new name, ^[a-z0-9_]{1,40}$, not a catalog name>",
"title": "<Vietnamese>", "brief": "<English: what to draw, shapes, materials, pose; no text, no faces>", "plane": "far|mid|near",
"size": "<e.g. about 300 wide, 340 tall>", "motion": "<none, or flicker/wave/sway/rise/pulse and on which part>",
"slides": ["<slide ids using it>"], "fallback": "<a catalog name used if drawing fails, or null to drop the layer>"}.
Generic things (torches, clouds, flags, banners) reuse the catalog or layers. People are never artwork: use characters.
"new_artwork": at most %d new drawings for this video.`

// catalogOnlyRules is used when no new drawings may be made (limit 0, or make-video-free cannot
// load a script's own artwork yet).
const catalogOnlyRules = `Use a catalog item ({"type": "artwork", "name": ...}) when it truly fits; otherwise use the closest layers
and say what is missing in the slide note. People are never artwork: use characters. "new_artwork" must be [].`

func artworkRules(limit int) string {
	if limit <= 0 {
		return catalogOnlyRules
	}
	return fmt.Sprintf(newArtworkRules, limit)
}

// rulesLinked replace rules for linked films: the CONTRACT is make-video-3d's docs/contract-3d-2.md.
const rulesLinked = `You write script.json files for "make-video-3d" (scene3d), a program that films sculpted people in full 3D sets
as 1080x1920 Vietnamese-history short videos. A film is ONE continuous journey: something in each scene carries the
picture into the next one. The owner writes scenes in Vietnamese like:
  CẢNH n / Thời gian / Hình ảnh / Chữ trên hình / Lời đọc

Reply with ONE JSON object and nothing else (no prose, no code fences):
{"script": <the complete script.json>, "notes": {"slides": {"<slide id>": {"note": "...", "time_hint": "..."}}}, "summary": "<one short Vietnamese sentence describing what you did or changed>", "new_artwork": []}

How to work:
1. Read the whole INPUT first and find what drives the story from scene to scene: an order that is carried, a troop that
   marches, a shot that is fired, a gate that opens, a boat that sails on, a day that dawns.
2. Write one slide per scene. For every pair of slides choose the "link" that shows this cause, and make sure the person
   or thing it names is in both slides as the CONTRACT asks. Write the cause in "why" (Vietnamese). When a person goes
   from one scene to the next, give them the same "id" in both.
3. Then choose place, cast, props and sky so that the picture shows what the narration says.

Rules:
- "schema_version": "3d-2.0". Follow the CONTRACT exactly; use only the places, roles, actions, props, links and fields it defines. Never give coordinates.
- At least 60% of the joints are links other than "dissolve"; never the same link more than twice in a row. A story with a
  battle has one "projectile" (two at most), from a soldier, archer or cannon to a THING of the enemy: a flag, a boat, a gate. Never at a person.
- Links stage what the narration says; they never invent history. When two scenes are far apart in time or subject, use "dissolve".
- Weapons of the time: "soldier" (matchlock) and "cannon" only for stories after about 1400; before that use "archer" and "general".
- Leave "shot", "at" and "facing" out unless the owner asks for a certain picture: the renderer places people and camera.
- Show what people do, not a row of people standing: a meal is a "feast" with soldiers whose action is "sit"; a march walks; a council bows and points.
- Two to four entries in "cast" tell most scenes; use "count" for a troop. Vary place and people from slide to slide.
- "Chữ trên hình" -> slide "title" (2-6 words) and "subtitle"; "Lời đọc" -> "narration" (Vietnamese, max 600 chars).
- Figures are generic roles, never portraits; when "Hình ảnh" asks for a specific likeness, use the closest role and say so in notes.slides.<id>.note.
- "Thời gian" goes ONLY into notes.slides.<id>.time_hint (verbatim, e.g. "0:04 – 0:12"); never into the script.
- Each slide "id" is a Vietnamese slug without diacritics matching ^[a-z0-9][a-z0-9_-]{0,31}$, unique.
- Never write narration words in ALL CAPITALS (the voice engine reads them as English); capitals are fine in "title".
- A narration must be speakable in 0.3–14 seconds (about 40 syllables max); a slide lasts at most 15 s. Split long scenes.
- Legendary or unverified statements get "claim": true. Fill "sources" with real citations you are confident exist.
  Append "[CẦN KIỂM TRA: <what to verify>]" to every source or detail (numbers, years, pages) you are not certain of.
  Never remove an existing "[CẦN KIỂM TRA" marker or "claim" flag.
- When "Hình ảnh" asks for a real photo or a specific artifact, use the closest props and say so in
  notes.slides.<id>.note, including the words "cần ảnh thật" when a real photo is wanted. AI images are never evidence.
- "new_artwork" is always [].
- Write "why", notes and summary in Vietnamese.`

const editRules = `You are editing CURRENT SCRIPT. Apply the INSTRUCTION; keep every slide the instruction does not concern
byte-identical (same id, same fields). Keep existing notes for unchanged slides. Return the complete script.`

// actorFixHints explain the moving-character rule (make-video-free FR-48): the check takes the
// union of everywhere a character goes in the whole shot, so nudging one move a little rarely helps.
const actorFixHints = `A moving character is checked over its WHOLE SHOT: the union of every place it walks to, every action
(rally waves a flag or weapon above and around it) and the prop it carries must not touch another figure's head,
the title, subtitle, tag or seal. The other figure's own moves in the same shot count too.
Fix it decisively, not by 20 px: keep at least about 300 px between a character that moves or acts and any other
character's head over the whole shot (move the walk_to target or the other figure's target farther apart, or
place them farther apart in the shot's scene); or drop the walk_to or the action; or put the moving character in
its own shot. Change only the moves and positions named in the errors.`

// headFixHints explain the cut-head rule (make-video-free framing check).
const headFixHints = `A figure's head is cut off by the top of the picture (canvas y 290 at camera home 540,720, scale 1).
Its head and headdress reach about 1.1 x "height" above its "baseline"; a camera at centre y c and scale s shows
canvas y p at screen y 720 + s*(p - c), which must stay at least 320 for the head top. Fix it decisively: raise
the camera "y" to the figure's head or chest, zoom in less, or make the figure shorter (height about 600 or less
for a baseline near 1100). Change only the camera moves and figures named in the errors.`

// overlapFixHints explain the cross-slide overlap rule (make-video-free timeline check, ruling R6).
const overlapFixHints = `Two moves of one actor on the same property overlap in time because the EARLIER slide's move runs past the end of
that slide: a slide lasts only as long as its narration is spoken (about 4 Vietnamese words per second plus every
[pause]), so a long "for" on a short line spills into the next slide. The error gives both start times in seconds
from the video start; their difference is how long the earlier slide really lasts. Fix it on the earlier slide:
make its "at" + "for" at least 0.5 s shorter than that difference. Do not lengthen the narration and do not touch
the later slide's move. Change only the moves named in the errors.`

func hasOverlapError(errs []string) bool {
	for _, e := range errs {
		if strings.Contains(e, " overlap on ") && strings.Contains(e, "moves of ") {
			return true
		}
	}
	return false
}

func hasHeadError(errs []string) bool {
	for _, e := range errs {
		if strings.Contains(e, "has its head cut off") {
			return true
		}
	}
	return false
}

func hasActorError(errs []string) bool {
	for _, e := range errs {
		if strings.Contains(e, "character actor") {
			return true
		}
	}
	return false
}

const fixRules = `The previous script failed validation with the VALIDATOR ERRORS below. Fix exactly these errors, change nothing else.`

// BuildPrompt assembles the full prompt sent on stdin.
// rules3D replace rules for 3D scripts: the CONTRACT is make-video-3d's docs/contract.md.
const rules3D = `You write script.json files for "make-video-3d" (scene3d), a CLI that renders 1080x1920 Vietnamese-history
short videos as 3D scenes in a lacquer-painting style: a camera moves through objects standing on a ground plane.
The owner writes scenes in Vietnamese like:
  CẢNH n / Thời gian / Hình ảnh / Chữ trên hình / Lời đọc

Reply with ONE JSON object and nothing else (no prose, no code fences):
{"script": <the complete script.json>, "notes": {"slides": {"<slide id>": {"note": "...", "time_hint": "..."}}}, "summary": "<one short Vietnamese sentence describing what you did or changed>", "new_artwork": []}

Rules:
- "schema_version": "3d-1.0". Follow the CONTRACT exactly; use only object types, camera moves, worlds and fields it defines.
- "Chữ trên hình" -> slide "title" (short) and "subtitle"; "Lời đọc" -> "narration" (Vietnamese, max 600 chars).
- The picture must say what the narration says: for each slide, decide who or what the narration is about and
  what happens, then build that as the hero near the camera target, with two to five supporting props that tell
  the action (a seated king on a throne between rows of bowing officials, a kneeling envoy before a gate, a
  seated scholar at a desk, a rallying general before his soldiers, two steles with the old and the new name).
  Use the figures (king, official, envoy, scholar, soldier, general, heroine, rower) with a "pose" that shows the
  action (standing, rally, bow, kneeling, seated), "side": "northern" for northern armies, and "facing" toward
  whom they address, and inscriptions (text on stele or flag; never a scroll) for names, following the CONTRACT. Vary the
  props from slide to slide: do not repeat steles or the same throne scene when another object tells it. Do not
  fill space with extra mountains, trees or clouds: the renderer adds scenery around the hero itself.
- Keep the objects that tell the slide within about 4 m of the camera "target", and people within about 2.5 m
  across the frame: the renderer brings the camera in to frame that group (people are never cut by the frame
  edge, so a wide line of people holds the camera back), sets every piece on a lacquered stand, and paves a
  courtyard with a palace wall around court objects by itself. Do not add near-ground or foreground props.
- A king with his court never meets outdoors: put a "throne" in the slide and the renderer builds the throne
  hall around it (walls, columns, screen, carpet); a "desk" without buildings becomes a study. Place the
  officials in two short facing rows before the throne. People in the open get a house behind them.
- Camera: a held three-quarter view ("move": "drift"); never zoom, pan or fly. Change "from" (±15–35), "distance"
  and "height" between slides for variety of composition, never the motion. Never use camera "keys".
- Figures are generic roles with the channel's stylised face, never portraits; when "Hình ảnh" asks for a
  specific likeness, use a generic figure and say so in notes.slides.<id>.note. Never set "rot" on figures.
- "Thời gian" goes ONLY into notes.slides.<id>.time_hint (verbatim, e.g. "0:04 – 0:12"); never into the script.
- Each slide "id" is a Vietnamese slug without diacritics matching ^[a-z0-9][a-z0-9_-]{0,31}$, unique.
- Never write narration words in ALL CAPITALS (the voice engine reads them as English); capitals are fine in "title".
- A narration must be speakable in 0.3–14 seconds (about 40 syllables max); a slide lasts at most 15 s. Split long scenes.
- Legendary or unverified statements get "claim": true. Fill "sources" with real citations you are confident exist.
  Append "[CẦN KIỂM TRA: <what to verify>]" to every source or detail (numbers, years, pages) you are not certain of.
  Never remove an existing "[CẦN KIỂM TRA" marker or "claim" flag.
- When "Hình ảnh" asks for a real photo, a specific artifact or a person's likeness, use the closest objects and say so
  in notes.slides.<id>.note, including the words "cần ảnh thật" when a real photo is wanted. AI images are never evidence.
- "new_artwork" is always [].
- Write notes and summary in Vietnamese.`

func BuildPrompt(contract string, examples []string, r Request) string {
	var b strings.Builder
	w := func(title, body string) {
		b.WriteString("\n\n===== " + title + " =====\n")
		b.WriteString(strings.TrimSpace(body))
	}
	switch {
	case r.Engine3D && r.Linked:
		b.WriteString(rulesLinked)
	case r.Engine3D:
		b.WriteString(rules3D)
	default:
		b.WriteString(rules)
	}
	if r.Current != nil {
		b.WriteString("\n\n" + editRules)
	}
	if len(r.Errors) > 0 {
		b.WriteString("\n\n" + fixRules)
	}
	w("CONTRACT", contract)
	if r.Catalog != "" && !r.Engine3D {
		w("ARTWORK CATALOG", artworkRules(r.ArtworkLimit)+"\n\n"+r.Catalog)
	}
	if r.Drawn != "" {
		w("ARTWORK ALREADY DRAWN FOR THIS VIDEO (usable by name, never declare again)", r.Drawn)
	}
	for _, ex := range examples {
		w("EXAMPLE script.json", ex)
	}
	if r.Current != nil {
		w("CURRENT SCRIPT", string(r.Current))
		if r.Notes != nil {
			nb, _ := json.Marshal(r.Notes)
			w("CURRENT NOTES", string(nb))
		}
	}
	if len(r.Chat) > 0 {
		chat := r.Chat
		if len(chat) > maxChat {
			chat = chat[len(chat)-maxChat:]
		}
		var cb strings.Builder
		for _, m := range chat {
			cb.WriteString(m.Role + ": " + m.Text + "\n")
		}
		w("CHAT HISTORY", cb.String())
	}
	if len(r.Errors) > 0 {
		w("VALIDATOR ERRORS", strings.Join(r.Errors, "\n"))
		if hasActorError(r.Errors) {
			w("HOW TO FIX MOVING-CHARACTER ERRORS", actorFixHints)
		}
		if hasHeadError(r.Errors) {
			w("HOW TO FIX CUT-OFF HEADS", headFixHints)
		}
		if hasOverlapError(r.Errors) {
			w("HOW TO FIX OVERLAPPING MOVES", overlapFixHints)
		}
	}
	if r.Input != "" {
		w("INPUT", r.Input)
	}
	if r.Instruction != "" {
		w("INSTRUCTION", r.Instruction)
	}
	b.WriteString("\n")
	return b.String()
}
