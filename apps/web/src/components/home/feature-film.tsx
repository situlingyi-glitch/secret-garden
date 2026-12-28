import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import {DRAMA} from '@/lib/mock';

export function FeatureFilm() {
  const t = useTranslations();

  return (
    <section className="feature bleed" aria-labelledby="feat-title">
      <div className="feature__media">
        <img src="/img/wide-car.jpg" alt="" width={2560} height={1320} loading="lazy" />
      </div>
      <div className="feature__cap">
        <span className="feature__label">{t('feat.label')}</span>
        <h2 className="feature__title" id="feat-title">
          {t('feat.title')}
        </h2>
        <p className="feature__body">{t('feat.body')}</p>
        <div className="feature__foot">
          <Link className="btn btn--solid btn--sm" href={`/watch/${DRAMA.id}/4`}>
            <span>{t('feat.cta')}</span>
            <span aria-hidden="true">{t('arrow')}</span>
          </Link>
          <span>{t('feat.meta')}</span>
        </div>
      </div>
    </section>
  );
}
