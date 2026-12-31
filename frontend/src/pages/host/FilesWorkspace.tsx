import type { Host } from '../../api/types';
import { useI18n } from '../../i18n/I18nProvider';
import { ViewState } from '../ViewState';

export function FilesWorkspace({ host }: { host: Host }) {
  const { t } = useI18n();
  void host;
  return (
    <ViewState
      icon="folder"
      title={t('host.placeholder.files.title')}
      text={t('host.placeholder.files.text')}
      note={t('host.placeholder.note')}
    />
  );
}
