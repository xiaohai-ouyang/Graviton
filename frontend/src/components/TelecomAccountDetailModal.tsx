import React, { useEffect, useState } from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import {
  AlertCircle,
  Calendar,
  Check,
  Clock,
  Layers,
  Loader2,
  MessageSquareCode,
  Pencil,
  PhoneCall,
  Receipt,
  RefreshCw,
  Star,
  Trash2,
  Wallet,
  Wifi,
  X,
} from 'lucide-react';
import { motion } from 'motion/react';
import { useNowTick } from '../hooks/useNowTick';
import { useMotionStore } from '../store/useMotionStore';
import { useTelecomStore } from '../store/useTelecomStore';
import { TelecomAccountDisplay, TelecomCarrierId } from '../types';
import { adaptiveGridCols } from '../utils/layout';
import { formatRelativeTime, getQuotaTextColor } from '../utils/quota';
import {
  formatAllowanceValue,
  formatCNY,
  formatDataAmount,
  formatPhoneDisplay,
  formatUnavailableLabels,
  formatVoiceMinutes,
  getDataRemainingPercent,
  getTelecomBadgeClass,
  getTelecomStatusBadge,
  getVoiceRemainingPercent,
} from '../utils/telecom';
import { CarrierLogo } from './CarrierLogo';
import { QuotaProgressBar } from './QuotaProgressBar';

interface TelecomAccountDetailModalProps {
  account: TelecomAccountDisplay | null;
  onClose: () => void;
  onReauth: (account: TelecomAccountDisplay) => void;
}

function getAllowanceKindLabel(kind: string): string {
  switch (kind) {
    case 'data':
      return '流量';
    case 'voice':
      return '语音';
    case 'sms':
      return '短信';
    default:
      return '资源';
  }
}

export const TelecomAccountDetailModal: React.FC<TelecomAccountDetailModalProps> = ({
  account,
  onClose,
  onReauth,
}) => {
  const {
    refreshingIds,
    maskPhone,
    refreshAccount,
    updateAccountName,
    confirmDeleteAccount,
  } = useTelecomStore();
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);
  const nowMs = useNowTick();

  const [editingName, setEditingName] = useState(false);
  const [nameDraft, setNameDraft] = useState('');
  const [savingName, setSavingName] = useState(false);

  useEffect(() => {
    setEditingName(false);
    setNameDraft(account?.name || '');
    setSavingName(false);
  }, [account?.id]);

  const open = Boolean(account);
  if (!account) return null;

  const isRefreshing = Boolean(refreshingIds[account.id]);
  const usage = account.usage;
  const status = getTelecomStatusBadge(usage);
  const phoneText = formatPhoneDisplay(account, maskPhone);
  const displayName = account.name || phoneText;
  const dataPct = getDataRemainingPercent(usage);
  const voicePct = getVoiceRemainingPercent(usage);

  const bill = usage?.bill;
  const billItems: { label: string; value: string; emphasize?: boolean }[] = [];
  if (bill) {
    if (bill.monthlySpend !== undefined && bill.monthlySpend !== null) {
      billItems.push({ label: '本月消费', value: formatCNY(bill.monthlySpend), emphasize: true });
    }
    if (bill.monthlyPayment !== undefined && bill.monthlyPayment !== null) {
      billItems.push({ label: '本月缴费', value: formatCNY(bill.monthlyPayment) });
    }
    if (bill.cashBalance !== undefined && bill.cashBalance !== null) {
      billItems.push({ label: '现金余额', value: formatCNY(bill.cashBalance) });
    }
  }

  const allowances = usage?.resources?.allowances || [];
  const rollover = usage?.resources?.rolloverRemainingGiB;
  const unavailableText = formatUnavailableLabels(usage?.unavailable);

  const handleStartEditName = () => {
    setNameDraft(account.name || '');
    setEditingName(true);
  };

  const handleSaveName = async () => {
    if (savingName) return;
    setSavingName(true);
    const ok = await updateAccountName(account.id, nameDraft);
    setSavingName(false);
    if (ok) {
      setEditingName(false);
    }
  };

  const handleDelete = () => {
    onClose();
    confirmDeleteAccount(account);
  };

  const handleReauth = () => {
    onClose();
    onReauth(account);
  };

  return (
    <Dialog.Root open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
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
              <div className="flex min-w-0 flex-1 items-center gap-3">
                <CarrierLogo carrier={account.carrier as TelecomCarrierId} size="avatar" />
                <div className="min-w-0 flex-1">
                  {editingName ? (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Dialog.Title className="sr-only">{displayName}</Dialog.Title>
                      <input
                        type="text"
                        value={nameDraft}
                        onChange={(e) => setNameDraft(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') {
                            e.preventDefault();
                            void handleSaveName();
                          } else if (e.key === 'Escape') {
                            e.preventDefault();
                            setEditingName(false);
                          }
                        }}
                        placeholder="输入备注名（留空则显示号码）"
                        maxLength={32}
                        autoFocus
                        className="h-8 min-w-[180px] flex-1 rounded-lg border border-neutral-300 bg-card px-2.5 text-xs text-neutral-900 outline-none focus:border-neutral-900 dark:border-neutral-700 dark:bg-neutral-950 dark:text-neutral-100 dark:focus:border-neutral-300"
                      />
                      <button
                        type="button"
                        onClick={() => void handleSaveName()}
                        disabled={savingName}
                        className="inline-flex h-8 items-center gap-1 rounded-lg bg-neutral-900 px-2.5 text-xs font-medium text-white transition-colors hover:bg-neutral-800 disabled:opacity-50 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
                      >
                        {savingName ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <Check className="h-3.5 w-3.5" />
                        )}
                        <span>保存</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => setEditingName(false)}
                        disabled={savingName}
                        className="inline-flex h-8 items-center rounded-lg border border-neutral-200 bg-card px-2.5 text-xs font-medium text-neutral-600 transition-colors hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-300 dark:hover:bg-neutral-700"
                      >
                        取消
                      </button>
                    </div>
                  ) : (
                    <div className="flex flex-wrap items-center gap-2">
                      <Dialog.Title className="truncate text-base font-semibold text-neutral-900 dark:text-neutral-100">
                        {displayName}
                      </Dialog.Title>
                      {usage?.customerStars !== undefined && usage?.customerStars !== null && (
                        <span className="inline-flex items-center gap-0.5 rounded-md bg-neutral-900 px-2 py-0.5 text-[10px] font-semibold tracking-wide text-white dark:bg-neutral-100 dark:text-neutral-900">
                          <Star className="h-2.5 w-2.5 fill-current" />
                          <span>{usage.customerStars}星</span>
                        </span>
                      )}
                      {status.tone !== 'emerald' && (
                        <span
                          className={`rounded-md px-2 py-0.5 text-[10px] font-semibold ${getTelecomBadgeClass(
                            status.tone
                          )}`}
                        >
                          {status.label}
                        </span>
                      )}
                    </div>
                  )}

                  <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-neutral-500 dark:text-neutral-400">
                    <span className="font-mono text-[11px]">{phoneText}</span>
                    {usage?.packageName && (
                      <span className="truncate" title={usage.packageName}>
                        {usage.packageName}
                      </span>
                    )}
                    {usage?.activatedOn && (
                      <span className="inline-flex items-center gap-1">
                        <Calendar className="h-3 w-3" />
                        入网 {usage.activatedOn}
                      </span>
                    )}
                    <span className="inline-flex items-center gap-1">
                      <Clock className="h-3 w-3" />
                      上次刷新: {formatRelativeTime(usage?.lastRefreshedAt, nowMs)}
                    </span>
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
              {usage?.authInvalid && (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200/90 bg-rose-50/85 px-3.5 py-2.5 text-rose-800 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-200">
                  <span className="inline-flex items-center gap-2">
                    <MessageSquareCode className="h-4 w-4 shrink-0" />
                    <span>运营商会话已过期，请重新验证号码</span>
                  </span>
                  <button
                    type="button"
                    onClick={handleReauth}
                    className="rounded-lg bg-rose-600 px-2.5 py-1 text-[11px] font-semibold text-white transition-colors hover:bg-rose-700"
                  >
                    重新验证
                  </button>
                </div>
              )}

              {usage?.errorMessage && !usage?.authInvalid && (
                <div className="flex items-center gap-2 rounded-lg bg-amber-50 px-3.5 py-2.5 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                  <AlertCircle className="h-4 w-4 shrink-0" />
                  <span className="break-all">{usage.errorMessage}</span>
                </div>
              )}

              {unavailableText && (
                <div className="flex items-center gap-2 rounded-lg bg-amber-50 px-3.5 py-2 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                  <AlertCircle className="h-4 w-4 shrink-0" />
                  <span>部分明细暂不可用：{unavailableText}</span>
                </div>
              )}

              {/* Core Summary Row */}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div className="rounded-xl border border-neutral-200/90 bg-neutral-50/70 p-3.5 dark:border-neutral-800 dark:bg-neutral-950/50">
                  <div className="flex items-center justify-between text-[11px] text-neutral-500 dark:text-neutral-400">
                    <span className="inline-flex items-center gap-1 font-medium">
                      <Wifi className="h-3.5 w-3.5" />
                      {account.carrier === 'broadnet' ? '通用流量' : '套餐流量'}
                    </span>
                    {dataPct !== null && (
                      <span
                        className={`font-mono text-xs font-bold tabular-nums ${getQuotaTextColor(
                          Math.round(dataPct)
                        )}`}
                      >
                        {Math.round(dataPct)}%
                      </span>
                    )}
                  </div>
                  <div className="mt-1.5 font-mono text-base font-bold tabular-nums text-neutral-900 dark:text-neutral-100">
                    {formatDataAmount(usage?.dataRemainingGiB)}
                  </div>
                  <QuotaProgressBar
                    percentage={dataPct === null ? -1 : dataPct}
                    size="sm"
                    className="mt-2"
                    ariaLabel="流量剩余比例"
                  />
                  <div className="mt-1.5 flex items-center justify-between font-mono text-[10px] text-neutral-500 dark:text-neutral-400">
                    <span>已用 {formatDataAmount(usage?.dataUsedGiB)}</span>
                    <span>总量 {formatDataAmount(usage?.dataTotalGiB)}</span>
                  </div>
                </div>

                <div className="rounded-xl border border-neutral-200/90 bg-neutral-50/70 p-3.5 dark:border-neutral-800 dark:bg-neutral-950/50">
                  <div className="flex items-center justify-between text-[11px] text-neutral-500 dark:text-neutral-400">
                    <span className="inline-flex items-center gap-1 font-medium">
                      <PhoneCall className="h-3.5 w-3.5" />
                      语音通话
                    </span>
                    {voicePct !== null && (
                      <span
                        className={`font-mono text-xs font-bold tabular-nums ${getQuotaTextColor(
                          Math.round(voicePct)
                        )}`}
                      >
                        {Math.round(voicePct)}%
                      </span>
                    )}
                  </div>
                  <div className="mt-1.5 font-mono text-base font-bold tabular-nums text-neutral-900 dark:text-neutral-100">
                    {formatVoiceMinutes(usage?.voiceRemaining)}
                  </div>
                  <QuotaProgressBar
                    percentage={voicePct === null ? -1 : voicePct}
                    size="sm"
                    className="mt-2"
                    ariaLabel="语音通话剩余比例"
                  />
                  <div className="mt-1.5 flex items-center justify-between font-mono text-[10px] text-neutral-500 dark:text-neutral-400">
                    <span>已用 {formatVoiceMinutes(usage?.voiceUsed)}</span>
                    <span>总量 {formatVoiceMinutes(usage?.voiceTotal)}</span>
                  </div>
                </div>

                <div className="rounded-xl border border-neutral-200/90 bg-neutral-50/70 p-3.5 dark:border-neutral-800 dark:bg-neutral-950/50">
                  <div className="flex items-center justify-between text-[11px] text-neutral-500 dark:text-neutral-400">
                    <span className="inline-flex items-center gap-1 font-medium">
                      <Wallet className="h-3.5 w-3.5" />
                      话费余额
                    </span>
                  </div>
                  <div className="mt-1.5 font-mono text-base font-bold tabular-nums text-neutral-900 dark:text-neutral-100">
                    {formatCNY(usage?.balanceCNY)}
                  </div>
                  {bill?.monthlySpend !== undefined && bill?.monthlySpend !== null && (
                    <div className="mt-3.5 flex items-center justify-between font-mono text-[10px] text-neutral-500 dark:text-neutral-400">
                      <span>本月已消费</span>
                      <span className="font-semibold text-neutral-700 dark:text-neutral-300">
                        {formatCNY(bill.monthlySpend)}
                      </span>
                    </div>
                  )}
                </div>
              </div>

              {/* Monthly Bill */}
              {billItems.length > 0 && (
                <div>
                  <div className="mb-3 flex items-center gap-1.5 font-semibold text-neutral-700 dark:text-neutral-300">
                    <Receipt className="h-4 w-4 text-neutral-500 dark:text-neutral-400" />
                    <span>本月账单</span>
                  </div>

                  <div
                    className={`grid gap-2.5 ${adaptiveGridCols(
                      billItems.length,
                      'grid-cols-1 sm:grid-cols-3'
                    )}`}
                  >
                    {billItems.map((item) => (
                      <div
                        key={item.label}
                        className="flex items-baseline justify-between rounded-xl border border-neutral-200/80 bg-neutral-50/60 px-3.5 py-2.5 dark:border-neutral-800 dark:bg-neutral-950/40"
                      >
                        <span className="text-[11px] text-neutral-500 dark:text-neutral-400">
                          {item.label}
                        </span>
                        <span
                          className={`font-mono text-sm font-bold tabular-nums ${
                            item.emphasize
                              ? 'text-neutral-900 dark:text-neutral-100'
                              : 'text-neutral-700 dark:text-neutral-300'
                          }`}
                        >
                          {item.value}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* Package Allowances */}
              <div>
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 font-semibold text-neutral-700 dark:text-neutral-300">
                    <Layers className="h-4 w-4 text-neutral-500 dark:text-neutral-400" />
                    <span>套餐资源包明细 ({allowances.length})</span>
                  </div>
                  {rollover !== undefined && rollover !== null && rollover > 0 && (
                    <span className="rounded-md bg-sky-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-sky-700 dark:bg-sky-950/60 dark:text-sky-300">
                      含结转 {formatDataAmount(rollover)}
                    </span>
                  )}
                </div>

                {allowances.length > 0 ? (
                  <div
                    className={`grid gap-2.5 ${adaptiveGridCols(
                      allowances.length,
                      'grid-cols-1 sm:grid-cols-2'
                    )}`}
                  >
                    {allowances.map((item, idx) => {
                      const pct =
                        item.total &&
                        item.total > 0 &&
                        item.remaining !== undefined &&
                        item.remaining !== null
                          ? Math.max(0, Math.min(100, (item.remaining / item.total) * 100))
                          : null;
                      const roundedPct = pct === null ? -1 : Math.round(pct);
                      return (
                        <div
                          key={`${item.kind}-${item.name}-${idx}`}
                          className="flex flex-col justify-between gap-2 rounded-xl border border-neutral-200/80 bg-neutral-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/40"
                        >
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0 flex-1">
                              <div className="flex items-center gap-1.5">
                                <span className="shrink-0 rounded bg-neutral-200/75 px-1.5 py-0.5 text-[10px] font-medium text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300">
                                  {item.category || getAllowanceKindLabel(item.kind)}
                                </span>
                                <span
                                  className="truncate text-xs font-semibold text-neutral-900 dark:text-neutral-100"
                                  title={item.name}
                                >
                                  {item.name || `${getAllowanceKindLabel(item.kind)}包`}
                                </span>
                              </div>
                            </div>
                            {pct !== null && (
                              <span
                                className={`shrink-0 font-mono text-xs font-bold tabular-nums ${getQuotaTextColor(
                                  roundedPct
                                )}`}
                              >
                                {roundedPct}%
                              </span>
                            )}
                          </div>

                          {pct !== null && (
                            <QuotaProgressBar
                              percentage={pct}
                              size="sm"
                              ariaLabel={`${item.name || '资源包'} 剩余比例`}
                            />
                          )}

                          <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[11px] tabular-nums">
                            <span className="text-neutral-700 dark:text-neutral-300">
                              余{' '}
                              <strong className="font-semibold text-neutral-900 dark:text-neutral-100">
                                {formatAllowanceValue(item.remaining, item.unit)}
                              </strong>
                              {item.total !== undefined && item.total !== null && (
                                <span className="text-neutral-400 dark:text-neutral-500">
                                  {' '}
                                  / {formatAllowanceValue(item.total, item.unit)}
                                </span>
                              )}
                            </span>
                            {item.validUntil && (
                              <span className="text-[10px] text-neutral-400 dark:text-neutral-500">
                                有效期至 {item.validUntil}
                              </span>
                            )}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                ) : (
                  <p className="rounded-lg border border-dashed border-neutral-200 p-4 text-center text-neutral-500 dark:border-neutral-800 dark:text-neutral-400">
                    暂无套餐资源包明细，请尝试点击下方「刷新」。
                  </p>
                )}
              </div>
            </div>

            {/* Modal Footer */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-b-2xl border-t border-neutral-200/80 bg-neutral-50/60 px-6 py-3.5 dark:border-neutral-800 dark:bg-neutral-950/50">
              <button
                type="button"
                onClick={handleDelete}
                className="inline-flex items-center gap-1.5 rounded-lg border border-rose-200 bg-rose-50/60 px-3 py-1.5 text-xs font-medium text-rose-600 transition-colors hover:bg-rose-100 active:scale-[0.98] dark:border-rose-900/50 dark:bg-rose-950/30 dark:text-rose-400 dark:hover:bg-rose-950/60"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>删除号码</span>
              </button>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={handleStartEditName}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-3 py-1.5 text-xs font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 active:scale-[0.98] dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
                >
                  <Pencil className="h-3.5 w-3.5" />
                  <span>修改备注</span>
                </button>

                <button
                  type="button"
                  onClick={handleReauth}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-3 py-1.5 text-xs font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 active:scale-[0.98] dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
                >
                  <MessageSquareCode className="h-3.5 w-3.5" />
                  <span>重新验证</span>
                </button>

                <button
                  type="button"
                  onClick={() => void refreshAccount(account.id)}
                  disabled={isRefreshing}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-1.5 text-xs font-medium text-white shadow-2xs transition-colors hover:bg-neutral-800 active:scale-[0.98] disabled:opacity-50 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
                >
                  <RefreshCw className={`h-3.5 w-3.5 ${isRefreshing ? 'animate-spin' : ''}`} />
                  <span>{isRefreshing ? '刷新中...' : '刷新'}</span>
                </button>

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
