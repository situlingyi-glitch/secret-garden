'use client';

import {createContext, useCallback, useContext, useEffect, useMemo, useState} from 'react';

export type Theme = 'night' | 'day';

const THEME_KEY = 'sg-theme';

/**
 * 首帧前应用主题，避免白/黑闪烁。
 * 优先 URL ?theme=（走查与截图用），其次本地偏好，最后默认 night。
 */
export const THEME_INIT_SCRIPT = `(function(){try{var q=new URLSearchParams(location.search).get('theme');var s=localStorage.getItem('${THEME_KEY}');var t=q||s||'night';if(t!=='night'&&t!=='day'){t='night';}document.documentElement.setAttribute('data-theme',t);localStorage.setItem('${THEME_KEY}',t);}catch(e){}})();`;

interface ThemeContextValue {
  theme: Theme;
  setTheme: (theme: Theme) => void;
}

const ThemeContext = createContext<ThemeContextValue>({theme: 'night', setTheme: () => {}});

export function ThemeProvider({children}: {children: React.ReactNode}) {
  const [theme, setThemeState] = useState<Theme>('night');

  useEffect(() => {
    const current = document.documentElement.getAttribute('data-theme');
    if (current === 'day' || current === 'night') setThemeState(current);
  }, []);

  const setTheme = useCallback((next: Theme) => {
    document.documentElement.setAttribute('data-theme', next);
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch {
      // 隐私模式下 localStorage 不可写，主题仅在本次会话生效
    }
    setThemeState(next);
  }, []);

  const value = useMemo(() => ({theme, setTheme}), [theme, setTheme]);

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme() {
  return useContext(ThemeContext);
}
