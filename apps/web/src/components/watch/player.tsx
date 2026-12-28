'use client';

import {useTranslations} from 'next-intl';
import {Link} from '@/i18n/navigation';
import type {Drama, Episode} from '@/lib/mock';

interface PlayerProps {
  drama: Drama;
  episode: Episode;
  nextEpNo: number;
  progress: number;
  children?: React.ReactNode;
}

export function Player({drama, episode, nextEpNo, progress, children}: PlayerProps) {
  const t = useTranslations();
  const pad = (n: number) => String(n).padStart(2, '0');

  return (
    <section className="player bleed">
      <div className="player__frame">
        <img src={episode.thumb} alt="" width={1600} height={2400} fetchPriority="high" />

        <div className="player__top">
          <Link className="player__back" href="/">
            <span className="arr" aria-hidden="true">
              ←
            </span>{' '}
            <span>{t('w.back')}</span>
          </Link>
          <span className="player__id">S01 · EP.{pad(episode.epNo)}</span>
          <span className="player__series">{t('w.series')}</span>
          <span className="player__age">18+</span>
        </div>

        <button className="player__bigplay" type="button" aria-label={t('aria.play')}>
          <span className="play-tri" aria-hidden="true" />
        </button>

        <div className="player__bottom">
          <div
            className="player__progress"
            role="slider"
            aria-label={t('aria.progress')}
            aria-valuenow={progress}
            aria-valuemin={0}
            aria-valuemax={100}
            tabIndex={0}
          >
            <i style={{width: `${progress}%`}} />
          </div>
          <div className="player__ctrl">
            <button type="button" className="is-on" aria-label={t('aria.play')}>
              <span className="ico ico--tri" aria-hidden="true" />
              <span className="hide-s">{t('w.play')}</span>
            </button>
            <Link href={`/watch/${drama.id}/${nextEpNo}`}>
              <span className="ico ico--sq" aria-hidden="true" />
              <span className="hide-s">{t('w.next')}</span>
            </Link>
            <span className="player__time">
              04:51 / {episode.duration}
            </span>
            <span className="player__ctrl__sp" />
            <button type="button" className="hide-s">
              {t('w.cc')}
            </button>
            <button type="button" className="is-on">
              4K
            </button>
            <button type="button" aria-label={t('aria.fullscreen')}>
              <span className="ico ico--sq" aria-hidden="true" />
            </button>
          </div>
        </div>

        {children}
      </div>
    </section>
  );
}
