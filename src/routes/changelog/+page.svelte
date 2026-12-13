<script lang="ts">
  import { ArrowLeft, Calendar, ExternalLink, Globe, History, Radio, Tag } from '@lucide/svelte';
  import { t } from '$lib/i18n/index.svelte';
  import { getChangelogReleases, parseInlineMarkdown } from '$lib/utils/changelog';

  let { data } = $props();

  const releases = getChangelogReleases();

  function normalizeVersion(v: string): string {
    return v.trim().replace(/^v/i, '');
  }

  let currentRelease = $derived(
    releases.find((r) => !r.isUnreleased && normalizeVersion(r.version) === normalizeVersion(data.appVersion))
  );

  function getCategoryLabel(category: string): string {
    const key = category.toLowerCase();
    const known = ['added', 'changed', 'fixed', 'removed', 'performance', 'security', 'deprecated'];
    if (known.includes(key)) {
      return t(`changelog.categories.${key}`);
    }
    return category;
  }

  function getCategoryClass(category: string): string {
    switch (category.toLowerCase()) {
      case 'added':
        return 'bg-emerald-950/70 text-emerald-300 border-emerald-800/70';
      case 'changed':
        return 'bg-indigo-950/70 text-indigo-300 border-indigo-800/70';
      case 'fixed':
        return 'bg-amber-950/70 text-amber-300 border-amber-800/70';
      case 'removed':
        return 'bg-rose-950/70 text-rose-300 border-rose-800/70';
      case 'performance':
        return 'bg-purple-950/70 text-purple-300 border-purple-800/70';
      case 'security':
        return 'bg-orange-950/70 text-orange-300 border-orange-800/70';
      default:
        return 'bg-slate-800 text-slate-300 border-slate-700';
    }
  }
</script>

<div class="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-8 space-y-6">
  <!-- Header -->
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
    <div class="flex items-start gap-3">
      <a
        href="/"
        class="mt-1 p-2 rounded-lg bg-slate-900 border border-slate-800 text-slate-400 hover:text-slate-100 hover:border-slate-700 transition-colors"
        title={t('changelog.backToDashboard')}
        aria-label={t('changelog.backToDashboard')}
      >
        <ArrowLeft class="w-4 h-4" />
      </a>
      <div>
        <h1 class="text-2xl font-bold text-white flex items-center gap-2.5">
          <History class="w-6 h-6 text-indigo-400 shrink-0" />
          <span>{t('changelog.title')}</span>
        </h1>
        <p class="mt-1 text-sm text-slate-400">{t('changelog.subtitle')}</p>
      </div>
    </div>
  </div>

  <!-- Current Version Summary Card -->
  <section class="bg-slate-900/60 border border-slate-800 rounded-2xl p-6">
    <div class="flex flex-col md:flex-row md:items-center justify-between gap-5">
      <div class="flex items-center gap-4">
        <div class="w-12 h-12 rounded-2xl bg-indigo-600/10 border border-indigo-500/20 flex items-center justify-center text-indigo-400 shrink-0">
          <Radio class="w-6 h-6" />
        </div>
        <div>
          <div class="text-xs font-medium text-slate-400 uppercase tracking-wider">
            {t('changelog.currentVersion')}
          </div>
          <div class="mt-1 flex items-center gap-2.5 flex-wrap">
            <span class="text-2xl font-bold font-mono text-white">v{data.appVersion}</span>
            {#if currentRelease?.date}
              <span class="inline-flex items-center gap-1.5 text-xs text-slate-400 bg-slate-950/70 border border-slate-800 px-2.5 py-1 rounded-full">
                <Calendar class="w-3.5 h-3.5 text-slate-500" />
                {t('changelog.releasedOn', { date: currentRelease.date })}
              </span>
            {/if}
            <span class="inline-flex items-center gap-1.5 text-xs text-slate-400 bg-slate-950/70 border border-slate-800 px-2.5 py-1 rounded-full">
              <Tag class="w-3.5 h-3.5 text-slate-500" />
              {t('changelog.totalReleases', { count: releases.length })}
            </span>
          </div>
        </div>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <a
          href="https://badugisoft.github.io/podsync-manager/"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-slate-800/80 hover:bg-slate-700 text-slate-200 border border-slate-700 transition-colors"
        >
          <Globe class="w-3.5 h-3.5 text-indigo-400" />
          <span>{t('changelog.githubPages')}</span>
          <ExternalLink class="w-3 h-3 opacity-60" />
        </a>

        <a
          href="https://github.com/badugisoft/podsync-manager"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-slate-800/80 hover:bg-slate-700 text-slate-200 border border-slate-700 transition-colors"
        >
          <svg class="w-3.5 h-3.5 fill-current" viewBox="0 0 24 24" aria-hidden="true">
            <path fill-rule="evenodd" clip-rule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z" />
          </svg>
          <span>{t('changelog.githubRepo')}</span>
          <ExternalLink class="w-3 h-3 opacity-60" />
        </a>

        <a
          href="https://github.com/badugisoft/podsync-manager/releases"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-indigo-600/15 hover:bg-indigo-600/25 text-indigo-300 border border-indigo-500/30 transition-colors"
        >
          <span>{t('changelog.allReleases')}</span>
          <ExternalLink class="w-3 h-3 opacity-70" />
        </a>
      </div>
    </div>
  </section>

  <!-- Release History -->
  {#if releases.length === 0}
    <div class="bg-slate-900/60 border border-slate-800 rounded-2xl p-8 text-center text-sm text-slate-400">
      {t('changelog.empty')}
    </div>
  {:else}
    <div class="space-y-4">
      {#each releases as release}
        {@const isCurrent = !release.isUnreleased && normalizeVersion(release.version) === normalizeVersion(data.appVersion)}
        <article
          class="bg-slate-900/60 border rounded-2xl p-5 sm:p-6 transition-colors {isCurrent
            ? 'border-indigo-500/40 ring-1 ring-indigo-500/20'
            : 'border-slate-800'}"
        >
          <div class="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-slate-800/80">
            <div class="flex items-center gap-2.5 flex-wrap">
              <span class="font-mono text-lg font-bold text-white">
                {release.version}
              </span>

              {#if isCurrent}
                <span class="px-2 py-0.5 rounded-full text-xs font-semibold bg-emerald-950/80 text-emerald-300 border border-emerald-800/80">
                  {t('changelog.currentBadge')}
                </span>
              {/if}

              {#if release.isUnreleased}
                <span class="px-2 py-0.5 rounded-full text-xs font-semibold bg-amber-950/80 text-amber-300 border border-amber-800/80">
                  {t('changelog.unreleasedBadge')}
                </span>
              {/if}

              {#if release.date}
                <span class="inline-flex items-center gap-1.5 text-xs text-slate-400">
                  <Calendar class="w-3.5 h-3.5 text-slate-500" />
                  {release.date}
                </span>
              {/if}
            </div>

            {#if release.compareUrl}
              <a
                href={release.compareUrl}
                target="_blank"
                rel="noopener noreferrer"
                class="inline-flex items-center gap-1 text-xs font-medium text-indigo-400 hover:text-indigo-300 transition-colors"
              >
                <span>{release.compareUrl.includes('/releases/tag/') ? t('changelog.viewRelease') : t('changelog.compareChanges')}</span>
                <ExternalLink class="w-3 h-3" />
              </a>
            {/if}
          </div>

          <div class="mt-4 space-y-4">
            {#each release.sections as section}
              <div class="space-y-2">
                <span class="inline-flex items-center px-2.5 py-0.5 rounded-md text-xs font-semibold border {getCategoryClass(section.category)}">
                  {getCategoryLabel(section.category)}
                </span>

                <ul class="space-y-1.5 pl-4 list-disc marker:text-slate-600 text-sm text-slate-300 leading-relaxed">
                  {#each section.items as item}
                    <li>
                      {#each parseInlineMarkdown(item) as token}
                        {#if token.type === 'code'}
                          <code class="px-1.5 py-0.5 rounded bg-slate-800 text-indigo-300 font-mono text-xs">{token.content}</code>
                        {:else if token.type === 'bold'}
                          <strong class="font-semibold text-slate-200">{token.content}</strong>
                        {:else if token.type === 'link' && token.href}
                          <a
                            href={token.href}
                            target="_blank"
                            rel="noopener noreferrer"
                            class="text-indigo-400 hover:underline"
                          >{token.content}</a>
                        {:else}
                          {token.content}
                        {/if}
                      {/each}
                    </li>
                  {/each}
                </ul>
              </div>
            {/each}
          </div>
        </article>
      {/each}
    </div>
  {/if}
</div>
