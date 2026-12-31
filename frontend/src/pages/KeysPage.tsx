import { AppShell } from '../components/AppShell';
import { useI18n } from '../i18n/I18nProvider';
import { ViewState } from './ViewState';

export function KeysPage() {
  const { t } = useI18n();
  return (
    <AppShell
      activeControl="keys"
      title={t('pages.keys.title')}
      subtitle={t('pages.keys.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      <ViewState
        icon="key"
        title={t('keys.placeholder.title')}
        text={t('keys.placeholder.text')}
        note={t('common.planned')}
      />
    </AppShell>
  );
}
