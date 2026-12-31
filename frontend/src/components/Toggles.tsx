import { useI18n } from '../i18n/I18nProvider';
import type { Lang } from '../i18n/messages';
import { useTheme, type ThemePreference } from '../theme/ThemeProvider';
import { cx } from '../lib/cx';
import { BrandMark } from './BrandMark';
import { IconButton } from './IconButton';
import type { ReactNode } from 'react';

const THEME_ORDER: ThemePreference[] = ['system', 'light', 'dark'];

export function nextTheme(preference: ThemePreference): ThemePreference {
  const index = THEME_ORDER.indexOf(preference);
  return THEME_ORDER[(index + 1) % THEME_ORDER.length] ?? 'system';
}

/**
 * Cycles System → Light → Dark. The visible label states the current mode;
 * the accessible label states what the next click will do.
 */
export function ThemeToggle({ className }: { className?: string }) {
  const { preference, resolved, setPreference } = useTheme();
  const { t } = useI18n();
  const next = nextTheme(preference);
  const modeLabel = t(`theme.${preference}`);
  const nextLabel = t(`theme.${next}`);
  const label = t('theme.toggleLabel', { mode: modeLabel, next: nextLabel });

  return (
    <div className={cx('theme-toggle', className)}>
      <IconButton
        icon={resolved === 'light' ? 'sun' : 'moon'}
        label={label}
        onClick={() => setPreference(next)}
        aria-describedby={undefined}
      />
    </div>
  );
}

export function ThemeOptions() {
  const { preference, setPreference } = useTheme();
  const { t } = useI18n();
  const options: ThemePreference[] = ['system', 'light', 'dark'];

  return (
    <div className="theme-options" role="group" aria-label={t('theme.label')}>
      {options.map((option) => {
        const active = option === preference;
        return (
          <button
            key={option}
            type="button"
            className={cx('theme-option', active && 'is-active')}
            aria-pressed={active}
            onClick={() => setPreference(option)}
          >
            {t(`theme.${option}`)}
          </button>
        );
      })}
    </div>
  );
}

export function LanguageOptions() {
  const { lang, setLang, t } = useI18n();
  const options: Lang[] = ['en', 'zh'];

  return (
    <div className="theme-options" role="group" aria-label={t('language.label')}>
      {options.map((option) => {
        const active = option === lang;
        return (
          <button
            key={option}
            type="button"
            className={cx('theme-option', active && 'is-active')}
            aria-pressed={active}
            onClick={() => setLang(option)}
          >
            {t(`language.${option}`)}
          </button>
        );
      })}
    </div>
  );
}

/**
 * Compact language toggle used in the app topbar and the auth screens. It has
 * just two choices, so it shows both as a segmented control.
 */
export function LanguageToggle({ className }: { className?: string }) {
  const { lang, setLang, t } = useI18n();
  return (
    <div className={cx('lang-toggle', className)} role="group" aria-label={t('language.label')}>
      <button
        type="button"
        className={cx('lang-option', lang === 'en' && 'is-active')}
        aria-pressed={lang === 'en'}
        onClick={() => setLang('en')}
      >
        EN
      </button>
      <button
        type="button"
        className={cx('lang-option', lang === 'zh' && 'is-active')}
        aria-pressed={lang === 'zh'}
        onClick={() => setLang('zh')}
      >
        中文
      </button>
    </div>
  );
}

interface AuthScreenProps {
  children: ReactNode;
  labelledBy: string;
}

/** Full-screen shell shared by setup, sign-in and the two-step challenge. */
export function AuthLayout({ children, labelledBy }: AuthScreenProps) {
  const { t } = useI18n();
  return (
    <div className="flow-root">
      <div className="flow-shell">
        <aside className="flow-aside" aria-label={t('auth.aside.label')}>
          <div className="flow-brand">
            <BrandMark />
            <span className="brand-word">dunlin</span>
          </div>
          <div className="flow-aside-copy">
            <p className="flow-statement">{t('auth.statement')}</p>
            <p className="flow-aside-note">{t('auth.aside.note')}</p>
          </div>
          <dl className="flow-facts">
            <div>
              <dt>{t('auth.fact.deployment')}</dt>
              <dd>{t('auth.fact.deploymentValue')}</dd>
            </div>
            <div>
              <dt>{t('auth.fact.access')}</dt>
              <dd>{t('auth.fact.accessValue')}</dd>
            </div>
            <div>
              <dt>{t('auth.fact.hostKeys')}</dt>
              <dd>{t('auth.fact.hostKeysValue')}</dd>
            </div>
          </dl>
          <p className="flow-aside-foot">{t('auth.aside.foot')}</p>
        </aside>

        <main className="flow-main">
          <div className="flow-top">
            <span className="flow-top-note">{t('auth.topNote')}</span>
            <div className="flow-top-tools">
              <LanguageToggle />
              <ThemeToggle />
            </div>
          </div>
          <section className="flow-stage" aria-labelledby={labelledBy}>
            {children}
          </section>
        </main>
      </div>
    </div>
  );
}
