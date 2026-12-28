import type {Metadata} from 'next';
import {notFound} from 'next/navigation';
import {getTranslations, setRequestLocale} from 'next-intl/server';
import {SiteFooter} from '@/components/site-footer';
import {WatchScreen} from '@/components/watch/watch-screen';
import {getDrama, getEpisode} from '@/lib/mock';
import {routing} from '@/i18n/routing';

interface PageProps {
  params: Promise<{locale: string; dramaId: string; ep: string}>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

export function generateStaticParams() {
  const drama = getDrama('d_8821');
  if (!drama) return [];
  return drama.episodes.map((ep) => ({dramaId: drama.id, ep: String(ep.epNo)}));
}

export async function generateMetadata({params}: PageProps): Promise<Metadata> {
  const {locale, dramaId, ep} = await params;
  const t = await getTranslations({locale});
  const drama = getDrama(dramaId);
  const episode = drama ? getEpisode(drama, Number(ep)) : null;

  const title = episode ? `EP.${String(episode.epNo).padStart(2, '0')} ${t(episode.titleKey)}` : t('page.home');

  return {
    title,
    description: t('w.syn'),
    alternates: {
      canonical: `/${locale}/watch/${dramaId}/${ep}`,
      languages: Object.fromEntries([
        ...routing.locales.map((l) => [l, `/${l}/watch/${dramaId}/${ep}`]),
        ['x-default', `/zh/watch/${dramaId}/${ep}`],
      ]),
    },
  };
}

export default async function WatchPage({params, searchParams}: PageProps) {
  const {locale, dramaId, ep} = await params;
  setRequestLocale(locale);

  const drama = getDrama(dramaId);
  const epNo = Number(ep);
  if (!drama || !Number.isInteger(epNo) || !getEpisode(drama, epNo)) notFound();

  const query = await searchParams;
  const rawState = query.state;
  const stateParam = typeof rawState === 'string' ? rawState : undefined;

  return (
    <>
      <WatchScreen drama={drama} epNo={epNo} stateParam={stateParam} />
      <SiteFooter variant="watch" />
    </>
  );
}
