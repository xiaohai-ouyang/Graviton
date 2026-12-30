import { create } from 'zustand';
import { api } from '../services/api';
import type { Palette, ResolvedTheme, Theme } from '../types';
import { applyAppearance, paletteFor } from '../utils/theme';

interface ThemeState {
  theme: Theme;
  resolvedTheme: ResolvedTheme;
  palette: Palette;
  setTheme: (theme: Theme) => void;
  setPalette: (value: string) => void;
  initTheme: () => () => void;
}

function read(key: string) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function save(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Keep the session preference when storage is unavailable.
  }
}

export const useThemeStore = create<ThemeState>((set, get) => {
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  const saved = read('graviton_theme') || read('codetool_theme');
  const preferences = {
    light: paletteFor('light', read('graviton_palette_light')),
    dark: paletteFor('dark', read('graviton_palette_dark')),
  };

  function resolve(theme: Theme): Pick<ThemeState, 'theme' | 'resolvedTheme' | 'palette'> {
    const resolvedTheme = theme === 'system' ? (media.matches ? 'dark' : 'light') : theme;
    return { theme, resolvedTheme, palette: preferences[resolvedTheme] };
  }

  function apply(theme: Theme) {
    const next = resolve(theme);
    applyAppearance(next.resolvedTheme, next.palette);
    set(next);
    const style = getComputedStyle(document.documentElement);
    void api.syncTheme(next.resolvedTheme, next.palette, {
      background: style.backgroundColor,
      foreground: style.color,
    });
  }

  return {
    ...resolve(saved === 'light' || saved === 'dark' ? saved : 'system'),
    setTheme: (theme) => {
      save('graviton_theme', theme);
      apply(theme);
    },
    setPalette: (value) => {
      const { theme, resolvedTheme } = get();
      const palette = paletteFor(resolvedTheme, value);
      preferences[resolvedTheme] = palette;
      save(`graviton_palette_${resolvedTheme}`, palette);
      apply(theme);
    },
    initTheme: () => {
      apply(get().theme);
      const handler = () => {
        if (get().theme === 'system') apply('system');
      };
      media.addEventListener('change', handler);
      return () => media.removeEventListener('change', handler);
    },
  };
});
