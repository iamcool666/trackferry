import { useEffect, useState } from 'react';
import { api, ApiError, type OnlineOutcome, type OnlineSong } from '../api';

export type OnlineFound = { songs: OnlineSong[]; sources: OnlineOutcome[]; page?: number; more?: boolean };
export const isDown = (s: OnlineOutcome) => s.state === 'error' || s.state === 'open';
const ONLINE_KEPT = 5 * 60_000;
const keptOnline = new Map<string, { at: number; res: OnlineFound }>();
/** What the online sources answered a short while ago. */
function answered(q: string) {
  const k = keptOnline.get(q);
  return k && Date.now() - k.at < ONLINE_KEPT ? k.res : null;
}

/** Songs the online sources know for q. They are asked only when the listener says so: asked is
    what for, and a higher turn asks again. */
export function useOnline(q: string, asked: string, turn: number) {
  const [res, setRes] = useState<OnlineFound | null>(() => answered(q));
  const [busy, setBusy] = useState(false);
  const [paging, setPaging] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const keep = (k: string, r: OnlineFound) => {
    if (r.sources.some(isDown)) return;
    if (keptOnline.size >= 30) keptOnline.delete(keptOnline.keys().next().value!);
    keptOnline.set(k, { at: Date.now(), res: r });
  };
  useEffect(() => {
    let on = true;
    const had = q ? answered(q) : null;
    setRes(had);
    setError(null);
    setBusy(false);
    setPaging(false);
    if (!q || had || asked !== q) return;
    setBusy(true);
    api.searchOnline(q).then((r) => {
      keep(q, r);
      if (on) { setRes(r); setBusy(false); }
    }, (e) => { if (on) { setError((e as ApiError).message); setBusy(false); } });
    return () => { on = false; };
  }, [q, asked, turn]);
  /** The next page from every platform, added below; a song already shown is not repeated. */
  const more = async () => {
    if (!res?.more || paging) return;
    const at = q;
    setPaging(true);
    setError(null);
    try {
      const r = await api.searchOnline(at, (res.page ?? 1) + 1);
      const seen = new Set(res.songs.map((s) => s.key));
      const next = { ...res, songs: [...res.songs, ...r.songs.filter((s) => !seen.has(s.key))], page: r.page, more: r.more && r.songs.some((s) => !seen.has(s.key)) };
      keep(at, next);
      setRes((x) => (x === res ? next : x));
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setPaging(false);
    }
  };
  return { res, busy, error, paging, more, down: res?.sources.filter(isDown) ?? [] };
}
