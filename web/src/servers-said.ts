import { useEffect, useState } from 'react';
import { api } from './api';
import { SERVERS_NAMED, serversSaid } from './route';

// 服务器的名字和角标是从列平台的回答里学来的；直接打开搜索、缺歌这些页时还没人问过，先问一次。
let asked = false;
function askOnce() {
  if (asked) return;
  asked = true;
  api.sources().catch(() => { asked = false; });
}

/** 服务器名字、角标或开关变了就重画；返回值只用来触发重画。 */
export function useServersNamed(): number {
  const [tick, setTick] = useState(0);
  useEffect(() => {
    const on = () => setTick((n) => n + 1);
    addEventListener(SERVERS_NAMED, on);
    askOnce();
    return () => removeEventListener(SERVERS_NAMED, on);
  }, []);
  return tick;
}

/** serversSaid，服务器名字或开关变了就跟着重画。 */
export function useServersSaid(): string {
  useServersNamed();
  return serversSaid();
}
