import { AppShell } from '../components/AppShell';
import { useHosts } from '../hosts/HostsProvider';
import { useI18n } from '../i18n/I18nProvider';
import { TerminalWorkspace } from '../terminal/TerminalWorkspace';

/**
 * Quick connect (A15): a terminal workspace for sessions that are not tied to
 * a saved host. The form sends the target and credentials once; nothing is
 * written to hosts or credentials, and the workspace behaves like the saved
 * host terminal for attach, suspend, rename and close.
 */
export function QuickConnectPage() {
  const { t } = useI18n();
  const { hosts } = useHosts();

  return (
    <AppShell
      activeControl="quick"
      title={t('pages.quick.title')}
      subtitle={t('pages.quick.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
      controlLayout="fill"
    >
      <TerminalWorkspace host={null} hosts={hosts} />
    </AppShell>
  );
}
