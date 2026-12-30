import {
  AccountDisplay,
  DeepSeekAccountDisplay,
  MiniMaxAccountDisplay,
  QianwenAccountDisplay,
} from '../../types';
import {
  formatCurrencyAmount,
  getBalanceInfoTone,
  getDeepSeekStatusBadge,
  maskDeepSeekKeyPreview,
  parseBalanceAmount,
} from '../../utils/deepseek';
import {
  MINIMAX_WINDOW_LABEL,
  formatRemainingPercent,
  formatWindowCounts,
  formatWindowRemaining,
  getMiniMaxStatusBadge,
  isWindowUnlimited,
  minimaxRegionLabel,
} from '../../utils/minimax';
import {
  formatBucketLabel,
  formatQuotaByMode,
  getTierRank,
  isPaidTier,
  maskAccountIdentity,
  type QuotaDisplayMode,
} from '../../utils/quota';
import type {
  AccountContentBlock,
  AccountSortKey,
  AccountViewModel,
  BalanceBlock,
  QuotaBadgeTone,
  QuotaBlock,
  QuotaSortOption,
  QuotaWindowItem,
  QuotaWindowKind,
} from './types';

function formatDateOnly(isoStr?: string): string {
  if (!isoStr) return '未知';
  const d = new Date(isoStr);
  if (isNaN(d.getTime())) return isoStr;
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

export function classifyWindowKind(raw?: string): QuotaWindowKind {
  const lower = (raw || '').toLowerCase();
  if (
    lower.includes('5h') ||
    lower.includes('5 hour') ||
    lower.includes('five hour') ||
    lower.includes('5 小时') ||
    lower.includes('5小时') ||
    lower === 'interval'
  ) {
    return '5h';
  }
  if (
    lower.includes('week') ||
    lower === '7d' ||
    lower.includes('周')
  ) {
    return 'weekly';
  }
  return 'other';
}

function classifyAntigravityPool(displayName?: string): string {
  const lower = (displayName || '').toLowerCase();
  if (lower.includes('gemini')) return 'gemini';
  if (lower.includes('claude')) return 'claude';
  return 'other';
}

export interface AdapterDisplayOptions {
  maskAccount: boolean;
  quotaDisplayMode: QuotaDisplayMode;
}

export function adaptAntigravityAccount(
  account: AccountDisplay,
  deps: {
    isRefreshing: boolean;
    isSwitching: boolean;
    onRefresh: () => void;
    onSwitch: (mode?: 'default' | 'isolated') => void;
    onDelete: () => void;
  },
  display: AdapterDisplayOptions
): AccountViewModel {
  const { maskAccount, quotaDisplayMode } = display;
  const tier = account.subscriptionTier || 'FREE';
  const groups = account.groups || [];
  const pct = account.remainingPercentage;
  const isUnknown = pct < 0;
  const shownEmail = maskAccount ? maskAccountIdentity(account.email) : account.email;

  const blocks: AccountContentBlock[] =
    groups.length > 0
      ? groups.map((group, gIdx): QuotaBlock => {
          const windows: QuotaWindowItem[] = (group.buckets || []).map((b, bIdx) => {
            const bucketPct = Math.round(b.remainingFraction * 100);
            const formatted = formatQuotaByMode(bucketPct, quotaDisplayMode);
            const rawLabel = b.displayName || b.window || b.bucketId;
            return {
              id: `${gIdx}-${bIdx}`,
              label: formatBucketLabel(rawLabel),
              sortValue: bucketPct,
              displayValue: formatted.label,
              valueTonePercent: formatted.remainingPct,
              barPercent: formatted.barPct,
              barTonePercent: formatted.remainingPct,
              barSize: 'md',
              resetTime: b.resetTime,
              resetAbsoluteStyle: 'suffix',
              windowKind: classifyWindowKind(b.window || b.bucketId || b.displayName),
            };
          });
          return {
            kind: 'quota',
            id: `ag-group-${gIdx}`,
            poolId: classifyAntigravityPool(group.displayName),
            title: group.displayName || '通用分组',
            layout: 'stack',
            windows,
            emptyText: '暂无生效中的计费窗口',
          };
        })
      : [
          {
            kind: 'quota',
            id: 'ag-fallback',
            poolId: 'other',
            layout: 'stack',
            windows: [
              (() => {
                const formatted = formatQuotaByMode(pct, quotaDisplayMode);
                return {
                  id: 'ag-overall',
                  label: quotaDisplayMode === 'used' ? '综合已用额度' : '综合剩余额度',
                  sortValue: isUnknown ? null : pct,
                  displayValue: formatted.label,
                  valueTonePercent: isUnknown ? null : formatted.remainingPct,
                  barPercent: isUnknown ? 0 : formatted.barPct,
                  barTonePercent: isUnknown ? null : formatted.remainingPct,
                  barSize: 'md',
                  resetTime: account.resetTime,
                  resetAbsoluteStyle: 'bare',
                  windowKind: 'other',
                };
              })(),
            ],
          },
        ];

  const metaChips =
    account.name && account.name !== account.email
      ? [
          {
            text: maskAccount ? maskAccountIdentity(account.name) : account.name,
            maxWidth: true,
          },
        ]
      : [];

  return {
    id: account.id,
    provider: 'antigravity',
    title: shownEmail,
    masked: maskAccount,
    avatar: { kind: 'letter', letter: account.email.charAt(0).toUpperCase() },
    badge: {
      label: tier,
      tone: isPaidTier(tier) ? 'accent' : 'neutral',
      uppercase: true,
    },
    metaChips,
    lastRefreshedAt: account.lastRefreshedAt,
    lastSwitchedAt: account.lastSwitchedAt,
    isCurrent: account.isCurrent,
    isForbidden: account.isForbidden,
    tierRank: getTierRank(tier),
    isRefreshing: deps.isRefreshing,
    refreshLabel: '刷新额度',
    refreshAriaLabel: `刷新账号 ${shownEmail} 额度`,
    blocks,
    errorMessage: account.errorMessage || undefined,
    errorTone: 'warning',
    footerHint:
      account.models && account.models.length > 0
        ? `${account.models.length} 个模型明细`
        : '账号详情与管理',
    detailModels: (account.models || [])
      .map((m, idx) => ({
        id: `${m.name}-${idx}`,
        name: m.displayName || m.name,
        percentage: m.percentage,
        displayValue: formatQuotaByMode(m.percentage, quotaDisplayMode).label,
        resetTime: m.resetTime,
      }))
      .sort((a, b) => b.percentage - a.percentage),
    switchCapability: {
      isCurrent: account.isCurrent,
      isSwitching: deps.isSwitching,
      switchTitle: '切换会重启 Antigravity，必要时强制退出，请先保存工作',
      modalWarningText: '请先保存工作。切换时 Antigravity 将自动退出，必要时会强制结束旧进程。',
      modalPrimaryLabel: account.isCurrent ? '打开独立环境' : '切换到此账号',
      modalPrimaryTitle: account.isCurrent
        ? '使用该账号独立的配置和会话缓存'
        : '使用与桌面快捷方式相同的默认环境',
      onSwitch: () => deps.onSwitch('default'),
      onModalPrimarySwitch: () => deps.onSwitch(account.isCurrent ? 'isolated' : 'default'),
    },
    onRefresh: deps.onRefresh,
    onDelete: deps.onDelete,
  };
}

export function adaptQianwenAccount(
  account: QianwenAccountDisplay,
  deps: {
    isRefreshing: boolean;
    onRefresh: () => void;
    onReauth: () => void;
    onDelete: () => void;
  },
  display: AdapterDisplayOptions
): AccountViewModel {
  const { maskAccount, quotaDisplayMode } = display;
  const quota = account.quota;
  const personal = quota?.personal;
  const team = quota?.team;
  const hasPersonal = personal?.status === 'active';
  const hasTeam = team?.status === 'active';

  const rawDisplayName = account.name || account.email || account.aliyunId || '千问账号';
  const displayName = maskAccount ? maskAccountIdentity(rawDisplayName) : rawDisplayName;
  const shownAliyunId = account.aliyunId
    ? maskAccount
      ? maskAccountIdentity(account.aliyunId)
      : account.aliyunId
    : '';
  const subLabel =
    account.email && account.aliyunId && account.email !== account.aliyunId
      ? `ID: ${shownAliyunId}`
      : account.aliyunId && rawDisplayName !== account.aliyunId
        ? `ID: ${shownAliyunId}`
        : '';

  const tierLabel = hasPersonal
    ? personal?.planName || personal?.specCode || '个人版'
    : hasTeam
      ? team?.planName || '团队版'
      : '未订阅';

  const blocks: AccountContentBlock[] = [];

  if (hasPersonal && personal) {
    const windows: QuotaWindowItem[] = (personal.cycles || []).map((cycle) => {
      const remPct = Math.round(cycle.remainingPercentage);
      const usedPct = Math.round(cycle.usedPercentage);
      const isUsed = quotaDisplayMode === 'used';
      return {
        id: cycle.cycle,
        label: cycle.label || cycle.cycle,
        labelMeta: cycle.totalQuota ? `(配额基数 ${cycle.totalQuota})` : undefined,
        sortValue: remPct,
        displayValue: isUsed ? `已用 ${usedPct}%` : `剩余 ${remPct}%`,
        secondaryValue: isUsed ? `剩余 ${remPct}%` : `已用 ${usedPct}%`,
        valueTonePercent: remPct,
        barPercent: isUsed ? usedPct : remPct,
        barTonePercent: remPct,
        barSize: 'sm',
        resetTime: cycle.resetTime,
        windowKind: classifyWindowKind(cycle.cycle || cycle.label),
      };
    });

    blocks.push({
      kind: 'quota',
      id: 'qw-personal',
      title: `个人版 · ${personal.planName || personal.specCode}`,
      headerBadge: {
        label: personal.autoRenew ? '自动续费' : '手动续费',
        tone: personal.autoRenew ? 'healthy' : 'neutral',
      },
      headerMeta: `到期 ${formatDateOnly(personal.endTime)}（剩 ${personal.remainingDays} 天）`,
      layout: 'stack',
      windows,
      emptyText: '暂未获取到周期用量数据',
    });
  }

  if (hasTeam && team) {
    const windows: QuotaWindowItem[] = [];
    if (team.totalCredits > 0) {
      const remPct = Math.round(team.remainingPercentage);
      const usedPct = Math.max(0, Math.min(100, 100 - remPct));
      const usedCredits = Math.max(0, team.totalCredits - team.remainingCredits);
      const isUsed = quotaDisplayMode === 'used';
      windows.push({
        id: 'team-credits',
        label: isUsed
          ? `Credits 已用（${usedCredits} / ${team.totalCredits}）`
          : `Credits 余量（${team.remainingCredits} / ${team.totalCredits}）`,
        sortValue: remPct,
        displayValue: isUsed ? `已用 ${usedPct}%` : `剩余 ${remPct}%`,
        valueTonePercent: remPct,
        barPercent: isUsed ? usedPct : remPct,
        barTonePercent: remPct,
        barSize: 'sm',
        resetTime: team.resetTime,
        windowKind: 'other',
      });
    }

    const metaRows: { label: string; value: string }[] = [];
    if (team.addonRemaining > 0) {
      metaRows.push({ label: '加量包剩余 Credits', value: String(team.addonRemaining) });
    }
    for (const sg of team.seatGroups || []) {
      metaRows.push({
        label: `席位 ${sg.specType}（已分配 ${sg.assigned}/${sg.seats}）`,
        value: `${sg.remainingCredits}/${sg.totalCredits} Credits`,
      });
    }

    blocks.push({
      kind: 'quota',
      id: 'qw-team',
      title: team.planName || '团队版 Token Plan',
      titleIcon: 'team',
      headerBadge:
        typeof team.autoRenew === 'boolean'
          ? {
              label: team.autoRenew ? '自动续费' : '未自动续费',
              tone: team.autoRenew ? 'healthy' : 'neutral',
            }
          : undefined,
      headerMeta: team.endTime
        ? `到期 ${formatDateOnly(team.endTime)}${team.remainingDays > 0 ? `（剩 ${team.remainingDays} 天）` : ''}`
        : undefined,
      layout: 'stack',
      windows,
      metaRows: metaRows.length > 0 ? metaRows : undefined,
    });
  }

  return {
    id: account.id,
    provider: 'qianwen',
    title: displayName,
    masked: maskAccount,
    avatar: { kind: 'provider', provider: 'qianwen' },
    badge: {
      label: tierLabel,
      tone: hasPersonal || hasTeam ? 'indigo' : 'neutral',
      uppercase: true,
    },
    metaChips: subLabel ? [{ text: subLabel }] : [],
    lastRefreshedAt: quota?.lastRefreshedAt,
    tierRank: hasTeam ? 25 : hasPersonal ? 20 : 10,
    isRefreshing: deps.isRefreshing,
    refreshLabel: '刷新额度',
    refreshAriaLabel: `刷新千问账号 ${displayName} 额度`,
    blocks,
    authAlert: quota?.authExpired
      ? {
          message: '授权已过期，请重新授权后再查询',
          actionLabel: '重新授权',
          onAction: deps.onReauth,
        }
      : undefined,
    notice:
      !hasPersonal && !hasTeam && !quota?.authExpired
        ? {
            tone: 'dashed',
            title: '当前账号暂无有效的 Token Plan 套餐订阅（个人版 / 团队版均未开通或已到期）。',
          }
        : undefined,
    errorMessage: !quota?.authExpired && quota?.errorMessage ? quota.errorMessage : undefined,
    errorTone: 'danger',
    footerHint: '账号详情与管理',
    manageAction: {
      label: '重新授权',
      icon: 'reauth',
      onClick: deps.onReauth,
    },
    onRefresh: deps.onRefresh,
    onDelete: deps.onDelete,
  };
}

export function adaptDeepSeekAccount(
  account: DeepSeekAccountDisplay,
  deps: {
    isRefreshing: boolean;
    onRefresh: () => void;
    onEdit: () => void;
    onDelete: () => void;
  },
  display: AdapterDisplayOptions
): AccountViewModel {
  const { maskAccount } = display;
  const balance = account.balance;
  const infos = balance?.balanceInfos || [];
  const status = getDeepSeekStatusBadge(balance);
  const rawDisplayName = account.name || account.keyPreview || 'DeepSeek 账号';
  const displayName = maskAccount ? maskAccountIdentity(rawDisplayName) : rawDisplayName;
  const shownKey = account.keyPreview
    ? maskAccount
      ? maskDeepSeekKeyPreview(account.keyPreview)
      : account.keyPreview
    : '';

  const badgeTone: QuotaBadgeTone =
    status.tone === 'healthy'
      ? 'healthy'
      : status.tone === 'low'
        ? 'warning'
        : 'danger';

  const balanceBlock: BalanceBlock = {
    kind: 'balance',
    id: 'ds-balance',
    dimmed: Boolean(balance?.authInvalid),
    emptyText: '暂无币种余额明细',
    items: infos.map((info) => ({
      currency: info.currency,
      totalFormatted: formatCurrencyAmount(info.currency, info.totalBalance),
      totalNumeric: parseBalanceAmount(info.totalBalance),
      tone: getBalanceInfoTone(Boolean(balance?.isAvailable), info),
      breakdowns: [
        { label: '充值余额', value: formatCurrencyAmount(info.currency, info.toppedUpBalance) },
        { label: '赠金余额', value: formatCurrencyAmount(info.currency, info.grantedBalance) },
      ],
    })),
  };

  return {
    id: account.id,
    provider: 'deepseek',
    title: displayName,
    masked: maskAccount,
    avatar: { kind: 'provider', provider: 'deepseek' },
    badge: {
      label: status.label,
      tone: badgeTone,
    },
    metaChips: shownKey ? [{ text: shownKey, mono: true }] : [],
    lastRefreshedAt: balance?.lastRefreshedAt,
    isForbidden: Boolean(balance?.authInvalid || !balance?.isAvailable),
    tierRank: 10,
    isRefreshing: deps.isRefreshing,
    refreshLabel: '刷新余额',
    refreshAriaLabel: `刷新 DeepSeek 账号 ${displayName} 余额`,
    blocks: [balanceBlock],
    authAlert: balance?.authInvalid
      ? {
          message: balance.errorMessage || 'API Key 无效或已失效，请前往设置更新',
          actionLabel: '更新 Key',
          onAction: deps.onEdit,
        }
      : undefined,
    errorMessage: !balance?.authInvalid && balance?.errorMessage ? balance.errorMessage : undefined,
    errorTone: 'danger',
    footerHint: '账号详情与管理',
    manageAction: {
      label: '编辑账号',
      icon: 'edit',
      onClick: deps.onEdit,
    },
    onRefresh: deps.onRefresh,
    onDelete: deps.onDelete,
  };
}

export function adaptMiniMaxAccount(
  account: MiniMaxAccountDisplay,
  deps: {
    isRefreshing: boolean;
    onRefresh: () => void;
    onEdit: () => void;
    onDelete: () => void;
  },
  display: AdapterDisplayOptions
): AccountViewModel {
  const { maskAccount, quotaDisplayMode } = display;
  const quota = account.quota;
  const status = getMiniMaxStatusBadge(quota);
  const rawDisplayName = account.name || account.keyPreview || 'MiniMax 账号';
  const displayName = maskAccount ? maskAccountIdentity(rawDisplayName) : rawDisplayName;
  const shownKey = account.keyPreview
    ? maskAccount
      ? maskDeepSeekKeyPreview(account.keyPreview)
      : account.keyPreview
    : '';

  const badgeTone: QuotaBadgeTone =
    status.tone === 'healthy'
      ? 'healthy'
      : status.tone === 'warning'
        ? 'warning'
        : status.tone === 'exhausted'
          ? 'danger'
          : 'neutral';

  const buildMiniMaxWindow = (
    id: string,
    label: string,
    win: MiniMaxAccountDisplay['quota'] extends infer Q
      ? Q extends { interval?: infer W }
        ? W
        : never
      : never,
    windowKind: '5h' | 'weekly',
    boostPermille?: number
  ): QuotaWindowItem => {
    const unlimited = isWindowUnlimited(win);
    const remPct = formatWindowRemaining(win, boostPermille);
    const isUsed = quotaDisplayMode === 'used';

    if (unlimited) {
      return {
        id,
        label,
        sortValue: Number.POSITIVE_INFINITY,
        displayValue: '不限量',
        valueTonePercent: null,
        barPercent: 100,
        barTonePercent: 100,
        barSize: 'sm',
        unlimited: true,
        countsText: formatWindowCounts(win),
        resetTime: win?.resetAt,
        windowKind,
      };
    }

    const rawRem =
      win && win.hasCounts && win.totalCount > 0
        ? Math.min(Math.max(win.remainingPercent, 0), 100)
        : null;
    const usedPct = rawRem === null ? null : Math.max(0, Math.min(100, 100 - rawRem));
    const shownPct = isUsed ? usedPct : remPct;
    const barPct = shownPct === null ? 0 : Math.min(shownPct, 100);
    const countsText =
      win && win.hasCounts && win.totalCount > 0
        ? isUsed
          ? `${Math.max(0, win.totalCount - win.remainingCount)}/${win.totalCount}`
          : `${win.remainingCount}/${win.totalCount}`
        : formatWindowCounts(win);
    const pctText = formatRemainingPercent(shownPct);

    return {
      id,
      label,
      sortValue: remPct,
      displayValue: shownPct === null ? pctText : `${isUsed ? '已用' : '剩余'} ${pctText}`,
      valueTonePercent: remPct,
      barPercent: barPct,
      barTonePercent: remPct,
      barSize: 'sm',
      unlimited: false,
      countsText,
      resetTime: win?.resetAt,
      windowKind,
    };
  };

  const blocks: AccountContentBlock[] = quota?.notSubscribed
    ? []
    : [
        {
          kind: 'quota',
          id: 'mm-windows',
          layout: 'grid',
          windows: [
            buildMiniMaxWindow('interval', MINIMAX_WINDOW_LABEL.interval, quota?.interval, '5h'),
            buildMiniMaxWindow(
              'weekly',
              MINIMAX_WINDOW_LABEL.weekly,
              quota?.weekly,
              'weekly',
              quota?.weeklyBoostPermille
            ),
          ],
        },
      ];

  const metaChips = [
    { text: minimaxRegionLabel(account.region), pill: true },
    ...(shownKey ? [{ text: shownKey, mono: true }] : []),
  ];

  return {
    id: account.id,
    provider: 'minimax',
    title: displayName,
    masked: maskAccount,
    avatar: { kind: 'provider', provider: 'minimax' },
    badge: {
      label: status.label,
      tone: badgeTone,
    },
    metaChips,
    lastRefreshedAt: quota?.lastRefreshedAt,
    isForbidden: Boolean(quota?.authInvalid || quota?.notSubscribed || quota?.notInPlan),
    tierRank: 10,
    isRefreshing: deps.isRefreshing,
    refreshLabel: '刷新额度',
    refreshAriaLabel: `刷新 MiniMax 账号 ${displayName} 额度`,
    blocks,
    authAlert: quota?.authInvalid
      ? {
          message: quota.errorMessage || 'API Key 无效或已失效，请前往设置更新',
          actionLabel: '更新 Key',
          onAction: deps.onEdit,
        }
      : undefined,
    notice: quota?.notSubscribed
      ? {
          tone: 'dashed',
          title: '非订阅密钥，无额度数据',
          description: 'sk-api 开头的按量付费密钥不计入 M Plan 额度，本版本暂不查询其余额。',
          actionLabel: '更换为 M Plan 密钥',
          onAction: deps.onEdit,
        }
      : quota?.notInPlan
        ? {
            tone: 'neutral',
            title: '当前账号没有该模型的套餐额度（不在当前套餐中）。',
          }
        : undefined,
    errorMessage: !quota?.authInvalid && quota?.errorMessage ? quota.errorMessage : undefined,
    errorTone: 'danger',
    footerHint: '账号详情与管理',
    manageAction: {
      label: '编辑账号',
      icon: 'edit',
      onClick: deps.onEdit,
    },
    onRefresh: deps.onRefresh,
    onDelete: deps.onDelete,
  };
}

/** Filters an account's visible quota blocks when a multi-pool filter is active. */
export function filterAccountBlocks(
  blocks: AccountContentBlock[],
  poolFilter: string
): AccountContentBlock[] {
  if (!poolFilter || poolFilter === 'all') return blocks;
  const filtered = blocks.filter(
    (block) => block.kind !== 'quota' || !block.poolId || block.poolId === poolFilter
  );
  return filtered.length > 0 ? filtered : blocks;
}

/** Derives universal sort options directly from the accounts' composable blocks. */
export function deriveSortOptions(
  accounts: AccountViewModel[],
  preferred?: QuotaSortOption[]
): QuotaSortOption[] {
  if (preferred) return preferred;

  let has5h = false;
  let hasWeekly = false;
  let hasQuota = false;
  let hasBalance = false;

  for (const acc of accounts) {
    for (const block of acc.blocks) {
      if (block.kind === 'quota') {
        hasQuota = true;
        for (const win of block.windows) {
          if (win.windowKind === '5h') has5h = true;
          if (win.windowKind === 'weekly') hasWeekly = true;
        }
      } else if (block.kind === 'balance') {
        hasBalance = true;
      }
    }
  }

  const options: QuotaSortOption[] = [{ id: 'default', label: '默认顺序' }];
  if (has5h || hasWeekly) {
    if (has5h) options.push({ id: '5h', label: '5 小时额度' });
    if (hasWeekly) options.push({ id: 'weekly', label: '本周额度' });
  } else if (hasQuota) {
    options.push({ id: 'remaining', label: '剩余额度' });
  }
  if (hasBalance) {
    options.push({ id: 'balance', label: '可用余额' });
  }
  return options;
}

function windowNumericScore(win: QuotaWindowItem): number {
  if (win.sortValue === null) return -1;
  if (!Number.isFinite(win.sortValue)) return 1000;
  return win.sortValue;
}

function getQuotaBlockWindowScore(
  block: QuotaBlock,
  target: '5h' | 'weekly' | 'remaining'
): number {
  if (block.windows.length === 0) return -1;
  if (target === '5h' || target === 'weekly') {
    const matched = block.windows
      .filter((w) => w.windowKind === target)
      .map(windowNumericScore)
      .filter((v) => v >= 0);
    if (matched.length > 0) return Math.min(...matched);
  }
  const all = block.windows.map(windowNumericScore).filter((v) => v >= 0);
  return all.length > 0 ? Math.min(...all) : -1;
}

function getQuotaScores(
  account: AccountViewModel,
  target: '5h' | 'weekly' | 'remaining',
  poolFilter: string
): { primary: number; overallAvg: number; overallMin: number } {
  if (account.authAlert || account.notice?.tone === 'dashed') {
    return { primary: -2, overallAvg: -2, overallMin: -2 };
  }
  const allQuotaBlocks = account.blocks.filter(
    (b): b is QuotaBlock => b.kind === 'quota' && b.windows.length > 0
  );
  if (allQuotaBlocks.length === 0) {
    return { primary: -1, overallAvg: -1, overallMin: -1 };
  }

  const scopedBlocks =
    poolFilter && poolFilter !== 'all'
      ? allQuotaBlocks.filter((b) => b.poolId === poolFilter)
      : allQuotaBlocks;

  const scopedScores = scopedBlocks
    .map((b) => getQuotaBlockWindowScore(b, target))
    .filter((v) => v >= 0);

  const allScores = allQuotaBlocks
    .map((b) => getQuotaBlockWindowScore(b, 'remaining'))
    .filter((v) => v >= 0);

  const primary =
    scopedScores.length > 0
      ? scopedScores.reduce((sum, v) => sum + v, 0) / scopedScores.length
      : -1;
  const overallAvg =
    allScores.length > 0
      ? allScores.reduce((sum, v) => sum + v, 0) / allScores.length
      : -1;
  const overallMin = allScores.length > 0 ? Math.min(...allScores) : -1;

  return { primary, overallAvg, overallMin };
}

function getBalanceSortScore(account: AccountViewModel): number {
  if (account.authAlert) return -2;
  const balanceBlocks = account.blocks.filter((b): b is BalanceBlock => b.kind === 'balance');
  if (balanceBlocks.length === 0) return -1;

  let totalEquivalent = 0;
  let hasAny = false;
  for (const block of balanceBlocks) {
    for (const item of block.items) {
      hasAny = true;
      const code = item.currency.toUpperCase();
      const weight = code === 'USD' ? 7.2 : 1;
      totalEquivalent += item.totalNumeric * weight;
    }
  }
  if (!hasAny) return -1;
  return totalEquivalent;
}

/**
 * Sorts unified AccountViewModels:
 * - 'default': preserves store order.
 * - '5h' | 'weekly' | 'remaining':
 *   - When poolFilter === 'all' (multi-pool weighted order): tierRank desc -> forbidden asc -> composite window average desc -> overall min desc.
 *   - When a specific pool is selected (e.g. 'gemini' / 'claude'): forbidden asc -> selected pool window score desc -> tierRank desc -> overall avg desc.
 * - 'balance': available/valid first -> normalized total balance desc.
 */
export function sortAccountViewModels(
  accounts: AccountViewModel[],
  sortKey: AccountSortKey,
  poolFilter: string
): AccountViewModel[] {
  if (sortKey === 'default') return accounts;

  return [...accounts].sort((a, b) => {
    if (sortKey === 'balance') {
      const availDiff = Number(Boolean(a.isForbidden)) - Number(Boolean(b.isForbidden));
      if (availDiff !== 0) return availDiff;
      return getBalanceSortScore(b) - getBalanceSortScore(a);
    }

    const scoreA = getQuotaScores(a, sortKey, poolFilter);
    const scoreB = getQuotaScores(b, sortKey, poolFilter);

    if (!poolFilter || poolFilter === 'all') {
      const tierDiff = b.tierRank - a.tierRank;
      if (tierDiff !== 0) return tierDiff;

      const forbiddenDiff = Number(Boolean(a.isForbidden)) - Number(Boolean(b.isForbidden));
      if (forbiddenDiff !== 0) return forbiddenDiff;

      if (scoreB.primary !== scoreA.primary) return scoreB.primary - scoreA.primary;
      if (scoreB.overallAvg !== scoreA.overallAvg) return scoreB.overallAvg - scoreA.overallAvg;
      return scoreB.overallMin - scoreA.overallMin;
    }

    const forbiddenDiff = Number(Boolean(a.isForbidden)) - Number(Boolean(b.isForbidden));
    if (forbiddenDiff !== 0) return forbiddenDiff;

    if (scoreB.primary !== scoreA.primary) return scoreB.primary - scoreA.primary;

    const tierDiff = b.tierRank - a.tierRank;
    if (tierDiff !== 0) return tierDiff;

    if (scoreB.overallAvg !== scoreA.overallAvg) return scoreB.overallAvg - scoreA.overallAvg;
    return scoreB.overallMin - scoreA.overallMin;
  });
}
