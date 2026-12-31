import type { MonitoringPoint, MonitoringStatus } from '../../../api/types';
import type { Lang } from '../../../i18n/messages';
import type { TFunction } from '../../../i18n/types';
import { StatusDot } from '../../../components/StatusDot';
import {
  EMPTY,
  STATUS_TONES,
  formatBytes,
  formatInteger,
  formatIops,
  formatLoad,
  formatPercent,
  formatRate,
  formatSampleTime,
  formatTemperature,
  formatUptime,
} from '../monitor';

interface NowPanelProps {
  sample: MonitoringPoint | null;
  status: MonitoringStatus;
  statusLabel: string;
  lang: Lang;
  nowMs: number;
  t: TFunction;
}

function valueOrDash(value: string): string {
  return value;
}

function pair(used: number | null, total: number | null): string {
  if (used === null && total === null) return EMPTY;
  return `${formatBytes(used)} / ${formatBytes(total)}`;
}

/**
 * The "Now" panel: facts from the latest successful sample only. A missing
 * field renders an em dash, never a zero; with no sample the panel shows an
 * empty state instead of a fabricated grid.
 */
export function NowPanel({ sample, status, statusLabel, lang, nowMs, t }: NowPanelProps) {
  const statusMeta = (
    <span className="panel-meta monitor-now-meta">
      <StatusDot tone={STATUS_TONES[status]} />
      <span>{statusLabel}</span>
      {sample ? (
        <>
          <span className="sep">·</span>
          <span>{formatSampleTime(sample.ts, lang, nowMs)}</span>
        </>
      ) : null}
    </span>
  );

  if (!sample) {
    return (
      <section className="monitor-side-panel monitor-facts-panel" aria-label={t('monitor.now.title')}>
        <div className="panel-head">
          <h3 className="panel-title">{t('monitor.now.title')}</h3>
          {statusMeta}
        </div>
        <div className="monitor-panel-empty">
          <p className="monitor-panel-empty-title">{t('monitor.now.empty.title')}</p>
          <p className="monitor-panel-empty-text">{t('monitor.now.empty.text')}</p>
        </div>
      </section>
    );
  }

  const loadParts = [sample.load1, sample.load5, sample.load15];
  const loadValue = loadParts.every((value) => value === null)
    ? EMPTY
    : loadParts.map((value) => formatLoad(value)).join(' / ');

  let diskValue = EMPTY;
  if (sample.disk_used_bytes !== null && sample.disk_total_bytes !== null) {
    diskValue =
      sample.disk_total_bytes > 0
        ? `${formatPercent((sample.disk_used_bytes / sample.disk_total_bytes) * 100)} · ${formatBytes(sample.disk_used_bytes)} / ${formatBytes(sample.disk_total_bytes)}`
        : `${formatBytes(sample.disk_used_bytes)} / ${formatBytes(sample.disk_total_bytes)}`;
  } else if (sample.disk_total_bytes !== null) {
    diskValue = `${EMPTY} / ${formatBytes(sample.disk_total_bytes)}`;
  } else if (sample.disk_used_bytes !== null) {
    diskValue = `${formatBytes(sample.disk_used_bytes)} / ${EMPTY}`;
  }

  const tempValue =
    sample.temp_cpu_celsius === null && sample.temp_disk_celsius === null
      ? EMPTY
      : t('monitor.now.tempValue', {
          cpu: formatTemperature(sample.temp_cpu_celsius),
          disk: formatTemperature(sample.temp_disk_celsius),
        });

  const iopsValue =
    sample.disk_read_iops === null && sample.disk_write_iops === null
      ? EMPTY
      : t('monitor.now.iopsValue', {
          read: formatIops(sample.disk_read_iops),
          write: formatIops(sample.disk_write_iops),
        });

  const facts = [
    { label: t('monitor.now.load'), value: loadValue },
    { label: t('monitor.now.disk'), value: diskValue },
    { label: t('monitor.now.diskRead'), value: formatRate(sample.disk_read_bytes_per_second) },
    { label: t('monitor.now.diskWrite'), value: formatRate(sample.disk_write_bytes_per_second) },
    { label: t('monitor.now.diskIops'), value: iopsValue },
    { label: t('monitor.now.swap'), value: pair(sample.swap_used_bytes, sample.swap_total_bytes) },
    { label: t('monitor.now.temp'), value: tempValue },
    { label: t('monitor.now.processes'), value: formatInteger(sample.process_count) },
    { label: t('monitor.now.uptime'), value: formatUptime(sample.uptime_seconds, lang) },
    { label: t('monitor.now.lastSample'), value: formatSampleTime(sample.ts, lang, nowMs) },
  ];

  return (
    <section className="monitor-side-panel monitor-facts-panel" aria-label={t('monitor.now.title')}>
      <div className="panel-head">
        <h3 className="panel-title">{t('monitor.now.title')}</h3>
        {statusMeta}
      </div>
      <dl className="monitor-fact-grid">
        {facts.map((fact) => (
          <div key={fact.label} className="monitor-fact">
            <dt>{fact.label}</dt>
            <dd title={valueOrDash(fact.value)}>{fact.value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
