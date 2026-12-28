import type {Metadata} from 'next';
import {getTranslations, setRequestLocale} from 'next-intl/server';
import {SiteFooter} from '@/components/site-footer';
import {ContinueWatching} from '@/components/home/continue-watching';
import {EditorialBand} from '@/components/home/editorial-band';
import {FeatureFilm} from '@/components/home/feature-film';
import {Hero} from '@/components/home/hero';
import {HotList} from '@/components/home/hot-list';
import {NewReleases} from '@/components/home/new-releases';
import {Ticker} from '@/components/home/ticker';

interface PageProps {
  params: Promise<{locale: string}>;
}

export async function generateMetadata({params}: PageProps): Promise<Metadata> {
  const {locale} = await params;
  const t = await getTranslations({locale});

  return {
    title: t('page.home'),
    description: t('hero.syn'),
    alternates: {
      canonical: `/${locale}`,
      languages: {'zh': '/zh', 'en': '/en', 'ar': '/ar', 'x-default': '/zh'},
    },
  };
}

export default async function HomePage({params}: PageProps) {
  const {locale} = await params;
  setRequestLocale(locale);

  return (
    <>
      <main>
        <Hero />
        <Ticker />
        <HotList />
        <EditorialBand />
        <ContinueWatching />
        <FeatureFilm />
        <NewReleases />
      </main>
      <SiteFooter variant="home" />
    </>
  );
}
