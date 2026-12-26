import * as App from '../wailsjs/go/main/App';
import {EventsOn} from '../wailsjs/runtime/runtime';
import {config, photos, pipeline, service, scriptmodel, workspace} from '../wailsjs/go/models';

export type VideoSummary = service.VideoSummary;
export type VideoDetail = service.VideoDetail;
export type SlideDTO = service.SlideDTO;
export type ShotDTO = service.ShotDTO;
export type RenderDTO = service.RenderDTO;
export type VersionDTO = service.VersionDTO;
export type ProgressDTO = service.ProgressDTO;
export type Warning = scriptmodel.Warning;
export type SlideChange = scriptmodel.SlideChange;
export type ChatMessage = workspace.ChatMessage;
export type Settings = config.Settings;
export type FolderScan = service.FolderScan;
export type ScriptFile = service.ScriptFile;
export type Check = pipeline.Check;
export type Candidate = photos.Candidate;
export type PhotoRef = photos.Ref;
export type SfxCue = scriptmodel.SfxCue;
/** A slide's effects as plain data (the generated class also carries a helper method). */
export type Effects = Omit<scriptmodel.Effects, 'convertValues'>;
export type EffectOptions = pipeline.EffectOptions;
export const toEffects = (e: Effects) => scriptmodel.Effects.createFrom(e);

export const api = App;

export function onVideoChanged(cb: (id: number) => void): () => void {
  return EventsOn('video:changed', (d: {id: number}) => cb(d.id));
}

export function onProgress(cb: (p: ProgressDTO) => void): () => void {
  return EventsOn('job:progress', cb);
}

export function onLog(cb: (videoId: number, line: string) => void): () => void {
  return EventsOn('job:log', (d: {videoId: number; line: string}) => cb(d.videoId, d.line));
}

export function errText(e: unknown): string {
  if (typeof e === 'string') return e;
  if (e instanceof Error) return e.message;
  return String(e);
}

export function fmtDuration(sec: number): string {
  if (!sec || sec <= 0) return '';
  const s = Math.round(sec);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

// fmtBytes matches service.FormatBytes: "450 MB", "2.8 GB".
export function fmtBytes(n: number): string {
  const mb = 1 << 20;
  if (n >= 1000 * mb) return `${(n / (1 << 30)).toFixed(1)} GB`;
  return `${Math.round(n / mb)} MB`;
}

export function fmtRelative(iso: string): string {
  const t = new Date(iso).getTime();
  if (!t) return '';
  const m = Math.round((Date.now() - t) / 60000);
  if (m < 1) return 'vừa xong';
  if (m < 60) return `${m} phút trước`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} giờ trước`;
  return new Date(iso).toLocaleDateString('vi-VN');
}

export const statusLabel: Record<string, string> = {
  DRAFT: 'Nháp',
  GENERATING_SCRIPT: 'Claude đang viết…',
  DRAWING_ARTWORK: 'Đang vẽ hình',
  SCRIPT_REVIEW: 'Chờ duyệt script',
  RENDERING: 'Đang render',
  READY: 'Sẵn sàng',
  FAILED: 'Lỗi',
};

// needsReview: a video waiting for the owner's look (FR-4.5): a script to approve before render,
// or a finished video not approved yet.
export function needsReview(v: VideoSummary): boolean {
  return v.editable && (v.status === 'SCRIPT_REVIEW' || (v.status === 'READY' && !v.approved));
}
