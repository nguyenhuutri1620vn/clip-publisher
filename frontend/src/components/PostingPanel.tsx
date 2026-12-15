import {useState} from 'react';
import {api, errText, VideoDetail} from '../api';
import {BrowserOpenURL} from '../../wailsjs/runtime/runtime';

// PostingPanel: the posting pack (FR-5.6). Show the mp4 in Finder, open each platform's upload
// page, then mark it posted (with the post's link if wanted). A platform already posted hides its
// upload button, so a video is not posted twice by mistake.
export default function PostingPanel({d}: {d: VideoDetail}) {
  const id = d.video.id;
  const [links, setLinks] = useState<Record<string, string>>({});
  const [err, setErr] = useState('');
  const run = (p: Promise<unknown>) => { setErr(''); p.catch(e => setErr(errText(e))); };

  return (
    <div className="posting">
      <div className="posting-head">
        <strong>Đăng bài</strong>
        {d.episode > 0 && <span className="dim small">Ep {d.episode}</span>}
        <button onClick={() => run(api.RevealVideoFile(id))} title="Mở Finder và chọn sẵn file mp4 để kéo vào trang đăng">
          Hiện file video
        </button>
      </div>
      {d.video.editable && !d.video.approved && <div className="small warn-text">Video chưa duyệt. Nên xem lại trước khi đăng.</div>}
      {!d.caption && <div className="small warn-text">Chưa có caption. Bấm “Claude viết caption” ở trên.</div>}
      <ul className="posting-list">
        {d.posts.map(p => (
          <li key={p.key}>
            <span className="posting-name">{p.label}</span>
            {p.posted ? (
              <>
                <span className="tag ok">Đã đăng {p.postedAt}</span>
                {p.url && <a href="#" onClick={e => { e.preventDefault(); BrowserOpenURL(p.url); }} className="small posting-link">{p.url}</a>}
                <button className="link-btn small" onClick={() => run(api.UnmarkPosted(id, p.key))}
                        title="Bỏ đánh dấu (đánh dấu nhầm hoặc bài đã gỡ)">Bỏ</button>
              </>
            ) : (
              <>
                <button onClick={() => run(api.OpenUploadPage(p.key))}>Mở trang đăng</button>
                <input type="text" placeholder="Link bài (không bắt buộc)" value={links[p.key] ?? ''}
                       onChange={e => setLinks(l => ({...l, [p.key]: e.target.value}))}/>
                <button className="primary" onClick={() => run(api.MarkPosted(id, p.key, links[p.key] ?? ''))}>Đã đăng</button>
              </>
            )}
          </li>
        ))}
      </ul>
      {err && <div className="banner error">{err}</div>}
    </div>
  );
}
