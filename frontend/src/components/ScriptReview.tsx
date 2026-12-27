import {Fragment, useEffect, useState} from 'react';
import {api, Candidate, errText, fmtDuration, ShotDTO, SlideDTO, VideoDetail, Warning} from '../api';
import EffectsPanel, {effectsSummary} from './EffectsPanel';

type Props = {
  d: VideoDetail;
  busy: boolean;
  currentSlide: string | null;
  onSeek: (sec: number) => void;
  onError: (msg: string) => void;
  act: (p: Promise<unknown>) => Promise<unknown>;
};

/** A button that asks for a second click before it acts (deleting is not undoable here). */
function ConfirmButton({label, confirm, disabled, className, onConfirm}: {
  label: string; confirm: string; disabled?: boolean; className?: string; onConfirm: () => void;
}) {
  const [armed, setArmed] = useState(false);
  useEffect(() => {
    if (!armed) return;
    const t = setTimeout(() => setArmed(false), 4000);
    return () => clearTimeout(t);
  }, [armed]);
  return (
    <button className={`${className ?? ''} ${armed ? 'danger' : ''}`} disabled={disabled}
            onClick={() => { if (armed) { setArmed(false); onConfirm(); } else setArmed(true); }}>
      {armed ? confirm : label}
    </button>
  );
}

/** Highlights "[CẦN KIỂM TRA…]" / "[CẦN BỔ SUNG…]" markers so unverified facts are never missed. */
export function Marked({text}: {text: string}) {
  const parts = text.split(/(\[\s*cần (?:kiểm tra|bổ sung)[^\]]*\])/giu);
  return <>{parts.map((p, i) => /^\[\s*cần (kiểm tra|bổ sung)/iu.test(p)
    ? <span key={i} className="check">{p}</span>
    : <Fragment key={i}>{p}</Fragment>)}</>;
}

export default function ScriptReview({d, busy, currentSlide, onSeek, act}: Props) {
  const previewRunning = d.renders.some(r => r.kind === 'preview' && r.state === 'RUNNING');
  const hasRender = d.renders.some(r => r.kind === 'render' && r.state === 'DONE' && r.version === d.currentVersion);
  const scriptWarnings = d.warnings.filter(w => !w.slideId);
  const slideWarnings = (id: string) => d.warnings.filter(w => w.slideId === id);
  const est = d.slides.reduce((t, s) => t + s.estSeconds + 0.8, 0);
  const voiced = d.slides.filter(s => s.hasVoice).length;

  if (d.slides.length === 0) {
    return <div className="tab-body dim">Chưa có script.</div>;
  }

  return (
    <div className="tab-body">
      <div className="toolbar">
        <span className="dim small">{d.slides.length} cảnh · ước tính {fmtDuration(est)}</span>
        <span className="grow"/>
        {voiced > 0 && (
          <ConfirmButton label={`Xoá giọng đọc (${voiced} cảnh)`} confirm="Bấm lần nữa để xoá hết giọng đọc"
                         disabled={busy} onConfirm={() => act(api.ClearVoice(d.video.id, ''))}/>
        )}
        <button disabled={busy || previewRunning} onClick={() => act(api.Preview(d.video.id))}>
          {previewRunning ? 'Đang vẽ khung hình…' : 'Xem trước khung hình'}
        </button>
        <button className="primary" disabled={busy} onClick={() => act(api.Render(d.video.id))}
                title={d.musicOnly ? 'Chỉ nhạc nền thay đổi: giữ nguyên hình của bản render trước, trộn lại tiếng trong vài giây' : undefined}>
          {d.musicOnly ? 'Áp dụng nhạc mới (nhanh)' : hasRender ? 'Render lại' : 'Render video'}
        </button>
      </div>

      {scriptWarnings.map((w, i) => <div key={i} className="banner warn">{w.message}</div>)}

      {d.slides.map((s, i) => {
        const shot = s.shot && s.shot !== d.slides[i - 1]?.shot ? (d.shots ?? []).find(sh => sh.id === s.shot) : undefined;
        return (
          <Fragment key={s.id}>
            {shot && <ShotCard shot={shot} slides={shotSlides(d.slides, shot.id)} videoId={d.video.id} busy={busy}/>}
            <SlideCard index={i + 1} s={s} videoId={d.video.id} busy={busy}
                       warnings={slideWarnings(s.id)}
                       current={s.id === currentSlide} is3d={d.engine === '3d'} onSeek={onSeek} act={act}/>
          </Fragment>
        );
      })}

      {d.sources.length > 0 && (
        <>
          <h3 className="section-title">Nguồn</h3>
          <ol className="sources selectable">
            {d.sources.map((src, i) => <li key={i}><Marked text={src.text}/></li>)}
          </ol>
        </>
      )}
    </div>
  );
}

/** "cảnh 9–11": the 1-based numbers of the slides in shot id. */
function shotSlides(slides: SlideDTO[], id: string): string {
  const n = slides.flatMap((s, i) => s.shot === id ? [i + 1] : []);
  if (n.length === 0) return '';
  return n.length === 1 ? `cảnh ${n[0]}` : `cảnh ${n[0]}–${n[n.length - 1]}`;
}

/** One animated shot (schema 2.6+): where its characters stand, its layers and camera, edited as JSON. */
function ShotCard({shot, slides, videoId, busy}: {shot: ShotDTO; slides: string; videoId: number; busy: boolean}) {
  const [editing, setEditing] = useState(false);
  const [json, setJson] = useState('');
  const [err, setErr] = useState('');
  const [saving, setSaving] = useState(false);

  const open = () => {
    setJson(JSON.stringify(JSON.parse(shot.rawJson), null, 2));
    setErr(''); setEditing(true);
  };
  const save = () => {
    setSaving(true);
    api.EditShotRaw(videoId, shot.id, json)
      .then(() => setEditing(false)).catch(e => setErr(errText(e))).finally(() => setSaving(false));
  };

  return (
    <div className="shot-card">
      <div className="slide-meta">
        <span>Cảnh quay <b>{shot.id}</b>{slides && ` · ${slides}`}</span>
        <span className="grow"/>
        {!editing && <button className="link" disabled={busy} onClick={open}>Sửa JSON cảnh quay</button>}
      </div>
      {editing && (
        <div className="slide-edit">
          <div className="dim small">Vị trí nhân vật (x), lớp cảnh, camera… dùng chung cho {slides || 'các cảnh của cảnh quay này'}.</div>
          <textarea className="json" value={json} onChange={e => setJson(e.target.value)} spellCheck={false}
                    aria-label={`JSON cảnh quay ${shot.id}`}/>
          {err && <div className="banner error">{err}</div>}
          <div className="toolbar">
            <button className="primary" disabled={saving} onClick={save}>{saving ? 'Đang kiểm tra…' : 'Lưu thành bản mới'}</button>
            <button onClick={() => setEditing(false)}>Huỷ</button>
          </div>
        </div>
      )}
    </div>
  );
}

type CardProps = {
  index: number; s: SlideDTO; videoId: number; busy: boolean; warnings: Warning[]; current: boolean; is3d: boolean;
  onSeek: (sec: number) => void; act: (p: Promise<unknown>) => Promise<unknown>;
};

/** How a linked 3D scene leads into the next one. */
const linkNames: Record<string, string> = {
  projectile: 'bay theo phát bắn', carry: 'nhân vật đi sang', follow: 'đi theo đoàn quân, con thuyền',
  through: 'qua cổng thành', transform: 'vật tròn hoá thành vật tròn',
};

function SlideCard({index, s, videoId, busy, warnings, current, is3d, onSeek, act}: CardProps) {
  const [editing, setEditing] = useState(false);
  const [effectsOpen, setEffectsOpen] = useState(false);
  const [raw, setRaw] = useState(false);
  const [title, setTitle] = useState(s.title);
  const [subtitle, setSubtitle] = useState(s.subtitle);
  const [narration, setNarration] = useState(s.narration);
  const [json, setJson] = useState(s.rawJson);
  const [err, setErr] = useState('');
  const [saving, setSaving] = useState(false);
  const [sheetOpen, setSheetOpen] = useState(false);
  const [photoOpen, setPhotoOpen] = useState(false);
  const [photoQ, setPhotoQ] = useState((s.photoQueries ?? [])[0] ?? '');
  const [cands, setCands] = useState<Candidate[] | null>(null);
  const [photoBusy, setPhotoBusy] = useState(false);
  const [photoErr, setPhotoErr] = useState('');

  const find = () => {
    const q = photoQ.trim();
    if (!q) { setPhotoErr('Hãy nhập từ khóa'); return; }
    setPhotoBusy(true); setPhotoErr('');
    api.FindPhotos(videoId, q)
      .then(setCands)
      .catch(e => { setCands(null); setPhotoErr(errText(e)); })
      .finally(() => setPhotoBusy(false));
  };
  const pick = (c: Candidate) => {
    setPhotoBusy(true); setPhotoErr('');
    // Success also emits video:changed, which reloads the card with the new version and credit.
    api.PickPhoto(videoId, s.id, c)
      .then(() => { setPhotoOpen(false); setCands(null); })
      .catch(e => setPhotoErr(errText(e)))
      .finally(() => setPhotoBusy(false));
  };

  const [ownKind, setOwnKind] = useState<'photo' | 'illustration'>('photo');
  const [ownCredit, setOwnCredit] = useState('');
  const useOwn = () => {
    if (ownKind === 'photo' && !ownCredit.trim()) { setPhotoErr('Ảnh thật cần ghi nguồn'); return; }
    if (ownKind === 'illustration' && s.claim) { setPhotoErr('Cảnh có dữ kiện lịch sử không dùng được tranh minh hoạ'); return; }
    setPhotoBusy(true); setPhotoErr('');
    api.ChooseOwnImage(videoId, s.id, ownKind, ownCredit.trim())
      .then(() => setOwnCredit(''))
      .catch(e => setPhotoErr(errText(e)))
      .finally(() => setPhotoBusy(false));
  };
  const removePhoto = () => {
    setPhotoBusy(true); setPhotoErr('');
    api.RemovePhoto(videoId, s.id)
      .catch(e => setPhotoErr(errText(e)))
      .finally(() => setPhotoBusy(false));
  };

  const open = () => {
    setTitle(s.title); setSubtitle(s.subtitle); setNarration(s.narration);
    setJson(JSON.stringify(JSON.parse(s.rawJson), null, 2));
    setErr(''); setEditing(true);
  };
  const save = () => {
    setSaving(true);
    const p = raw ? api.EditSlideRaw(videoId, s.id, json) : api.EditSlideText(videoId, s.id, title, subtitle, narration);
    p.then(() => setEditing(false)).catch(e => setErr(errText(e))).finally(() => setSaving(false));
  };

  return (
    <div className={`slide ${current ? 'current' : ''}`}>
      <div className="slide-index">{index}</div>
      <div>
        {!editing ? (
          <>
            <div className="slide-title selectable"><Marked text={s.title}/></div>
            {s.subtitle && <div className="slide-sub selectable"><Marked text={s.subtitle}/></div>}
            {s.narration && <div className="slide-narr selectable"><Marked text={s.narration}/></div>}
          </>
        ) : (
          <div className="slide-edit">
            {!raw ? (
              <>
                <input type="text" value={title} onChange={e => setTitle(e.target.value)} aria-label="Chữ trên hình (tiêu đề)"/>
                <input type="text" value={subtitle} onChange={e => setSubtitle(e.target.value)} aria-label="Phụ đề"/>
                <textarea value={narration} onChange={e => setNarration(e.target.value)} aria-label="Lời đọc"/>
              </>
            ) : (
              <textarea className="json" value={json} onChange={e => setJson(e.target.value)} spellCheck={false}/>
            )}
            {err && <div className="banner error">{err}</div>}
            <div className="toolbar">
              <button className="primary" disabled={saving} onClick={save}>{saving ? 'Đang kiểm tra…' : 'Lưu thành bản mới'}</button>
              <button onClick={() => setEditing(false)}>Huỷ</button>
              <span className="grow"/>
              <button className="link" onClick={() => setRaw(r => !r)}>{raw ? 'Sửa chữ' : 'JSON nâng cao'}</button>
            </div>
          </div>
        )}
        {s.note && <div className="note"><Marked text={s.note}/></div>}
        {warnings.map((w, i) => (
          <div key={i} className="note warn">
            {w.message}
            {w.fix === 'soften_caps' && (
              <button className="link fix" disabled={busy} onClick={() => act(api.FixSlide(videoId, s.id, w.fix!))}>
                Viết thường các chữ này
              </button>
            )}
          </div>
        ))}
        {effectsOpen && <EffectsPanel videoId={videoId} slideId={s.id} value={s.effects} busy={busy}
                                      onClose={() => setEffectsOpen(false)}/>}
        {photoOpen && (
          <div className="photo-panel">
            <div className="photo-search">
              <input type="text" value={photoQ} onChange={e => setPhotoQ(e.target.value)}
                     onKeyDown={e => { if (e.key === 'Enter') find(); }} aria-label="Từ khóa tìm ảnh"/>
              <button disabled={photoBusy} onClick={find}>{photoBusy && !cands ? 'Đang tìm…' : 'Tìm'}</button>
            </div>
            {(s.photoQueries ?? []).length > 0 && (
              <div className="photo-hints small dim">
                Gợi ý: {(s.photoQueries ?? []).map(q => <button key={q} className="link" onClick={() => setPhotoQ(q)}>{q}</button>)}
              </div>
            )}
            <div className="own-image">
              <span className="small">Dùng ảnh của tôi:</span>
              <select value={ownKind} onChange={e => setOwnKind(e.target.value as 'photo' | 'illustration')} aria-label="Loại ảnh">
                <option value="photo">Ảnh thật</option>
                <option value="illustration" disabled={s.claim}>Tranh minh hoạ</option>
              </select>
              <input type="text" value={ownCredit} maxLength={80} onChange={e => setOwnCredit(e.target.value)}
                     placeholder={ownKind === 'photo' ? 'Nguồn ảnh (bắt buộc)' : 'Nguồn (không bắt buộc)'} aria-label="Nguồn ảnh"/>
              <button disabled={photoBusy || busy} onClick={useOwn}>Chọn tệp…</button>
            </div>
            {photoErr && <div className="banner error">{photoErr}</div>}
            {cands && cands.length === 0 && (
              <div className="dim small">Không tìm thấy ảnh cho “{photoQ}”. Thử từ khóa khác.</div>
            )}
            {cands && cands.length > 0 && (
              <div className="photo-grid">
                {cands.map(c => (
                  <figure key={c.pageUrl} className="photo-card">
                    <img src={c.thumbUrl} alt={c.title}/>
                    <figcaption className="small">{c.author || 'không rõ tác giả'} · {c.license}</figcaption>
                    <button disabled={photoBusy} onClick={() => pick(c)}>Chọn</button>
                  </figure>
                ))}
              </div>
            )}
          </div>
        )}
        {s.photoUrl && (
          <div className="slide-photo">
            <img src={s.photoUrl} alt={`Ảnh trong cảnh ${index}`}/>
            <div className="grow small dim">
              Ảnh này hiện trong video (khung sơn mài, máy quay đẩy vào).
              {(s.photos ?? []).map(p => <div key={p.sha256} className="slide-credit">{p.credit}</div>)}
            </div>
            <button disabled={busy || photoBusy} onClick={removePhoto}>{photoBusy && !photoOpen ? 'Đang bỏ…' : 'Bỏ ảnh'}</button>
          </div>
        )}
        {!s.photoUrl && (s.photos ?? []).map(p => <div key={p.sha256} className="slide-credit small dim">{p.credit}</div>)}
        {!photoOpen && photoErr && <div className="banner error">{photoErr}</div>}
        {(s.artwork ?? []).length > 0 && <ArtworkStrip items={s.artwork} videoId={videoId} busy={busy}/>}
        {s.link && (
          <div className="slide-link">
            {s.linkUrl && <img src={s.linkUrl} alt={`Đoạn nối từ cảnh ${index} sang cảnh ${index + 1}`}/>}
            <div className="small">
              <b>Nối sang cảnh {index + 1}: {linkNames[s.link.type] ?? s.link.type}</b>
              {s.link.why && <div className="dim">{s.link.why}</div>}
            </div>
          </div>
        )}
        <div className="slide-meta">
          {s.sceneSummary && <span>Hình: {s.sceneSummary}</span>}
          {s.timeHint && <span>Kịch bản: {s.timeHint}</span>}
          {s.narration && <span>Voice ~{s.estSeconds.toFixed(0)}s{s.hasVoice ? ' · đã thu' : ' · chưa thu'}</span>}
          {effectsSummary(s.effects) && <span>Hiệu ứng: {effectsSummary(s.effects)}</span>}
          {s.claim && <span>Có khẳng định sự thật</span>}
          {s.startSec > 0 || index === 1 ? (
            <button className="link" onClick={() => onSeek(s.startSec)}>Xem cảnh này</button>
          ) : null}
          {!editing && !is3d && (s.shot ? (
            <button className="link" disabled title="Cảnh này nằm trong cảnh quay hoạt hình: make-video-free chưa cho đặt ảnh trong cảnh quay">Tìm ảnh</button>
          ) : (
            <button className="link" disabled={busy} onClick={() => setPhotoOpen(o => !o)}>{s.photoUrl ? 'Đổi ảnh' : 'Tìm ảnh'}</button>
          ))}
          {!editing && !is3d && <button className="link" disabled={busy} onClick={() => setEffectsOpen(o => !o)}>Hiệu ứng</button>}
          {s.hasVoice && (
            <ConfirmButton className="link" label="Thu lại giọng" confirm="Bấm lần nữa để xoá giọng cảnh này"
                           disabled={busy} onConfirm={() => act(api.ClearVoice(videoId, s.id))}/>
          )}
          {!editing && <button className="link" disabled={busy} onClick={open}>Sửa</button>}
        </div>
      </div>
      {s.previewUrl && s.previewShot ? (
        <img className="slide-png sheet" src={s.previewUrl} alt={`Các khung hình của cảnh quay ${s.previewShot}`}
             title={sheetOpen ? 'Thu nhỏ' : `Cảnh quay ${s.previewShot}: bấm để xem các khung hình`}
             onClick={() => setSheetOpen(o => !o)}/>
      ) : s.previewUrl ? <img className="slide-png" src={s.previewUrl} alt={`Khung hình cảnh ${index}`}/> : <div/>}
      {sheetOpen && s.previewUrl && s.previewShot && (
        <img className="slide-sheet-full" src={s.previewUrl} alt={`Các khung hình của cảnh quay ${s.previewShot}`}
             onClick={() => setSheetOpen(false)}/>
      )}
    </div>
  );
}

function ArtworkStrip({items, videoId, busy}: {items: SlideDTO['artwork']; videoId: number; busy: boolean}) {
  const [open, setOpen] = useState('');
  const [note, setNote] = useState('');
  const [sending, setSending] = useState(false);
  const [err, setErr] = useState('');
  const redraw = (name: string) => {
    setSending(true); setErr('');
    // Success emits video:changed; the drawing runs in the background (status "Đang vẽ hình").
    api.RedrawArtwork(videoId, name, note.trim())
      .then(() => { setOpen(''); setNote(''); })
      .catch(e => setErr(errText(e)))
      .finally(() => setSending(false));
  };
  return (
    <div className="art-strip">
      {items.map(a => a.failed ? (
        <div key={'f-' + a.name} className="art-failed small dim">Không vẽ được “{a.title}”: {a.reason}</div>
      ) : (
        <figure key={a.name} className="art-item">
          {a.previewUrl ? <img src={a.previewUrl} alt={a.title}/> : <div className="art-noimg small dim">Chưa có ảnh xem trước</div>}
          <figcaption className="small">{a.title}</figcaption>
          {open === a.name ? (
            <div className="art-redraw">
              <input type="text" value={note} placeholder="Góp ý (không bắt buộc)" aria-label="Góp ý cho AI"
                     onChange={e => setNote(e.target.value)} onKeyDown={e => { if (e.key === 'Enter') redraw(a.name); }}/>
              <button className="primary" disabled={sending || busy} onClick={() => redraw(a.name)}>Vẽ</button>
              <button onClick={() => setOpen('')}>Huỷ</button>
            </div>
          ) : (
            <button className="link" disabled={busy} onClick={() => { setOpen(a.name); setNote(''); setErr(''); }}>Vẽ lại</button>
          )}
        </figure>
      ))}
      {err && <div className="banner error">{err}</div>}
    </div>
  );
}
