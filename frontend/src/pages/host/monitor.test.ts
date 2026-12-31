import { describe, expect, it } from 'vitest';
import { ApiError } from '../../api/client';
import type { MonitoringPoint } from '../../api/types';
import { en } from '../../i18n/messages';
import type { TFunction } from '../../i18n/types';
import {
  EMPTY,
  buildAxisTicks,
  buildSignalView,
  currentReading,
  failureCategory,
  failureLabel,
  formatBucket,
  formatBytes,
  formatDateTimeShort,
  formatInteger,
  formatLoad,
  formatPercent,
  formatRate,
  formatSampleTime,
  formatTemperature,
  formatUptime,
  memoryTotalBytes,
  monitorErrorCopy,
  percentValue,
  signalParts,
  signalYMax,
  smoothSignalPath,
} from './monitor';

const t = ((key: keyof typeof en, vars?: Record<string, string | number>) => {
  let message: string = en[key] ?? key;
  if (vars) {
    for (const [name, value] of Object.entries(vars)) {
      message = message.replaceAll(`{${name}}`, String(value));
    }
  }
  return message;
}) as TFunction;

function point(overrides: Partial<MonitoringPoint> = {}): MonitoringPoint {
  return {
    ts: '2026-03-01T12:00:00Z',
    sample_count: 1,
    cpu_pct: null,
    cpu_iowait_pct: null,
    cpu_cores: null,
    load1: null,
    load5: null,
    load15: null,
    uptime_seconds: null,
    process_count: null,
    memory_total_bytes: null,
    memory_used_bytes: null,
    memory_available_bytes: null,
    swap_total_bytes: null,
    swap_used_bytes: null,
    disk_total_bytes: null,
    disk_used_bytes: null,
    disk_read_bytes_per_second: null,
    disk_write_bytes_per_second: null,
    disk_read_iops: null,
    disk_write_iops: null,
    net_rx_bytes_per_second: null,
    net_tx_bytes_per_second: null,
    temp_cpu_celsius: null,
    temp_disk_celsius: null,
    ...overrides,
  };
}


describe('monitor formatting', () => {
  it('formats bytes and rates with binary units and never a fake zero', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(1024)).toBe('1 KiB');
    expect(formatBytes(8_000_000_000)).toBe('7.5 GiB');
    expect(formatBytes(null)).toBe(EMPTY);
    expect(formatBytes(undefined)).toBe(EMPTY);
    expect(formatRate(4096)).toBe('4 KiB/s');
    expect(formatRate(8192)).toBe('8 KiB/s');
    expect(formatRate(5 * 1024 * 1024)).toBe('5 MiB/s');
    expect(formatRate(null)).toBe(EMPTY);
    expect(formatRate(Number.NaN)).toBe(EMPTY);
  });

  it('formats percentages, temperature, load, integers and bucket widths', () => {
    expect(formatPercent(25)).toBe('25%');
    expect(formatPercent(18.4)).toBe('18.4%');
    expect(formatPercent(0.25)).toBe('0.25%');
    expect(formatPercent(null)).toBe(EMPTY);
    expect(percentValue(100)).toBe('100');
    expect(formatTemperature(38.5)).toBe('38.5 °C');
    expect(formatTemperature(null)).toBe(EMPTY);
    expect(formatLoad(0.5)).toBe('0.50');
    expect(formatLoad(null)).toBe(EMPTY);
    expect(formatInteger(120)).toBe('120');
    expect(formatInteger(null)).toBe(EMPTY);
    expect(formatBucket(60)).toBe('1m');
    expect(formatBucket(300)).toBe('5m');
    expect(formatBucket(1800)).toBe('30m');
    expect(formatBucket(15)).toBe('15s');
    expect(formatBucket(null)).toBe(EMPTY);
  });

  it('formats uptime in both languages, at most two units', () => {
    expect(formatUptime(3600, 'en')).toBe('1h');
    expect(formatUptime(3600 + 12 * 60, 'en')).toBe('1h 12m');
    expect(formatUptime(86400 * 21 + 3600 * 4 + 30, 'en')).toBe('21d 4h');
    expect(formatUptime(45, 'en')).toBe('45s');
    expect(formatUptime(3600 + 12 * 60, 'zh')).toBe('1小时 12分钟');
    expect(formatUptime(null, 'en')).toBe(EMPTY);
    expect(formatUptime(-1, 'en')).toBe(EMPTY);
  });

  it('formats local times relative to today', () => {
    const now = Date.parse('2026-03-01T18:00:00Z');
    const today = new Date(2026, 2, 1, 14, 31).toISOString();
    expect(formatSampleTime(today, 'en', now)).toBe('14:31');
    const earlier = new Date(2026, 1, 27, 9, 5).toISOString();
    expect(formatSampleTime(earlier, 'en', now)).toBe('Feb 27 09:05');
    const previousYear = new Date(2025, 11, 31, 23, 59).toISOString();
    expect(formatSampleTime(previousYear, 'en', now)).toBe('Dec 31, 2025 23:59');
    expect(formatSampleTime(null, 'en', now)).toBe(EMPTY);
    expect(formatDateTimeShort('2026-03-01T11:07:00Z', 'en')).toMatch(/Mar 1, 2026, \d\d:\d\d/);
    expect(formatDateTimeShort(null, 'en')).toBe(EMPTY);
  });

  it('formats the signal readout parts', () => {
    expect(signalParts('cpu', 18.4)).toEqual({ value: '18.4', unit: '%' });
    expect(signalParts('memory', 6 * 1024 ** 3)).toEqual({ value: '6', unit: 'GiB' });
    expect(signalParts('network', 1.9 * 1024 * 1024)).toEqual({ value: '1.9', unit: 'MiB/s' });
    expect(signalParts('cpu', null)).toEqual({ value: EMPTY, unit: '' });
  });
});

describe('signal path generation', () => {
  const base = { fromMs: Date.parse('2026-03-01T11:00:00Z'), toMs: Date.parse('2026-03-01T12:00:00Z'), yMax: 100 };
  const at = (minute: number) => new Date(Date.parse('2026-03-01T11:00:00Z') + minute * 60_000).toISOString();

  it('builds a Catmull-Rom path and area from an all-null series as empty (no fake line)', () => {
    const view = buildSignalView([point({ ts: at(0) }), point({ ts: at(1) })], 'cpu', base);
    expect(view.line).toBe('');
    expect(view.area).toBe('');
    expect(view.count).toBe(0);
    expect(view.peak).toBeNull();
    expect(view.latest).toBeNull();
  });

  it('draws a smooth path through real values and closes the area at the baseline', () => {
    const view = buildSignalView(
      [point({ ts: at(0), cpu_pct: 20 }), point({ ts: at(1), cpu_pct: 40 }), point({ ts: at(2), cpu_pct: 30 })],
      'cpu',
      base,
    );
    expect(view.count).toBe(3);
    expect(view.peak).toBe(40);
    expect(view.latest?.value).toBe(30);
    expect(view.line.startsWith('M')).toBe(true);
    expect(view.line).toContain(' C');
    expect(view.area).toContain('L');
    expect(view.area.endsWith('Z')).toBe(true);
    expect(view.segments).toBe(1);
    // x maps real timestamps across the requested window (0..100).
    expect(view.line).toMatch(/^M0 /);
    const smooth = smoothSignalPath([
      [0, 90],
      [50, 50],
      [100, 80],
    ]);
    expect(smooth).toBe('M0 90 C8.33 83.33 33.33 51.67 50 50 C66.67 48.33 91.67 75 100 80');
    expect(smoothSignalPath([])).toBe('');
  });

  it('breaks the path at a null and at a real time gap instead of drawing through it', () => {
    const withNull = buildSignalView(
      [point({ ts: at(0), cpu_pct: 10 }), point({ ts: at(1), cpu_pct: 20 }), point({ ts: at(2) }), point({ ts: at(3), cpu_pct: 30 })],
      'cpu',
      { ...base, bucketMs: 60_000 },
    );
    expect(withNull.segments).toBe(2);
    expect(withNull.line.split('M').length - 1).toBe(2);
    expect(withNull.area.split('M').length - 1).toBe(2);
    expect(withNull.count).toBe(3);
    expect(withNull.peak).toBe(30);

    // 20 minutes missing between two 1-minute buckets.
    const withGap = buildSignalView(
      [point({ ts: at(0), cpu_pct: 10 }), point({ ts: at(20), cpu_pct: 30 })],
      'cpu',
      { ...base, bucketMs: 60_000 },
    );
    expect(withGap.segments).toBe(2);
    expect(withGap.line.split('M').length - 1).toBe(2);

    // Empty buckets are omitted, not zero-filled: the x gap follows time.
    const omitted = buildSignalView(
      [point({ ts: at(0), cpu_pct: 10 }), point({ ts: at(2), cpu_pct: 30 })],
      'cpu',
      { ...base, bucketMs: 60_000 },
    );
    expect(omitted.segments).toBe(2);
  });

  it('keeps a single real bucket visible as a short dash with its area', () => {
    const view = buildSignalView([point({ ts: at(0), cpu_pct: 50 })], 'cpu', base);
    expect(view.count).toBe(1);
    expect(view.segments).toBe(1);
    expect(view.line).toMatch(/^M0 /);
    expect(view.area.endsWith('Z')).toBe(true);
  });

  it('scales memory to total RAM and network to its observed peak', () => {
    const points = [
      point({ ts: at(0), memory_used_bytes: 3_000_000_000, memory_total_bytes: 8_000_000_000 }),
      point({ ts: at(1), memory_used_bytes: 4_000_000_000, memory_total_bytes: 8_000_000_000 }),
    ];
    expect(signalYMax('cpu', points, null)).toBe(100);
    expect(signalYMax('memory', points, null)).toBe(8_000_000_000);
    expect(memoryTotalBytes(points, null)).toBe(8_000_000_000);
    // Without a total, memory falls back to the peak with headroom.
    expect(signalYMax('memory', [point({ memory_used_bytes: 100 })], null)).toBeCloseTo(115);

    const netPoints = [
      point({ ts: at(0), net_rx_bytes_per_second: 100 }),
      point({ ts: at(1), net_rx_bytes_per_second: 40, net_tx_bytes_per_second: 20 }),
    ];
    const view = buildSignalView(netPoints, 'network', {
      ...base,
      yMax: signalYMax('network', netPoints, null),
      bucketMs: 60_000,
      secondary: (item) => item.net_tx_bytes_per_second,
    });
    expect(view.peak).toBe(100);
    expect(view.latestSecondary?.value).toBe(20);
  });

  it('prefers the latest successful sample for the current reading, else the last bucket', () => {
    const view = buildSignalView(
      [point({ ts: at(0), cpu_pct: 10 }), point({ ts: at(1), cpu_pct: 20 })],
      'cpu',
      base,
    );
    expect(currentReading('cpu', point({ cpu_pct: 25 }), view)).toEqual({ value: 25, source: 'snapshot' });
    expect(currentReading('cpu', point({ cpu_pct: null }), view)).toEqual({ value: 20, source: 'bucket' });
    expect(currentReading('cpu', null, buildSignalView([], 'cpu', base))).toBeNull();
  });
});

describe('axis labels', () => {
  it('produces five evenly spaced local labels for the returned window', () => {
    const ticks = buildAxisTicks('2026-03-01T11:00:00Z', '2026-03-01T12:00:00Z', '1h', 'en');
    expect(ticks).toHaveLength(5);
    expect(ticks[0].position).toBe(0);
    expect(ticks[4].position).toBe(100);
    expect(ticks[0].label).toMatch(/^\d\d:\d\d$/);
    // 7d ticks show day + month instead of a clock.
    const week = buildAxisTicks('2026-03-01T00:00:00Z', '2026-03-08T00:00:00Z', '7d', 'en');
    expect(week[0].label).toMatch(/^(Feb|Mar) \d+$/);
    expect(buildAxisTicks(null, null, '1h', 'en')).toEqual([]);
    expect(buildAxisTicks('2026-03-01T12:00:00Z', '2026-03-01T11:00:00Z', '1h', 'en')).toEqual([]);
  });
});

describe('failure and error copy', () => {
  it('maps failure codes to readable labels, keeping unknown codes verbatim', () => {
    expect(failureLabel('host_key_unverified', t)).toBe('Host key not trusted');
    expect(failureLabel('timeout', t)).toBe('Timed out');
    expect(failureLabel('weird_new_code', t)).toBe('Collection failed (weird_new_code)');
    expect(failureLabel('', t)).toBe(EMPTY);
    expect(failureCategory('host_key_mismatch')).toBe('key');
    expect(failureCategory('credential_missing')).toBe('credential');
    expect(failureCategory('connection_failed')).toBe('connection');
    expect(failureCategory('unsupported_host')).toBe('unsupported');
    expect(failureCategory('parse_failed')).toBe('generic');
    expect(failureCategory('future_code')).toBe('generic');
  });

  it('gives monitor-specific copy for unavailable / not found / validation errors', () => {
    const unavailable = monitorErrorCopy(new ApiError('monitoring_unavailable', 'no', 503), t, 'en');
    expect(unavailable.title).toBe('Monitoring is not available');
    const missing = monitorErrorCopy(new ApiError('not_found', 'no', 404), t, 'en');
    expect(missing.title).toBe('Host not found');
    const invalid = monitorErrorCopy(new ApiError('validation_error', 'no', 400), t, 'en');
    expect(invalid.title).toBe('The history request was rejected');
    // Shared codes fall back to the common mapping.
    const network = monitorErrorCopy(new ApiError('network_error', 'no', 0), t, 'en');
    expect(network.title).toBe('Cannot reach the Dunlin server');
  });
});
