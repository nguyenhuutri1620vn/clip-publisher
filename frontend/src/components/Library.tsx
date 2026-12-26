import {useEffect, useMemo, useState} from 'react';
import {api} from '../api';
import {fmtDuration, fmtRelative, needsReview, VideoSummary} from '../api';
import StatusBadge from './StatusBadge';

type Props = {
  videos: VideoSummary[];
  selected: number | null;
  onSelect: (id: number) => void;
  onNew: () => void;
  onSettings: () => void;
  settingsOpen: boolean;
  onImport: () => void;
  onDelete: (id: number) => void;
  onReview: () => void;
  reviewOpen: boolean;
};

// Status groups of the library filter; 'all' shows everything.
const filters: {key: string; label: string; match: (v: VideoSummary) => boolean}[] = [
  {key: 'all', label: 'Tất cả', match: () => true},
  {key: 'review', label: 'Chờ duyệt', match: needsReview},
  {key: 'running', label: 'Đang chạy', match: v => ['GENERATING_SCRIPT', 'DRAWING_ARTWORK', 'RENDERING'].includes(v.status) || v.queuePos > 0},
  {key: 'ready', label: 'Sẵn sàng', match: v => v.status === 'READY'},
  {key: 'approved', label: 'Đã duyệt', match: v => v.approved},
  {key: 'unposted', label: 'Chưa đăng', match: v => v.approved && (v.posted ?? []).length === 0},
  {key: 'posted', label: 'Đã đăng', match: v => (v.posted ?? []).length > 0},
  {key: 'failed', label: 'Lỗi', match: v => v.status === 'FAILED'},
  {key: 'cleaned', label: 'Đã dọn', match: v => v.cleaned},
];

function fold(s: string): string {
  return s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/gi, 'd').toLowerCase();
}

export default function Library({videos, selected, onSelect, onNew, onSettings, settingsOpen, onImport, onDelete, onReview, reviewOpen}: Props) {
  const [q, setQ] = useState('');
  const [filter, setFilter] = useState('all');
  const [menu, setMenu] = useState<{id: number; x: number; y: number} | null>(null);
  useEffect(() => {
    if (!menu) return;
    const close = () => setMenu(null);
    window.addEventListener('click', close);
    window.addEventListener('blur', close);
    return () => { window.removeEventListener('click', close); window.removeEventListener('blur', close); };
  }, [menu]);
  const shown = useMemo(() => {
    const f = fold(q.trim());
    const match = (filters.find(x => x.key === filter) ?? filters[0]).match;
    return videos.filter(v => match(v) && (!f || fold(v.title).includes(f)));
  }, [videos, q, filter]);
  const count = (key: string) => videos.filter((filters.find(x => x.key === key) ?? filters[0]).match).length;

  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <h1>Thư viện</h1>
        <button className="icon-btn" onClick={onNew} title="Video mới" aria-label="Video mới">+</button>
      </div>
      <div className="sidebar-search">
        <input type="text" placeholder="Tìm kiếm" value={q} onChange={e => setQ(e.target.value)}/>
        <select value={filter} onChange={e => setFilter(e.target.value)} aria-label="Lọc theo trạng thái">
          {filters.map(x => <option key={x.key} value={x.key}>{x.label} ({count(x.key)})</option>)}
        </select>
      </div>
      <div className="list">
        {shown.map(v => (
          <div key={v.id} className={`row ${v.id === selected ? 'active' : ''}`} onClick={() => onSelect(v.id)}
               role="button" tabIndex={0} onKeyDown={e => e.key === 'Enter' && onSelect(v.id)}
               onContextMenu={e => { e.preventDefault(); onSelect(v.id); setMenu({id: v.id, x: e.clientX, y: e.clientY}); }}>
            <div className="thumb" style={{backgroundImage: `url(${v.thumbUrl})`}}/>
            <div>
              <div className="row-title">{v.title || 'Chưa có tiêu đề'}</div>
              <div className="row-meta">
                <StatusBadge status={v.status} queuePos={v.queuePos}/>
                {v.duration > 0 && <span>{fmtDuration(v.duration)}</span>}
                <span>{fmtRelative(v.updatedAt)}</span>
                {!v.editable && <span className="tag">Chỉ xem</span>}
                {v.cleaned && <span className="tag" title="Đã dọn dung lượng · bấm Render để tạo lại">Đã dọn</span>}
                {v.approved && (v.posted ?? []).length === 0 && <span className="tag ok">Đã duyệt</span>}
                {(v.posted ?? []).length > 0 && (
                  <span className="tag ok" title={'Đã đăng: ' + v.posted.join(', ')}>
                    {v.posted.map(p => ({tiktok: 'TT', youtube: 'YT', facebook: 'FB'} as Record<string, string>)[p] ?? p).join(' ')}
                  </span>
                )}
              </div>
            </div>
          </div>
        ))}
        {videos.length > 0 && shown.length === 0 && (
          <p className="dim small" style={{padding: '8px 6px'}}>Không có video nào khớp.</p>
        )}
        {videos.length === 0 && (
          <p className="dim small" style={{padding: '8px 6px'}}>
            Chưa có video. Bấm “+” để tạo, hoặc xuất bản video đã ưng vào make-video-free/final rồi bấm “Quét final”.
          </p>
        )}
      </div>
      {menu && (
        <div className="menu-pop ctx-menu" style={{left: menu.x, top: menu.y}} onClick={e => e.stopPropagation()}>
          <button onClick={() => { api.OpenFolder(menu.id); setMenu(null); }}>Mở thư mục</button>
          <button onClick={() => { api.Hide(menu.id).then(onImport); setMenu(null); }}>Ẩn khỏi thư viện</button>
          <button className="danger" onClick={() => { onDelete(menu.id); setMenu(null); }}>Chuyển vào Thùng rác</button>
        </div>
      )}
      <div className="sidebar-foot">
        <button onClick={onImport} title="Đồng bộ với make-video-free/final">Quét final</button>
        <button onClick={onSettings} className={settingsOpen ? 'primary' : ''}>Cài đặt</button>
        <button onClick={onReview} className={reviewOpen ? 'primary' : ''} disabled={count('review') === 0 && !reviewOpen}
                title="Duyệt liên tiếp các video đang chờ, bằng phím tắt">Duyệt ({count('review')})</button>
      </div>
    </aside>
  );
}
