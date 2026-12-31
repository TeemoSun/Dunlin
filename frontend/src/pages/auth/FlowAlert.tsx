import type { ErrorCopy } from '../../i18n/errors';
import { Icon } from '../../components/Icon';

interface FlowAlertProps {
  copy: ErrorCopy;
  tone?: 'danger' | 'warn';
}

export function FlowAlert({ copy, tone = 'danger' }: FlowAlertProps) {
  return (
    <div className={`flow-alert is-${tone}`} role="alert">
      <Icon name={copy.icon} />
      <div>
        <p className="flow-alert-title">{copy.title}</p>
        <p className="flow-alert-text">{copy.text}</p>
      </div>
    </div>
  );
}
