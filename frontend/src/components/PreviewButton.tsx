import {useEffect, useRef, useState} from 'react';

type Kind = 'voice' | 'music';

// One shared player: starting a preview anywhere stops the one already playing.
const player = new Audio();
let owner = 0;
let stopOwner: (() => void) | null = null;
let nextId = 1;

function stopAll() {
  player.pause();
  player.removeAttribute('src');
  player.load();
  stopOwner?.();
  stopOwner = null;
  owner = 0;
}

const failText: Record<Kind, string> = {
  voice: 'Giọng này chưa có mẫu nghe thử',
  music: 'Không phát được file nhạc này',
};

/** "▶ Nghe thử" next to a voice or music picker; plays the voice sample or the track. */
export default function PreviewButton({kind, name}: {kind: Kind; name: string}) {
  const id = useRef(nextId++).current;
  const [playing, setPlaying] = useState(false);
  const [err, setErr] = useState('');

  // A new selection (or leaving the screen) stops this button's preview.
  useEffect(() => {
    setErr('');
    return () => { if (owner === id) stopAll(); };
  }, [kind, name, id]);

  if (!name) return null;

  const toggle = () => {
    if (owner === id) { stopAll(); return; }
    stopAll();
    owner = id;
    stopOwner = () => setPlaying(false);
    setErr('');
    setPlaying(true);
    player.onended = () => { if (owner === id) stopAll(); };
    player.onerror = () => {
      if (owner !== id) return;
      stopAll();
      setErr(failText[kind]);
    };
    player.src = `/media/${kind}/${encodeURIComponent(name)}`;
    player.play().catch(() => { /* onerror reports load failures */ });
  };

  return (
    <span className="preview">
      <button type="button" className="small" onClick={toggle}
              title={kind === 'voice' ? 'Nghe mẫu giọng đọc' : 'Nghe bài nhạc nền'}>
        {playing ? '■ Dừng' : '▶ Nghe thử'}
      </button>
      {err && <span className="small error-text">{err}</span>}
    </span>
  );
}
