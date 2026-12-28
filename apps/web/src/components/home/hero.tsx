import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import {DRAMA} from '@/lib/mock';

export function Hero() {
  const t = useTranslations();

  return (
    <section className="hero wrap">
      <div className="hero__grid">
        <div className="hero__copy">
          <span className="eyebrow">{t('hero.eyebrow')}</span>

          <h1 className="hero__title">
            <span className="l1">{t('hero.title1')}</span>
            <span className="l2">{t('hero.title2')}</span>
          </h1>

          <div className="hero__meta mono">
            <span>{t('hero.m1')}</span>
            <span className="sep" />
            <span>{t('hero.m2')}</span>
            <span className="sep" />
            <span>{t('hero.m3')}</span>
            <span className="sep" />
            <span>{t('hero.m4')}</span>
          </div>

          <p className="hero__syn">{t('hero.syn')}</p>

          <div className="hero__cta">
            <Link className="btn btn--solid" href={`/watch/${DRAMA.id}/1`}>
              <span>{t('hero.play')}</span>
              <span aria-hidden="true">{t('arrow')}</span>
            </Link>
            <a className="btn btn--ghost" href="#" aria-disabled="true">
              {t('hero.trailer')}
            </a>
          </div>

          <div className="hero__eps">
            <span className="u-label">{t('hero.eps')}</span>
            {DRAMA.episodes.map((ep) => (
              <Link
                key={ep.epNo}
                className={`ep${ep.epNo === 1 ? ' is-on' : ''}`}
                href={`/watch/${DRAMA.id}/${ep.epNo}`}
              >
                {String(ep.epNo).padStart(2, '0')}
              </Link>
            ))}
          </div>

          <p className="hero__cast mono">{t('hero.cast')}</p>

          <div className="hero__stats">
            <div className="hero__stat">
              <b>9.2</b>
              <span>{t('hero.stat1')}</span>
            </div>
            <div className="hero__stat">
              <b>#1</b>
              <span>{t('hero.stat2')}</span>
            </div>
            <div className="hero__stat">
              <b>18+</b>
              <span>{t('hero.stat3')}</span>
            </div>
          </div>
        </div>

        <figure className="hero__media">
          <div className="hero__frame">
            <img
              src="/img/hero.jpg"
              alt=""
              width={1680}
              height={2120}
              fetchPriority="high"
            />
            <span className="hero__age">{t('hero.age')}</span>
            <span className="hero__vert" aria-hidden="true">
              SHOT ON 35MM — NO CGI
            </span>
          </div>
          <figcaption className="hero__figcap mono">
            <span>{t('hero.figcap')}</span>
            <span>4:5 · 35MM</span>
          </figcaption>
        </figure>
      </div>
    </section>
  );
}
