import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { getMonitoringHistory, getMonitoringLatest } from '../../api/endpoints';
import type {
  Host,
  MonitoringHistoryResponse,
  MonitoringLatestResponse,
  MonitoringRange,
} from '../../api/types';
import { Button } from '../../components/Button';
import { Icon } from '../../components/Icon';
import { Link } from '../../components/Link';
import { Spinner } from '../../components/Spinner';
import { Skeleton } from '../../components/Skeleton';
import { useI18n } from '../../i18n/I18nProvider';
import { ViewState } from '../ViewState';
import { NowPanel } from './monitor/NowPanel';
import { ProcessPanel } from './monitor/ProcessPanel';
import { SignalBoard } from './monitor/SignalBoard';
import {
  FAILURE_HINT_KEYS,
  MONITOR_RANGES,
  POLL_INTERVAL_MS,
  RANGE_SPECS,
  RANGE_TITLE_KEYS,
  STATUS_LABEL_KEYS,
  failureCategory,
  failureLabel,
  formatBucket,
  formatDateTimeShort,
  formatSampleTime,
  monitorErrorCopy,
} from './monitor';

function isAbort(error: unknown): boolean {
  return (
    (error instanceof DOMException && error.name === 'AbortError') ||
    (typeof error === 'object' && error !== null && 'name' in error && (error as { name?: string }).name === 'AbortError')
  );
}

interface HistoryState {
  range: MonitoringRange;
  data: MonitoringHistoryResponse;
}

/**
 * The Monitor view: real readings from the monitoring read API (API.md 5D).
 * The UI never fabricates a value: missing metrics render as an em dash, gaps
 * break the chart line, and the page distinguishes "no samples", "waiting for
 * the first collection", "collection failing / backing off" and "collection
 * disabled".
 */
export function MonitorWorkspace({ host }: { host: Host }) {
  const { t, lang } = useI18n();
  const [range, setRange] = useState<MonitoringRange>('1h');
  const [latest, setLatest] = useState<MonitoringLatestResponse | null>(null);
  const [latestError, setLatestError] = useState<unknown>(null);
  const [latestLoading, setLatestLoading] = useState(true);
  const [history, setHistory] = useState<HistoryState | null>(null);
  const [historyError, setHistoryError] = useState<unknown>(null);
  const [historyLoading, setHistoryLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [nowMs, setNowMs] = useState(() => Date.now());

  // Request sequencing guards against stale responses overwriting a newer
  // range/refresh. AbortControllers also stop the superseded requests.
  const latestSeq = useRef(0);
  const historySeq = useRef(0);
  const latestAbort = useRef<AbortController | null>(null);
  const historyAbort = useRef<AbortController | null>(null);

  const loadLatest = useCallback(async (): Promise<void> => {
    const controller = new AbortController();
    latestAbort.current?.abort();
    latestAbort.current = controller;
    const seq = ++latestSeq.current;
    try {
      const data = await getMonitoringLatest(host.id, { signal: controller.signal });
      if (seq !== latestSeq.current) return;
      setLatest(data);
      setLatestError(null);
      setNowMs(Date.now());
    } catch (error) {
      if (isAbort(error) || seq !== latestSeq.current) return;
      setLatestError(error);
    } finally {
      if (seq === latestSeq.current) setLatestLoading(false);
    }
  }, [host.id]);

  const loadHistory = useCallback(
    async (target: MonitoringRange): Promise<void> => {
      const controller = new AbortController();
      historyAbort.current?.abort();
      historyAbort.current = controller;
      const seq = ++historySeq.current;
      setHistoryLoading(true);
      setHistoryError(null);
      try {
        const spec = RANGE_SPECS[target];
        const data = await getMonitoringHistory(host.id, target, {
          bucketSeconds: spec.bucketSeconds,
          maxPoints: spec.maxPoints,
          signal: controller.signal,
        });
        if (seq !== historySeq.current) return;
        setHistory({ range: target, data });
        setNowMs(Date.now());
      } catch (error) {
        if (isAbort(error) || seq !== historySeq.current) return;
        setHistoryError(error);
      } finally {
        if (seq === historySeq.current) setHistoryLoading(false);
      }
    },
    [host.id],
  );

  // Initial load and host change. Cleanup aborts whatever is in flight so a
  // response for a previous host can never be applied.
  useEffect(() => {
    void loadLatest();
    return () => {
      latestAbort.current?.abort();
    };
  }, [loadLatest]);

  useEffect(() => {
    void loadHistory(range);
    return () => {
      historyAbort.current?.abort();
    };
  }, [loadHistory, range]);

  useEffect(
    () => () => {
      latestAbort.current?.abort();
      historyAbort.current?.abort();
    },
    [],
  );

  const refreshAll = useCallback(async (): Promise<void> => {
    await Promise.all([loadLatest(), loadHistory(range)]);
  }, [loadLatest, loadHistory, range]);

  const manualRefresh = useCallback(async () => {
    setRefreshing(true);
    try {
      await refreshAll();
    } finally {
      setRefreshing(false);
    }
  }, [refreshAll]);

  // Poll while the page is visible; pause when the tab is hidden and refresh
  // on return. Collection defaults to 60s, so 30s polling is never faster
  // than the data can change.
  useEffect(() => {
    let timer: number | undefined;
    const stop = () => {
      if (timer !== undefined) {
        window.clearInterval(timer);
        timer = undefined;
      }
    };
    const start = () => {
      stop();
      timer = window.setInterval(() => {
        if (document.visibilityState !== 'hidden') void refreshAll();
      }, POLL_INTERVAL_MS);
    };
    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        start();
        void refreshAll();
      } else {
        stop();
      }
    };
    if (document.visibilityState !== 'hidden') start();
    document.addEventListener('visibilitychange', onVisibilityChange);
    return () => {
      stop();
      document.removeEventListener('visibilitychange', onVisibilityChange);
    };
  }, [refreshAll]);

  const visibleHistory = history && history.range === range ? history.data : null;
  const rangeTitle = t(RANGE_TITLE_KEYS[range]);
  const historyErrorCopy = historyError ? monitorErrorCopy(historyError, t, lang) : null;
  const latestErrorCopy = latestError && latest ? monitorErrorCopy(latestError, t, lang) : null;

  const bucketInfo = useMemo(() => {
    const bucketSeconds = visibleHistory ? visibleHistory.bucket_seconds : RANGE_SPECS[range].bucketSeconds;
    if (visibleHistory && visibleHistory.points.length > 0) {
      const singleSample = visibleHistory.points.every((point) => point.sample_count === 1);
      if (singleSample) return t('monitor.meta.samplePerBucket');
    }
    return t('monitor.meta.bucket', { bucket: formatBucket(bucketSeconds) });
  }, [visibleHistory, range, t]);

  const lastUpdatedIso = useMemo(() => {
    if (!latest) return null;
    if (latest.last_success_at) return latest.last_success_at;
    if (latest.sample) return latest.sample.ts;
    return visibleHistory?.points.length ? visibleHistory.points[visibleHistory.points.length - 1].ts : null;
  }, [latest, visibleHistory]);

  const errorState = !latest && latestError ? monitorErrorCopy(latestError, t, lang) : null;

  const retryButton = (
    <Button variant="primary" onClick={() => void manualRefresh()} disabled={refreshing || latestLoading}>
      {t('common.retry')}
    </Button>
  );

  return (
    <>
      <div className="view-toolbar monitor-toolbar">
        <div className="monitor-heading">
          <h2 className="view-title">{t('monitor.title')}</h2>
          <p className="view-meta">
            <span>{rangeTitle}</span> <span className="sep">·</span>{' '}
            <span title={t('monitor.meta.sampledTitle')}>{t('monitor.meta.sampled')}</span>{' '}
            <span className="sep">·</span> <span>{bucketInfo}</span> <span className="sep">·</span>{' '}
            <span title={t('monitor.meta.retentionTitle')}>{t('monitor.meta.retention')}</span>
            {lastUpdatedIso ? (
              <>
                {' '}
                <span className="sep">·</span>{' '}
                <span>{t('monitor.meta.updated', { time: formatSampleTime(lastUpdatedIso, lang, nowMs) })}</span>
              </>
            ) : null}
          </p>
        </div>
        <div className="toolbar-actions">
          <Button onClick={() => void manualRefresh()} disabled={refreshing}>
            {refreshing ? <Spinner size={14} /> : <Icon name="refresh" />}
            {refreshing ? t('monitor.refreshing') : t('monitor.refresh')}
          </Button>
          <div className="segmented" role="group" aria-label={t('monitor.range.label')}>
            {MONITOR_RANGES.map((item) => (
              <button
                key={item}
                type="button"
                className="segmented-button"
                aria-pressed={range === item}
                aria-label={t(RANGE_TITLE_KEYS[item])}
                title={t(RANGE_TITLE_KEYS[item])}
                onClick={() => setRange(item)}
              >
                {item}
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="monitor-scroll">
        {latestErrorCopy ? (
          <div className="notice is-danger" role="alert">
            <Icon name={latestErrorCopy.icon} />
            <div className="notice-copy">
              <p className="notice-title">{latestErrorCopy.title}</p>
              <p className="notice-text">{latestErrorCopy.text}</p>
            </div>
            <div className="notice-actions">
              <Button onClick={() => void manualRefresh()} disabled={refreshing}>
                {t('common.retry')}
              </Button>
            </div>
          </div>
        ) : null}

        {errorState ? (
          <ViewState
            icon={errorState.icon}
            tone="danger"
            title={errorState.title}
            text={errorState.text}
            actions={
              <>
                {retryButton}
                <Link to="/" className="button">
                  {t('topbar.backToHosts')}
                </Link>
              </>
            }
          />
        ) : !latest ? (
          <Skeleton
            tone="monitor"
            label={t('monitor.loading')}
            rows={3}
            columns={3}
            className="monitor-skeleton"
          />
        ) : (
          <>
            {latest.status === 'disabled' ? (
              <div className="notice" role="status">
                <Icon name="pause" />
                <div className="notice-copy">
                  <p className="notice-title">{t('monitor.notice.disabled.title')}</p>
                  <p className="notice-text">{t('monitor.notice.disabled.text')}</p>
                </div>
              </div>
            ) : null}
            {latest.status === 'pending' ? (
              <div className="notice" role="status">
                <Icon name="clock" />
                <div className="notice-copy">
                  <p className="notice-title">{t('monitor.notice.pending.title')}</p>
                  <p className="notice-text">{t('monitor.notice.pending.text')}</p>
                </div>
              </div>
            ) : null}
            {latest.status === 'failing' || latest.status === 'backoff' ? (
              <FailureNotice latest={latest} t={t} lang={lang} />
            ) : null}

            <div className="monitor-layout">
              <section className="monitor-signal-panel" aria-label={t('monitor.signals.label')}>
                {historyErrorCopy && !visibleHistory && !historyLoading ? (
                  <div className="view-state is-danger monitor-inline-state">
                    <span className="view-state-mark" aria-hidden="true">
                      <Icon name={historyErrorCopy.icon} />
                    </span>
                    <p className="view-state-title">{historyErrorCopy.title}</p>
                    <p className="view-state-text">{historyErrorCopy.text}</p>
                    <div className="view-state-actions">
                      <Button onClick={() => void loadHistory(range)}>{t('common.retry')}</Button>
                    </div>
                  </div>
                ) : (
                  <SignalBoard
                    data={visibleHistory}
                    loading={historyLoading}
                    range={range}
                    sample={latest.sample}
                    emptyTitle={
                      latest.never_sampled
                        ? latest.status === 'disabled'
                          ? t('monitor.signal.emptyTitleDisabled')
                          : t('monitor.signal.emptyTitlePending')
                        : t('monitor.signal.emptyTitle')
                    }
                    emptyText={
                      latest.never_sampled
                        ? latest.status === 'disabled'
                          ? t('monitor.signal.emptyTextDisabled')
                          : t('monitor.signal.emptyTextPending')
                        : t('monitor.signal.emptyText')
                    }
                    lang={lang}
                    t={t}
                  />
                )}
              </section>

              <div className="monitor-bottom">
                <ProcessPanel
                  processes={latest.processes}
                  hasSample={latest.sample !== null}
                  t={t}
                />
                <NowPanel
                  sample={latest.sample}
                  status={latest.status}
                  statusLabel={t(STATUS_LABEL_KEYS[latest.status])}
                  lang={lang}
                  nowMs={nowMs}
                  t={t}
                />
              </div>
            </div>
          </>
        )}
      </div>
    </>
  );
}

function FailureNotice({
  latest,
  t,
  lang,
}: {
  latest: MonitoringLatestResponse;
  t: ReturnType<typeof useI18n>['t'];
  lang: 'en' | 'zh';
}) {
  const code = latest.last_error_code;
  const category = failureCategory(code);
  const failure = failureLabel(code, t);
  const failedAt = formatDateTimeShort(latest.last_failure_at, lang);
  const hint = t(FAILURE_HINT_KEYS[category]);
  const retry =
    latest.status === 'backoff'
      ? latest.backoff_until
        ? t('monitor.notice.retryAt', { time: formatDateTimeShort(latest.backoff_until, lang) })
        : t('monitor.notice.retryAuto')
      : '';
  const text =
    latest.status === 'backoff'
      ? t('monitor.notice.backoff.text', { failure, time: failedAt, retry, hint })
      : t('monitor.notice.failing.text', { failure, time: failedAt, hint });
  const showServersLink =
    category === 'key' || category === 'credential' || category === 'connection' || category === 'unsupported';

  return (
    <div className="notice is-warn" role="status">
      <Icon name="warn" />
      <div className="notice-copy">
        <p className="notice-title">
          {latest.status === 'backoff'
            ? t('monitor.notice.backoff.title')
            : t('monitor.notice.failing.title')}
        </p>
        <p className="notice-text">{text}</p>
        {showServersLink ? (
          <div className="notice-actions">
            <Link to="/servers" className="button">
              {t('monitor.openServers')}
            </Link>
          </div>
        ) : null}
      </div>
    </div>
  );
}
