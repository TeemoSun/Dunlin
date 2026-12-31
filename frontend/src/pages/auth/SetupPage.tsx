import { useState, type FormEvent } from 'react';
import { useAuth } from '../../auth/AuthProvider';
import { Button } from '../../components/Button';
import { InputField } from '../../components/Field';
import { AuthLayout } from '../../components/Toggles';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { navigate } from '../../router/router';
import { FlowAlert } from './FlowAlert';

interface FieldErrors {
  username?: string;
  password?: string;
  token?: string;
}

export function SetupPage() {
  const { t, lang } = useI18n();
  const { state, setup } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [setupToken, setSetupToken] = useState('');
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const tokenRequired = state.status === 'setup' && state.setupTokenRequired;

  function validate(): FieldErrors {
    const errors: FieldErrors = {};
    const trimmedUsername = username.trim();
    if (!/^[A-Za-z0-9._-]{3,32}$/.test(trimmedUsername)) {
      errors.username = t('setup.error.username');
    }
    if (password.length < 12 || password.length > 256) {
      errors.password = t('setup.error.password');
    }
    if (tokenRequired && setupToken.trim() === '') {
      errors.token = t('setup.error.token');
    }
    return errors;
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFailure(null);
    const errors = validate();
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) {
      return;
    }
    setSubmitting(true);
    try {
      await setup({
        username: username.trim(),
        password,
        setupToken: tokenRequired ? setupToken.trim() : undefined,
      });
      navigate('/', { replace: true });
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <AuthLayout labelledBy="setup-title">
      <section className="flow-screen">
        <header className="flow-head">
          <h1 className="flow-title" id="setup-title">
            {t('setup.title')}
          </h1>
          <p className="flow-lede">{t('setup.lede')}</p>
        </header>

        {failure ? <FlowAlert copy={failure} /> : null}

        <form className="flow-form" onSubmit={onSubmit} noValidate>
          <InputField
            label={t('setup.username.label')}
            hint={t('setup.username.hint')}
            error={fieldErrors.username}
            name="username"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            maxLength={32}
            required
            value={username}
            onChange={(event) => setUsername(event.target.value)}
          />
          <InputField
            label={t('setup.password.label')}
            hint={t('setup.password.hint')}
            error={fieldErrors.password}
            type="password"
            name="password"
            autoComplete="new-password"
            maxLength={256}
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          {tokenRequired ? (
            <InputField
              label={t('setup.token.label')}
              hint={t('setup.token.hint')}
              error={fieldErrors.token}
              type="password"
              name="setup_token"
              autoComplete="off"
              mono
              required
              value={setupToken}
              onChange={(event) => setSetupToken(event.target.value)}
            />
          ) : (
            <p className="flow-hint">{t('setup.token.off')}</p>
          )}
          <Button type="submit" variant="primary" block className="flow-submit" disabled={submitting}>
            {submitting ? t('setup.submitting') : t('setup.submit')}
          </Button>
        </form>

        <p className="flow-foot-note">{t('setup.foot')}</p>
      </section>
    </AuthLayout>
  );
}
