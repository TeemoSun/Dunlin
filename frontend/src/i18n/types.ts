import type { MessageKey } from './messages';

export type TFunction = (key: MessageKey, vars?: Record<string, string | number>) => string;
