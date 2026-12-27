import {useEffect, useState} from 'react';
import {api, errText, Settings as S} from '../api';

type Provider = {id: string; label: string; hint: string; key?: boolean; models: string[]};

const providers: Provider[] = [
  {id: 'claude', label: 'Claude Code', hint: 'Cần gói Claude và lệnh claude trên máy.', models: []},
  {id: 'gemini', label: 'Google Gemini', key: true, models: ['gemini-helium', 'gemini-4-hydrogen', 'gemini-3.5-flash-lite', 'gemini-3.1-flash-lite'],
    hint: 'Có bậc miễn phí, giới hạn số lượt gọi mỗi ngày. Lấy API key ở aistudio.google.com. Ở bậc miễn phí, Google được dùng nội dung bạn gửi để cải thiện sản phẩm.'},
  {id: 'ollama', label: 'Ollama (chạy trên máy này)', models: ['qwen3:8b'],
    hint: 'Miễn phí, không cần mạng, nhưng chậm và viết kém hơn. Máy 16 GB chỉ nên dùng cho kịch bản 3D: đề bài của video 2D quá dài.'},
  {id: 'openai', label: 'Dịch vụ khác (chuẩn OpenAI)', key: true, models: [],
    hint: 'OpenRouter, Groq, DeepSeek, LM Studio… Điền địa chỉ, API key và tên model của dịch vụ đó.'},
];

// AISettings picks who writes scripts, captions and drawings. Keys go straight to the Keychain.
export default function AISettings({s, set}: {s: S; set: (patch: Partial<S>) => void}) {
  const p = providers.find(x => x.id === s.ai_provider) ?? providers[0];
  const [hasKey, setHasKey] = useState(false);
  const [key, setKey] = useState('');
  const [found, setFound] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');

  useEffect(() => {
    setKey(''); setFound([]); setMsg(''); setErr(''); setHasKey(false);
    if (p.key) api.HasAIKey(p.id).then(setHasKey).catch(e => setErr(errText(e)));
  }, [p.id]);

  const saveKey = (v: string) => api.SetAIKey(p.id, v)
    .then(() => { setHasKey(v !== ''); setKey(''); setErr(''); setMsg(v ? 'Đã lưu key vào Keychain' : 'Đã xoá key'); })
    .catch(e => { setMsg(''); setErr(errText(e)); });
  const connect = () => {
    setBusy(true); setMsg(''); setErr('');
    api.ListAIModels(s)
      .then(m => { setFound(m ?? []); setMsg(m?.length ? `Kết nối được, có ${m.length} model` : 'Kết nối được nhưng chưa có model nào'); })
      .catch(e => setErr(errText(e)))
      .finally(() => setBusy(false));
  };
  const models = found.length ? found : p.models;

  return (
    <div className="group">
      <label className="group-row">
        <span>AI viết kịch bản</span>
        <select value={p.id} onChange={e => set({ai_provider: e.target.value, ai_model: '', ai_base_url: ''})}>
          {providers.map(x => <option key={x.id} value={x.id}>{x.label}</option>)}
        </select>
        <span className="hint small dim">{p.hint}</span>
      </label>
      {p.id === 'claude' && (
        <label className="group-row">
          <span>Model Claude</span>
          <select value={s.claude_model} onChange={e => set({claude_model: e.target.value})}>
            <option value="haiku">Haiku (nhanh, rẻ)</option>
            <option value="sonnet">Sonnet</option>
            <option value="opus">Opus (mạnh nhất, chậm)</option>
            <option value="default">Theo cài đặt của Claude Code</option>
          </select>
          <span className="hint small dim">Dùng khi viết kịch bản, viết caption và khi chat sửa script</span>
        </label>
      )}
      {p.id === 'openai' && (
        <label className="group-row">
          <span>Địa chỉ dịch vụ</span>
          <input type="text" value={s.ai_base_url} placeholder="https://openrouter.ai/api/v1"
                 onChange={e => set({ai_base_url: e.target.value.trim()})}/>
        </label>
      )}
      {p.key && (
        <div className="group-row">
          <span>API key</span>
          <span className="picker">
            <input type="password" value={key} autoComplete="off" aria-label="API key"
                   placeholder={hasKey ? 'Đã lưu. Dán key mới để thay' : 'Dán API key vào đây'} onChange={e => setKey(e.target.value)}/>
            <button onClick={() => saveKey(key)} disabled={!key.trim()}>Lưu key</button>
            {hasKey && <button onClick={() => saveKey('')}>Xoá key</button>}
          </span>
          <span className="hint small dim">Key cất trong Keychain của máy, không nằm trong file cài đặt.</span>
        </div>
      )}
      {p.id !== 'claude' && (
        <div className="group-row">
          <span>Model</span>
          <span className="picker">
            <input type="text" list="ai-models" value={s.ai_model} placeholder={p.models[0] ?? 'Tên model'} aria-label="Model AI"
                   onChange={e => set({ai_model: e.target.value.trim()})}/>
            <datalist id="ai-models">{models.map(m => <option key={m} value={m}/>)}</datalist>
            <button onClick={connect} disabled={busy}>{busy ? 'Đang kết nối…' : 'Thử kết nối'}</button>
          </span>
          <span className={'hint small ' + (err ? 'bad' : msg ? 'ok' : 'dim')}>
            {err || msg || (p.models[0] ? `Để trống thì dùng ${p.models[0]}. Bấm “Thử kết nối” để lấy danh sách model.` : 'Bấm “Thử kết nối” để lấy danh sách model.')}
          </span>
        </div>
      )}
    </div>
  );
}
