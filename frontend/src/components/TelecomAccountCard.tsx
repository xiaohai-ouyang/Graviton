import React from 'react';
import {
  AlertCircle,
  ChevronRight,
  Clock,
  MessageSquareCode,
  RefreshCw,
  Star,
} from 'lucide-react';
import { useNowTick } from '../hooks/useNowTick';
import { useTelecomStore } from '../store/useTelecomStore';
import { TelecomAccountDisplay, TelecomCarrierId } from '../types';
import { formatRelativeTime, getQuotaTextColor } from '../utils/quota';
import {
  formatCNY,
  formatDataAmount,
  formatPhoneDisplay,
  formatVoiceMinutes,
  getDataRemainingPercent,
  getTelecomBadgeClass,
  getTelecomStatusBadge,
  getVoiceRemainingPercent,
} from '../utils/telecom';
import { CarrierLogo } from './CarrierLogo';
import { QuotaProgressBar } from './QuotaProgressBar';

interface TelecomAccountCardProps {
  account: TelecomAccountDisplay;
  onOpenDetail: (accountId: string) => void;
  onReauth: (account: TelecomAccountDisplay) => void;
}

export const TelecomAccountCard: React.FC<TelecomAccountCardProps> = ({
  account,
  onOpenDetail,
  onReauth,
}) => {
  const { refreshingIds, maskPhone, refreshAccount } = useTelecomStore();
  const nowMs = useNowTick();

  const isRefreshing = Boolean(refreshingIds[account.id]);
  const usage = account.usage;
  const status = getTelecomStatusBadge(usage);
  const phoneText = formatPhoneDisplay(account, maskPhone);
  const displayName = account.name || phoneText;
  const showPhoneSubtext = Boolean(account.name && account.name !== phoneText);

  const dataPct = getDataRemainingPercent(usage);
  const roundedDataPct = dataPct === null ? -1 : Math.round(dataPct);
  const voicePct = getVoiceRemainingPercent(usage);
  const roundedVoicePct = voicePct === null ? -1 : Math.round(voicePct);

  const allowancesCount = usage?.resources?.allowances?.length || 0;
  const monthlySpend = usage?.bill?.monthlySpend;
  const balance = usage?.balanceCNY;
  const balanceColorClass =
    balance !== undefined && balance !== null && balance < 10
      ? 'text-rose-600 dark:text-rose-400'
      : balance !== undefined && balance !== null && balance < 30
        ? 'status-warning tone-text text-amber-600 dark:text-amber-400'
        : 'text-emerald-600 dark:text-emerald-400';

  return (
    <div
      className={`group/card flex w-full flex-col rounded-2xl border bg-card transition-all duration-150 dark:bg-neutral-900 ${
        usage?.authInvalid
          ? 'border-rose-500/50 ring-1 ring-rose-500/20 shadow-xs dark:border-rose-500/45 dark:ring-rose-500/15'
          : 'border-neutral-200/90 shadow-xs hover:border-neutral-300 dark:border-neutral-800 dark:hover:border-neutral-700'
      }`}
    >
      {/* Card Header: Identity & Minimal Primary Actions */}
      <div className="flex items-start justify-between gap-3 border-b border-neutral-100 px-4 py-3.5 dark:border-neutral-800/80">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <CarrierLogo carrier={account.carrier as TelecomCarrierId} size="avatar" />

          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5">
              <span
                className="truncate text-sm font-semibold text-neutral-900 dark:text-neutral-100"
                title={displayName}
              >
                {displayName}
              </span>
              {usage?.customerStars !== undefined && usage?.customerStars !== null && (
                <span
                  title={`${usage.customerStars} 星级客户`}
                  className="inline-flex shrink-0 items-center gap-0.5 rounded bg-action px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-action-foreground"
                >
                  <Star className="h-2.5 w-2.5 fill-current" />
                  <span>{usage.customerStars}星</span>
                </span>
              )}
              {status.tone !== 'emerald' && (
                <span
                  className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] font-semibold ${getTelecomBadgeClass(
                    status.tone
                  )}`}
                >
                  {status.label}
                </span>
              )}
            </div>

            <div className="mt-0.5 flex items-center gap-1.5 truncate text-[11px] text-neutral-500 dark:text-neutral-400">
              {showPhoneSubtext && (
                <>
                  <span className="shrink-0 font-mono text-[10px]">{phoneText}</span>
                  <span className="text-neutral-300 dark:text-neutral-700">·</span>
                </>
              )}
              {!showPhoneSubtext && usage?.packageName && (
                <>
                  <span className="truncate max-w-[120px]" title={usage.packageName}>
                    {usage.packageName}
                  </span>
                  <span className="text-neutral-300 dark:text-neutral-700">·</span>
                </>
              )}
              <span className="flex shrink-0 items-center gap-1" title={usage?.lastRefreshedAt}>
                <Clock className="h-2.5 w-2.5" />
                {formatRelativeTime(usage?.lastRefreshedAt, nowMs)}
              </span>
            </div>
          </div>
        </div>

        {/* Top-Right Reauth (only when expired) & Refresh */}
        <div className="flex shrink-0 items-center gap-1.5">
          {usage?.authInvalid && (
            <button
              type="button"
              onClick={() => onReauth(account)}
              aria-label={`重新验证 ${displayName}`}
              className="inline-flex items-center gap-1 rounded-lg status-error tone-fill bg-rose-600 px-2.5 py-1.5 text-[11px] font-semibold text-white shadow-2xs transition-colors hover:bg-rose-700 active:scale-[0.98]"
            >
              <MessageSquareCode className="h-3 w-3" />
              <span>重新验证</span>
            </button>
          )}

          <button
            type="button"
            onClick={() => void refreshAccount(account.id)}
            disabled={isRefreshing}
            aria-label={`刷新 ${displayName} 流量余量`}
            title="刷新流量与账单"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-neutral-200 bg-card text-neutral-600 shadow-2xs transition-colors hover:bg-neutral-50 hover:text-neutral-900 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-300 dark:hover:bg-neutral-700 dark:hover:text-neutral-100"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${isRefreshing ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Metrics Area (Click to open Package Allowances & Bill Detail Modal) */}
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
        title="点击查看流量包明细、本月账单与号码管理"
        className="flex flex-1 cursor-pointer flex-col justify-between gap-3 rounded-b-2xl p-4 text-left transition-colors hover:bg-neutral-50/80 focus:outline-none focus-visible:ring-2 focus-visible:ring-neutral-400 dark:hover:bg-neutral-800/35"
      >
        <div className={`space-y-2.5 ${usage?.authInvalid ? 'opacity-65' : ''}`}>
          {/* Block 1: General Data */}
          <div className="rounded-xl border border-neutral-200/70 bg-neutral-50/70 p-3 dark:border-neutral-800/80 dark:bg-neutral-950/50">
            <div className="mb-1.5 flex items-baseline justify-between gap-2">
              <span className="text-xs font-semibold text-neutral-800 dark:text-neutral-200">
                {account.carrier === 'broadnet' ? '通用流量' : '套餐流量'}
              </span>
              {usage?.dataTotalGiB !== undefined && usage?.dataTotalGiB !== null && (
                <span className="font-mono text-[10px] tabular-nums text-neutral-400 dark:text-neutral-500">
                  已用 {formatDataAmount(usage.dataUsedGiB)} / {formatDataAmount(usage.dataTotalGiB)}
                </span>
              )}
            </div>

            <div className="space-y-1">
              <div className="flex items-baseline justify-between gap-2">
                <span className="text-[11px] font-medium text-neutral-600 dark:text-neutral-400">
                  剩余 {formatDataAmount(usage?.dataRemainingGiB)}
                </span>
                <span
                  className={`font-mono text-sm font-bold tabular-nums ${
                    roundedDataPct >= 0
                      ? getQuotaTextColor(roundedDataPct)
                      : 'text-neutral-500 dark:text-neutral-400'
                  }`}
                >
                  {roundedDataPct >= 0 ? `${roundedDataPct}%` : formatDataAmount(usage?.dataRemainingGiB)}
                </span>
              </div>

              <QuotaProgressBar
                percentage={roundedDataPct}
                size="md"
                className="mt-0.5"
                ariaLabel="流量剩余比例"
              />
            </div>
          </div>

          {/* Block 2: Voice Minutes */}
          <div className="rounded-xl border border-neutral-200/70 bg-neutral-50/70 p-3 dark:border-neutral-800/80 dark:bg-neutral-950/50">
            <div className="mb-1.5 flex items-baseline justify-between gap-2">
              <span className="text-xs font-semibold text-neutral-800 dark:text-neutral-200">
                语音通话
              </span>
              {usage?.voiceTotal !== undefined && usage?.voiceTotal !== null && (
                <span className="font-mono text-[10px] tabular-nums text-neutral-400 dark:text-neutral-500">
                  已用 {formatVoiceMinutes(usage.voiceUsed)} / {formatVoiceMinutes(usage.voiceTotal)}
                </span>
              )}
            </div>

            <div className="space-y-1">
              <div className="flex items-baseline justify-between gap-2">
                <span className="text-[11px] font-medium text-neutral-600 dark:text-neutral-400">
                  剩余 {formatVoiceMinutes(usage?.voiceRemaining)}
                </span>
                <span
                  className={`font-mono text-sm font-bold tabular-nums ${
                    roundedVoicePct >= 0
                      ? getQuotaTextColor(roundedVoicePct)
                      : 'text-neutral-500 dark:text-neutral-400'
                  }`}
                >
                  {roundedVoicePct >= 0
                    ? `${roundedVoicePct}%`
                    : formatVoiceMinutes(usage?.voiceRemaining)}
                </span>
              </div>

              <QuotaProgressBar
                percentage={roundedVoicePct}
                size="md"
                className="mt-0.5"
                ariaLabel="语音通话剩余比例"
              />
            </div>
          </div>

          {/* Block 3: Balance & Monthly Spend */}
          <div className="rounded-xl border border-neutral-200/70 bg-neutral-50/70 p-3 dark:border-neutral-800/80 dark:bg-neutral-950/50">
            <div className="mb-1 flex items-baseline justify-between gap-2">
              <span className="text-xs font-semibold text-neutral-800 dark:text-neutral-200">
                话费余额
              </span>
              {monthlySpend !== undefined && monthlySpend !== null && (
                <span className="font-mono text-[10px] tabular-nums text-neutral-400 dark:text-neutral-500">
                  本月消费 {formatCNY(monthlySpend)}
                </span>
              )}
            </div>

            <div className="flex items-baseline justify-between gap-2">
              <span className="text-[11px] font-medium text-neutral-600 dark:text-neutral-400">
                当前可用余额
              </span>
              <span
                className={`font-mono text-sm font-bold tabular-nums ${
                  balance !== undefined && balance !== null
                    ? balanceColorClass
                    : 'text-neutral-500 dark:text-neutral-400'
                }`}
              >
                {formatCNY(balance)}
              </span>
            </div>
          </div>
        </div>

        {/* Card-specific Error Alert */}
        {usage?.authInvalid ? (
          <div className="flex items-center gap-1.5 rounded-lg bg-rose-50 px-2.5 py-1.5 text-[11px] text-rose-700 dark:bg-rose-950/40 dark:text-rose-300">
            <AlertCircle className="h-3.5 w-3.5 shrink-0" />
            <span className="line-clamp-1 leading-snug">会话已过期，点击右上角重新验证</span>
          </div>
        ) : (
          usage?.errorMessage && (
            <div className="flex items-center gap-1.5 rounded-lg status-warning tone-text tone-surface bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
              <AlertCircle className="h-3.5 w-3.5 shrink-0" />
              <span className="error-message line-clamp-2 leading-snug">{usage.errorMessage}</span>
            </div>
          )
        )}

        {/* Subtle Detail Hint Footer */}
        <div className="flex items-center justify-between pt-0.5 text-[11px] text-neutral-400 dark:text-neutral-500">
          <span>
            {allowancesCount > 0
              ? `${allowancesCount} 个资源包明细`
              : '账单与号码管理'}
          </span>
          <span className="inline-flex items-center gap-0.5 font-medium text-neutral-500 transition-transform group-hover/card:translate-x-0.5 group-hover/card:text-neutral-800 dark:text-neutral-400 dark:group-hover/card:text-neutral-200">
            <span>查看明细</span>
            <ChevronRight className="h-3.5 w-3.5" />
          </span>
        </div>
      </div>
    </div>
  );
};
