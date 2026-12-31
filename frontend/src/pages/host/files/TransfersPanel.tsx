import { Badge } from '../../../components/Badge';
import { Button } from '../../../components/Button';
import { Icon, type IconName } from '../../../components/Icon';
import { errorCopy } from '../../../i18n/errors';
import { useI18n } from '../../../i18n/I18nProvider';
import { formatBytes, formatTransferRate } from '../../../lib/sftp';
import {
  percentOf,
  statusTone,
  summarizeQueue,
  type TransferItem,
  type TransferStatus,
} from '../../../lib/transferQueue';
import { ApiError } from '../../../api/client';
import { useMemo } from 'react';

interface TransfersPanelProps {
  items: TransferItem[];
  onPause: (id: string) => void;
  onResume: (id: string) => void;
  onCancel: (id: string) => void;
  onRetry: (id: string) => void;
  onOverwriteRetry: (id: string) => void;
  onRemove: (id: string) => void;
  onClearCompleted: () => void;
  onOpenFolder: (directory: string) => void;
}

type Translate = ReturnType<typeof useI18n>['t'];
type Lang = ReturnType<typeof useI18n>['lang'];

function badgeLabel(item: TransferItem, t: Translate): string {
  if (item.waiting) return t('files.transfers.badge.queued');
  switch (item.status) {
    case 'active':
      return item.kind === 'upload'
        ? t('files.transfers.badge.uploading')
        : t('files.transfers.badge.downloading');
    case 'queued':
      return t('files.transfers.badge.queued');
    case 'paused':
      return t('files.transfers.badge.paused');
    case 'failed':
      return t('files.transfers.badge.failed');
    case 'interrupted':
      return t('files.transfers.badge.interrupted');
    case 'done':
      return t('files.transfers.badge.done');
  }
}

const KIND_ICON: Record<TransferItem['kind'], IconName> = {
  upload: 'upload',
  download: 'download',
  zip: 'archive',
};

/** A human-readable, localized summary of the item's current state. */
function describeFailure(item: TransferItem, t: Translate, lang: Lang): { title: string; text: string } {
  if (!item.errorCode) {
    return { title: t('error.generic.title'), text: t('error.generic.text') };
  }
  const copy = errorCopy(new ApiError(item.errorCode, item.errorMessage ?? '', 0), t, lang);
  return { title: copy.title, text: copy.text };
}

/**
 * The Transfers pane of the Files side panel. One card per upload, download
 * or zip, with a progress bar, byte counts, status badge and the actions that
 * are valid for its state. The notes state the real limits: single-file
 * downloads resume with Range/If-Range, uploads restart, and the zip stream
 * cannot be resumed.
 */
export function TransfersPanel({
  items,
  onPause,
  onResume,
  onCancel,
  onRetry,
  onOverwriteRetry,
  onRemove,
  onClearCompleted,
  onOpenFolder,
}: TransfersPanelProps) {
  const { t, lang } = useI18n();
  const summary = useMemo(() => summarizeQueue(items), [items]);
  const hasCompleted = items.some((item) => item.status === 'done');

  const summaryParts: string[] = [];
  if (summary.active > 0) summaryParts.push(t('files.transfers.count.active', { count: summary.active }));
  if (summary.queued > 0) summaryParts.push(t('files.transfers.count.queued', { count: summary.queued }));
  if (summary.paused > 0) summaryParts.push(t('files.transfers.count.paused', { count: summary.paused }));
  if (summary.interrupted > 0) {
    summaryParts.push(t('files.transfers.count.interrupted', { count: summary.interrupted }));
  }
  if (summary.failed > 0) summaryParts.push(t('files.transfers.count.failed', { count: summary.failed }));

  if (items.length === 0) {
    return <p className="sftp-empty">{t('files.transfers.empty')}</p>;
  }

  return (
    <>
      <div className="transfer-summary">
        <p className="transfer-summary-text">{summaryParts.join(' · ') || t('files.transfers.count.done', { count: summary.done })}</p>
        {hasCompleted ? (
          <Button onClick={onClearCompleted}>{t('files.transfers.clearCompleted')}</Button>
        ) : null}
      </div>
      <ul className="transfer-list" aria-label={t('files.transfers.title')}>
        {items.map((item) => (
          <TransferCard
            key={item.id}
            item={item}
            t={t}
            lang={lang}
            onPause={onPause}
            onResume={onResume}
            onCancel={onCancel}
            onRetry={onRetry}
            onOverwriteRetry={onOverwriteRetry}
            onRemove={onRemove}
            onOpenFolder={onOpenFolder}
          />
        ))}
      </ul>
      <p className="sftp-side-note">{t('files.transfers.note')}</p>
    </>
  );
}

interface TransferCardProps {
  item: TransferItem;
  t: Translate;
  lang: Lang;
  onPause: (id: string) => void;
  onResume: (id: string) => void;
  onCancel: (id: string) => void;
  onRetry: (id: string) => void;
  onOverwriteRetry: (id: string) => void;
  onRemove: (id: string) => void;
  onOpenFolder: (directory: string) => void;
}

function TransferCard({
  item,
  t,
  lang,
  onPause,
  onResume,
  onCancel,
  onRetry,
  onOverwriteRetry,
  onRemove,
  onOpenFolder,
}: TransferCardProps) {
  const percent = percentOf(item);
  const status = item.waiting ? 'queued' : item.status;
  const tone = statusTone(status as TransferStatus);
  const active = item.status === 'active';
  const rate = formatTransferRate(item.rate);
  const destination =
    item.kind === 'upload'
      ? t('files.transfers.to', { path: item.directory })
      : t('files.transfers.toComputer');

  const metaParts: string[] = [destination];
  if (percent !== null) metaParts.push(t('files.transfers.percent', { percent }));
  if (active && rate) metaParts.push(rate);
  if (item.kind === 'upload' && item.totalBytes > 0) {
    metaParts.push(t('files.transfers.fraction', {
      done: formatBytes(item.transferredBytes),
      total: formatBytes(item.totalBytes),
    }));
  } else if (item.kind === 'zip' && item.totalBytes === 0 && item.transferredBytes > 0) {
    metaParts.push(t('files.transfers.unknownTotal', { done: formatBytes(item.transferredBytes) }));
  } else if (item.totalBytes > 0) {
    metaParts.push(t('files.transfers.fraction', {
      done: formatBytes(item.transferredBytes),
      total: formatBytes(item.totalBytes),
    }));
  } else if (item.transferredBytes > 0) {
    metaParts.push(t('files.transfers.unknownTotal', { done: formatBytes(item.transferredBytes) }));
  }
  const failure =
    item.status === 'failed' || item.status === 'interrupted'
      ? item.errorCode
        ? describeFailure(item, t, lang)
        : null
      : null;

  const showNote =
    item.notice === 'range_reset' ||
    item.notice === 'range_expired' ||
    item.notice === 'canceled' ||
    item.notice === 'browser_download' ||
    Boolean(item.waiting) ||
    item.status === 'failed' ||
    item.status === 'interrupted' ||
    item.status === 'paused';

  return (
    <li className="transfer-item">
      <div className="transfer-head">
        <span className="transfer-name">
          <Icon name={KIND_ICON[item.kind]} />
          <span>{item.name}</span>
        </span>
        <Badge tone={tone}>{badgeLabel(item, t)}</Badge>
      </div>
      <p className="transfer-meta">{metaParts.join(' · ')}</p>

      {item.status !== 'failed' && item.status !== 'interrupted' && item.status !== 'done' ? (
        <div
          className="transfer-progress"
          role="progressbar"
          aria-label={t('files.transfers.aria.progress', { name: item.name })}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={percent ?? undefined}
        >
          <i
            className={[
              'transfer-progress-fill',
              item.status === 'paused' && 'is-paused',
              percent === null && item.totalBytes === 0 && 'is-indeterminate',
            ]
              .filter(Boolean)
              .join(' ')}
            style={percent !== null ? { width: `${percent}%` } : undefined}
          />
        </div>
      ) : null}

      {item.kind === 'zip' && item.status !== 'done' ? (
        <p className="transfer-note">{t('files.transfers.note.zip')}</p>
      ) : null}
      {item.kind === 'upload' && (item.status === 'failed' || item.status === 'interrupted') ? (
        <p className="transfer-note">{t('files.transfers.note.uploadRestart')}</p>
      ) : null}

      {showNote && failure ? (
        <p className="transfer-note is-failure">
          <strong>{failure.title}.</strong> {failure.text}
        </p>
      ) : null}
      {showNote && !failure && item.status === 'paused' && item.resumable ? (
        <p className="transfer-note">
          {t('files.transfers.note.resume', { offset: formatBytes(item.transferredBytes) })}
        </p>
      ) : null}
      {showNote && !failure && item.notice === 'browser_download' ? (
        <p className="transfer-note">{t('files.transfers.note.fallback')}</p>
      ) : null}
      {showNote && !failure && item.notice === 'range_reset' ? (
        <p className="transfer-note">{t('files.transfers.note.rangeReset')}</p>
      ) : null}
      {showNote && !failure && item.notice === 'range_expired' ? (
        <p className="transfer-note">{t('files.transfers.note.rangeExpired')}</p>
      ) : null}
      {showNote && !failure && item.notice === 'canceled' ? (
        <p className="transfer-note">{t('files.transfers.note.canceled')}</p>
      ) : null}
      {item.waiting ? (
        <p className="transfer-note">
          {t('files.transfers.waiting', {
            seconds: Math.max(1, Math.round((item.retryWaitMs ?? 1000) / 1000)),
          })}
        </p>
      ) : null}

      <div className="transfer-actions">
        {item.status === 'active' && item.kind === 'download' && item.resumable && !item.fallback ? (
          <Button icon="pause" onClick={() => onPause(item.id)}>
            {t('files.transfers.pause')}
          </Button>
        ) : null}
        {item.status === 'paused' ? (
          <Button variant="primary" icon="play" onClick={() => onResume(item.id)}>
            {t('files.transfers.resume')}
          </Button>
        ) : null}
        {item.status === 'active' || item.status === 'paused' || item.status === 'queued' ? (
          <Button variant="danger" onClick={() => onCancel(item.id)}>
            {t('files.transfers.cancel')}
          </Button>
        ) : null}
        {(item.status === 'failed' || item.status === 'interrupted') && item.errorCode === 'file_exists' && item.kind === 'upload' ? (
          <>
            <Button variant="primary" onClick={() => onOverwriteRetry(item.id)}>
              {t('files.transfers.overwriteRetry')}
            </Button>
            <Button variant="danger" onClick={() => onRemove(item.id)}>
              {t('files.transfers.skip')}
            </Button>
          </>
        ) : null}
        {(item.status === 'failed' || item.status === 'interrupted') && item.errorCode !== 'file_exists' ? (
          <>
            <Button
              variant={item.kind === 'download' && item.resumable ? 'primary' : 'secondary'}
              icon="refresh"
              onClick={() => onRetry(item.id)}
            >
              {item.kind === 'download' && item.resumable
                ? t('files.transfers.resume')
                : t('files.transfers.startAgain')}
            </Button>
            <Button variant="danger" onClick={() => onRemove(item.id)}>
              {t('files.transfers.remove')}
            </Button>
          </>
        ) : null}
        {item.status === 'done' ? (
          <>
            {item.kind === 'upload' && item.directory ? (
              <Button onClick={() => onOpenFolder(item.directory)}>
                {t('files.transfers.openFolder')}
              </Button>
            ) : null}
            <Button variant="danger" onClick={() => onRemove(item.id)}>
              {t('files.transfers.remove')}
            </Button>
          </>
        ) : null}
      </div>
    </li>
  );
}
