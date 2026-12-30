import React from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { CheckCircle2, Hourglass, RotateCcw } from 'lucide-react';
import { useMotionStore } from '../store/useMotionStore';
import { useUpdateStore } from '../store/useUpdateStore';

export const UpdateStatusBar: React.FC = () => {
  const state = useUpdateStore((s) => s.state);
  const restartToApply = useUpdateStore((s) => s.restartToApply);
  const cancelDeferred = useUpdateStore((s) => s.cancelDeferred);
  const setModalOpen = useUpdateStore((s) => s.setModalOpen);
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);

  const waiting = state?.status === 'waiting_idle';
  const installed = state?.status === 'installed';
  const bannerKey = waiting ? 'waiting-idle' : 'installed-pending-restart';

  return (
    <AnimatePresence initial={false}>
      {(waiting || installed) && state && (
        <motion.div
          key={bannerKey}
          initial={shouldAnimate ? { height: 0, opacity: 0 } : false}
          animate={{ height: 'auto', opacity: 1 }}
          exit={shouldAnimate ? { height: 0, opacity: 0 } : { opacity: 0 }}
          transition={
            shouldAnimate
              ? { duration: 0.18, ease: [0.22, 1, 0.36, 1] }
              : { duration: 0 }
          }
          className="overflow-hidden"
        >
          {waiting ? (
            <div className="flex flex-wrap items-center gap-2 border-b status-info tone-text tone-surface border-amber-200/80 bg-amber-50 px-5 py-2.5 text-xs text-amber-800 dark:border-amber-800/70 dark:bg-amber-950/50 dark:text-amber-200">
              <Hourglass className="h-3.5 w-3.5 shrink-0" />
              <span className="min-w-0 flex-1">
                v{state.latestVersion} 已安装完成，将在当前任务与托管进程全部结束后自动重启应用
                {state.busyReasons && state.busyReasons.length > 0 && (
                  <span className="status-info tone-text text-amber-700/80 dark:text-amber-300/80">
                    （{state.busyReasons.join('；')}）
                  </span>
                )}
              </span>
              <button
                type="button"
                onClick={() => setModalOpen(true)}
                className="shrink-0 rounded-md px-2 py-1 text-[11px] font-medium status-info tone-text tone-surface text-amber-800 transition-colors hover:bg-amber-100 dark:text-amber-200 dark:hover:bg-amber-900/60"
              >
                查看详情
              </button>
              <button
                type="button"
                onClick={() => void cancelDeferred()}
                className="shrink-0 rounded-md border status-info tone-text tone-surface border-amber-300/80 px-2 py-1 text-[11px] font-medium text-amber-800 transition-colors hover:bg-amber-100 dark:border-amber-700 dark:text-amber-200 dark:hover:bg-amber-900/60"
              >
                取消预约
              </button>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2 border-b border-emerald-200/80 bg-emerald-50 px-5 py-2.5 text-xs text-emerald-800 dark:border-emerald-800/70 dark:bg-emerald-950/50 dark:text-emerald-200">
              <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
              <span className="min-w-0 flex-1">
                Graviton v{state.latestVersion} 已安装完成，重启应用后即可生效
              </span>
              <button
                type="button"
                onClick={() => setModalOpen(true)}
                className="shrink-0 rounded-md px-2 py-1 text-[11px] font-medium text-emerald-800 transition-colors hover:bg-emerald-100 dark:text-emerald-200 dark:hover:bg-emerald-900/60"
              >
                查看详情
              </button>
              <button
                type="button"
                onClick={() => void restartToApply()}
                className="inline-flex shrink-0 items-center gap-1 rounded-md status-success tone-fill bg-emerald-700 px-2.5 py-1 text-[11px] font-medium text-white transition-colors hover:bg-emerald-800 dark:bg-emerald-500 dark:text-neutral-950 dark:hover:bg-emerald-400"
              >
                <RotateCcw className="h-3 w-3" />
                立即重启
              </button>
            </div>
          )}
        </motion.div>
      )}
    </AnimatePresence>
  );
};
