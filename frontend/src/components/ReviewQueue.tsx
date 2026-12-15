import {useEffect, useRef, useState} from 'react';
import {api, errText, needsReview, VideoSummary} from '../api';
import {ClipboardSetText} from '../../wailsjs/runtime/runtime';
import VideoView from './VideoView';

// ReviewQueue: the videos waiting for a look, one after another, driven by keys (FR-4.5).
// A approves (a script goes to render, a finished video is marked approved), R opens the chat to
// ask for changes, ←/→ move, Space plays, C copies the caption, Esc leaves.
export default function ReviewQueue({videos, onExit, onDelete}: {
  videos: VideoSummary[]; onExit: () => void; onDelete: (id: number) => void;
}) {
  // The queue is fixed when the page opens, so approving does not shift what comes next.
  const [ids] = useState(() => videos.filter(needsReview).map(v => v.id).sort((a, b) => a - b));
  const [i, setI] = useState(0);
  const [note, setNote] = useState('');
  const [chat, setChat] = useState(0);
  const byId = useRef(new Map<number, VideoSummary>());
  byId.current = new Map(videos.map(v => [v.id, v]));
  const done = i >= ids.length;
  const id = done ? 0 : ids[i];
  const flash = (s: string) => setNote(s);

  useEffect(() => { setNote(''); }, [i]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      if (t.closest('input, textarea, select, [contenteditable="true"]')) {
        if (e.key === 'Escape') t.blur();
        return;
      }
      if (e.key === 'Escape') { onExit(); return; }
      if (e.key === 'ArrowRight') { e.preventDefault(); setI(n => Math.min(n + 1, ids.length)); return; }
      if (e.key === 'ArrowLeft') { e.preventDefault(); setI(n => Math.max(n - 1, 0)); return; }
      if (done) return;
      const v = byId.current.get(id);
      switch (e.key.toLowerCase()) {
        case 'a':
          if (!v) return;
          if (v.status === 'SCRIPT_REVIEW') {
            api.Render(id).then(() => setI(n => n + 1)).catch(err => flash(errText(err)));
          } else if (v.status === 'READY') {
            api.SetApproved(id, true).then(() => setI(n => n + 1)).catch(err => flash(errText(err)));
          } else {
            flash('Video đang chạy, chưa duyệt được. Bấm → để sang video sau.');
          }
          break;
        case 'r':
          setChat(c => c + 1);
          flash('Gõ yêu cầu sửa cho Claude rồi gửi; Esc để quay lại dùng phím tắt.');
          break;
        case ' ': {
          e.preventDefault();
          const el = document.querySelector<HTMLVideoElement>('.stage video');
          if (el) { if (el.paused) void el.play(); else el.pause(); }
          break;
        }
        case 'c':
          api.GetVideo(id).then(d => {
            if (!d.caption) { flash('Video này chưa có caption.'); return; }
            return ClipboardSetText(d.caption).then(ok => flash(ok ? 'Đã sao chép caption.' : 'Không sao chép được.'));
          }).catch(err => flash(errText(err)));
          break;
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [id, done, ids.length, onExit]);

  const v = byId.current.get(id);
  const state = !v ? '' : v.status === 'SCRIPT_REVIEW' ? 'Duyệt script → render' : v.status === 'READY'
    ? (v.approved ? 'Đã duyệt' : 'Duyệt video') : 'Đang chạy';

  return (
    <div className="review">
      <div className="review-bar">
        <strong>Hàng chờ duyệt</strong>
        <span>{done ? `${ids.length}/${ids.length}` : `${i + 1}/${ids.length}`}</span>
        {!done && <span className="tag">{state}</span>}
        <span className="dim small review-keys">
          <kbd>A</kbd> duyệt · <kbd>R</kbd> cần sửa · <kbd>←</kbd><kbd>→</kbd> trước/sau · <kbd>Space</kbd> phát · <kbd>C</kbd> chép caption · <kbd>Esc</kbd> thoát
        </span>
        <button onClick={onExit}>Thoát</button>
      </div>
      {note && <div className="banner info review-note">{note}</div>}
      {ids.length === 0 ? (
        <div className="empty"><div><h2>Không có video nào chờ duyệt</h2>
          <p>Script chờ duyệt và video đã render nhưng chưa duyệt sẽ hiện ở đây.</p>
          <button onClick={onExit}>Quay lại</button></div></div>
      ) : done ? (
        <div className="empty"><div><h2>Đã xem hết {ids.length} video</h2>
          <p>Bấm ← để xem lại video cuối.</p>
          <button className="primary" onClick={onExit}>Xong</button></div></div>
      ) : (
        <VideoView key={id} id={id} chatRequest={chat} onGone={() => setI(n => n + 1)} onDelete={() => onDelete(id)}/>
      )}
    </div>
  );
}
