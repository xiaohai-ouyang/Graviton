import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertCircle,
  ArrowRight,
  Check,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  MessageSquareCode,
  Pencil,
  Plus,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime';
import { TelecomSMSChallenge } from './TelecomSMSChallenge';
import { CarrierLogo } from '../CarrierLogo';
import { api, parseError } from '../../services/api';
import { useAccountStore } from '../../store/useAccountStore';
import { useMotionStore } from '../../store/useMotionStore';
import { useSettingsModalStore } from '../../store/useSettingsModalStore';
import { useTelecomStore } from '../../store/useTelecomStore';
import {
  TelecomAccountDisplay,
  TelecomCarrierId,
  TelecomCarrierInfo,
  TelecomLoginMethod,
  TelecomSliderPoint,
  TelecomSMSCaptcha,
  TelecomSMSPuzzle,
} from '../../types';
import {
  CARRIER_META,
  CARRIER_ORDER,
  formatPhoneDisplay,
} from '../../utils/telecom';

interface TelecomSettingsSectionProps {
  entryHighlightClass: (id: string) => string;
  onNavigateToTraffic: (path: string) => void;
}

export const TelecomSettingsSection: React.FC<TelecomSettingsSectionProps> = ({
  entryHighlightClass,
  onNavigateToTraffic,
}) => {
  const {
    carriers,
    accounts,
    hasLoaded,
    maskPhone,
    toggleMaskPhone,
    confirmDeleteAccount,
    loadAll,
  } = useTelecomStore();

  const pendingTelecomIntent = useSettingsModalStore((s) => s.pendingTelecomIntent);

  const [loginTarget, setLoginTarget] = useState<LoginTarget | null>(null);

  // Inline rename state
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [renameInput, setRenameInput] = useState('');
  const [savingRename, setSavingRename] = useState(false);
  const [renameError, setRenameError] = useState<string | null>(null);

  const pendingAccountIdRef = useRef<{ action: 'reauth' | 'rename'; accountId: string } | null>(
    null
  );

  // Ensure carriers/accounts are loaded when opening section
  useEffect(() => {
    if (!hasLoaded || carriers.length === 0) {
      void loadAll();
    }
  }, [hasLoaded, carriers.length, loadAll]);

  const openLogin = (carrier: TelecomCarrierId, account?: TelecomAccountDisplay) => {
    setRenamingId(null);
    setLoginTarget({ carrier, account });
  };

  const openInlineRename = (account: TelecomAccountDisplay) => {
    setLoginTarget(null);
    setRenamingId(account.id);
    setRenameInput(account.name || '');
    setRenameError(null);
  };

  // Consume deep-link intent from traffic pages
  useEffect(() => {
    if (!pendingTelecomIntent) return;
    const intent = useSettingsModalStore.getState().consumePendingTelecomIntent();
    if (!intent) return;

    if (intent.action === 'add') {
      openLogin(intent.carrier);
      return;
    }
    if ((intent.action === 'reauth' || intent.action === 'rename') && intent.accountId) {
      const target = accounts.find((a) => a.id === intent.accountId);
      if (target) {
        if (intent.action === 'reauth') {
          openLogin(target.carrier as TelecomCarrierId, target);
        } else {
          openInlineRename(target);
        }
      } else {
        pendingAccountIdRef.current = { action: intent.action, accountId: intent.accountId };
      }
    }
  }, [pendingTelecomIntent, accounts]);

  useEffect(() => {
    if (!pendingAccountIdRef.current || !hasLoaded) return;
    const pending = pendingAccountIdRef.current;
    const target = accounts.find((a) => a.id === pending.accountId);
    pendingAccountIdRef.current = null;
    if (!target) return;
    if (pending.action === 'reauth') {
      openLogin(target.carrier as TelecomCarrierId, target);
    } else {
      openInlineRename(target);
    }
  }, [accounts, hasLoaded]);

  const handleSaveRename = async (accountId: string) => {
    const trimmed = renameInput.trim();
    if (!trimmed) {
      setRenameError('请输入号码备注名称');
      return;
    }
    setSavingRename(true);
    setRenameError(null);
    try {
      const updated = await api.updateTelecomAccountName(accountId, trimmed);
      await useTelecomStore.getState().loadAccounts();
      useAccountStore.getState().setBanner({
        type: 'success',
        message: `已更新号码备注: ${updated.name}`,
      });
      setRenamingId(null);
    } catch (e) {
      setRenameError(parseError(e).message);
    } finally {
      setSavingRename(false);
    }
  };

  const accountsByCarrier = useMemo(() => {
    const map: Record<TelecomCarrierId, TelecomAccountDisplay[]> = {
      broadnet: [],
      telecom: [],
      unicom: [],
      mobile: [],
    };
    for (const acc of accounts) {
      if (acc.carrier in map) {
        map[acc.carrier as TelecomCarrierId].push(acc);
      }
    }
    return map;
  }, [accounts]);

  return (
    <div className="space-y-3">
      {/* Top Privacy & Sync Utility Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-neutral-200/80 bg-card/90 px-4 py-2.5 shadow-2xs dark:border-neutral-800 dark:bg-neutral-900/60">
        <div className="flex items-center gap-2 text-xs text-neutral-600 dark:text-neutral-300">
          <ShieldCheck className="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
          <span>运营商会话仅保存在 Windows 凭据管理器中，后台每 30 分钟自动低频同步一次。</span>
        </div>

        <button
          type="button"
          onClick={toggleMaskPhone}
          aria-pressed={maskPhone}
          title={maskPhone ? '当前已脱敏显示手机号，点击显示完整号码' : '当前显示完整手机号，点击开启脱敏'}
          className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-neutral-200 bg-card px-2.5 py-1.5 text-[11px] font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
        >
          {maskPhone ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
          <span>{maskPhone ? '号码已脱敏' : '显示明文号码'}</span>
        </button>
      </div>

      {/* Four Carrier Cards */}
      {CARRIER_ORDER.map((carrierId) => {
        const meta = CARRIER_META[carrierId];
        const info = carriers.find((item) => item.id === carrierId);
        const supported = info?.supported;
        const active = loginTarget?.carrier === carrierId;
        const carrierAccounts = accountsByCarrier[carrierId];
        const entryId = `carrier-${carrierId}`;

        return (
          <section
            key={carrierId}
            data-settings-entry-id={entryId}
            className={`rounded-2xl border border-neutral-200/80 bg-card/90 p-4 shadow-2xs transition-colors dark:border-neutral-800 dark:bg-neutral-900/60 ${entryHighlightClass(
              entryId
            )}`}
          >
            {/* Card Header */}
            <div
              className={`flex flex-wrap items-center justify-between gap-3 ${
                active || (supported && carrierAccounts.length > 0)
                  ? 'border-b border-neutral-100 pb-2.5 dark:border-neutral-800'
                  : ''
              }`}
            >
              <div className="flex items-center gap-2.5">
                <CarrierLogo carrier={carrierId} size="md" />
                <div className="flex items-center gap-2">
                  <h3 className="text-sm font-semibold text-neutral-900 dark:text-neutral-100">
                    {meta.name}
                  </h3>
                  {info && !supported && (
                    <span className="rounded-md bg-neutral-100 px-1.5 py-0.5 text-[10px] font-semibold text-neutral-500 dark:bg-neutral-800 dark:text-neutral-400">
                      即将支持
                    </span>
                  )}
                </div>
              </div>

              {supported && (
                <div className="flex items-center gap-2">
                  {carrierAccounts.length > 0 && (
                    <button
                      type="button"
                      onClick={() => onNavigateToTraffic(meta.route)}
                      className="inline-flex items-center gap-1 rounded-lg border border-neutral-200 bg-card px-2.5 py-1.5 text-xs font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
                    >
                      <span>查看流量</span>
                      <ArrowRight className="h-3.5 w-3.5" />
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => {
                      if (active && !loginTarget.account) {
                        setLoginTarget(null);
                      } else {
                        openLogin(carrierId);
                      }
                    }}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3 py-1.5 text-xs font-medium text-white shadow-xs transition-colors hover:bg-neutral-800 active:scale-[0.98] dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    <span>添加号码</span>
                  </button>
                </div>
              )}
            </div>

            {/* Connected Phone List */}
            {supported && carrierAccounts.length > 0 && (
              <div className="mt-2.5 divide-y divide-neutral-200/60 overflow-hidden rounded-xl border border-neutral-200/70 bg-neutral-50/40 dark:divide-neutral-800/80 dark:border-neutral-800 dark:bg-neutral-950/35">
                {carrierAccounts.map((acc) => {
                  const isRenaming = renamingId === acc.id;
                  const phoneText = formatPhoneDisplay(acc, maskPhone);
                  const authInvalid = Boolean(acc.usage?.authInvalid);
                  const showSecondaryPhone = Boolean(acc.name && acc.name !== phoneText);

                  return (
                    <div key={acc.id} className="px-3 py-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex min-w-0 flex-1 items-center gap-1.5">
                          <span
                            className="truncate text-xs font-medium text-neutral-900 dark:text-neutral-100"
                            title={acc.name || phoneText}
                          >
                            {acc.name || phoneText}
                          </span>
                          {showSecondaryPhone && (
                            <span className="shrink-0 font-mono text-[11px] text-neutral-400 dark:text-neutral-500">
                              {phoneText}
                            </span>
                          )}
                          {authInvalid && (
                            <span className="inline-flex shrink-0 items-center gap-0.5 rounded bg-rose-50 px-1.5 py-0.5 text-[10px] font-semibold text-rose-700 dark:bg-rose-950/60 dark:text-rose-300">
                              <KeyRound className="h-2.5 w-2.5" />
                              认证过期
                            </span>
                          )}
                        </div>

                        <div className="flex shrink-0 items-center gap-1.5">
                          {authInvalid ? (
                            <button
                              type="button"
                              onClick={() => openLogin(carrierId, acc)}
                              className="inline-flex shrink-0 items-center gap-1 rounded-md bg-rose-600 px-2 py-0.5 text-[11px] font-semibold text-white shadow-2xs transition-colors hover:bg-rose-700"
                            >
                              <MessageSquareCode className="h-3 w-3" />
                              <span>重新认证</span>
                            </button>
                          ) : (
                            <button
                              type="button"
                              onClick={() => openLogin(carrierId, acc)}
                              title="重新认证号码"
                              aria-label={`重新认证 ${acc.name || phoneText}`}
                              className="inline-flex h-6 w-6 items-center justify-center rounded-md border border-neutral-200 bg-card text-neutral-500 shadow-2xs transition-colors hover:bg-neutral-100 hover:text-neutral-900 dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-400 dark:hover:bg-neutral-700 dark:hover:text-neutral-200"
                            >
                              <MessageSquareCode className="h-3 w-3" />
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => openInlineRename(acc)}
                            title="修改备注名"
                            aria-label={`修改号码 ${acc.name || phoneText} 备注`}
                            className="inline-flex h-6 w-6 items-center justify-center rounded-md border border-neutral-200 bg-card text-neutral-500 shadow-2xs transition-colors hover:bg-neutral-100 hover:text-neutral-900 dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-400 dark:hover:bg-neutral-700 dark:hover:text-neutral-200"
                          >
                            <Pencil className="h-3 w-3" />
                          </button>
                          <button
                            type="button"
                            onClick={() => confirmDeleteAccount(acc)}
                            title="移除号码与本地会话"
                            aria-label={`移除号码 ${acc.name || phoneText}`}
                            className="inline-flex h-6 w-6 items-center justify-center rounded-md border border-neutral-200 bg-card text-neutral-500 shadow-2xs transition-colors hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 active:scale-[0.98] dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-400 dark:hover:border-rose-900/50 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
                          >
                            <Trash2 className="h-3 w-3" />
                          </button>
                        </div>
                      </div>

                      {isRenaming && (
                        <div className="mt-2 flex flex-wrap items-center gap-2 border-t border-neutral-200/70 pt-2 dark:border-neutral-800">
                          <input
                            type="text"
                            value={renameInput}
                            onChange={(e) => setRenameInput(e.target.value)}
                            placeholder="输入备注名称，例如：主力卡"
                            className="h-7 min-w-[180px] flex-1 rounded-lg border border-neutral-200 bg-card px-2.5 text-xs text-neutral-900 focus:border-neutral-400 focus:outline-hidden dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-100"
                          />
                          <button
                            type="button"
                            disabled={savingRename}
                            onClick={() => void handleSaveRename(acc.id)}
                            className="inline-flex h-7 items-center gap-1 rounded-lg bg-neutral-900 px-2.5 text-xs font-medium text-white hover:bg-neutral-800 disabled:opacity-50 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
                          >
                            {savingRename ? (
                              <Loader2 className="h-3 w-3 animate-spin" />
                            ) : (
                              <Check className="h-3 w-3" />
                            )}
                            <span>保存</span>
                          </button>
                          <button
                            type="button"
                            onClick={() => setRenamingId(null)}
                            className="h-7 rounded-lg border border-neutral-200 bg-card px-2.5 text-xs text-neutral-600 hover:bg-neutral-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-300"
                          >
                            取消
                          </button>
                          {renameError && (
                            <p className="w-full text-[11px] text-rose-600 dark:text-rose-400">
                              {renameError}
                            </p>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}

            <AnimatePresence initial={false}>
              {active && info?.supported && (
                <TelecomLoginForm
                  key={loginTarget.account?.id ?? carrierId}
                  target={loginTarget}
                  info={info}
                  onClose={() => setLoginTarget((prev) => prev === loginTarget ? null : prev)}
                />
              )}
            </AnimatePresence>
          </section>
        );
      })}
    </div>
  );
};

interface LoginTarget {
  carrier: TelecomCarrierId;
  account?: TelecomAccountDisplay;
}

type LoginAction = 'send' | 'login';

function TelecomLoginForm({ target, info, onClose }: {
  target: LoginTarget;
  info: TelecomCarrierInfo;
  onClose: () => void;
}) {
  const { carrier, account } = target;
  const shouldAnimate = useMotionStore((s) => s.shouldAnimate);
  const [method, setMethod] = useState<TelecomLoginMethod>(
    info.authType === 'cookie' || info.authType === 'password_token' ? info.authType : 'sms'
  );
  const [name, setName] = useState(account?.name ?? '');
  const [phone, setPhone] = useState(account?.phone ?? '');
  const [secret, setSecret] = useState('');
  const [working, setWorking] = useState<LoginAction | null>(null);
  const [puzzle, setPuzzle] = useState<{ action: LoginAction; data: TelecomSMSPuzzle } | null>(null);
  const [captcha, setCaptcha] = useState<{ data: TelecomSMSCaptcha; text: string } | null>(null);
  const [cooldown, setCooldown] = useState(0);
  const cooldownRead = useRef(0);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const formRef = useRef<HTMLFormElement>(null);
  const sms = method === 'sms';
  const alternative = info.authType === 'sms_password_token' ? 'password_token'
    : info.authType === 'sms_cookie' ? 'cookie' : null;
  const busy = working !== null || puzzle !== null || captcha !== null;
  const validPhone = /^1\d{10}$/.test(phone);
  const fieldLabel = sms ? '6 位短信验证码' : method === 'cookie' ? '网上营业厅 Cookie' : '服务密码或登录 Token';

  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = window.setTimeout(() => setCooldown((prev) => Math.max(0, prev - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [cooldown]);

  useEffect(() => {
    setCooldown(0);
    if (!sms || !validPhone) return;
    const read = ++cooldownRead.current;
    void api.getTelecomSMSCooldown(carrier, phone).then((seconds) => {
      if (read === cooldownRead.current) setCooldown(seconds);
    });
    return () => { cooldownRead.current++; };
  }, [carrier, phone, sms, validPhone]);

  const loadCaptcha = async (rejection = '') => {
    setWorking('send');
    setNotice('');
    setError(rejection);
    try {
      const data = await api.getChinaMobileSMSCaptcha(phone);
      setCaptcha({ data, text: '' });
    } catch (e) {
      setCaptcha(null);
      setError([rejection, parseError(e).message].filter(Boolean).join(' '));
      setCooldown(await api.getTelecomSMSCooldown(carrier, phone));
    } finally {
      setWorking(null);
    }
  };

  const loadPuzzle = async (action: LoginAction) => {
    try {
      const data = await api.getChinaTelecomSMSPuzzle(phone);
      setPuzzle({ action, data });
    } catch (e) {
      setPuzzle(null);
      setError(parseError(e).message);
    }
  };

  const reloadPuzzle = async () => {
    if (!puzzle || working) return;
    setWorking(puzzle.action);
    setError('');
    await loadPuzzle(puzzle.action);
    setWorking(null);
  };

  // The carrier may ask for a puzzle either before sending or before login.
  // Continue only the operation the user initiated, with the same phone and code.
  const run = async (action: LoginAction, points?: TelecomSliderPoint[]) => {
    if (working || !validPhone || Boolean(points) !== Boolean(puzzle)) return;
    if (action === 'send') {
      if (!sms || cooldown || (captcha && !captcha.text.trim())) return;
      // A pending lookup for this phone must not overwrite the new send result.
      cooldownRead.current++;
      if (carrier === 'mobile' && !captcha) return loadCaptcha();
    }
    if (action === 'login' && (!secret.trim() || (sms && secret.length !== 6))) return;
    setError('');
    setNotice('');
    setWorking(action);
    try {
      if (puzzle && points) {
        await api.verifyChinaTelecomSMSPuzzle(phone, puzzle.data.id, points);
        setPuzzle(null);
      }
      if (action === 'send') {
        const res = captcha
          ? await api.requestChinaMobileSMSCode(phone, captcha.data.id, captcha.text.trim())
          : await api.requestTelecomSMSCode(carrier, phone);
        if (captcha) {
          setCaptcha(null);
          setSecret('');
        }
        setCooldown(res.cooldownSeconds);
        setNotice(`已向 ${res.phoneMasked} 请求登录验证码`);
        return;
      }
      const login = sms ? api.loginTelecomWithSMS : api.loginTelecomWithCredential;
      const saved = await login(carrier, name.trim(), phone, secret.trim(), account?.id);
      setSecret('');
      await useTelecomStore.getState().loadAccounts();
      useAccountStore.getState().setBanner({
        type: 'success',
        message: `${account ? '已重新验证' : '已添加'}${info.name}号码 ${saved.name || saved.phoneMasked}`,
      });
      onClose();
    } catch (e) {
      const err = parseError(e);
      if (captcha && (err.code === 'SMS_CAPTCHA_REJECTED' || err.code === 'SMS_CAPTCHA_EXPIRED')) {
        await loadCaptcha(err.message);
      } else if (sms && carrier === 'telecom' && (err.code === 'SMS_PUZZLE_REQUIRED' || err.code === 'SMS_PUZZLE_REJECTED')) {
        if (err.code === 'SMS_PUZZLE_REJECTED') setError('拼图未对齐，请再试一次');
        await loadPuzzle(action);
      } else {
        setPuzzle(null);
        setCaptcha(null);
        setError(err.message);
        if (action === 'send') setCooldown(await api.getTelecomSMSCooldown(carrier, phone));
      }
    } finally {
      setWorking(null);
    }
  };

  const inputClass = 'h-9 w-full rounded-lg border border-neutral-200 bg-card px-3 text-xs text-neutral-900 placeholder:text-neutral-400 focus:border-neutral-400 focus:outline-hidden dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-100';
  const labelClass = 'mb-1 block text-[11px] font-medium text-neutral-600 dark:text-neutral-400';
  return (
    <motion.form
      ref={formRef}
      initial={shouldAnimate ? { opacity: 0, height: 0 } : false}
      animate={{ opacity: 1, height: 'auto' }}
      exit={shouldAnimate ? { opacity: 0, height: 0 } : { opacity: 0 }}
      transition={{ duration: shouldAnimate ? 0.16 : 0 }}
      onAnimationComplete={() => formRef.current?.scrollIntoView({ block: 'nearest' })}
      onSubmit={(e) => {
        e.preventDefault();
        if (captcha) void run('send');
        else if (!busy) void run('login');
      }}
      autoComplete="off"
      className="mt-4 overflow-hidden rounded-xl border border-neutral-200 bg-neutral-50/70 p-4 dark:border-neutral-800 dark:bg-neutral-950/50"
    >
      <div className="flex items-center justify-between gap-2">
        <h4 className="text-xs font-semibold text-neutral-900 dark:text-neutral-100">
          {account ? `重新验证号码（${account.name || account.phoneMasked}）` : `添加${info.name}号码`}
        </h4>
        <div className="flex items-center gap-3 text-[11px]">
          {alternative && (
            <button
              type="button"
              disabled={working !== null}
              className="text-blue-600 dark:text-blue-400"
              onClick={() => {
                setMethod(sms ? alternative : 'sms');
                setPuzzle(null);
                setCaptcha(null);
                setSecret('');
                setNotice('');
                setError('');
              }}
            >
              {!sms ? '改用短信验证码' : alternative === 'cookie' ? '改用 Cookie' : '改用服务密码或 Token'}
            </button>
          )}
          <button type="button" onClick={onClose} className="text-neutral-500 dark:text-neutral-400">
            收起
          </button>
        </div>
      </div>

      <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label>
          <span className={labelClass}>备注名称（可选）</span>
          <input type="text" value={name} disabled={busy} onChange={(e) => setName(e.target.value)}
            placeholder="例如：主力卡 / 流量副卡" className={inputClass} />
        </label>
        <label>
          <span className={labelClass}>11 位{info.shortName}手机号</span>
          <input
            type="tel"
            inputMode="numeric"
            maxLength={11}
            readOnly={Boolean(account)}
            disabled={busy}
            value={phone}
            onChange={(e) => {
              setPhone(e.target.value.replace(/\D/g, '').slice(0, 11));
              setSecret('');
              setError('');
              setNotice('');
            }}
            placeholder="请输入 11 位手机号"
            className={`${inputClass} font-mono read-only:opacity-70`}
          />
        </label>
      </div>
      <div className="mt-3 flex flex-wrap items-end gap-2">
        {captcha ? (
          <>
            <label className="min-w-[140px] flex-1">
              <span className={labelClass}>图形验证码</span>
              <input
                key={captcha.data.id}
                type="text"
                autoFocus
                autoComplete="off"
                spellCheck={false}
                maxLength={11}
                value={captcha.text}
                disabled={working !== null}
                onChange={(e) => setCaptcha({ ...captcha, text: e.target.value })}
                placeholder="请输入图片中的文字"
                className={inputClass}
              />
            </label>
            <button
              type="button"
              disabled={working !== null}
              onClick={() => void loadCaptcha()}
              className="inline-flex h-9 items-center gap-2 text-[11px] text-blue-600 disabled:opacity-50 dark:text-blue-400"
            >
              <img src={captcha.data.image} alt="移动图形验证码" className="h-9 max-w-[150px] rounded-md object-contain" />
              换一张
            </button>
            <button
              type="button"
              disabled={working !== null}
              onClick={() => {
                setCaptcha(null);
                setError('');
              }}
              className="h-9 px-1 text-xs text-neutral-600 disabled:opacity-50 dark:text-neutral-400"
            >
              取消
            </button>
          </>
        ) : (
          <label className="min-w-[160px] flex-1">
            <span className={labelClass}>{fieldLabel}</span>
            <input
              key={method}
              type={sms ? 'text' : 'password'}
              inputMode={sms ? 'numeric' : 'text'}
              maxLength={sms ? 6 : undefined}
              autoComplete={sms ? 'one-time-code' : 'off'}
              spellCheck={false}
              value={secret}
              disabled={busy}
              onChange={(e) => setSecret(sms ? e.target.value.replace(/\D/g, '').slice(0, 6) : e.target.value)}
              placeholder={sms ? '输入收到的 6 位数字验证码' : `请输入${fieldLabel}`}
              className={`${inputClass} font-mono tracking-widest placeholder:tracking-normal`}
            />
          </label>
        )}
        {sms && !captcha && (
          <button
            type="button"
            disabled={busy || cooldown > 0 || !validPhone}
            onClick={() => void run('send')}
            className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-lg border border-neutral-300 bg-card px-3 text-xs font-medium text-neutral-700 shadow-2xs transition-colors hover:bg-neutral-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200 dark:hover:bg-neutral-700"
          >
            {working === 'send' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <MessageSquareCode className="h-3.5 w-3.5" />}
            <span>{cooldown > 0 ? `${cooldown}s 后重发` : '获取验证码'}</span>
          </button>
        )}
        <button
          type="submit"
          disabled={captcha
            ? working !== null || !captcha.text.trim()
            : busy || !validPhone || (sms ? secret.length !== 6 : !secret.trim())}
          className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-lg bg-neutral-900 px-4 text-xs font-medium text-white shadow-xs transition-colors hover:bg-neutral-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
        >
          {(working === 'login' || (captcha && working === 'send')) && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          <span>{captcha ? '验证并发送' : account ? '验证并更新' : '登录并查询'}</span>
        </button>
      </div>

      {puzzle && (
        <TelecomSMSChallenge
          challenge={puzzle.data}
          disabled={working !== null}
          onVerify={(points) => void run(puzzle.action, points)}
          onReload={() => void reloadPuzzle()}
          onCancel={() => {
            setPuzzle(null);
            setError('');
          }}
        />
      )}
      {notice && <p className="mt-2.5 text-[11px] text-emerald-700 dark:text-emerald-400">{notice}</p>}
      {error && (
        <div role="alert" className="mt-2.5 flex items-start gap-1.5 rounded-lg border border-rose-200 bg-rose-50/80 px-3 py-2 text-[11px] text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-300">
          <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{error}</span>
        </div>
      )}
      <p className="mt-2.5 text-[11px] leading-relaxed text-neutral-500 dark:text-neutral-400">
        {sms ? '短信验证码 60 秒后可重发，仅用于本次登录。' : info.description}
        {method === 'cookie' && (
          <button
            type="button"
            className="ml-1 text-blue-600 hover:underline dark:text-blue-400"
            onClick={() => BrowserOpenURL(carrier === 'unicom'
              ? 'https://iservice.10010.com/e5/query.html'
              : 'https://shop.10086.cn/i/?f=packremainqry')}
          >
            打开网上营业厅
          </button>
        )}
      </p>
    </motion.form>
  );
}
