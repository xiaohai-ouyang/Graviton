import React from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import {
  AlertCircle,
  ArrowRightLeft,
  Clock,
  KeyRound,
  Layers,
  Loader2,
  Pencil,
  RefreshCw,
  Sparkles,
  Trash2,
  Wallet,
  X,
} from 'lucide-react';
import { motion } from 'motion/react';
import { useNowTick } from '../../hooks/useNowTick';
import { useMotionStore } from '../../store/useMotionStore';
import { useResetTimeStore } from '../../store/useResetTimeStore';
import { adaptiveGridCols } from '../../utils/layout';
import { formatRelativeTime, getQuotaTextColor } from '../../utils/quota';
import { ResetTimeText } from '../ResetTimeText';
import { AccountAvatar, AccountBlocksView, getQuotaBadgeClass } from './blocks';
import type { AccountViewModel } from './types';

interface ProviderAccountDetailModalProps {
  account: AccountViewModel | null;
  onClose: () => void;
}

export const ProviderAccountDetailModal: React.FC<ProviderAccountDetailModalProps> = ({
  account,
  onClose,
}) => {
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);
  const resetTimeFormat = useResetTimeStore((s) => s.resetTimeFormat);
  const nowMs = useNowTick();

  if (!account) return null;

  const switchCap = account.switchCapability;
  const isBusy = account.isRefreshing || Boolean(switchCap?.isSwitching);
  const hasQuota = account.blocks.some((b) => b.kind === 'quota');
  const hasBalance = account.blocks.some((b) => b.kind === 'balance');
  const sectionTitle =
    hasQuota && hasBalance
      ? '额度与余额明细'
      : hasBalance
        ? '账户余额明细'
        : '配额窗口明细';

  const handleDelete = () => {
    onClose();
    account.onDelete();
  };

  return (
    <Dialog.Root open={Boolean(account)} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay asChild>
          <motion.div
            initial={shouldAnimate ? { opacity: 0 } : false}
            animate={{ opacity: 1 }}
            transition={shouldAnimate ? { duration: 0.14 } : { duration: 0 }}
            className="fixed inset-0 z-40 bg-black/45 backdrop-blur-xs"
          />
        </Dialog.Overlay>

        <Dialog.Content asChild>
          <motion.div
            initial={shouldAnimate ? { opacity: 0, scale: 0.96, y: 4 } : false}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            transition={
              shouldAnimate
                ? { duration: 0.15, ease: [0.22, 1, 0.36, 1] }
                : { duration: 0 }
            }
            className="fixed left-1/2 top-1/2 z-40 flex max-h-[85vh] w-[calc(100%-2rem)] max-w-3xl -translate-x-1/2 -translate-y-1/2 flex-col rounded-2xl border border-neutral-200 bg-card shadow-2xl dark:border-neutral-800 dark:bg-neutral-900"
          >
            {/* Modal Header */}
            <div className="flex items-start justify-between gap-4 border-b border-neutral-200/80 px-6 py-4 dark:border-neutral-800">
              <div className="flex min-w-0 items-center gap-3">
                <AccountAvatar
                  avatar={account.avatar}
                  isCurrent={account.isCurrent}
                  size="modal"
                />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <Dialog.Title className="truncate text-base font-semibold text-neutral-900 dark:text-neutral-100">
                      {account.title}
                    </Dialog.Title>
                    <Dialog.Description className="sr-only">
                      {account.title} 账号详情与管理
                    </Dialog.Description>
                    <span
                      className={`rounded-md px-2 py-0.5 text-[10px] font-semibold tracking-wide ${
                        account.badge.uppercase ? 'uppercase' : ''
                      } ${getQuotaBadgeClass(account.badge.tone)}`}
                    >
                      {account.badge.label}
                    </span>
                    {account.isCurrent && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                        当前使用中
                      </span>
                    )}
                  </div>
                  <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-neutral-500 dark:text-neutral-400">
                    {account.metaChips.map((chip, idx) => (
                      <span
                        key={`${chip.text}-${idx}`}
                        className={chip.mono ? 'font-mono text-[11px]' : undefined}
                      >
                        {chip.text}
                      </span>
                    ))}
                    <span className="flex items-center gap-1">
                      <Clock className="h-3 w-3" />
                      上次刷新: {formatRelativeTime(account.lastRefreshedAt, nowMs)}
                    </span>
                    {account.lastSwitchedAt && (
                      <span>
                        最近切换: {formatRelativeTime(account.lastSwitchedAt, nowMs)}
                      </span>
                    )}
                  </div>
                </div>
              </div>

              <button
                type="button"
                onClick={onClose}
                aria-label="关闭弹窗"
                className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-neutral-400 transition-colors hover:bg-neutral-100 hover:text-neutral-700 dark:hover:bg-neutral-800 dark:hover:text-neutral-200"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            {/* Scrollable Body */}
            <div className="flex-1 space-y-5 overflow-y-auto px-6 py-5 text-xs">
              {account.authAlert && (
                <div className="flex items-center justify-between gap-3 rounded-xl border status-warning tone-text tone-surface border-amber-200 bg-amber-50/90 px-3.5 py-2.5 text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/45 dark:text-amber-300">
                  <span className="inline-flex min-w-0 items-center gap-2">
                    <KeyRound className="h-4 w-4 shrink-0" />
                    <span>{account.authAlert.message}</span>
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      onClose();
                      account.authAlert?.onAction();
                    }}
                    className="shrink-0 rounded-lg status-warning tone-fill bg-amber-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-amber-700 dark:bg-amber-500 dark:text-neutral-950 dark:hover:bg-amber-400"
                  >
                    {account.authAlert.actionLabel}
                  </button>
                </div>
              )}

              {account.errorMessage && (
                <div
                  className={`flex items-center gap-2 rounded-lg px-3.5 py-2.5 ${
                    account.errorTone === 'danger'
                      ? 'border border-rose-200/80 bg-rose-50/80 text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/35 dark:text-rose-300'
                      : 'status-warning tone-text tone-surface bg-amber-50 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300'
                  }`}
                >
                  <AlertCircle className="h-4 w-4 shrink-0" />
                  <span className="error-message">{account.errorMessage}</span>
                </div>
              )}

              {account.notice && (
                <div className="rounded-xl border border-dashed border-neutral-200 bg-neutral-50/60 p-4 text-neutral-600 dark:border-neutral-800 dark:bg-neutral-950/30 dark:text-neutral-400">
                  <p className="font-medium text-neutral-700 dark:text-neutral-300">
                    {account.notice.title}
                  </p>
                  {account.notice.description && (
                    <p className="mt-1 text-[11px] text-neutral-500 dark:text-neutral-400">
                      {account.notice.description}
                    </p>
                  )}
                </div>
              )}

              {account.blocks.length > 0 && (
                <div>
                  <div className="mb-3 flex items-center gap-1.5 font-semibold text-neutral-700 dark:text-neutral-300">
                    {hasBalance && !hasQuota ? (
                      <Wallet className="h-4 w-4 text-neutral-500 dark:text-neutral-400" />
                    ) : (
                      <Layers className="h-4 w-4 text-neutral-500 dark:text-neutral-400" />
                    )}
                    <span>{sectionTitle}</span>
                  </div>

                  <AccountBlocksView
                    blocks={account.blocks}
                    resetTimeFormat={resetTimeFormat}
                    nowMs={nowMs}
                    inModal
                  />
                </div>
              )}

              {/* Individual Models (e.g. Antigravity) */}
              {account.detailModels && account.detailModels.length > 0 && (
                <div>
                  <div className="mb-3 flex items-center gap-1.5 font-semibold text-neutral-700 dark:text-neutral-300">
                    <Sparkles className="theme-highlight h-4 w-4 text-neutral-500 dark:text-neutral-400" />
                    <span>可用模型与额度明细 ({account.detailModels.length})</span>
                  </div>

                  <div
                    className={`grid gap-2 ${adaptiveGridCols(
                      account.detailModels.length,
                      'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3',
                      'grid-cols-1 sm:grid-cols-2'
                    )}`}
                  >
                    {account.detailModels.map((m) => (
                      <div
                        key={m.id}
                        className={`flex items-center justify-between gap-2 rounded-lg border border-neutral-200/80 bg-neutral-50/50 px-3 py-2 dark:border-neutral-800 dark:bg-neutral-950/40 ${
                          m.percentage === 0 ? 'opacity-60' : ''
                        }`}
                      >
                        <div className="min-w-0">
                          <div
                            className="truncate font-medium text-neutral-800 dark:text-neutral-200"
                            title={m.name}
                          >
                            {m.name}
                          </div>
                          {m.resetTime && (
                            <div className="text-[10px] text-neutral-500 dark:text-neutral-400">
                              <ResetTimeText
                                resetTime={m.resetTime}
                                format={resetTimeFormat}
                                nowMs={nowMs}
                                absoluteStyle="prefix"
                              />
                            </div>
                          )}
                        </div>
                        <span
                          className={`shrink-0 font-mono text-xs font-bold ${getQuotaTextColor(
                            m.percentage
                          )}`}
                        >
                          {m.displayValue}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>

            {/* Modal Footer */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-b-2xl border-t border-neutral-200/80 bg-neutral-50/60 px-6 py-3.5 dark:border-neutral-800 dark:bg-neutral-950/50">
              {switchCap?.modalWarningText && (
                <p className="w-full text-xs text-neutral-600 dark:text-neutral-400">
                  {switchCap.modalWarningText}
                </p>
              )}

              <button
                type="button"
                onClick={handleDelete}
                disabled={Boolean(switchCap?.isSwitching)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-rose-200 bg-rose-50/60 px-3 py-1.5 text-xs font-medium text-rose-600 transition-colors hover:bg-rose-100 active:scale-[0.98] disabled:opacity-50 dark:border-rose-900/50 dark:bg-rose-950/30 dark:text-rose-400 dark:hover:bg-rose-950/60"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>删除账号</span>
              </button>

              <div className="flex flex-wrap items-center gap-2">
                {account.manageAction && (
                  <button
                    type="button"
                    onClick={() => {
                      onClose();
                      account.manageAction?.onClick();
                    }}
                    disabled={isBusy}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-3 py-1.5 text-xs font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 active:scale-[0.98] disabled:opacity-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
                  >
                    {account.manageAction.icon === 'reauth' ? (
                      <KeyRound className="h-3.5 w-3.5" />
                    ) : (
                      <Pencil className="h-3.5 w-3.5" />
                    )}
                    <span>{account.manageAction.label}</span>
                  </button>
                )}

                <button
                  type="button"
                  onClick={account.onRefresh}
                  disabled={isBusy}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-3 py-1.5 text-xs font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 active:scale-[0.98] disabled:opacity-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
                >
                  <RefreshCw
                    className={`h-3.5 w-3.5 ${account.isRefreshing ? 'animate-spin' : ''}`}
                  />
                  <span>{account.isRefreshing ? '刷新中...' : account.refreshLabel}</span>
                </button>

                {switchCap && (
                  <button
                    type="button"
                    title={switchCap.modalPrimaryTitle}
                    onClick={() => {
                      onClose();
                      switchCap.onModalPrimarySwitch();
                    }}
                    disabled={isBusy}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-action px-3.5 py-1.5 text-xs font-medium text-action-foreground shadow-2xs transition-colors hover:bg-action-hover active:scale-[0.98] disabled:opacity-50"
                  >
                    {switchCap.isSwitching ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <ArrowRightLeft className="h-3.5 w-3.5" />
                    )}
                    <span>
                      {switchCap.isSwitching ? '切换中...' : switchCap.modalPrimaryLabel}
                    </span>
                  </button>
                )}

                <button
                  type="button"
                  onClick={onClose}
                  className="rounded-lg border border-neutral-200 bg-card px-3 py-1.5 text-xs font-medium text-neutral-600 shadow-2xs hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-300 dark:hover:bg-neutral-700"
                >
                  关闭
                </button>
              </div>
            </div>
          </motion.div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
};
