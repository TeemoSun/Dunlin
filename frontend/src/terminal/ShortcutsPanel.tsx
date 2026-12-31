import { useRef } from 'react';
import { IconButton } from '../components/IconButton';
import { useI18n } from '../i18n/I18nProvider';
import { useModalFocus } from './useModalFocus';

export interface ShortcutsPanelProps {
  open: boolean;
  onClose: () => void;
}

function isMacPlatform(): boolean {
  if (typeof navigator === 'undefined') return false;
  return /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent || '');
}

/**
 * Shortcut help. Only lists shortcuts that are actually handled (see
 * TerminalWorkspace's keydown handler and TerminalPane's key handler).
 */
export function ShortcutsPanel({ open, onClose }: ShortcutsPanelProps) {
  const { t } = useI18n();
  const panelRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  useModalFocus(open, panelRef, onClose, closeRef);
  if (!open) return null;

  const mod = isMacPlatform() ? '⌘' : 'Ctrl';
  const rows: Array<{ keys: string; label: string; group: 'terminal' | 'sessions' }> = [
    { keys: `${mod}${isMacPlatform() ? '' : '+'}Shift+C`, label: t('terminal.shortcuts.copy'), group: 'terminal' },
    { keys: `${mod}${isMacPlatform() ? '' : '+'}Shift+V`, label: t('terminal.shortcuts.paste'), group: 'terminal' },
    { keys: `${mod}+F`, label: t('terminal.shortcuts.search'), group: 'terminal' },
    { keys: 'Alt+T', label: t('terminal.shortcuts.new'), group: 'sessions' },
    { keys: 'Alt+W', label: t('terminal.shortcuts.close'), group: 'sessions' },
    { keys: 'Alt+↑', label: t('terminal.shortcuts.prev'), group: 'sessions' },
    { keys: 'Alt+↓', label: t('terminal.shortcuts.next'), group: 'sessions' },
    { keys: 'Alt+Shift+←', label: t('terminal.shortcuts.moveLeft'), group: 'sessions' },
    { keys: 'Alt+Shift+→', label: t('terminal.shortcuts.moveRight'), group: 'sessions' },
    { keys: 'F2', label: t('terminal.shortcuts.rename'), group: 'sessions' },
    { keys: 'Shift+F10', label: t('terminal.shortcuts.menu'), group: 'sessions' },
    { keys: 'Alt+?', label: t('terminal.shortcuts.help'), group: 'terminal' },
  ];

  return (
    <>
      <div className="term-overlay-backdrop is-dialog" aria-hidden="true" onClick={onClose} />
      <div
        className="term-dialog term-shortcuts"
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="term-shortcuts-title"
        tabIndex={-1}
      >
        <div className="term-dialog-head">
          <h2 className="term-dialog-title" id="term-shortcuts-title">
            {t('terminal.shortcuts.title')}
          </h2>
          <IconButton ref={closeRef} icon="x" label={t('common.close')} onClick={onClose} />
        </div>
        <div className="term-shortcuts-body">
          <h3 className="term-shortcuts-group">{t('terminal.shortcuts.group.terminal')}</h3>
          <dl className="term-shortcuts-list">
            {rows
              .filter((row) => row.group === 'terminal')
              .map((row) => (
                <div key={row.label} className="term-shortcut">
                  <dt>{row.label}</dt>
                  <dd>
                    <kbd>{row.keys}</kbd>
                  </dd>
                </div>
              ))}
          </dl>
          <h3 className="term-shortcuts-group">{t('terminal.shortcuts.group.sessions')}</h3>
          <dl className="term-shortcuts-list">
            {rows
              .filter((row) => row.group === 'sessions')
              .map((row) => (
                <div key={row.label} className="term-shortcut">
                  <dt>{row.label}</dt>
                  <dd>
                    <kbd>{row.keys}</kbd>
                  </dd>
                </div>
              ))}
          </dl>
        </div>
        <p className="term-dialog-note">{t('terminal.shortcuts.note')}</p>
      </div>
    </>
  );
}

export function isMac(): boolean {
  return isMacPlatform();
}
