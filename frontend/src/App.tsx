import React, { useEffect } from 'react';
import { HashRouter, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import * as Tooltip from '@radix-ui/react-tooltip';
import { AnimatePresence, motion, MotionConfig } from 'motion/react';
import { EventsOn } from '../wailsjs/runtime/runtime';
import {
  BatchRefreshResult,
  DeepSeekBatchRefreshResult,
  MiniMaxBatchRefreshResult,
  QianwenBatchRefreshResult,
  TelecomBatchRefreshResult,
  UpdateState,
} from './types';
import { useAccountStore } from './store/useAccountStore';
import { useAppInfoStore } from './store/useAppInfoStore';
import { useDeepSeekStore } from './store/useDeepSeekStore';
import { useMiniMaxStore } from './store/useMiniMaxStore';
import { useMotionStore } from './store/useMotionStore';
import { useQianwenStore } from './store/useQianwenStore';
import { useResetTimeStore } from './store/useResetTimeStore';
import { useTelecomStore } from './store/useTelecomStore';
import {
  BackgroundLocationSnapshot,
  DEFAULT_SETTINGS_SECTION,
  getBackgroundLocation,
  isEmptyQuotaPath,
  isSettingsPath,
  resolveSafeQuotaFallback,
  SettingsRouteState,
} from './store/useSettingsModalStore';
import { useThemeStore } from './store/useThemeStore';
import { useUpdateStore } from './store/useUpdateStore';
import { hasOtherDialogOpen } from './utils/dialog';
import { Sidebar } from './components/Sidebar';
import { FeedbackBanner } from './components/FeedbackBanner';
import { ChangelogModal } from './components/ChangelogModal';
import { DeleteConfirmModal } from './components/DeleteConfirmModal';
import { QianwenDeleteConfirmModal } from './components/QianwenDeleteConfirmModal';
import { DeepSeekDeleteConfirmModal } from './components/DeepSeekDeleteConfirmModal';
import { MiniMaxDeleteConfirmModal } from './components/MiniMaxDeleteConfirmModal';
import { TelecomDeleteConfirmModal } from './components/TelecomDeleteConfirmModal';
import { UpdateModal } from './components/UpdateModal';
import { UpdateStatusBar } from './components/UpdateStatusBar';
import { SettingsModal } from './components/settings/SettingsModal';
import { OverviewPage } from './pages/OverviewPage';
import { QuotaPage } from './pages/QuotaPage';
import { QianwenQuotaPage } from './pages/QianwenQuotaPage';
import { DeepSeekQuotaPage } from './pages/DeepSeekQuotaPage';
import { MiniMaxQuotaPage } from './pages/MiniMaxQuotaPage';
import { TelecomTrafficPage } from './pages/TelecomTrafficPage';
import { EnvironmentPage } from './pages/EnvironmentPage';
import { isEmptyTrafficPath, resolveSafeTrafficFallback } from './utils/telecom';

interface AnimatedRoutesProps {
  backgroundLocation: BackgroundLocationSnapshot;
}

/** /quota index redirect that waits for all provider stores before choosing a target. */
const QuotaIndexRedirect: React.FC = () => {
  const agCount = useAccountStore((s) => s.accounts.length);
  const agHasLoaded = useAccountStore((s) => s.hasLoaded);
  const qwCount = useQianwenStore((s) => s.accounts.length);
  const qwHasLoaded = useQianwenStore((s) => s.hasLoaded);
  const dsCount = useDeepSeekStore((s) => s.accounts.length);
  const dsHasLoaded = useDeepSeekStore((s) => s.hasLoaded);
  const mmCount = useMiniMaxStore((s) => s.accounts.length);
  const mmHasLoaded = useMiniMaxStore((s) => s.hasLoaded);

  if (!agHasLoaded || !qwHasLoaded || !dsHasLoaded || !mmHasLoaded) {
    return (
      <div className="flex h-64 flex-col items-center justify-center gap-3 text-neutral-400">
        <div className="h-6 w-6 animate-spin rounded-full border-2 border-neutral-300 border-t-neutral-800 dark:border-neutral-700 dark:border-t-neutral-200" />
        <p className="text-xs">正在加载额度数据...</p>
      </div>
    );
  }

  return <Navigate to={resolveSafeQuotaFallback(agCount, qwCount, dsCount, mmCount)} replace />;
};

const TrafficIndexRedirect: React.FC = () => {
  const accounts = useTelecomStore((s) => s.accounts);
  const hasLoaded = useTelecomStore((s) => s.hasLoaded);

  if (!hasLoaded) {
    return (
      <div className="flex h-64 flex-col items-center justify-center gap-3 text-neutral-400">
        <div className="h-6 w-6 animate-spin rounded-full border-2 border-neutral-300 border-t-neutral-800 dark:border-neutral-700 dark:border-t-neutral-200" />
        <p className="text-xs">正在加载运营商流量数据...</p>
      </div>
    );
  }

  return <Navigate to={resolveSafeTrafficFallback(accounts)} replace />;
};

const AnimatedRoutes: React.FC<AnimatedRoutesProps> = ({ backgroundLocation }) => {
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);

  return (
    <AnimatePresence mode="wait" initial={false}>
      <motion.div
        key={backgroundLocation.pathname}
        initial={shouldAnimate ? { opacity: 0, y: 4 } : false}
        animate={{ opacity: 1, y: 0 }}
        exit={shouldAnimate ? { opacity: 0, y: -3 } : { opacity: 1 }}
        transition={
          shouldAnimate
            ? { duration: 0.14, ease: [0.22, 1, 0.36, 1] }
            : { duration: 0 }
        }
        className="flex min-h-0 min-w-0 flex-1 flex-col"
      >
        <Routes location={backgroundLocation}>
          <Route path="/" element={<Navigate to="/overview" replace />} />
          <Route path="/overview" element={<OverviewPage />} />
          <Route path="/quota" element={<QuotaIndexRedirect />} />
          <Route path="/quota/antigravity" element={<QuotaPage />} />
          <Route path="/quota/qianwen" element={<QianwenQuotaPage />} />
          <Route path="/quota/deepseek" element={<DeepSeekQuotaPage />} />
          <Route path="/quota/minimax" element={<MiniMaxQuotaPage />} />
          <Route path="/traffic" element={<TrafficIndexRedirect />} />
          <Route path="/traffic/:carrier" element={<TelecomTrafficPage />} />
          <Route path="/env" element={<EnvironmentPage />} />
          <Route path="*" element={<Navigate to="/overview" replace />} />
        </Routes>
      </motion.div>
    </AnimatePresence>
  );
};

const AppShell: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();
  const backgroundLocation = getBackgroundLocation(location);
  const settingsOpen = isSettingsPath(location.pathname);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.isComposing) return;
      const isCommaShortcut =
        (e.ctrlKey || e.metaKey) &&
        !e.altKey &&
        !e.shiftKey &&
        (e.key === ',' || e.code === 'Comma');
      if (!isCommaShortcut) return;

      if (settingsOpen) {
        if (
          useAppInfoStore.getState().changelogOpen ||
          useUpdateStore.getState().modalOpen ||
          hasOtherDialogOpen(true)
        ) {
          return;
        }
        e.preventDefault();
        const agState = useAccountStore.getState();
        const qwState = useQianwenStore.getState();
        const dsState = useDeepSeekStore.getState();
        const mmState = useMiniMaxStore.getState();
        const telState = useTelecomStore.getState();
        // Background quota page may have been emptied while settings was open
        if (
          isEmptyQuotaPath(
            backgroundLocation.pathname,
            agState.accounts.length,
            agState.hasLoaded,
            qwState.accounts.length,
            qwState.hasLoaded,
            dsState.accounts.length,
            dsState.hasLoaded,
            mmState.accounts.length,
            mmState.hasLoaded
          )
        ) {
          navigate(
            resolveSafeQuotaFallback(
              agState.accounts.length,
              qwState.accounts.length,
              dsState.accounts.length,
              mmState.accounts.length
            ),
            { replace: true }
          );
          return;
        }
        if (isEmptyTrafficPath(backgroundLocation.pathname, telState.accounts, telState.hasLoaded)) {
          navigate(resolveSafeTrafficFallback(telState.accounts), { replace: true });
          return;
        }
        const routeState = location.state as SettingsRouteState | null | undefined;
        if (routeState?.fromModalTrigger) {
          navigate(-1);
        } else {
          navigate(
            `${backgroundLocation.pathname}${backgroundLocation.search}${backgroundLocation.hash}`,
            { replace: true }
          );
        }
        return;
      }

      if (
        useAppInfoStore.getState().changelogOpen ||
        useUpdateStore.getState().modalOpen ||
        hasOtherDialogOpen(false)
      ) {
        return;
      }

      e.preventDefault();
      navigate(`/settings/${DEFAULT_SETTINGS_SECTION}`, {
        state: {
          backgroundLocation,
          fromModalTrigger: true,
        } satisfies SettingsRouteState,
      });
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [settingsOpen, location.state, backgroundLocation, navigate]);

  return (
    <div className="flex min-h-screen bg-neutral-50 text-neutral-900 antialiased dark:bg-neutral-950 dark:text-neutral-100">
      <Sidebar />

      {/* Clip route translations without creating a new scroll container for sticky headers. */}
      <div className="flex min-w-0 flex-1 flex-col overflow-y-clip">
        <UpdateStatusBar />
        <AnimatedRoutes backgroundLocation={backgroundLocation} />
      </div>

      <SettingsModal />
      <DeleteConfirmModal />
      <QianwenDeleteConfirmModal />
      <DeepSeekDeleteConfirmModal />
      <MiniMaxDeleteConfirmModal />
      <TelecomDeleteConfirmModal />
      <ChangelogModal />
      <UpdateModal />
      <FeedbackBanner />
    </div>
  );
};

export const App: React.FC = () => {
  const { loadAccounts, loadWidgetStatus, setWidgetOpen } = useAccountStore();
  const loadAppInfo = useAppInfoStore((s) => s.loadAppInfo);
  const initTheme = useThemeStore((s) => s.initTheme);
  const initMotion = useMotionStore((s) => s.initMotion);
  const initResetTimeFormat = useResetTimeStore((s) => s.initResetTimeFormat);
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);

  useEffect(() => {
    loadAccounts();
    void useQianwenStore.getState().loadAccounts();
    void useDeepSeekStore.getState().loadAccounts();
    void useMiniMaxStore.getState().loadAccounts();
    void useTelecomStore.getState().loadAll();
    loadWidgetStatus();
    void loadAppInfo();
    const cleanupTheme = initTheme();
    const cleanupMotion = initMotion();
    const cleanupResetTimeFormat = initResetTimeFormat();
    const offAccounts = EventsOn('accounts:updated', () => {
      void useAccountStore.getState().loadAccounts();
    });
    const offQuotaProgress = EventsOn('accounts:quota_progress', (result: BatchRefreshResult) => {
      useAccountStore.getState().applyQuotaProgress(result);
    });
    const offQianwenUpdated = EventsOn('qianwen:updated', () => {
      void useQianwenStore.getState().loadAccounts();
    });
    const offQianwenProgress = EventsOn(
      'qianwen:quota_progress',
      (result: QianwenBatchRefreshResult) => {
        useQianwenStore.getState().applyQuotaProgress(result);
      }
    );
    const offDeepSeekUpdated = EventsOn('deepseek:updated', () => {
      void useDeepSeekStore.getState().loadAccounts();
    });
    const offDeepSeekProgress = EventsOn(
      'deepseek:quota_progress',
      (result: DeepSeekBatchRefreshResult) => {
        useDeepSeekStore.getState().applyQuotaProgress(result);
      }
    );
    const offMiniMaxUpdated = EventsOn('minimax:updated', () => {
      void useMiniMaxStore.getState().loadAccounts();
    });
    const offMiniMaxProgress = EventsOn(
      'minimax:quota_progress',
      (result: MiniMaxBatchRefreshResult) => {
        useMiniMaxStore.getState().applyQuotaProgress(result);
      }
    );
    const offTelecomUpdated = EventsOn('telecom:updated', () => {
      void useTelecomStore.getState().loadAccounts();
    });
    const offTelecomProgress = EventsOn(
      'telecom:usage_progress',
      (result: TelecomBatchRefreshResult) => {
        useTelecomStore.getState().applyUsageProgress(result);
      }
    );
    const offWidget = EventsOn('widget:status', (open: boolean) => {
      setWidgetOpen(Boolean(open));
    });
    void useUpdateStore.getState().loadUpdateState();
    const offUpdate = EventsOn('update:state', (st: UpdateState) => {
      useUpdateStore.getState().applyUpdateState(st);
    });
    return () => {
      cleanupTheme();
      cleanupMotion();
      cleanupResetTimeFormat();
      offAccounts();
      offQuotaProgress();
      offQianwenUpdated();
      offQianwenProgress();
      offDeepSeekUpdated();
      offDeepSeekProgress();
      offMiniMaxUpdated();
      offMiniMaxProgress();
      offTelecomUpdated();
      offTelecomProgress();
      offWidget();
      offUpdate();
    };
  }, [
    loadAccounts,
    loadWidgetStatus,
    loadAppInfo,
    initTheme,
    initMotion,
    initResetTimeFormat,
    setWidgetOpen,
  ]);

  return (
    <MotionConfig reducedMotion={shouldAnimate ? 'never' : 'always'}>
      <Tooltip.Provider delayDuration={250} skipDelayDuration={150}>
        <HashRouter>
          <AppShell />
        </HashRouter>
      </Tooltip.Provider>
    </MotionConfig>
  );
};

export default App;
