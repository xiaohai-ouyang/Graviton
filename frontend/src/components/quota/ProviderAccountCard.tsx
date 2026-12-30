import React from 'react';
import {
  AlertCircle,
  ArrowRightLeft,
  CheckCircle2,
  ChevronRight,
  Clock,
  KeyRound,
  Loader2,
  PackageX,
  RefreshCw,
} from 'lucide-react';
import { useNowTick } from '../../hooks/useNowTick';
import { useResetTimeStore } from '../../store/useResetTimeStore';
import { formatRelativeTime } from '../../utils/quota';
import { filterAccountBlocks } from './adapters';
import { AccountAvatar, AccountBlocksView, getQuotaBadgeClass } from './blocks';
import type { AccountViewModel } from './types';

interface ProviderAccountCardProps {
  account: AccountViewModel;
  poolFilter: string;
  onOpenDetail: (accountId: string) => void;
}

export const ProviderAccountCard: React.FC<ProviderAccountCardProps> = ({
  account,
  poolFilter,
  onOpenDetail,
}) => {
  const resetTimeFormat = useResetTimeStore((s) => s.resetTimeFormat);
  const nowMs = useNowTick();

  const switchCap = account.switchCapability;
  const isBusy = account.isRefreshing || Boolean(switchCap?.isSwitching);
  const visibleBlocks = filterAccountBlocks(account.blocks, poolFilter);

  return (
    <div
      className={`group/card flex w-full flex-col rounded-2xl border bg-card transition-all duration-150 dark:bg-neutral-900 ${
        account.isCurrent
          ? 'border-emerald-500/80 ring-1 ring-emerald-500/30 shadow-sm dark:border-emerald-500/60 dark:ring-emerald-500/20'
          : 'border-neutral-200/90 shadow-xs hover:border-neutral-300 dark:border-neutral-800 dark:hover:border-neutral-700'
      }`}
    >
      {/* Card Header: Identity & Unified Actions (Refresh + optional Switch) */}
      <div className="flex items-start justify-between gap-3 border-b border-neutral-100 px-4 py-3.5 dark:border-neutral-800/80">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <AccountAvatar avatar={account.avatar} isCurrent={account.isCurrent} size="card" />

          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5">
              <span
                className="truncate text-sm font-semibold text-neutral-900 dark:text-neutral-100"
                title={account.masked ? undefined : account.title}
              >
                {account.title}
              </span>
              <span
                className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] font-bold tracking-wide ${
                  account.badge.uppercase ? 'uppercase' : ''
                } ${getQuotaBadgeClass(account.badge.tone)}`}
              >
                {account.badge.label}
              </span>
            </div>

            <div className="mt-0.5 flex items-center gap-1.5 truncate text-[11px] text-neutral-500 dark:text-neutral-400">
              {account.metaChips.map((chip, idx) => (
                <React.Fragment key={`${chip.text}-${idx}`}>
                  {chip.pill ? (
                    <span className="shrink-0 rounded bg-neutral-100 px-1.5 py-0.5 text-[10px] font-medium dark:bg-neutral-800">
                      {chip.text}
                    </span>
                  ) : (
                    <span
                      className={`truncate ${chip.mono ? 'font-mono text-[10px]' : ''} ${
                        chip.maxWidth ? 'max-w-[110px]' : ''
                      }`}
                      title={account.masked ? undefined : chip.text}
                    >
                      {chip.text}
                    </span>
                  )}
                  <span className="text-neutral-300 dark:text-neutral-700">·</span>
                </React.Fragment>
              ))}
              <span
                className="flex shrink-0 items-center gap-1"
                title={account.lastRefreshedAt}
              >
                <Clock className="h-2.5 w-2.5" />
                {formatRelativeTime(account.lastRefreshedAt, nowMs)}
              </span>
            </div>
          </div>
        </div>

        {/* Top-Right Actions: optional Switch + single Refresh */}
        <div className="flex shrink-0 items-center gap-1.5">
          {switchCap &&
            (switchCap.isCurrent ? (
              <span className="inline-flex items-center gap-1 rounded-lg bg-emerald-50 px-2.5 py-1.5 text-[11px] font-semibold text-emerald-700 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-950/60 dark:text-emerald-300 dark:ring-emerald-500/30">
                <CheckCircle2 className="h-3.5 w-3.5 text-emerald-500" />
                使用中
              </span>
            ) : (
              <button
                type="button"
                onClick={switchCap.onSwitch}
                title={switchCap.switchTitle}
                disabled={isBusy}
                aria-label={`切换到账号 ${account.title}`}
                className="inline-flex items-center gap-1 rounded-lg bg-action px-2.5 py-1.5 text-[11px] font-semibold text-action-foreground shadow-2xs transition-colors hover:bg-action-hover active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {switchCap.isSwitching ? (
                  <Loader2 className="h-3 w-3 animate-spin" />
                ) : (
                  <ArrowRightLeft className="h-3 w-3" />
                )}
                <span>{switchCap.isSwitching ? '切换中' : '切换'}</span>
              </button>
            ))}

          <button
            type="button"
            onClick={account.onRefresh}
            disabled={isBusy}
            aria-label={account.refreshAriaLabel}
            title={account.refreshLabel}
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-neutral-200 bg-card text-neutral-600 shadow-2xs transition-colors hover:bg-neutral-50 hover:text-neutral-900 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-300 dark:hover:bg-neutral-700 dark:hover:text-neutral-100"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${account.isRefreshing ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Clickable Card Body: opens unified Detail & Management Modal */}
      <div
        role="button"
        tabIndex={0}
        onClick={() => onOpenDetail(account.id)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onOpenDetail(account.id);
          }
        }}
        title="点击查看详情与账号管理"
        className="flex flex-1 cursor-pointer flex-col justify-between gap-3 rounded-b-2xl p-4 text-left transition-colors hover:bg-neutral-50/80 focus:outline-none focus-visible:ring-2 focus-visible:ring-neutral-400 dark:hover:bg-neutral-800/35"
      >
        <div className="space-y-3">
          {account.authAlert && (
            <div className="flex items-center justify-between gap-2.5 rounded-xl border status-warning tone-text tone-surface border-amber-200 bg-amber-50/90 px-3 py-2.5 text-xs text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/45 dark:text-amber-300">
              <span className="inline-flex min-w-0 items-center gap-2">
                <KeyRound className="h-4 w-4 shrink-0" />
                <span className="truncate">{account.authAlert.message}</span>
              </span>
              <button
                type="button"
                onClick={(e) => {
                  e.stopPropagation();
                  account.authAlert?.onAction();
                }}
                className="shrink-0 rounded-lg status-warning tone-fill bg-amber-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-amber-700 dark:bg-amber-500 dark:text-neutral-950 dark:hover:bg-amber-400"
              >
                {account.authAlert.actionLabel}
              </button>
            </div>
          )}

          {account.notice &&
            (account.notice.tone === 'dashed' ? (
              <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-neutral-200 bg-neutral-50/60 px-3.5 py-5 text-center dark:border-neutral-800 dark:bg-neutral-950/30">
                <PackageX className="h-4 w-4 text-neutral-400 dark:text-neutral-500" />
                <p className="mt-1.5 text-xs text-neutral-500 dark:text-neutral-400">
                  {account.notice.title}
                </p>
                {account.notice.description && (
                  <p className="mt-1 text-[11px] leading-relaxed text-neutral-400 dark:text-neutral-500">
                    {account.notice.description}
                  </p>
                )}
                {account.notice.actionLabel && account.notice.onAction && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      account.notice?.onAction?.();
                    }}
                    className="mt-3 rounded-lg border border-neutral-200 bg-card px-2.5 py-1 text-[11px] font-medium text-neutral-700 hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
                  >
                    {account.notice.actionLabel}
                  </button>
                )}
              </div>
            ) : (
              <div className="rounded-xl border border-neutral-200/80 bg-neutral-50/70 px-3 py-2.5 text-xs text-neutral-600 dark:border-neutral-800 dark:bg-neutral-950/50 dark:text-neutral-400">
                {account.notice.title}
              </div>
            ))}

          <AccountBlocksView
            blocks={visibleBlocks}
            resetTimeFormat={resetTimeFormat}
            nowMs={nowMs}
          />

          {account.errorMessage && (
            <div
              className={`flex items-start gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] ${
                account.errorTone === 'danger'
                  ? 'border border-rose-200/80 bg-rose-50/80 text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/35 dark:text-rose-300'
                  : 'status-warning tone-text tone-surface bg-amber-50 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300'
              }`}
            >
              <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span className="error-message line-clamp-2 leading-snug">
                {account.errorMessage}
              </span>
            </div>
          )}
        </div>

        {/* Subtle Detail Hint Footer */}
        <div className="flex items-center justify-between pt-0.5 text-[11px] text-neutral-400 dark:text-neutral-500">
          <span>{account.footerHint}</span>
          <span className="inline-flex items-center gap-0.5 font-medium text-neutral-500 transition-transform group-hover/card:translate-x-0.5 group-hover/card:text-neutral-800 dark:text-neutral-400 dark:group-hover/card:text-neutral-200">
            <span>查看明细</span>
            <ChevronRight className="h-3.5 w-3.5" />
          </span>
        </div>
      </div>
    </div>
  );
};
