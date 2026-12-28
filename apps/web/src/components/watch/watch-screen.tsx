'use client';

import {useEffect, useMemo, useState} from 'react';
import {useTranslations} from 'next-intl';
import {Link, usePathname, useRouter} from '@/i18n/navigation';
import {GUEST_VIEWER, MEMBER_VIEWER, type Drama, type Viewer} from '@/lib/mock';
import {episodeAccess} from '@/lib/access';
import {EpisodeRail} from './episode-rail';
import {Paywall, type UnlockPlan} from './paywall';
import {Player} from './player';

export type WatchState = 'default' | 'locked' | 'loading' | 'error' | 'guest' | 'unavailable';

const STATES: WatchState[] = ['default', 'locked', 'loading', 'error', 'guest', 'unavailable'];

function normalizeState(value?: string): WatchState | undefined {
  return STATES.includes(value as WatchState) ? (value as WatchState) : undefined;
}

interface WatchScreenProps {
  drama: Drama;
  epNo: number;
  stateParam?: string;
}

export function WatchScreen({drama, epNo, stateParam}: WatchScreenProps) {
  const t = useTranslations();
  const router = useRouter();
  const pathname = usePathname();

  const episode = useMemo(
    () => drama.episodes.find((ep) => ep.epNo === epNo) ?? drama.episodes[0],
    [drama, epNo],
  );

  // mock 账户状态：余额与已解锁集在本次会话内有效，真实实现走 /unlocks
  const [credits, setCredits] = useState(MEMBER_VIEWER.credits);
  const [unlocked, setUnlocked] = useState<number[]>([]);
  const [plan, setPlan] = useState<UnlockPlan>('episode');
  const [pending, setPending] = useState(false);
  const [notified, setNotified] = useState(false);
  // URL ?state= 用于走查各态；解锁成功后本地接管
  const [override, setOverride] = useState<WatchState | undefined>(() => normalizeState(stateParam));

  useEffect(() => {
    setOverride(normalizeState(stateParam));
  }, [stateParam]);

  const member: Viewer = useMemo(
    () => ({...MEMBER_VIEWER, credits, unlockedEpisodes: unlocked}),
    [credits, unlocked],
  );

  const viewer: Viewer = (override ?? 'default') === 'guest' ? GUEST_VIEWER : member;
  const access = episodeAccess(episode, viewer, drama.countryPolicy);

  const derived: WatchState =
    access === 'locked' ? 'locked' : access === 'login_required' ? 'guest' : 'default';
  const state = override ?? derived;

  useEffect(() => {
    document.body.dataset.state = state;
    return () => {
      delete document.body.dataset.state;
    };
  }, [state]);

  const prevEp = drama.episodes.find((ep) => ep.epNo === epNo - 1);
  const nextEp = drama.episodes.find((ep) => ep.epNo === epNo + 1);
  const pad = (n: number) => String(n).padStart(2, '0');

  function handleUnlock(cost: number) {
    if (pending || cost <= 0 || cost > credits) return;
    setPending(true);
    window.setTimeout(() => {
      setCredits((value) => value - cost);
      setUnlocked((prev) =>
        plan === 'episode'
          ? Array.from(new Set([...prev, epNo]))
          : drama.episodes.map((ep) => ep.epNo),
      );
      setPending(false);
      setOverride('default');
      router.replace(pathname);
    }, 600);
  }

  return (
    <main>
      <Player
        drama={drama}
        episode={episode}
        nextEpNo={nextEp ? nextEp.epNo : epNo}
        progress={state === 'default' ? 38 : 0}
      >
        <div className="player__overlay player__overlay--locked" data-for="locked">
          <Paywall
            drama={drama}
            epNo={epNo}
            credits={credits}
            unlockedEpisodes={unlocked}
            plan={plan}
            onPlanChange={setPlan}
            pending={pending}
            mode={state === 'unavailable' ? 'off' : 'unlock'}
            notified={notified}
            onUnlock={handleUnlock}
            onNotify={() => setNotified(true)}
          />
        </div>

        <div className="player__overlay player__overlay--loading" data-for="loading">
          <div className="loadbox">
            <span className="spinner" aria-hidden="true" />
            <p>{t('w.load', {no: pad(epNo)})}</p>
          </div>
        </div>

        <div className="player__overlay player__overlay--error" data-for="error">
          <div className="errbox">
            <b>{t('w.err.t')}</b>
            <p>{t('w.err.sub', {time: '04:51'})}</p>
            <Link className="btn btn--solid" href={`/watch/${drama.id}/${epNo}?state=default`}>
              {t('w.err.retry')}
            </Link>
          </div>
        </div>

        <div className="player__overlay player__overlay--guest" data-for="guest">
          <div className="errbox">
            <b>{t('w.guest.t')}</b>
            <p>{t('w.guest.sub')}</p>
            <button className="btn btn--solid" type="button" disabled aria-disabled="true">
              {t('w.guest.cta')}
            </button>
          </div>
        </div>
      </Player>

      <section className="wrap watch__grid">
        <div className="watch__main">
          <div className="watch__eyebrow mono">
            <span>EP.{pad(epNo)}</span>
            <span aria-hidden="true">/</span>
            <span>{t('w.meta.date')}</span>
            <span aria-hidden="true">/</span>
            <span>{t('w.meta.len')}</span>
          </div>

          <h1 className="watch__title">{t('w.title')}</h1>
          <p className="watch__syn">{t('w.syn')}</p>

          <div className="watch__meta mono">
            <span>{t('w.cast')}</span>
            <span aria-hidden="true">·</span>
            <span>{t('w.director')}</span>
            <span aria-hidden="true">·</span>
            <span>{t('w.tags')}</span>
          </div>

          <div className="watch__nav">
            {prevEp ? (
              <Link className="epnav" href={`/watch/${drama.id}/${prevEp.epNo}`}>
                <span className="arr" aria-hidden="true">
                  ←
                </span>{' '}
                <span>
                  EP.{pad(prevEp.epNo)} {t(prevEp.titleKey)}
                </span>
              </Link>
            ) : (
              <span className="epnav is-off" aria-disabled="true">
                <span className="arr" aria-hidden="true">
                  ←
                </span>{' '}
                EP.{pad(epNo)}
              </span>
            )}

            {nextEp ? (
              <Link className="epnav" href={`/watch/${drama.id}/${nextEp.epNo}`}>
                <span>
                  EP.{pad(nextEp.epNo)} {t(nextEp.titleKey)}
                </span>{' '}
                <span className="arr" aria-hidden="true">
                  →
                </span>
              </Link>
            ) : (
              <span className="epnav is-off" aria-disabled="true">
                EP.{pad(epNo)}
              </span>
            )}
          </div>
        </div>

        <EpisodeRail drama={drama} currentEp={epNo} viewer={viewer} unlockedEpisodes={unlocked} />
      </section>

      <div className="wrap statebar">
        <span className="statebar__k">{t('state.k')}</span>
        {STATES.map((s) => (
          <Link
            key={s}
            href={`/watch/${drama.id}/${epNo}?state=${s}`}
            aria-current={s === state ? 'true' : undefined}
          >
            {t(`state.${s}`)}
          </Link>
        ))}
        <span className="statebar__k" style={{marginInlineStart: 'auto'}}>
          {t('state.hint')}
        </span>
      </div>
    </main>
  );
}
