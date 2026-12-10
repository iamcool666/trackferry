import { useEffect, useState } from 'react';
import { api, ApiError, type VoiceCommandGroup } from '../api';
import { Sheet } from './Sheet';

export function VoiceCommands() {
  const [groups, setGroups] = useState<VoiceCommandGroup[]>([]);
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);

  const load = async () => {
    setLoading(true);
    try {
      const result = await api.voiceCommands();
      setGroups(result.groups);
      setError(null);
    } catch (e) {
      setError((e as ApiError).message || '读取语音口令失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { void load(); }, []);

  const persist = async (next: VoiceCommandGroup[]) => {
    setGroups(next);
    setSaving(true);
    setError(null);
    try {
      const result = await api.saveVoiceCommands(next);
      setGroups(result.groups);
    } catch (e) {
      setError((e as ApiError).message || '保存失败，请重试');
      await load();
    } finally {
      setSaving(false);
    }
  };

  const change = (id: string, update: (group: VoiceCommandGroup) => VoiceCommandGroup) => {
    void persist(groups.map((g) => g.id === id ? update(g) : g));
  };

  const add = (id: string) => {
    const word = draft.trim();
    if (!word || saving) return;
    const group = groups.find((g) => g.id === id);
    if (!group) return;
    if (group.words.some((w) => w.trim() === word)) {
      setError('这个口令已经存在');
      return;
    }
    change(id, (g) => ({ ...g, words: [...g.words, word] }));
    setDraft('');
    setEditing(null);
  };

  const enabled = groups.filter((g) => g.enabled).length;
  const icon = <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><rect x="9" y="3" width="6" height="12" rx="3"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5V21m-4 0h8"/></svg>;

  return (
    <>
      <ul className="spk-list voice-command-entry-list">
        <li className="spk-row voice-command-row">
          <button type="button" onClick={() => { if (error) void load(); setOpen(true); }} aria-haspopup="dialog" aria-expanded={open}>
            <span className="voice-command-symbol" aria-hidden="true">{icon}</span>
            <span className="spk-main">
              <b>自定义语音口令</b>
              <small><span className={loading || error ? 'off-dot' : 'on-dot'} />{loading ? '读取中' : error ? '读取失败，点击重试' : `${enabled} 项启用`}</small>
            </span>
            <span className="spk-mode">设置</span>
            <svg className="spk-go" viewBox="0 0 8 12" width="8" height="12" aria-hidden="true"><path d="M1.5 1l5 5-5 5" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" /></svg>
          </button>
        </li>
      </ul>

      {open && (
        <Sheet title="自定义语音口令" onClose={() => { setOpen(false); setEditing(null); setDraft(''); }} className="voice-command-sheet">
          <div className="voice-commands">
            <p className="voice-command-intro">默认口令直接展示，可按动作添加自己的说法。</p>
            {loading && <p className="muted">正在读取语音口令…</p>}
            {error && <p className="voice-commands-note" role="alert">{error}</p>}
            <div className="voice-commands-list">
              {groups.map((group) => (
                <section className="voice-command-group" key={group.id}>
                  <div className="voice-command-title">
                    <h3>{group.title}</h3>
                    <span className="voice-command-state">{group.enabled ? '启用' : '已关闭'}</span>
                    <label className="switch">
                      <input type="checkbox" role="switch" checked={group.enabled} disabled={saving} onChange={(e) => change(group.id, (g) => ({ ...g, enabled: e.target.checked }))} aria-label={`启用${group.title}`} />
                      <span />
                    </label>
                  </div>
                  <div className="voice-command-tags">
                    {group.words.map((word) => (
                      <button type="button" className="voice-command-tag" key={word} title="删除口令" disabled={saving} onClick={() => change(group.id, (g) => ({ ...g, words: g.words.filter((w) => w !== word) }))}>
                        {word}<span aria-hidden="true">×</span>
                      </button>
                    ))}
                    {editing === group.id ? (
                      <form className="voice-command-add-form" onSubmit={(e) => { e.preventDefault(); add(group.id); }}>
                        <input autoFocus value={draft} maxLength={30} placeholder="输入口令" disabled={saving} onChange={(e) => setDraft(e.target.value)} />
                        <button className="btn btn-small btn-primary" type="submit" disabled={!draft.trim() || saving}>添加</button>
                        <button className="btn btn-small btn-quiet" type="button" disabled={saving} onClick={() => { setEditing(null); setDraft(''); }}>取消</button>
                      </form>
                    ) : (
                      <button type="button" className="voice-command-add" disabled={saving} onClick={() => { setEditing(group.id); setDraft(''); }}>＋ 添加口令</button>
                    )}
                  </div>
                </section>
              ))}
            </div>
            <p className="voice-commands-note">{saving ? '正在保存…' : '点击任意口令标签即可删除；每个动作可单独启用或停用。'}</p>
          </div>
        </Sheet>
      )}
    </>
  );
}
