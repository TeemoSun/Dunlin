import { BrandMark } from '../components/BrandMark';
import { Button } from '../components/Button';
import { Spinner } from '../components/Spinner';
import { useI18n } from '../i18n/I18nProvider';

interface BootScreenProps {
  error?: boolean;
  onRetry?: () => void;
}

export function BootScreen({ error = false, onRetry }: BootScreenProps) {
  const { t } = useI18n();
  return (
    <div className="boot-screen">
      <BrandMark size={36} />
      {error ? (
        <>
          <div className="boot-copy">
            <p className="boot-title">{t('boot.error.title')}</p>
            <p className="boot-text">{t('boot.error.text')}</p>
          </div>
          {onRetry ? (
            <Button variant="primary" icon="refresh" onClick={onRetry}>
              {t('common.retry')}
            </Button>
          ) : null}
        </>
      ) : (
        <div className="boot-status" role="status">
          <Spinner />
          <span>{t('boot.restoring')}</span>
        </div>
      )}
    </div>
  );
}
