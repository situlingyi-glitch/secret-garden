import {describe, expect, it} from 'vitest';
import {episodeAccess} from './access';
import {COUNTRY_POLICY, GUEST_VIEWER, MEMBER_VIEWER, type Episode} from './mock';

const ep = (epNo: number): Episode => ({
  id: `e_${epNo}`,
  dramaId: 'd_8821',
  epNo,
  titleKey: `w.ep${epNo}`,
  duration: '12:00',
  thumb: '/img/poster-door.jpg',
});

const policy = COUNTRY_POLICY;

describe('三层免费额度（PRD 4.5）', () => {
  it('游客只能看前 3 集，第 4 集要求登录', () => {
    expect(episodeAccess(ep(1), GUEST_VIEWER, policy)).toBe('guest_free');
    expect(episodeAccess(ep(3), GUEST_VIEWER, policy)).toBe('guest_free');
    expect(episodeAccess(ep(4), GUEST_VIEWER, policy)).toBe('login_required');
    expect(episodeAccess(ep(5), GUEST_VIEWER, policy)).toBe('locked');
  });

  it('注册用户可看前 4 集，第 5 集起锁', () => {
    expect(episodeAccess(ep(4), MEMBER_VIEWER, policy)).toBe('guest_free');
    expect(episodeAccess(ep(5), MEMBER_VIEWER, policy)).toBe('locked');
  });

  it('已解锁集不受免费额度限制', () => {
    const viewer = {...MEMBER_VIEWER, unlockedEpisodes: [5, 6]};
    expect(episodeAccess(ep(5), viewer, policy)).toBe('unlocked');
    expect(episodeAccess(ep(6), viewer, policy)).toBe('unlocked');
    expect(episodeAccess(ep(7), viewer, policy)).toBe('locked');
  });

  it('游客即使有解锁记录也按游客额度判定', () => {
    expect(episodeAccess(ep(5), GUEST_VIEWER, policy)).toBe('locked');
  });
});
