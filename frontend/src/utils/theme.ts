import type { Palette, ResolvedTheme } from '../types';

export const palettes: Record<ResolvedTheme, { id: Palette; label: string }[]> = {
  light: [
    { id: 'default', label: '默认（白）' },
    { id: 'alucard', label: 'Alucard' },
  ],
  dark: [
    { id: 'default', label: '默认（黑）' },
    { id: 'dracula', label: 'Dracula' },
  ],
};

export function paletteFor(theme: ResolvedTheme, value?: string | null): Palette {
  return palettes[theme].find((option) => option.id === value)?.id ?? 'default';
}

export function applyAppearance(theme: ResolvedTheme, value?: Palette) {
  const root = document.documentElement;
  root.classList.toggle('dark', theme === 'dark');
  root.style.colorScheme = theme;
  const palette = paletteFor(theme, value);
  if (palette === 'default') delete root.dataset.palette;
  else root.dataset.palette = palette;
}
