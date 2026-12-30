import type { ProviderId } from '../ProviderLogo';

export type QuotaBadgeTone =
  | 'accent'
  | 'indigo'
  | 'healthy'
  | 'warning'
  | 'danger'
  | 'neutral';

export type QuotaWindowKind = '5h' | 'weekly' | 'other';

export type AccountSortKey = 'default' | '5h' | 'weekly' | 'remaining' | 'balance';

export interface QuotaSortOption {
  id: AccountSortKey;
  label: string;
}

export interface QuotaPoolFilterOption {
  id: string;
  label: string;
}

export interface QuotaWindowItem {
  id: string;
  label: string;
  /** Optional inline suffix beside label, e.g. "(配额基数 1000)" */
  labelMeta?: string;
  /** Numeric remaining percentage for sorting (null when unknown, Infinity when unlimited) */
  sortValue: number | null;
  /** Main display text on right, e.g. "85%", "剩 75%", "不限量", "未知" */
  displayValue: string;
  /** Optional secondary text before displayValue, e.g. "已用 25%" */
  secondaryValue?: string;
  /** Value text semantic color percentage (0-100, or null for neutral/unlimited) */
  valueTonePercent: number | null;
  /** Bar fill width (0-100) */
  barPercent: number;
  /** Bar color percentage (0-100, or null for neutral) */
  barTonePercent: number | null;
  /** Visual bar height */
  barSize?: 'sm' | 'md';
  unlimited?: boolean;
  /** Optional count summary row (e.g. MiniMax "120 / 500") */
  countsText?: string;
  resetTime?: string;
  resetAbsoluteStyle?: 'suffix' | 'prefix' | 'bare';
  windowKind: QuotaWindowKind;
}

export interface QuotaBlockMetaRow {
  label: string;
  value: string;
}

export interface QuotaBlock {
  kind: 'quota';
  id: string;
  /** Optional model pool identifier for multi-pool filtering (e.g. 'gemini' | 'claude') */
  poolId?: string;
  title?: string;
  titleIcon?: 'team';
  headerBadge?: {
    label: string;
    tone: QuotaBadgeTone;
  };
  headerMeta?: string;
  /** 'stack' renders windows vertically inside one card; 'grid' renders side-by-side tiles */
  layout: 'stack' | 'grid';
  windows: QuotaWindowItem[];
  emptyText?: string;
  metaRows?: QuotaBlockMetaRow[];
}

export interface BalanceCurrencyItem {
  currency: string;
  totalFormatted: string;
  totalNumeric: number;
  tone: 'healthy' | 'low' | 'unavailable';
  breakdowns: { label: string; value: string }[];
}

export interface BalanceBlock {
  kind: 'balance';
  id: string;
  items: BalanceCurrencyItem[];
  dimmed?: boolean;
  emptyText?: string;
}

export type AccountContentBlock = QuotaBlock | BalanceBlock;

export interface AccountAuthAlert {
  message: string;
  actionLabel: string;
  onAction: () => void;
}

export interface AccountNotice {
  tone: 'neutral' | 'dashed';
  title: string;
  description?: string;
  actionLabel?: string;
  onAction?: () => void;
}

export interface AccountDetailModelItem {
  id: string;
  name: string;
  /** Remaining percentage (0-100 or -1 when unknown) used for semantic health color */
  percentage: number;
  /** Formatted display value respecting quotaDisplayMode (e.g. "72%" / "已用 28%" / "未知") */
  displayValue: string;
  resetTime?: string;
}

export interface AccountSwitchCapability {
  isCurrent: boolean;
  isSwitching: boolean;
  switchTitle: string;
  modalWarningText?: string;
  modalPrimaryLabel: string;
  modalPrimaryTitle: string;
  onSwitch: () => void;
  onModalPrimarySwitch: () => void;
}

export interface AccountManageAction {
  label: string;
  icon: 'edit' | 'reauth';
  onClick: () => void;
}

export interface AccountMetaChip {
  text: string;
  mono?: boolean;
  pill?: boolean;
  maxWidth?: boolean;
}

export interface AccountViewModel {
  id: string;
  provider: ProviderId;
  title: string;
  /** When true, sensitive identifiers are masked so hover tooltips must not leak raw text */
  masked?: boolean;
  avatar: { kind: 'letter'; letter: string } | { kind: 'provider'; provider: ProviderId };
  badge: {
    label: string;
    tone: QuotaBadgeTone;
    uppercase?: boolean;
  };
  /** Optional metadata chips shown in card subtitle & modal header before last-refreshed time */
  metaChips: AccountMetaChip[];
  lastRefreshedAt?: string;
  lastSwitchedAt?: string;
  isCurrent?: boolean;
  isForbidden?: boolean;
  tierRank: number;
  isRefreshing: boolean;
  refreshLabel: string;
  refreshAriaLabel: string;
  /** Composable quota and/or balance blocks */
  blocks: AccountContentBlock[];
  authAlert?: AccountAuthAlert;
  notice?: AccountNotice;
  errorMessage?: string;
  errorTone?: 'warning' | 'danger';
  /** Subtle text at bottom-left of card (Antigravity parity) */
  footerHint: string;
  /** Optional individual model breakdown shown inside detail modal */
  detailModels?: AccountDetailModelItem[];
  /** Optional account switch capability (adds switch button on card & detail modal) */
  switchCapability?: AccountSwitchCapability;
  /** Optional edit/reauth action shown in detail modal footer */
  manageAction?: AccountManageAction;
  onRefresh: () => void;
  onDelete: () => void;
}

export interface ProviderPageContext {
  id: ProviderId;
  title: string;
  loadingText: string;
  emptyTitle: string;
  emptyDescription: string;
  emptyActionLabel: string;
  emptyActionIcon: 'user' | 'link' | 'key';
  onEmptyAction: () => void;
  hasLoaded: boolean;
  loading: boolean;
  refreshingAll: boolean;
  refreshAllDisabled: boolean;
  refreshProgress: { completed: number; total: number } | null;
  onRefreshAll: () => void;
  accounts: AccountViewModel[];
  /** Optional toolbar status pill on the left (e.g. Antigravity active account) */
  activeStatus?: {
    activeEmail: string | null;
    unknownLabel: string;
  };
  /** Optional multi-pool filter options (e.g. Antigravity: 全部额度 / Gemini 额度 / Claude 额度) */
  poolFilterOptions?: QuotaPoolFilterOption[];
  sortOptions: QuotaSortOption[];
  defaultPoolFilter: string;
  /** Whether this provider renders quota bars/percentages that support the 已用/剩余 toggle */
  supportsQuotaDisplayMode: boolean;
  /** Total account counts across all quota providers for safe fallback navigation */
  allCounts: Record<ProviderId, number>;
}
