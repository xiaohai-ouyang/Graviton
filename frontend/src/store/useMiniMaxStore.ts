import { create } from 'zustand';
import { minimax } from '../../wailsjs/go/models';
import { api, parseError } from '../services/api';
import { MiniMaxAccountDisplay, MiniMaxBatchRefreshResult } from '../types';
import { useAccountStore } from './useAccountStore';

interface RefreshProgress {
  completed: number;
  total: number;
}

interface MiniMaxState {
  accounts: MiniMaxAccountDisplay[];
  hasLoaded: boolean;
  loading: boolean;
  refreshingAll: boolean;
  refreshProgress: RefreshProgress | null;
  refreshingIds: Record<string, boolean>;
  deletingAccount: MiniMaxAccountDisplay | null;

  loadAccounts: () => Promise<void>;
  refreshAccount: (id: string) => Promise<void>;
  refreshAllAccounts: () => Promise<void>;
  applyQuotaProgress: (result: MiniMaxBatchRefreshResult) => void;
  confirmDeleteAccount: (account: MiniMaxAccountDisplay) => void;
  cancelDeleteAccount: () => void;
  executeDeleteAccount: () => Promise<void>;
}

export const useMiniMaxStore = create<MiniMaxState>((set, get) => ({
  accounts: [],
  hasLoaded: false,
  loading: false,
  refreshingAll: false,
  refreshProgress: null,
  refreshingIds: {},
  deletingAccount: null,

  loadAccounts: async () => {
    set({ loading: true });
    try {
      const accounts = await api.listMiniMaxAccounts();
      set({ accounts, hasLoaded: true, loading: false });
    } catch (e) {
      const err = parseError(e);
      set({ hasLoaded: true, loading: false });
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `加载 MiniMax 账号列表失败: ${err.message}`,
      });
    }
  },

  refreshAccount: async (id: string) => {
    set((state) => ({
      refreshingIds: { ...state.refreshingIds, [id]: true },
    }));
    try {
      const updated = await api.refreshMiniMaxAccount(id);
      set((state) => ({
        accounts: state.accounts.map((acc) =>
          acc.id === id ? minimax.AccountDisplay.createFrom(updated) : acc
        ),
        refreshingIds: { ...state.refreshingIds, [id]: false },
      }));
      useAccountStore.getState().setBanner({
        type: 'success',
        message: `MiniMax 账号 ${updated.name || updated.keyPreview || id} 额度已更新`,
      });
    } catch (e) {
      const err = parseError(e);
      set((state) => ({
        refreshingIds: { ...state.refreshingIds, [id]: false },
      }));
      // Reload to reflect authInvalid / errorMessage persisted by backend
      void get().loadAccounts();
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `刷新 MiniMax 额度失败: ${err.message}`,
      });
    }
  },

  refreshAllAccounts: async () => {
    const currentAccounts = get().accounts;
    if (currentAccounts.length === 0) return;

    const total = currentAccounts.length;
    const initialRefreshingIds: Record<string, boolean> = {};
    for (const acc of currentAccounts) {
      initialRefreshingIds[acc.id] = true;
    }

    set({
      refreshingAll: true,
      refreshProgress: { completed: 0, total },
      refreshingIds: initialRefreshingIds,
    });
    useAccountStore.getState().setBanner({
      type: 'info',
      message: `正在刷新 MiniMax 账号额度 (0/${total})...`,
    });

    try {
      const results = await api.refreshAllMiniMaxAccounts();
      const accounts = await api.listMiniMaxAccounts();
      const successCount = results.filter((r) => r.success).length;
      const failCount = results.length - successCount;

      let msg = `MiniMax 额度刷新完成: ${successCount} 个成功`;
      if (failCount > 0) {
        msg += `，${failCount} 个遇到异常`;
      }

      set({
        accounts,
        refreshingAll: false,
        refreshProgress: null,
        refreshingIds: {},
      });
      useAccountStore.getState().setBanner({
        type: failCount > 0 ? 'info' : 'success',
        message: msg,
      });
    } catch (e) {
      const err = parseError(e);
      set({
        refreshingAll: false,
        refreshProgress: null,
        refreshingIds: {},
      });
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `批量刷新 MiniMax 额度失败: ${err.message}`,
      });
    }
  },

  applyQuotaProgress: (result: MiniMaxBatchRefreshResult) => {
    if (!result || !result.accountId) return;
    set((state) => {
      const nextAccounts = result.account
        ? state.accounts.map((acc) =>
            acc.id === result.accountId
              ? minimax.AccountDisplay.createFrom(result.account)
              : acc
          )
        : state.accounts;

      const nextRefreshingIds = {
        ...state.refreshingIds,
        [result.accountId]: false,
      };

      if (state.refreshingAll && state.refreshProgress) {
        const completed = Math.min(
          state.refreshProgress.total,
          state.refreshProgress.completed + 1
        );
        return {
          accounts: nextAccounts,
          refreshingIds: nextRefreshingIds,
          refreshProgress: { completed, total: state.refreshProgress.total },
        };
      }

      return {
        accounts: nextAccounts,
        refreshingIds: nextRefreshingIds,
      };
    });
  },

  confirmDeleteAccount: (account) => set({ deletingAccount: account }),
  cancelDeleteAccount: () => set({ deletingAccount: null }),

  executeDeleteAccount: async () => {
    const account = get().deletingAccount;
    if (!account) return;

    const label = account.name || account.keyPreview || account.id;
    set({ deletingAccount: null });
    try {
      await api.deleteMiniMaxAccount(account.id);
      const accounts = await api.listMiniMaxAccounts();
      set({ accounts });
      useAccountStore.getState().setBanner({
        type: 'success',
        message: `已移除 MiniMax 账号及本地凭据: ${label}`,
      });
    } catch (e) {
      const err = parseError(e);
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `移除 MiniMax 账号失败: ${err.message}`,
      });
    }
  },
}));
