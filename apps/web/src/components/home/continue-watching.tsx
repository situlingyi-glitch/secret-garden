import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import {DRAMA, HOME_CONTINUE} from '@/lib/mock';

const EP_OF: Record<string, number> = {r1: 4, r2: 2, r3: 1, r4: 4};

export function ContinueWatching() {
  const t = useTranslations();

  return (
    <section className="section wrap" aria-labelledby="cont-title">
      <div className="sec-head">
        <span className="sec-head__idx">{t('cont.idx')}</span>
        <div>
          <h2 className="sec-head__title" id="cont-title">
            {t('cont.title')}
          </h2>
          <div className="sec-head__sub">{t('cont.sub')}</div>
        </div>
        <a className="sec-head__more" href="#" aria-disabled="true">
          {t('cont.more')}
        </a>
      </div>

      <div className="rows">
        {HOME_CONTINUE.map((item, i) => (
          <Link className="row" href={`/watch/${DRAMA.id}/${EP_OF[item.key]}`} key={item.key}>
            <span className="row__idx">{String(i + 1).padStart(2, '0')}</span>
            <div className="row__thumb">
              <img src={item.poster} alt="" width={1600} height={2280} loading="lazy" />
              <span className="row__prog">
                <i style={{width: `${item.progress}%`}} />
              </span>
            </div>
            <div>
              <div className="row__title">{t(`cont.${item.key}.t`)}</div>
              <div className="row__meta">{t(`cont.${item.key}.meta`)}</div>
              <div className="row__sub">{t(`cont.${item.key}.sub`)}</div>
            </div>
            <span className="row__ep">{item.ep}</span>
            <span className="row__play" aria-hidden="true">
              <i className="play-tri" />
            </span>
          </Link>
        ))}
      </div>
    </section>
  );
}
