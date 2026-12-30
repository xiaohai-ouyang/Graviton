import React from 'react';
import { CalendarClock, Clock, Users, Wallet } from 'lucide-react';
import { getDeepSeekAmountColorClass } from '../../utils/deepseek';
import { adaptiveGridCols } from '../../utils/layout';
import { getWindowBarClass } from '../../utils/minimax';
import { getQuotaTextColor, ResetTimeFormat } from '../../utils/quota';
import { ProviderLogo } from '../ProviderLogo';
import { QuotaProgressBar } from '../QuotaProgressBar';
import { ResetTimeText } from '../ResetTimeText';
import type {
  AccountContentBlock,
  AccountViewModel,
  BalanceBlock,
  QuotaBadgeTone,
  QuotaBlock,
  QuotaWindowItem,
} from './types';

export function getQuotaBadgeClass(tone: QuotaBadgeTone): string {
  switch (tone) {
    case 'accent':
      return 'bg-action text-action-foreground';
    case 'indigo':
      return 'bg-indigo-600 text-white dark:bg-indigo-500 dark:text-white';
    case 'healthy':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300';
    case 'warning':
      return 'status-warning tone-text tone-surface bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300';
    case 'danger':
      return 'bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300';
    default:
      return 'bg-neutral-100 text-neutral-600 dark:bg-neutral-800 dark:text-neutral-400';
  }
}

export const AccountAvatar: React.FC<{
  avatar: AccountViewModel['avatar'];
  isCurrent?: boolean;
  size?: 'card' | 'modal';
}> = ({ avatar, isCurrent, size = 'card' }) => {
  if (avatar.kind === 'provider') {
    return <ProviderLogo provider={avatar.provider} size="avatar" />;
  }

  const sizeClass =
    size === 'modal'
      ? 'h-10 w-10 text-base font-semibold'
      : 'h-9 w-9 text-sm font-bold';
  const toneClass = isCurrent
    ? size === 'modal'
      ? 'bg-emerald-500/15 text-emerald-700 ring-1 ring-emerald-500/30 dark:text-emerald-300'
      : 'bg-emerald-500/15 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300'
    : 'bg-neutral-100 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-200';

  return (
    <div
      className={`flex shrink-0 items-center justify-center rounded-xl ${sizeClass} ${toneClass}`}
    >
      {avatar.letter}
    </div>
  );
};

const GridQuotaTile: React.FC<{
  item: QuotaWindowItem;
  resetTimeFormat: ResetTimeFormat;
  nowMs: number;
}> = ({ item, resetTimeFormat, nowMs }) => {
  const width = item.unlimited ? 100 : Math.max(0, Math.min(item.barPercent, 100));
  const barToneClass = item.unlimited
    ? 'bg-emerald-500'
    : getWindowBarClass(item.barTonePercent);
  const valueToneClass =
    item.unlimited || item.valueTonePercent === null
      ? 'text-neutral-900 dark:text-neutral-100'
      : getQuotaTextColor(item.valueTonePercent);

  return (
    <div className="rounded-xl border border-neutral-200/75 bg-neutral-50/60 p-3 dark:border-neutral-800/80 dark:bg-neutral-950/45">
      <div className="flex items-baseline justify-between gap-1.5">
        <span className="shrink-0 whitespace-nowrap text-[11px] font-medium text-neutral-500 dark:text-neutral-400">
          {item.label}
        </span>
        <span
          className={`shrink-0 whitespace-nowrap font-mono text-xs font-bold tabular-nums ${valueToneClass}`}
        >
          {item.displayValue}
        </span>
      </div>

      <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-neutral-200/80 dark:bg-neutral-800">
        <div
          className={`h-full rounded-full transition-[width] duration-300 ${barToneClass}`}
          style={{ width: `${width}%` }}
        />
      </div>

      {(item.countsText || item.resetTime) && (
        <div className="mt-2 flex items-center justify-between gap-1.5 text-[10px] text-neutral-500 dark:text-neutral-400">
          <span className="shrink-0 whitespace-nowrap font-mono tabular-nums">
            {item.countsText || '—'}
          </span>
          {item.resetTime && (
            <span className="flex min-w-0 items-center gap-0.5 whitespace-nowrap">
              <Clock className="h-2.5 w-2.5 shrink-0" />
              <ResetTimeText
                resetTime={item.resetTime}
                format={resetTimeFormat}
                nowMs={nowMs}
                compact
              />
            </span>
          )}
        </div>
      )}
    </div>
  );
};

const StackQuotaRow: React.FC<{
  item: QuotaWindowItem;
  resetTimeFormat: ResetTimeFormat;
  nowMs: number;
  inModal?: boolean;
}> = ({ item, resetTimeFormat, nowMs, inModal }) => {
  const valueToneClass =
    item.valueTonePercent === null
      ? 'text-neutral-500 dark:text-neutral-400'
      : getQuotaTextColor(item.valueTonePercent);

  return (
    <div className="space-y-1">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[11px] font-medium text-neutral-600 dark:text-neutral-300">
          {item.label}
          {item.labelMeta && (
            <span className="ml-1 text-[10px] text-neutral-400 dark:text-neutral-500">
              {item.labelMeta}
            </span>
          )}
        </span>
        <div className="flex items-baseline gap-2">
          {!inModal && item.resetTime && (
            <ResetTimeText
              resetTime={item.resetTime}
              format={resetTimeFormat}
              nowMs={nowMs}
              absoluteStyle={item.resetAbsoluteStyle ?? 'bare'}
              className="text-[10px] text-neutral-400 dark:text-neutral-500"
            />
          )}
          {item.secondaryValue && (
            <span className="text-[10px] text-neutral-400 dark:text-neutral-500">
              {item.secondaryValue}
            </span>
          )}
          <span className={`font-mono text-sm font-bold tabular-nums ${valueToneClass}`}>
            {item.displayValue}
          </span>
        </div>
      </div>

      <QuotaProgressBar
        percentage={item.barTonePercent === null ? -1 : item.barPercent}
        colorPercentage={item.barTonePercent ?? undefined}
        size={item.barSize ?? 'md'}
        className="mt-0.5"
        ariaLabel={`${item.label} ${item.displayValue}`}
      />

      {inModal && item.resetTime && (
        <div className="flex items-center gap-1 text-[10px] text-neutral-500 dark:text-neutral-400">
          <Clock className="h-2.5 w-2.5 shrink-0" />
          <ResetTimeText
            resetTime={item.resetTime}
            format={resetTimeFormat}
            nowMs={nowMs}
            absoluteStyle="prefix"
          />
        </div>
      )}
    </div>
  );
};

export const QuotaBlockView: React.FC<{
  block: QuotaBlock;
  resetTimeFormat: ResetTimeFormat;
  nowMs: number;
  inModal?: boolean;
}> = ({ block, resetTimeFormat, nowMs, inModal }) => {
  if (block.layout === 'grid') {
    return (
      <div
        className={`grid gap-3 ${adaptiveGridCols(
          block.windows.length,
          'grid-cols-1 sm:grid-cols-2'
        )}`}
      >
        {block.windows.map((win) => (
          <GridQuotaTile
            key={win.id}
            item={win}
            resetTimeFormat={resetTimeFormat}
            nowMs={nowMs}
          />
        ))}
      </div>
    );
  }

  return (
    <div
      className={`rounded-xl border border-neutral-200/75 bg-neutral-50/70 dark:border-neutral-800/80 dark:bg-neutral-950/50 ${
        inModal ? 'p-3.5' : 'p-3'
      }`}
    >
      {(block.title || block.headerBadge || block.headerMeta) && (
        <div
          className={`flex flex-wrap items-center justify-between gap-2 ${
            inModal
              ? 'mb-2.5 border-b border-neutral-200/70 pb-2 dark:border-neutral-800'
              : 'mb-2'
          }`}
        >
          <div className="flex items-center gap-1.5">
            {block.titleIcon === 'team' && <Users className="h-3.5 w-3.5 text-indigo-500" />}
            {block.title && (
              <span className="text-xs font-semibold text-neutral-800 dark:text-neutral-200">
                {block.title}
              </span>
            )}
            {block.headerBadge && (
              <span
                className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${getQuotaBadgeClass(
                  block.headerBadge.tone
                )}`}
              >
                {block.headerBadge.label}
              </span>
            )}
          </div>
          {block.headerMeta && (
            <span className="inline-flex items-center gap-1 text-[11px] text-neutral-500 dark:text-neutral-400">
              <CalendarClock className="h-3 w-3" />
              {block.headerMeta}
            </span>
          )}
        </div>
      )}

      {block.windows.length > 0 ? (
        <div className={inModal ? 'space-y-3' : 'space-y-2.5'}>
          {block.windows.map((win) => (
            <StackQuotaRow
              key={win.id}
              item={win}
              resetTimeFormat={resetTimeFormat}
              nowMs={nowMs}
              inModal={inModal}
            />
          ))}
        </div>
      ) : block.emptyText ? (
        <p className="text-[11px] text-neutral-500 dark:text-neutral-400">{block.emptyText}</p>
      ) : null}

      {block.metaRows && block.metaRows.length > 0 && (
        <div className="mt-2.5 space-y-1 border-t border-neutral-200/70 pt-2 dark:border-neutral-800">
          {block.metaRows.map((row, idx) => (
            <div
              key={`${row.label}-${idx}`}
              className="flex items-center justify-between gap-2 text-[11px] text-neutral-500 dark:text-neutral-400"
            >
              <span>{row.label}</span>
              <span className="font-medium text-neutral-700 dark:text-neutral-300">
                {row.value}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

export const BalanceBlockView: React.FC<{ block: BalanceBlock }> = ({ block }) => {
  if (block.items.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-neutral-200 py-6 text-center text-neutral-400 dark:border-neutral-800 dark:text-neutral-500">
        <Wallet className="h-5 w-5 opacity-70" />
        <p className="mt-1.5 text-xs">{block.emptyText || '暂无币种余额明细'}</p>
      </div>
    );
  }

  return (
    <div
      className={`grid gap-3 ${adaptiveGridCols(
        block.items.length,
        'grid-cols-1 sm:grid-cols-2'
      )} ${block.dimmed ? 'opacity-65' : ''}`}
    >
      {block.items.map((item) => (
        <div
          key={item.currency}
          className="rounded-xl border border-neutral-200/75 bg-neutral-50/60 p-3.5 dark:border-neutral-800/80 dark:bg-neutral-950/45"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-neutral-500 dark:text-neutral-400">
              总可用余额
            </span>
            <span className="rounded bg-neutral-200/70 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-neutral-600 dark:bg-neutral-800 dark:text-neutral-300">
              {item.currency}
            </span>
          </div>

          <div
            className={`mt-1.5 font-mono text-2xl font-bold tracking-tight tabular-nums ${getDeepSeekAmountColorClass(
              item.tone
            )}`}
          >
            {item.totalFormatted}
          </div>

          {item.breakdowns.length > 0 && (
            <div className="mt-3 grid grid-cols-2 gap-2 border-t border-neutral-200/70 pt-2.5 dark:border-neutral-800/80">
              {item.breakdowns.map((entry) => (
                <div key={entry.label}>
                  <div className="text-[10px] text-neutral-500 dark:text-neutral-400">
                    {entry.label}
                  </div>
                  <div className="mt-0.5 font-mono text-xs font-semibold tabular-nums text-neutral-800 dark:text-neutral-200">
                    {entry.value}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      ))}
    </div>
  );
};

export const AccountBlocksView: React.FC<{
  blocks: AccountContentBlock[];
  resetTimeFormat: ResetTimeFormat;
  nowMs: number;
  inModal?: boolean;
}> = ({ blocks, resetTimeFormat, nowMs, inModal }) => {
  if (blocks.length === 0) return null;

  const allStackQuota =
    inModal &&
    blocks.length >= 2 &&
    blocks.every((b) => b.kind === 'quota' && b.layout === 'stack');

  if (allStackQuota) {
    return (
      <div
        className={`grid gap-3 ${adaptiveGridCols(
          blocks.length,
          'grid-cols-1 sm:grid-cols-2'
        )}`}
      >
        {blocks.map((block) => (
          <QuotaBlockView
            key={block.id}
            block={block as QuotaBlock}
            resetTimeFormat={resetTimeFormat}
            nowMs={nowMs}
            inModal
          />
        ))}
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {blocks.map((block) =>
        block.kind === 'quota' ? (
          <QuotaBlockView
            key={block.id}
            block={block}
            resetTimeFormat={resetTimeFormat}
            nowMs={nowMs}
            inModal={inModal}
          />
        ) : (
          <BalanceBlockView key={block.id} block={block} />
        )
      )}
    </div>
  );
};
