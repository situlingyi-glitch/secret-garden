'use client';

import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import type {Drama} from '@/lib/mock';
import {episodeAccess} from '@/lib/access';
import type {Viewer} from '@/lib/mock';

interface EpisodeRailProps {
  drama: Drama;
  currentEp: number;
  viewer: Viewer;
  unlockedEpisodes: number[];
}

export function EpisodeRail({drama, currentEp, viewer, unlockedEpisodes}: EpisodeRailProps) {
  const t = useTranslations();
  const policy = drama.countryPolicy;

  return (
    <aside className="watch__rail">
      <div className="eprail__head">
        <b>{t('w.eplist')}</b>
        <span className="mono faint">S01</span>
      </div>

      {drama.episodes.map((ep) => {
        const access = episodeAccess(ep, viewer, policy);
        const locked = access === 'locked' || access === 'login_required';
        const isOn = ep.epNo === currentEp;

        return (
          <Link
            key={ep.epNo}
            className={`eprail__item${isOn ? ' is-on' : ''}${locked ? ' is-locked' : ''}`}
            href={`/watch/${drama.id}/${ep.epNo}`}
            aria-current={isOn ? 'page' : undefined}
          >
            <span className="eprail__n">{String(ep.epNo).padStart(2, '0')}</span>
            <span className="eprail__thumb">
              <img src={ep.thumb} alt="" width={1600} height={2400} loading="lazy" />
              {locked ? (
                <span className="eprail__lock">
                  <span className="lock-ico" aria-hidden="true" />
                </span>
              ) : null}
            </span>
            <span>
              <span className="eprail__t">{t(ep.titleKey)}</span>
              <span className="eprail__d">
                {ep.duration}
                {isOn ? ` · ${t('w.now')}` : ''}
              </span>
            </span>
            {locked ? <span className="eprail__vip">{policy.episodeCredits} PTS</span> : <span />}
          </Link>
        );
      })}

      <p className="rail-note">{t('w.note')}</p>
    </aside>
  );
}
