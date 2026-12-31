import { ApiError } from '../api/client';
import type { IconName } from '../components/Icon';
import type { TFunction } from './types';
import type { Lang } from './messages';

export interface ErrorCopy {
  title: string;
  text: string;
  icon: IconName;
  retryAfter?: number;
}

export function formatWait(seconds: number, lang: Lang): string {
  const safe = Math.max(1, Math.ceil(seconds));
  if (safe >= 60) {
    const minutes = Math.ceil(safe / 60);
    return lang === 'zh' ? `${minutes} 分钟` : `${minutes} ${minutes === 1 ? 'minute' : 'minutes'}`;
  }
  return lang === 'zh' ? `${safe} 秒` : `${safe} ${safe === 1 ? 'second' : 'seconds'}`;
}

const MAPPED_CODES = [
  'invalid_credentials',
  'account_locked',
  'rate_limited',
  'setup_token_required',
  'invalid_setup_token',
  'already_initialized',
  'invalid_code',
  'mfa_challenge_invalid',
  'too_many_attempts',
  'csrf_failed',
  'origin_not_allowed',
  'unauthenticated',
  'network_error',
  'internal_error',
  'not_found',
  'invalid_current_password',
  'totp_already_enabled',
  'totp_not_enabled',
  'totp_not_setup',
  'host_key_token_invalid',
  'host_key_unverified',
  'host_key_mismatch',
  'host_in_use',
  'group_name_taken',
  'api_key_name_taken',
  'api_key_revoked',
  'api_key_limit_reached',
  'credential_missing',
  'credential_unreadable',
  'private_key_invalid',
  'private_key_passphrase_required',
  'auth_failed',
  'connection_failed',
  'permission_denied',
  'no_such_file',
  'file_exists',
  'is_directory',
  'not_directory',
  'directory_not_empty',
  'recursive_required',
  'path_not_allowed',
  'file_too_large',
  'too_many_files',
  'not_previewable',
  'not_supported',
  'too_many_sftp_requests',
  'sftp_timeout',
  'remote_failure',
  'remote_io_error',
  'invalid_range',
] as const;

type MappedCodeName = (typeof MAPPED_CODES)[number];

const CODE_ICONS: Record<MappedCodeName, IconName> = {
  invalid_credentials: 'warn',
  account_locked: 'lock',
  rate_limited: 'clock',
  setup_token_required: 'key',
  invalid_setup_token: 'key',
  already_initialized: 'info',
  invalid_code: 'warn',
  mfa_challenge_invalid: 'clock',
  too_many_attempts: 'warn',
  csrf_failed: 'lock',
  origin_not_allowed: 'lock',
  unauthenticated: 'lock',
  network_error: 'warn',
  internal_error: 'warn',
  not_found: 'info',
  invalid_current_password: 'lock',
  totp_already_enabled: 'info',
  totp_not_enabled: 'info',
  totp_not_setup: 'clock',
  host_key_token_invalid: 'clock',
  host_key_unverified: 'lock',
  host_key_mismatch: 'warn',
  host_in_use: 'warn',
  group_name_taken: 'warn',
  api_key_name_taken: 'warn',
  api_key_revoked: 'info',
  api_key_limit_reached: 'warn',
  credential_missing: 'warn',
  credential_unreadable: 'warn',
  private_key_invalid: 'warn',
  private_key_passphrase_required: 'warn',
  auth_failed: 'warn',
  connection_failed: 'warn',
  permission_denied: 'lock',
  no_such_file: 'info',
  file_exists: 'warn',
  is_directory: 'info',
  not_directory: 'info',
  directory_not_empty: 'info',
  recursive_required: 'warn',
  path_not_allowed: 'lock',
  file_too_large: 'warn',
  too_many_files: 'warn',
  not_previewable: 'info',
  not_supported: 'warn',
  too_many_sftp_requests: 'clock',
  sftp_timeout: 'clock',
  remote_failure: 'warn',
  remote_io_error: 'warn',
  invalid_range: 'warn',
};

const CODE_MESSAGE_KEYS: Record<
  MappedCodeName,
  { title: Parameters<TFunction>[0]; text: Parameters<TFunction>[0] }
> = {
  invalid_credentials: {
    title: 'error.invalid_credentials.title',
    text: 'error.invalid_credentials.text',
  },
  account_locked: {
    title: 'error.account_locked.title',
    text: 'error.account_locked.text',
  },
  rate_limited: {
    title: 'error.rate_limited.title',
    text: 'error.rate_limited.text',
  },
  setup_token_required: {
    title: 'error.setup_token_required.title',
    text: 'error.setup_token_required.text',
  },
  invalid_setup_token: {
    title: 'error.invalid_setup_token.title',
    text: 'error.invalid_setup_token.text',
  },
  already_initialized: {
    title: 'error.already_initialized.title',
    text: 'error.already_initialized.text',
  },
  invalid_code: {
    title: 'error.invalid_code.title',
    text: 'error.invalid_code.text',
  },
  mfa_challenge_invalid: {
    title: 'error.mfa_challenge_invalid.title',
    text: 'error.mfa_challenge_invalid.text',
  },
  too_many_attempts: {
    title: 'error.too_many_attempts.title',
    text: 'error.too_many_attempts.text',
  },
  csrf_failed: {
    title: 'error.csrf_failed.title',
    text: 'error.csrf_failed.text',
  },
  origin_not_allowed: {
    title: 'error.origin_not_allowed.title',
    text: 'error.origin_not_allowed.text',
  },
  unauthenticated: {
    title: 'error.unauthenticated.title',
    text: 'error.unauthenticated.text',
  },
  network_error: {
    title: 'error.network.title',
    text: 'error.network.text',
  },
  internal_error: {
    title: 'error.internal.title',
    text: 'error.internal.text',
  },
  not_found: {
    title: 'error.not_found.title',
    text: 'error.not_found.text',
  },
  invalid_current_password: {
    title: 'error.invalid_current_password.title',
    text: 'error.invalid_current_password.text',
  },
  totp_already_enabled: {
    title: 'error.totp_already_enabled.title',
    text: 'error.totp_already_enabled.text',
  },
  totp_not_enabled: {
    title: 'error.totp_not_enabled.title',
    text: 'error.totp_not_enabled.text',
  },
  totp_not_setup: {
    title: 'error.totp_not_setup.title',
    text: 'error.totp_not_setup.text',
  },
  host_key_token_invalid: {
    title: 'error.host_key_token_invalid.title',
    text: 'error.host_key_token_invalid.text',
  },
  host_key_unverified: {
    title: 'error.host_key_unverified.title',
    text: 'error.host_key_unverified.text',
  },
  host_key_mismatch: {
    title: 'error.host_key_mismatch.title',
    text: 'error.host_key_mismatch.text',
  },
  host_in_use: {
    title: 'error.host_in_use.title',
    text: 'error.host_in_use.text',
  },
  group_name_taken: {
    title: 'error.group_name_taken.title',
    text: 'error.group_name_taken.text',
  },
  api_key_name_taken: {
    title: 'error.api_key_name_taken.title',
    text: 'error.api_key_name_taken.text',
  },
  api_key_revoked: {
    title: 'error.api_key_revoked.title',
    text: 'error.api_key_revoked.text',
  },
  api_key_limit_reached: {
    title: 'error.api_key_limit_reached.title',
    text: 'error.api_key_limit_reached.text',
  },
  credential_missing: {
    title: 'error.credential_missing.title',
    text: 'error.credential_missing.text',
  },
  credential_unreadable: {
    title: 'error.credential_unreadable.title',
    text: 'error.credential_unreadable.text',
  },
  private_key_invalid: {
    title: 'error.private_key_invalid.title',
    text: 'error.private_key_invalid.text',
  },
  private_key_passphrase_required: {
    title: 'error.private_key_passphrase_required.title',
    text: 'error.private_key_passphrase_required.text',
  },
  auth_failed: {
    title: 'error.auth_failed.title',
    text: 'error.auth_failed.text',
  },
  connection_failed: {
    title: 'error.connection_failed.title',
    text: 'error.connection_failed.text',
  },
  permission_denied: {
    title: 'error.permission_denied.title',
    text: 'error.permission_denied.text',
  },
  no_such_file: {
    title: 'error.no_such_file.title',
    text: 'error.no_such_file.text',
  },
  file_exists: {
    title: 'error.file_exists.title',
    text: 'error.file_exists.text',
  },
  is_directory: {
    title: 'error.is_directory.title',
    text: 'error.is_directory.text',
  },
  not_directory: {
    title: 'error.not_directory.title',
    text: 'error.not_directory.text',
  },
  directory_not_empty: {
    title: 'error.directory_not_empty.title',
    text: 'error.directory_not_empty.text',
  },
  recursive_required: {
    title: 'error.recursive_required.title',
    text: 'error.recursive_required.text',
  },
  path_not_allowed: {
    title: 'error.path_not_allowed.title',
    text: 'error.path_not_allowed.text',
  },
  file_too_large: {
    title: 'error.file_too_large.title',
    text: 'error.file_too_large.text',
  },
  too_many_files: {
    title: 'error.too_many_files.title',
    text: 'error.too_many_files.text',
  },
  not_previewable: {
    title: 'error.not_previewable.title',
    text: 'error.not_previewable.text',
  },
  not_supported: {
    title: 'error.not_supported.title',
    text: 'error.not_supported.text',
  },
  too_many_sftp_requests: {
    title: 'error.too_many_sftp_requests.title',
    text: 'error.too_many_sftp_requests.text',
  },
  sftp_timeout: {
    title: 'error.sftp_timeout.title',
    text: 'error.sftp_timeout.text',
  },
  remote_failure: {
    title: 'error.remote_failure.title',
    text: 'error.remote_failure.text',
  },
  remote_io_error: {
    title: 'error.remote_io_error.title',
    text: 'error.remote_io_error.text',
  },
  invalid_range: {
    title: 'error.invalid_range.title',
    text: 'error.invalid_range.text',
  },
};

function isMappedCode(code: string): code is MappedCodeName {
  return (MAPPED_CODES as readonly string[]).includes(code);
}

/**
 * Turns any failure into a localized cause plus a recovery action. Known API
 * codes always win; the server's own message is only used as a detail for
 * validation errors and for codes this build does not recognize yet.
 */
export function errorCopy(error: unknown, t: TFunction, lang: Lang): ErrorCopy {
  if (!(error instanceof ApiError)) {
    return {
      title: t('error.generic.title'),
      text: t('error.generic.text'),
      icon: 'warn',
    };
  }

  if (isMappedCode(error.code)) {
    const keys = CODE_MESSAGE_KEYS[error.code];
    const wait =
      error.code === 'account_locked' || error.code === 'rate_limited'
        ? formatWait(error.retryAfter ?? 60, lang)
        : error.code === 'too_many_sftp_requests'
          ? formatWait(error.retryAfter ?? 1, lang)
          : '';
    return {
      title: t(keys.title),
      text: t(keys.text, { wait }),
      icon: CODE_ICONS[error.code],
      retryAfter: error.retryAfter,
    };
  }

  if (error.code === 'validation_error') {
    return {
      title: t('error.validation.title'),
      text: error.message || t('error.validation.text'),
      icon: 'warn',
    };
  }

  return {
    title: t('error.generic.title'),
    text: error.message || t('error.generic.text'),
    icon: 'warn',
  };
}
