import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import {DRAMA, HOME_POSTERS} from '@/lib/mock';

export function HotList() {
  const t = useTranslations();

  return (
    <section className="section wrap" aria-labelledby="week-title">
      <div className="sec-head">
        <span className="sec-head__idx">{t('week.idx')}</span>
        <div>
          <h2 className="sec-head__title" id="week-title">
            {t('week.title')}
          </h2>
          <div className="sec-head__sub">{t('week.sub')}</div>
        </div>
        <a className="sec-head__more" href="#" aria-disabled="true">
          {t('week.more')}
        </a>
      </div>

      <div className="posters">
        {HOME_POSTERS.map((item) => (
          <Link className="poster reveal" href={`/watch/${DRAMA.id}/1`} key={item.key}>
            <div className="poster__frame">
              <img src={item.poster} alt="" width={1600} height={2280} loading="lazy" />
              <span className="poster__num">{item.num}</span>
              {item.flag ? <span className="poster__flag">{item.flag}</span> : null}
              <span className="poster__play" aria-hidden="true">
                <i className="play-tri" />
              </span>
            </div>
            <div className="poster__cap">
              <div>
                <div className="poster__t">{t(`${item.key}.t`)}</div>
                <div className="poster__en">{t(`${item.key}.en`)}</div>
                <div className="poster__en">{t(`${item.key}.meta`)}</div>
              </div>
              <span className="poster__score">{item.score}</span>
            </div>
          </Link>
        ))}
      </div>
    </section>
  );
}
