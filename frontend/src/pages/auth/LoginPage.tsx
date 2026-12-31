import { useState, type FormEvent } from 'react';
import { useAuth } from '../../auth/AuthProvider';
import { Button } from '../../components/Button';
import { InputField } from '../../components/Field';
import { AuthLayout } from '../../components/Toggles';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { navigate } from '../../router/router';
import { consumeReturnPath } from '../../router/guards';
import { FlowAlert } from './FlowAlert';

export function LoginPage() {
  const { t, lang } = useI18n();
  const { login } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<{ username?: string; password?: string }>({});
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFailure(null);
    const errors: { username?: string; password?: string } = {};
    if (username.trim() === '') errors.username = t('login.error.username');
    if (password === '') errors.password = t('login.error.password');
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) {
      return;
    }
    setSubmitting(true);
    try {
      const outcome = await login({ username: username.trim(), password });
      if (outcome === 'mfa') {
        navigate('/totp', { replace: true });
      } else {
        navigate(consumeReturnPath() ?? '/', { replace: true });
      }
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <AuthLayout labelledBy="login-title">
      <section className="flow-screen">
        <header className="flow-head">
          <h1 className="flow-title" id="login-title">
            {t('login.title')}
          </h1>
          <p className="flow-lede">{t('login.lede')}</p>
        </header>

        {failure ? (
          <FlowAlert
            copy={failure}
            tone={
              failure.icon === 'lock' || failure.icon === 'clock' ? 'warn' : 'danger'
            }
          />
        ) : null}

        <form className="flow-form" onSubmit={onSubmit} noValidate>
          <InputField
            label={t('login.username.label')}
            placeholder={t('login.username.placeholder')}
            error={fieldErrors.username}
            name="username"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            required
            value={username}
            onChange={(event) => setUsername(event.target.value)}
          />
          <InputField
            label={t('login.password.label')}
            error={fieldErrors.password}
            type="password"
            name="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <Button type="submit" variant="primary" block className="flow-submit" disabled={submitting}>
            {submitting ? t('login.submitting') : t('login.submit')}
          </Button>
        </form>

        <p className="flow-foot-note">{t('login.foot')}</p>
      </section>
    </AuthLayout>
  );
}
