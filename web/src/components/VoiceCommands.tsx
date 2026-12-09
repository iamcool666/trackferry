import { useEffect, useState } from 'react';

type Group = { id: string; title: string; enabled: boolean; words: string[] };

const defaults: Group[] = [
  { id: 'pause', title: '暂停播放', enabled: true, words: ['暂停', '暂停播放', '暂停一下', '先暂停'] },
  { id: 'resume', title: '继续播放', enabled: true, words: ['继续', '继续播放', '接着放', '接着播'] },
  { id: 'next', title: '下一首', enabled: true, words: ['下一首', '下一曲', '切歌', '换一首', '换首歌', '换一首歌', '播放下一首'] },
  { id: 'previous', title: '上一首', enabled: true, words: ['上一首', '上一曲', '播放上一首'] },
  { id: 'stop', title: '停止播放', enabled: true, words: ['停止', '停止播放', '别放了', '关闭音乐', '停止音乐'] },
  { id: 'random', title: '随机播放', enabled: true, words: ['随机播放', '随便放', '随便来', '播放音乐', '播放歌曲', '放点音乐'] },
  { id: 'favorite_add', title: '收藏歌曲', enabled: true, words: ['收藏', '收藏这首歌', '收藏一下', '加入收藏', '添加到收藏'] },
  { id: 'favorite_remove', title: '取消收藏', enabled: true, words: ['取消收藏', '不收藏', '移出收藏', '从收藏里删掉'] },
];

const storageKey = 'trackferry.voice-commands.v1';

function loadGroups(): Group[] {
  try {
    const saved = localStorage.getItem(storageKey);
    if (!saved) return defaults;
    const parsed = JSON.parse(saved) as Group[];
    return defaults.map((d) => {
      const old = parsed.find((x) => x.id === d.id);
      return old && Array.isArray(old.words) ? { ...d, enabled: old.enabled !== false, words: old.words.filter((w) => typeof w === 'string' && w.trim()) } : d;
    });
  } catch {
    return defaults;
  }
}

export function VoiceCommands() {
  const [groups, setGroups] = useState<Group[]>(loadGroups);
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState('');

  useEffect(() => {
    try { localStorage.setItem(storageKey, JSON.stringify(groups)); } catch { /* storage may be unavailable */ }
  }, [groups]);

  const add = (id: string) => {
    const word = draft.trim();
    if (!word) return;
    setGroups((all) => all.map((g) => g.id !== id ? g : { ...g, words: g.words.includes(word) ? g.words : [...g.words, word] }));
    setDraft('');
    setEditing(null);
  };

  return (
    <section className="voice-commands">
      <header className="voice-commands-head">
        <div>
          <h2>自定义语音口令</h2>
          <p>默认口令直接展示，可按动作添加自己的说法。</p>
        </div>
      </header>
      <div className="voice-commands-list">
        {groups.map((group) => (
          <section className="voice-command-group" key={group.id}>
            <div className="voice-command-title">
              <h3>{group.title}</h3>
              <label className="voice-command-switch">
                <input type="checkbox" checked={group.enabled} onChange={(e) => setGroups((all) => all.map((g) => g.id === group.id ? { ...g, enabled: e.target.checked } : g))} />
                <span>{group.enabled ? '启用' : '停用'}</span>
              </label>
            </div>
            <div className="voice-command-tags">
              {group.words.map((word) => (
                <button type="button" className="voice-command-tag" key={word} title="删除口令" onClick={() => setGroups((all) => all.map((g) => g.id === group.id ? { ...g, words: g.words.filter((w) => w !== word) } : g))}>
                  {word}<span aria-hidden="true">×</span>
                </button>
              ))}
              {editing === group.id ? (
                <form className="voice-command-add-form" onSubmit={(e) => { e.preventDefault(); add(group.id); }}>
                  <input autoFocus value={draft} maxLength={30} placeholder="输入口令" onChange={(e) => setDraft(e.target.value)} />
                  <button className="btn btn-small btn-primary" type="submit" disabled={!draft.trim()}>添加</button>
                  <button className="btn btn-small btn-quiet" type="button" onClick={() => { setEditing(null); setDraft(''); }}>取消</button>
                </form>
              ) : (
                <button type="button" className="voice-command-add" onClick={() => { setEditing(group.id); setDraft(''); }}>＋ 添加</button>
              )}
            </div>
          </section>
        ))}
      </div>
      <p className="voice-commands-note">提示：点击口令标签即可删除；每个动作可单独启用或停用。</p>
    </section>
  );
}
