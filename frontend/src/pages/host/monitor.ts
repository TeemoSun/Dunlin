import { ApiError } from '../../api/client';
import type { MonitoringPoint, MonitoringRange, MonitoringStatus } from '../../api/types';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import type { Lang, MessageKey } from '../../i18n/messages';
import type { TFunction } from '../../i18n/types';

/* ---------------------------------------------------------------------------
 * Monitor model helpers. Pure functions only: formatting, the Tideline signal
 * series (including gaps), axis labels and status / failure copy mapping.
 * Every value is derived from the API response; nothing here invents data.
 * ------------------------------------------------------------------------- */

export const MONITOR_RANGES: MonitoringRange[] = ['1h', '24h', '7d'];
export const RANGE_TITLE_KEYS: Record<MonitoringRange, MessageKey> = {
  '1h': 'monitor.range.1h',
  '24h': 'monitor.range.24h',
  '7d': 'monitor.range.7d',
};
/**
 * Bucket width and point ceiling per range. The buckets are whole minutes so
 * the chart header can state the real aggregation ("1m", "5m", "30m") and the
 * aligned bucket count stays under the API's max_points limit:
 * 1h/60s ≤ 61, 24h/300s ≤ 289, 7d/1800s ≤ 337. Source of truth: API.md 5D.2.
 */
export const RANGE_SPECS: Record<MonitoringRange, { bucketSeconds: number; maxPoints: number }> = {
  '1h': { bucketSeconds: 60, maxPoints: 120 },
  '24h': { bucketSeconds: 300, maxPoints: 320 },
  '7d': { bucketSeconds: 1800, maxPoints: 360 },
};
/** Refresh cadence while the page is visible. Collection defaults to 60s. */
export const POLL_INTERVAL_MS = 30_000;

export const EMPTY = '—';

function isNum(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

/* ---------- Number / unit formatting ---------- */

export interface ScaleParts {
  value: string;
  unit: string;
}

function trimDecimals(value: number, decimals: number): string {
  const fixed = value.toFixed(decimals);
  return fixed.includes('.') ? fixed.replace(/\.?0+$/, '') : fixed;
}

const BYTE_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];

/** Scales bytes into binary units; the suffix is returned separately. */
export function scaleBytes(bytes: number | null | undefined): ScaleParts | null {
  if (!isNum(bytes)) return null;
  const negative = bytes < 0;
  let value = Math.abs(bytes);
  let index = 0;
  while (value >= 1024 && index < BYTE_UNITS.length - 1) {
    value /= 1024;
    index += 1;
  }
  const decimals = index === 0 ? 0 : 1;
  return { value: `${negative ? '-' : ''}${trimDecimals(value, decimals)}`, unit: BYTE_UNITS[index] };
}

export function formatBytes(bytes: number | null | undefined): string {
  const parts = scaleBytes(bytes);
  return parts ? `${parts.value} ${parts.unit}` : EMPTY;
}

export function scaleRate(bytesPerSecond: number | null | undefined): ScaleParts | null {
  const parts = scaleBytes(bytesPerSecond);
  return parts ? { value: parts.value, unit: `${parts.unit}/s` } : null;
}

export function formatRate(bytesPerSecond: number | null | undefined): string {
  const parts = scaleRate(bytesPerSecond);
  return parts ? `${parts.value} ${parts.unit}` : EMPTY;
}

/** Percentage value without the suffix (up to one/two meaningful decimals). */
export function percentValue(value: number | null | undefined): string {
  if (!isNum(value)) return EMPTY;
  const abs = Math.abs(value);
  const decimals = abs > 0 && abs < 1 ? 2 : 1;
  return trimDecimals(value, decimals);
}

export function formatPercent(value: number | null | undefined): string {
  const text = percentValue(value);
  return text === EMPTY ? EMPTY : `${text}%`;
}

export function formatTemperature(celsius: number | null | undefined): string {
  if (!isNum(celsius)) return EMPTY;
  return `${trimDecimals(celsius, 1)} °C`;
}

export function formatLoad(value: number | null | undefined): string {
  return isNum(value) ? value.toFixed(2) : EMPTY;
}

export function formatIops(value: number | null | undefined): string {
  return isNum(value) ? trimDecimals(value, 1) : EMPTY;
}

export function formatInteger(value: number | null | undefined): string {
  return isNum(value) ? String(Math.round(value)) : EMPTY;
}

/** Human uptime, at most two adjacent units: "21d 4h", "3h 12m", "45s". */
export function formatUptime(seconds: number | null | undefined, lang: Lang): string {
  if (!isNum(seconds) || seconds < 0) return EMPTY;
  const total = Math.floor(seconds);
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  if (lang === 'zh') {
    if (days > 0) return `${days}天${hours > 0 ? ` ${hours}小时` : ''}`;
    if (hours > 0) return `${hours}小时${minutes > 0 ? ` ${minutes}分钟` : ''}`;
    if (minutes > 0) return `${minutes}分钟`;
    return `${secs}秒`;
  }
  if (days > 0) return `${days}d${hours > 0 ? ` ${hours}h` : ''}`;
  if (hours > 0) return `${hours}h${minutes > 0 ? ` ${minutes}m` : ''}`;
  if (minutes > 0) return `${minutes}m`;
  return `${secs}s`;
}

/** Bucket width as a compact duration: "15s", "5m", "1h", "1d". */
export function formatBucket(seconds: number | null | undefined): string {
  if (!isNum(seconds) || seconds <= 0) return EMPTY;
  const total = Math.round(seconds);
  if (total % 86400 === 0) return `${total / 86400}d`;
  if (total % 3600 === 0) return `${total / 3600}h`;
  if (total % 60 === 0) return `${total / 60}m`;
  return `${total}s`;
}

/* ---------- Local time formatting (deterministic, no Intl time zone) ---------- */

const MONTHS_EN = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function pad2(value: number): string {
  return value < 10 ? `0${value}` : String(value);
}

export function clockTime(date: Date): string {
  return `${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
}

function monthDay(date: Date, lang: Lang): string {
  if (lang === 'zh') return `${date.getMonth() + 1}月${date.getDate()}日`;
  return `${MONTHS_EN[date.getMonth()]} ${date.getDate()}`;
}

function monthDayYear(date: Date, lang: Lang): string {
  if (lang === 'zh') return `${date.getFullYear()}年${date.getMonth() + 1}月${date.getDate()}日`;
  return `${MONTHS_EN[date.getMonth()]} ${date.getDate()}, ${date.getFullYear()}`;
}

function parseDate(iso: string | null | undefined): Date | null {
  if (!iso) return null;
  const time = Date.parse(iso);
  if (!Number.isFinite(time)) return null;
  return new Date(time);
}

/** "14:31" for today, "Mar 1 14:31" this year, full date otherwise. */
export function formatSampleTimeMs(ms: number | null | undefined, lang: Lang, nowMs: number): string {
  if (typeof ms !== 'number' || !Number.isFinite(ms)) return EMPTY;
  const date = new Date(ms);
  const now = new Date(nowMs);
  const time = clockTime(date);
  if (
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate()
  ) {
    return time;
  }
  if (date.getFullYear() === now.getFullYear()) return `${monthDay(date, lang)} ${time}`;
  return `${monthDayYear(date, lang)} ${time}`;
}

export function formatSampleTime(iso: string | null | undefined, lang: Lang, nowMs: number): string {
  const date = parseDate(iso);
  return date ? formatSampleTimeMs(date.getTime(), lang, nowMs) : EMPTY;
}

/** Absolute date + time for failure / backoff timestamps ("Mar 1, 2026, 11:07"). */
export function formatDateTimeShort(iso: string | null | undefined, lang: Lang): string {
  const date = parseDate(iso);
  if (!date) return EMPTY;
  return `${monthDayYear(date, lang)}, ${clockTime(date)}`;
}

export function sameLocalDay(a: Date, b: Date): boolean {
  return (
    a.getFullYear() === b.getFullYear() &&
    a.getMonth() === b.getMonth() &&
    a.getDate() === b.getDate()
  );
}

/* ---------- Signal series ---------- */

export type SignalId = 'cpu' | 'memory' | 'network';

export interface SignalMeta {
  id: SignalId;
  nameKey: MessageKey;
  unitKey: MessageKey;
}

export const SIGNAL_META: SignalMeta[] = [
  { id: 'cpu', nameKey: 'monitor.signal.cpu', unitKey: 'monitor.signal.cpuUnit' },
  { id: 'memory', nameKey: 'monitor.signal.memory', unitKey: 'monitor.signal.memoryUnit' },
  { id: 'network', nameKey: 'monitor.signal.network', unitKey: 'monitor.signal.networkUnit' },
];

export function signalValue(point: MonitoringPoint, signal: SignalId): number | null {
  if (signal === 'cpu') return isNum(point.cpu_pct) ? point.cpu_pct : null;
  if (signal === 'memory') return isNum(point.memory_used_bytes) ? point.memory_used_bytes : null;
  return isNum(point.net_rx_bytes_per_second) ? point.net_rx_bytes_per_second : null;
}

export function networkTx(point: MonitoringPoint): number | null {
  return isNum(point.net_tx_bytes_per_second) ? point.net_tx_bytes_per_second : null;
}

/**
 * Y-axis ceiling for a signal. CPU is always 0–100; memory is scaled to total
 * RAM when it is known; network uses the observed peak with headroom. A null
 * return would mean "no scale", but we always return a positive number.
 */
export function signalYMax(
  signal: SignalId,
  points: MonitoringPoint[],
  sample: MonitoringPoint | null,
): number {
  if (signal === 'cpu') return 100;
  const values = points
    .map((point) => signalValue(point, signal))
    .filter((value): value is number => value !== null);
  const max = values.length > 0 ? Math.max(...values) : 0;
  if (signal === 'memory') {
    const totals = [sample?.memory_total_bytes, ...points.map((point) => point.memory_total_bytes)]
      .filter((value): value is number => isNum(value) && value > 0);
    const total = totals.length > 0 ? Math.max(...totals) : 0;
    if (total > 0) return Math.max(total, max);
    return max > 0 ? max * 1.15 : 1;
  }
  return max > 0 ? max * 1.15 : 1;
}

export interface SignalView {
  /** One path `d` for every non-gap run (multiple `M` subpaths). */
  line: string;
  /** Matching area fills, one per run. */
  area: string;
  /** Number of separate non-empty runs (1 for a continuous series). */
  segments: number;
  /** Highest non-null value in the range (peak). */
  peak: number | null;
  /** Latest non-null bucket value in the range (fallback reading). */
  latest: { tsMs: number; value: number } | null;
  /** Latest non-null secondary value (network tx), when provided. */
  latestSecondary: { tsMs: number; value: number } | null;
  /** Number of drawn values. */
  count: number;
}

export interface BuildSignalOptions {
  fromMs: number;
  toMs: number;
  yMax: number;
  /** Server bucket width in milliseconds; a gap beyond 1.5 buckets breaks the line. */
  bucketMs?: number;
  secondary?: (point: MonitoringPoint) => number | null;
}

function median(values: number[]): number | null {
  if (values.length === 0) return null;
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 1 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
}

function round2(value: number): string {
  return String(Math.round(value * 100) / 100);
}

/** Catmull-Rom spline through the points, as in the approved demo. */
export function smoothSignalPath(points: Array<[number, number]>): string {
  if (points.length === 0) return '';
  let path = `M${round2(points[0][0])} ${round2(points[0][1])}`;
  for (let index = 0; index < points.length - 1; index += 1) {
    const before = points[index - 1] ?? points[index];
    const current = points[index];
    const next = points[index + 1];
    const after = points[index + 2] ?? next;
    const c1x = current[0] + (next[0] - before[0]) / 6;
    const c1y = current[1] + (next[1] - before[1]) / 6;
    const c2x = next[0] - (after[0] - current[0]) / 6;
    const c2y = next[1] - (after[1] - current[1]) / 6;
    path += ` C${round2(c1x)} ${round2(c1y)} ${round2(c2x)} ${round2(c2y)} ${round2(next[0])} ${round2(next[1])}`;
  }
  return path;
}

function valueToY(value: number, yMax: number): number {
  const ratio = yMax > 0 ? clamp(value / yMax, 0, 1) : 0;
  return 100 - ratio * 92 - 4;
}

function segmentPaths(segment: Array<[number, number]>): { line: string; area: string } {
  if (segment.length === 1) {
    // A lone bucket is still a real reading: show a short, visible dash rather
    // than an invisible zero-length path.
    const [x, y] = segment[0];
    const left = clamp(x - 0.5, 0, 100);
    const right = clamp(x + 0.5, 0, 100);
    const line = `M${round2(left)} ${round2(y)}L${round2(right)} ${round2(y)}`;
    return { line, area: `${line}L${round2(right)} 100L${round2(left)} 100Z` };
  }
  const line = smoothSignalPath(segment);
  const firstX = segment[0][0];
  const lastX = segment[segment.length - 1][0];
  return { line, area: `${line}L${round2(lastX)} 100L${round2(firstX)} 100Z` };
}

/**
 * Builds the drawable signal for one metric.
 *
 * Gaps are preserved, never zero-filled:
 * - a `null` reading ends the current segment;
 * - a time gap between buckets (longer than 1.5 × the median spacing of the
 *   present buckets) also ends it, so a host that was off for hours does not
 *   get a straight line drawn across the outage.
 * Empty buckets are omitted by the API, so the x axis is real time, not index.
 */
export function buildSignalView(
  points: MonitoringPoint[],
  signal: SignalId,
  options: BuildSignalOptions,
): SignalView {
  const { fromMs, toMs, yMax, bucketMs = 0, secondary } = options;
  const span = toMs - fromMs;

  const timestamps: number[] = [];
  for (const point of points) {
    const tsMs = Date.parse(point.ts);
    if (Number.isFinite(tsMs)) timestamps.push(tsMs);
  }
  timestamps.sort((a, b) => a - b);
  const deltas: number[] = [];
  for (let index = 1; index < timestamps.length; index += 1) {
    deltas.push(timestamps[index] - timestamps[index - 1]);
  }
  const baseDelta = median(deltas);
  const gapMs =
    bucketMs > 0 ? bucketMs * 1.5 : baseDelta !== null && baseDelta > 0 ? baseDelta * 1.5 : 0;

  const segments: Array<Array<[number, number]>> = [];
  let current: Array<[number, number]> = [];
  let previousMs: number | null = null;
  let peak: number | null = null;
  let latest: { tsMs: number; value: number } | null = null;
  let latestSecondary: { tsMs: number; value: number } | null = null;
  let count = 0;

  const close = () => {
    if (current.length > 0) {
      segments.push(current);
      current = [];
    }
    previousMs = null;
  };

  for (const point of points) {
    const tsMs = Date.parse(point.ts);
    if (!Number.isFinite(tsMs)) continue;
    if (secondary) {
      const secondaryValue = secondary(point);
      if (secondaryValue !== null) latestSecondary = { tsMs, value: secondaryValue };
    }
    const value = signalValue(point, signal);
    if (value === null) {
      close();
      continue;
    }
    if (previousMs !== null) {
      if (tsMs < previousMs || (gapMs > 0 && tsMs - previousMs > gapMs)) {
        close();
      }
    }
    const x = span > 0 ? clamp(((tsMs - fromMs) / span) * 100, 0, 100) : 0;
    current.push([x, valueToY(value, yMax)]);
    previousMs = tsMs;
    peak = peak === null ? value : Math.max(peak, value);
    latest = { tsMs, value };
    count += 1;
  }
  close();

  const drawn = segments.map(segmentPaths);
  return {
    line: drawn.map((segment) => segment.line).join(' '),
    area: drawn.map((segment) => segment.area).join(' '),
    segments: drawn.length,
    peak,
    latest,
    latestSecondary,
    count,
  };
}

/** Largest memory total seen in the range or the latest snapshot. */
export function memoryTotalBytes(
  points: MonitoringPoint[],
  sample: MonitoringPoint | null,
): number | null {
  const totals = [sample?.memory_total_bytes, ...points.map((point) => point.memory_total_bytes)]
    .filter((value): value is number => isNum(value) && value > 0);
  return totals.length > 0 ? Math.max(...totals) : null;
}

export const EMPTY_SIGNAL_VIEW: SignalView = {
  line: '',
  area: '',
  segments: 0,
  peak: null,
  latest: null,
  latestSecondary: null,
  count: 0,
};

/* ---------- Axis ---------- */

export interface AxisTick {
  position: number;
  label: string;
}

/** Five evenly spaced labels from `from` to `to`, in the browser's local time. */
export function buildAxisTicks(
  fromIso: string | null | undefined,
  toIso: string | null | undefined,
  range: MonitoringRange,
  lang: Lang,
): AxisTick[] {
  const fromMs = fromIso ? Date.parse(fromIso) : NaN;
  const toMs = toIso ? Date.parse(toIso) : NaN;
  if (!Number.isFinite(fromMs) || !Number.isFinite(toMs) || toMs <= fromMs) return [];
  const ticks: AxisTick[] = [];
  for (let index = 0; index < 5; index += 1) {
    const position = index * 25;
    const date = new Date(fromMs + ((toMs - fromMs) * index) / 4);
    const label = range === '7d' ? monthDay(date, lang) : clockTime(date);
    ticks.push({ position, label });
  }
  return ticks;
}

/* ---------- Readings ---------- */

/** Readout parts (number + suffix) for a signal value. */
export function signalParts(signal: SignalId, value: number | null): { value: string; unit: string } {
  if (value === null) return { value: EMPTY, unit: '' };
  if (signal === 'cpu') {
    const text = percentValue(value);
    return text === EMPTY ? { value: EMPTY, unit: '' } : { value: text, unit: '%' };
  }
  if (signal === 'memory') {
    const parts = scaleBytes(value);
    return parts ?? { value: EMPTY, unit: '' };
  }
  const parts = scaleRate(value);
  return parts ?? { value: EMPTY, unit: '' };
}

/** One-string value with unit, used for accessible labels and notes. */
export function formatSignalValue(signal: SignalId, value: number | null): string {
  if (value === null) return EMPTY;
  if (signal === 'cpu') return formatPercent(value);
  if (signal === 'memory') return formatBytes(value);
  return formatRate(value);
}

export interface SignalSource {
  value: number;
  source: 'snapshot' | 'bucket';
}

/**
 * Current reading for a signal: the latest successful sample when it has the
 * metric, otherwise the latest non-null bucket in the selected range. Returns
 * null when the metric has no value at all (shown as "—").
 */
export function currentReading(
  signal: SignalId,
  sample: MonitoringPoint | null,
  view: SignalView,
): SignalSource | null {
  if (sample) {
    const value = signalValue(sample, signal);
    if (value !== null) return { value, source: 'snapshot' };
  }
  if (view.latest) return { value: view.latest.value, source: 'bucket' };
  return null;
}

/* ---------- Status and failure mapping ---------- */

export const STATUS_LABEL_KEYS: Record<MonitoringStatus, MessageKey> = {
  ok: 'monitor.status.ok',
  pending: 'monitor.status.pending',
  failing: 'monitor.status.failing',
  backoff: 'monitor.status.backoff',
  disabled: 'monitor.status.disabled',
};

export const STATUS_TONES: Record<MonitoringStatus, 'online' | 'offline' | 'unknown' | 'warn'> = {
  ok: 'online',
  pending: 'unknown',
  failing: 'offline',
  backoff: 'warn',
  disabled: 'unknown',
};

export type FailureCategory = 'key' | 'credential' | 'connection' | 'unsupported' | 'generic';

const FAILURE_CATEGORIES: Record<string, FailureCategory> = {
  host_key_unverified: 'key',
  host_key_mismatch: 'key',
  credential_missing: 'credential',
  credential_unreadable: 'credential',
  private_key_invalid: 'credential',
  private_key_passphrase_required: 'credential',
  auth_failed: 'credential',
  connection_failed: 'connection',
  timeout: 'connection',
  exec_failed: 'connection',
  unsupported_host: 'unsupported',
  parse_failed: 'generic',
  canceled: 'generic',
  internal_error: 'generic',
};

export const FAILURE_LABEL_KEYS: Record<string, MessageKey> = {
  host_key_unverified: 'monitor.failure.host_key_unverified',
  host_key_mismatch: 'monitor.failure.host_key_mismatch',
  credential_missing: 'monitor.failure.credential_missing',
  credential_unreadable: 'monitor.failure.credential_unreadable',
  private_key_invalid: 'monitor.failure.private_key_invalid',
  private_key_passphrase_required: 'monitor.failure.private_key_passphrase_required',
  auth_failed: 'monitor.failure.auth_failed',
  connection_failed: 'monitor.failure.connection_failed',
  timeout: 'monitor.failure.timeout',
  exec_failed: 'monitor.failure.exec_failed',
  parse_failed: 'monitor.failure.parse_failed',
  unsupported_host: 'monitor.failure.unsupported_host',
  canceled: 'monitor.failure.canceled',
  internal_error: 'monitor.failure.internal_error',
};

export const FAILURE_HINT_KEYS: Record<FailureCategory, MessageKey> = {
  key: 'monitor.failure.hint.key',
  credential: 'monitor.failure.hint.credential',
  connection: 'monitor.failure.hint.connection',
  unsupported: 'monitor.failure.hint.unsupported',
  generic: 'monitor.failure.hint.generic',
};

export function failureCategory(code: string): FailureCategory {
  return FAILURE_CATEGORIES[code] ?? 'generic';
}

/** Readable label for a `last_error_code`; unknown codes keep the raw code. */
export function failureLabel(code: string, t: TFunction): string {
  if (!code) return EMPTY;
  const key = FAILURE_LABEL_KEYS[code];
  return key ? t(key) : t('monitor.failure.unknown', { code });
}

/* ---------- Error copy for the monitor requests ---------- */

/**
 * Page-specific error copy: `monitoring_unavailable` and a missing host get
 * monitor wording; everything else reuses the shared API-code mapping.
 */
export function monitorErrorCopy(error: unknown, t: TFunction, lang: Lang): ErrorCopy {
  if (error instanceof ApiError) {
    if (error.code === 'monitoring_unavailable') {
      return {
        title: t('monitor.error.unavailable.title'),
        text: t('monitor.error.unavailable.text'),
        icon: 'warn',
      };
    }
    if (error.code === 'not_found') {
      return {
        title: t('monitor.error.notFound.title'),
        text: t('monitor.error.notFound.text'),
        icon: 'info',
      };
    }
    if (error.code === 'validation_error') {
      return {
        title: t('monitor.error.validation.title'),
        text: t('monitor.error.validation.text'),
        icon: 'warn',
      };
    }
  }
  return errorCopy(error, t, lang);
}
