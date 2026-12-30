import { create } from 'zustand';
import { telecom } from '../../wailsjs/go/models';
import { api, parseError } from '../services/api';
import {
  TelecomAccountDisplay,
  TelecomBatchRefreshResult,
  TelecomCarrierInfo,
} from '../types';
import { formatPhoneDisplay } from '../utils/telecom';
import { useAccountStore } from './useAccountStore';

const MASK_PHONE_STORAGE_KEY = 'graviton.telecom.maskPhone';

function readInitialMaskPhone(): boolean {
  try {
    const raw = window.localStorage.getItem(MASK_PHONE_STORAGE_KEY);
    if (raw === 'false') return false;
  } catch {
    // Ignore storage access errors
  }
  return true;
}

interface RefreshProgress {
  completed: number;
  total: number;
}

interface TelecomState {
  carriers: TelecomCarrierInfo[];
  accounts: TelecomAccountDisplay[];
  hasLoaded: boolean;
  loading: boolean;
  refreshingAll: boolean;
  refreshingCarrier: string | null;
  refreshProgress: RefreshProgress | null;
  refreshingIds: Record<string, boolean>;
  deletingAccount: TelecomAccountDisplay | null;
  maskPhone: boolean;

  loadAll: () => Promise<void>;
  loadAccounts: () => Promise<void>;
  refreshAccount: (id: string) => Promise<void>;
  refreshAllAccounts: (carrierFilter?: string) => Promise<void>;
  updateAccountName: (id: string, name: string) => Promise<boolean>;
  applyUsageProgress: (result: TelecomBatchRefreshResult) => void;
  confirmDeleteAccount: (account: TelecomAccountDisplay) => void;
  cancelDeleteAccount: () => void;
  executeDeleteAccount: () => Promise<void>;
  toggleMaskPhone: () => void;
}

export const useTelecomStore = create<TelecomState>((set, get) => ({
  carriers: [],
  accounts: [],
  hasLoaded: false,
  loading: false,
  refreshingAll: false,
  refreshingCarrier: null,
  refreshProgress: null,
  refreshingIds: {},
  deletingAccount: null,
  maskPhone: readInitialMaskPhone(),

  loadAll: async () => {
    set({ loading: true });
    try {
      const [carriers, accounts] = await Promise.all([
        api.listTelecomCarriers(),
        api.listTelecomAccounts(),
      ]);
      set({ carriers, accounts, hasLoaded: true, loading: false });
    } catch (e) {
      const err = parseError(e);
      set({ hasLoaded: true, loading: false });
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `加载运营商流量数据失败: ${err.message}`,
      });
    }
  },

  loadAccounts: async () => {
    set({ loading: true });
    try {
      const accounts = await api.listTelecomAccounts();
      set({ accounts, hasLoaded: true, loading: false });
    } catch (e) {
      const err = parseError(e);
      set({ hasLoaded: true, loading: false });
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `加载运营商号码列表失败: ${err.message}`,
      });
    }
  },

  refreshAccount: async (id: string) => {
    set((state) => ({
      refreshingIds: { ...state.refreshingIds, [id]: true },
    }));
    try {
      const updated = await api.refreshTelecomAccount(id);
      const mask = get().maskPhone;
      set((state) => ({
        accounts: state.accounts.map((acc) =>
          acc.id === id ? telecom.AccountDisplay.createFrom(updated) : acc
        ),
        refreshingIds: { ...state.refreshingIds, [id]: false },
      }));
      useAccountStore.getState().setBanner({
        type: 'success',
        message: `号码 ${updated.name || formatPhoneDisplay(updated, mask)} 流量余量已更新`,
      });
    } catch (e) {
      const err = parseError(e);
      set((state) => ({
        refreshingIds: { ...state.refreshingIds, [id]: false },
      }));
      void get().loadAccounts();
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `刷新运营商余量失败: ${err.message}`,
      });
    }
  },

  refreshAllAccounts: async (carrierFilter = '') => {
    const targets = carrierFilter
      ? get().accounts.filter((a) => a.carrier === carrierFilter)
      : get().accounts;
    if (targets.length === 0) return;

    const total = targets.length;
    const initialRefreshingIds: Record<string, boolean> = {};
    for (const acc of targets) {
      initialRefreshingIds[acc.id] = true;
    }

    set({
      refreshingAll: true,
      refreshingCarrier: carrierFilter || null,
      refreshProgress: { completed: 0, total },
      refreshingIds: initialRefreshingIds,
    });
    useAccountStore.getState().setBanner({
      type: 'info',
      message: `正在刷新运营商流量余量 (0/${total})...`,
    });

    try {
      const results = await api.refreshAllTelecomAccounts(carrierFilter);
      const accounts = await api.listTelecomAccounts();
      const successCount = results.filter((r) => r.success).length;
      const failCount = results.length - successCount;

      let msg = `运营商流量刷新完成: ${successCount} 个成功`;
      if (failCount > 0) {
        msg += `，${failCount} 个遇到异常`;
      }

      set({
        accounts,
        refreshingAll: false,
        refreshingCarrier: null,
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
        refreshingCarrier: null,
        refreshProgress: null,
        refreshingIds: {},
      });
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `批量刷新运营商流量失败: ${err.message}`,
      });
    }
  },

  updateAccountName: async (id: string, name: string) => {
    try {
      const updated = await api.updateTelecomAccountName(id, name.trim());
      set((state) => ({
        accounts: state.accounts.map((acc) =>
          acc.id === id ? telecom.AccountDisplay.createFrom(updated) : acc
        ),
      }));
      useAccountStore.getState().setBanner({
        type: 'success',
        message: updated.name ? `备注名称已更新为「${updated.name}」` : '已清空备注名称',
      });
      return true;
    } catch (e) {
      const err = parseError(e);
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `更新备注名称失败: ${err.message}`,
      });
      return false;
    }
  },

  applyUsageProgress: (result: TelecomBatchRefreshResult) => {
    if (!result || !result.accountId) return;
    set((state) => {
      const nextAccounts = result.account
        ? state.accounts.map((acc) =>
            acc.id === result.accountId
              ? telecom.AccountDisplay.createFrom(result.account)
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

    const label = account.name || account.phoneMasked || account.id;
    set({ deletingAccount: null });
    try {
      await api.deleteTelecomAccount(account.id);
      const accounts = await api.listTelecomAccounts();
      set({ accounts });
      useAccountStore.getState().setBanner({
        type: 'success',
        message: `已移除号码及本地会话凭据: ${label}`,
      });
    } catch (e) {
      const err = parseError(e);
      useAccountStore.getState().setBanner({
        type: 'error',
        message: `移除号码失败: ${err.message}`,
      });
    }
  },

  toggleMaskPhone: () =>
    set((state) => {
      const next = !state.maskPhone;
      try {
        window.localStorage.setItem(MASK_PHONE_STORAGE_KEY, String(next));
      } catch {
        // Ignore storage access errors
      }
      return { maskPhone: next };
    }),
}));
