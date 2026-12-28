import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';

const WATCH_HREF = '/watch/d_8821/4';

interface FooterProps {
  variant: 'home' | 'watch';
}

export function SiteFooter({variant}: FooterProps) {
  const t = useTranslations();

  if (variant === 'watch') {
    return (
      <footer className="foot wrap">
        <div className="foot__grid">
          <div>
            <div className="foot__title">{t('foot.about')}</div>
            <p className="dim" style={{maxWidth: '28ch', fontSize: '12.5px', lineHeight: 1.75}}>
              {t('foot.desc')}
            </p>
          </div>
          <div>
            <div className="foot__title">{t('foot.watch')}</div>
            <div className="foot__list">
              <Link href="/">{t('nav.discover')}</Link>
              <Link href={WATCH_HREF}>{t('nav.series')}</Link>
              <a href="#" aria-disabled="true">
                {t('foot.plans')}
              </a>
            </div>
          </div>
          <div>
            <div className="foot__title">{t('foot.make')}</div>
            <div className="foot__list">
              <a href="#" aria-disabled="true">
                {t('nav.studio')}
              </a>
              <a href="#" aria-disabled="true">
                {t('nav.community')}
              </a>
            </div>
          </div>
          <div>
            <div className="foot__title">{t('foot.legal')}</div>
            <div className="foot__list">
              <a href="#" aria-disabled="true">
                {t('foot.terms')}
              </a>
              <a href="#" aria-disabled="true">
                {t('foot.privacy')}
              </a>
              <a href="#" aria-disabled="true">
                {t('foot.age')}
              </a>
            </div>
          </div>
        </div>
        <div className="foot__mark">SECRET GARDEN</div>
        <div className="foot__bottom">
          <span>© 2026 SECRET GARDEN</span>
          <span>{t('foot.addr')}</span>
        </div>
      </footer>
    );
  }

  return (
    <footer className="foot">
      <div className="wrap">
        <div className="foot__grid">
          <div>
            <div className="foot__title">{t('foot.platform')}</div>
            <ul className="foot__list">
              <li>
                <Link href="/">{t('foot.f1')}</Link>
              </li>
              <li>
                <Link href={WATCH_HREF}>{t('foot.f2')}</Link>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f3')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f4')}
                </a>
              </li>
            </ul>
          </div>
          <div>
            <div className="foot__title">{t('foot.create')}</div>
            <ul className="foot__list">
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f5')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f6')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f7')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f8')}
                </a>
              </li>
            </ul>
          </div>
          <div>
            <div className="foot__title">{t('foot.about')}</div>
            <ul className="foot__list">
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f9')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f10')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f11')}
                </a>
              </li>
              <li>
                <a href="#" aria-disabled="true">
                  {t('foot.f12')}
                </a>
              </li>
            </ul>
          </div>
          <div>
            <div className="foot__title">{t('foot.lang')}</div>
            <p className="dim" style={{fontSize: '13px', lineHeight: 1.7}}>
              {t('foot.note')}
            </p>
          </div>
        </div>
        <div className="foot__bottom">
          <span>{t('foot.copy')}</span>
          <span>SG—02 / NIGHT EDITION</span>
        </div>
      </div>
      <div className="foot__mark" aria-hidden="true">
        SECRET GARDEN
      </div>
    </footer>
  );
}
