import { useMemo } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import type { ProviderId } from '../ProviderLogo';
import { useAccountStore } from '../../store/useAccountStore';
import { useDeepSeekStore } from '../../store/useDeepSeekStore';
import { useMiniMaxStore } from '../../store/useMiniMaxStore';
import { useOverviewPrefsStore } from '../../store/useOverviewPrefsStore';
import { useQianwenStore } from '../../store/useQianwenStore';
import { openSettingsModal } from '../../store/useSettingsModalStore';
import { maskAccountIdentity } from '../../utils/quota';
import {
  adaptAntigravityAccount,
  adaptDeepSeekAccount,
  adaptMiniMaxAccount,
  adaptQianwenAccount,
  deriveSortOptions,
} from './adapters';
import type { ProviderPageContext, QuotaPoolFilterOption, QuotaSortOption } from './types';

export const SUPPORTED_QUOTA_PROVIDERS: readonly ProviderId[] = [
  'antigravity',
  'qianwen',
  'deepseek',
  'minimax',
] as const;

export function isQuotaProviderId(value?: string): value is ProviderId {
  return Boolean(value && (SUPPORTED_QUOTA_PROVIDERS as readonly string[]).includes(value));
}

const ANTIGRAVITY_POOL_FILTERS: QuotaPoolFilterOption[] = [
  { id: 'all', label: '全部额度' },
  { id: 'gemini', label: 'Gemini 额度' },
  { id: 'claude', label: 'Claude 额度' },
];

const DUAL_WINDOW_SORT_OPTIONS: QuotaSortOption[] = [
  { id: 'default', label: '默认顺序' },
  { id: '5h', label: '5 小时额度' },
  { id: 'weekly', label: '本周额度' },
];

const BALANCE_SORT_OPTIONS: QuotaSortOption[] = [
  { id: 'default', label: '默认顺序' },
  { id: 'balance', label: '可用余额' },
];

/**
 * Central frontend provider registry hook.
 * Adding a future AI provider only requires registering its store + adapter here
 * and adding its ID to SUPPORTED_QUOTA_PROVIDERS.
 */
export function useQuotaProviderContext(provider: ProviderId): ProviderPageContext {
  const location = useLocation();
  const navigate = useNavigate();

  const agStore = useAccountStore();
  const qwStore = useQianwenStore();
  const dsStore = useDeepSeekStore();
  const mmStore = useMiniMaxStore();
  const maskAccount = useOverviewPrefsStore((s) => s.maskAccount);
  const quotaDisplayMode = useOverviewPrefsStore((s) => s.quotaDisplayMode);

  const allCounts: Record<ProviderId, number> = useMemo(
    () => ({
      antigravity: agStore.accounts.length,
      qianwen: qwStore.accounts.length,
      deepseek: dsStore.accounts.length,
      minimax: mmStore.accounts.length,
    }),
    [
      agStore.accounts.length,
      qwStore.accounts.length,
      dsStore.accounts.length,
      mmStore.accounts.length,
    ]
  );

  return useMemo<ProviderPageContext>(() => {
    const display = { maskAccount, quotaDisplayMode };

    switch (provider) {
      case 'antigravity': {
        const accounts = agStore.accounts.map((acc) =>
          adaptAntigravityAccount(
            acc,
            {
              isRefreshing: Boolean(agStore.refreshingIds[acc.id]),
              isSwitching: Boolean(agStore.switchingIds[acc.id]),
              onRefresh: () => void agStore.refreshAccountQuota(acc.id),
              onSwitch: (mode) => void agStore.switchAccount(acc.id, mode),
              onDelete: () => agStore.confirmDeleteAccount(acc),
            },
            display
          )
        );
        const current = agStore.accounts.find((a) => a.isCurrent) ?? null;
        return {
          id: 'antigravity',
          title: 'Antigravity · 额度',
          loadingText: '正在加载账号数据与凭据...',
          emptyTitle: '暂未收录任何 Antigravity 账号',
          emptyDescription:
            '前往「设置 → 供应商与账号」，通过 OAuth 登录、导入 Token 或收录本机当前登录的 Antigravity 账号，查看各模型组配额并在多账号间快速切换。',
          emptyActionLabel: '前往设置添加 Antigravity 账号',
          emptyActionIcon: 'user',
          onEmptyAction: () =>
            openSettingsModal(navigate, location, 'providers', {
              provider: 'antigravity',
              action: 'add',
            }),
          hasLoaded: agStore.hasLoaded,
          loading: agStore.loading,
          refreshingAll: agStore.refreshingAll,
          refreshAllDisabled:
            agStore.capturing || agStore.refreshingAll || agStore.accounts.length === 0,
          refreshProgress: agStore.refreshProgress,
          onRefreshAll: () => void agStore.refreshAllQuotas(),
          accounts,
          activeStatus: {
            activeEmail: current?.email
              ? maskAccount
                ? maskAccountIdentity(current.email)
                : current.email
              : null,
            unknownLabel: '当前客户端账号未知',
          },
          poolFilterOptions: ANTIGRAVITY_POOL_FILTERS,
          sortOptions: DUAL_WINDOW_SORT_OPTIONS,
          defaultPoolFilter: 'all',
          supportsQuotaDisplayMode: true,
          allCounts,
        };
      }

      case 'qianwen': {
        const accounts = qwStore.accounts.map((acc) =>
          adaptQianwenAccount(
            acc,
            {
              isRefreshing: Boolean(qwStore.refreshingIds[acc.id]),
              onRefresh: () => void qwStore.refreshAccount(acc.id),
              onReauth: () =>
                openSettingsModal(navigate, location, 'providers', {
                  provider: 'qianwen',
                  action: 'reauth',
                  qianwenAccountId: acc.id,
                }),
              onDelete: () => qwStore.confirmDeleteAccount(acc),
            },
            display
          )
        );
        return {
          id: 'qianwen',
          title: '千问 · Token Plan',
          loadingText: '正在加载千问账号数据...',
          emptyTitle: '暂未连接任何千问账号',
          emptyDescription:
            '前往「设置 → 供应商与账号」，使用官方 OAuth Device Flow 在浏览器一键授权登录，即可查看 Token Plan 套餐档位、到期时间与实时用量。',
          emptyActionLabel: '前往设置连接千问账号',
          emptyActionIcon: 'link',
          onEmptyAction: () =>
            openSettingsModal(navigate, location, 'providers', {
              provider: 'qianwen',
              action: 'add',
            }),
          hasLoaded: qwStore.hasLoaded,
          loading: qwStore.loading,
          refreshingAll: qwStore.refreshingAll,
          refreshAllDisabled: qwStore.refreshingAll || qwStore.accounts.length === 0,
          refreshProgress: qwStore.refreshProgress,
          onRefreshAll: () => void qwStore.refreshAllAccounts(),
          accounts,
          sortOptions: deriveSortOptions(accounts),
          defaultPoolFilter: 'all',
          supportsQuotaDisplayMode: true,
          allCounts,
        };
      }

      case 'deepseek': {
        const accounts = dsStore.accounts.map((acc) =>
          adaptDeepSeekAccount(
            acc,
            {
              isRefreshing: Boolean(dsStore.refreshingIds[acc.id]),
              onRefresh: () => void dsStore.refreshAccount(acc.id),
              onEdit: () =>
                openSettingsModal(navigate, location, 'providers', {
                  provider: 'deepseek',
                  action: 'edit',
                  deepseekAccountId: acc.id,
                }),
              onDelete: () => dsStore.confirmDeleteAccount(acc),
            },
            display
          )
        );
        return {
          id: 'deepseek',
          title: 'DeepSeek · 余额',
          loadingText: '正在加载 DeepSeek 账号数据...',
          emptyTitle: '暂未连接任何 DeepSeek 账号',
          emptyDescription:
            '前往「设置 → 供应商与账号」添加 DeepSeek API Key，凭据将仅保存在 Windows 凭据管理器中，即可实时查询各币种余额、充值与赠金明细。',
          emptyActionLabel: '前往设置添加 API Key',
          emptyActionIcon: 'key',
          onEmptyAction: () =>
            openSettingsModal(navigate, location, 'providers', {
              provider: 'deepseek',
              action: 'add',
            }),
          hasLoaded: dsStore.hasLoaded,
          loading: dsStore.loading,
          refreshingAll: dsStore.refreshingAll,
          refreshAllDisabled: dsStore.refreshingAll || dsStore.accounts.length === 0,
          refreshProgress: dsStore.refreshProgress,
          onRefreshAll: () => void dsStore.refreshAllAccounts(),
          accounts,
          sortOptions: BALANCE_SORT_OPTIONS,
          defaultPoolFilter: 'all',
          supportsQuotaDisplayMode: false,
          allCounts,
        };
      }

      case 'minimax': {
        const accounts = mmStore.accounts.map((acc) =>
          adaptMiniMaxAccount(
            acc,
            {
              isRefreshing: Boolean(mmStore.refreshingIds[acc.id]),
              onRefresh: () => void mmStore.refreshAccount(acc.id),
              onEdit: () =>
                openSettingsModal(navigate, location, 'providers', {
                  provider: 'minimax',
                  action: 'edit',
                  minimaxAccountId: acc.id,
                }),
              onDelete: () => mmStore.confirmDeleteAccount(acc),
            },
            display
          )
        );
        return {
          id: 'minimax',
          title: 'MiniMax · M Plan 额度',
          loadingText: '正在加载 MiniMax 账号数据...',
          emptyTitle: '暂未连接任何 MiniMax 账号',
          emptyDescription:
            '前往「设置 → 供应商与账号」添加 MiniMax M Plan API Key，凭据将仅保存在 Windows 凭据管理器中，即可实时查询 5 小时窗口与本周额度。',
          emptyActionLabel: '前往设置添加 M Plan 密钥',
          emptyActionIcon: 'key',
          onEmptyAction: () =>
            openSettingsModal(navigate, location, 'providers', {
              provider: 'minimax',
              action: 'add',
            }),
          hasLoaded: mmStore.hasLoaded,
          loading: mmStore.loading,
          refreshingAll: mmStore.refreshingAll,
          refreshAllDisabled: mmStore.refreshingAll || mmStore.accounts.length === 0,
          refreshProgress: mmStore.refreshProgress,
          onRefreshAll: () => void mmStore.refreshAllAccounts(),
          accounts,
          sortOptions: DUAL_WINDOW_SORT_OPTIONS,
          defaultPoolFilter: 'all',
          supportsQuotaDisplayMode: true,
          allCounts,
        };
      }
    }
  }, [
    provider,
    agStore,
    qwStore,
    dsStore,
    mmStore,
    maskAccount,
    quotaDisplayMode,
    allCounts,
    navigate,
    location,
  ]);
}
