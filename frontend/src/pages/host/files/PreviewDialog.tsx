import { useEffect, useState } from 'react';
import { getSftpPreview } from '../../../api/endpoints';
import type { SftpEntry, SftpPreview } from '../../../api/types';
import { Button } from '../../../components/Button';
import { Dialog, DialogNotice } from '../../../components/Dialog';
import { Spinner } from '../../../components/Spinner';
import { errorCopy, type ErrorCopy } from '../../../i18n/errors';
import { useI18n } from '../../../i18n/I18nProvider';
import { formatBytes, formatFileTimeLong } from '../../../lib/sftp';

interface PreviewDialogProps {
  hostId: number;
  entry: SftpEntry;
  onClose: () => void;
  onDownload: () => void;
  onFailure?: (error: unknown) => void;
}

const TEXT_EXTENSIONS = /\.(html?|xhtml|svg|xml)$/i;

/**
 * Read-only preview dialog. The manifest decides the `kind`:
 * - `text`: rendered as React text inside `<pre>`; HTML/SVG are never parsed
 *   or executed (no innerHTML/dangerouslySetInnerHTML/srcdoc anywhere).
 * - `image`: a same-origin `<img>` pointing at the manifest's `content_url`
 *   (served with `default-src 'none'; sandbox` + nosniff).
 * - `pdf`: a sandboxed same-origin `<iframe src>`; the response CSP forbids
 *   scripts and external loads.
 * - non-previewable: an explanation and a download action.
 * File contents are fetched on demand and never stored.
 */
export function PreviewDialog({ hostId, entry, onClose, onDownload, onFailure }: PreviewDialogProps) {
  const { t, lang } = useI18n();
  const [preview, setPreview] = useState<SftpPreview | null>(null);
  const [failure, setFailure] = useState<ErrorCopy | null>(null);

  useEffect(() => {
    let active = true;
    setPreview(null);
    setFailure(null);
    getSftpPreview(hostId, entry.path)
      .then((result) => {
        if (active) setPreview(result);
      })
      .catch((error: unknown) => {
        if (!active) return;
        setFailure(errorCopy(error, t, lang));
        onFailure?.(error);
      });
    return () => {
      active = false;
    };
    // The dialog is re-mounted per entry; hostId/entry are stable for its life.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hostId, entry.path]);

  const isHtmlOrSvg = TEXT_EXTENSIONS.test(entry.name);
  const actions = (
    <>
      <Button icon="download" onClick={onDownload}>
        {t('files.preview.download')}
      </Button>
      <Button onClick={onClose}>{t('files.dialog.close')}</Button>
    </>
  );

  return (
    <Dialog
      title={t('files.preview.title', { name: entry.name })}
      onClose={onClose}
      size="wide"
      actions={actions}
    >
      {failure ? (
        <DialogNotice tone="danger" icon="warn" title={failure.title}>
          {failure.text}
        </DialogNotice>
      ) : !preview ? (
        <div className="files-preview-loading" role="status">
          <Spinner size={16} />
          <span>{t('files.preview.loading')}</span>
        </div>
      ) : (
        <div className="files-preview">
          <p className="files-preview-meta">
            <span>{t(`files.preview.kind.${preview.kind}`)}</span>
            <span aria-hidden="true">·</span>
            <span>{formatBytes(preview.size)}</span>
            <span aria-hidden="true">·</span>
            <span>{formatFileTimeLong(preview.modified_at, lang)}</span>
          </p>

          {preview.kind === 'text' && preview.previewable ? (
            <>
              {isHtmlOrSvg ? (
                <p className="files-preview-note">{t('files.preview.htmlNote')}</p>
              ) : null}
              <pre
                className="files-preview-text"
                aria-label={t('files.preview.textLabel')}
                tabIndex={0}
              >
                {preview.text ?? ''}
              </pre>
              {preview.truncated ? (
                <DialogNotice tone="warn" icon="info">
                  {t('files.preview.truncated')}
                </DialogNotice>
              ) : null}
            </>
          ) : preview.kind === 'image' && preview.previewable && preview.content_url ? (
            <img
              className="files-preview-image"
              src={preview.content_url}
              alt={t('files.preview.imageAlt', { name: preview.name })}
            />
          ) : preview.kind === 'pdf' && preview.previewable && preview.content_url ? (
            <>
              <iframe
                className="files-preview-frame"
                src={preview.content_url}
                title={t('files.preview.pdfLabel', { name: preview.name })}
              />
              <p className="files-preview-note">{t('files.preview.pdfNote')}</p>
            </>
          ) : (
            <>
              <DialogNotice tone="warn" icon="info" title={t('files.preview.unavailable')}>
                {reasonText(preview.reason, t)}
              </DialogNotice>
              <p className="files-preview-note">{t('files.preview.binaryHint')}</p>
            </>
          )}
        </div>
      )}
    </Dialog>
  );
}

type Translate = ReturnType<typeof useI18n>['t'];

function reasonText(reason: string | undefined, t: Translate): string {
  switch (reason) {
    case 'too_large':
      return t('files.preview.reason.too_large');
    case 'binary':
      return t('files.preview.reason.binary');
    case 'not_text':
      return t('files.preview.reason.not_text');
    default:
      return t('files.preview.reason.unknown');
  }
}
