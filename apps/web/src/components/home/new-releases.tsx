import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import {DRAMA, HOME_NEW} from '@/lib/mock';

export function NewReleases() {
  const t = useTranslations();

  return (
    <section className="section wrap" aria-labelledby="new-title">
      <div className="sec-head">
        <span className="sec-head__idx">{t('new.idx')}</span>
        <div>
          <h2 className="sec-head__title" id="new-title">
            {t('new.title')}
          </h2>
          <div className="sec-head__sub">{t('new.sub')}</div>
        </div>
        <a className="sec-head__more" href="#" aria-disabled="true">
          {t('new.more')}
        </a>
      </div>

      <div className="index-list">
        <div className="index-list__head">
          <span>NO.</span>
          <span>{t('list.title')}</span>
          <span>{t('list.series')}</span>
          <span>{t('list.len')}</span>
          <span>{t('list.rate')}</span>
          <span />
        </div>

        {HOME_NEW.map((key, i) => (
          <Link
            className="index-list__row"
            href={`/watch/${DRAMA.id}/1`}
            key={key}
          >
            <span className="index-list__idx">{String(i + 1).padStart(2, '0')}</span>
            <div>
              <div className="index-list__t">{t(`${key}.t`)}</div>
              <div className="index-list__en">{t(`${key}.en`)}</div>
            </div>
            <span className="index-list__cell">{t(`${key}.g`)}</span>
            <span className="index-list__cell">{t(`${key}.d`)}</span>
            <span className="index-list__cell accent">{t(`${key}.r`)}</span>
            <span className="index-list__go" aria-hidden="true">
              →
            </span>
          </Link>
        ))}
      </div>
    </section>
  );
}
