import {useEffect, useState} from 'react';
import {api, Check, errText, fmtBytes, Settings as S} from '../api';
import {service} from '../../wailsjs/go/models';
import {config} from '../../wailsjs/go/models';
import PreviewButton from './PreviewButton';
import SocialAccounts from './SocialAccounts';

const fields: {key: keyof S; label: string; hint?: string; readOnly?: boolean}[] = [
  {key: 'video_repo', label: 'Thư mục make-video-free'},
  {key: 'video_python', label: 'Python của make-video-free', hint: 'Thường là <thư mục>/.venv/bin/python'},
  {key: 'video3d_repo', label: 'Thư mục make-video-3d', hint: 'Renderer của video 3D'},
  {key: 'video3d_python', label: 'Python của make-video-3d', hint: 'Thường là <thư mục>/.venv/bin/python'},
  {key: 'voice_repo', label: 'Thư mục make-voice-free'},
  {key: 'voice_bin', label: 'Lệnh make-voice-free', hint: 'Thường là <thư mục>/.venv/bin/make-voice-free'},
  {key: 'claude_bin', label: 'Lệnh Claude Code'},
  {key: 'workspace', label: 'Thư mục làm việc', readOnly: true, hint: 'Cố định trong bản này'},
];

export default function Settings() {
  const [s, setS] = useState<S | null>(null);
  const [voices, setVoices] = useState<string[]>([]);
  const [music, setMusic] = useState<string[]>([]);
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [checking, setChecking] = useState(false);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');
  const [plan, setPlan] = useState<service.CleanupResult | null>(null);
  const [cleanMsg, setCleanMsg] = useState('');
  const [cleaning, setCleaning] = useState(false);

  const loadLists = () => {
    api.ListVoices().then(v => setVoices(v ?? [])).catch(() => setVoices([]));
    api.ListMusic().then(m => setMusic(m ?? [])).catch(() => setMusic([]));
  };
  useEffect(() => { api.GetSettings().then(setS); loadLists(); }, []);

  if (!s) return <div className="page dim">Đang tải…</div>;

  const set = (k: keyof S, v: string | number | boolean) => { setS(config.Settings.createFrom({...s, [k]: v})); setMsg(''); };
  const days = s.cleanup_days;
  const previewCleanup = () => {
    setCleanMsg('');
    api.CleanupPreview(days).then(setPlan).catch(e => { setPlan(null); setCleanMsg(errText(e)); });
  };
  const runCleanup = () => {
    setCleaning(true);
    api.Cleanup(days)
      .then(r => {
        setPlan(null);
        const errs = r.errors?.length ? ` · ${r.errors.length} lỗi: ${r.errors.join('; ')}` : '';
        setCleanMsg(`Đã dọn ${r.videos} video, giải phóng ${fmtBytes(r.bytes)}${errs}`);
      })
      .catch(e => setCleanMsg(errText(e)))
      .finally(() => setCleaning(false));
  };
  const save = () => api.SaveSettings(s)
    .then(() => { setMsg('Đã lưu'); setErr(''); loadLists(); })
    .catch(e => setErr(errText(e)));
  const doctor = () => {
    setChecking(true);
    api.RunDoctor().then(setChecks).finally(() => setChecking(false));
  };

  return (
    <div className="page">
      <div className="page-head"><h2>Cài đặt</h2></div>
      <div className="settings">
        <p className="dim" style={{margin: 0}}>
          App gọi 2 project có sẵn trên máy và Claude Code. Đường dẫn sai thì bấm “Kiểm tra công cụ” sẽ thấy ngay.
        </p>

        <div className="group">
          {fields.map(f => (
            <label key={f.key} className="group-row">
              <span>{f.label}</span>
              <input type="text" value={s[f.key] as string} readOnly={f.readOnly} disabled={f.readOnly}
                     onChange={e => set(f.key, e.target.value)}/>
              {f.hint && <span className="hint small dim">{f.hint}</span>}
            </label>
          ))}
        </div>

        <div className="group">
          <label className="group-row">
            <span>Model Claude</span>
            <select value={s.claude_model} onChange={e => set('claude_model', e.target.value)}>
              <option value="haiku">Haiku (nhanh, rẻ)</option>
              <option value="sonnet">Sonnet</option>
              <option value="opus">Opus (mạnh nhất, chậm)</option>
              <option value="default">Theo cài đặt của Claude Code</option>
            </select>
            <span className="hint small dim">Dùng khi viết kịch bản và khi chat sửa script</span>
          </label>
          <label className="group-row">
            <span>Giọng đọc mặc định</span>
            <span className="picker">
              <select value={s.default_voice} onChange={e => set('default_voice', e.target.value)}>
                {voices.map(v => <option key={v} value={v}>{v}</option>)}
              </select>
              <PreviewButton kind="voice" name={s.default_voice}/>
            </span>
          </label>
          <label className="group-row">
            <span>Nhạc nền mặc định</span>
            <span className="picker">
              <select value={s.default_music} onChange={e => set('default_music', e.target.value)}>
                <option value="">Không có nhạc</option>
                {music.map(m => <option key={m} value={m}>{m}</option>)}
              </select>
              <PreviewButton kind="music" name={s.default_music}/>
            </span>
          </label>
          <label className="group-row">
            <span>Âm lượng nhạc nền</span>
            <input type="number" min={0.05} max={2} step={0.05} value={s.music_volume}
                   onChange={e => { setS(config.Settings.createFrom({...s, music_volume: parseFloat(e.target.value) || 0})); setMsg(''); }}/>
            <span className="hint small dim">0.05 đến 2. Mặc định 0.25 (nhỏ hơn giọng đọc); càng nhỏ càng nhẹ.</span>
          </label>
        </div>

        <div className="group">
          <div className="group-row"><strong>Dọn dẹp dung lượng</strong></div>
          <label className="group-row">
            <span>Dọn video không đụng tới quá</span>
            <span>
              <input type="number" min={1} value={days} style={{width: 70}}
                     onChange={e => { set('cleanup_days', Math.max(1, Number(e.target.value) || 1)); setPlan(null); }}/> ngày
            </span>
          </label>
          <label className="group-row">
            <span>Tự dọn khi mở app</span>
            <span><input type="checkbox" checked={s.cleanup_auto} onChange={e => set('cleanup_auto', e.target.checked)}/></span>
            <span className="hint small dim">
              Xoá hẳn mp4, slide, preview và giọng đọc (.wav). Kịch bản, ghi chú, chat được giữ; bấm Render để tạo lại video.
            </span>
          </label>
          <div className="group-row">
            <span/>
            <span>
              {!plan && <button onClick={previewCleanup}>Xem trước</button>}
              {plan && plan.videos === 0 && (
                <span className="dim small">Không có video nào cũ hơn {days} ngày cần dọn. <button onClick={() => setPlan(null)}>OK</button></span>
              )}
              {plan && plan.videos > 0 && (
                <span className="small">
                  {plan.videos} video · {fmtBytes(plan.bytes)} sẽ được giải phóng. Không hoàn tác được.{' '}
                  <button className="danger" onClick={runCleanup} disabled={cleaning}>{cleaning ? 'Đang dọn…' : 'Dọn ngay'}</button>{' '}
                  <button onClick={() => setPlan(null)} disabled={cleaning}>Huỷ</button>
                </span>
              )}
              {cleanMsg && <span className="ok small"> {cleanMsg}</span>}
            </span>
          </div>
        </div>

        <div className="group">
          <label className="group-row">
            <span>Số hình vẽ mới tối đa mỗi video</span>
            <input type="number" min={0} max={30} value={s.max_new_artwork}
                   onChange={e => set('max_new_artwork', Math.max(0, Math.floor(Number(e.target.value) || 0)))}/>
            <span className="hint small dim">Claude vẽ thêm đồ vật, tình tiết mà thư viện chưa có. 0 = không vẽ.</span>
          </label>
          <label className="group-row">
            <span>Cho Claude tự xem lại hình</span>
            <input type="checkbox" checked={s.artwork_self_review}
                   onChange={e => set('artwork_self_review', e.target.checked)}/>
            <span className="hint small dim">Mỗi hình tốn thêm một lần gọi Claude để sửa chỗ chưa rõ.</span>
          </label>
        </div>

        <SocialAccounts/>

        <div className="toolbar">
          <button onClick={doctor} disabled={checking}>{checking ? 'Đang kiểm tra…' : 'Kiểm tra công cụ'}</button>
          <span className="grow"/>
          {msg && <span className="ok small">{msg}</span>}
          <button className="primary" onClick={save}>Lưu</button>
        </div>
        {err && <div className="banner error">{err}</div>}
        {checks && (
          <ul className="checks group">
            {checks.map(c => (
              <li key={c.name}>
                <span className={c.ok ? 'ok' : 'bad'}>{c.ok ? '✓' : '✗'}</span>
                <span>{c.name}</span>
                <span className="dim small selectable">{c.detail}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
