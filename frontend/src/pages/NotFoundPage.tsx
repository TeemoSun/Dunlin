import { AppShell } from '../components/AppShell';
import { Link } from '../components/Link';
import { useI18n } from '../i18n/I18nProvider';
import { useRouter } from '../router/router';
import { ViewState } from './ViewState';

export function NotFoundPage() {
  const { t } = useI18n();
  const { path } = useRouter();
  return (
    <AppShell title={t('notfound.title')} subtitle={t('notfound.subtitle')}>
      <ViewState
        icon="info"
        title={t('notfound.title')}
        text={t('notfound.text')}
        note={path}
        actions={
          <Link to="/" className="button button-primary">
            {t('topbar.backToHosts')}
          </Link>
        }
      />
    </AppShell>
  );
}
