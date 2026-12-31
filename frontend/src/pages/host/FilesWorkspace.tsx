import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  chmodSftp,
  copySftp,
  deleteSftp,
  listSftpDirectory,
  mkdirSftp,
  moveSftp,
  renameSftp,
} from '../../api/endpoints';
import type { Host, SftpEntry, SftpListResponse } from '../../api/types';
import { Button } from '../../components/Button';
import { Icon } from '../../components/Icon';
import { IconButton } from '../../components/IconButton';
import { Link } from '../../components/Link';
import { useI18n } from '../../i18n/I18nProvider';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { cx } from '../../lib/cx';
import {
  formatBytes,
  formatFileTime,
  formatFileTimeLong,
  formatMode,
  joinRemotePath,
  parentRemotePath,
  pathCrumbs,
  sortEntries,
  type FileSortKey,
  type SortDirection,
} from '../../lib/sftp';
import {
  filesFromDataTransferFiles,
  filesFromDrop,
  filesFromPicker,
  filesFromRelativePaths,
  requiredDirectories,
  type PendingUpload,
} from '../../lib/sftpUpload';
import { ViewState } from '../ViewState';
import {
  FileChmodDialog,
  FileDeleteDialog,
  FileNameDialog,
  FileTransferDialog,
} from './files/FileActionDialogs';
import { PreviewDialog } from './files/PreviewDialog';
import { TransfersPanel } from './files/TransfersPanel';
import { useFileTransfers } from './files/useFileTransfers';
import { Skeleton } from '../../components/Skeleton';

type SideTab = 'details' | 'transfers';

type ActionDialog =
  | { kind: 'mkdir' }
  | { kind: 'rename'; entry: SftpEntry }
  | { kind: 'copy'; entry: SftpEntry }
  | { kind: 'move'; entry: SftpEntry }
  | { kind: 'delete'; entries: SftpEntry[] }
  | { kind: 'chmod'; entry: SftpEntry };

/** The open row menu: which entry, plus the trigger's viewport rect. */
interface RowMenuState {
  path: string;
  top: number;
  left: number;
}

const EMPTY_LIST: SftpListResponse = {
  path: '',
  parent: '/',
  home: '',
  entries: [],
  truncated: false,
};

/**
 * The Files (SFTP) view for one host: browse the remote directory, select
 * rows, run the F4 operations, upload, download, preview, and manage the
 * client-driven transfer queue. The API is stateless: every operation and
 * every directory listing opens its own connection, so the view refetches
 * after a mutation.
 */
export function FilesWorkspace({ host }: { host: Host }) {
  const { t, lang } = useI18n();
  const [path, setPath] = useState('');
  const [listing, setListing] = useState<SftpListResponse>(EMPTY_LIST);
  const [loadState, setLoadState] = useState<'loading' | 'ready' | 'error'>('loading');
  const [loadError, setLoadError] = useState<ErrorCopy | null>(null);
  const [loadFailure, setLoadFailure] = useState<unknown>(null);
  const [selection, setSelection] = useState<Set<string>>(new Set());
  const [sortKey, setSortKey] = useState<FileSortKey>('name');
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');
  const [sideTab, setSideTab] = useState<SideTab>('details');
  const [dialog, setDialog] = useState<ActionDialog | null>(null);
  const [previewEntry, setPreviewEntry] = useState<SftpEntry | null>(null);
  const [rowMenu, setRowMenu] = useState<RowMenuState | null>(null);
  const [actionError, setActionError] = useState<ErrorCopy | null>(null);
  const [uploadError, setUploadError] = useState<ErrorCopy | null>(null);
  const [dragging, setDragging] = useState(false);
  const [homePath, setHomePath] = useState('');
  const [isUploadingFolder, setIsUploadingFolder] = useState(false);
  const folderInputRef = useRef<HTMLInputElement>(null);

  const fileInputRef = useRef<HTMLInputElement>(null);
  const dropDepth = useRef(0);
  const hostId = host.id;

  const transfers = useFileTransfers(hostId);
  const {
    items: transfersItems,
    enqueue,
    pause,
    resume,
    cancel,
    retry,
    overwriteAndRetry,
    remove,
  } = transfers;

  // Translate looksups live behind a ref so switching the interface language
  // does not re-create `load` (which would reset the current folder).
  const translateRef = useRef({ t, lang });
  translateRef.current = { t, lang };

  const load = useCallback(
    async (targetPath: string, signal?: AbortSignal) => {
      setLoadState('loading');
      setLoadError(null);
      setLoadFailure(null);
      try {
        const result = await listSftpDirectory(hostId, targetPath === '' ? undefined : targetPath);
        if (signal?.aborted) return;
        setListing(result);
        setLoadState('ready');
        setPath(result.path);
        setHomePath(result.home);
        failedTargetRef.current = null;
      } catch (error) {
        if (signal?.aborted) return;
        if (error instanceof DOMException && error.name === 'AbortError') return;
        setLoadState('error');
        // Keep the last successful listing and path in place (the table is
        // replaced by the error state), and remember which folder failed so
        // Retry asks for the same one again.
        failedTargetRef.current = targetPath;
        const { t: translate, lang: language } = translateRef.current;
        setLoadError(errorCopy(error, translate, language));
        setLoadFailure(error);
        // A failed navigation still leaves the previous listing visible so the
        // breadcrumbs stay usable; the error state explains the failure.
      }
    },
    [hostId],
  );

  // Initial load: omit `path` to ask for the host's home directory. Also
  // reloads when the host changes, resetting all per-host view state.
  useEffect(() => {
    const controller = new AbortController();
    setSelection(new Set());
    setDialog(null);
    setPreviewEntry(null);
    setRowMenu(null);
    setActionError(null);
    setUploadError(null);
    setSideTab('details');
    setListing(EMPTY_LIST);
    setPath('');
    setHomePath('');
    void load('', controller.signal);
    return () => controller.abort();
  }, [hostId, load]);

  // Refresh after a mutation: re-list the current folder and re-read the
  // selection so renamed/deleted entries drop out.
  const refreshAfterMutation = useCallback(
    async (nextPath?: string) => {
      const target = nextPath ?? listing.path;
      await load(target);
    },
    [listing.path, load],
  );

  const failedTargetRef = useRef<string | null>(null);

  const reload = useCallback(() => {
    void load(failedTargetRef.current ?? path);
  }, [load, path]);

  const entries = useMemo(() => {
    // The API already returns entries sorted by name ascending; keep that
    // exact order (byte order, not locale collation) for the default sort.
    if (sortKey === 'name' && sortDirection === 'asc') return listing.entries;
    return sortEntries(listing.entries, sortKey, sortDirection);
  }, [listing.entries, sortKey, sortDirection]);

  const selectedEntries = useMemo(
    () => listing.entries.filter((entry) => selection.has(entry.path)),
    [listing.entries, selection],
  );

  // Selection is keyed by path; prune entries that disappeared after a refresh.
  useEffect(() => {
    if (listing.entries.length === 0) {
      if (selection.size > 0) setSelection(new Set());
      return;
    }
    const available = new Set(listing.entries.map((entry) => entry.path));
    let changed = false;
    const next = new Set<string>();
    for (const selected of selection) {
      if (available.has(selected)) next.add(selected);
      else changed = true;
    }
    if (changed) setSelection(next);
  }, [listing.entries, selection]);

  const someSelected = selection.size > 0;
  const allSelected = listing.entries.length > 0 && selection.size === listing.entries.length;
  const singleEntry = selectedEntries.length === 1 ? selectedEntries[0] : null;
  const multiSelected = selectedEntries.length > 1;

  const toggleEntry = useCallback((entryPath: string) => {
    setSelection((current) => {
      const next = new Set(current);
      if (next.has(entryPath)) next.delete(entryPath);
      else next.add(entryPath);
      return next;
    });
  }, []);

  const toggleAll = useCallback(() => {
    setSelection((current) => {
      if (current.size === listing.entries.length) return new Set();
      void current;
      return new Set(listing.entries.map((entry) => entry.path));
    });
  }, [listing.entries]);

  const clearSelection = useCallback(() => setSelection(new Set()), []);

  const openEntry = useCallback(
    (entry: SftpEntry) => {
      if (entry.type === 'directory') {
        setSelection(new Set());
        void load(entry.path);
      } else {
        setPreviewEntry(entry);
      }
    },
    [load],
  );

  const goHome = useCallback(() => {
    if (homePath) void load(homePath);
  }, [homePath, load]);

  const runMutation = useCallback(
    async <T,>(action: () => Promise<T>, closeDialog = true): Promise<T> => {
      setActionError(null);
      const result = await action();
      if (closeDialog) setDialog(null);
      // Re-list and re-read; the caller may pass a new directory to open.
      await refreshAfterMutation();
      return result;
    },
    [refreshAfterMutation],
  );

  // ----- Upload -----------------------------------------------------------

  const startUpload = useCallback(
    async (uploads: PendingUpload[]) => {
      setUploadError(null);
      if (uploads.length === 0) return;
      if (!listing.path) {
        setUploadError(errorCopy(new Error('No folder open'), t, lang));
        return;
      }
      // Folder uploads need their directories first. `mkdir` on an existing
      // directory returns 409 file_exists, which means the directory is
      // already there and is treated as success.
      const directories = requiredDirectories(uploads);
      if (directories.length > 0) {
        setIsUploadingFolder(true);
        try {
          for (const parts of directories) {
            const directoryPath = joinRemotePath(listing.path, parts.join('/'));
            try {
              await mkdirSftp(hostId, directoryPath);
            } catch (error) {
              // An existing directory is not a failure for a folder upload.
              if (error instanceof Error && 'code' in error && (error as { code?: string }).code === 'file_exists') {
                continue;
              }
              throw error;
            }
          }
        } catch (error) {
          setIsUploadingFolder(false);
          setUploadError(errorCopy(error, t, lang));
          return;
        }
        setIsUploadingFolder(false);
      }

      const requests = uploads.map((upload) => ({
        kind: 'upload' as const,
        name: upload.name,
        directory: upload.relativeDirs.length
          ? joinRemotePath(listing.path, upload.relativeDirs.join('/'))
          : listing.path,
        targetPath: joinRemotePath(
          upload.relativeDirs.length
            ? joinRemotePath(listing.path, upload.relativeDirs.join('/'))
            : listing.path,
          upload.file.name,
        ),
        file: upload.file,
      }));
      const ids = enqueue(requests);
      setSideTab('transfers');
      if (ids.length > 0) {
        // Open the transfers tab so the new queue is visible.
        setActionError(null);
      }
    },
    [enqueue, hostId, lang, listing.path, t],
  );

  const handleFilesPicked = useCallback(
    async (files: FileList | null) => {
      if (!files) return;
      const uploads = filesFromPicker(Array.from(files));
      await startUpload(uploads);
    },
    [startUpload],
  );

  const handleFolderPicked = useCallback(
    async (files: FileList | null) => {
      if (!files) return;
      const uploads = filesFromRelativePaths(Array.from(files));
      await startUpload(uploads);
    },
    [startUpload],
  );

  const handleDrop = useCallback(
    async (dataTransfer: DataTransfer) => {
      setUploadError(null);
      const fromEntries = await filesFromDrop(dataTransfer);
      const uploads = fromEntries ?? filesFromDataTransferFiles(dataTransfer);
      await startUpload(uploads);
    },
    [startUpload],
  );

  // ----- Download ---------------------------------------------------------

  const downloadEntries = useCallback(
    (targets: SftpEntry[]) => {
      if (targets.length === 0) return;
      if (targets.length === 1) {
        const entry = targets[0];
        if (!entry) return;
        // A folder is only downloadable as a streamed zip (API.md §5C.6).
        if (entry.type === 'directory') enqueue([{ kind: 'zip', paths: [entry.path] }]);
        else enqueue([{ kind: 'download', path: entry.path }]);
      } else {
        enqueue([{ kind: 'zip', paths: targets.map((entry) => entry.path) }]);
      }
      setSideTab('transfers');
    },
    [enqueue],
  );

  // ----- Row menu actions -------------------------------------------------

  const openRename = useCallback((entry: SftpEntry) => {
    setRowMenu(null);
    setDialog({ kind: 'rename', entry });
  }, []);
  const openCopy = useCallback((entry: SftpEntry) => {
    setRowMenu(null);
    setDialog({ kind: 'copy', entry });
  }, []);
  const openMove = useCallback((entry: SftpEntry) => {
    setRowMenu(null);
    setDialog({ kind: 'move', entry });
  }, []);
  const openDelete = useCallback((entry: SftpEntry) => {
    setRowMenu(null);
    setDialog({ kind: 'delete', entries: [entry] });
  }, []);
  const openChmod = useCallback((entry: SftpEntry) => {
    setRowMenu(null);
    setDialog({ kind: 'chmod', entry });
  }, []);

  // Close a row menu on outside click / Escape.
  useEffect(() => {
    if (!rowMenu) return;
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as HTMLElement | null;
      if (target && target.closest('.files-row-menu') !== null) return;
      if (target && target.closest('[data-files-row-menu-trigger]') !== null) return;
      setRowMenu(null);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setRowMenu(null);
    };
    const onScrollOrResize = () => setRowMenu(null);
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    window.addEventListener('resize', onScrollOrResize);
    window.addEventListener('scroll', onScrollOrResize, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('resize', onScrollOrResize);
      window.removeEventListener('scroll', onScrollOrResize, true);
    };
  }, [rowMenu]);

  // An upload that finishes adds a file to the folder on the host; re-list so
  // the table reflects it. Each completed upload triggers one refresh.
  const seenDoneUploads = useRef(new Set<string>());
  useEffect(() => {
    const doneUploads = transfersItems.filter(
      (item) => item.kind === 'upload' && item.status === 'done',
    );
    const fresh = doneUploads.filter((item) => !seenDoneUploads.current.has(item.id));
    for (const item of doneUploads) seenDoneUploads.current.add(item.id);
    if (fresh.length > 0) void load(listing.path);
    // Only react to upload completion, not to every progress tick.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [transfersItems]);

  const crumbs = useMemo(() => pathCrumbs(host.name, listing.path), [host.name, listing.path]);

  const toggleSort = (key: FileSortKey) => {
    if (sortKey === key) {
      setSortDirection((direction) => (direction === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortKey(key);
      setSortDirection(key === 'name' ? 'asc' : 'desc');
    }
  };

  // ----- Render -----------------------------------------------------------

  const loadErrorCode =
    loadFailure instanceof Error && 'code' in loadFailure
      ? (loadFailure as { code?: string }).code
      : undefined;
  const homeKeyNotice = loadErrorCode === 'host_key_unverified' || loadErrorCode === 'host_key_mismatch';

  return (
    <div className="files-view">
      <div className="view-toolbar">
        <nav className="files-crumbs" aria-label={t('files.crumbs.label')}>
          {crumbs.map((crumb, index) => (
            <span key={crumb.path} className="files-crumb-wrap">
              {index > 0 ? <span className="files-crumb-sep">/</span> : null}
              <button
                type="button"
                className={cx('files-crumb', index === crumbs.length - 1 && 'is-current')}
                onClick={() => {
                  setSelection(new Set());
                  void load(crumb.path);
                }}
                aria-current={index === crumbs.length - 1 ? 'location' : undefined}
              >
                {crumb.label}
              </button>
            </span>
          ))}
        </nav>
        <div className="toolbar-actions">
          {someSelected ? (
            <span className="files-selected-count" role="status">
              {t('files.selected', { count: selectedEntries.length })}
              <button type="button" className="files-selected-clear" onClick={clearSelection}>
                {t('files.selection.clear')}
              </button>
            </span>
          ) : null}
          {homePath && listing.path !== homePath ? (
            <IconButton icon="home" label={t('files.toolbar.home')} onClick={goHome} />
          ) : null}
          <IconButton icon="refresh" label={t('files.refresh')} onClick={reload} />
          <Button icon="folder-plus" onClick={() => setDialog({ kind: 'mkdir' })} disabled={!listing.path}>
            {t('files.toolbar.newFolder')}
          </Button>
          <Button
            icon="download"
            onClick={() => downloadEntries(selectedEntries)}
            disabled={
              selectedEntries.length < 2 &&
              !(singleEntry && singleEntry.type === 'directory')
            }
          >
            {t('files.toolbar.zip')}
          </Button>
          <Button
            icon="folder-open"
            onClick={() => folderInputRef.current?.click()}
            disabled={isUploadingFolder}
          >
            {t('files.toolbar.uploadFolder')}
          </Button>
          <Button
            variant="primary"
            icon="upload"
            onClick={() => fileInputRef.current?.click()}
            disabled={isUploadingFolder}
          >
            {t('files.toolbar.upload')}
          </Button>
        </div>
      </div>

      <input
        ref={fileInputRef}
        className="visually-hidden"
        type="file"
        multiple
        aria-label={t('files.toolbar.upload')}
        onChange={(event) => {
          void handleFilesPicked(event.target.files);
          event.target.value = '';
        }}
      />
      <input
        ref={folderInputRef}
        className="visually-hidden"
        type="file"
        multiple
        aria-label={t('files.toolbar.uploadFolder')}
        // webkitdirectory is not in the DOM typings on the input element.
        {...({ webkitdirectory: '', directory: '' } as Record<string, string>)}
        onChange={(event) => {
          void handleFolderPicked(event.target.files);
          event.target.value = '';
        }}
      />

      {actionError ? (
        <div className="notice is-danger" role="alert">
          <Icon name="warn" />
          <div className="notice-copy">
            <p className="notice-title">{actionError.title}</p>
            <p className="notice-text">{actionError.text}</p>
          </div>
        </div>
      ) : null}
      {uploadError ? (
        <div className="notice is-danger" role="alert">
          <Icon name="warn" />
          <div className="notice-copy">
            <p className="notice-title">{uploadError.title}</p>
            <p className="notice-text">{uploadError.text}</p>
          </div>
        </div>
      ) : null}
      {isUploadingFolder ? (
        <p className="files-toolbar-note" role="status">
          {t('files.transfers.badge.uploading')}…
        </p>
      ) : null}
      {transfers.hostChangedNotice ? (
        <div className="notice is-warn" role="status">
          <Icon name="info" />
          <div className="notice-copy">
            <p className="notice-text">{t('files.transfers.hostChanged')}</p>
          </div>
          <IconButton
            icon="x"
            label={t('common.close')}
            onClick={transfers.dismissHostChanged}
          />
        </div>
      ) : null}

      <div className="files-layout">
        <div
          className={cx('data-panel', 'files-panel', 'files-dropzone', dragging && 'is-dragging')}
          data-drop-label={t('files.drop.title', { path: listing.path || '~' })}
          onDragEnter={(event) => {
            if (!event.dataTransfer?.types?.includes('Files')) return;
            event.preventDefault();
            dropDepth.current += 1;
            setDragging(true);
          }}
          onDragOver={(event) => {
            if (!event.dataTransfer?.types?.includes('Files')) return;
            event.preventDefault();
            event.dataTransfer.dropEffect = 'copy';
          }}
          onDragLeave={(event) => {
            event.preventDefault();
            dropDepth.current = Math.max(0, dropDepth.current - 1);
            if (dropDepth.current === 0) setDragging(false);
          }}
          onDrop={(event) => {
            event.preventDefault();
            dropDepth.current = 0;
            setDragging(false);
            if (event.dataTransfer) void handleDrop(event.dataTransfer);
          }}
        >
          {loadError && loadFailure && homeKeyNotice ? (
            <HostKeyNotice code={loadErrorCode} />
          ) : loadState === 'error' && loadError ? (
            <ViewState
              icon="folder"
              tone="danger"
              title={loadError.title}
              text={loadError.text}
              actions={
                <>
                  <Button variant="primary" onClick={reload}>
                    {t('common.retry')}
                  </Button>
                  {homePath ? (
                    <Button onClick={goHome}>{t('files.toolbar.home')}</Button>
                  ) : null}
                </>
              }
            />
          ) : loadState === 'loading' && listing.path === '' ? (
            <Skeleton
              tone="files"
              label={t('files.loading')}
              rows={6}
              columns={4}
              className="files-skeleton"
            />
          ) : listing.entries.length === 0 ? (
            <EmptyFolder
              path={listing.path}
              hostName={host.name}
              onUpload={() => fileInputRef.current?.click()}
              onNewFolder={() => setDialog({ kind: 'mkdir' })}
            />
          ) : (
            <>
              {listing.truncated ? (
                <div className="notice is-warn" role="status">
                  <Icon name="info" />
                  <div className="notice-copy">
                    <p className="notice-text">
                      {t('files.truncated', { count: listing.entries.length })}
                    </p>
                  </div>
                </div>
              ) : null}
              <FileTable
                hostName={host.name}
                path={listing.path}
                entries={entries}
                selection={selection}
                allSelected={allSelected}
                someSelected={someSelected}
                sortKey={sortKey}
                sortDirection={sortDirection}
                onToggleSort={toggleSort}
                onToggleAll={toggleAll}
                onToggleEntry={toggleEntry}
                onSelectEntry={(entryPath, additive) => {
                  if (additive) {
                    toggleEntry(entryPath);
                    return;
                  }
                  setSelection((current) =>
                    current.size === 1 && current.has(entryPath)
                      ? new Set()
                      : new Set([entryPath]),
                  );
                }}
                onOpenEntry={openEntry}
                onOpenRowMenu={(entry, trigger) => {
                  const rect = trigger.getBoundingClientRect();
                  const width = 184;
                  const height = 250;
                  const left = Math.max(8, Math.min(rect.right - width, window.innerWidth - width - 8));
                  const top =
                    rect.bottom + 4 + height > window.innerHeight
                      ? Math.max(8, rect.top - height - 4)
                      : rect.bottom + 4;
                  setRowMenu((current) =>
                    current?.path === entry.path ? null : { path: entry.path, top, left },
                  );
                }}
                rowMenuPath={rowMenu?.path ?? null}
                onPreview={(entry) => setPreviewEntry(entry)}
              />
            </>
          )}
        </div>

        <aside className="side-panel files-side" aria-label={t('files.side.label')}>
          <div className="sftp-tabs" role="tablist" aria-label={t('files.side.tabs')}>
            <button
              type="button"
              role="tab"
              id="sftp-tab-details"
              aria-selected={sideTab === 'details'}
              aria-controls="sftp-pane-details"
              className="sftp-tab"
              onClick={() => setSideTab('details')}
            >
              {t('files.side.details')}
            </button>
            <button
              type="button"
              role="tab"
              id="sftp-tab-transfers"
              aria-selected={sideTab === 'transfers'}
              aria-controls="sftp-pane-transfers"
              className="sftp-tab"
              onClick={() => setSideTab('transfers')}
            >
              {t('files.side.transfers')}
              {transfersItems.length > 0 ? (
                <span className="sftp-tab-count">{transfersItems.length}</span>
              ) : null}
            </button>
          </div>

          <div
            className="sftp-pane"
            id="sftp-pane-details"
            role="tabpanel"
            aria-labelledby="sftp-tab-details"
            hidden={sideTab !== 'details'}
          >
            {selectedEntries.length === 0 ? (
              <div className="sftp-empty">
                <p className="sftp-empty-title">{t('files.detail.empty.title')}</p>
                <p>{t('files.detail.empty.text')}</p>
              </div>
            ) : multiSelected ? (
              <MultiDetails
                entries={selectedEntries}
                onDownload={() => downloadEntries(selectedEntries)}
                onDelete={() => setDialog({ kind: 'delete', entries: selectedEntries })}
                onClear={clearSelection}
              />
            ) : singleEntry ? (
              <SingleDetails
                entry={singleEntry}
                onPreview={() => setPreviewEntry(singleEntry)}
                onDownload={() => downloadEntries([singleEntry])}
                onRename={() => setDialog({ kind: 'rename', entry: singleEntry })}
                onCopy={() => setDialog({ kind: 'copy', entry: singleEntry })}
                onMove={() => setDialog({ kind: 'move', entry: singleEntry })}
                onChmod={() => setDialog({ kind: 'chmod', entry: singleEntry })}
                onDelete={() => setDialog({ kind: 'delete', entries: [singleEntry] })}
              />
            ) : null}
          </div>

          <div
            className="sftp-pane"
            id="sftp-pane-transfers"
            role="tabpanel"
            aria-labelledby="sftp-tab-transfers"
            hidden={sideTab !== 'transfers'}
          >
            <TransfersPanel
              items={transfersItems}
              onPause={pause}
              onResume={resume}
              onCancel={cancel}
              onRetry={retry}
              onOverwriteRetry={overwriteAndRetry}
              onRemove={remove}
              onClearCompleted={transfers.clearCompleted}
              onOpenFolder={(directory) => {
                setSideTab('details');
                void load(directory);
              }}
            />
          </div>
        </aside>
      </div>

      {rowMenu
        ? (() => {
            const entry = entries.find((item) => item.path === rowMenu.path);
            if (!entry) return null;
            return (
              <div
                className="files-row-menu"
                role="menu"
                aria-label={entry.name}
                style={{ top: rowMenu.top, left: rowMenu.left }}
              >
                <RowMenuItems
                  entry={entry}
                  onRename={() => openRename(entry)}
                  onPreview={() => {
                    setRowMenu(null);
                    setPreviewEntry(entry);
                  }}
                  onDownload={() => {
                    setRowMenu(null);
                    downloadEntries([entry]);
                  }}
                  onCopy={() => openCopy(entry)}
                  onMove={() => openMove(entry)}
                  onDelete={() => openDelete(entry)}
                  onChmod={() => openChmod(entry)}
                />
              </div>
            );
          })()
        : null}

      {dialog?.kind === 'mkdir' ? (
        <FileNameDialog
          mode="mkdir"
          directory={listing.path}
          onClose={() => setDialog(null)}
          onSubmit={async (name) => {
            await runMutation(() => mkdirSftp(hostId, joinRemotePath(listing.path, name)));
          }}
        />
      ) : null}
      {dialog?.kind === 'rename' ? (
        <FileNameDialog
          mode="rename"
          directory={listing.path}
          entry={dialog.entry}
          onClose={() => setDialog(null)}
          onSubmit={async (name) => {
            const result = await runMutation(() => renameSftp(hostId, dialog.entry.path, name));
            if (result?.path) setSelection(new Set([result.path]));
          }}
        />
      ) : null}
      {dialog?.kind === 'copy' ? (
        <FileTransferDialog
          mode="copy"
          entry={dialog.entry}
          onClose={() => setDialog(null)}
          onSubmit={async (destination, recursive) => {
            const result = await runMutation(() =>
              copySftp(hostId, dialog.entry.path, destination, recursive),
            );
            if (result?.path) setSelection(new Set([result.path]));
          }}
        />
      ) : null}
      {dialog?.kind === 'move' ? (
        <FileTransferDialog
          mode="move"
          entry={dialog.entry}
          onClose={() => setDialog(null)}
          onSubmit={async (destination) => {
            const result = await runMutation(() =>
              moveSftp(hostId, dialog.entry.path, destination),
            );
            if (result?.path) setSelection(new Set([result.path]));
          }}
        />
      ) : null}
      {dialog?.kind === 'delete' ? (
        <FileDeleteDialog
          entries={dialog.entries}
          onClose={() => setDialog(null)}
          onSubmit={async (targets, recursive) => {
            await runMutation(async () => {
              await deleteSftp(hostId, targets.map((entry) => entry.path), recursive);
              setSelection(new Set());
            });
          }}
        />
      ) : null}
      {dialog?.kind === 'chmod' ? (
        <FileChmodDialog
          entry={dialog.entry}
          onClose={() => setDialog(null)}
          onSubmit={async (mode) => {
            await runMutation(() => chmodSftp(hostId, dialog.entry.path, mode));
          }}
        />
      ) : null}
      {previewEntry ? (
        <PreviewDialog
          hostId={hostId}
          entry={previewEntry}
          onClose={() => setPreviewEntry(null)}
          onDownload={() => {
            downloadEntries([previewEntry]);
            setPreviewEntry(null);
          }}
        />
      ) : null}
    </div>
  );
}

function HostKeyNotice({ code }: { code: string | undefined }) {
  const { t } = useI18n();
  const mismatch = code === 'host_key_mismatch';
  return (
    <ViewState
      icon={mismatch ? 'warn' : 'lock'}
      tone="danger"
      title={mismatch ? t('files.hostkey.mismatch.title') : t('files.hostkey.unverified.title')}
      text={mismatch ? t('files.hostkey.mismatch.text') : t('files.hostkey.unverified.text')}
      actions={
        <Link to="/servers" className="button button-primary">
          {t('files.hostkey.openServers')}
        </Link>
      }
    />
  );
}

function EmptyFolder({
  path,
  hostName,
  onUpload,
  onNewFolder,
}: {
  path: string;
  hostName: string;
  onUpload: () => void;
  onNewFolder: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="files-empty">
      <span className="files-empty-mark" aria-hidden="true">
        <Icon name="folder" />
      </span>
      <h3 className="files-empty-title">{t('files.empty.title')}</h3>
      <p className="files-empty-text">
        {t('files.empty.text', { path })} <span className="visually-hidden">{hostName}</span>
      </p>
      <div className="files-empty-actions">
        <Button variant="primary" icon="upload" onClick={onUpload}>
          {t('files.toolbar.upload')}
        </Button>
        <Button icon="folder-plus" onClick={onNewFolder}>
          {t('files.toolbar.newFolder')}
        </Button>
      </div>
    </div>
  );
}

interface FileTableProps {
  hostName: string;
  path: string;
  entries: SftpEntry[];
  selection: Set<string>;
  allSelected: boolean;
  someSelected: boolean;
  sortKey: FileSortKey;
  sortDirection: SortDirection;
  onToggleSort: (key: FileSortKey) => void;
  onToggleAll: () => void;
  onToggleEntry: (path: string) => void;
  onSelectEntry: (path: string, additive: boolean) => void;
  onOpenEntry: (entry: SftpEntry) => void;
  onOpenRowMenu: (entry: SftpEntry, trigger: HTMLElement) => void;
  rowMenuPath: string | null;
  onPreview: (entry: SftpEntry) => void;
}

function FileTable({
  hostName,
  path,
  entries,
  selection,
  allSelected,
  someSelected,
  sortKey,
  sortDirection,
  onToggleSort,
  onToggleAll,
  onToggleEntry,
  onSelectEntry,
  onOpenEntry,
  onOpenRowMenu,
  rowMenuPath,
  onPreview,
}: FileTableProps) {
  const { t, lang } = useI18n();
  const selectAllRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (selectAllRef.current) selectAllRef.current.indeterminate = someSelected && !allSelected;
  }, [someSelected, allSelected]);

  const sortButton = (key: FileSortKey, label: string) => {
    const active = sortKey === key;
    const direction = active ? sortDirection : 'asc';
    const nextLabel = t('files.sort.toggle', {
      column: label,
      direction: t(direction === 'asc' ? 'files.sort.asc' : 'files.sort.desc'),
    });
    return (
      <button
        type="button"
        className="files-sort-button"
        data-direction={active ? sortDirection : undefined}
        aria-label={nextLabel}
        onClick={() => onToggleSort(key)}
      >
        {label}
        {active ? <Icon name="chevron-down" /> : null}
      </button>
    );
  };

  return (
    <div className="table-scroll">
      <table className="files-table">
        <caption className="visually-hidden">
          {t('files.columns.label', { path, host: hostName })}
        </caption>
        <thead>
          <tr>
            <th scope="col" className="files-col-select">
              <input
                ref={selectAllRef}
                type="checkbox"
                className="files-check"
                aria-label={t('files.selectAll')}
                checked={allSelected}
                onChange={onToggleAll}
              />
            </th>
            <th scope="col">{sortButton('name', t('files.columns.name'))}</th>
            <th scope="col" className="files-col-size">
              {sortButton('size', t('files.columns.size'))}
            </th>
            <th scope="col" className="files-col-modified">
              {sortButton('modified', t('files.columns.modified'))}
            </th>
            <th scope="col" className="files-col-actions">
              {t('files.columns.actions')}
            </th>
          </tr>
        </thead>
        <tbody>
          {entries.map((entry) => {
            const selected = selection.has(entry.path);
            const isFolder = entry.type === 'directory';
            const menuOpen = rowMenuPath === entry.path;
            return (
              <tr
                key={entry.path}
                className={cx('files-row', selected && 'is-selected')}
                data-path={entry.path}
                onClick={(event) => {
                  const target = event.target as HTMLElement;
                  if (target.closest('button, input, a, [role="menu"]')) return;
                  onSelectEntry(entry.path, event.ctrlKey || event.metaKey || event.shiftKey);
                }}
                onDoubleClick={(event) => {
                  const target = event.target as HTMLElement;
                  if (target.closest('button, input, a, [role="menu"]')) return;
                  onOpenEntry(entry);
                }}
              >
                <td className="files-col-select">
                  <input
                    type="checkbox"
                    className="files-check"
                    aria-label={t('files.selectRow', { name: entry.name })}
                    checked={selected}
                    onChange={() => onToggleEntry(entry.path)}
                  />
                </td>
                <td className="files-cell-name">
                  <span className="files-name">
                    <Icon
                      name={isFolder ? 'folder' : entry.type === 'symlink' ? 'corner-up-left' : 'file'}
                      className={cx('files-icon', isFolder && 'is-folder')}
                    />
                    <button
                      type="button"
                      className="files-name-button"
                      title={entry.name}
                      onClick={() => {
                        if (isFolder) onOpenEntry(entry);
                        else onPreview(entry);
                      }}
                    >
                      <span className="files-name-text">{entry.name}</span>
                    </button>
                    {entry.link_target ? (
                      <span className="files-link-target">→ {entry.link_target}</span>
                    ) : null}
                  </span>
                </td>
                <td className="files-col-size">{isFolder ? '—' : formatBytes(entry.size)}</td>
                <td className="files-col-modified">
                  {formatFileTime(entry.modified_at, lang)}
                </td>
                <td className="files-col-actions">
                  <div className="files-row-menu-wrap">
                    <IconButton
                      icon="more-horizontal"
                      label={t('files.row.actions', { name: entry.name })}
                      className="files-row-action"
                      aria-haspopup="menu"
                      aria-expanded={menuOpen}
                      data-files-row-menu-trigger
                      onClick={(event) => {
                        event.stopPropagation();
                        onOpenRowMenu(entry, event.currentTarget);
                      }}
                    />
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function RowMenuItems({
  entry,
  onRename,
  onPreview,
  onDownload,
  onCopy,
  onMove,
  onDelete,
  onChmod,
}: {
  entry: SftpEntry;
  onRename: () => void;
  onPreview: () => void;
  onDownload: () => void;
  onCopy: () => void;
  onMove: () => void;
  onDelete: () => void;
  onChmod: () => void;
}) {
  const { t } = useI18n();
  const isFolder = entry.type === 'directory';
  return (
    <>
      {!isFolder ? (
        <button type="button" role="menuitem" className="files-row-menu-item" onClick={onPreview}>
          <Icon name="eye" />
          {t('files.action.preview')}
        </button>
      ) : null}
      {!isFolder ? (
        <button type="button" role="menuitem" className="files-row-menu-item" onClick={onDownload}>
          <Icon name="download" />
          {t('files.action.download')}
        </button>
      ) : null}
      <button type="button" role="menuitem" className="files-row-menu-item" onClick={onRename}>
        <Icon name="edit" />
        {t('files.action.rename')}
      </button>
      <button type="button" role="menuitem" className="files-row-menu-item" onClick={onCopy}>
        <Icon name="copy" />
        {t('files.action.copy')}
      </button>
      <button type="button" role="menuitem" className="files-row-menu-item" onClick={onMove}>
        <Icon name="arrow-up" />
        {t('files.action.move')}
      </button>
      <button type="button" role="menuitem" className="files-row-menu-item" onClick={onChmod}>
        <Icon name="lock" />
        {t('files.action.chmod')}
      </button>
      <button
        type="button"
        role="menuitem"
        className="files-row-menu-item is-danger"
        onClick={onDelete}
      >
        <Icon name="trash" />
        {t('files.action.delete')}
      </button>
    </>
  );
}

function SingleDetails({
  entry,
  onPreview,
  onDownload,
  onRename,
  onCopy,
  onMove,
  onChmod,
  onDelete,
}: {
  entry: SftpEntry;
  onPreview: () => void;
  onDownload: () => void;
  onRename: () => void;
  onCopy: () => void;
  onMove: () => void;
  onChmod: () => void;
  onDelete: () => void;
}) {
  const { t, lang } = useI18n();
  const isFolder = entry.type === 'directory';
  const kindLabel = t(
    entry.type === 'directory'
      ? 'files.kind.directory'
      : entry.type === 'symlink'
        ? 'files.kind.symlink'
        : entry.type === 'other'
          ? 'files.kind.other'
          : 'files.kind.file',
  );
  const location = parentRemotePath(entry.path);
  return (
    <div className="file-detail">
      <div className="file-detail-head">
        <Icon
          name={isFolder ? 'folder' : 'file'}
          className={cx('file-detail-icon', isFolder && 'is-folder')}
        />
        <div className="file-detail-title-wrap">
          <p className="file-detail-name">{entry.name}</p>
          <p className="file-detail-kind">{t('files.detail.kindSelected', { kind: kindLabel })}</p>
        </div>
      </div>
      <dl className="file-detail-list">
        <div>
          <dt>{t('files.detail.location')}</dt>
          <dd className="mono-inline">{location}</dd>
        </div>
        <div>
          <dt>{t('files.detail.path')}</dt>
          <dd className="mono-inline">{entry.path}</dd>
        </div>
        <div>
          <dt>{t('files.detail.size')}</dt>
          <dd className="mono-inline">{isFolder ? '—' : formatBytes(entry.size)}</dd>
        </div>
        <div>
          <dt>{t('files.detail.modified')}</dt>
          <dd className="mono-inline">{formatFileTimeLong(entry.modified_at, lang)}</dd>
        </div>
        <div>
          <dt>{t('files.detail.permissions')}</dt>
          <dd className="mono-inline">{formatMode(entry.mode, entry.type)}</dd>
        </div>
        {entry.link_target ? (
          <div>
            <dt>{t('files.detail.linkTarget')}</dt>
            <dd className="mono-inline">{entry.link_target}</dd>
          </div>
        ) : null}
      </dl>
      <div className="file-actions">
        {!isFolder ? (
          <Button icon="eye" onClick={onPreview}>
            {t('files.action.preview')}
          </Button>
        ) : null}
        {!isFolder ? (
          <Button variant="primary" icon="download" onClick={onDownload}>
            {t('files.action.download')}
          </Button>
        ) : (
          <Button variant="primary" icon="download" onClick={onDownload}>
            {t('files.toolbar.zip')}
          </Button>
        )}
        <Button icon="edit" onClick={onRename}>
          {t('files.action.rename')}
        </Button>
        <Button icon="copy" onClick={onCopy}>
          {t('files.action.copy')}
        </Button>
        <Button icon="arrow-up" onClick={onMove}>
          {t('files.action.move')}
        </Button>
        <Button icon="lock" onClick={onChmod}>
          {t('files.action.chmod')}
        </Button>
        <Button variant="danger" icon="trash" onClick={onDelete}>
          {t('files.action.delete')}
        </Button>
      </div>
      <p className="sftp-side-note">{t('files.detail.note')}</p>
    </div>
  );
}

function MultiDetails({
  entries,
  onDownload,
  onDelete,
  onClear,
}: {
  entries: SftpEntry[];
  onDownload: () => void;
  onDelete: () => void;
  onClear: () => void;
}) {
  const { t } = useI18n();
  const hasFolder = entries.some((entry) => entry.type === 'directory');
  const totalBytes = entries.reduce((sum, entry) => sum + (entry.type === 'directory' ? 0 : entry.size), 0);
  return (
    <div className="file-detail">
      <div className="sftp-multi">
        <p className="sftp-multi-title">{t('files.detail.multi.title', { count: entries.length })}</p>
        <p className="sftp-multi-copy">{t('files.detail.multi.copy')}</p>
        <p className="sftp-multi-copy">{t('files.detail.multi.note')}</p>
        {hasFolder ? <p className="sftp-multi-copy">{t('files.detail.mixedFolders')}</p> : null}
        <p className="files-preview-meta">
          {totalBytes > 0 ? formatBytes(totalBytes) : null}
        </p>
        <div className="sftp-multi-actions">
          <Button variant="primary" icon="download" onClick={onDownload}>
            {t('files.detail.multi.download')}
          </Button>
          <Button variant="danger" icon="trash" onClick={onDelete}>
            {t('files.action.delete')}
          </Button>
          <Button onClick={onClear}>{t('files.selection.clear')}</Button>
        </div>
      </div>
      <ul className="files-selected-list">
        {entries.map((entry) => (
          <li key={entry.path} className="mono-inline">
            {entry.path}
          </li>
        ))}
      </ul>
    </div>
  );
}
