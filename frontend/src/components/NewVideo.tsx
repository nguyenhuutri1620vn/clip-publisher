import {useEffect, useState} from 'react';
import {api, errText, FolderScan} from '../api';
import PreviewButton from './PreviewButton';

const sample = `CẢNH 1
Thời gian: 0:00 – 0:04
Hình ảnh: Nền đất tối, một mũi tên đồng ba cạnh nằm giữa khung
Chữ trên hình: TRUYỀN THUYẾT NỎ THẦN… CÓ BẰNG CHỨNG DƯỚI LÒNG ĐẤT
Lời đọc: Truyền thuyết nỏ thần mà ai cũng nghĩ là chuyện cổ tích… hóa ra có bằng chứng nằm ngay dưới lòng đất.

CẢNH 2
…`;

export default function NewVideo({onCreated}: {onCreated: (id: number) => void}) {
  const [text, setText] = useState('');
  const [voices, setVoices] = useState<string[]>([]);
  const [music, setMusic] = useState<string[]>([]);
  const [voice, setVoice] = useState('');
  const [track, setTrack] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [scan, setScan] = useState<FolderScan | null>(null);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [autoRender, setAutoRender] = useState(true);
  const [engine, setEngine] = useState<'2d' | '3d'>('2d');

  useEffect(() => {
    api.GetSettings().then(s => { setVoice(s.default_voice); setTrack(s.default_music); });
    api.ListVoices().then(v => setVoices(v ?? [])).catch(() => {});
    api.ListMusic().then(m => setMusic(m ?? [])).catch(() => {});
  }, []);

  const create = () => {
    setBusy(true);
    setErr('');
    const start = engine === '3d' ? api.CreateVideo3D : api.CreateVideo;
    start(text, voice, track).then(onCreated).catch(e => { setErr(errText(e)); setBusy(false); });
  };

  const pickFolder = () => {
    setErr('');
    api.PickScriptFolder().then(sc => {
      if (!sc.dir) return;
      setScan(sc);
      setPicked(new Set(sc.files.filter(f => !f.problem).map(f => f.path)));
    }).catch(e => setErr(errText(e)));
  };
  const toggle = (path: string) => setPicked(p => {
    const next = new Set(p);
    if (next.has(path)) next.delete(path); else next.add(path);
    return next;
  });
  const createMany = () => {
    if (!scan) return;
    setBusy(true);
    setErr('');
    const paths = scan.files.filter(f => picked.has(f.path)).map(f => f.path);
    api.CreateVideos(paths, voice, track, autoRender)
      .then(ids => onCreated(ids[0]))
      .catch(e => { setErr(errText(e)); setBusy(false); });
  };

  return (
    <div className="page">
      <div className="page-head"><h2>Video mới</h2></div>
      <p className="dim">
        Dán kịch bản theo từng cảnh: Thời gian, Hình ảnh, Chữ trên hình, Lời đọc. Một ý tưởng ngắn cũng được.
        AI sẽ viết script, bạn duyệt rồi mới render.
      </p>
      <div className="new-form">
        <div className="engine-switch" role="radiogroup" aria-label="Kiểu video">
          <button role="radio" aria-checked={engine === '2d'} className={engine === '2d' ? 'on' : ''}
                  disabled={busy} onClick={() => setEngine('2d')}>
            2D sơn mài
          </button>
          <button role="radio" aria-checked={engine === '3d'} className={engine === '3d' ? 'on' : ''}
                  disabled={busy} onClick={() => setEngine('3d')}>
            3D
          </button>
          <span className="dim small">
            {engine === '3d'
              ? 'Phim 3D có nhân vật; mỗi cảnh dẫn thẳng sang cảnh sau (viên đạn bay, sứ giả lên đường, cổng thành mở…). Render lâu hơn 2D.'
              : 'Tranh sơn mài 2D có nhân vật và hoạt cảnh.'}
          </span>
        </div>
        <textarea value={text} onChange={e => setText(e.target.value)} placeholder={sample} autoFocus/>
        <div className="field-row">
          <label className="field">
            Giọng đọc
            <span className="picker">
              <select value={voice} onChange={e => setVoice(e.target.value)}>
                {voices.map(v => <option key={v} value={v}>{v}</option>)}
              </select>
              <PreviewButton kind="voice" name={voice}/>
            </span>
          </label>
          <label className="field">
            Nhạc nền
            <span className="picker">
              <select value={track} onChange={e => setTrack(e.target.value)}>
                <option value="">Không có nhạc</option>
                {music.map(m => <option key={m} value={m}>{m}</option>)}
              </select>
              <PreviewButton kind="music" name={track}/>
            </span>
          </label>
          <button className="primary" disabled={busy || !text.trim()} onClick={create}>
            {busy && !scan ? 'Đang gửi cho AI…' : 'Tạo script'}
          </button>
        </div>
        {err && <div className="banner error">{err}</div>}
      </div>

      <div className="batch">
        <div className="batch-head">
          <div>
            <strong>Nhập nhiều kịch bản từ thư mục</strong>
            <div className="dim small">Mỗi file .md hoặc .txt thành một video, dùng giọng và nhạc chọn ở trên. AI viết lần lượt từng script.</div>
          </div>
          <button onClick={pickFolder} disabled={busy}>{scan ? 'Chọn thư mục khác…' : 'Chọn thư mục…'}</button>
        </div>
        {scan && (
          <>
            <div className="dim small">{scan.dir}</div>
            <ul className="batch-list">
              {scan.files.map(f => (
                <li key={f.path} className={f.problem ? 'off' : ''}>
                  <label>
                    <input type="checkbox" disabled={!!f.problem || busy} checked={picked.has(f.path)} onChange={() => toggle(f.path)}/>
                    <span className="batch-name">{f.name}</span>
                    <span className="batch-title">{f.problem || f.title}</span>
                  </label>
                  {!f.problem && <div className="dim small batch-preview">{f.preview}</div>}
                </li>
              ))}
            </ul>
            <div className="field-row">
              <label className="small">
                <input type="checkbox" checked={autoRender} disabled={busy} onChange={e => setAutoRender(e.target.checked)}/>{' '}
                Render luôn khi script viết xong (bỏ chọn để duyệt script trước)
              </label>
              <button className="primary" disabled={busy || picked.size === 0} onClick={createMany}>
                {busy ? 'Đang tạo…' : `Tạo ${picked.size} video`}
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
