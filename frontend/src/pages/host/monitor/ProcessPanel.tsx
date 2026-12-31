import type { MonitoringProcess } from '../../../api/types';
import type { TFunction } from '../../../i18n/types';
import { formatBytes, formatPercent } from '../monitor';

interface ProcessPanelProps {
  processes: MonitoringProcess[] | null;
  /** False when the host has never produced a sample. */
  hasSample: boolean;
  t: TFunction;
}

function isFiniteNumber(value: number | null): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

/**
 * Top processes from the latest stored sample (`latest.processes`). The API
 * already returns the Top-N list sorted by CPU; the bar is relative to the
 * busiest process in that snapshot, drawn with an SVG rect (no inline style,
 * which the server CSP would block).
 */
export function ProcessPanel({ processes, hasSample, t }: ProcessPanelProps) {
  const rows = processes ?? [];
  const maxCpu = rows.reduce(
    (max, process) => (isFiniteNumber(process.cpu_pct) ? Math.max(max, process.cpu_pct) : max),
    0,
  );

  return (
    <section className="monitor-side-panel monitor-process-panel" aria-label={t('monitor.process.title')}>
      <div className="panel-head">
        <h3 className="panel-title">{t('monitor.process.title')}</h3>
        <span className="panel-meta">{t('monitor.process.meta')}</span>
      </div>
      {!hasSample ? (
        <div className="monitor-panel-empty">
          <p className="monitor-panel-empty-title">{t('monitor.process.noSample.title')}</p>
          <p className="monitor-panel-empty-text">{t('monitor.process.noSample.text')}</p>
        </div>
      ) : rows.length === 0 ? (
        <div className="monitor-panel-empty">
          <p className="monitor-panel-empty-title">{t('monitor.process.empty.title')}</p>
          <p className="monitor-panel-empty-text">{t('monitor.process.empty.text')}</p>
        </div>
      ) : (
        <ol className="monitor-process-list">
          {rows.map((process, index) => {
            const cpu = formatPercent(process.cpu_pct);
            const rss = formatBytes(process.rss_bytes);
            const width =
              isFiniteNumber(process.cpu_pct) && maxCpu > 0
                ? Math.max(0, Math.min(100, (process.cpu_pct / maxCpu) * 100))
                : 0;
            return (
              <li
                key={`${process.pid}-${index}`}
                className="monitor-process-row"
                aria-label={t('monitor.process.rowAria', {
                  name: process.name,
                  pid: process.pid,
                  cpu,
                  rss,
                })}
              >
                <span className="monitor-process-name" title={`${process.name} · pid ${process.pid}`}>
                  {process.name}
                </span>
                <span className="monitor-process-bar" aria-hidden="true">
                  {width > 0 ? (
                    <svg
                      className="monitor-process-bar-svg"
                      viewBox="0 0 100 4"
                      preserveAspectRatio="none"
                      aria-hidden="true"
                      focusable="false"
                    >
                      <rect x="0" y="0" width={width} height="4" rx="2" />
                    </svg>
                  ) : null}
                </span>
                <span className="monitor-process-cpu">{cpu}</span>
                <span className="monitor-process-mem">{rss}</span>
              </li>
            );
          })}
        </ol>
      )}
    </section>
  );
}
