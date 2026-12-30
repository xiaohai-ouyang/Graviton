import React, { useEffect, useMemo, useState } from 'react';
import { Navigate, useLocation, useNavigate, useParams } from 'react-router-dom';
import * as Select from '@radix-ui/react-select';
import {
  ArrowDownWideNarrow,
  Check,
  ChevronDown,
  Eye,
  EyeOff,
  Filter,
  KeyRound,
  Link2,
  RefreshCw,
  UserPlus,
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { ProviderLogo, type ProviderId } from '../components/ProviderLogo';
import { sortAccountViewModels } from '../components/quota/adapters';
import { ProviderAccountCard } from '../components/quota/ProviderAccountCard';
import { ProviderAccountDetailModal } from '../components/quota/ProviderAccountDetailModal';
import { isQuotaProviderId, useQuotaProviderContext } from '../components/quota/registry';
import type { AccountSortKey } from '../components/quota/types';
import { useMotionStore } from '../store/useMotionStore';
import { useOverviewPrefsStore } from '../store/useOverviewPrefsStore';
import { isSettingsPath, resolveSafeQuotaFallback } from '../store/useSettingsModalStore';
import { ACCOUNT_CARD_GRID_CLASS, accountCardItemClass } from '../utils/layout';
import type { QuotaDisplayMode } from '../utils/quota';

const QUOTA_DISPLAY_MODES: { id: QuotaDisplayMode; label: string }[] = [
  { id: 'used', label: '已用' },
  { id: 'remaining', label: '剩余' },
];

const ProviderQuotaPageContent: React.FC<{ provider: ProviderId }> = ({ provider }) => {
  const location = useLocation();
  const navigate = useNavigate();
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);
  const { maskAccount, toggleMaskAccount, quotaDisplayMode, setQuotaDisplayMode } =
    useOverviewPrefsStore();
  const ctx = useQuotaProviderContext(provider);

  const [sortMode, setSortMode] = useState<AccountSortKey>('default');
  const [poolFilter, setPoolFilter] = useState<string>(ctx.defaultPoolFilter);
  const [detailAccountId, setDetailAccountId] = useState<string | null>(null);

  // Reset local view state when switching between providers
  useEffect(() => {
    setSortMode('default');
    setPoolFilter(ctx.defaultPoolFilter);
    setDetailAccountId(null);
  }, [provider, ctx.defaultPoolFilter]);

  // Keep sortMode valid when dynamic sort options change (e.g. after quota refresh)
  useEffect(() => {
    if (!ctx.sortOptions.some((opt) => opt.id === sortMode)) {
      setSortMode('default');
    }
  }, [ctx.sortOptions, sortMode]);

  // Auto-fallback when the last account of this provider is removed,
  // never while the settings modal is open on top of this background page
  useEffect(() => {
    if (isSettingsPath(location.pathname)) return;
    if (ctx.hasLoaded && !ctx.loading && ctx.accounts.length === 0) {
      navigate(
        resolveSafeQuotaFallback(
          ctx.allCounts.antigravity,
          ctx.allCounts.qianwen,
          ctx.allCounts.deepseek,
          ctx.allCounts.minimax
        ),
        { replace: true }
      );
    }
  }, [
    ctx.hasLoaded,
    ctx.loading,
    ctx.accounts.length,
    ctx.allCounts.antigravity,
    ctx.allCounts.qianwen,
    ctx.allCounts.deepseek,
    ctx.allCounts.minimax,
    location.pathname,
    navigate,
  ]);

  const sortedAccounts = useMemo(
    () => sortAccountViewModels(ctx.accounts, sortMode, poolFilter),
    [ctx.accounts, sortMode, poolFilter]
  );

  const detailAccount = useMemo(
    () => ctx.accounts.find((a) => a.id === detailAccountId) ?? null,
    [ctx.accounts, detailAccountId]
  );

  const showPoolFilter = Boolean(ctx.poolFilterOptions && ctx.poolFilterOptions.length > 0);
  const showSort = ctx.accounts.length >= 2 && ctx.sortOptions.length > 1;
  const showToolbar = Boolean(ctx.activeStatus || showPoolFilter || showSort);

  const EmptyActionIcon =
    ctx.emptyActionIcon === 'user'
      ? UserPlus
      : ctx.emptyActionIcon === 'link'
        ? Link2
        : KeyRound;

  return (
    <>
      <header className="sticky top-0 z-30 flex min-h-16 items-center border-b border-neutral-200/80 bg-card dark:border-neutral-800 dark:bg-neutral-900">
        <div className="mx-auto flex w-full max-w-7xl flex-wrap items-center justify-between gap-4 px-6 py-2.5">
          <div className="flex items-center gap-2.5">
            <ProviderLogo provider={ctx.id} size="md" />
            <h2 className="text-base font-semibold tracking-tight text-neutral-900 dark:text-neutral-100">
              {ctx.title}
            </h2>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={ctx.onRefreshAll}
              disabled={ctx.refreshAllDisabled}
              aria-label="刷新全部"
              className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-3 text-xs font-medium text-neutral-700 shadow-xs transition-colors hover:bg-neutral-50 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-800 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${ctx.refreshingAll ? 'animate-spin' : ''}`}
              />
              <span>
                {ctx.refreshingAll
                  ? ctx.refreshProgress
                    ? `刷新中 (${ctx.refreshProgress.completed}/${ctx.refreshProgress.total})`
                    : '正在刷新...'
                  : '刷新全部'}
              </span>
            </button>

            <button
              type="button"
              onClick={toggleMaskAccount}
              aria-pressed={maskAccount}
              title={maskAccount ? '关闭账号打码' : '开启账号打码（截图脱敏）'}
              className={`inline-flex h-8 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium shadow-xs transition-colors active:scale-[0.98] ${
                maskAccount
                  ? 'border-selected-border bg-selected text-selected-foreground'
                  : 'border-neutral-200 bg-card text-neutral-700 hover:bg-neutral-50 dark:border-neutral-800 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700'
              }`}
            >
              {maskAccount ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              <span>账号打码</span>
            </button>

            {ctx.supportsQuotaDisplayMode && (
              <div
                role="group"
                aria-label="切换已用或剩余显示模式"
                className="inline-flex h-8 items-center rounded-lg border border-neutral-200/90 bg-neutral-100/80 p-0.5 shadow-2xs dark:border-neutral-800 dark:bg-neutral-950/70"
              >
                {QUOTA_DISPLAY_MODES.map((opt) => {
                  const active = quotaDisplayMode === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setQuotaDisplayMode(opt.id)}
                      className={`relative inline-flex h-full items-center rounded-md px-2.5 text-xs font-medium transition-colors ${
                        active
                          ? 'text-neutral-900 dark:text-neutral-100'
                          : 'text-neutral-500 hover:text-neutral-800 dark:text-neutral-400 dark:hover:text-neutral-200'
                      }`}
                    >
                      {active && (
                        <motion.span
                          layoutId={shouldAnimate ? `quota-mode-pill-${ctx.id}` : undefined}
                          transition={{ duration: 0.15, ease: [0.22, 1, 0.36, 1] }}
                          className="absolute inset-0 rounded-md bg-card shadow-2xs dark:bg-neutral-800"
                        />
                      )}
                      <span className="relative z-10">{opt.label}</span>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-6 py-6">
        {ctx.loading && ctx.accounts.length === 0 ? (
          <div className="flex h-64 flex-col items-center justify-center gap-3 text-neutral-400">
            <div className="h-6 w-6 animate-spin rounded-full border-2 border-neutral-300 border-t-neutral-800 dark:border-neutral-700 dark:border-t-neutral-200" />
            <p className="text-xs">{ctx.loadingText}</p>
          </div>
        ) : ctx.accounts.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-neutral-300 bg-card/50 p-12 text-center dark:border-neutral-800 dark:bg-neutral-900/30">
            <ProviderLogo provider={ctx.id} size="lg" />
            <h3 className="mt-4 text-base font-semibold text-neutral-800 dark:text-neutral-200">
              {ctx.emptyTitle}
            </h3>
            <p className="mt-1.5 max-w-md text-xs leading-relaxed text-neutral-500 dark:text-neutral-400">
              {ctx.emptyDescription}
            </p>
            <button
              type="button"
              onClick={ctx.onEmptyAction}
              className="mt-5 inline-flex items-center gap-2 rounded-lg bg-action px-4 py-2.5 text-xs font-medium text-action-foreground shadow-xs transition-colors hover:bg-action-hover active:scale-[0.98]"
            >
              <EmptyActionIcon className="h-4 w-4" />
              <span>{ctx.emptyActionLabel}</span>
            </button>
          </div>
        ) : (
          <div className="space-y-4">
            {showToolbar && (
              <div className="flex flex-wrap items-center justify-between gap-3 px-0.5">
                <div className="flex flex-wrap items-center gap-2 text-xs">
                  {ctx.activeStatus &&
                    (ctx.activeStatus.activeEmail ? (
                      <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        当前使用:{' '}
                        <strong className="font-semibold">
                          {ctx.activeStatus.activeEmail}
                        </strong>
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1.5 rounded-full status-warning tone-text tone-surface bg-amber-50 px-2.5 py-0.5 text-[11px] font-medium text-amber-700 ring-1 ring-inset ring-amber-600/20 dark:bg-amber-950/50 dark:text-amber-300">
                        <span className="h-1.5 w-1.5 rounded-full status-warning tone-fill bg-amber-500" />
                        {ctx.activeStatus.unknownLabel}
                      </span>
                    ))}
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  {showPoolFilter && ctx.poolFilterOptions && (
                    <Select.Root value={poolFilter} onValueChange={setPoolFilter}>
                      <Select.Trigger
                        aria-label="筛选模型额度池"
                        className="inline-flex h-[30px] min-w-[120px] items-center justify-between gap-2 rounded-lg border border-neutral-200/90 bg-card px-2.5 text-[11px] font-medium text-neutral-700 shadow-2xs outline-none transition-colors hover:bg-neutral-50 focus-visible:ring-2 focus-visible:ring-ring dark:border-neutral-800 dark:bg-neutral-900 dark:text-neutral-200 dark:hover:bg-neutral-800"
                      >
                        <span className="inline-flex items-center gap-1.5">
                          <Filter className="h-3 w-3 text-neutral-400 dark:text-neutral-500" />
                          <Select.Value />
                        </span>
                        <Select.Icon>
                          <ChevronDown className="h-3.5 w-3.5 text-neutral-400 dark:text-neutral-500" />
                        </Select.Icon>
                      </Select.Trigger>
                      <Select.Portal>
                        <Select.Content
                          position="popper"
                          align="end"
                          sideOffset={5}
                          className="z-50 min-w-[var(--radix-select-trigger-width)] overflow-hidden rounded-xl border border-border bg-popover p-1 text-popover-foreground shadow-lg"
                        >
                          <Select.Viewport>
                            {ctx.poolFilterOptions.map((opt) => (
                              <Select.Item
                                key={opt.id}
                                value={opt.id}
                                className="flex cursor-pointer items-center justify-between gap-3 rounded-lg px-2.5 py-1.5 text-xs font-medium outline-none data-highlighted:bg-accent"
                              >
                                <Select.ItemText>{opt.label}</Select.ItemText>
                                <Select.ItemIndicator>
                                  <Check className="h-3.5 w-3.5 text-primary" />
                                </Select.ItemIndicator>
                              </Select.Item>
                            ))}
                          </Select.Viewport>
                        </Select.Content>
                      </Select.Portal>
                    </Select.Root>
                  )}

                  {showSort && (
                    <div className="flex items-center gap-1.5">
                      <ArrowDownWideNarrow className="hidden h-3.5 w-3.5 text-neutral-400 sm:inline-block dark:text-neutral-500" />
                      <div className="inline-flex rounded-lg border border-neutral-200/90 bg-card p-0.5 shadow-2xs dark:border-neutral-800 dark:bg-neutral-900">
                        {ctx.sortOptions.map((opt) => {
                          const isActive = sortMode === opt.id;
                          return (
                            <button
                              key={opt.id}
                              type="button"
                              onClick={() => setSortMode(opt.id)}
                              className={`relative rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors ${
                                isActive
                                  ? 'text-selected-foreground'
                                  : 'text-neutral-600 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-neutral-200'
                              }`}
                            >
                              {isActive && (
                                <motion.span
                                  layoutId={
                                    shouldAnimate ? `quota-sort-pill-${ctx.id}` : undefined
                                  }
                                  transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
                                  className="absolute inset-0 rounded-md bg-selected shadow-2xs"
                                />
                              )}
                              <span className="relative z-10">{opt.label}</span>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  )}
                </div>
              </div>
            )}

            {/* Multi-Account Grid */}
            <div className={ACCOUNT_CARD_GRID_CLASS}>
              <AnimatePresence initial={false}>
                {sortedAccounts.map((account) => (
                  <motion.div
                    key={account.id}
                    layout={shouldAnimate ? 'position' : false}
                    initial={shouldAnimate ? { opacity: 0, y: 6 } : false}
                    animate={{ opacity: 1, y: 0 }}
                    exit={shouldAnimate ? { opacity: 0, scale: 0.96 } : { opacity: 0 }}
                    transition={
                      shouldAnimate
                        ? { duration: 0.18, ease: [0.22, 1, 0.36, 1] }
                        : { duration: 0 }
                    }
                    className={accountCardItemClass(sortedAccounts.length)}
                  >
                    <ProviderAccountCard
                      account={account}
                      poolFilter={poolFilter}
                      onOpenDetail={(id) => setDetailAccountId(id)}
                    />
                  </motion.div>
                ))}
              </AnimatePresence>
            </div>
          </div>
        )}
      </main>

      <ProviderAccountDetailModal
        account={detailAccount}
        onClose={() => setDetailAccountId(null)}
      />
    </>
  );
};

export const ProviderQuotaPage: React.FC = () => {
  const { provider } = useParams<{ provider: string }>();
  if (!isQuotaProviderId(provider)) {
    return <Navigate to="/quota" replace />;
  }
  return <ProviderQuotaPageContent provider={provider} />;
};
