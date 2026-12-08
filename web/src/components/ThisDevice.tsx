import { useEffect, useState, type FormEvent } from 'react';
import { api, type ApiError } from '../api';
import { PhoneIcon, Setting } from './Setting';

/** What this browser is called. The family shares one password; each phone keeps its own name. */
export function ThisDevice() {
  const [name, setName] = useState('');
  const [draft, setDraft] = useState('');
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [unread, setUnread] = useState('');
  useEffect(() => {
    api.me().then((m) => { setName(m.name); setDraft(m.name); setUnread(m.name ? '' : '服务器没给这台设备起名字，在下面填一个保存即可'); },
      (err: ApiError) => setUnread(err.status === 404 ? '服务器还是旧版本，升级后才有设备名字' : `读不到这台设备的名字：${err.message}`));
  }, []);
  const save = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setMsg(null);
    try {
      const m = await api.rename(draft);
      setName(m.name);
      setDraft(m.name);
      setMsg({ ok: true, text: '已改名' });
    } catch (err) {
      setMsg({ ok: false, text: (err as ApiError).message });
    } finally {
      setBusy(false);
    }
  };
  return (
    <Setting id="me" icon={<PhoneIcon />} title="这台设备" state={name || undefined} light="ok"
      says="全家共用一个密码，每台设备各有名字。往音箱送歌时会写上是谁点的">
      <form className="st-row" onSubmit={save}>
        <span><b>名字</b><small>{name ? '最多 20 个字' : unread || '正在读取名字…'}</small></span>
        <div className="device-row">
          <input value={draft} onChange={(e) => { setDraft(e.target.value); setMsg(null); }} maxLength={20} placeholder="比如：客厅 iPad" aria-label="这台设备的名字" enterKeyHint="done" required />
          <button className="btn" disabled={busy || !draft.trim() || draft.trim() === name}>{busy ? '保存中' : '保存'}</button>
        </div>
      </form>
      {msg && <p className={msg.ok ? 'ok-text' : 'field-error'}>{msg.text}</p>}
      <div className="kept"><div><b>各台设备自己记着的</b><small>播放位置、本机列表、音效和歌词字号只在这台设备上；设置、收藏和歌单全家共用</small></div></div>
    </Setting>
  );
}
