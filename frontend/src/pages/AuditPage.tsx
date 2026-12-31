import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { listAuditEvents } from '../api/endpoints';
import type { AuditEvent, AuditOutcome } from '../api/types';
import { AppShell } from '../components/AppShell';
import { Button } from '../components/Button';
import { Icon } from '../components/Icon';
import { ViewToolbar } from '../components/ViewToolbar';
import { errorCopy, type ErrorCopy } from '../i18n/errors';
import { useI18n } from '../i18n/I18nProvider';
import { formatDateTime } from '../lib/format';
import { ViewState } from './ViewState';
import { AUDIT_ACTION_OPTIONS, auditActionLabel, detailLabel, formatDetailValue } from './audit/audit';
import { Skeleton } from '../components/Skeleton';

const PAGE_SIZE = 50;

interface Filters {
  action: string;
  outcome: '' | AuditOutcome;
}

type LoadState =
  | { status: 'loading'; items: AuditEvent[]; nextBefore: number | null }
  | { status: 'ready'; items: AuditEvent[]; nextBefore: number | null }
  | { status: 'error'; items: AuditEvent[]; nextBefore: number | null; error: unknown };

type LoadingMode = 'replace' | 'more';

export function AuditPage() {
  const { t, lang } = useI18n();
  const [filters, setFilters] = useState<Filters>({ action: '', outcome: '' });
  const [state, setState] = useState<LoadState>({ status: 'loading', items: [], nextBefore: null });
  const [loadingMore, setLoadingMore] = useState(false);
  const [loadMoreError, setLoadMoreError] = useState<ErrorCopy | null>(null);
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const requestSeq = useRef(0);

  const fetchPage = useCallback(
    async (mode: LoadingMode, useFilters: Filters, before: number | null) => {
      const seq = ++requestSeq.current;
      if (mode === 'replace') {
        setState((previous) => ({
          status: 'loading',
          items: previous.items,
          nextBefore: previous.nextBefore,
        }));
      } else {
        setLoadingMore(true);
      }
      setLoadMoreError(null);
      try {
        const response = await listAuditEvents({
          limit: PAGE_SIZE,
          before: before ?? undefined,
          action: useFilters.action || undefined,
          outcome: useFilters.outcome || undefined,
        });
        if (seq !== requestSeq.current) return;
        setState((previous) => {
          const items =
            mode === 'more'
              ? [
                  ...previous.items,
                  ...response.items.filter(
                    (item) => !previous.items.some((existing) => existing.id === item.id),
                  ),
                ]
              : response.items;
          return { status: 'ready', items, nextBefore: response.next_before };
        });
      } catch (error) {
        if (seq !== requestSeq.current) return;
        if (mode === 'more') {
          setLoadingMore(false);
          setLoadMoreError(errorCopy(error, t, lang));
          return;
        }
        setState((previous) => ({
          status: 'error',
          items: previous.items,
          nextBefore: previous.nextBefore,
          error,
        }));
      } finally {
        if (mode === 'more') setLoadingMore(false);
      }
    },
    [t, lang],
  );

  // Initial load. Refetches only when the filter values change.
  useEffect(() => {
    setExpandedId(null);
    void fetchPage('replace', filters, null);
  }, [fetchPage, filters]);

  const activeFilterCount = (filters.action !== '' ? 1 : 0) + (filters.outcome !== '' ? 1 : 0);
  const filtersActive = activeFilterCount > 0;
  const { items, nextBefore } = state;

  function updateFilter<K extends keyof Filters>(key: K, value: Filters[K]) {
    setFilters((previous) => ({ ...previous, [key]: value }));
  }

  function clearFilters() {
    setFilters({ action: '', outcome: '' });
  }

  function loadMore() {
    if (nextBefore === null || loadingMore) return;
    void fetchPage('more', filters, nextBefore);
  }

  function toggleExpanded(id: number) {
    setExpandedId((current) => (current === id ? null : id));
  }

  const failure = state.status === 'error' ? errorCopy(state.error, t, lang) : null;
  const hasRows = items.length > 0;

  const filterOptions = useMemo(
    () => [...AUDIT_ACTION_OPTIONS].sort((a, b) => a.action.localeCompare(b.action)),
    [],
  );

  return (
    <AppShell
      activeControl="audit"
      title={t('pages.audit.title')}
      subtitle={t('pages.audit.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      <ViewToolbar
        title={t('audit.list.title')}
        meta={
          hasRows
            ? t('audit.list.meta', { count: items.length })
            : state.status === 'loading'
              ? t('common.loading')
              : t('audit.list.metaEmpty')
        }
        actions={
          <div className="filters" role="search" aria-label={t('audit.filters.label')}>
            <label className="visually-hidden" htmlFor="audit-filter-action">
              {t('audit.filters.action')}
            </label>
            <select
              id="audit-filter-action"
              className="input select-input filter-select"
              value={filters.action}
              onChange={(event) => updateFilter('action', event.target.value)}
            >
              <option value="">{t('audit.filters.allActions')}</option>
              {filterOptions.map((option) => (
                <option key={option.action} value={option.action}>
                  {t(option.labelKey)}
                </option>
              ))}
            </select>
            <label className="visually-hidden" htmlFor="audit-filter-outcome">
              {t('audit.filters.outcome')}
            </label>
            <select
              id="audit-filter-outcome"
              className="input select-input filter-select"
              value={filters.outcome}
              onChange={(event) =>
                updateFilter('outcome', event.target.value as Filters['outcome'])
              }
            >
              <option value="">{t('audit.filters.allOutcomes')}</option>
              <option value="success">{t('audit.outcome.success')}</option>
              <option value="failure">{t('audit.outcome.failure')}</option>
            </select>
            {filtersActive ? (
              <Button onClick={clearFilters}>{t('audit.filters.clear')}</Button>
            ) : null}
          </div>
        }
      />

      {failure && hasRows ? (
        <div className="notice is-danger" role="alert">
          <Icon name={failure.icon} />
          <div className="notice-copy">
            <p className="notice-title">{failure.title}</p>
            <p className="notice-text">{failure.text}</p>
            <div className="notice-actions">
              <Button onClick={() => void fetchPage('replace', filters, null)}>
                {t('common.retry')}
              </Button>
            </div>
          </div>
        </div>
      ) : null}

      {state.status === 'error' && !hasRows ? (
        <ViewState
          icon="audit"
          tone="danger"
          title={t('audit.loadError.title')}
          text={t('audit.loadError.text')}
          actions={
            <Button variant="primary" onClick={() => void fetchPage('replace', filters, null)}>
              {t('common.retry')}
            </Button>
          }
        />
      ) : state.status === 'loading' && !hasRows ? (
        <Skeleton label={t('audit.loading')} rows={7} columns={5} />
      ) : !hasRows ? (
        <ViewState
          icon="audit"
          title={
            filtersActive ? t('audit.emptyFiltered.title') : t('audit.empty.title')
          }
          text={
            filtersActive ? t('audit.emptyFiltered.text') : t('audit.empty.text')
          }
          actions={
            filtersActive ? (
              <Button variant="primary" onClick={clearFilters}>
                {t('audit.filters.clear')}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <>
          <div className="data-panel audit-panel">
            <div className="table-scroll">
              <table className="data-table audit-table">
                <caption className="visually-hidden">{t('audit.list.caption')}</caption>
                <thead>
                  <tr>
                    <th scope="col">{t('audit.columns.time')}</th>
                    <th scope="col">{t('audit.columns.event')}</th>
                    <th scope="col">{t('audit.columns.actor')}</th>
                    <th scope="col">{t('audit.columns.outcome')}</th>
                    <th scope="col">{t('audit.columns.source')}</th>
                    <th scope="col">{t('audit.columns.target')}</th>
                    <th scope="col" className="actions-col">
                      <span className="visually-hidden">{t('audit.columns.actions')}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((event) => {
                    const expanded = expandedId === event.id;
                    const detailEntries = Object.entries(event.details ?? {});
                    const actor = event.actor_username || t('audit.actor.unknown');
                    return (
                      <FragmentRow
                        key={event.id}
                        event={event}
                        expanded={expanded}
                        detailEntries={detailEntries}
                        actor={actor}
                        onToggle={() => toggleExpanded(event.id)}
                        time={formatDateTime(event.created_at, lang)}
                      />
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>

          <div className="audit-foot">
            <p className="view-meta">{t('audit.list.order')}</p>
            {nextBefore !== null ? (
              <Button onClick={loadMore} disabled={loadingMore}>
                {loadingMore ? (
                  <>
                    <Icon name="clock" />
                    {t('common.loading')}
                  </>
                ) : (
                  t('audit.loadMore')
                )}
              </Button>
            ) : (
              <p className="view-meta">{t('audit.list.end')}</p>
            )}
          </div>
        </>
      )}

      {loadMoreError ? (
        <div className="notice is-danger" role="alert">
          <Icon name={loadMoreError.icon} />
          <div className="notice-copy">
            <p className="notice-title">{loadMoreError.title}</p>
            <p className="notice-text">{loadMoreError.text}</p>
          </div>
        </div>
      ) : null}
    </AppShell>
  );
}

function FragmentRow({
  event,
  expanded,
  detailEntries,
  actor,
  time,
  onToggle,
}: {
  event: AuditEvent;
  expanded: boolean;
  detailEntries: Array<[string, unknown]>;
  actor: string;
  time: string;
  onToggle: () => void;
}) {
  const { t } = useI18n();
  const detailId = `audit-detail-${event.id}`;
  const target =
    event.target_type && event.target_id
      ? `${event.target_type}:${event.target_id}`
      : event.target_type || event.target_id || '—';
  return (
    <>
      <tr className={expanded ? 'audit-data-row is-selected' : 'audit-data-row'}>
        <td className="cell-mono">{time}</td>
        <td>
          <button
            type="button"
            className="audit-event-button"
            aria-expanded={expanded}
            aria-controls={detailId}
            onClick={onToggle}
          >
            <Icon name={expanded ? 'chevron-down' : 'chevron-right'} />
            <span>{auditActionLabel(event.action, t)}</span>
            <span className="audit-event-raw cell-mono">{event.action}</span>
          </button>
        </td>
        <td>{actor}</td>
        <td>
          <span className={event.outcome === 'success' ? 'badge is-success' : 'badge is-danger'}>
            {event.outcome === 'success' ? t('audit.outcome.success') : t('audit.outcome.failure')}
          </span>
        </td>
        <td className="cell-mono">{event.ip || '—'}</td>
        <td className="cell-mono">{target}</td>
        <td className="actions-col">
          <button
            type="button"
            className="icon-button"
            aria-label={expanded ? t('audit.row.hideDetail') : t('audit.row.showDetail')}
            aria-expanded={expanded}
            aria-controls={detailId}
            onClick={onToggle}
          >
            <Icon name={expanded ? 'chevron-down' : 'eye'} />
          </button>
        </td>
      </tr>
      {expanded ? (
        <tr className="audit-detail-row" id={detailId}>
          <td colSpan={7}>
            <div className="audit-detail">
              {detailEntries.length === 0 ? (
                <span className="audit-detail-empty">{t('audit.detail.empty')}</span>
              ) : (
                detailEntries.map(([key, value]) => (
                  <span className="audit-detail-item" key={key}>
                    <span className="audit-detail-label">{detailLabel(key, t)}</span>
                    <span className="audit-detail-value">{formatDetailValue(value)}</span>
                  </span>
                ))
              )}
              <span className="audit-detail-item">
                <span className="audit-detail-label">{t('audit.detail.requestId')}</span>
                <span className="audit-detail-value">{event.request_id || '—'}</span>
              </span>
              <span className="audit-detail-item">
                <span className="audit-detail-label">{t('audit.detail.userAgent')}</span>
                <span className="audit-detail-value">
                  {event.user_agent || t('audit.detail.userAgentEmpty')}
                </span>
              </span>
            </div>
          </td>
        </tr>
      ) : null}
    </>
  );
}
