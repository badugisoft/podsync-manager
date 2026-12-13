<script lang="ts">
  import '../app.css';
  import { page } from '$app/stores';
  import { Radio, Rss, ListMusic, RefreshCw, Terminal, Sliders, LogOut, CheckCircle2, AlertCircle, ChevronDown, History, Globe, ExternalLink } from '@lucide/svelte';
  import ApplyModal from '$lib/components/ApplyModal.svelte';
  import ThemeToggle from '$lib/components/ThemeToggle.svelte';
  import { i18n, t, SUPPORTED_LOCALES, type Locale } from '$lib/i18n/index.svelte';

  let { data, children } = $props();

  let isApplyModalOpen = $state(false);
  let isLangMenuOpen = $state(false);
  let restartMessage = $state<{ type: 'success' | 'error'; text: string } | null>(null);

  function handleOpenApplyModal() {
    isApplyModalOpen = true;
  }

  function handleRestartComplete() {
    isApplyModalOpen = false;
    restartMessage = { type: 'success', text: t('nav.restartSuccess') };
    setTimeout(() => {
      window.location.reload();
    }, 1500);
  }

  function selectLanguage(loc: Locale) {
    i18n.setLocale(loc);
    isLangMenuOpen = false;
  }

  async function handleLogout() {
    try {
      await fetch('/api/auth/logout', { method: 'POST' });
    } catch {}
    document.cookie = 'podsync_session=; Path=/; Expires=Thu, 01 Jan 1970 00:00:01 GMT;';
    window.location.href = '/login';
  }

  // 현재 선택된 언어 라벨
  let currentLocaleOption = $derived(
    SUPPORTED_LOCALES.find((l) => l.code === i18n.locale) || SUPPORTED_LOCALES[0]
  );
</script>

<div class="min-h-screen bg-slate-950 flex flex-col text-slate-100">
  {#if data.user && !$page.url.pathname.startsWith('/login')}
    <header class="border-b border-slate-800 bg-slate-900/60 backdrop-blur sticky top-0 z-50">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 h-16 flex items-center justify-between">
        <!-- Logo & Brand -->
        <div class="flex items-center gap-6 min-w-0">
          <a href="/" class="flex items-center gap-2 sm:gap-2.5 font-bold text-base sm:text-lg text-white group min-w-0">
            <div class="w-8 h-8 sm:w-9 sm:h-9 rounded-xl bg-indigo-600/10 border border-indigo-500/20 flex items-center justify-center text-indigo-400 group-hover:scale-105 transition-transform shrink-0">
              <Radio class="w-4 h-4 sm:w-5 sm:h-5 text-indigo-400" />
            </div>
            <span class="truncate">Podsync Manager</span>
          </a>

          <!-- Nav Links -->
          <nav class="hidden md:flex items-center gap-1">
            <a
              href="/"
              title={t('nav.feedsTooltip')}
              class="px-3 py-1.5 rounded-lg text-sm font-medium flex items-center gap-1.5 whitespace-nowrap transition-colors {$page.url.pathname === '/' || $page.url.pathname.startsWith('/feeds') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
            >
              <Rss class="w-4 h-4 shrink-0" />
              <span>{t('nav.feeds')}</span>
            </a>
            <a
              href="/episodes"
              title={t('nav.episodesTooltip')}
              class="px-3 py-1.5 rounded-lg text-sm font-medium flex items-center gap-1.5 whitespace-nowrap transition-colors {$page.url.pathname.startsWith('/episodes') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
            >
              <ListMusic class="w-4 h-4 shrink-0" />
              <span>{t('nav.episodes')}</span>
            </a>
            <a
              href="/logs"
              title={t('nav.logsTooltip')}
              class="px-3 py-1.5 rounded-lg text-sm font-medium flex items-center gap-1.5 whitespace-nowrap transition-colors {$page.url.pathname.startsWith('/logs') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
            >
              <Terminal class="w-4 h-4 shrink-0" />
              <span>{t('nav.logs')}</span>
            </a>
            <a
              href="/settings"
              title={t('nav.settingsTooltip')}
              class="px-3 py-1.5 rounded-lg text-sm font-medium flex items-center gap-1.5 whitespace-nowrap transition-colors {$page.url.pathname.startsWith('/settings') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
            >
              <Sliders class="w-4 h-4 shrink-0" />
              <span>{t('nav.settings')}</span>
            </a>
          </nav>
        </div>

        <!-- Right: Status, Language Selector, Theme Toggle, Restart, Logout -->
        <div class="flex items-center gap-1.5 sm:gap-3 shrink-0">
          <!-- Theme Toggle -->
          <ThemeToggle />

          <!-- Language Selector -->
          <div class="relative">
            <button
              type="button"
              onclick={() => (isLangMenuOpen = !isLangMenuOpen)}
              class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-slate-900 border border-slate-800 hover:border-slate-700 text-xs text-slate-300 font-medium transition-colors"
              title="Change Language"
            >
              <span class="text-base leading-none select-none">{currentLocaleOption.flag}</span>
              <span class="hidden sm:inline">{currentLocaleOption.label}</span>
              <ChevronDown class="w-3 h-3 text-slate-500" />
            </button>

            {#if isLangMenuOpen}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div
                class="fixed inset-0 z-40"
                onclick={() => (isLangMenuOpen = false)}
              ></div>
              <div class="absolute right-0 mt-1.5 w-40 bg-slate-900 border border-slate-800 rounded-xl shadow-xl py-1 z-50 text-xs">
                {#each SUPPORTED_LOCALES as loc}
                  <button
                    type="button"
                    onclick={() => selectLanguage(loc.code)}
                    class="w-full flex items-center justify-between px-3 py-2 text-left hover:bg-slate-800 transition-colors {i18n.locale === loc.code ? 'text-indigo-400 font-semibold bg-indigo-600/10' : 'text-slate-300'}"
                  >
                    <span class="flex items-center gap-2">
                      <span class="text-base leading-none select-none">{loc.flag}</span>
                      <span>{loc.label}</span>
                    </span>
                    {#if i18n.locale === loc.code}
                      <span class="w-1.5 h-1.5 rounded-full bg-indigo-400"></span>
                    {/if}
                  </button>
                {/each}
              </div>
            {/if}
          </div>

          <!-- Container Status Badge -->
          <div
            class="hidden sm:flex items-center gap-2 px-2.5 py-1 rounded-full text-xs font-medium border bg-slate-900 border-slate-800 whitespace-nowrap"
            title={data.container.status === 'running'
              ? t('nav.statusTooltipRunning')
              : data.container.status === 'exited'
                ? t('nav.statusTooltipStopped')
                : t('nav.statusTooltipOther', { status: data.container.status })}
          >
            {#if data.container.status === 'running'}
              <span class="w-2 h-2 rounded-full bg-emerald-500 animate-pulse shrink-0"></span>
              <span class="text-emerald-400 font-mono">podsync: {t('nav.statusRunning')}</span>
            {:else if data.container.status === 'exited'}
              <span class="w-2 h-2 rounded-full bg-slate-500 shrink-0"></span>
              <span class="text-slate-400 font-mono">podsync: {t('nav.statusStopped')}</span>
            {:else}
              <span class="w-2 h-2 rounded-full bg-amber-500 shrink-0"></span>
              <span class="text-amber-400 font-mono">podsync: {data.container.status}</span>
            {/if}
          </div>

          <!-- Explicit Restart Button (변경사항이 있을 때만 활성화) -->
          {#if data.hasPendingChanges}
            <button
              onclick={handleOpenApplyModal}
              class="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-semibold rounded-lg bg-amber-500 hover:bg-amber-400 text-slate-950 shadow-md transition-all animate-pulse whitespace-nowrap"
              title={t('nav.changesPending')}
            >
              <RefreshCw class="w-3.5 h-3.5 shrink-0" />
              <span>{t('nav.syncRestart')}</span>
            </button>
          {:else}
            <button
              onclick={handleOpenApplyModal}
              class="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg bg-slate-800/80 hover:bg-slate-700 text-slate-400 border border-slate-700 transition-colors whitespace-nowrap"
              title={t('nav.noChanges')}
            >
              <CheckCircle2 class="w-3.5 h-3.5 text-slate-500 shrink-0" />
              <span>{t('nav.appliedLatest')}</span>
            </button>
          {/if}

          <!-- Logout Button -->
          <button
            type="button"
            onclick={handleLogout}
            class="p-1.5 text-slate-400 hover:text-rose-400 hover:bg-slate-800 rounded-lg transition-colors cursor-pointer"
            title={t('nav.logout')}
            aria-label={t('nav.logout')}
          >
            <LogOut class="w-4 h-4" />
          </button>
        </div>
      </div>

      <!-- Mobile Nav Links -->
      <nav class="flex md:hidden items-center gap-1 border-t border-slate-800/80 px-3 py-1.5 overflow-x-auto">
        <a
          href="/"
          title={t('nav.feedsTooltip')}
          class="px-2.5 py-1.5 rounded-lg text-xs font-medium flex items-center gap-1.5 whitespace-nowrap shrink-0 transition-colors {$page.url.pathname === '/' || $page.url.pathname.startsWith('/feeds') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
        >
          <Rss class="w-3.5 h-3.5 shrink-0" />
          <span>{t('nav.feeds')}</span>
        </a>
        <a
          href="/episodes"
          title={t('nav.episodesTooltip')}
          class="px-2.5 py-1.5 rounded-lg text-xs font-medium flex items-center gap-1.5 whitespace-nowrap shrink-0 transition-colors {$page.url.pathname.startsWith('/episodes') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
        >
          <ListMusic class="w-3.5 h-3.5 shrink-0" />
          <span>{t('nav.episodes')}</span>
        </a>
        <a
          href="/logs"
          title={t('nav.logsTooltip')}
          class="px-2.5 py-1.5 rounded-lg text-xs font-medium flex items-center gap-1.5 whitespace-nowrap shrink-0 transition-colors {$page.url.pathname.startsWith('/logs') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
        >
          <Terminal class="w-3.5 h-3.5 shrink-0" />
          <span>{t('nav.logs')}</span>
        </a>
        <a
          href="/settings"
          title={t('nav.settingsTooltip')}
          class="px-2.5 py-1.5 rounded-lg text-xs font-medium flex items-center gap-1.5 whitespace-nowrap shrink-0 transition-colors {$page.url.pathname.startsWith('/settings') ? 'bg-indigo-600/10 text-indigo-400 border border-indigo-500/20' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/50'}"
        >
          <Sliders class="w-3.5 h-3.5 shrink-0" />
          <span>{t('nav.settings')}</span>
        </a>
      </nav>

      <!-- Message Alert Toast -->
      {#if restartMessage}
        <div class="border-t border-slate-800 px-4 py-2 flex items-center justify-center gap-2 text-xs {restartMessage.type === 'success' ? 'bg-emerald-950/40 text-emerald-300' : 'bg-rose-950/40 text-rose-300'}">
          {#if restartMessage.type === 'success'}
            <CheckCircle2 class="w-4 h-4 text-emerald-400" />
          {:else}
            <AlertCircle class="w-4 h-4 text-rose-400" />
          {/if}
          <span>{restartMessage.text}</span>
        </div>
      {/if}
    </header>
  {/if}

  <main class="flex-1">
    {@render children()}
  </main>

  {#if data.user && !$page.url.pathname.startsWith('/login')}
    <footer class="border-t border-slate-800/80 bg-slate-900/40 mt-auto">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-4 flex flex-col sm:flex-row items-center justify-between gap-3 text-xs text-slate-400">
        <div class="flex items-center gap-2.5">
          <span class="font-medium text-slate-300">Podsync Manager</span>
          <span class="font-mono px-2 py-0.5 rounded-md border bg-slate-900 text-slate-300 border-slate-800">
            v{data.appVersion}
          </span>
        </div>

        <div class="flex items-center gap-4 flex-wrap justify-center">
          <a
            href="/changelog"
            class="inline-flex items-center gap-1.5 transition-colors {$page.url.pathname.startsWith('/changelog')
              ? 'text-indigo-400 font-medium'
              : 'hover:text-slate-200'}"
          >
            <History class="w-3.5 h-3.5 shrink-0" />
            <span>{t('footer.changelog')}</span>
          </a>

          <a
            href="https://badugisoft.github.io/podsync-manager/"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex items-center gap-1.5 hover:text-slate-200 transition-colors"
          >
            <Globe class="w-3.5 h-3.5 shrink-0" />
            <span>{t('footer.githubPages')}</span>
            <ExternalLink class="w-3 h-3 opacity-60 shrink-0" />
          </a>

          <a
            href="https://github.com/badugisoft/podsync-manager"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex items-center gap-1.5 hover:text-slate-200 transition-colors"
          >
            <svg class="w-3.5 h-3.5 fill-current shrink-0" viewBox="0 0 24 24" aria-hidden="true">
              <path fill-rule="evenodd" clip-rule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z" />
            </svg>
            <span>{t('footer.githubRepo')}</span>
            <ExternalLink class="w-3 h-3 opacity-60 shrink-0" />
          </a>
        </div>
      </div>
    </footer>
  {/if}

  <!-- Diff 검토 및 즉시 편집 모달 -->
  <ApplyModal
    isOpen={isApplyModalOpen}
    onClose={() => (isApplyModalOpen = false)}
    onRestartComplete={handleRestartComplete}
  />
</div>
