import { useEffect, useState } from 'react';
import { api, type Device, type PlayMode } from '../api';
import { deviceTitle } from '../copy';
import { connected, HERE } from '../ear';
import { useTarget } from '../outputs';
import { here, hereName, useHereMode } from '../here';
import { playOn, type Playback } from '../playback';
import { SpeakerChip } from './SpeakerChip';
import { useToast } from './Toast';
import { activeTV, commandTV, tvID, useTVOutputs } from '../tv';
import { tookNote } from '../took';

export function PlaybackTarget({ devices }: { devices: Device[] }) {
  const [target, setTarget] = useTarget(devices);
  return <SpeakerChip devices={devices} value={target} onChange={setTarget} title="播放到" showTitle televisions />;
}

/** The play mode of an output: in shuffle a list does not keep its order. */
export function useOutputMode(target: string): PlayMode | '' {
  const mine = useHereMode();
  useTVOutputs();
  const [speaker, setSpeaker] = useState<PlayMode | ''>('');
  const tv = tvID(target);
  useEffect(() => {
    setSpeaker('');
    if (target === HERE || tv) return;
    let live = true;
    api.controls(target).then((c) => { if (live) setSpeaker(c.mode); }).catch(() => {});
    return () => { live = false; };
  }, [target]);
  if (target === HERE) return mine;
  if (tv) return activeTV(target)?.playback.mode ?? '';
  return speaker;
}

/** Puts an output back to playing lists in their order. */
async function inOrder(target: string) {
  if (target === HERE) { here.mode('loop'); return; }
  const tv = tvID(target);
  if (tv) await commandTV(tv, { action: 'mode', mode: 'loop' });
  else await api.press(target, 'mode', { mode: 'loop' });
}

/** Sends something to the output chosen, and says how it went. */
export function usePlayOn(devices: Device[]) {
  const [target] = useTarget(devices);
  const [busy, setBusy] = useState(false);
  const [toast, say] = useToast();
  const speaker = connected(devices).find((d) => d.device_id === target);
  const tv = activeTV(target);
  const output = tv?.name ?? (speaker ? deviceTitle(speaker) : hereName);
  const go = async (what: Playback, ordered = false) => {
    setBusy(true);
    try {
      if (ordered) await inOrder(target);
      if (await playOn(target, what) && target !== HERE) say({ tone: 'ok', text: tv ? `${output} 已确认播放` : `已送往${output}${tookNote()}` });
      return true;
    } catch (error) {
      say({ tone: 'bad', text: (error as Error).message });
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { target, output, busy, toast, go };
}

const triangle = <svg viewBox="0 0 12 14" width="11" height="13" aria-hidden="true"><path d="M1 1l10 6-10 6z" fill="currentColor" /></svg>;

/** ordered: a list with an order of its own; while the output shuffles, a second button plays it
 *  in that order (and leaves the output so). */
export function Play({ what, title, devices, label, ordered }: { what: Playback; title: string; devices: Device[]; label?: string; ordered?: string }) {
  const { target, output, busy, toast, go } = usePlayOn(devices);
  return <span className={`play ${label ? 'play-label' : ''}`}>
    <button type="button" className={label ? 'btn btn-small' : 'play-btn'} disabled={busy} aria-label={`播放${title}，${output}`} title={`播放到${output}`} onClick={() => go(what)}>
      {busy ? <span className="spinner spinner-tiny" /> : triangle}
      {label}
    </button>
    {label && ordered && <InOrder target={target} output={output} busy={busy} onPlay={() => go(what, true)} text={ordered} />}
    {toast}
  </span>;
}

function InOrder({ target, output, busy, onPlay, text }: { target: string; output: string; busy: boolean; onPlay: () => void; text: string }) {
  if (useOutputMode(target) !== 'shuffle') return null;
  return <button type="button" className="btn btn-small btn-quiet" disabled={busy} title={`${output}现在是随机放；点这里改成按顺序，从头放`} onClick={onPlay}>{text}</button>;
}
