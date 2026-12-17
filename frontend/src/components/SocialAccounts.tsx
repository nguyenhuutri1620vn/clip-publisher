import {useEffect, useState} from 'react';
import {api, errText} from '../api';
import {service} from '../../wailsjs/go/models';

const privacyLabel: Record<string, string> = {
  private: 'Riêng tư',
  unlisted: 'Không công khai (ai có link mới xem)',
  public: 'Công khai',
};

function Link({url, children}: {url: string; children: string}) {
  return <a href="#" onClick={e => { e.preventDefault(); api.OpenURL(url); }}>{children}</a>;
}

// SocialAccounts: connect the owner's YouTube channel and Facebook Page for automatic posting.
// Tokens go to the macOS Keychain; nothing here is saved with the "Lưu" button of Settings.
export default function SocialAccounts() {
  const [st, setSt] = useState<service.SocialDTO | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState('');
  const [yt, setYt] = useState({id: '', secret: ''});
  const [fb, setFb] = useState({app: '', secret: '', token: ''});
  const [pages, setPages] = useState<service.FBPageDTO[] | null>(null);
  const [page, setPage] = useState('');

  const load = () => api.SocialStatus().then(setSt).catch(e => setErr(errText(e)));
  useEffect(() => { load(); }, []);
  const run = (what: string, p: Promise<unknown>) => {
    setErr(''); setBusy(what);
    return p.then(load).catch(e => setErr(errText(e))).finally(() => setBusy(''));
  };
  if (!st) return null;

  return (
    <div className="group social">
      <div className="group-row"><strong>Đăng tự động</strong></div>
      <p className="small dim" style={{margin: '0 0 8px'}}>
        Kết nối kênh của bạn để app tự tải video kèm caption lên. Token được giữ trong Keychain của máy, không lưu vào database.
      </p>

      <div className="social-block">
        <div className="social-head">
          <strong>YouTube</strong>
          {st.youtube.connected
            ? <><span className="tag ok">Đã kết nối: {st.youtube.channel}</span>
                <button className="link-btn small" onClick={() => run('yt-off', api.DisconnectYouTube())}>Ngắt kết nối</button></>
            : <span className="dim small">Chưa kết nối</span>}
        </div>
        {st.youtube.connected ? (
          <label className="group-row">
            <span>Video mới đăng ở chế độ</span>
            <select value={st.youtube.privacy} onChange={e => run('yt-privacy', api.SetYouTubePrivacy(e.target.value))}>
              {st.youtube.privacies.map(p => <option key={p} value={p}>{privacyLabel[p] ?? p}</option>)}
            </select>
            <span className="hint small dim">
              Khi project Google chưa qua audit, YouTube luôn khoá video tải lên ở chế độ riêng tư dù bạn chọn gì.
              Nộp đơn audit <Link url="https://support.google.com/youtube/contact/yt_api_form">tại đây</Link>.
            </span>
          </label>
        ) : (
          <>
            <ol className="social-steps small">
              <li><Link url="https://console.cloud.google.com/projectcreate">Tạo project</Link> trên Google Cloud.</li>
              <li>Bật <Link url="https://console.cloud.google.com/apis/library/youtube.googleapis.com">YouTube Data API v3</Link>.</li>
              <li>Mở <Link url="https://console.cloud.google.com/auth/branding">màn hình đồng ý OAuth</Link>, chọn External.
                Ở mục <Link url="https://console.cloud.google.com/auth/audience">Audience</Link>, thêm Gmail của bạn vào <em>Test users</em>
                (ở chế độ Testing, cứ 7 ngày phải kết nối lại). Muốn khỏi kết nối lại thì điền trang chủ và chính sách quyền riêng tư
                ở mục Branding rồi bấm <em>Publish app</em>.</li>
              <li><Link url="https://console.cloud.google.com/auth/clients">Tạo OAuth client</Link> loại <em>Desktop app</em>, rồi chép Client ID và Client secret vào đây.</li>
              <li>Bấm Kết nối. Google sẽ báo app chưa được xác minh: chọn <em>Nâng cao → Đi tới … (không an toàn)</em>, vì app này là của chính bạn.</li>
            </ol>
            <label className="group-row">
              <span>Client ID</span>
              <input type="text" value={yt.id} onChange={e => setYt({...yt, id: e.target.value})}/>
            </label>
            <label className="group-row">
              <span>Client secret</span>
              <input type="password" value={yt.secret} onChange={e => setYt({...yt, secret: e.target.value})}/>
            </label>
            <div className="group-row">
              <span/>
              <span>
                <button className="primary" disabled={!!busy || !yt.id || !yt.secret}
                        onClick={() => run('yt', api.ConnectYouTube(yt.id, yt.secret).then(() => setYt({id: '', secret: ''})))}>
                  {busy === 'yt' ? 'Đang chờ bạn đăng nhập trong trình duyệt…' : 'Kết nối YouTube'}
                </button>
                {busy === 'yt' && (
                  <button className="link-btn small" onClick={() => api.CancelConnectYouTube()}>Huỷ</button>
                )}
              </span>
            </div>
          </>
        )}
      </div>

      <div className="social-block">
        <div className="social-head">
          <strong>Facebook (Reels trên Page)</strong>
          {st.facebook.connected
            ? <><span className="tag ok">Đã kết nối: {st.facebook.page}</span>
                <button className="link-btn small" onClick={() => run('fb-off', api.DisconnectFacebook())}>Ngắt kết nối</button></>
            : <span className="dim small">Chưa kết nối</span>}
        </div>
        {st.facebook.connected ? (
          <div className="small dim">Reel đăng công khai trên Page. Facebook chỉ nhận video dài 3 đến 90 giây, tối đa 30 reel mỗi ngày.</div>
        ) : (
          <>
            <ol className="social-steps small">
              <li><Link url="https://developers.facebook.com/apps/creation/">Tạo Meta app</Link>.
                Chọn use case quản lý Page, giữ app ở chế độ Development. Bạn là admin của app nên thường không phải chờ Meta duyệt.</li>
              <li>Trong App settings → Basic, chép App ID và App secret.</li>
              <li>Mở <Link url="https://developers.facebook.com/tools/explorer/">Graph API Explorer</Link> và chọn app vừa tạo.
                Thêm quyền {st.permissions.join(', ')}. Bấm <em>Generate Access Token</em>, chọn Page của kênh, rồi chép token.</li>
              <li>Dán vào đây, bấm “Lấy danh sách Page”, chọn Page rồi bấm Kết nối.
                App chỉ dùng App secret để đổi sang token dài hạn và không lưu lại.</li>
            </ol>
            <label className="group-row">
              <span>App ID</span>
              <input type="text" value={fb.app} onChange={e => setFb({...fb, app: e.target.value})}/>
            </label>
            <label className="group-row">
              <span>App secret</span>
              <input type="password" value={fb.secret} onChange={e => setFb({...fb, secret: e.target.value})}/>
            </label>
            <label className="group-row">
              <span>User token</span>
              <input type="password" value={fb.token} onChange={e => setFb({...fb, token: e.target.value})}/>
            </label>
            <div className="group-row">
              <span/>
              <span className="social-actions">
                <button disabled={!!busy || !fb.app || !fb.secret || !fb.token}
                        onClick={() => run('fb-pages', api.FacebookPages(fb.app, fb.secret, fb.token).then(ps => {
                          setPages(ps ?? []);
                          setPage(ps?.[0]?.id ?? '');
                        }))}>
                  {busy === 'fb-pages' ? 'Đang lấy…' : 'Lấy danh sách Page'}
                </button>
                {pages && pages.length > 0 && (
                  <>
                    <select value={page} onChange={e => setPage(e.target.value)}>
                      {pages.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
                    </select>
                    <button className="primary" disabled={!!busy || !page}
                            onClick={() => run('fb', api.ConnectFacebook(page).then(() => {
                              setFb({app: '', secret: '', token: ''});
                              setPages(null);
                            }))}>
                      {busy === 'fb' ? 'Đang kết nối…' : 'Kết nối'}
                    </button>
                  </>
                )}
              </span>
            </div>
          </>
        )}
      </div>
      {err && <div className="banner error">{err}</div>}
    </div>
  );
}
