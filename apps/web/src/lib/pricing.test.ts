import {describe, expect, it} from 'vitest';
import {seriesQuote, shortfall, singleEpisodeQuote} from './pricing';

const POLICY = {episodeCredits: 50, seriesDiscount: 0.8};

describe('解锁报价（PRD 6.4）', () => {
  it('单集价 = 单价', () => {
    const quote = singleEpisodeQuote(POLICY, false);
    expect(quote.credits).toBe(50);
    expect(quote.episodes).toBe(1);
    expect(quote.savings).toBe(0);
  });

  it('已解锁的单集不重复计费', () => {
    expect(singleEpisodeQuote(POLICY, true).credits).toBe(0);
  });

  it('整剧 = 剩余集数 × 单价 × 8 折', () => {
    // 8 集、其中 4 集免费可看 → 剩 4 集：4 × 50 × 0.8 = 160，原价 200，省 40
    const quote = seriesQuote(POLICY, 8, 4);
    expect(quote.episodes).toBe(4);
    expect(quote.listCredits).toBe(200);
    expect(quote.credits).toBe(160);
    expect(quote.savings).toBe(40);
  });

  it('整剧全部已解锁时为 0', () => {
    expect(seriesQuote(POLICY, 8, 8).credits).toBe(0);
  });

  it('差额用于余额不足引导（M3-7）', () => {
    expect(shortfall(120, 160)).toBe(40);
    expect(shortfall(270, 160)).toBe(0);
  });
});
