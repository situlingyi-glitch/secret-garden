import {useTranslations} from 'next-intl';
import {HOME_NOTES} from '@/lib/mock';

export function EditorialBand() {
  const t = useTranslations();

  return (
    <section className="band">
      <div className="wrap band__grid">
        <figure className="band__media">
          <img src="/img/poster-suit.jpg" alt="" width={1600} height={2280} loading="lazy" />
          <figcaption className="band__cap">{t('band.cap')}</figcaption>
        </figure>

        <div className="band__copy">
          <div>
            <span className="band__label">{t('band.label')}</span>
            <blockquote className="band__quote">{t('band.quote')}</blockquote>
            <p className="band__body">{t('band.body')}</p>

            <div className="band__notes">
              {HOME_NOTES.map((key, i) => (
                <a className="band__note" href="#" aria-disabled="true" key={key}>
                  <span className="mono">{String(i + 1).padStart(2, '0')}</span>
                  <b>{t(key)}</b>
                  <span className="mono">{['P.24', 'P.38', 'P.56'][i]}</span>
                </a>
              ))}
            </div>
          </div>

          <div className="band__foot">
            <a className="btn btn--line" href="#" aria-disabled="true">
              {t('band.cta')}
            </a>
            <span className="band__sig">{t('band.sig')}</span>
          </div>
        </div>
      </div>
    </section>
  );
}
