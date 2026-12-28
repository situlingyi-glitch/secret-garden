import {useTranslations} from 'next-intl';
import {TICKER_KEYS} from '@/lib/mock';

export function Ticker() {
  const t = useTranslations();
  const items = [...TICKER_KEYS, ...TICKER_KEYS];

  return (
    <div className="ticker" aria-hidden="true">
      <div className="ticker__track">
        {items.map((key, i) => (
          <span className="ticker__item" key={`${key}-${i}`}>
            {t(key)}
          </span>
        ))}
      </div>
    </div>
  );
}
