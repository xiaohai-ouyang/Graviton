import { useEffect, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { api, parseError } from '../../services/api';
import type { QuotaRefreshSettings } from '../../types';

const intervals = [
  ['currentMinutes', 'Antigravity 当前账号'],
  ['otherMinutes', 'Antigravity 其他账号'],
  ['qianwenMinutes', '千问'],
  ['deepSeekMinutes', 'DeepSeek'],
  ['miniMaxMinutes', 'MiniMax'],
] as const;

export function QuotaRefreshSection({ highlight }: { highlight: string }) {
  const [saved, setSaved] = useState<QuotaRefreshSettings>();
  const [draft, setDraft] = useState<QuotaRefreshSettings>();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    api.getQuotaRefreshSettings().then((config) => {
      if (!active) return;
      setSaved(config);
      setDraft(config);
    }).catch((e) => {
      if (active) setError(parseError(e).message);
    });
    return () => { active = false; };
  }, []);

  const dirty = draft && saved && (draft.enabled !== saved.enabled ||
    intervals.some(([key]) => draft[key] !== saved[key]));
  const invalid = draft && intervals.some(([key]) =>
    !Number.isInteger(draft[key]) || draft[key] < 0 || draft[key] > 1440);

  async function save() {
    if (!draft || invalid || saving) return;
    setSaving(true);
    setError('');
    try {
      await api.saveQuotaRefreshSettings(draft);
      setSaved(draft);
    } catch (e) {
      setError(parseError(e).message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="rounded-2xl border border-neutral-200/80 bg-card/90 p-5 shadow-2xs dark:border-neutral-800 dark:bg-neutral-900/60">
      <div data-settings-entry-id="quota-refresh" className={`-m-2 p-2 transition-colors ${highlight}`}>
        <div className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-neutral-100 dark:bg-neutral-800">
              <RefreshCw className="h-4 w-4" />
            </div>
            <h3 className="text-sm font-semibold">AI 账号自动刷新</h3>
          </div>
          {draft && (
            <button
              type="button"
              role="switch"
              aria-checked={draft.enabled}
              aria-label="AI 账号自动刷新"
              disabled={saving}
              onClick={() => setDraft({ ...draft, enabled: !draft.enabled })}
              className={`inline-flex h-6 w-11 shrink-0 items-center rounded-full border-2 border-transparent transition-colors ${
                draft.enabled ? 'bg-switch-on' : 'bg-neutral-200 dark:bg-neutral-700'
              }`}
            >
              <span className={`h-5 w-5 rounded-full bg-white shadow-xs transition-transform dark:bg-neutral-900 ${draft.enabled ? 'translate-x-5' : 'translate-x-0'}`} />
            </button>
          )}
        </div>
        {draft && (
          <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
            <fieldset disabled={!draft.enabled || saving} className="mt-4 space-y-2.5 border-t border-neutral-100 pt-4 disabled:opacity-50 dark:border-neutral-800">
              {intervals.map(([key, label]) => (
                <label key={key} className="flex items-center justify-between gap-3 text-xs">
                  {label}
                  <span className="flex items-center gap-2 text-neutral-500">
                    <input
                      type="number" inputMode="numeric" min={0} max={1440} step={1} required
                      value={Number.isNaN(draft[key]) ? '' : draft[key]}
                      onChange={(e) => setDraft({ ...draft, [key]: e.currentTarget.valueAsNumber })}
                      onWheel={(e) => e.currentTarget.blur()}
                      className="w-20 rounded-lg border border-neutral-200 bg-neutral-50 px-2.5 py-1.5 text-right tabular-nums text-neutral-900 focus:border-neutral-400 focus:outline-hidden focus:ring-1 focus:ring-ring/40 invalid:border-rose-500 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-100 dark:focus:border-neutral-500"
                    />
                    分钟
                  </span>
                </label>
              ))}
            </fieldset>
            <div className="mt-4 flex items-center justify-between gap-3">
              <span className={`text-xs ${invalid ? 'text-rose-500' : 'text-neutral-500'}`}>
                {invalid ? '请输入 0 到 1440 之间的整数' : '间隔设为 0 可暂停该项自动刷新'}
              </span>
              <button type="submit" disabled={saving || !dirty || invalid}
                className="shrink-0 rounded-lg bg-action px-3 py-2 text-xs font-medium text-action-foreground disabled:opacity-40">
                {saving ? '保存中…' : '保存设置'}
              </button>
            </div>
          </form>
        )}
        {error && <p role="alert" className="mt-2 text-xs text-rose-500">{error}</p>}
      </div>
    </section>
  );
}
