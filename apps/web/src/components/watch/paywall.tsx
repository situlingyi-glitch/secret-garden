'use client';

import {useTranslations} from 'next-intl';
import type {Drama} from '@/lib/mock';
import {seriesQuote, singleEpisodeQuote} from '@/lib/pricing';

export type UnlockPlan = 'episode' | 'series';

interface PaywallProps {
  drama: Drama;
  epNo: number;
  credits: number;
  unlockedEpisodes: number[];
  plan: UnlockPlan;
  onPlanChange: (plan: UnlockPlan) => void;
  pending: boolean;
  mode: 'unlock' | 'off';
  notified: boolean;
  onUnlock: (credits: number) => void;
  onNotify: () => void;
}

export function Paywall({
  drama,
  epNo,
  credits,
  unlockedEpisodes,
  plan,
  onPlanChange,
  pending,
  mode,
  notified,
  onUnlock,
  onNotify,
}: PaywallProps) {
  const t = useTranslations();
  const policy = {
    episodeCredits: drama.countryPolicy.episodeCredits,
    seriesDiscount: drama.countryPolicy.seriesDiscount,
  };
  // 免费集已在额度内，整剧只对「剩余未解锁集」计价（PRD 6.4）
  const owned = drama.countryPolicy.freeEpisodes + unlockedEpisodes.length;
  const single = singleEpisodeQuote(policy, unlockedEpisodes.includes(epNo));
  const series = seriesQuote(policy, drama.totalEpisodes, owned);
  const quote = plan === 'episode' ? single : series;
  const insufficient = quote.credits > credits;

  if (mode === 'off') {
    return (
      <div className="paywall">
        <div className="paywall__k">EP.{String(epNo).padStart(2, '0')}</div>
        <h2 className="paywall__t">{t('w.pay.off.t')}</h2>
        <p className="paywall__sub">{t('w.pay.off.s')}</p>

        <button
          className="btn btn--solid paywall__cta"
          type="button"
          onClick={onNotify}
          disabled={notified}
          aria-pressed={notified}
        >
          {notified ? t('w.pay.off.done') : t('w.pay.off.cta')}
        </button>

        <a className="btn btn--line paywall__alt" href="#" aria-disabled="true">
          {t('w.pay.off.fav')}
        </a>
      </div>
    );
  }

  return (
    <div className="paywall">
      <div className="paywall__k">{t('w.pay.k')}</div>
      <h2 className="paywall__t">
        <span>{t('w.pay.t1')}</span>
        <br />
        <span>{t('w.pay.t2')}</span>
      </h2>
      <p className="paywall__sub">
        {t('w.pay.sub')} · {t('w.pay.progress')}
      </p>

      <div className="plans" role="radiogroup" aria-label={t('aria.plans')}>
        <div
          className={`plan${plan === 'episode' ? ' is-on' : ''}`}
          role="radio"
          aria-checked={plan === 'episode'}
          tabIndex={0}
          onClick={() => onPlanChange('episode')}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') onPlanChange('episode');
          }}
        >
          <span className="plan__radio" aria-hidden="true" />
          <span className="plan__n">
            <span>{t('w.pay.single')}</span>
            <small>{t('w.pay.singleNote')}</small>
          </span>
          <span className="plan__p">
            <sup>{t('w.pay.pts')}</sup>
            {single.credits}
          </span>
        </div>

        <div
          className={`plan${plan === 'series' ? ' is-on' : ''}`}
          role="radio"
          aria-checked={plan === 'series'}
          tabIndex={0}
          onClick={() => onPlanChange('series')}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') onPlanChange('series');
          }}
        >
          <span className="plan__radio" aria-hidden="true" />
          <span className="plan__n">
            <span>{t('w.pay.series')}</span>
            <small>{t('w.pay.seriesNote')}</small>
          </span>
          <span className="plan__p">
            <sup>{t('w.pay.pts')}</sup>
            {series.credits}
          </span>
        </div>
      </div>

      <div className="paywall__balance">
        <span>{t('w.pay.balance')}</span>
        <span>
          <b>{credits}</b> {t('w.pay.credit')}
          {insufficient ? (
            <em className="paywall__short" style={{fontStyle: 'normal'}}>
              {' '}
              · {t('w.pay.shortfall')}
            </em>
          ) : null}
        </span>
      </div>

      <button
        className={`btn btn--solid paywall__cta${pending ? ' is-loading' : ''}`}
        type="button"
        onClick={() => onUnlock(quote.credits)}
        disabled={pending || insufficient || quote.credits === 0}
      >
        <span>
          {pending
            ? t('w.pay.unlocking')
            : plan === 'episode'
              ? t('w.pay.cta')
              : t('w.pay.ctaSeries')}
        </span>
        <span className="arr" aria-hidden="true">
          →
        </span>
      </button>

      <a className="btn btn--line paywall__alt" href="#" aria-disabled="true">
        {t('w.pay.alt')}
      </a>

      <p className="paywall__fine">{t('w.pay.fine')}</p>
    </div>
  );
}
