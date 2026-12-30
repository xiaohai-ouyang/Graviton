import { appservice, buildinfo, client, deepseek, envmgr, main, minimax, qianwen, storage, telecom, updater } from '../../wailsjs/go/models';

export type ResolvedTheme = 'light' | 'dark';
export type Theme = 'system' | ResolvedTheme;
export type WindowColors = main.WindowColors;
export type Palette =
  | 'default' | 'dracula' | 'alucard'
  | 'github-light' | 'github-dark' | 'github-dark-dimmed'
  | 'light-pink' | 'dark-pink';

export type AppInfo = buildinfo.AppInfo;
export type ChangelogRelease = buildinfo.ChangelogRelease;
export type ChangelogChange = buildinfo.ChangelogChange;

export type AccountDisplay = appservice.AccountDisplay;
export type BatchRefreshResult = appservice.BatchRefreshResult;
export type OAuthStartResult = appservice.OAuthStartResult;
export type BatchImportResult = appservice.BatchImportResult;
export type ImportItemResult = appservice.ImportItemResult;

export interface OAuthCompletionEvent {
  account?: AccountDisplay;
  error?: string;
  cancelled?: boolean;
}
export type SwitchResult = client.SwitchResult;
export type QuotaGroup = storage.QuotaGroup;
export type QuotaBucket = storage.QuotaBucket;
export type QuotaRefreshSettings = storage.QuotaRefreshSettings;
export type ModelQuota = storage.ModelQuota;

export type ProjectRecord = storage.ProjectRecord;
export type ProjectCommand = storage.ProjectCommand;
export type LogEntry = envmgr.LogEntry;
export type PortOccupant = envmgr.PortOccupant;
export type PortConflictItem = envmgr.PortConflictItem;
export type PortConflictCheck = envmgr.PortConflictCheck;
export type ProjectPortEntry = envmgr.ProjectPortEntry;
export type PortOverviewSnapshot = envmgr.PortOverviewSnapshot;
export type AIConfig = envmgr.AIConfig;
export type ShellConfig = envmgr.ShellConfig;
export type ShellAvailability = envmgr.ShellAvailability;
export type ShellEnvironmentInfo = envmgr.ShellEnvironmentInfo;
export type UpdateState = updater.UpdateState;

export interface ListeningPort {
  port: number;
  address: string;
  scheme: string;
  url: string;
  pid: number;
  process: string;
}

export interface ProcessState {
  projectId: string;
  commandId: string;
  status: 'stopped' | 'running' | 'error';
  pid: number;
  exitCode: number;
  startedAt?: string;
  errorMsg?: string;
  ports?: ListeningPort[];
  overridePort?: number;
}

export interface ApiError {
  code: string;
  message: string;
}

export type QianwenAccountDisplay = qianwen.AccountDisplay;
export type QianwenAuthStartResponse = qianwen.AuthStartResponse;
export type QianwenBatchRefreshResult = qianwen.BatchRefreshResult;
export type QianwenQuotaSnapshot = storage.QianwenQuotaSnapshot;
export type QianwenPersonalPlan = storage.QianwenPersonalPlan;
export type QianwenTeamPlan = storage.QianwenTeamPlan;
export type QianwenUsageCycle = storage.QianwenUsageCycle;
export type QianwenTeamSeatGroup = storage.QianwenTeamSeatGroup;

export interface QianwenAuthEvent {
  sessionId: string;
  status:
    | 'pending'
    | 'slow_down'
    | 'completing'
    | 'complete'
    | 'expired'
    | 'denied'
    | 'cancelled'
    | 'error';
  interval?: number;
  account?: QianwenAccountDisplay;
  error?: string;
}

export type DeepSeekAccountDisplay = deepseek.AccountDisplay;
export type DeepSeekBatchRefreshResult = deepseek.BatchRefreshResult;
export type DeepSeekBalanceSnapshot = storage.DeepSeekBalanceSnapshot;
export type DeepSeekBalanceInfo = storage.DeepSeekBalanceInfo;

export type MiniMaxAccountDisplay = minimax.AccountDisplay;
export type MiniMaxBatchRefreshResult = minimax.BatchRefreshResult;
export type MiniMaxQuotaSnapshot = storage.MiniMaxQuotaSnapshot;
export type MiniMaxQuotaWindow = storage.MiniMaxQuotaWindow;

export type TelecomCarrierId = 'broadnet' | 'telecom' | 'unicom' | 'mobile';
export type TelecomLoginMethod = 'sms' | 'cookie' | 'password_token';
export type TelecomCarrierInfo = telecom.CarrierInfo;
export type TelecomAccountDisplay = telecom.AccountDisplay;
export type TelecomSMSRequestResult = telecom.SMSRequestResult;
export type TelecomSMSCaptcha = telecom.SMSCaptcha;
export type TelecomSMSPuzzle = telecom.SMSPuzzle;
export type TelecomSliderPoint = telecom.SliderPoint;
export type TelecomBatchRefreshResult = telecom.BatchRefreshResult;
export type TelecomUsageSnapshot = storage.TelecomUsageSnapshot;
export type TelecomBillSummary = storage.TelecomBillSummary;
export type TelecomResourceSummary = storage.TelecomResourceSummary;
export type TelecomAllowance = storage.TelecomAllowance;
