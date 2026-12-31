import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type {
  MonitoringHistoryResponse,
  MonitoringLatestResponse,
  MonitoringPoint,
  MonitoringProcess,
} from '../api/types';
import { jsonResponse, makeGroup, makeHost, mockApi, requests } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

const NOW = Date.now();
const iso = (offsetMs: number) => new Date(NOW + offsetMs).toISOString();

function point(overrides: Partial<MonitoringPoint> = {}): MonitoringPoint {
  return {
    ts: iso(-60_000),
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

function sample(overrides: Partial<MonitoringPoint> = {}): MonitoringPoint {
  return point({
    ts: iso(-30_000),
    cpu_pct: 25,
    cpu_iowait_pct: 2,
    cpu_cores: 4,
    load1: 0.5,
    load5: 0.4,
    load15: 0.3,
    uptime_seconds: 3600,
    process_count: 120,
    memory_total_bytes: 8_000_000_000,
    memory_used_bytes: 3_000_000_000,
    memory_available_bytes: 5_000_000_000,
    swap_total_bytes: 1_000_000_000,
    swap_used_bytes: 100_000_000,
    disk_total_bytes: 200_000_000_000,
    disk_used_bytes: 50_000_000_000,
    disk_read_bytes_per_second: 1024,
    disk_write_bytes_per_second: 2048,
    disk_read_iops: 10,
    disk_write_iops: 20,
    net_rx_bytes_per_second: 4096,
    net_tx_bytes_per_second: 8192,
    temp_cpu_celsius: null,
    temp_disk_celsius: 38.5,
    ...overrides,
  });
}

function processItem(overrides: Partial<MonitoringProcess> = {}): MonitoringProcess {
  return { pid: 101, name: 'nginx', cpu_pct: 35.5, memory_pct: 12.25, rss_bytes: 100_000_000, ...overrides };
}

function latest(overrides: Partial<MonitoringLatestResponse> = {}): MonitoringLatestResponse {
  return {
    host_id: 1,
    host_name: 'atlas',
    enabled: true,
    status: 'ok',
    last_error_code: '',
    last_error: '',
    last_success_at: iso(-30_000),
    last_failure_at: null,
    consecutive_failures: 0,
    backoff: false,
    backoff_until: null,
    never_sampled: false,
    sample: sample(),
    processes: [processItem(), processItem({ pid: 7, name: 'bash', cpu_pct: 1, memory_pct: 0.25, rss_bytes: 4096 })],
    ...overrides,
  };
}

function history(
  range: '1h' | '24h' | '7d',
  points: MonitoringPoint[],
  overrides: Partial<MonitoringHistoryResponse> = {},
): MonitoringHistoryResponse {
  const spans = { '1h': 3_600_000, '24h': 86_400_000, '7d': 604_800_000 };
  const buckets = { '1h': 60, '24h': 300, '7d': 1800 };
  return {
    host_id: 1,
    host_name: 'atlas',
    from: iso(-spans[range]),
    to: iso(0),
    bucket_seconds: buckets[range],
    points,
    ...overrides,
  };
}

const HISTORY_URL = {
  '1h': 'GET /api/v1/hosts/1/monitoring/history?range=1h&bucket=60&max_points=120',
  '24h': 'GET /api/v1/hosts/1/monitoring/history?range=24h&bucket=300&max_points=320',
  '7d': 'GET /api/v1/hosts/1/monitoring/history?range=7d&bucket=1800&max_points=360',
} as const;

function defaultPoints(): MonitoringPoint[] {
  return [
    point({
      ts: iso(-3_600_000),
      cpu_pct: 10,
      memory_used_bytes: 2_000_000_000,
      memory_total_bytes: 8_000_000_000,
      net_rx_bytes_per_second: 1024,
      net_tx_bytes_per_second: 2048,
    }),
    point({
      ts: iso(-3_540_000),
      cpu_pct: 20,
      memory_used_bytes: 2_500_000_000,
      memory_total_bytes: 8_000_000_000,
      net_rx_bytes_per_second: 2048,
      net_tx_bytes_per_second: 4096,
    }),
  ];
}

interface RoutesOptions {
  latest?: MonitoringLatestResponse | (() => Response);
  history?: Partial<Record<'1h' | '24h' | '7d', () => Response>>;
}

function monitorRoutes(options: RoutesOptions = {}) {
  const latestHandler = () => {
    if (typeof options.latest === 'function') return options.latest();
    return jsonResponse(200, options.latest ?? latest());
  };
  return mockApi({
    'GET /api/v1/auth/status': () => requests.status(true),
    'GET /api/v1/auth/me': () => requests.me(),
    'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
    'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    'GET /api/v1/hosts/1/monitoring/latest': latestHandler,
    [HISTORY_URL['1h']]: options.history?.['1h'] ?? (() => jsonResponse(200, history('1h', defaultPoints()))),
    [HISTORY_URL['24h']]: options.history?.['24h'] ?? (() => jsonResponse(200, history('24h', defaultPoints()))),
    [HISTORY_URL['7d']]: options.history?.['7d'] ?? (() => jsonResponse(200, history('7d', defaultPoints()))),
  });
}

async function openMonitor() {
  const result = renderApp('/hosts/1/monitor');
  await screen.findByRole('heading', { name: 'Host signals' });
  return result;
}

afterEach(() => {
  vi.useRealTimers();
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'visible' });
});

describe('Monitor data loading and rendering', () => {
  it('renders the header, three signal rows, Top processes and Now from real API fields', async () => {
    monitorRoutes();
    await openMonitor();

    expect(await screen.findByText('Last 60 minutes')).toBeInTheDocument();
    expect(screen.getByText('Sampled every 60s')).toBeInTheDocument();
    expect(screen.getByText('default retention 1 year')).toBeInTheDocument();
    expect(await screen.findByText('1 sample per bucket')).toBeInTheDocument();

    // CPU row: current reading from latest.sample, peak from the range.
    const cpuRow = document.querySelector('[data-signal="cpu"]') as HTMLElement;
    expect(within(cpuRow).getByText('25')).toBeInTheDocument();
    expect(within(cpuRow).getByText('%')).toBeInTheDocument();
    expect(within(cpuRow).getByText('peak 20%')).toBeInTheDocument();
    // Real SVG path with data, and an accessible label.
    expect(cpuRow.querySelector('.monitor-signal-line')?.getAttribute('d')).toMatch(/^M/);
    expect(within(cpuRow).getByRole('img')).toHaveAttribute(
      'aria-label',
      'CPU over the Last 60 minutes: current 25%, peak 20%',
    );

    // Memory row: used bytes current, total from memory_total_bytes.
    const memoryRow = document.querySelector('[data-signal="memory"]') as HTMLElement;
    expect(within(memoryRow).getByText('2.8')).toBeInTheDocument();
    expect(within(memoryRow).getByText('GiB')).toBeInTheDocument();
    expect(within(memoryRow).getByText('of 7.5 GiB')).toBeInTheDocument();

    // Network row: rx current, tx note.
    const networkRow = document.querySelector('[data-signal="network"]') as HTMLElement;
    expect(within(networkRow).getByText('4')).toBeInTheDocument();
    expect(within(networkRow).getByText('KiB/s')).toBeInTheDocument();
    expect(within(networkRow).getByText('out 8 KiB/s')).toBeInTheDocument();

    // Time axis is generated from the response window, not hard-coded.
    const axis = document.querySelector('.monitor-signal-axis') as HTMLElement;
    expect(axis.querySelectorAll('span')).toHaveLength(5);

    // Top processes.
    const processPanel = screen.getByRole('region', { name: 'Top processes' });
    expect(within(processPanel).getByText('nginx')).toBeInTheDocument();
    expect(within(processPanel).getByText('bash')).toBeInTheDocument();
    expect(within(processPanel).getByText('35.5%')).toBeInTheDocument();
    expect(within(processPanel).getByText('95.4 MiB')).toBeInTheDocument();
    expect(within(processPanel).getByText('1%')).toBeInTheDocument();
    expect(within(processPanel).getByText('4 KiB')).toBeInTheDocument();
    // Relative bars: the busiest process is full width, the 1% one is short.
    const bars = processPanel.querySelectorAll('.monitor-process-bar-svg rect');
    expect(bars).toHaveLength(2);
    expect(Number(bars[0].getAttribute('width'))).toBe(100);
    expect(Number(bars[1].getAttribute('width'))).toBeCloseTo((1 / 35.5) * 100, 1);

    // Now facts.
    const nowPanel = screen.getByRole('region', { name: 'Now' });
    expect(within(nowPanel).getByText('0.50 / 0.40 / 0.30')).toBeInTheDocument();
    expect(within(nowPanel).getByText('25% · 46.6 GiB / 186.3 GiB')).toBeInTheDocument();
    expect(within(nowPanel).getByText('1 KiB/s')).toBeInTheDocument();
    expect(within(nowPanel).getByText('2 KiB/s')).toBeInTheDocument();
    expect(within(nowPanel).getByText('10 read / 20 write')).toBeInTheDocument();
    expect(within(nowPanel).getByText('95.4 MiB / 953.7 MiB')).toBeInTheDocument();
    expect(within(nowPanel).getByText('CPU — · disk 38.5 °C')).toBeInTheDocument();
    expect(within(nowPanel).getByText('120')).toBeInTheDocument();
    expect(within(nowPanel).getByText('1h')).toBeInTheDocument();
    expect(within(nowPanel).getByText('Collecting')).toBeInTheDocument();
    // Last sample and updated time both use the local clock.
    expect(within(nowPanel).getAllByText(/\d\d:\d\d/).length).toBeGreaterThan(0);
  });

  it('requests history with bucket parameters per range and re-requests on switch', async () => {
    const api = monitorRoutes();
    await openMonitor();
    await screen.findByText('1 sample per bucket');

    fireEvent.click(screen.getByRole('button', { name: 'Last 24 hours' }));
    expect(await screen.findByText('Last 24 hours')).toBeInTheDocument();
    await waitFor(() =>
      expect(api.calls.some((call) => call.url === '/api/v1/hosts/1/monitoring/history?range=24h&bucket=300&max_points=320')).toBe(true),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Last 7 days' }));
    await waitFor(() =>
      expect(api.calls.some((call) => call.url === '/api/v1/hosts/1/monitoring/history?range=7d&bucket=1800&max_points=360')).toBe(true),
    );
    // The panel structure stays: three rows, axis, two bottom panels.
    expect(document.querySelectorAll('.monitor-signal-row')).toHaveLength(3);
    expect(document.querySelector('.monitor-signal-axis')).not.toBeNull();
    expect(screen.getByRole('region', { name: 'Top processes' })).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Now' })).toBeInTheDocument();
    // The pressed state moves with the selection.
    expect(screen.getByRole('button', { name: 'Last 7 days' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Last 24 hours' })).toHaveAttribute('aria-pressed', 'false');
    // Latest is not re-fetched by a range switch.
    expect(api.calls.filter((call) => call.url === '/api/v1/hosts/1/monitoring/latest')).toHaveLength(1);
  });

  it('shows the real empty state for an empty range and emits no paths', async () => {
    monitorRoutes({ history: { '1h': () => jsonResponse(200, history('1h', [])) } });
    await openMonitor();

    expect(await screen.findByText('No samples in this range')).toBeInTheDocument();
    expect(screen.queryByRole('img')).toBeNull();
    // Scope: no fake curve anywhere in the signal panel.
    expect(document.querySelector('.monitor-signal-line')).toBeNull();
    expect(document.querySelector('.monitor-signal-area')).toBeNull();
  });

  it('never zero-fills an all-null series and labels each row as having no data', async () => {
    const nullPoints = [
      point({ ts: iso(-3_600_000) }),
      point({ ts: iso(-3_540_000) }),
    ];
    monitorRoutes({
      latest: latest({
        sample: sample({ cpu_pct: null, memory_used_bytes: null, net_rx_bytes_per_second: null, net_tx_bytes_per_second: null }),
        processes: [],
      }),
      history: { '1h': () => jsonResponse(200, history('1h', nullPoints)) },
    });
    await openMonitor();

    expect((await screen.findAllByText('No data in range')).length).toBe(3);
    expect(document.querySelectorAll('.monitor-signal-line')).toHaveLength(0);
    expect(document.querySelectorAll('.monitor-signal-area')).toHaveLength(0);
    // The empty rows still carry an aria label saying so.
    expect(screen.getByRole('img', { name: 'CPU over the Last 60 minutes: no samples' })).toBeInTheDocument();
    // A row whose series is empty shows "—" instead of a number.
    const cpuRow = document.querySelector('[data-signal="cpu"]') as HTMLElement;
    expect(within(cpuRow).getByText('—')).toBeInTheDocument();
  });

  it('breaks the line at a null bucket and shows missing Now fields as "—"', async () => {
    const gapPoints = [
      point({ ts: iso(-3_600_000), cpu_pct: 10 }),
      point({ ts: iso(-3_540_000), cpu_pct: 20 }),
      point({ ts: iso(-3_480_000), cpu_pct: null }),
      point({ ts: iso(-3_420_000), cpu_pct: 30 }),
    ];
    monitorRoutes({
      latest: latest({ sample: sample({ load5: null, swap_total_bytes: null, disk_total_bytes: null, temp_disk_celsius: null }) }),
      history: { '1h': () => jsonResponse(200, history('1h', gapPoints)) },
    });
    await openMonitor();

    const cpuRow = await waitFor(() => {
      const row = document.querySelector('[data-signal="cpu"]');
      if (!row) throw new Error('cpu row not rendered yet');
      return row as HTMLElement;
    });
    await waitFor(() => expect(within(cpuRow).getByText('peak 30%')).toBeInTheDocument());
    const d = cpuRow.querySelector('.monitor-signal-line')?.getAttribute('d') ?? '';
    // Two separate runs, not one line through the missing bucket.
    expect(d.split('M').length - 1).toBe(2);

    const nowPanel = screen.getByRole('region', { name: 'Now' });
    // Missing load5 prints an em dash for that value, not a zero.
    expect(within(nowPanel).getByText('0.50 / — / 0.30')).toBeInTheDocument();
    // Swap total missing: used / —.
    expect(within(nowPanel).getByText('95.4 MiB / —')).toBeInTheDocument();
    // Disk total missing: total shows —, used is real.
    expect(within(nowPanel).getByText('46.6 GiB / —')).toBeInTheDocument();
    // Both temps missing → a single em dash, not 0 °C.
    expect(within(nowPanel).getByText('Temp').closest('.monitor-fact')?.querySelector('dd')).toHaveTextContent('—');
  });
});

describe('Monitor status and failure states', () => {
  it('shows the waiting-for-first-collection state with no fake readings', async () => {
    monitorRoutes({
      latest: latest({
        status: 'pending',
        never_sampled: true,
        sample: null,
        processes: null,
        last_success_at: null,
      }),
      history: { '1h': () => jsonResponse(200, history('1h', [])) },
    });
    await openMonitor();

    expect((await screen.findAllByText('Waiting for the first collection')).length).toBeGreaterThan(0);
    expect(screen.queryByText('No samples in this range')).toBeNull();
    // No sample → no fabricated Now grid; the panel says so.
    const nowPanel = screen.getByRole('region', { name: 'Now' });
    expect(within(nowPanel).getByText('No readings yet')).toBeInTheDocument();
    expect(within(nowPanel).queryByText('0.50 / 0.40 / 0.30')).toBeNull();
    const processPanel = screen.getByRole('region', { name: 'Top processes' });
    expect(within(processPanel).getByText('No sample yet')).toBeInTheDocument();
    expect(within(processPanel).queryByText('nginx')).toBeNull();
    // The signal panel reports the empty range instead of drawing flat zero lines.
    expect(screen.getByText('Waiting for the first collection', { selector: '.monitor-signal-empty-title' })).toBeInTheDocument();
    expect(document.querySelector('.monitor-signal-line')).toBeNull();
  });

  it('shows the empty history message when the host has samples but none in the range', async () => {
    monitorRoutes({ history: { '1h': () => jsonResponse(200, history('1h', [])) } });
    await openMonitor();
    expect(await screen.findByText('No samples in this range')).toBeInTheDocument();
    expect(screen.getByText('Collecting')).toBeInTheDocument();
  });

  it('explains a failing collection with the classified code and a Servers action', async () => {
    monitorRoutes({
      latest: latest({
        status: 'failing',
        last_error_code: 'connection_failed',
        last_error: 'connection_failed',
        last_failure_at: iso(-120_000),
        consecutive_failures: 2,
        last_success_at: iso(-600_000),
      }),
    });
    await openMonitor();

    expect(await screen.findByText('Metrics collection is failing')).toBeInTheDocument();
    expect(screen.getByText(/Last attempt .*: Connection failed\./)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open Servers' })).toHaveAttribute('href', '/servers');
    expect(screen.getByText('Failing')).toBeInTheDocument();
  });

  it('tells the user to confirm the host key for key failures', async () => {
    monitorRoutes({
      latest: latest({
        status: 'failing',
        last_error_code: 'host_key_mismatch',
        last_error: 'host_key_mismatch',
        last_failure_at: iso(-120_000),
        consecutive_failures: 1,
      }),
    });
    await openMonitor();
    expect(await screen.findByText('Metrics collection is failing')).toBeInTheDocument();
    expect(screen.getByText(/Host key changed/)).toBeInTheDocument();
    expect(screen.getByText(/Forget host key in Servers/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open Servers' })).toBeInTheDocument();
    // There is no fake "retry collection" control: only Refresh exists.
    expect(screen.queryByRole('button', { name: /collect|retry/i })).toBeNull();
  });

  it('shows backoff with the real backoff_until time', async () => {
    const until = iso(120_000);
    monitorRoutes({
      latest: latest({
        status: 'backoff',
        last_error_code: 'timeout',
        last_error: 'timeout',
        last_failure_at: iso(-60_000),
        backoff: true,
        backoff_until: until,
        consecutive_failures: 3,
      }),
    });
    await openMonitor();
    expect(await screen.findByText('Metrics collection is backing off')).toBeInTheDocument();
    expect(screen.getByText(/Timed out/)).toBeInTheDocument();
    expect(screen.getByText(/Next retry at/)).toBeInTheDocument();
    expect(screen.getByText('Backing off')).toBeInTheDocument();
  });

  it('says collection is off while keeping stored history readable', async () => {
    monitorRoutes({
      latest: latest({ status: 'disabled', enabled: false }),
    });
    await openMonitor();
    expect(await screen.findByText('Monitoring collection is disabled')).toBeInTheDocument();
    expect(screen.getByText(/DUNLIN_MONITORING_ENABLED is false/)).toBeInTheDocument();
    expect(screen.getByText('Collection off')).toBeInTheDocument();
    // History is still drawn.
    expect(document.querySelector('.monitor-signal-line')).not.toBeNull();
  });

  it('keeps an unknown error code visible', async () => {
    monitorRoutes({
      latest: latest({
        status: 'failing',
        last_error_code: 'brand_new_code',
        last_error: 'brand_new_code',
        last_failure_at: iso(-60_000),
        consecutive_failures: 1,
      }),
    });
    await openMonitor();
    expect(await screen.findByText(/Collection failed \(brand_new_code\)/)).toBeInTheDocument();
    // Unknown codes get the generic hint and no Servers shortcut.
    expect(screen.getByText(/The next collection retries automatically/)).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Open Servers' })).toBeNull();
  });

  it('shows an empty process state when Top N is 0', async () => {
    monitorRoutes({ latest: latest({ processes: [] }) });
    await openMonitor();
    const processPanel = await screen.findByRole('region', { name: 'Top processes' });
    expect(within(processPanel).getByText('No process snapshot in this sample')).toBeInTheDocument();
    expect(within(processPanel).getByText(/DUNLIN_MONITORING_TOP_N=0/)).toBeInTheDocument();
    expect(within(processPanel).queryByRole('listitem')).toBeNull();
  });
});

describe('Monitor errors, retry and refresh', () => {
  it('shows a retryable error when monitoring is unavailable, then recovers', async () => {
    let fail = true;
    const api = monitorRoutes({
      latest: () => {
        if (fail) {
          return jsonResponse(503, {
            error: { code: 'monitoring_unavailable', message: 'Monitoring is not available.' },
          });
        }
        return jsonResponse(200, latest());
      },
    });
    await openMonitor();

    expect(await screen.findByText('Monitoring is not available')).toBeInTheDocument();
    expect(screen.getByText(/does not provide the monitoring read API/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to hosts' })).toHaveAttribute('href', '/');
    expect(document.querySelector('.monitor-signal-row')).toBeNull();

    fail = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('1 sample per bucket')).toBeInTheDocument();
    expect(await screen.findByText('Collecting')).toBeInTheDocument();
    expect(api.calls.filter((call) => call.url.endsWith('/monitoring/latest')).length).toBeGreaterThan(1);
  });

  it('offers a retry inside the signal panel when only history fails', async () => {
    let fail = true;
    monitorRoutes({
      history: {
        '1h': () => {
          if (fail) {
            return jsonResponse(400, {
              error: { code: 'validation_error', message: 'bucket is too small' },
            });
          }
          return jsonResponse(200, history('1h', defaultPoints()));
        },
      },
    });
    await openMonitor();

    expect(await screen.findByText('The history request was rejected')).toBeInTheDocument();
    // Latest still renders the Now/process panels.
    expect(screen.getByRole('region', { name: 'Now' })).toBeInTheDocument();

    fail = false;
    const signalSection = screen.getByRole('region', { name: 'Host signal history' });
    fireEvent.click(within(signalSection).getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('1 sample per bucket')).toBeInTheDocument();
    expect(document.querySelector('.monitor-signal-line')).not.toBeNull();
  });

  it('keeps the previous data on a failed refresh and shows the refresh error notice', async () => {
    let fail = false;
    monitorRoutes({
      latest: () => {
        if (fail) return jsonResponse(500, { error: { code: 'internal_error', message: 'boom' } });
        return jsonResponse(200, latest());
      },
    });
    await openMonitor();
    await screen.findByText('Collecting');

    fail = true;
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await screen.findByText(/The server hit an unexpected error/)).toBeInTheDocument();
    // The previously loaded readings are still on screen.
    expect(screen.getByText('Collecting')).toBeInTheDocument();
    expect(screen.getByText('1 sample per bucket')).toBeInTheDocument();
  });

  it('refreshes latest and history manually without a full-page loading state', async () => {
    const api = monitorRoutes();
    await openMonitor();
    await screen.findByText('1 sample per bucket');

    const before = api.calls.length;
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() => {
      expect(api.calls.filter((call) => call.url.endsWith('/monitoring/latest')).length).toBe(2);
    });
    expect(api.calls.some((call) => call.url.includes('range=1h'))).toBe(true);
    expect(api.calls.length).toBeGreaterThan(before);
    // The three rows never disappear while refreshing.
    expect(document.querySelectorAll('.monitor-signal-row')).toHaveLength(3);
  });
});

describe('Monitor polling and request races', () => {
  it('polls every 30s, pauses while hidden and resumes when visible', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const api = monitorRoutes();
    await openMonitor();
    await screen.findByText('1 sample per bucket');

    const latestCount = () => api.calls.filter((call) => call.url.endsWith('/monitoring/latest')).length;
    const historyCount = () => api.calls.filter((call) => call.url.includes('/monitoring/history')).length;
    expect(latestCount()).toBe(1);
    expect(historyCount()).toBe(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    await waitFor(() => expect(latestCount()).toBe(2));
    expect(historyCount()).toBe(2);

    // Hide the tab: polling stops.
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' });
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(90_000);
    });
    expect(latestCount()).toBe(2);

    // Show it again: one immediate refresh, then polling resumes.
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'visible' });
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    await waitFor(() => expect(latestCount()).toBe(3));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    await waitFor(() => expect(latestCount()).toBe(4));
  });

  it('stops polling after the workspace unmounts', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const api = monitorRoutes();
    const { unmount } = await openMonitor();
    await screen.findByText('1 sample per bucket');
    const count = () => api.calls.filter((call) => call.url.endsWith('/monitoring/latest')).length;
    unmount();
    const after = count();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(120_000);
    });
    expect(count()).toBe(after);
  });

  it('ignores a stale history response that resolves after a newer range', async () => {
    let release24h: (() => void) | null = null;
    const slow24h = new Promise<void>((resolve) => {
      release24h = resolve;
    });
    const make24h = history('24h', [point({ ts: iso(-3_600_000), cpu_pct: 99 })]);

    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/hosts/1/monitoring/latest': () => jsonResponse(200, latest()),
      [HISTORY_URL['1h']]: () => jsonResponse(200, history('1h', defaultPoints())),
      [HISTORY_URL['24h']]: async () => {
        await slow24h;
        return jsonResponse(200, make24h);
      },
      [HISTORY_URL['7d']]: () =>
        jsonResponse(200, history('7d', [point({ ts: iso(-3_600_000), cpu_pct: 55 })])),
    });
    await openMonitor();
    await screen.findByText('1 sample per bucket');

    // Switch to 24h (held open), then to 7d (fast).
    fireEvent.click(screen.getByRole('button', { name: 'Last 24 hours' }));
    fireEvent.click(screen.getByRole('button', { name: 'Last 7 days' }));
    expect(await screen.findByText('Last 7 days')).toBeInTheDocument();
    const cpuRow = await waitFor(() => {
      const row = document.querySelector('[data-signal="cpu"]');
      if (!row) throw new Error('cpu row not rendered yet');
      return row as HTMLElement;
    });
    await waitFor(() => expect(within(cpuRow).getByText('peak 55%')).toBeInTheDocument());

    // Now let the stale 24h response land: it must not overwrite the 7d view.
    await act(async () => {
      release24h?.();
      await Promise.resolve();
    });
    expect(screen.getByText('Last 7 days')).toBeInTheDocument();
    expect(within(cpuRow).getByText('peak 55%')).toBeInTheDocument();
    expect(within(cpuRow).queryByText('peak 99%')).toBeNull();
    // bucket metadata still reflects the 7d request.
    expect(screen.getByText('1 sample per bucket')).toBeInTheDocument();
  });
});
