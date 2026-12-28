/**
 * Mock 数据层：字段口径对齐 arch/API-OUTLINE.md 的 `GET /dramas/:id`
 * 与 `POST /unlocks/quote`，后续替换为真实请求时页面组件无需改动。
 */

export type AgeRating = '18+' | '16+';

export interface CountryPolicy {
  /** 游客可看集数 */
  guestFreeEpisodes: number;
  /** 注册用户可看集数 */
  freeEpisodes: number;
  /** 单集积分价 */
  episodeCredits: number;
  /** 整剧折扣 */
  seriesDiscount: number;
}

export interface Entitlement {
  scope: 'none' | 'episode' | 'series';
  unlockedEpisodes: number[];
  /** 整剧权益覆盖到第几集（购买时快照） */
  coveredThroughEpNo: number;
  /** 购买后新增集数，需 series_extension 补购 */
  newEpisodesSince: number;
}

export interface Episode {
  id: string;
  dramaId: string;
  epNo: number;
  titleKey: string;
  duration: string;
  thumb: string;
}

export interface Drama {
  id: string;
  slug: string;
  titleKey: string;
  enTitleKey: string;
  totalEpisodes: number;
  ageRating: AgeRating;
  score: string;
  poster: string;
  hero: string;
  episodes: Episode[];
  countryPolicy: CountryPolicy;
  entitlement: Entitlement;
}

export interface Viewer {
  kind: 'guest' | 'member';
  nickname: string;
  credits: number;
  /** 已解锁集号（含整剧覆盖） */
  unlockedEpisodes: number[];
}

export const COUNTRY_POLICY: CountryPolicy = {
  guestFreeEpisodes: 3,
  freeEpisodes: 4,
  episodeCredits: 50,
  seriesDiscount: 0.8,
};

// 与设计稿 watch.html 一致的时长与封面
const EPISODE_SEED: Array<[number, string, string, string]> = [
  [1, 'w.ep1', '11:58', '/img/wide-car.jpg'],
  [2, 'w.ep2', '12:20', '/img/poster-lift.jpg'],
  [3, 'w.ep3', '12:04', '/img/poster-night.jpg'],
  [4, 'w.ep4', '12:40', '/img/poster-door.jpg'],
  [5, 'w.ep5', '12:12', '/img/poster-orchid.jpg'],
  [6, 'w.ep6', '12:31', '/img/poster-suit.jpg'],
  [7, 'w.ep7', '12:08', '/img/poster-lift.jpg'],
  [8, 'w.ep8', '13:02', '/img/hero.jpg'],
];

export const DRAMA: Drama = {
  id: 'd_8821',
  slug: 'the-night-you-left',
  titleKey: 'w.series',
  enTitleKey: 'p1.en',
  totalEpisodes: EPISODE_SEED.length,
  ageRating: '18+',
  score: '9.2',
  poster: '/img/poster-night.jpg',
  hero: '/img/hero.jpg',
  episodes: EPISODE_SEED.map(([epNo, titleKey, duration, thumb]) => ({
    id: `e_${epNo}`,
    dramaId: 'd_8821',
    epNo,
    titleKey,
    duration,
    thumb,
  })),
  countryPolicy: COUNTRY_POLICY,
  entitlement: {
    scope: 'none',
    unlockedEpisodes: [],
    coveredThroughEpNo: 0,
    newEpisodesSince: 0,
  },
};

/** 游客：按 device_id 免费 3 集 */
export const GUEST_VIEWER: Viewer = {
  kind: 'guest',
  nickname: 'guest',
  credits: 0,
  unlockedEpisodes: [],
};

/** 注册用户：mock 余额 270 积分（对齐 API 示例），暂未解锁任何集 */
export const MEMBER_VIEWER: Viewer = {
  kind: 'member',
  nickname: 'lin',
  credits: 270,
  unlockedEpisodes: [],
};

export function getDrama(id: string): Drama | null {
  return id === DRAMA.id ? DRAMA : null;
}

export function getEpisode(drama: Drama, epNo: number): Episode | null {
  return drama.episodes.find((ep) => ep.epNo === epNo) ?? null;
}

/** 首页「本周热榜 / 继续观看 / 新上线」用的展示位，内容键复用设计稿词条 */
export const HOME_POSTERS = [
  {key: 'p1', poster: '/img/poster-night.jpg', num: '01', flag: 'VIP', score: '9.2'},
  {key: 'p2', poster: '/img/poster-orchid.jpg', num: '02', flag: '', score: '8.8'},
  {key: 'p3', poster: '/img/poster-door.jpg', num: '03', flag: 'NEW', score: '8.6'},
  {key: 'p4', poster: '/img/poster-lift.jpg', num: '04', flag: '', score: '8.4'},
] as const;

export const HOME_CONTINUE = [
  {key: 'r1', progress: 68, poster: '/img/poster-night.jpg', ep: 'EP.04 / 08'},
  {key: 'r2', progress: 32, poster: '/img/poster-orchid.jpg', ep: 'EP.02 / 06'},
  {key: 'r3', progress: 6, poster: '/img/poster-door.jpg', ep: 'EP.01 / 04'},
  {key: 'r4', progress: 45, poster: '/img/wide-car.jpg', ep: 'SHORT / 18′'},
] as const;

export const HOME_NEW = ['n1', 'n2', 'n3', 'n4', 'n5', 'n6'] as const;

export const HOME_NOTES = ['band.n1', 'band.n2', 'band.n3'] as const;

export const TICKER_KEYS = ['t1', 't2', 't3', 't4', 't5'] as const;
