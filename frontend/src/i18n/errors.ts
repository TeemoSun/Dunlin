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
