import { useEffect, useState } from 'react';
import { api, ApiError, type SongTech, type SongVersion } from '../api';
import { length, singer } from '../copy';
import { stopLabel } from '../route';
import { Sheet } from './Sheet';
import { SourceIcon } from './SourceIcon';

/** mp3: the speaker got this lossless song converted to 320k MP3, which is what it plays.
 * kbps: the 音质 this browser plays the library at (0: the file as it is). */
export interface QualityRef { track?: number; online?: string; title: string; artist: string; mp3?: boolean; kbps?: number }

/** The web player's 音质 and how to change it. */
export interface RateChoice { value: number; rates: readonly number[]; pick: (kbps: number) => void }

const tierName: Record<SongTech['tier'], string> = { hires: '高解析', lossless: '无损', high: '高品质', standard: '标准', '': '' };

/** The quality the song really plays at; a tap lists the other copies there are and plays one from here. */
export function Quality({ song, onPick, rate }: { song: QualityRef; onPick?: (v: SongVersion) => Promise<void> | void; rate?: RateChoice }) {
  const [tech, setTech] = useState<SongTech | null>(null);
  const [open, setOpen] = useState(false);
  const key = song.track ? `t${song.track}` : song.online ?? '';
  useEffect(() => {
    setTech(null);
    if (!key) return;
    const ctl = new AbortController();
    let tries = 0, t: ReturnType<typeof setTimeout> | undefined;
    const kbps = song.track ? song.kbps : undefined;
    const read = () => api.tech({ track: song.track, online: song.online, kbps }, ctl.signal).then((x) => {
      setTech(x);
      // An online song's bit rate is known once its stream has been fetched; a smaller copy
      // once it has been made, a few seconds after the song is asked for.
      const making = kbps && !x.from && (x.tier === 'hires' || x.tier === 'lossless' || (x.kbps ?? 0) > kbps * 1.1);
      if ((!x.known && song.online || making) && ++tries < 6) t = setTimeout(read, 3000);
    }, () => {});
    read();
    return () => { ctl.abort(); clearTimeout(t); };
  }, [key, song.kbps]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!key || !tech) return null;
  const converted = song.mp3 && (tech.tier === 'hires' || tech.tier === 'lossless');
  return (
    <>
      {tech.from
        ? <button type="button" className={`quality q-${tech.tier || 'plain'}`} onClick={() => setOpen(true)} aria-haspopup="dialog" title={`原文件 ${tech.from}，本机按选的音质放 ${tech.label}；点开换音质或版本`}>
            <b>转码</b>{tech.label}<small> · 原 {tech.from}</small>
          </button>
        : converted
        ? <button type="button" className="quality q-high" onClick={() => setOpen(true)} aria-haspopup="dialog" title={`原文件 ${tech.label}，转成 320k MP3 给音箱；点开换一个版本`}>
            <b>转码</b>MP3 320k<small> · 原 {tech.label}</small>
          </button>
        : <button type="button" className={`quality q-${tech.tier || 'plain'}`} onClick={() => setOpen(true)} aria-haspopup="dialog" title={tech.known ? '换一个版本' : '播放后才读得到码率；点开换一个版本'}>
            {tech.tier === 'hires' || tech.tier === 'lossless' ? <b>{tierName[tech.tier]}</b> : null}{tech.label}
          </button>}
      {open && <Versions song={song} current={key} onPick={onPick} rate={rate} onClose={() => setOpen(false)} />}
    </>
  );
}

function Versions({ song, current, onPick, rate, onClose }: { song: QualityRef; current: string; onPick?: (v: SongVersion) => Promise<void> | void; rate?: RateChoice; onClose: () => void }) {
  const [list, setList] = useState<SongVersion[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [fresh, setFresh] = useState(0);
  useEffect(() => {
    const ctl = new AbortController();
    setList(null);
    api.versions(song.title, song.artist, fresh > 0, ctl.signal).then((x) => { setList(x.versions); setError(null); }, (e) => { if (!ctl.signal.aborted) setError((e as ApiError).message); });
    return () => ctl.abort();
  }, [song.title, song.artist, fresh]);
  const keyOf = (v: SongVersion) => v.track_id ? `t${v.track_id}` : v.online ?? '';
  const pick = async (v: SongVersion) => {
    if (!onPick) return;
    setBusy(keyOf(v));
    try { await onPick(v); onClose(); } catch (e) { setError((e as Error).message); } finally { setBusy(null); }
  };
  return (
    <Sheet title="换个版本" onClose={onClose} className="versions">
      {rate && <RatePicker rate={rate} />}
      <p className="hint">每个版本都实际取过一次，标的是真实格式和码率。{onPick ? '点一下从当前进度接着放，后面排着的歌不变。' : '等这首开始播放后才能换。'}</p>
      {!list && !error && <p className="hint"><span className="spinner spinner-tiny" />正在问曲库和各个平台</p>}
      {error && <p className="field-error" role="alert">{error}</p>}
      {list && list.length === 0 && <p className="hint">曲库和平台都没有同名同歌手的版本</p>}
      {list && list.length > 0 && (
        <ul className="version-list">
          {list.map((v) => {
            const k = keyOf(v), on = k === current;
            return (
              <li key={k || v.source}>
                <button type="button" disabled={on || !!v.error || !onPick || busy !== null} aria-current={on || undefined} onClick={() => pick(v)}>
                  <SourceIcon name={v.source} />
                  <span className="v-main"><b>{[v.title, singer(v.artist)].filter(Boolean).join(' · ')}</b><small>{[stopLabel[v.source], v.album, v.duration_ms ? length(v.duration_ms) : '', v.error].filter(Boolean).join(' · ')}</small></span>
                  <span className={`quality q-${v.tech.tier || 'plain'}`}>{v.error ? '放不了' : v.tech.label || '—'}</span>
                  {on ? <i className="v-now">在放</i> : busy === k ? <span className="spinner spinner-tiny" /> : null}
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {list && <button type="button" className="link" onClick={() => setFresh((n) => n + 1)}>重新查一遍</button>}
    </Sheet>
  );
}

/** The web player's 音质: smaller copies for a slow or far connection, chosen per browser. */
function RatePicker({ rate }: { rate: RateChoice }) {
  return (
    <section className="rate-pick" aria-label="本机音质">
      <div className="rate-head"><b>本机音质</b><small>只管这台设备上的网页播放器</small></div>
      <div className="segmented rate-seg" role="radiogroup">
        {rate.rates.map((k) => (
          <button key={k} type="button" role="radio" aria-checked={k === rate.value} className={`seg${k === rate.value ? ' on' : ''}`} onClick={() => rate.pick(k)}>
            {k ? `${k}k` : '原文件'}
          </button>
        ))}
      </div>
      <p className="hint">{rate.value
        ? `曲库里比 ${rate.value}k 大的歌，转成 ${rate.value}k MP3 再放，从当前进度接着放。每首第一次要等几秒转码，转过的会留一阵；快放完时下一首会提前转好。飞牛里 48kHz 的歌转出来末尾会少一两秒。在线的歌照原样放。`
        : '照原文件放，无损就是无损。在外网、流量或网速不够时，选个小一点的码率，同一首歌接着放不断。'}</p>
    </section>
  );
}
