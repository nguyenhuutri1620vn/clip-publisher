import {useEffect, useState} from 'react';
import {api, EffectOptions, Effects, errText, SfxCue, toEffects} from '../api';

/** Vietnamese names for make-video-free effect values; an unknown value shows as is. */
const LABEL: Record<string, string> = {
  zoom_in: 'Phóng to dần', zoom_out: 'Thu nhỏ dần', pan_left: 'Lia sang trái', pan_right: 'Lia sang phải',
  pan_up: 'Lia lên', pan_down: 'Lia xuống', push_in: 'Đẩy máy vào', continue: 'Nối chuyển động cảnh trước',
  cut: 'Cắt thẳng', fade: 'Mờ dần', fadeblack: 'Mờ qua màn đen', dissolve: 'Hoà tan', slideleft: 'Trượt sang trái',
  slideright: 'Trượt sang phải', slideup: 'Trượt lên', wipeleft: 'Quét sang trái', wiperight: 'Quét sang phải',
  circleopen: 'Mở vòng tròn', zoomthrough: 'Phóng xuyên qua', depthfade: 'Mờ theo chiều sâu',
  warm: 'Ấm', cold: 'Lạnh', gray: 'Xám',
  petals: 'Cánh hoa', dust: 'Bụi', embers: 'Tàn lửa', mist: 'Sương', smoke: 'Khói', rain: 'Mưa', light_rays: 'Tia sáng',
  gong: 'Cồng', drum: 'Trống', bell: 'Chuông', whoosh: 'Tiếng vút', wind: 'Gió', water: 'Nước',
};
export const effectLabel = (v: string) => LABEL[v] ?? v;

/** One-line summary of a slide's effects for the card meta row. */
export function effectsSummary(e: Effects): string {
  const parts = [e.motion, e.transition, e.textIn && 'chữ hiện dần', e.tone && `tông ${effectLabel(e.tone)}`]
    .filter(Boolean).map(v => effectLabel(v as string));
  parts.push(...(e.particles ?? []).map(effectLabel));
  parts.push(...(e.sfx ?? []).map(c => `${c.sound ? effectLabel(c.sound) : 'file'} ${c.at}s`));
  return parts.join(' · ');
}

type Props = {
  videoId: number; slideId: string; value: Effects; busy: boolean;
  onClose: () => void;
};

export default function EffectsPanel({videoId, slideId, value, busy, onClose}: Props) {
  const [opts, setOpts] = useState<EffectOptions | null>(null);
  const [e, setE] = useState<Effects>(() => ({...value, particles: [...(value.particles ?? [])], sfx: (value.sfx ?? []).map(c => ({...c}))}));
  const [err, setErr] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api.EffectOptions(videoId).then(setOpts).catch(x => setErr(errText(x)));
  }, [videoId]);

  const set = (patch: Partial<Effects>) => setE(prev => ({...prev, ...patch}));
  const setCue = (i: number, patch: Partial<SfxCue>) =>
    set({sfx: e.sfx.map((c, k) => k === i ? {...c, ...patch} as SfxCue : c)});
  const toggleParticle = (p: string) => {
    const has = e.particles.includes(p);
    if (has) { set({particles: e.particles.filter(x => x !== p)}); return; }
    const max = opts?.maxParticleKinds ?? 1;
    set({particles: max <= 1 ? [p] : [...e.particles, p].slice(-max)});
  };
  const save = () => {
    setSaving(true); setErr('');
    // Success emits video:changed, which reloads the card with the new version.
    api.EditSlideEffects(videoId, slideId, toEffects(e))
      .then(onClose)
      .catch(x => setErr(errText(x)))
      .finally(() => setSaving(false));
  };

  if (!opts) {
    return <div className="effects-panel">{err ? <div className="banner error">{err}</div> : <span className="dim small">Đang tải danh sách hiệu ứng…</span>}</div>;
  }

  const pick = (label: string, key: 'motion' | 'transition' | 'textIn' | 'tone', list: string[]) => (
    <label className="field">
      <span className="small">{label}</span>
      <select value={e[key] ?? ''} onChange={x => set({[key]: x.target.value})}>
        <option value="">Mặc định</option>
        {list.map(v => <option key={v} value={v}>{effectLabel(v)}</option>)}
        {e[key] && !list.includes(e[key]) && <option value={e[key]}>{effectLabel(e[key])}</option>}
      </select>
    </label>
  );

  return (
    <div className="effects-panel">
      <div className="field-row">
        {pick('Chuyển động máy', 'motion', opts.motions)}
        {pick('Chuyển cảnh (vào cảnh này)', 'transition', opts.transitions)}
        {pick('Chữ xuất hiện', 'textIn', opts.textIns)}
        {pick('Tông màu', 'tone', opts.tones)}
      </div>

      <label className="check-row">
        <input type="checkbox" checked={e.living} onChange={x => set({living: x.target.checked})}/>
        <span>Cảnh sống động (nhân vật, hạt bay, rung khi có tiếng cồng/trống)</span>
      </label>

      <div className="effects-group">
        <span className="small dim">Hạt bay {opts.maxParticleKinds > 1 ? `(tối đa ${opts.maxParticleKinds})` : '(chọn 1)'}</span>
        <div className="chips">
          {opts.particles.map(p => (
            <button key={p} className={`chip ${e.particles.includes(p) ? 'on' : ''}`} onClick={() => toggleParticle(p)}>
              {effectLabel(p)}
            </button>
          ))}
        </div>
      </div>

      <div className="effects-group">
        <span className="small dim">Âm thanh (tối đa {opts.maxSfx})</span>
        {e.sfx.map((c, i) => {
          const bed = !!c.sound && opts.bedSounds.includes(c.sound);
          const hit = !!c.sound && opts.hitSounds.includes(c.sound);
          return (
            <div key={i} className="cue-row">
              {c.file ? <span className="small" title={c.file}>File: {c.file.split('/').pop()}</span> : (
                <select value={c.sound ?? ''} aria-label="Âm thanh"
                        onChange={x => {
                          const s = x.target.value;
                          setCue(i, {sound: s, duration: opts.bedSounds.includes(s) ? (c.duration ?? 3) : undefined,
                                     shake: opts.hitSounds.includes(s) ? c.shake : false});
                        }}>
                  {opts.sounds.map(s => <option key={s} value={s}>{effectLabel(s)}</option>)}
                </select>
              )}
              <label className="small">lúc
                <input type="number" min={0} step={0.1} value={c.at} onChange={x => setCue(i, {at: Number(x.target.value)})}/>s
              </label>
              <label className="small">âm lượng
                <input type="number" min={opts.gainDb[0]} max={opts.gainDb[1]} step={1} value={c.gainDb ?? 0}
                       onChange={x => setCue(i, {gainDb: Number(x.target.value)})}/>dB
              </label>
              {bed && (
                <label className="small">dài
                  <input type="number" min={opts.bedSeconds[0]} max={opts.bedSeconds[1]} step={0.5} value={c.duration ?? 3}
                         onChange={x => setCue(i, {duration: Number(x.target.value)})}/>s
                </label>
              )}
              {hit && (
                <label className="small check-row">
                  <input type="checkbox" checked={!!c.shake} onChange={x => setCue(i, {shake: x.target.checked})}/>rung
                </label>
              )}
              <button className="link danger" onClick={() => set({sfx: e.sfx.filter((_, k) => k !== i)})}>Bỏ</button>
            </div>
          );
        })}
        {e.sfx.length < opts.maxSfx && opts.sounds.length > 0 && (
          <button className="link" onClick={() => set({sfx: [...e.sfx, {sound: opts.sounds[0], at: 0} as SfxCue]})}>+ Thêm âm thanh</button>
        )}
      </div>

      {err && <div className="banner error">{err}</div>}
      <div className="toolbar">
        <button className="primary" disabled={saving || busy} onClick={save}>{saving ? 'Đang kiểm tra…' : 'Lưu thành bản mới'}</button>
        <button onClick={onClose}>Huỷ</button>
      </div>
    </div>
  );
}
