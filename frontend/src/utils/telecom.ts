import { TelecomAccountDisplay, TelecomCarrierId, TelecomUsageSnapshot } from '../types';

export interface CarrierVisualMeta {
  id: TelecomCarrierId;
  name: string;
  shortName: string;
  route: string;
}

export const CARRIER_ORDER: TelecomCarrierId[] = ['broadnet', 'telecom', 'unicom', 'mobile'];

export const CARRIER_META: Record<TelecomCarrierId, CarrierVisualMeta> = {
  broadnet: {
    id: 'broadnet',
    name: '中国广电',
    shortName: '广电',
    route: '/traffic/broadnet',
  },
  telecom: {
    id: 'telecom',
    name: '中国电信',
    shortName: '电信',
    route: '/traffic/telecom',
  },
  unicom: {
    id: 'unicom',
    name: '中国联通',
    shortName: '联通',
    route: '/traffic/unicom',
  },
  mobile: {
    id: 'mobile',
    name: '中国移动',
    shortName: '移动',
    route: '/traffic/mobile',
  },
};

export function isValidCarrierId(value?: string): value is TelecomCarrierId {
  return value === 'broadnet' || value === 'telecom' || value === 'unicom' || value === 'mobile';
}

export function getCarrierMeta(carrier: string): CarrierVisualMeta {
  if (isValidCarrierId(carrier)) {
    return CARRIER_META[carrier];
  }
  return CARRIER_META.broadnet;
}

export function formatPhoneDisplay(account: TelecomAccountDisplay, mask: boolean): string {
  if (mask) {
    return account.phoneMasked || maskPhoneString(account.phone);
  }
  return account.phone || account.phoneMasked || '未绑定号码';
}

export function maskPhoneString(phone?: string): string {
  const clean = (phone || '').replace(/[\s-]/g, '');
  if (clean.length === 11) {
    return `${clean.slice(0, 3)}****${clean.slice(7)}`;
  }
  if (clean.length <= 4) return '****';
  return `${clean.slice(0, 2)}****${clean.slice(-2)}`;
}

export function formatDataAmount(gib?: number | null): string {
  if (gib === undefined || gib === null || Number.isNaN(gib)) return '—';
  if (gib === 0) return '0 GB';
  if (gib > 0 && gib < 0.01) {
    const mib = gib * 1024;
    return `${formatTrimmedNumber(mib, 1)} MB`;
  }
  return `${formatTrimmedNumber(gib, 2)} GB`;
}

export function formatVoiceMinutes(mins?: number | null): string {
  if (mins === undefined || mins === null || Number.isNaN(mins)) return '—';
  return `${formatTrimmedNumber(mins, 0)} 分钟`;
}

export function formatAllowanceValue(val?: number | null, unit?: string): string {
  if (val === undefined || val === null || Number.isNaN(val)) return '—';
  if (unit === 'GiB' || unit === 'GB') {
    return formatDataAmount(val);
  }
  if (unit === 'min') {
    return `${formatTrimmedNumber(val, 0)} 分钟`;
  }
  return `${formatTrimmedNumber(val, 2)}${unit ? ` ${unit}` : ''}`;
}

export function formatCNY(amount?: number | null): string {
  if (amount === undefined || amount === null || Number.isNaN(amount)) return '—';
  return `¥${amount.toFixed(2)}`;
}

export function formatTrimmedNumber(val: number, decimals = 2): string {
  const fixed = val.toFixed(decimals);
  if (decimals <= 0) return fixed;
  return fixed.replace(/(\.\d*?[1-9])0+$/, '$1').replace(/\.0+$/, '');
}

export function getDataRemainingPercent(usage?: TelecomUsageSnapshot): number | null {
  if (!usage) return null;
  const total = usage.dataTotalGiB;
  const rem = usage.dataRemainingGiB;
  if (total === undefined || total === null || total <= 0) return null;
  if (rem === undefined || rem === null) return null;
  return Math.max(0, Math.min(100, (rem / total) * 100));
}

export function getVoiceRemainingPercent(usage?: TelecomUsageSnapshot): number | null {
  if (!usage) return null;
  const total = usage.voiceTotal;
  const rem = usage.voiceRemaining;
  if (total === undefined || total === null || total <= 0) return null;
  if (rem === undefined || rem === null) return null;
  return Math.max(0, Math.min(100, (rem / total) * 100));
}

export type TelecomSortMode = 'default' | 'data' | 'balance';

export function sortTelecomAccounts(
  accounts: TelecomAccountDisplay[],
  mode: TelecomSortMode
): TelecomAccountDisplay[] {
  if (mode === 'default') return accounts;
  return [...accounts].sort((a, b) => {
    if (mode === 'data') {
      const av = a.usage?.dataRemainingGiB ?? -1;
      const bv = b.usage?.dataRemainingGiB ?? -1;
      if (bv !== av) return bv - av;
    } else if (mode === 'balance') {
      const av = a.usage?.balanceCNY ?? -Infinity;
      const bv = b.usage?.balanceCNY ?? -Infinity;
      if (bv !== av) return bv - av;
    }
    return 0;
  });
}

export function getDataUsedPercent(usage?: TelecomUsageSnapshot): number | null {
  if (!usage) return null;
  const total = usage.dataTotalGiB;
  if (total === undefined || total === null || total <= 0) return null;
  if (usage.dataUsedGiB !== undefined && usage.dataUsedGiB !== null) {
    return Math.max(0, Math.min(100, (usage.dataUsedGiB / total) * 100));
  }
  if (usage.dataRemainingGiB !== undefined && usage.dataRemainingGiB !== null) {
    return Math.max(0, Math.min(100, ((total - usage.dataRemainingGiB) / total) * 100));
  }
  return null;
}

export type TelecomStatusTone = 'emerald' | 'amber' | 'rose' | 'neutral';

export function getTelecomStatusBadge(usage?: TelecomUsageSnapshot): {
  label: string;
  tone: TelecomStatusTone;
} {
  if (!usage) {
    return { label: '未查询', tone: 'neutral' };
  }
  if (usage.authInvalid) {
    return { label: '会话已过期', tone: 'rose' };
  }
  if (usage.errorMessage && !usage.lastRefreshedAt) {
    return { label: '查询失败', tone: 'rose' };
  }
  if (usage.errorMessage) {
    return { label: '刷新异常', tone: 'amber' };
  }
  if (usage.dataRemainingGiB !== undefined && usage.dataRemainingGiB !== null) {
    const remPct = getDataRemainingPercent(usage);
    if (remPct !== null && remPct <= 15) {
      return { label: '流量偏低', tone: 'amber' };
    }
    return { label: '正常', tone: 'emerald' };
  }
  return { label: '待刷新', tone: 'neutral' };
}

export function getTelecomBadgeClass(tone: TelecomStatusTone): string {
  switch (tone) {
    case 'emerald':
      return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300';
    case 'amber':
      return 'status-warning tone-text tone-surface bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300';
    case 'rose':
      return 'bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300';
    default:
      return 'bg-neutral-100 text-neutral-600 dark:bg-neutral-800 dark:text-neutral-400';
  }
}

export function getTelecomDataColorClass(remainingPct: number | null): string {
  if (remainingPct === null) return 'text-neutral-900 dark:text-neutral-100';
  if (remainingPct <= 15) return 'text-rose-600 dark:text-rose-400';
  if (remainingPct <= 35) return 'status-warning tone-text text-amber-600 dark:text-amber-400';
  return 'text-emerald-600 dark:text-emerald-400';
}

export function resolveSafeTrafficFallback(accounts: TelecomAccountDisplay[]): string {
  for (const cid of CARRIER_ORDER) {
    if (accounts.some((a) => a.carrier === cid)) {
      return CARRIER_META[cid].route;
    }
  }
  return '/overview';
}

export function isEmptyTrafficPath(
  pathname: string,
  accounts: TelecomAccountDisplay[],
  hasLoaded: boolean
): boolean {
  if (!hasLoaded || !pathname.startsWith('/traffic/')) return false;
  const slug = pathname.slice('/traffic/'.length).split('/')[0];
  if (!isValidCarrierId(slug)) return false;
  return !accounts.some((a) => a.carrier === slug);
}

export function formatUnavailableLabels(unavailable?: string[]): string {
  if (!unavailable || unavailable.length === 0) return '';
  const map: Record<string, string> = {
    bill: '本月账单',
    resources: '套餐资源包',
  };
  return unavailable.map((item) => map[item] || item).join('、');
}
