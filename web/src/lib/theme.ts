export const colorModes = { system: 'システムに合わせる', light: 'ライト', dark: 'ダーク' } as const;
export type ColorMode = keyof typeof colorModes;
export const colorModeKey = 'information-hub.color-mode';

export function readColorMode(): ColorMode {
  try {
    const value = localStorage.getItem(colorModeKey);
    if (value === 'light' || value === 'dark') return value;
  } catch {}
  return 'system';
}
