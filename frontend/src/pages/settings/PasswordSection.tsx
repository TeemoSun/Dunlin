import { useState, type FormEvent } from 'react';
import { changePassword } from '../../api/endpoints';
import { Button } from '../../components/Button';
import { InputField } from '../../components/Field';
import { Icon } from '../../components/Icon';
import { Spinner } from '../../components/Spinner';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { formatDate } from '../../lib/format';

interface PasswordSectionProps {
  passwordChangedAt: string;
  /** Called after a successful change so the account facts and sessions refresh. */
  onChanged: () => Promise<void> | void;
}

/**
 * Change password: current password, new password, confirmation. On success
 * other sessions are revoked by the server (this session is kept) and the
 * result is stated explicitly.
 */
export function PasswordSection({ passwordChangedAt, onChanged }: PasswordSectionProps) {
  const { t, lang } = useI18n();
  const [open, setOpen] = useState(false);
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<{
    current?: string;
    next?: string;
    confirm?: string;
  }>({});
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  function reset() {
    setCurrentPassword('');
    setNewPassword('');
    setConfirmPassword('');
    setFieldErrors({});
    setFailure(null);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving) return;
    setFailure(null);
    setNotice(null);
    const errors: typeof fieldErrors = {};
    if (currentPassword === '') errors.current = t('settings.password.error.current');
    if (newPassword.length < 12 || newPassword.length > 256) {
      errors.next = t('settings.password.error.length');
    }
    if (confirmPassword !== newPassword) {
      errors.confirm = t('settings.password.error.confirm');
    }
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) return;
    setSaving(true);
    try {
      const result = await changePassword({
        current_password: currentPassword,
        new_password: newPassword,
      });
      reset();
      setOpen(false);
      setNotice(
        result.sessions_revoked > 0
          ? t('settings.password.successRevoked', { count: result.sessions_revoked })
          : t('settings.password.success'),
      );
      await onChanged();
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="setting-block">
      <div className="setting-row">
        <div className="setting-copy">
          <h3 className="setting-title">{t('settings.password.title')}</h3>
          <p className="setting-desc">
            {t('settings.password.lastChanged', { date: formatDate(passwordChangedAt, lang) })}
          </p>
        </div>
        <div className="setting-actions">
          <Button
            onClick={() => {
              setOpen((value) => !value);
              setNotice(null);
              setFailure(null);
              setFieldErrors({});
            }}
            aria-expanded={open}
            aria-controls="password-form-region"
          >
            {open ? t('common.cancel') : t('settings.password.change')}
          </Button>
        </div>
      </div>

      {notice ? (
        <div className="notice is-success" role="status">
          <Icon name="check" />
          <div className="notice-copy">
            <p className="notice-text">{notice}</p>
          </div>
        </div>
      ) : null}

      {open ? (
        <div className="setting-form" id="password-form-region">
          {failure ? (
            <div className="notice is-danger" role="alert">
              <Icon name={failure.icon} />
              <div className="notice-copy">
                <p className="notice-title">{failure.title}</p>
                <p className="notice-text">{failure.text}</p>
              </div>
            </div>
          ) : null}
          <form className="form-stack" onSubmit={handleSubmit} noValidate autoComplete="off">
            <InputField
              label={t('settings.password.current')}
              type="password"
              value={currentPassword}
              error={fieldErrors.current}
              autoComplete="current-password"
              onChange={(event) => setCurrentPassword(event.target.value)}
              required
            />
            <InputField
              label={t('settings.password.new')}
              type="password"
              value={newPassword}
              error={fieldErrors.next}
              hint={t('settings.password.newHint')}
              autoComplete="new-password"
              onChange={(event) => setNewPassword(event.target.value)}
              required
            />
            <InputField
              label={t('settings.password.confirm')}
              type="password"
              value={confirmPassword}
              error={fieldErrors.confirm}
              autoComplete="new-password"
              onChange={(event) => setConfirmPassword(event.target.value)}
              required
            />
            <p className="field-hint">{t('settings.password.sessionsHint')}</p>
            <div className="form-actions">
              <span />
              <div className="form-actions-end">
                <Button
                  onClick={() => {
                    setOpen(false);
                    reset();
                  }}
                  disabled={saving}
                >
                  {t('common.cancel')}
                </Button>
                <Button variant="primary" type="submit" disabled={saving}>
                  {saving ? (
                    <>
                      <Spinner size={14} />
                      {t('settings.password.saving')}
                    </>
                  ) : (
                    t('settings.password.submit')
                  )}
                </Button>
              </div>
            </div>
          </form>
        </div>
      ) : null}
    </div>
  );
}
