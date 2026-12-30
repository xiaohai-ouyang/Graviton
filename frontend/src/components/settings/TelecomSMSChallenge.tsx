import { useEffect, useRef, useState } from 'react';
import type { KeyboardEvent, PointerEvent } from 'react';
import { RefreshCw } from 'lucide-react';
import type { TelecomSMSPuzzle, TelecomSliderPoint } from '../../types';

interface Props {
  challenge: TelecomSMSPuzzle;
  disabled: boolean;
  onVerify: (points: TelecomSliderPoint[]) => void;
  onReload: () => void;
  onCancel: () => void;
}

export function TelecomSMSChallenge(props: Props) {
  return <Puzzle key={props.challenge.id} {...props} />;
}

function Puzzle({ challenge, disabled, onVerify, onReload, onCancel }: Props) {
  const panel = useRef<HTMLDivElement>(null);
  const background = useRef<HTMLImageElement>(null);
  const piece = useRef<HTMLImageElement>(null);
  const drag = useRef<{ pointerId: number; offsetX: number } | null>(null);
  const points = useRef<TelecomSliderPoint[]>([]);
  const [position, setPosition] = useState(0);
  const [width, setWidth] = useState<number | null>(null);
  const failed = width === 0;

  const reset = () => {
    drag.current = null;
    points.current = [];
    setPosition(0);
  };
  useEffect(() => { if (!disabled) reset(); }, [disabled]);
  useEffect(() => {
    if (width !== null) panel.current?.scrollIntoView({ block: 'nearest' });
  }, [width]);

  const checkImages = () => {
    const bg = background.current;
    const tile = piece.current;
    if (!bg?.naturalWidth || !tile?.naturalWidth) return;
    const ratio = (tile.naturalWidth / tile.naturalHeight) / (bg.naturalWidth / bg.naturalHeight);
    setWidth(ratio < 1 ? ratio : 0);
  };

  // Use CSS pixels, preserving the user's grab offset within the piece.
  const record = (left: number, clientY?: number, keyboardStep = 0) => {
    const bg = background.current!.getBoundingClientRect();
    const travel = bg.width - piece.current!.getBoundingClientRect().width;
    if (travel <= 0) return;
    const x = Math.min(travel, Math.max(0, left - bg.left));
    const y = clientY === undefined ? bg.height / 2 : clientY - bg.top;
    points.current.push({ position: x / travel, x, y, timeMs: Date.now() });
    setPosition(Math.min(1, Math.max(0, (x + keyboardStep) / travel)));
  };

  const verify = () => {
    const track = points.current;
    drag.current = null;
    points.current = [];
    if (track.length >= 2 && track[track.length - 1].position > 0) onVerify(track);
    else setPosition(0);
  };

  const begin = (e: PointerEvent<HTMLButtonElement>) => {
    if (!e.isTrusted || !e.isPrimary || e.button !== 0 || disabled || drag.current) return;
    const left = e.currentTarget.getBoundingClientRect().left;
    e.currentTarget.setPointerCapture(e.pointerId);
    drag.current = { pointerId: e.pointerId, offsetX: e.clientX - left };
    record(left, e.clientY);
  };

  const move = (e: PointerEvent<HTMLButtonElement>) => {
    if (!e.isTrusted || disabled || drag.current?.pointerId !== e.pointerId) return;
    record(e.clientX - drag.current.offsetX, e.clientY);
    if (e.type === 'pointerup') verify();
  };

  const keyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (!e.isTrusted || disabled || drag.current) return;
    const left = e.currentTarget.getBoundingClientRect().left;
    if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      e.preventDefault();
      // Record the current location on each keypress, including the starting point.
      record(left, undefined, (e.key === 'ArrowRight' ? 1 : -1) * (e.shiftKey ? 10 : 1));
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      if (!e.repeat && points.current.length) {
        record(left);
        verify();
      }
    }
  };

  const offset = {
    width: `${(width ?? 0) * 100}%`,
    left: `${position * (1 - (width ?? 0)) * 100}%`,
  };
  return (
    <div ref={panel} className="mx-auto mt-3 w-full max-w-[320px] select-none text-xs">
      <div className="mb-2 flex items-center gap-3 text-neutral-600 dark:text-neutral-400">
        <span className="flex-1 font-medium">电信安全验证</span>
        <button type="button" disabled={disabled} onClick={onReload}
          className="inline-flex items-center gap-1 theme-link text-blue-600 disabled:opacity-50 dark:text-blue-400">
          <RefreshCw className="size-3" />{failed ? '重新加载' : '换一张'}
        </button>
        <button type="button" disabled={disabled} onClick={onCancel} className="disabled:opacity-50">取消</button>
      </div>
      {failed ? (
        <p role="alert" className="py-3 text-center text-rose-600 dark:text-rose-400">拼图加载失败，请重新加载</p>
      ) : (
        <>
          <div className="relative overflow-hidden rounded-lg bg-neutral-100 dark:bg-neutral-800">
            <img ref={background} src={challenge.background} alt="电信验证拼图背景" draggable={false}
              onLoad={checkImages} onError={() => setWidth(0)} className="block w-full" />
            <button type="button" disabled={disabled || !width} aria-label="移动拼图，按回车验证"
              role="slider" aria-valuenow={Math.round(position * 100)}
              style={offset} onPointerDown={begin} onPointerMove={move} onPointerUp={move}
              onPointerCancel={reset} onLostPointerCapture={() => { if (drag.current) reset(); }}
              onKeyDown={keyDown}
              className="absolute top-0 h-full touch-none cursor-grab focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-blue-500 active:cursor-grabbing disabled:cursor-not-allowed">
              <img ref={piece} src={challenge.piece} alt="" draggable={false}
                onLoad={checkImages} onError={() => setWidth(0)}
                className="pointer-events-none block size-full drop-shadow-md" />
            </button>
          </div>
          <p aria-live="polite" className="mt-2 text-center text-[11px] text-neutral-600 dark:text-neutral-400">
            {disabled ? '请稍候…' : !width ? '正在加载…' : '拖动拼图对准缺口后松开，或按左右键移动、回车验证'}
          </p>
        </>
      )}
    </div>
  );
}
