import { useMemo } from 'react';
import type {
  MonitoringHistoryResponse,
  MonitoringPoint,
  MonitoringRange,
} from '../../../api/types';
import type { Lang } from '../../../i18n/messages';
import type { TFunction } from '../../../i18n/types';
import {
  EMPTY,
  EMPTY_SIGNAL_VIEW,
  RANGE_TITLE_KEYS,
  SIGNAL_META,
  buildAxisTicks,
  buildSignalView,
  currentReading,
  formatBytes,
  formatPercent,
  formatRate,
  memoryTotalBytes,
  networkTx,
  signalParts,
  signalYMax,
  type SignalId,
} from '../monitor';

interface SignalBoardProps {
  /** History for the selected range, or null while it is loading. */
  data: MonitoringHistoryResponse | null;
  loading: boolean;
  range: MonitoringRange;
  sample: MonitoringPoint | null;
  emptyTitle: string;
  emptyText: string;
  lang: Lang;
  t: TFunction;
}

function readoutNote(
  signal: SignalId,
  source: 'snapshot' | 'bucket',
  sample: MonitoringPoint | null,
  view: typeof EMPTY_SIGNAL_VIEW,
  total: number | null,
  t: TFunction,
): string {
  const marker = source === 'bucket' ? ` · ${t('monitor.note.lastInRange')}` : '';
  if (signal === 'cpu') {
    return `${t('monitor.note.peak', { peak: formatPercent(view.peak) })}${marker}`;
  }
  if (signal === 'memory') {
    let base: string;
    if (total !== null) base = t('monitor.note.ofTotal', { total: formatBytes(total) });
    else if (view.peak !== null) base = t('monitor.note.peak', { peak: formatBytes(view.peak) });
    else base = t('monitor.note.ofTotal', { total: EMPTY });
    return `${base}${marker}`;
  }
  const tx =
    source === 'snapshot' ? (sample ? networkTx(sample) : null) : (view.latestSecondary?.value ?? null);
  return `${t('monitor.note.out', { value: formatRate(tx) })}${marker}`;
}

/**
 * The Tideline signal chart: three stacked rows (CPU / memory / network) that
 * share one bottom time axis. Gaps in the data break the path; they are never
 * drawn as zero.
 */
export function SignalBoard({
  data,
  loading,
  range,
  sample,
  emptyTitle,
  emptyText,
  lang,
  t,
}: SignalBoardProps) {
  const signals = useMemo(() => {
    const points = data?.points ?? [];
    if (!data || points.length === 0) {
      return SIGNAL_META.map((meta) => ({ meta, view: EMPTY_SIGNAL_VIEW }));
    }
    const fromMs = Date.parse(data.from);
    const toMs = Date.parse(data.to);
    return SIGNAL_META.map((meta) => {
      const yMax = signalYMax(meta.id, points, sample);
      const view = buildSignalView(points, meta.id, {
        fromMs,
        toMs,
        yMax,
        bucketMs: data.bucket_seconds * 1000,
        secondary: meta.id === 'network' ? networkTx : undefined,
      });
      return { meta, view };
    });
  }, [data, sample]);

  const ticks = useMemo(
    () => (data ? buildAxisTicks(data.from, data.to, range, lang) : []),
    [data, range, lang],
  );

  if (data && data.points.length === 0) {
    return (
      <div className="monitor-signal-empty-panel">
        <p className="monitor-signal-empty-title">{emptyTitle}</p>
        <p className="monitor-signal-empty-text">{emptyText}</p>
      </div>
    );
  }

  const points = data?.points ?? [];
  const total = memoryTotalBytes(points, sample);
  const rangeTitle = t(RANGE_TITLE_KEYS[range]);

  return (
    <div className="monitor-board">
      {signals.map(({ meta, view }) => {
        const signalName = t(meta.nameKey);
        const current = currentReading(meta.id, sample, view);
        const parts = signalParts(meta.id, current ? current.value : null);
        const ariaLabel =
          view.count === 0
            ? t('monitor.chart.ariaEmpty', { signal: signalName, range: rangeTitle })
            : t('monitor.chart.aria', {
                signal: signalName,
                range: rangeTitle,
                current: current ? formatSignalValueForAria(meta.id, current.value) : EMPTY,
                peak: formatSignalValueForAria(meta.id, view.peak),
              });
        const emptyLabel = loading ? t('monitor.chart.loading') : t('monitor.chart.noData');

        return (
          <div key={meta.id} className="monitor-signal-row" data-signal={meta.id}>
            <div className="monitor-signal-label">
              <span className="monitor-signal-name">
                <span className="monitor-signal-dot" aria-hidden="true" />
                {signalName}
              </span>
              <span className="monitor-signal-unit">{t(meta.unitKey)}</span>
            </div>
            <div className="monitor-signal-plot">
              <svg
                className="monitor-signal-svg"
                viewBox="0 0 100 100"
                preserveAspectRatio="none"
                role="img"
                aria-label={ariaLabel}
              >
                <line className="monitor-signal-grid" x1="25" y1="0" x2="25" y2="100" />
                <line className="monitor-signal-grid" x1="50" y1="0" x2="50" y2="100" />
                <line className="monitor-signal-grid" x1="75" y1="0" x2="75" y2="100" />
                <line className="monitor-signal-grid" x1="0" y1="50" x2="100" y2="50" />
                <line className="monitor-signal-baseline" x1="0" y1="100" x2="100" y2="100" />
                {view.line ? <path className="monitor-signal-area" d={view.area} /> : null}
                {view.line ? <path className="monitor-signal-line" d={view.line} /> : null}
              </svg>
              {view.count === 0 ? (
                <span className="monitor-signal-empty">{emptyLabel}</span>
              ) : null}
            </div>
            <div className="monitor-signal-readout">
              {current ? (
                <>
                  <span className="monitor-signal-number">
                    {parts.value}
                    {parts.unit ? <span className="monitor-signal-suffix">{parts.unit}</span> : null}
                  </span>
                  <span className="monitor-signal-note">
                    {readoutNote(meta.id, current.source, sample, view, total, t)}
                  </span>
                </>
              ) : (
                <span className="monitor-signal-number">{EMPTY}</span>
              )}
            </div>
          </div>
        );
      })}

      {ticks.length > 0 ? (
        <div className="monitor-signal-axis-row">
          <span aria-hidden="true" />
          <div className="monitor-signal-axis" aria-hidden="true">
            {ticks.map((tick) => (
              <span key={tick.position}>{tick.label}</span>
            ))}
          </div>
          <span aria-hidden="true" />
        </div>
      ) : null}
    </div>
  );
}

/** Formats a value for the svg aria label, including its unit. */
function formatSignalValueForAria(signal: SignalId, value: number | null): string {
  if (value === null) return EMPTY;
  if (signal === 'cpu') return formatPercent(value);
  if (signal === 'memory') return formatBytes(value);
  return formatRate(value);
}
