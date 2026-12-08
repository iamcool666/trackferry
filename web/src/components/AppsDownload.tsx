import { useEffect, useId, useState, type ReactNode } from 'react';
import { api } from '../api';

/**
 * 下载页：电视应用、安卓应用、飞牛应用包。
 *
 * 链接按服务器自己的版本拼——发布时资产名里带版本号，所以不能写死 latest。
 * 拿不到版本、或者是自己编的 dev 版就不显示，免得点出 404。
 * 平时收起，只露一行标题；展开与否记在本机，下次进来保持原样。
 */
const foldKey = 'trackferry.apps-dl.open';

export function AppsDownload({ className = '' }: { className?: string }) {
  const [version, setVersion] = useState('');
  const [open, setOpen] = useState(() => localStorage.getItem(foldKey) === '1');
  const listId = useId();
  const toggle = () => setOpen((o) => {
    try { localStorage.setItem(foldKey, o ? '0' : '1'); } catch { /* 存不下就只在这次生效 */ }
    return !o;
  });

  useEffect(() => {
    api.session().then((s) => setVersion(s.build?.version ?? '')).catch(() => {});
  }, []);

  if (!/^\d+\.\d+\.\d+$/.test(version)) return null;
  const base = `https://github.com/madrays/trackferry/releases/download/v${version}`;
  const items: { title: string; note: string; icon: ReactNode; get: { label: string; file: string; tip: string }[] }[] = [
    {
      title: '安卓手机', note: '锁屏后台照样播',
      icon: <><rect x="7" y="2.5" width="10" height="19" rx="2.4" /><path d="M11 18.5h2" /></>,
      get: [{ label: 'APK', file: `trackferry-app-${version}-arm64.apk`, tip: 'arm64' }],
    },
    {
      title: '电视盒子', note: '大屏看曲库',
      icon: <><rect x="2.5" y="4" width="19" height="13" rx="2" /><path d="M8.5 20.5h7M12 17v3.5" /></>,
      get: [
        { label: '64 位', file: `trackferry-tv-${version}-android-arm64-v8a.apk`, tip: 'arm64-v8a' },
        { label: '32 位', file: `trackferry-tv-${version}-android-armeabi-v7a.apk`, tip: 'armeabi-v7a，拿不准就选它' },
      ],
    },
    {
      title: '飞牛 NAS', note: '应用中心直接装',
      icon: <><rect x="4" y="3" width="16" height="7.5" rx="1.8" /><rect x="4" y="13.5" width="16" height="7.5" rx="1.8" /><path d="M8 6.75h.01M8 17.25h.01M12 6.75h4M12 17.25h4" /></>,
      get: [
        { label: 'x86', file: `trackferry-${version}-fnos-x86.fpk`, tip: 'Intel、AMD 处理器，绝大多数飞牛' },
        { label: 'ARM', file: `trackferry-${version}-fnos-arm.fpk`, tip: 'ARM64 处理器的飞牛' },
      ],
    },
  ];
  const arrow = <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M8 2.5v8M4.5 7.5 8 11l3.5-3.5M3 13.5h10" /></svg>;

  return (
    <section className={`apps-dl ${className}`}>
      <header>
        <button type="button" className="apps-dl-fold" aria-expanded={open} aria-controls={listId} onClick={toggle}>
          <h3>下载应用</h3>
          <small>手机 · 电视 · 飞牛</small>
          <svg className="apps-dl-chev" viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m4 6 4 4 4-4" /></svg>
        </button>
        <a className="apps-dl-all" href="https://github.com/madrays/trackferry/releases" target="_blank" rel="noreferrer"><b>v{version}</b>所有版本 ↗</a>
      </header>
      {open && <div id={listId} className="apps-dl-body">
      <ul>
        {items.map((it) => (
          <li key={it.title}>
            <span className="app-glyph"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{it.icon}</svg></span>
            <div className="app-name"><b>{it.title}</b><small>{it.note}</small></div>
            <div className="app-get">
              {it.get.map((g) => (
                <a key={g.file} href={`${base}/${g.file}`} target="_blank" rel="noreferrer" title={`${g.file}（${g.tip}）`} aria-label={`${it.title} ${g.label}`}>{arrow}{g.label}</a>
              ))}
            </div>
          </li>
        ))}
      </ul>
      <p className="apps-dl-foot">电视盒子拿不准就装 32 位，老盒子也能跑；文件都在 GitHub Releases。</p>
      </div>}
    </section>
  );
}
