import React, { useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ArrowDownWideNarrow, Eye, EyeOff, Plus, RefreshCw } from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { CarrierLogo } from '../components/CarrierLogo';
import { TelecomAccountCard } from '../components/TelecomAccountCard';
import { TelecomAccountDetailModal } from '../components/TelecomAccountDetailModal';
import { useMotionStore } from '../store/useMotionStore';
import { isSettingsPath, openSettingsModal } from '../store/useSettingsModalStore';
import { useTelecomStore } from '../store/useTelecomStore';
import { TelecomAccountDisplay, TelecomCarrierId } from '../types';
import { ACCOUNT_CARD_GRID_CLASS, accountCardItemClass } from '../utils/layout';
import {
  CARRIER_META,
  TelecomSortMode,
  formatCNY,
  formatDataAmount,
  formatVoiceMinutes,
  isValidCarrierId,
  resolveSafeTrafficFallback,
  sortTelecomAccounts,
} from '../utils/telecom';

export const TelecomTrafficPage: React.FC = () => {
  const { carrier: carrierParam } = useParams<{ carrier: string }>();
  const location = useLocation();
  const navigate = useNavigate();

  const carrierId: TelecomCarrierId = isValidCarrierId(carrierParam)
    ? carrierParam
    : 'broadnet';
  const meta = CARRIER_META[carrierId];

  const {
    carriers,
    accounts,
    hasLoaded,
    loading,
    refreshingAll,
    refreshProgress,
    maskPhone,
    toggleMaskPhone,
    refreshAllAccounts,
  } = useTelecomStore();
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);

  const [sortMode, setSortMode] = useState<TelecomSortMode>('default');
  const [detailAccountId, setDetailAccountId] = useState<string | null>(null);

  const carrierAccounts = useMemo(
    () => accounts.filter((a) => a.carrier === carrierId),
    [accounts, carrierId]
  );

  const sortedAccounts = useMemo(
    () => sortTelecomAccounts(carrierAccounts, sortMode),
    [carrierAccounts, sortMode]
  );

  const detailAccount = useMemo(
    () => carrierAccounts.find((a) => a.id === detailAccountId) ?? null,
    [carrierAccounts, detailAccountId]
  );

  const isSupported = useMemo(() => {
    const found = carriers.find((c) => c.id === carrierId);
    return found ? found.supported : carrierId === 'broadnet';
  }, [carriers, carrierId]);

  // Auto-fallback when the last phone under this carrier is removed while settings is closed
  useEffect(() => {
    if (isSettingsPath(location.pathname)) return;
    if (hasLoaded && !loading && carrierAccounts.length === 0) {
      const fallback = resolveSafeTrafficFallback(accounts);
      if (fallback !== location.pathname) {
        navigate(fallback, { replace: true });
      }
    }
  }, [hasLoaded, loading, carrierAccounts.length, accounts, location.pathname, navigate]);

  const summary = useMemo(() => {
    let dataRem = 0;
    let hasData = false;
    let voiceRem = 0;
    let hasVoice = false;
    let balance = 0;
    let hasBalance = false;
    let expiredCount = 0;

    for (const acc of carrierAccounts) {
      const u = acc.usage;
      if (!u) continue;
      if (u.authInvalid) expiredCount++;
      if (u.dataRemainingGiB !== undefined && u.dataRemainingGiB !== null) {
        dataRem += u.dataRemainingGiB;
        hasData = true;
      }
      if (u.voiceRemaining !== undefined && u.voiceRemaining !== null) {
        voiceRem += u.voiceRemaining;
        hasVoice = true;
      }
      if (u.balanceCNY !== undefined && u.balanceCNY !== null) {
        balance += u.balanceCNY;
        hasBalance = true;
      }
    }

    return {
      dataRem: hasData ? dataRem : null,
      voiceRem: hasVoice ? voiceRem : null,
      balance: hasBalance ? balance : null,
      expiredCount,
    };
  }, [carrierAccounts]);

  const openAddPhone = () => {
    openSettingsModal(navigate, location, 'telecom', undefined, {
      carrier: carrierId,
      action: 'add',
    });
  };

  const openReauthPhone = (account: TelecomAccountDisplay) => {
    openSettingsModal(navigate, location, 'telecom', undefined, {
      carrier: carrierId,
      action: 'reauth',
      accountId: account.id,
    });
  };

  const singlePackageName =
    carrierAccounts.length === 1 ? carrierAccounts[0].usage?.packageName : undefined;

  return (
    <>
      <header className="sticky top-0 z-30 border-b border-neutral-200/80 bg-card dark:border-neutral-800 dark:bg-neutral-900">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-6 py-3.5">
          <div className="flex items-center gap-2.5">
            <CarrierLogo carrier={carrierId} size="md" />
            <h2 className="text-base font-semibold tracking-tight text-neutral-900 dark:text-neutral-100">
              {meta.name} · 流量
            </h2>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={toggleMaskPhone}
              aria-pressed={maskPhone}
              title={maskPhone ? '关闭号码脱敏' : '开启号码脱敏'}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-medium shadow-xs transition-colors active:scale-[0.98] ${
                maskPhone
                  ? 'border-neutral-900 bg-neutral-900 text-white dark:border-neutral-100 dark:bg-neutral-100 dark:text-neutral-900'
                  : 'border-neutral-200 bg-card text-neutral-700 hover:bg-neutral-50 dark:border-neutral-800 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700'
              }`}
            >
              {maskPhone ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              <span>号码脱敏</span>
            </button>

            {isSupported && (
              <button
                type="button"
                onClick={openAddPhone}
                className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-3 py-2 text-xs font-medium text-neutral-700 shadow-xs transition-colors hover:bg-neutral-50 active:scale-[0.98] dark:border-neutral-800 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
              >
                <Plus className="h-3.5 w-3.5" />
                <span>添加号码</span>
              </button>
            )}

            <button
              type="button"
              onClick={() => void refreshAllAccounts(carrierId)}
              disabled={refreshingAll || carrierAccounts.length === 0}
              className="inline-flex items-center gap-2 rounded-lg border border-neutral-200 bg-card px-3.5 py-2 text-xs font-medium text-neutral-700 shadow-xs transition-colors hover:bg-neutral-50 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-800 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${refreshingAll ? 'animate-spin' : ''}`} />
              <span>
                {refreshingAll
                  ? refreshProgress
                    ? `刷新中 (${refreshProgress.completed}/${refreshProgress.total})`
                    : '正在刷新...'
                  : '刷新全部'}
              </span>
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-6 py-6">
        {loading && carrierAccounts.length === 0 ? (
          <div className="flex h-64 flex-col items-center justify-center gap-3 text-neutral-400">
            <div className="h-6 w-6 animate-spin rounded-full border-2 border-neutral-300 border-t-neutral-800 dark:border-neutral-700 dark:border-t-neutral-200" />
            <p className="text-xs">正在加载{meta.name}号码数据...</p>
          </div>
        ) : carrierAccounts.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-neutral-300 bg-card/50 p-12 text-center dark:border-neutral-800 dark:bg-neutral-900/30">
            <CarrierLogo carrier={carrierId} size="lg" />
            <h3 className="mt-4 text-base font-semibold text-neutral-800 dark:text-neutral-200">
              {isSupported ? `暂未绑定任何${meta.name}号码` : `${meta.name}查询即将支持`}
            </h3>
            {isSupported && (
              <button
                type="button"
                onClick={openAddPhone}
                className="mt-5 inline-flex items-center gap-2 rounded-lg bg-neutral-900 px-4 py-2.5 text-xs font-medium text-white shadow-xs transition-colors hover:bg-neutral-800 active:scale-[0.98] dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
              >
                <Plus className="h-4 w-4" />
                <span>前往设置添加号码</span>
              </button>
            )}
          </div>
        ) : (
          <div className="space-y-4">
            {/* Compact Status & Sort Toolbar (Antigravity QuotaPage parity) */}
            <div className="flex flex-wrap items-center justify-between gap-3 px-0.5">
              <div className="flex flex-wrap items-center gap-2 text-xs">
                {carrierAccounts.length >= 2 ? (
                  <span className="inline-flex flex-wrap items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-950/60 dark:text-emerald-300">
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                    <span>合计余量:</span>
                    <strong className="font-mono font-semibold tabular-nums">
                      {formatDataAmount(summary.dataRem)}
                    </strong>
                    <span className="text-emerald-500/60">·</span>
                    <strong className="font-mono font-semibold tabular-nums">
                      {formatVoiceMinutes(summary.voiceRem)}
                    </strong>
                    <span className="text-emerald-500/60">·</span>
                    <strong className="font-mono font-semibold tabular-nums">
                      {formatCNY(summary.balance)}
                    </strong>
                  </span>
                ) : (
                  singlePackageName && (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-950/60 dark:text-emerald-300">
                      <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                      <span>当前套餐:</span>
                      <strong className="font-semibold">{singlePackageName}</strong>
                    </span>
                  )
                )}

                {summary.expiredCount > 0 && (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-rose-50 px-2.5 py-0.5 text-[11px] font-medium text-rose-700 ring-1 ring-inset ring-rose-600/20 dark:bg-rose-950/60 dark:text-rose-300">
                    <span className="h-1.5 w-1.5 rounded-full bg-rose-500" />
                    <span>{summary.expiredCount} 个会话已过期</span>
                  </span>
                )}
              </div>

              <div className="flex items-center gap-1.5">
                <ArrowDownWideNarrow className="hidden h-3.5 w-3.5 text-neutral-400 sm:inline-block dark:text-neutral-500" />
                <div className="inline-flex rounded-lg border border-neutral-200/90 bg-card p-0.5 shadow-2xs dark:border-neutral-800 dark:bg-neutral-900">
                  {(
                    [
                      { id: 'default', label: '默认顺序' },
                      { id: 'data', label: '剩余流量' },
                      { id: 'balance', label: '话费余额' },
                    ] as const
                  ).map((opt) => {
                    const isActive = sortMode === opt.id;
                    return (
                      <button
                        key={opt.id}
                        type="button"
                        onClick={() => setSortMode(opt.id)}
                        className={`relative rounded-md px-2.5 py-1 text-[11px] font-medium transition-colors ${
                          isActive
                            ? 'text-white dark:text-neutral-900'
                            : 'text-neutral-600 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-neutral-200'
                        }`}
                      >
                        {isActive && (
                          <motion.span
                            layoutId={shouldAnimate ? 'telecom-sort-pill' : undefined}
                            transition={{ duration: 0.16, ease: [0.22, 1, 0.36, 1] }}
                            className="absolute inset-0 rounded-md bg-neutral-900 shadow-2xs dark:bg-neutral-100"
                          />
                        )}
                        <span className="relative z-10">{opt.label}</span>
                      </button>
                    );
                  })}
                </div>
              </div>
            </div>

            {/* Phone Card Grid (consistent 3-column card sizing, max 400px when single) */}
            <div className={ACCOUNT_CARD_GRID_CLASS}>
              <AnimatePresence initial={false}>
                {sortedAccounts.map((acc) => (
                  <motion.div
                    key={acc.id}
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
                    <TelecomAccountCard
                      account={acc}
                      onOpenDetail={(id) => setDetailAccountId(id)}
                      onReauth={openReauthPhone}
                    />
                  </motion.div>
                ))}
              </AnimatePresence>
            </div>
          </div>
        )}
      </main>

      <TelecomAccountDetailModal
        account={detailAccount}
        onClose={() => setDetailAccountId(null)}
        onReauth={openReauthPhone}
      />
    </>
  );
};
