import fs from 'node:fs';
import path from 'node:path';
import {describe, expect, it} from 'vitest';

const MESSAGES_DIR = path.resolve(process.cwd(), 'messages');
const LOCALES = ['zh', 'en', 'ar'] as const;

type Messages = Record<string, unknown>;

function load(locale: string): Messages {
  return JSON.parse(fs.readFileSync(path.join(MESSAGES_DIR, `${locale}.json`), 'utf8')) as Messages;
}

function flatten(value: unknown, prefix = ''): string[] {
  if ( typeof value !== 'object' || value === null) return [prefix];
  return Object.entries(value as Messages).flatMap(([key, child]) =>
    flatten(child, prefix ? `${prefix}.${key}` : key),
  );
}

describe('i18n 词条', () => {
  const base = flatten(load('zh')).sort();

  it.each(LOCALES)('%s 与中文键集合完全一致', (locale) => {
    expect(flatten(load(locale)).sort()).toEqual(base);
  });

  it('首页与播放页所需词条齐全', () => {
    for (const key of ['hero.title1', 'week.title', 'band.quote', 'cont.r1.t', 'feat.title', 'n6.t', 'w.pay.cta', 'w.pay.off.t', 'w.ep8', 'state.unavailable', 'aria.nav']) {
      expect(base).toContain(key);
    }
  });

  it('阿语词条为阿拉伯文而非中文占位', () => {
    const ar = load('ar') as {w: {pay: {t2: string}; title: string}};
    expect(ar.w.pay.t2).toMatch(/[\u0600-\u06FF]/);
    expect(ar.w.title).toMatch(/[\u0600-\u06FF]/);
  });

  it('无空词条', () => {
    for (const locale of LOCALES) {
      const flat = flatten(load(locale));
      expect(flat.every((key) => key.length > 0)).toBe(true);
    }
  });
});
