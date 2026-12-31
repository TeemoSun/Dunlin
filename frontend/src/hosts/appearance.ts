import type { Host } from '../api/types';
import type { IconName } from '../components/Icon';
import type { MessageKey } from '../i18n/messages';

/**
 * Host colour / icon presets (DESIGN.md Tideline palette). The API accepts
 * short free-form strings (max 32 / 64 chars); the UI offers a small fixed set
 * so the rail and lists stay legible, while unknown stored values are kept
 * untouched and shown as "custom".
 */
export interface HostColorPreset {
  value: string;
  labelKey: MessageKey;
  /** CSS custom property that carries the swatch colour. */
  cssVar: string;
}

export const HOST_COLOR_PRESETS: HostColorPreset[] = [
  { value: 'sea-glass', labelKey: 'servers.color.seaGlass', cssVar: '--accent' },
  { value: 'tide-blue', labelKey: 'servers.color.tideBlue', cssVar: '--chart-memory' },
  { value: 'buoy-yellow', labelKey: 'servers.color.buoyYellow', cssVar: '--chart-network' },
  { value: 'kelp-green', labelKey: 'servers.color.kelpGreen', cssVar: '--success' },
  { value: 'signal-red', labelKey: 'servers.color.signalRed', cssVar: '--danger' },
];

export interface HostIconPreset {
  value: IconName;
  labelKey: MessageKey;
}

export const HOST_ICON_PRESETS: HostIconPreset[] = [
  { value: 'server', labelKey: 'servers.icon.server' },
  { value: 'archive', labelKey: 'servers.icon.archive' },
  { value: 'home', labelKey: 'servers.icon.home' },
  { value: 'folder', labelKey: 'servers.icon.folder' },
  { value: 'file-text', labelKey: 'servers.icon.file' },
  { value: 'chart', labelKey: 'servers.icon.chart' },
];

export function hostColorPreset(value: string | null | undefined): HostColorPreset | null {
  if (!value) return null;
  return HOST_COLOR_PRESETS.find((preset) => preset.value === value) ?? null;
}

export function hostIconPreset(value: string | null | undefined): HostIconPreset | null {
  if (!value) return null;
  return HOST_ICON_PRESETS.find((preset) => preset.value === value) ?? null;
}

/** The icon to show for a host in lists and the rail (null when unset). */
export function hostIconName(host: Pick<Host, 'icon'>): IconName | null {
  return hostIconPreset(host.icon)?.value ?? null;
}

/** The colour preset to show for a host (null when unset or custom). */
export function hostColor(host: Pick<Host, 'color'>): HostColorPreset | null {
  return hostColorPreset(host.color);
}
