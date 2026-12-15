import {useEffect, useState} from 'react';
import {api, errText, VideoDetail} from '../api';
import {ClipboardSetText} from '../../wailsjs/runtime/runtime';

const len = (s: string) => [...s].length;

// CaptionBox: Claude writes the post caption (at most captionMax characters, with the channel's
// hashtags); the owner can edit, save and copy it.
export default function CaptionBox({d}: {d: VideoDetail}) {
  const id = d.video.id;
  const [text, setText] = useState(d.caption);
  const [writing, setWriting] = useState(false);
  const [err, setErr] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => { setText(d.caption); }, [id, d.caption]);

  const n = len(text);
  const over = n > d.captionMax;
  const missing = d.captionTags.filter(t => !text.toLowerCase().includes(t.toLowerCase()));
  const dirty = text !== d.caption;

  const write = () => {
    setWriting(true);
    setErr('');
    api.WriteCaption(id).then(setText).catch(e => setErr(errText(e))).finally(() => setWriting(false));
  };
  const save = () => { setErr(''); api.SaveCaption(id, text).catch(e => setErr(errText(e))); };
  const copy = () => {
    ClipboardSetText(text).then(ok => {
      setCopied(ok);
      if (ok) setTimeout(() => setCopied(false), 1500);
    });
  };

  return (
    <div className="caption-box">
      <div className="caption-head">
        <strong>Caption</strong>
        <span className={'small ' + (over ? 'over' : 'dim')}>{n}/{d.captionMax} ký tự</span>
      </div>
      <textarea value={text} rows={2} disabled={writing} placeholder="Bấm “Claude viết caption” hoặc tự gõ."
                onChange={e => setText(e.target.value)}/>
      {err && <div className="banner error">{err}</div>}
      {text && (over || missing.length > 0) && (
        <div className="small over">
          {[over && `Quá ${d.captionMax} ký tự`, missing.length > 0 && `Thiếu ${missing.join(' ')}`].filter(Boolean).join(' · ')}
        </div>
      )}
      <div className="caption-actions">
        <button onClick={write} disabled={writing}>
          {writing ? 'Claude đang viết…' : d.caption ? 'Viết lại' : 'Claude viết caption'}
        </button>
        {dirty && !writing && <button className="primary" onClick={save}>Lưu</button>}
        <button onClick={copy} disabled={!text || writing}>{copied ? 'Đã sao chép' : 'Sao chép'}</button>
      </div>
    </div>
  );
}
