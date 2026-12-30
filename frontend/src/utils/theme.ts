import type { Palette, ResolvedTheme } from '../types';

export const palettes: Record<ResolvedTheme, { id: Palette; label: string }[]> = {
  light: [
    { id: 'default', label: 'Gravitation' },
    { id: 'alucard', label: 'Alucard' },
    { id: 'github-light', label: 'GitHub Light Default' },
    { id: 'light-pink', label: 'Light Pink' },
  ],
  dark: [
    { id: 'default', label: 'Gravitation' },
    { id: 'dracula', label: 'Dracula' },
    { id: 'github-dark', label: 'GitHub Dark Default' },
    { id: 'github-dark-dimmed', label: 'GitHub Dark Dimmed' },
    { id: 'dark-pink', label: 'Dark Pink' },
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
