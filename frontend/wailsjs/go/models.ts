export namespace config {
	
	export class Settings {
	    video_repo: string;
	    voice_repo: string;
	    video_python: string;
	    voice_bin: string;
	    claude_bin: string;
	    claude_model: string;
	    ai_provider: string;
	    ai_model: string;
	    ai_base_url: string;
	    workspace: string;
	    default_voice: string;
	    default_music: string;
	    cleanup_days: number;
	    cleanup_auto: boolean;
	    music_volume: number;
	    max_new_artwork: number;
	    artwork_self_review: boolean;
	    video3d_repo: string;
	    video3d_python: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.video_repo = source["video_repo"];
	        this.voice_repo = source["voice_repo"];
	        this.video_python = source["video_python"];
	        this.voice_bin = source["voice_bin"];
	        this.claude_bin = source["claude_bin"];
	        this.claude_model = source["claude_model"];
	        this.ai_provider = source["ai_provider"];
	        this.ai_model = source["ai_model"];
	        this.ai_base_url = source["ai_base_url"];
	        this.workspace = source["workspace"];
	        this.default_voice = source["default_voice"];
	        this.default_music = source["default_music"];
	        this.cleanup_days = source["cleanup_days"];
	        this.cleanup_auto = source["cleanup_auto"];
	        this.music_volume = source["music_volume"];
	        this.max_new_artwork = source["max_new_artwork"];
	        this.artwork_self_review = source["artwork_self_review"];
	        this.video3d_repo = source["video3d_repo"];
	        this.video3d_python = source["video3d_python"];
	    }
	}

}

export namespace photos {
	
	export class Candidate {
	    title: string;
	    author: string;
	    license: string;
	    licenseUrl: string;
	    pageUrl: string;
	    thumbUrl: string;
	    fullUrl: string;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.author = source["author"];
	        this.license = source["license"];
	        this.licenseUrl = source["licenseUrl"];
	        this.pageUrl = source["pageUrl"];
	        this.thumbUrl = source["thumbUrl"];
	        this.fullUrl = source["fullUrl"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class Ref {
	    sha256: string;
	    file: string;
	    credit: string;
	    pageUrl: string;
	    prev?: number[];
	
	    static createFrom(source: any = {}) {
	        return new Ref(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sha256 = source["sha256"];
	        this.file = source["file"];
	        this.credit = source["credit"];
	        this.pageUrl = source["pageUrl"];
	        this.prev = source["prev"];
	    }
	}

}

export namespace pipeline {
	
	export class Check {
	    name: string;
	    ok: boolean;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Check(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.ok = source["ok"];
	        this.detail = source["detail"];
	    }
	}
	export class EffectOptions {
	    motions: string[];
	    transitions: string[];
	    tones: string[];
	    textIns: string[];
	    particles: string[];
	    sounds: string[];
	    bedSounds: string[];
	    hitSounds: string[];
	    maxSfx: number;
	    maxParticleKinds: number;
	    gainDb: number[];
	    bedSeconds: number[];
	
	    static createFrom(source: any = {}) {
	        return new EffectOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.motions = source["motions"];
	        this.transitions = source["transitions"];
	        this.tones = source["tones"];
	        this.textIns = source["textIns"];
	        this.particles = source["particles"];
	        this.sounds = source["sounds"];
	        this.bedSounds = source["bedSounds"];
	        this.hitSounds = source["hitSounds"];
	        this.maxSfx = source["maxSfx"];
	        this.maxParticleKinds = source["maxParticleKinds"];
	        this.gainDb = source["gainDb"];
	        this.bedSeconds = source["bedSeconds"];
	    }
	}

}

export namespace scriptmodel {
	
	export class SfxCue {
	    sound?: string;
	    file?: string;
	    at: number;
	    gainDb?: number;
	    duration?: number;
	    shake?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SfxCue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sound = source["sound"];
	        this.file = source["file"];
	        this.at = source["at"];
	        this.gainDb = source["gainDb"];
	        this.duration = source["duration"];
	        this.shake = source["shake"];
	    }
	}
	export class Effects {
	    motion: string;
	    transition: string;
	    textIn: string;
	    tone: string;
	    living: boolean;
	    particles: string[];
	    sfx: SfxCue[];
	
	    static createFrom(source: any = {}) {
	        return new Effects(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.motion = source["motion"];
	        this.transition = source["transition"];
	        this.textIn = source["textIn"];
	        this.tone = source["tone"];
	        this.living = source["living"];
	        this.particles = source["particles"];
	        this.sfx = this.convertValues(source["sfx"], SfxCue);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Link {
	    type: string;
	    by: string;
	    to: string;
	    why: string;
	
	    static createFrom(source: any = {}) {
	        return new Link(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.by = source["by"];
	        this.to = source["to"];
	        this.why = source["why"];
	    }
	}
	
	export class SlideChange {
	    id: string;
	    kind: string;
	    fields?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SlideChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.fields = source["fields"];
	    }
	}
	export class Warning {
	    slideId: string;
	    message: string;
	    fix?: string;
	
	    static createFrom(source: any = {}) {
	        return new Warning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slideId = source["slideId"];
	        this.message = source["message"];
	        this.fix = source["fix"];
	    }
	}

}

export namespace service {
	
	export class ArtworkDTO {
	    name: string;
	    title: string;
	    previewUrl: string;
	    failed: boolean;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new ArtworkDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.title = source["title"];
	        this.previewUrl = source["previewUrl"];
	        this.failed = source["failed"];
	        this.reason = source["reason"];
	    }
	}
	export class AutoPostDTO {
	    state: string;
	    percent: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new AutoPostDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.percent = source["percent"];
	        this.error = source["error"];
	    }
	}
	export class CleanupResult {
	    videos: number;
	    bytes: number;
	    errors: string[];
	
	    static createFrom(source: any = {}) {
	        return new CleanupResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.videos = source["videos"];
	        this.bytes = source["bytes"];
	        this.errors = source["errors"];
	    }
	}
	export class FBPageDTO {
	    id: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new FBPageDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class FacebookAccount {
	    connected: boolean;
	    page: string;
	
	    static createFrom(source: any = {}) {
	        return new FacebookAccount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.page = source["page"];
	    }
	}
	export class ScriptFile {
	    path: string;
	    name: string;
	    title: string;
	    preview: string;
	    problem: string;
	
	    static createFrom(source: any = {}) {
	        return new ScriptFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.title = source["title"];
	        this.preview = source["preview"];
	        this.problem = source["problem"];
	    }
	}
	export class FolderScan {
	    dir: string;
	    files: ScriptFile[];
	
	    static createFrom(source: any = {}) {
	        return new FolderScan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.files = this.convertValues(source["files"], ScriptFile);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PostDTO {
	    key: string;
	    label: string;
	    uploadUrl: string;
	    posted: boolean;
	    postedAt: string;
	    url: string;
	    canAuto: boolean;
	    auto?: AutoPostDTO;
	
	    static createFrom(source: any = {}) {
	        return new PostDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.uploadUrl = source["uploadUrl"];
	        this.posted = source["posted"];
	        this.postedAt = source["postedAt"];
	        this.url = source["url"];
	        this.canAuto = source["canAuto"];
	        this.auto = this.convertValues(source["auto"], AutoPostDTO);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProgressDTO {
	    step: string;
	    voiceDone: number;
	    voiceId: string;
	    renderPart: string;
	    renderDone: number;
	    renderTotal: number;
	    leftSec: number;
	    videoId: number;
	    kind: string;
	    voiceTotal: number;
	    queuePos: number;
	    elapsedSec: number;
	    etaSec: number;
	
	    static createFrom(source: any = {}) {
	        return new ProgressDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.step = source["step"];
	        this.voiceDone = source["voiceDone"];
	        this.voiceId = source["voiceId"];
	        this.renderPart = source["renderPart"];
	        this.renderDone = source["renderDone"];
	        this.renderTotal = source["renderTotal"];
	        this.leftSec = source["leftSec"];
	        this.videoId = source["videoId"];
	        this.kind = source["kind"];
	        this.voiceTotal = source["voiceTotal"];
	        this.queuePos = source["queuePos"];
	        this.elapsedSec = source["elapsedSec"];
	        this.etaSec = source["etaSec"];
	    }
	}
	export class RenderDTO {
	    id: number;
	    version: number;
	    kind: string;
	    state: string;
	    url: string;
	    error: string;
	    seconds: number;
	    startedAt: string;
	    missing: boolean;
	    checks: string[];
	
	    static createFrom(source: any = {}) {
	        return new RenderDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.version = source["version"];
	        this.kind = source["kind"];
	        this.state = source["state"];
	        this.url = source["url"];
	        this.error = source["error"];
	        this.seconds = source["seconds"];
	        this.startedAt = source["startedAt"];
	        this.missing = source["missing"];
	        this.checks = source["checks"];
	    }
	}
	
	export class ShotDTO {
	    id: string;
	    rawJson: string;
	
	    static createFrom(source: any = {}) {
	        return new ShotDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.rawJson = source["rawJson"];
	    }
	}
	export class SlideDTO {
	    id: string;
	    title: string;
	    subtitle: string;
	    narration: string;
	    sceneSummary: string;
	    note: string;
	    timeHint: string;
	    claim: boolean;
	    needsCheck: boolean;
	    estSeconds: number;
	    previewUrl: string;
	    previewShot: string;
	    link?: scriptmodel.Link;
	    linkUrl: string;
	    startSec: number;
	    rawJson: string;
	    shot: string;
	    photoUrl: string;
	    photoQueries: string[];
	    photos: photos.Ref[];
	    effects: scriptmodel.Effects;
	    hasVoice: boolean;
	    artwork: ArtworkDTO[];
	
	    static createFrom(source: any = {}) {
	        return new SlideDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.narration = source["narration"];
	        this.sceneSummary = source["sceneSummary"];
	        this.note = source["note"];
	        this.timeHint = source["timeHint"];
	        this.claim = source["claim"];
	        this.needsCheck = source["needsCheck"];
	        this.estSeconds = source["estSeconds"];
	        this.previewUrl = source["previewUrl"];
	        this.previewShot = source["previewShot"];
	        this.link = this.convertValues(source["link"], scriptmodel.Link);
	        this.linkUrl = source["linkUrl"];
	        this.startSec = source["startSec"];
	        this.rawJson = source["rawJson"];
	        this.shot = source["shot"];
	        this.photoUrl = source["photoUrl"];
	        this.photoQueries = source["photoQueries"];
	        this.photos = this.convertValues(source["photos"], photos.Ref);
	        this.effects = this.convertValues(source["effects"], scriptmodel.Effects);
	        this.hasVoice = source["hasVoice"];
	        this.artwork = this.convertValues(source["artwork"], ArtworkDTO);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class YouTubeAccount {
	    connected: boolean;
	    channel: string;
	    privacy: string;
	    privacies: string[];
	    clientId: string;
	
	    static createFrom(source: any = {}) {
	        return new YouTubeAccount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.channel = source["channel"];
	        this.privacy = source["privacy"];
	        this.privacies = source["privacies"];
	        this.clientId = source["clientId"];
	    }
	}
	export class SocialDTO {
	    youtube: YouTubeAccount;
	    facebook: FacebookAccount;
	    graphVersion: string;
	    permissions: string[];
	
	    static createFrom(source: any = {}) {
	        return new SocialDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.youtube = this.convertValues(source["youtube"], YouTubeAccount);
	        this.facebook = this.convertValues(source["facebook"], FacebookAccount);
	        this.graphVersion = source["graphVersion"];
	        this.permissions = source["permissions"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SourceDTO {
	    text: string;
	    needsCheck: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SourceDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.needsCheck = source["needsCheck"];
	    }
	}
	export class VersionDTO {
	    n: number;
	    author: string;
	    summary: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new VersionDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.n = source["n"];
	        this.author = source["author"];
	        this.summary = source["summary"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class VideoSummary {
	    id: number;
	    title: string;
	    status: string;
	    statusDetail: string;
	    origin: string;
	    editable: boolean;
	    duration: number;
	    updatedAt: string;
	    thumbUrl: string;
	    queuePos: number;
	    location: string;
	    cleaned: boolean;
	    approved: boolean;
	    posted: string[];
	
	    static createFrom(source: any = {}) {
	        return new VideoSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.status = source["status"];
	        this.statusDetail = source["statusDetail"];
	        this.origin = source["origin"];
	        this.editable = source["editable"];
	        this.duration = source["duration"];
	        this.updatedAt = source["updatedAt"];
	        this.thumbUrl = source["thumbUrl"];
	        this.queuePos = source["queuePos"];
	        this.location = source["location"];
	        this.cleaned = source["cleaned"];
	        this.approved = source["approved"];
	        this.posted = source["posted"];
	    }
	}
	export class VideoDetail {
	    video: VideoSummary;
	    voice: string;
	    music: string;
	    currentVersion: number;
	    versions: VersionDTO[];
	    slides: SlideDTO[];
	    shots: ShotDTO[];
	    sources: SourceDTO[];
	    warnings: scriptmodel.Warning[];
	    changes: scriptmodel.SlideChange[];
	    renders: RenderDTO[];
	    chat: workspace.ChatMessage[];
	    logTail: string[];
	    progress?: ProgressDTO;
	    musicOnly: boolean;
	    caption: string;
	    episode: number;
	    posts: PostDTO[];
	    captionMax: number;
	    captionTags: string[];
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new VideoDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.video = this.convertValues(source["video"], VideoSummary);
	        this.voice = source["voice"];
	        this.music = source["music"];
	        this.currentVersion = source["currentVersion"];
	        this.versions = this.convertValues(source["versions"], VersionDTO);
	        this.slides = this.convertValues(source["slides"], SlideDTO);
	        this.shots = this.convertValues(source["shots"], ShotDTO);
	        this.sources = this.convertValues(source["sources"], SourceDTO);
	        this.warnings = this.convertValues(source["warnings"], scriptmodel.Warning);
	        this.changes = this.convertValues(source["changes"], scriptmodel.SlideChange);
	        this.renders = this.convertValues(source["renders"], RenderDTO);
	        this.chat = this.convertValues(source["chat"], workspace.ChatMessage);
	        this.logTail = source["logTail"];
	        this.progress = this.convertValues(source["progress"], ProgressDTO);
	        this.musicOnly = source["musicOnly"];
	        this.caption = source["caption"];
	        this.episode = source["episode"];
	        this.posts = this.convertValues(source["posts"], PostDTO);
	        this.captionMax = source["captionMax"];
	        this.captionTags = source["captionTags"];
	        this.engine = source["engine"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace workspace {
	
	export class ChatMessage {
	    role: string;
	    text: string;
	    // Go type: time
	    at: any;
	
	    static createFrom(source: any = {}) {
	        return new ChatMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.role = source["role"];
	        this.text = source["text"];
	        this.at = this.convertValues(source["at"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

