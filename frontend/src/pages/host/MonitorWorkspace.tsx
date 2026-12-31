import type { Host } from '../../api/types';
import { useI18n } from '../../i18n/I18nProvider';
import { ViewState } from '../ViewState';

export function MonitorWorkspace({ host }: { host: Host }) {
  const { t } = useI18n();
  void host;
  return (
    <ViewState
      icon="chart"
      title={t('host.placeholder.monitor.title')}
      text={t('host.placeholder.monitor.text')}
      note={t('host.placeholder.note')}
    />
  );
}
