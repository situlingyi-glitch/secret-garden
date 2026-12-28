import type {CountryPolicy, Episode, Viewer} from './mock';

export type EpisodeAccess = 'guest_free' | 'login_required' | 'locked' | 'unlocked';

/**
 * 三层免费额度判定（PRD 4.5）：
 * 游客前 N 集、注册用户前 M 集、已解锁集不受额度限制。
 * 真实实现由服务端 `GET /dramas/:id` 返回 state，这里只做前端兜底展示。
 */
export function episodeAccess(
  ep: Episode,
  viewer: Viewer,
  policy: CountryPolicy,
): EpisodeAccess {
  if (viewer.unlockedEpisodes.includes(ep.epNo)) return 'unlocked';
  if (viewer.kind === 'guest') {
    if (ep.epNo <= policy.guestFreeEpisodes) return 'guest_free';
    return ep.epNo <= policy.freeEpisodes ? 'login_required' : 'locked';
  }
  return ep.epNo <= policy.freeEpisodes ? 'guest_free' : 'locked';
}
