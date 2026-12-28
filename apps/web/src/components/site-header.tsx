'use client';

import {useEffect, useState} from 'react';
import {useLocale, useTranslations} from 'next-intl';
import {Link, usePathname, useRouter} from '@/i18n/navigation';
import {useTheme} from './theme-provider';

type LocaleCode = 'zh' | 'en' | 'ar';

const LOCALE_LABEL: Record<LocaleCode, string> = {zh: '中', en: 'EN', ar: 'ع'};
const LOCALES: LocaleCode[] = ['zh', 'en', 'ar'];

interface NavItem {
  key: string;
  href?: string;
}

// 创作 / 社区 / 我的尚未在本批次实现，按设计系统的 nav__todo 姿态置灰
const NAV_ITEMS: NavItem[] = [
  {key: 'discover', href: '/'},
  {key: 'series', href: '/watch/d_8821/4'},
  {key: 'studio'},
  {key: 'community'},
  {key: 'me'},
];

export function SiteHeader() {
  const t = useTranslations();
  const locale = useLocale() as LocaleCode;
  const pathname = usePathname();
  const router = useRouter();
  const {theme, setTheme} = useTheme();
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    setMenuOpen(false);
  }, [pathname]);

  useEffect(() => {
    document.body.classList.toggle('menu-open', menuOpen);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenuOpen(false);
    };
    document.addEventListener('keydown', onKey);
    return () => {
      document.body.classList.remove('menu-open');
      document.removeEventListener('keydown', onKey);
    };
  }, [menuOpen]);

  function switchLocale(next: LocaleCode) {
    if (next === locale) return;
    // 语言切换保留当前路径与查询参数（PRD 4.1：不丢当前页面）
    router.replace(`${pathname}${window.location.search}`, {locale: next});
  }

  const isActive = (item: NavItem) => {
    if (!item.href) return false;
    if (item.href === '/') return pathname === '/';
    return pathname.startsWith('/watch');
  };

  return (
    <header className="mast">
      <div className="wrap mast__strip">
        <span className="mono">{t('strip.left')}</span>
        <span className="mono">{t('strip.mid')}</span>
        <span className="mono">{t('strip.right')}</span>
      </div>

      <div className="wrap mast__bar">
        <Link className="brand" href="/">
          <span className="brand__zh">{t('brand')}</span>
          <span className="brand__en">SECRET GARDEN</span>
        </Link>

        <nav className="nav" aria-label={t('aria.nav')}>
          {NAV_ITEMS.map((item) =>
            item.href ? (
              <Link
                key={item.key}
                href={item.href}
                aria-current={isActive(item) ? 'page' : undefined}
              >
                {t(`nav.${item.key}`)}
              </Link>
            ) : (
              <a key={item.key} className="nav__todo" aria-disabled="true">
                {t(`nav.${item.key}`)}
              </a>
            ),
          )}
        </nav>

        <div className="mast__tools">
          <div className="seg seg--lang" role="group" aria-label={t('aria.lang')}>
            {LOCALES.map((code) => (
              <button
                key={code}
                type="button"
                aria-pressed={locale === code}
                onClick={() => switchLocale(code)}
              >
                {LOCALE_LABEL[code]}
              </button>
            ))}
          </div>

          <div className="seg seg--theme" role="group" aria-label={t('aria.theme')}>
            <button
              type="button"
              aria-pressed={theme === 'night'}
              onClick={() => setTheme('night')}
            >
              NIGHT
            </button>
            <button type="button" aria-pressed={theme === 'day'} onClick={() => setTheme('day')}>
              DAY
            </button>
          </div>

          <button className="btn btn--line btn--sm" type="button" disabled aria-disabled="true">
            {t('nav.login')}
          </button>

          <button
            className="mast__menu"
            type="button"
            aria-expanded={menuOpen}
            aria-label={t('aria.menu')}
            onClick={() => setMenuOpen((v) => !v)}
          >
            <span />
          </button>
        </div>
      </div>

      <div className="menu" aria-hidden={!menuOpen}>
        <div className="menu__inner wrap">
          {NAV_ITEMS.map((item, i) =>
            item.href ? (
              <Link key={item.key} href={item.href}>
                <span>{t(`nav.${item.key}`)}</span>
                <em>{String(i + 1).padStart(2, '0')}</em>
              </Link>
            ) : (
              <a key={item.key} className="nav__todo" aria-disabled="true">
                <span>{t(`nav.${item.key}`)}</span>
                <em>{String(i + 1).padStart(2, '0')}</em>
              </a>
            ),
          )}
        </div>
      </div>
    </header>
  );
}
