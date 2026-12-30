import { MiniMaxQuotaSnapshot, MiniMaxQuotaWindow } from '../types';

export type MiniMaxTone = 'healthy' | 'warning' | 'exhausted' | 'inactive';

export const MINIMAX_WINDOW_LABEL = {
  interval: '5 小时',
  weekly: '本周',
} as const;

const MINIMAX_BADGE_CLASS: Record<MiniMaxTone, string> = {
  healthy: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300',
  warning: 'status-warning tone-text tone-surface bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300',
  exhausted: 'bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300',
  inactive: 'bg-neutral-100 text-neutral-600 dark:bg-neutral-800 dark:text-neutral-300',
};

export function getMiniMaxBadgeClass(tone: MiniMaxTone): string {
  return MINIMAX_BADGE_CLASS[tone];
}

/** Server-side status enum: 1 = normal, 2 = exhausted, 3 = unlimited. */
export function isWindowExhausted(window?: MiniMaxQuotaWindow): boolean {
  return window?.status === 2;
}

export function isWindowUnlimited(window?: MiniMaxQuotaWindow): boolean {
  return window?.status === 3;
}

/** Un-boosted remaining percent, clamped to 0-100, or null when the counts are unusable. */
function rawWindowPercent(window?: MiniMaxQuotaWindow): number | null {
  if (!window || !window.hasCounts || window.totalCount <= 0) return null;
  return Math.min(Math.max(window.remainingPercent, 0), 100);
}

/**
 * Display percent for one window. The weekly window is multiplied by the server's
 * boost factor (permille, 1500 => 1.5x) and capped at 200% to stay readable.
 */
export function formatWindowRemaining(
  window?: MiniMaxQuotaWindow,
  boostPermille?: number
): number | null {
  const base = rawWindowPercent(window);
  if (base === null) return null;
  const boost = boostPermille && boostPermille > 0 ? boostPermille / 1000 : 1;
  return Math.min(base * boost, 200);
}

export function formatRemainingPercent(pct: number | null): string {
  if (pct === null) return '—';
  return `${pct >= 100 ? Math.round(pct) : pct.toFixed(1)}%`;
}

export function getWindowBarClass(pct: number | null): string {
  if (pct === null) return 'bg-neutral-300 dark:bg-neutral-700';
  if (pct < 20) return 'bg-rose-500';
  if (pct < 50) return 'status-warning tone-fill bg-amber-500';
  return 'bg-emerald-500';
}

export function formatWindowCounts(window?: MiniMaxQuotaWindow): string {
  if (!window || !window.hasCounts || window.totalCount <= 0) return '—';
  return `${window.remainingCount} / ${window.totalCount}`;
}

export function getMiniMaxStatusBadge(quota?: MiniMaxQuotaSnapshot): {
  label: string;
  tone: MiniMaxTone;
} {
  if (quota?.notSubscribed) return { label: '非订阅密钥', tone: 'inactive' };
  if (quota?.authInvalid) return { label: 'Key 失效', tone: 'exhausted' };
  if (quota?.notInPlan) return { label: '不在当前套餐', tone: 'inactive' };
  if (isWindowExhausted(quota?.interval) || isWindowExhausted(quota?.weekly)) {
    return { label: '额度耗尽', tone: 'exhausted' };
  }

  const percents = [rawWindowPercent(quota?.interval), rawWindowPercent(quota?.weekly)].filter(
    (value): value is number => value !== null
  );
  if (percents.length === 0) {
    return { label: '待刷新', tone: 'inactive' };
  }
  if (Math.min(...percents) < 20) {
    return { label: '额度偏低', tone: 'warning' };
  }
  return { label: '正常', tone: 'healthy' };
}

export function minimaxRegionLabel(region?: string): string {
  return (region || 'global').toLowerCase() === 'china' ? '国内' : '国际';
}

export function minimaxModelLabel(quota?: MiniMaxQuotaSnapshot): string | null {
  const model = quota?.modelName?.trim();
  return model ? model : null;
}
