import type { WriteTarget } from '../api';

export function WriteResults({ targets }: { targets: WriteTarget[] }) {
  return <ul className="write-results">
    {targets.map((target) => <li key={target.id}>
      <b>{target.name}</b>
      <small className={target.status === 'failed' ? 'field-error' : 'muted'}>
        {target.message || (target.status === 'changed' ? '已更新' : '已是所选状态')}
      </small>
    </li>)}
  </ul>;
}
