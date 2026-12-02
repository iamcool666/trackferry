// Thin client for the TrackFerry management API. Every mutating request carries the
// CSRF header the server requires for cookie sessions.

export interface UpdateStatus { enabled: boolean; current: string; latest?: string; newer: boolean; url?: string; notes?: string; published?: string; checked_ms?: number; error?: string;
  proxy?: string; installable?: boolean; packaged?: boolean; image?: string; failed?: string; install?: { phase: 'download' | 'check' | 'restart'; done?: number; total?: number; error?: string } }

export interface TVDevice { id: string; name: string; paired_at: string }

export interface TVRef { id?: number; online?: string; title?: string; artist?: string }
export interface TVTrack extends HereListed { online?: string }
export interface TVPlayback { revision: string; entry: string; current: TVRef; index: number; count: number; position_ms: number; duration_ms: number; phase: 'idle' | 'paused' | 'buffering' | 'playing' | 'ended' | 'error'; seekable: boolean; volume?: number; mode: PlayMode; at_ms: number }
export interface TVOutput extends TVDevice { online: boolean; playback: TVPlayback; /** A DLNA or Chromecast device driven as a TV; absent for a TrackFerry TV. */ kind?: CastKind }
export type CastKind = 'dlna' | 'chromecast';
export interface CastDevice { id: string; name: string; kind: CastKind; model?: string; on: boolean; present: boolean; online: boolean }
export interface CastListing { devices: CastDevice[]; scanning: boolean; last_ms?: number; error?: string }
export interface TVSnapshot { playback: TVPlayback; items: TVTrack[] }
export interface TVCommand { action: 'load' | 'insert' | 'play' | 'pause' | 'stop' | 'next' | 'previous' | 'seek' | 'jump' | 'mode' | 'remove' | 'volume'; items?: TVRef[]; index?: number; position_ms?: number; mode?: PlayMode; volume?: number; revision?: string; entry?: string; queue_mode?: 'next' | 'last'; source?: string; source_id?: string; name?: string; track_id?: number; track_ids?: number[] }
export interface TVResult { id: string; state: 'pending' | 'done' | 'failed' | 'superseded'; message?: string }

export interface HomeStatus { enabled: boolean; has_token: boolean; connected: number }
export interface Playing { single: boolean; pool: 'library' | 'favorites'; hours: number }
export type Hush = 'normal' | 'strong' | 'wait';
/** How speakers are listened to: how often Xiaomi is asked what they heard. */
export interface Listening { listen: boolean; interval_ms: number; idle: boolean; idle_ms: number; quiet_min: number; sleep: boolean; sleep_from: string; sleep_to: string; together: boolean; clock?: NasClock }
/** The NAS's clock, which the sleep window is read by. */
export interface NasClock { zone: string; offset_min: number; now_ms: number }
/** One comment from 网易云. */
export interface SongComment { id: number; user: string; text: string; likes: number; at: number }
/** A page of a song's comments; matched is empty when the song was not found. */
export interface CommentsPage { on: boolean; matched?: 'id' | 'original' | 'cover'; by?: string; song?: string; total: number; items: SongComment[]; more: boolean; next?: number }
export interface CommentsPrefs { on: boolean; covers: boolean }
export interface OnlineSong { key: string; source: 'lx' | 'kuwo' | 'kugou' | 'migu' | 'netease'; title: string; artist: string; album?: string; cover?: string; duration_ms: number; restricted: boolean; note?: string }
/** Covers found online for the library: how far it is. */
export interface FillStatus { on: boolean; running: boolean; left: number; asked: number; found: number; last_ms?: number; missing: number }
export interface OnlineOutcome { source: string; state: string; detail?: string }
export interface Playlist { guid: string; name: string }
/** What can be sent to a speaker to play. */
export type Collection = { source: 'favorites' } | { source: 'playlist' | 'album'; id: string } | { source: 'artist'; name: string };
export type Single = { source: 'track'; track_id: number } | { source: 'online'; id: string; title?: string; artist?: string };
export type Sendable = ((Collection | { source: 'picks'; track_ids: number[] }) & { track_id?: number }) | Single;
export type Press = 'play' | 'pause' | 'stop' | 'next' | 'previous' | 'mode' | 'volume' | 'wake' | 'seek';
export type PlayMode = 'loop' | 'shuffle' | 'one';
export interface Controls { state: 'playing' | 'paused' | 'idle'; volume: number | null; mode: PlayMode | ''; queue: { list: string; at: number; total: number; next: string[]; by?: string } | null }

/** A song that comes: where it stands on the list, or which wish it is. */
export interface Coming { wish?: number; at: number; id: number; title: string; artist: string; cover?: string; duration_ms?: number }
export interface Queue { on: boolean; list: string; total: number; aside: boolean; mode: PlayMode | ''; wishes: Coming[]; songs: Coming[]; left: number }
export interface HereListed { id: number; title: string; artist: string; album?: string; cover?: string; duration_ms: number }

export type Mode = 'off' | 'observe' | 'takeover';

export interface Device {
  device_id: string;
  name: string;
  alias: string;
  model: string;
  hardware: string;
  miot_did: string;
  presence: string;
  mode: Mode;
  first_seen_at: string;
  last_seen_at: string;
  in_account: boolean;
  /** config.yaml permits choosing takeover for this speaker. */
  takeover_allowed: boolean;
  /** Wake can be pressed from here. */
  can_wake: boolean;
  /** Xiao AI can be silenced through Mi Home. */
  can_hush: boolean;
  hush: Hush;
  /** Lossless songs reach it as MP3. */
  mp3: boolean;
  /** ffmpeg is there, so mp3 can be turned on. */
  can_mp3: boolean;
  /** 飞牛音乐 is linked: it converts its own songs, ffmpeg or not. */
  feiniu_mp3: boolean;
  /** What this model's firmware does differently. */
  notes: { kind: string; text: string }[];
}

export type SyncOutcome = 'ok' | 'empty' | 'relink_required' | 'error';

export interface SyncInfo {
  at: string;
  outcome: SyncOutcome;
  count: number;
  variant?: string;
  error?: string;
  error_kind?: string;
}

export type QRState = 'pending' | 'confirming' | 'linked' | 'expired' | 'failed';

export interface QRStatus {
  id: string;
  state: QRState;
  expires_at: string;
  error?: string;
  error_kind?: string;
  sync?: SyncInfo;
}

export type PasswordState = 'need_captcha' | 'need_verify' | 'linked';

export interface PasswordStatus {
  id: string;
  state: PasswordState;
  account: string;
  message?: string;
  captcha_rev?: number;
  verify_url?: string;
  verify_type?: 'phone' | 'email';
  expires_at: string;
  sync?: SyncInfo;
}

/** What a finished login (QR or password) reports. */
export interface LinkResult {
  sync?: SyncInfo;
}

export interface Account {
  linked: boolean;
  user_id?: string;
  linked_at?: string;
  token_obtained_at?: string;
  relink_required: boolean;
  last_sync?: SyncInfo;
}

export type NativeNote = '' | 'silent' | 'spoke' | 'playing';

export interface Command {
  id: number;
  device_id: string;
  device_name: string;
  query: string;
  answer: string;
  answer_types: string[];
  upstream_ms: number;
  prev_poll_ms: number;
  seen_ms: number;
  stale: boolean;
  intent_kind: 'song' | 'version' | 'favorite' | 'list' | 'artist' | 'random' | 'control';
  intent_title?: string;
  intent_artist?: string;
  intent_control?: string;
  stage: string;
  native_note: NativeNote;
  /** null until routed (or recorded before routing existed). */
  route: Route | null;
}

/** Online audio: about 128 kbps, or 320 kbps where the platform has it. */
export type Quality = 'standard' | 'high';

export type LayerName = 'library' | 'lx' | 'kuwo' | 'kugou' | 'migu' | 'netease' | 'xiaomi';
export type LayerState = 'hit' | 'miss' | 'ambiguous' | 'restricted' | 'error' | 'timeout' | 'disabled' | 'open' | 'skipped' | 'asking';

export interface Candidate {
  title: string;
  artist: string;
  detail?: string;
  duration_ms?: number;
  cover?: string;
}

export interface Layer {
  name: LayerName;
  state: LayerState;
  ms: number;
  opinion?: boolean;
  detail?: string;
  candidates: Candidate[];
}

/** What a song really plays as, read from the file or the stream. */
/** from: the original's label when this is a smaller copy made of it for the web player. */
export interface SongTech { format: string; kbps?: number; sample_rate?: number; bits?: number; tier: 'hires' | 'lossless' | 'high' | 'standard' | ''; label: string; known: boolean; from?: string }
/** One copy of the song: a file of the library or one platform's. */
export interface SongVersion { track_id?: number; online?: string; source: NonNullable<Route['source']>; title: string; artist: string; album?: string; cover?: string; duration_ms: number; tech: SongTech; error?: string }

export interface Route {
  /** Watch-only: nothing was played. */
  preview: boolean;
  decision: 'local' | 'online' | 'native';
  reason?: string;
  source?: 'library' | 'lx' | 'kuwo' | 'kugou' | 'migu' | 'netease';
  /** For 洛雪: the platform whose song this is, and its name. */
  platform?: string;
  platform_name?: string;
  title?: string;
  artist?: string;
  path?: string;
  track_id?: number;
  /** Key of the online song, to play it again. */
  online?: string;
  cover?: string;
  album?: string;
  duration_ms?: number;
  /** Other singers of the same title in the library. */
  others?: string[];
  list?: string;
  /** What the decision rests on. */
  basis?: { name: string; text: string }[];
  layers: Layer[];
  ms: number;
}

export interface Track {
  id: number;
  path: string;
  root: string;
  size: number;
  title: string;
  artist: string;
  album: string;
  duration_ms: number;
  format: string;
  sample_rate: number;
  bits: number;
  tagged: boolean;
  cover?: string;
  album_id?: string;
  favorite?: boolean;
  added_ms?: number;
  /** Found by one misheard character, as nothing matched what was typed. */
  near?: boolean;
}

export interface Album { id: string; name: string; artist: string; cover: string; tracks: number; added_ms: number }
export interface Artist { name: string; cover: string; tracks: number }
export interface Shelf { newest: Album[] | null; wall: Album[] | null; artists: Artist[] | null; favorites: Track[] | null; picks: Track[] | null; albums: number }

export interface FeiniuServer { base: string; name: string; version: string; gate: boolean }

export interface Feiniu {
  code: boolean;
  linked: boolean;
  base?: string;
  user?: string;
  server?: string;
  version?: string;
  linked_at?: string;
  expired?: boolean;
  error?: string;
}
/** 曲库的两个来源各自的开关，存在服务器上。 */
export interface LibrarySources { feiniu: boolean; folder: boolean; linked: boolean; folder_allowed: boolean; folder_why?: 'packaged' | 'not_docker' | 'missing' }
export interface FeiniuInfo { feiniu: Feiniu; suggested: string; use?: LibrarySources }
export interface PublicURL { url: string; ok: boolean; from: '' | 'page' | 'config'; config: string }
export interface PublicURLCheck { url: string; ok: boolean; why?: 'unreachable' | 'other' | 'status'; status?: number; detail?: string; ms: number }

export interface RootReport {
  name: string;
  tracks: number;
  by_name: number;
  unreadable: number;
  damaged: number;
  error?: string;
  samples: string[];
}

export interface ScanReport {
  started_ms: number;
  finished_ms?: number;
  error?: string;
  added: number;
  removed: number;
  source?: 'feiniu' | 'files';
  total?: number;
  skipped?: number;
  skipped_by?: Record<string, number>;
  skipped_some?: Record<string, string[]>;
  roots: RootReport[];
}

/** The mounted music folder, checked at most once a minute. */
export interface MusicFolder {
  path: string;
  readable: boolean;
  read_only: boolean;
  top_level_entries: number;
  note?: string;
  /** "missing": nothing is mounted there. */
  error?: string;
}

export interface LibraryStatus {
  running: boolean;
  seen: number;
  tracks: number;
  artists: number;
  last: ScanReport | null;
  /** Minutes between two syncs; 0 is never. */
  every_minutes?: number;
  progress?: ScanReport;
  /** The folder has read empty since then (ms) while tracks are still indexed. */
  empty_since?: number;
}

/** A song played from a platform. */
export interface Missing { title: string; artist: string; plays: number; last_ms: number; owned: boolean }
export interface CacheStatus { mounted: boolean; limit_mb: number; bytes: number; songs: number }

export interface NeteaseAccount { linked: boolean; name?: string; vip: boolean; linked_ms?: number; expired: boolean }
export interface NeteaseQR { state: 'waiting' | 'scanned' | 'expired' | 'done'; account: NeteaseAccount }

export interface SourceHealth {
  source: 'kuwo' | 'kugou' | 'migu' | 'netease';
  enabled: boolean;
  ok: number;
  failed: number;
  last_ms: number;
  last_at_ms: number;
  last_error?: string;
  open_until_ms?: number;
}

export interface Intent {
  kind: string;
  title?: string;
  artist?: string;
  control?: string;
}

export type WatchState = 'starting' | 'listening' | 'error' | 'paused' | 'unsupported';

export interface WatchStatus {
  device_id: string;
  name: string;
  state: WatchState;
  last_poll_at?: string;
  last_ok_at?: string;
  error?: string;
  recorded: number;
  ignored: number;
  since: string;
  idle?: boolean;
}

export interface ObserverStatus {
  paused?: string;
  interval_ms: number;
  devices: WatchStatus[];
}

export type RunOutcome = 'running' | 'confirmed' | 'fetched' | 'dispatched' | 'failed' | 'cancelled';

export interface RunStep {
  step: string;
  at_ms: number;
  ok: boolean;
  detail?: string;
}

export interface Guide { verbs: string[]; polite: string[]; tails: string[]; not_music: string[]; controls: Record<string, string[]>; yes: Example[]; no: Example[] }
export interface Example { say: string; then: string; kind: string }
export type Reading = Intent & { verb?: string; word?: string; why: 'song' | 'artist' | 'random' | 'control' | 'version' | 'favorite' | 'list' | 'no_verb' | 'not_music' | 'empty' };

export interface TakeoverRun {
  id: number;
  device_id: string;
  device_name: string;
  command_id?: number;
  kind: 'test' | 'command' | 'push';
  song?: { track_id: number; title: string; artist: string; album?: string; cover?: string; duration_ms?: number; list?: string; online?: string; mp3?: boolean };
  source: string;
  started_ms: number;
  upstream_ms?: number;
  finished_ms?: number;
  outcome: RunOutcome;
  detail?: string;
  steps: RunStep[];
}

export interface Session {
  setup_required: boolean;
  /** 飞牛应用包的安装。 */
  packaged?: boolean;
  /** 还没设密码时服务端直接给的初始化码；只有飞牛应用包会给，设好就没了。 */
  setup_code?: string;
  authenticated: boolean;
  build: { version: string; commit: string };
}

export class ApiError extends Error {
  status: number;
  code: string;
  detail?: string;
  constructor(status: number, code: string, message: string, detail?: string) {
    super(message);
    this.status = status;
    this.code = code;
    this.detail = detail;
  }
}

/** Called when any request finds the session gone, so the app can show the login page. */
let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(f: () => void) {
  onUnauthorized = f;
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = { 'X-Requested-With': 'trackferry' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      credentials: 'same-origin',
      signal,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new ApiError(0, 'offline', '连不上 TrackFerry，请确认 NAS 上的服务在运行');
  }
  if (res.status === 204) return undefined as T;
  let data: any = null;
  try {
    data = await res.json();
  } catch {
    /* non-JSON error page */
  }
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/api/login') && !path.startsWith('/api/password') && !path.startsWith('/api/xiaomi/password') && !(path === '/api/feiniu' && method === 'POST')) onUnauthorized();
    throw new ApiError(res.status, data?.error ?? 'http_' + res.status, data?.message ?? `请求失败（HTTP ${res.status}）`, data?.detail);
  }
  return data as T;
}

export const api = {
  tech: (ref: { track?: number; online?: string; kbps?: number }, signal?: AbortSignal) => request<SongTech>('GET', `/api/tech?${ref.track ? `track=${ref.track}${ref.kbps ? `&kbps=${ref.kbps}` : ''}` : `online=${encodeURIComponent(ref.online ?? '')}`}`, undefined, signal),
  versions: (title: string, artist: string, fresh = false, signal?: AbortSignal) => request<{ versions: SongVersion[] }>('GET', `/api/versions?${new URLSearchParams({ title, artist, ...(fresh ? { fresh: '1' } : {}) })}`, undefined, signal),
  speakerHandoff: (id: string, signal?: AbortSignal) => request<{ run_id: number; items: TVRef[]; tracks: TVTrack[]; index: number; position_ms: number; mode: PlayMode }>('GET', `/api/devices/${encodeURIComponent(id)}/handoff`, undefined, signal),
  speakerReceive: (id: string, items: TVRef[], index: number, position_ms: number, signal?: AbortSignal) => request<{ run_id: number; took?: string }>('POST', `/api/devices/${encodeURIComponent(id)}/handoff`, { items, index, position_ms }, signal),
  speakerHandoffPause: (id: string, run_id: number, signal?: AbortSignal) => request<void>('POST', `/api/devices/${encodeURIComponent(id)}/handoff/pause`, { run_id }, signal),
  tvOutputs: (signal?: AbortSignal) => request<{ devices: TVOutput[]; now_ms?: number; pairing?: { id: string; name: string } | null }>('GET', '/api/tv/outputs', undefined, signal),
  tvSnapshot: (id: string, signal?: AbortSignal) => request<TVSnapshot>('GET', `/api/tv/outputs/${encodeURIComponent(id)}/snapshot`, undefined, signal),
  tvCommand: (id: string, command: TVCommand, signal?: AbortSignal) => request<TVResult>('POST', `/api/tv/outputs/${encodeURIComponent(id)}/commands`, command, signal),
  tvCommandStatus: (id: string, command: string, signal?: AbortSignal) => request<TVResult>('GET', `/api/tv/outputs/${encodeURIComponent(id)}/commands/${encodeURIComponent(command)}`, undefined, signal),
  tvCancel: (id: string, command: string) => request<void>('DELETE', `/api/tv/outputs/${encodeURIComponent(id)}/commands/${encodeURIComponent(command)}`),
  castList: (signal?: AbortSignal) => request<CastListing>('GET', '/api/cast', undefined, signal),
  castScan: () => request<CastListing>('POST', '/api/cast/scan'),
  castSet: (id: string, on: boolean) => request<CastListing>('PUT', `/api/cast/${encodeURIComponent(id)}`, { on }),
  tvDevices: (signal?: AbortSignal) => request<{ devices: TVDevice[] }>('GET', '/api/tv/devices', undefined, signal),
  pairTV: (code: string) => request<TVDevice>('POST', '/api/tv/devices', { code }),
  renameTV: (id: string, name: string) => request<TVDevice>('PUT', `/api/tv/devices/${encodeURIComponent(id)}`, { name }),
  revokeTV: (id: string) => request<void>('DELETE', `/api/tv/devices/${encodeURIComponent(id)}`),
  update: () => request<UpdateStatus>('GET', '/api/update'),
  checkUpdate: () => request<UpdateStatus>('POST', '/api/update'),
  updateProxy: (proxy: string) => request<UpdateStatus>('PUT', '/api/update/proxy', { proxy }),
  installUpdate: () => request<UpdateStatus>('POST', '/api/update/install'),
  session: () => request<Session>('GET', '/api/session'),
  setup: (setup_code: string, password: string) => request('POST', '/api/setup', { setup_code, password }),
  publicURL: () => request<PublicURL>('GET', '/api/public-url'),
  setPublicURL: (url: string) => request<PublicURL>('PUT', '/api/public-url', { url }),
  clearPublicURL: () => request<PublicURL>('PUT', '/api/public-url', { empty: true }),
  checkPublicURL: (url: string) => request<PublicURLCheck>('POST', '/api/public-url/check', { url }),
  login: (password: string, remember: boolean) => request('POST', '/api/login', { password, remember }),
  logout: () => request('POST', '/api/logout'),
  changePassword: (current: string, next: string) => request('POST', '/api/password', { current, new: next }),

  xiaomi: () => request<{ account: Account; qr?: QRStatus }>('GET', '/api/xiaomi'),
  unlink: () => request<{ account: Account }>('DELETE', '/api/xiaomi'),
  startQR: () => request<QRStatus>('POST', '/api/xiaomi/qr'),
  qr: () => request<QRStatus>('GET', '/api/xiaomi/qr'),
  cancelQR: () => request<void>('DELETE', '/api/xiaomi/qr'),
  startPassword: (account: string, password: string) => request<PasswordStatus>('POST', '/api/xiaomi/password', { account, password }),
  passwordStatus: () => request<PasswordStatus>('GET', '/api/xiaomi/password'),
  cancelPassword: () => request<void>('DELETE', '/api/xiaomi/password'),
  submitCaptcha: (code: string) => request<PasswordStatus>('POST', '/api/xiaomi/password/captcha', { code }),
  refreshCaptcha: () => request<PasswordStatus>('POST', '/api/xiaomi/password/captcha/refresh'),
  submitVerify: (code: string) => request<PasswordStatus>('POST', '/api/xiaomi/password/verify', { code }),

  devices: () => request<{ devices: Device[]; takeover_supported: boolean }>('GET', '/api/devices'),
  sync: () => request<{ sync: SyncInfo; devices: Device[]; takeover_supported: boolean }>('POST', '/api/devices/sync'),
  observer: () => request<ObserverStatus>('GET', '/api/observer'),
  commands: (before = 0, limit = 50) => request<{ commands: Command[] }>('GET', `/api/commands?limit=${limit}${before ? `&before=${before}` : ''}`),
  setNativeNote: (id: number, native_note: NativeNote) => request<Command>('PATCH', `/api/commands/${id}`, { native_note }),
  takeoverRuns: (limit = 10) => request<{ runs: TakeoverRun[]; stream_ready: boolean }>('GET', `/api/takeover/runs?limit=${limit}`),
  takeoverTest: (id: string, source: 'tone' | 'library') => request<TakeoverRun>('POST', `/api/devices/${encodeURIComponent(id)}/takeover-test`, { source }),
  library: () => request<{ library: LibraryStatus; every_minutes: number; sources: SourceHealth[]; quality?: Quality; folder?: MusicFolder; use?: LibrarySources; fill?: FillStatus }>('GET', '/api/library'),
  setLibrarySource: (which: 'feiniu' | 'folder', on: boolean) => request<{ sources: LibrarySources }>('PUT', '/api/library/sources', { [which]: on }),
  shelf: () => request<Shelf>('GET', '/api/library/shelf'),
  album: (id: string) => request<{ album: Album; tracks: Track[] }>('GET', `/api/library/albums/${encodeURIComponent(id)}`),
  artist: (name: string) => request<{ artist?: Artist; tracks: Track[] | null }>('GET', `/api/library/artist?name=${encodeURIComponent(name)}`),
  lyrics: (id: number) => request<{ track: Track; lyrics: string; offset_ms?: number; from?: string }>('GET', `/api/library/tracks/${id}/lyrics`),
  comments: (q: { title: string; artist: string; online?: string; tab?: 'hot' | 'new'; offset?: number }, signal?: AbortSignal) => {
    const u = new URLSearchParams({ title: q.title, artist: q.artist, tab: q.tab ?? 'hot', offset: String(q.offset ?? 0) });
    if (q.online) u.set('online', q.online);
    return request<CommentsPage>('GET', `/api/comments?${u}`, undefined, signal);
  },
  commentsSettings: () => request<CommentsPrefs>('GET', '/api/comments/settings'),
  setCommentsSettings: (p: Partial<CommentsPrefs>) => request<CommentsPrefs>('PUT', '/api/comments/settings', p),
  onlineLyrics: (key: string) => request<{ lyrics: string; offset_ms?: number; from?: string }>('GET', `/api/online/lyrics?key=${encodeURIComponent(key)}`),
  setFill: (on: boolean) => request<{ fill: FillStatus }>('PUT', '/api/library/fill', { on }),
  setLyricsOffset: (id: number, offset_ms: number) => request<unknown>('PUT', `/api/library/tracks/${id}/lyrics`, { offset_ms }),
  isFavorite: (id: number) => request<{ favorite: boolean }>('GET', `/api/library/tracks/${id}/favorite`),
  favorite: (id: number, on: boolean) => request<{ favorite: boolean }>('PUT', `/api/library/tracks/${id}/favorite`, { on }),
  feiniu: () => request<FeiniuInfo>('GET', '/api/feiniu'),
  linkFeiniu: (base: string, user: string, password: string, code: string) => request<FeiniuInfo>('POST', '/api/feiniu', { base, user, password, code }),
  discoverFeiniu: () => request<{ servers: FeiniuServer[]; blocked: string[]; relay: boolean }>('GET', '/api/feiniu/discover'),
  unlinkFeiniu: () => request<FeiniuInfo>('DELETE', '/api/feiniu'),
  searchLibrary: (q: string) => request<{ tracks: Track[] | null; artists?: Artist[] | null; albums?: Album[] | null }>('GET', `/api/library/search?q=${encodeURIComponent(q)}`),
  missing: () => request<{ songs: Missing[] }>('GET', '/api/library/missing'),
  dismissMissing: (title: string, artist: string, back = false) => request<{ songs: Missing[] }>('POST', '/api/library/missing/dismiss', { title, artist, back }),
  addToPlaylist: (guid: string, track_id: number) => request<{ changed: boolean }>('POST', `/api/library/playlists/${encodeURIComponent(guid)}/tracks`, { track_id }),
  cache: () => request<CacheStatus>('GET', '/api/cache'),
  setCache: (limit_mb: number) => request<CacheStatus>('PUT', '/api/cache', { limit_mb }),
  clearCache: () => request<CacheStatus>('DELETE', '/api/cache'),
  setEvery: (minutes: number) => request<unknown>('PUT', '/api/library/every', { minutes }),
  scanLibrary: () => request<{ started: boolean }>('POST', '/api/library/scan'),
  forgetEmpty: () => request<{ started: boolean }>('POST', '/api/library/forget-empty'),
  guide: () => request<Guide>('GET', '/api/intent'),
  explain: (text: string) => request<Reading>('POST', '/api/intent', { text }),
  tryRoute: (text: string) => request<{ intent: Intent; route: Route }>('POST', '/api/route/try', { text }),
  netease: () => request<NeteaseAccount>('GET', '/api/sources/netease/account'),
  neteaseLogout: () => request<NeteaseAccount>('DELETE', '/api/sources/netease/account'),
  neteaseSignIn: (cookie: string) => request<NeteaseAccount>('POST', '/api/sources/netease/account', { cookie }),
  neteaseStart: () => request<{ url: string }>('POST', '/api/sources/netease/qr'),
  neteaseQR: () => request<NeteaseQR>('GET', '/api/sources/netease/qr'),
  neteaseCancel: () => request<void>('DELETE', '/api/sources/netease/qr'),
  setQuality: (quality: Quality) => request<{ quality: Quality }>('PUT', '/api/sources/quality', { quality }),
  setSource: (name: string, enabled: boolean) => request<{ sources: SourceHealth[] }>('PATCH', `/api/sources/${name}`, { enabled }),
  setSourceOrder: (order: string[]) => request<{ sources: SourceHealth[] }>('PUT', '/api/sources/order', { order }),
  lx: () => request<{ lx: LxSetting }>('GET', '/api/lx'),
  saveLx: (url: string, user: string, password: string) => request<{ lx: LxSetting; sources: SourceHealth[] }>('PUT', '/api/lx', { url, user, password }),
  press: (id: string, action: Press, with_: { volume?: number; mode?: PlayMode; position?: number; run_id?: number } = {}, signal?: AbortSignal) => request<void>('POST', `/api/devices/${encodeURIComponent(id)}/control`, { action, ...with_ }, signal),
  controls: (id: string) => request<Controls>('GET', `/api/devices/${encodeURIComponent(id)}/control`),
  queue: (id: string, from = 0) => request<Queue>('GET', `/api/devices/${encodeURIComponent(id)}/queue?from=${from}`).then((q) => {
    if (!Array.isArray(q?.songs) || !Array.isArray(q.wishes)) throw new ApiError(502, 'bad_answer', '读不到播放列表，TrackFerry 可能要更新');
    return q;
  }),
  queuePlay: (id: string, s: Coming) => request<void>('POST', `/api/devices/${encodeURIComponent(id)}/queue`, { action: 'play', wish: s.wish, at: s.at, id: s.id }),
  queueRemove: (id: string, s: Coming | null) => request<void>('POST', `/api/devices/${encodeURIComponent(id)}/queue`, s ? { action: 'remove', wish: s.wish, at: s.at, id: s.id } : { action: 'remove', now: true }),
  hereList: (what: { source: string; id?: string; name?: string }) => request<{ list: string; songs: HereListed[] }>('GET', `/api/here?${new URLSearchParams(Object.entries(what).filter(([, v]) => v) as [string, string][])}`),
  home: () => request<HomeStatus>('GET', '/api/home'),
  setHome: (enabled: boolean) => request<HomeStatus>('PUT', '/api/home', { enabled }),
  homeToken: () => request<{ token: string }>('POST', '/api/home/token'),
  setHush: (id: string, hush: Hush) => request<Device>('PATCH', `/api/devices/${encodeURIComponent(id)}`, { hush }),
  setMP3: (id: string, mp3: boolean) => request<Device>('PATCH', `/api/devices/${encodeURIComponent(id)}`, { mp3 }),
  play: (id: string, what: Sendable, signal?: AbortSignal) => request<TakeoverRun & { took?: string }>('POST', `/api/devices/${encodeURIComponent(id)}/play`, what, signal),
  queueSong: (id: string, what: Single, where: 'next' | 'last', signal?: AbortSignal) => request<{ queued?: boolean }>('POST', `/api/devices/${encodeURIComponent(id)}/play`, { ...what, [where]: true }, signal),
  playing: () => request<Playing>('GET', '/api/playing'),
  setPlaying: (p: Partial<Playing>) => request<Playing>('PUT', '/api/playing', p),
  listening: () => request<Listening>('GET', '/api/listening'),
  setListening: (p: Partial<Omit<Listening, 'clock'>>) => request<Listening>('PUT', '/api/listening', p),
  me: () => request<{ name: string }>('GET', '/api/me'),
  rename: (name: string) => request<{ name: string }>('PUT', '/api/me', { name }),
  favorites: (from = 0) => request<{ tracks: Track[] | null; total: number }>('GET', `/api/library/favorites?from=${from}`),
  playlists: () => request<{ playlists: Playlist[]; linked?: boolean }>('GET', '/api/library/playlists'),
  playlist: (guid: string) => request<{ name: string; tracks: Track[]; total: number }>('GET', `/api/library/playlists/${encodeURIComponent(guid)}`),
  searchOnline: (q: string, page = 1) => request<{ songs: OnlineSong[]; sources: OnlineOutcome[]; page?: number; more?: boolean }>('GET', `/api/library/online?q=${encodeURIComponent(q)}&page=${page}`),
  setMode: (id: string, mode: Mode) => request<Device>('PATCH', `/api/devices/${encodeURIComponent(id)}`, { mode }),
};

export function captchaURL(rev: number) {
  return `/api/xiaomi/password/captcha.png?rev=${rev}`;
}

export function qrImageURL(id: string, backup = false) {
  return `/api/xiaomi/qr.png?id=${encodeURIComponent(id)}${backup ? '&backup=1' : ''}`;
}

export interface LxSetting { url: string; user: string; has_password: boolean; ready: boolean }
