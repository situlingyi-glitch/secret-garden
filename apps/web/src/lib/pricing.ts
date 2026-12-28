/**
 * 解锁报价，口径对齐 PRD 6.4 与 API-OUTLINE `POST /unlocks/quote`：
 * 单集 = 单价；整剧 = 剩余集数 × 单价 × 折扣（对已解锁集不重复计费）。
 */
export interface PricingPolicy {
  episodeCredits: number;
  seriesDiscount: number;
}

export interface Quote {
  scope: 'episode' | 'series';
  episodes: number;
  credits: number;
  /** 未打折前的积分，用于展示「省 N」 */
  listCredits: number;
  savings: number;
}

export function singleEpisodeQuote(
  policy: PricingPolicy,
  unlocked: boolean,
): Quote {
  return {
    scope: 'episode',
    episodes: unlocked ? 0 : 1,
    credits: unlocked ? 0 : policy.episodeCredits,
    listCredits: unlocked ? 0 : policy.episodeCredits,
    savings: 0,
  };
}

export function seriesQuote(
  policy: PricingPolicy,
  totalEpisodes: number,
  unlockedEpisodes: number,
): Quote {
  const remaining = Math.max(totalEpisodes - unlockedEpisodes, 0);
  const listCredits = remaining * policy.episodeCredits;
  const credits = Math.round(listCredits * policy.seriesDiscount);
  return {
    scope: 'series',
    episodes: remaining,
    credits,
    listCredits,
    savings: listCredits - credits,
  };
}

export function shortfall(balance: number, credits: number): number {
  return Math.max(credits - balance, 0);
}
