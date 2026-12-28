import {defineRouting} from 'next-intl/routing';

// 首发 3 语（zh / en / ar），locale 决定界面文案与排版方向；
// region（内容池、支付、合规）由服务端按 IP + 账户偏好判定，前端不参与。
export const routing = defineRouting({
  locales: ['zh', 'en', 'ar'],
  defaultLocale: 'zh',
  localePrefix: 'always',
  // 语言由 URL / 用户显式选择决定，不做 Accept-Language 自动跳转，避免切换后被重置
  localeDetection: false,
});

export type Locale = (typeof routing.locales)[number];
