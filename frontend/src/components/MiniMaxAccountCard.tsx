import React from 'react';
import { AlertCircle, Clock, KeyRound, Pencil, RefreshCw, Trash2 } from 'lucide-react';
import { useNowTick } from '../hooks/useNowTick';
import { useMiniMaxStore } from '../store/useMiniMaxStore';
import { useResetTimeStore } from '../store/useResetTimeStore';
import { MiniMaxAccountDisplay, MiniMaxQuotaWindow } from '../types';
import { adaptiveGridCols } from '../utils/layout';
import { formatRelativeTime } from '../utils/quota';
import {
  MINIMAX_WINDOW_LABEL,
  formatRemainingPercent,
  formatWindowCounts,
  formatWindowRemaining,
  getMiniMaxBadgeClass,
  getMiniMaxStatusBadge,
  getWindowBarClass,
  isWindowUnlimited,
  minimaxRegionLabel,
} from '../utils/minimax';
import { ProviderLogo } from './ProviderLogo';
import { ResetTimeText } from './ResetTimeText';

interface MiniMaxAccountCardProps {
  account: MiniMaxAccountDisplay;
  onEdit: (account: MiniMaxAccountDisplay) => void;
}

interface WindowBlockProps {
  label: string;
  window?: MiniMaxQuotaWindow;
  percent: number | null;
  resetTimeFormat: 'countdown' | 'absolute';
  nowMs: number;
}

const WindowBlock: React.FC<WindowBlockProps> = ({
  label,
  window,
  percent,
  resetTimeFormat,
  nowMs,
}) => {
  const unlimited = isWindowUnlimited(window);
  const width = percent === null ? 0 : Math.min(percent, 100);

  return (
    <div className="rounded-xl border border-neutral-200/75 bg-neutral-50/60 p-3.5 dark:border-neutral-800/80 dark:bg-neutral-950/45">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[11px] font-medium text-neutral-500 dark:text-neutral-400">
          {label}
        </span>
        <span className="font-mono text-lg font-bold tabular-nums text-neutral-900 dark:text-neutral-100">
          {unlimited ? '不限量' : formatRemainingPercent(percent)}
        </span>
      </div>

      <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-neutral-200/80 dark:bg-neutral-800">
        <div
          className={`h-full rounded-full transition-[width] duration-300 ${getWindowBarClass(percent)}`}
          style={{ width: unlimited ? '100%' : `${width}%` }}
        />
      </div>

      <div className="mt-2.5 flex items-center justify-between gap-2 text-[11px] text-neutral-500 dark:text-neutral-400">
        <span className="font-mono tabular-nums">{formatWindowCounts(window)}</span>
        {window?.resetAt && (
          <span className="flex items-center gap-1">
            <Clock className="h-2.5 w-2.5" />
            <ResetTimeText resetTime={window.resetAt} format={resetTimeFormat} nowMs={nowMs} />
          </span>
        )}
      </div>
    </div>
  );
};

export const MiniMaxAccountCard: React.FC<MiniMaxAccountCardProps> = ({ account, onEdit }) => {
  const { refreshingIds, refreshAccount, confirmDeleteAccount } = useMiniMaxStore();
  const resetTimeFormat = useResetTimeStore((s) => s.resetTimeFormat);
  const nowMs = useNowTick();

  const isRefreshing = Boolean(refreshingIds[account.id]);
  const quota = account.quota;
  const status = getMiniMaxStatusBadge(quota);
  const displayName = account.name || account.keyPreview || 'MiniMax 账号';

  const intervalPercent = formatWindowRemaining(quota?.interval);
  const weeklyPercent = formatWindowRemaining(quota?.weekly, quota?.weeklyBoostPermille);

  return (
    <div className="flex w-full flex-col rounded-2xl border border-neutral-200/90 bg-card shadow-xs transition-all duration-150 hover:border-neutral-300 dark:border-neutral-800 dark:bg-neutral-900 dark:hover:border-neutral-700">
      {/* Header */}
      <div className="flex items-start justify-between gap-3 border-b border-neutral-100 px-4 py-3.5 dark:border-neutral-800/80">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <ProviderLogo provider="minimax" size="avatar" />

          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5">
              <span
                className="truncate text-sm font-semibold text-neutral-900 dark:text-neutral-100"
                title={displayName}
              >
                {displayName}
              </span>
              <span
                className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] font-semibold ${getMiniMaxBadgeClass(
                  status.tone
                )}`}
              >
                {status.label}
              </span>
            </div>

            <div className="mt-0.5 flex items-center gap-2 truncate text-[11px] text-neutral-500 dark:text-neutral-400">
              <span className="shrink-0 rounded bg-neutral-100 px-1.5 py-0.5 text-[10px] font-medium dark:bg-neutral-800">
                {minimaxRegionLabel(account.region)}
              </span>
              {account.keyPreview && (
                <>
                  <span className="truncate font-mono text-[10px]" title={account.keyPreview}>
                    {account.keyPreview}
                  </span>
                  <span className="text-neutral-300 dark:text-neutral-700">·</span>
                </>
              )}
              <span className="flex shrink-0 items-center gap-1" title={quota?.lastRefreshedAt}>
                <Clock className="h-2.5 w-2.5" />
                {formatRelativeTime(quota?.lastRefreshedAt, nowMs)}
              </span>
            </div>
          </div>
        </div>

        {/* Actions */}
        <div className="flex shrink-0 items-center gap-1.5">
          <button
            type="button"
            onClick={() => refreshAccount(account.id)}
            disabled={isRefreshing}
            aria-label={`刷新 MiniMax 账号 ${displayName} 额度`}
            title="刷新额度"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-neutral-200 bg-card text-neutral-600 shadow-2xs transition-colors hover:bg-neutral-50 hover:text-neutral-900 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-300 dark:hover:bg-neutral-700 dark:hover:text-neutral-100"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${isRefreshing ? 'animate-spin' : ''}`} />
          </button>
          <button
            type="button"
            onClick={() => onEdit(account)}
            aria-label={`编辑 MiniMax 账号 ${displayName}`}
            title="修改别名、区域或更换 API Key"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-neutral-200 bg-card text-neutral-600 shadow-2xs transition-colors hover:bg-neutral-50 hover:text-neutral-900 active:scale-[0.98] dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-300 dark:hover:bg-neutral-700 dark:hover:text-neutral-100"
          >
            <Pencil className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => confirmDeleteAccount(account)}
            aria-label={`移除 MiniMax 账号 ${displayName}`}
            title="移除账号与本地凭据"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-neutral-200 bg-card text-neutral-500 shadow-2xs transition-colors hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 active:scale-[0.98] dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-400 dark:hover:border-rose-900/50 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {/* Body */}
      <div className="flex flex-1 flex-col gap-3 p-4">
        {quota?.notSubscribed && (
          <div className="rounded-xl border border-dashed border-neutral-200 px-3 py-6 text-center dark:border-neutral-800">
            <KeyRound className="mx-auto h-5 w-5 text-neutral-400 dark:text-neutral-500" />
            <p className="mt-1.5 text-xs text-neutral-500 dark:text-neutral-400">
              非订阅密钥，无额度数据
            </p>
            <p className="mt-1 text-[11px] leading-relaxed text-neutral-400 dark:text-neutral-500">
              sk-api 开头的按量付费密钥不计入 M Plan 额度，本版本暂不查询其余额。
            </p>
            <button
              type="button"
              onClick={() => onEdit(account)}
              className="mt-3 rounded-lg border border-neutral-200 bg-card px-2.5 py-1 text-[11px] font-medium text-neutral-700 hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
            >
              更换为 M Plan 密钥
            </button>
          </div>
        )}

        {quota?.authInvalid && (
          <div className="flex items-center justify-between gap-2.5 rounded-xl border status-warning tone-text tone-surface border-amber-200 bg-amber-50/90 px-3 py-2.5 text-xs text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/45 dark:text-amber-300">
            <span className="inline-flex min-w-0 items-center gap-2">
              <KeyRound className="h-4 w-4 shrink-0" />
              <span className="truncate">
                {quota.errorMessage || 'API Key 无效或已失效，请前往设置更新'}
              </span>
            </span>
            <button
              type="button"
              onClick={() => onEdit(account)}
              className="shrink-0 rounded-lg status-warning tone-fill bg-amber-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-amber-700 dark:bg-amber-500 dark:text-neutral-950 dark:hover:bg-amber-400"
            >
              更新 Key
            </button>
          </div>
        )}

        {quota?.notInPlan && (
          <div className="rounded-xl border border-neutral-200/80 bg-neutral-50/70 px-3 py-2.5 text-xs text-neutral-600 dark:border-neutral-800 dark:bg-neutral-950/50 dark:text-neutral-400">
            当前账号没有该模型的套餐额度（不在当前套餐中）。
          </div>
        )}

        {!quota?.notSubscribed && (
          <div className={`grid gap-3 ${adaptiveGridCols(2, 'grid-cols-1 sm:grid-cols-2')}`}>
            <WindowBlock
              label={MINIMAX_WINDOW_LABEL.interval}
              window={quota?.interval}
              percent={intervalPercent}
              resetTimeFormat={resetTimeFormat}
              nowMs={nowMs}
            />
            <WindowBlock
              label={MINIMAX_WINDOW_LABEL.weekly}
              window={quota?.weekly}
              percent={weeklyPercent}
              resetTimeFormat={resetTimeFormat}
              nowMs={nowMs}
            />
          </div>
        )}

        {!quota?.authInvalid && quota?.errorMessage && (
          <div className="flex items-start gap-2 rounded-lg border border-rose-200/80 bg-rose-50/80 px-3 py-2 text-[11px] text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/35 dark:text-rose-300">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span className="error-message leading-relaxed">{quota.errorMessage}</span>
          </div>
        )}
      </div>
    </div>
  );
};
