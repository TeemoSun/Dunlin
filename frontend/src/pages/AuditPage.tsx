import { AppShell } from '../components/AppShell';
import { useI18n } from '../i18n/I18nProvider';
import { ViewState } from './ViewState';

export function AuditPage() {
  const { t } = useI18n();
  return (
    <AppShell
      activeControl="audit"
      title={t('pages.audit.title')}
      subtitle={t('pages.audit.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      <ViewState
        icon="audit"
        title={t('audit.placeholder.title')}
        text={t('audit.placeholder.text')}
        note={t('common.planned')}
      />
    </AppShell>
  );
}
