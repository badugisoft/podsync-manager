<script lang="ts">
  import {
    X,
    Trash2,
    RefreshCw,
    ShieldAlert,
    AlertTriangle,
    CheckCircle2,
    Image as ImageIcon,
    FileAudio,
    FileText,
    Clock
  } from '@lucide/svelte';
  import { t } from '$lib/i18n/index.svelte';

  let {
    isOpen = false,
    onClose = () => {},
    onCleanupComplete = () => {}
  }: {
    isOpen?: boolean;
    onClose?: () => void;
    onCleanupComplete?: () => void;
  } = $props();

  type OrphanCategory = 'cover' | 'media';
  type OrphanReason = 'feed_not_found' | 'cover_unreferenced' | 'not_in_feed_xml' | 'guid_enclosure_mismatch';

  interface OrphanFile {
    key: string;
    relKey: string;
    category: OrphanCategory;
    feedId: string;
    fileName: string;
    size: number;
    lastModified: string;
    reason: OrphanReason;
    protected: boolean;
    previewUrl?: string;
  }

  interface SkippedFeed {
    feedId: string;
    reason: string;
  }

  interface OrphanScanSummary {
    totalScannedFiles: number;
    deletableCount: number;
    deletableBytes: number;
    protectedCount: number;
    protectedBytes: number;
    guidMismatchCount: number;
    coverCount: number;
    mediaCount: number;
  }

  interface OrphanScanResult {
    storageType: string;
    scannedAt: string;
    graceMinutes: number;
    summary: OrphanScanSummary;
    items: OrphanFile[];
    skippedFeeds: SkippedFeed[];
  }

  let loading = $state(false);
  let deleting = $state(false);
  let errorMessage = $state<string | null>(null);
  let successMessage = $state<string | null>(null);
  let graceMinutes = $state(60);
  let activeCategory = $state<'all' | 'cover' | 'media'>('all');
  let scanResult = $state<OrphanScanResult | null>(null);
  let selectedKeys = $state<string[]>([]);
  let failedImageKeys = $state<Record<string, boolean>>({});

  let filteredItems = $derived.by(() => {
    if (!scanResult) return [];
    if (activeCategory === 'all') return scanResult.items;
    return scanResult.items.filter((item) => item.category === activeCategory);
  });

  let deletableFilteredItems = $derived.by(() =>
    filteredItems.filter((item) => !item.protected && item.reason !== 'guid_enclosure_mismatch')
  );

  let allDeletableSelected = $derived.by(() => {
    if (deletableFilteredItems.length === 0) return false;
    return deletableFilteredItems.every((item) => selectedKeys.includes(item.key));
  });

  let selectedItems = $derived.by(() => {
    if (!scanResult) return [];
    const selectedSet = new Set(selectedKeys);
    return scanResult.items.filter((item) => selectedSet.has(item.key));
  });

  let selectedBytes = $derived.by(() =>
    selectedItems.reduce((sum, item) => sum + (item.size || 0), 0)
  );

  function formatBytes(bytes: number): string {
    if (!bytes || bytes <= 0) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }

  function formatRelativeTime(isoDate: string): string {
    if (!isoDate) return '-';
    const ts = new Date(isoDate).getTime();
    if (Number.isNaN(ts)) return '-';
    const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
    if (diffSec < 60) return t('common.justNow');
    const diffMin = Math.floor(diffSec / 60);
    if (diffMin < 60) return `${diffMin}${t('common.minutes')}`;
    const diffHour = Math.floor(diffMin / 60);
    if (diffHour < 24) return `${diffHour}${t('common.hours')}`;
    return new Date(ts).toLocaleDateString();
  }

  function getReasonLabel(reason: OrphanReason): string {
    switch (reason) {
      case 'feed_not_found':
        return t('storageCleanup.reasonFeedNotFound');
      case 'cover_unreferenced':
        return t('storageCleanup.reasonCoverUnreferenced');
      case 'not_in_feed_xml':
        return t('storageCleanup.reasonNotInFeedXml');
      case 'guid_enclosure_mismatch':
        return t('storageCleanup.reasonGuidMismatch');
      default:
        return reason;
    }
  }

  export async function scanOrphans(clearFeedback = true) {
    loading = true;
    errorMessage = null;
    if (clearFeedback) {
      successMessage = null;
    }
    selectedKeys = [];
    failedImageKeys = {};

    try {
      const res = await fetch(`/api/storage/orphans?graceMinutes=${graceMinutes}`);
      const data = await res.json();
      if (!res.ok || !data.ok) {
        if (data.code === 'ERR_S3_CREDENTIALS_MISSING') {
          errorMessage = t('errors.s3CredentialsMissing');
        } else {
          errorMessage = data.error || t('storageCleanup.scanFailed');
        }
        return;
      }
      scanResult = data.result;
    } catch (e: unknown) {
      const err = e as Error;
      errorMessage = err.message || t('storageCleanup.scanFailed');
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    if (isOpen) {
      scanOrphans(true);
    }
  });

  function handleGraceChange(e: Event) {
    const target = e.currentTarget as HTMLSelectElement;
    graceMinutes = Number(target.value);
    scanOrphans(true);
  }

  function toggleSelect(key: string) {
    if (selectedKeys.includes(key)) {
      selectedKeys = selectedKeys.filter((k) => k !== key);
    } else {
      selectedKeys = [...selectedKeys, key];
    }
  }

  function toggleSelectAllDeletable() {
    const deletableKeys = deletableFilteredItems.map((i) => i.key);
    if (deletableKeys.length === 0) return;

    if (allDeletableSelected) {
      const removeSet = new Set(deletableKeys);
      selectedKeys = selectedKeys.filter((k) => !removeSet.has(k));
    } else {
      const next = new Set(selectedKeys);
      for (const k of deletableKeys) {
        next.add(k);
      }
      selectedKeys = Array.from(next);
    }
  }

  async function handleDeleteSelected() {
    if (deleting || selectedKeys.length === 0) return;
    const confirmed = confirm(
      t('storageCleanup.deleteConfirm', {
        count: selectedKeys.length,
        size: formatBytes(selectedBytes)
      })
    );
    if (!confirmed) return;

    deleting = true;
    errorMessage = null;
    successMessage = null;

    try {
      const res = await fetch('/api/storage/orphans/delete', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ keys: selectedKeys })
      });
      const data = await res.json();
      if (!res.ok || !data.ok) {
        if (data.code === 'ERR_S3_CREDENTIALS_MISSING') {
          errorMessage = t('errors.s3CredentialsMissing');
        } else {
          errorMessage = data.error || t('storageCleanup.deleteFailed');
        }
        return;
      }

      const deletedCount = data.deletedCount ?? 0;
      const failedCount = Array.isArray(data.failedKeys) ? data.failedKeys.length : 0;
      if (failedCount > 0) {
        successMessage = t('storageCleanup.deletePartial', {
          deleted: deletedCount,
          failed: failedCount
        });
      } else {
        successMessage = t('storageCleanup.deleteSuccess', { count: deletedCount });
      }

      onCleanupComplete();
      await scanOrphans(false);
    } catch (e: unknown) {
      const err = e as Error;
      errorMessage = err.message || t('storageCleanup.deleteFailed');
    } finally {
      deleting = false;
    }
  }
</script>

{#if isOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 sm:p-6 bg-slate-950/80 backdrop-blur-sm">
    <div class="w-full max-w-4xl bg-slate-900 border border-slate-800 rounded-2xl shadow-2xl flex flex-col max-h-[90vh] overflow-hidden">
      <!-- Header -->
      <div class="px-6 py-4 border-b border-slate-800 flex items-center justify-between gap-4">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-8 h-8 rounded-lg bg-amber-500/10 border border-amber-500/20 flex items-center justify-center text-amber-400 shrink-0">
            <Trash2 class="w-4 h-4" />
          </div>
          <div class="min-w-0">
            <h2 class="text-base font-bold text-white truncate">{t('storageCleanup.title')}</h2>
            <p class="text-xs text-slate-400 truncate">{t('storageCleanup.subtitle')}</p>
          </div>
        </div>
        <button
          type="button"
          onclick={onClose}
          class="p-1.5 text-slate-400 hover:text-white hover:bg-slate-800 rounded-lg transition-colors shrink-0"
          aria-label={t('common.close')}
        >
          <X class="w-5 h-5" />
        </button>
      </div>

      <!-- Controls Bar -->
      <div class="px-6 py-3 border-b border-slate-800 bg-slate-950/40 flex flex-wrap items-center justify-between gap-3">
        <!-- Category Tabs -->
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            onclick={() => (activeCategory = 'all')}
            class="px-3 py-1.5 rounded-lg text-xs font-medium transition-colors {activeCategory === 'all' ? 'bg-indigo-600/20 text-indigo-400 border border-indigo-500/30' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/60 border border-transparent'}"
          >
            {t('storageCleanup.tabAll')}
            {#if scanResult}
              <span class="ml-1 opacity-75">({scanResult.items.length})</span>
            {/if}
          </button>
          <button
            type="button"
            onclick={() => (activeCategory = 'cover')}
            class="px-3 py-1.5 rounded-lg text-xs font-medium transition-colors {activeCategory === 'cover' ? 'bg-indigo-600/20 text-indigo-400 border border-indigo-500/30' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/60 border border-transparent'}"
          >
            {t('storageCleanup.tabCovers')}
            {#if scanResult}
              <span class="ml-1 opacity-75">({scanResult.summary.coverCount})</span>
            {/if}
          </button>
          <button
            type="button"
            onclick={() => (activeCategory = 'media')}
            class="px-3 py-1.5 rounded-lg text-xs font-medium transition-colors {activeCategory === 'media' ? 'bg-indigo-600/20 text-indigo-400 border border-indigo-500/30' : 'text-slate-400 hover:text-slate-200 hover:bg-slate-800/60 border border-transparent'}"
          >
            {t('storageCleanup.tabMedia')}
            {#if scanResult}
              <span class="ml-1 opacity-75">({scanResult.summary.mediaCount})</span>
            {/if}
          </button>
        </div>

        <!-- Grace Period & Rescan -->
        <div class="flex items-center gap-2">
          <label class="flex items-center gap-1.5 text-xs text-slate-400">
            <Clock class="w-3.5 h-3.5 text-amber-400" />
            <span>{t('storageCleanup.gracePeriodLabel')}</span>
            <select
              value={graceMinutes}
              onchange={handleGraceChange}
              disabled={loading || deleting}
              class="bg-slate-900 border border-slate-700 rounded-lg px-2 py-1 text-xs text-slate-200 focus:outline-none focus:border-indigo-500"
            >
              <option value={15}>{t('storageCleanup.grace15m')}</option>
              <option value={60}>{t('storageCleanup.grace1h')}</option>
              <option value={360}>{t('storageCleanup.grace6h')}</option>
              <option value={1440}>{t('storageCleanup.grace24h')}</option>
              <option value={0}>{t('storageCleanup.graceNone')}</option>
            </select>
          </label>
          <button
            type="button"
            onclick={() => scanOrphans(true)}
            disabled={loading || deleting}
            class="inline-flex items-center gap-1.5 px-2.5 py-1.5 text-xs font-medium rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-200 border border-slate-700 transition-colors disabled:opacity-50"
          >
            <RefreshCw class="w-3.5 h-3.5 {loading ? 'animate-spin' : ''}" />
            <span>{loading ? t('storageCleanup.scanning') : t('storageCleanup.rescan')}</span>
          </button>
        </div>
      </div>

      <!-- Body -->
      <div class="p-6 overflow-y-auto flex-1 space-y-4">
        {#if errorMessage}
          <div class="p-3 bg-rose-500/10 border border-rose-500/30 rounded-xl flex items-center gap-2 text-xs text-rose-400">
            <AlertTriangle class="w-4 h-4 shrink-0" />
            <span>{errorMessage}</span>
          </div>
        {/if}

        {#if successMessage}
          <div class="p-3 bg-emerald-500/10 border border-emerald-500/30 rounded-xl flex items-center gap-2 text-xs text-emerald-400">
            <CheckCircle2 class="w-4 h-4 shrink-0" />
            <span>{successMessage}</span>
          </div>
        {/if}

        {#if loading}
          <div class="py-12 text-center space-y-3">
            <RefreshCw class="w-7 h-7 text-indigo-400 animate-spin mx-auto" />
            <p class="text-xs text-slate-400">{t('storageCleanup.scanning')}</p>
          </div>
        {:else if scanResult}
          <!-- Summary & Notices -->
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div class="p-3 rounded-xl bg-slate-950/60 border border-slate-800 flex items-center justify-between">
              <span class="text-xs text-slate-400">{t('storageCleanup.summaryDeletable')}</span>
              <span class="text-xs font-semibold text-white">
                {scanResult.summary.deletableCount} ({formatBytes(scanResult.summary.deletableBytes)})
              </span>
            </div>
            <div class="p-3 rounded-xl bg-amber-500/5 border border-amber-500/20 flex items-center justify-between">
              <span class="text-xs text-amber-300 flex items-center gap-1.5">
                <ShieldAlert class="w-3.5 h-3.5 text-amber-400" />
                {t('storageCleanup.summaryProtected')}
              </span>
              <span class="text-xs font-semibold text-amber-300">
                {scanResult.summary.protectedCount} ({formatBytes(scanResult.summary.protectedBytes)})
              </span>
            </div>
          </div>

          {#if scanResult.summary.protectedCount > 0}
            <div class="p-3 rounded-xl bg-amber-500/10 border border-amber-500/20 text-xs text-amber-300 flex items-start gap-2">
              <ShieldAlert class="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
              <span>{t('storageCleanup.protectedNotice', { minutes: scanResult.graceMinutes })}</span>
            </div>
          {/if}

          {#if scanResult.summary.guidMismatchCount > 0}
            <div class="p-3 rounded-xl bg-violet-500/10 border border-violet-500/25 text-xs text-violet-300 flex items-start gap-2">
              <AlertTriangle class="w-4 h-4 text-violet-400 shrink-0 mt-0.5" />
              <span>{t('storageCleanup.guidMismatchNotice', { count: scanResult.summary.guidMismatchCount })}</span>
            </div>
          {/if}

          {#if scanResult.skippedFeeds.length > 0}
            <div class="p-3 rounded-xl bg-slate-800/70 border border-slate-700 text-xs text-slate-300 flex items-start gap-2">
              <AlertTriangle class="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
              <span>
                {t('storageCleanup.skippedFeedsWarning', {
                  feeds: scanResult.skippedFeeds.map((f) => f.feedId).join(', ')
                })}
              </span>
            </div>
          {/if}

          <!-- Orphan Items List -->
          {#if filteredItems.length === 0}
            <div class="py-10 text-center space-y-2 border border-dashed border-slate-800 rounded-xl">
              <CheckCircle2 class="w-8 h-8 text-emerald-400 mx-auto" />
              <p class="text-sm font-semibold text-white">{t('storageCleanup.emptyTitle')}</p>
              <p class="text-xs text-slate-400">{t('storageCleanup.emptyDesc')}</p>
            </div>
          {:else}
            <div class="border border-slate-800 rounded-xl overflow-hidden bg-slate-950/50">
              <!-- Select All Header -->
              <div class="px-4 py-2.5 border-b border-slate-800 bg-slate-900/70 flex items-center justify-between text-xs">
                <label class="inline-flex items-center gap-2 text-slate-300 font-medium cursor-pointer select-none">
                  <input
                    type="checkbox"
                    checked={allDeletableSelected}
                    disabled={deletableFilteredItems.length === 0 || deleting}
                    onchange={toggleSelectAllDeletable}
                    class="rounded border-slate-700 bg-slate-900 text-indigo-500 focus:ring-indigo-500"
                  />
                  <span>{t('storageCleanup.selectAllDeletable')} ({deletableFilteredItems.length})</span>
                </label>
                <span class="text-slate-500 uppercase font-mono text-[11px]">{scanResult.storageType}</span>
              </div>

              <!-- Rows -->
              <div class="divide-y divide-slate-800/80 max-h-[38vh] overflow-y-auto">
                {#each filteredItems as item (item.key)}
                  <div class="px-4 py-2.5 flex items-center gap-3 hover:bg-slate-900/40 transition-colors {item.protected ? 'opacity-75' : ''}">
                    <input
                      type="checkbox"
                      checked={selectedKeys.includes(item.key)}
                      disabled={item.protected || deleting}
                      onchange={() => toggleSelect(item.key)}
                      class="rounded border-slate-700 bg-slate-900 text-indigo-500 focus:ring-indigo-500 disabled:opacity-40"
                    />

                    <!-- Thumbnail / Icon -->
                    <div class="w-10 h-10 rounded-lg bg-slate-900 border border-slate-800 flex items-center justify-center shrink-0 overflow-hidden">
                      {#if item.category === 'cover' && item.previewUrl && !failedImageKeys[item.key]}
                        <img
                          src={item.previewUrl}
                          alt={item.fileName}
                          class="w-full h-full object-cover"
                          onerror={() => {
                            failedImageKeys = { ...failedImageKeys, [item.key]: true };
                          }}
                        />
                      {:else if item.category === 'cover'}
                        <ImageIcon class="w-4 h-4 text-slate-400" />
                      {:else if item.fileName.toLowerCase().endsWith('.xml')}
                        <FileText class="w-4 h-4 text-amber-400" />
                      {:else}
                        <FileAudio class="w-4 h-4 text-indigo-400" />
                      {/if}
                    </div>

                    <!-- File Info -->
                    <div class="flex-1 min-w-0">
                      <div class="flex items-center gap-2 flex-wrap">
                        <span class="text-xs font-mono text-slate-200 truncate">{item.relKey}</span>
                        <span class="px-1.5 py-0.5 rounded bg-slate-800 text-slate-300 text-[10px] font-mono">
                          {item.feedId}
                        </span>
                        <span
                          class="px-1.5 py-0.5 rounded text-[10px] font-medium border {item.reason === 'guid_enclosure_mismatch'
                            ? 'bg-violet-500/15 text-violet-300 border-violet-500/30'
                            : 'bg-rose-500/10 text-rose-300 border-rose-500/20'}"
                        >
                          {getReasonLabel(item.reason)}
                        </span>
                        {#if item.protected}
                          <span
                            class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-amber-500/15 text-amber-300 border border-amber-500/30 inline-flex items-center gap-1"
                            title={t('storageCleanup.protectedTooltip')}
                          >
                            <ShieldAlert class="w-3 h-3" />
                            {t('storageCleanup.protectedBadge')}
                          </span>
                        {/if}
                      </div>
                      <div class="text-[11px] text-slate-400 mt-0.5 flex items-center gap-2">
                        <span>{formatBytes(item.size)}</span>
                        <span>•</span>
                        <span>{formatRelativeTime(item.lastModified)}</span>
                      </div>
                    </div>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        {/if}
      </div>

      <!-- Footer -->
      <div class="px-6 py-4 border-t border-slate-800 bg-slate-900/80 flex items-center justify-between gap-4">
        <div class="text-xs text-slate-400">
          {#if selectedKeys.length > 0}
            <span>
              {t('storageCleanup.selectedSummary', {
                count: selectedKeys.length,
                size: formatBytes(selectedBytes)
              })}
            </span>
          {/if}
        </div>
        <div class="flex items-center gap-2.5">
          <button
            type="button"
            onclick={onClose}
            disabled={deleting}
            class="px-4 py-2 text-xs font-medium rounded-xl text-slate-300 hover:bg-slate-800 transition-colors"
          >
            {t('common.close')}
          </button>
          <button
            type="button"
            onclick={handleDeleteSelected}
            disabled={deleting || loading || selectedKeys.length === 0}
            class="px-4 py-2 text-xs font-semibold rounded-xl bg-rose-600 hover:bg-rose-500 text-white shadow-sm transition-colors inline-flex items-center gap-1.5 disabled:opacity-40 disabled:cursor-not-allowed"
          >
            <Trash2 class="w-3.5 h-3.5" />
            <span>{deleting ? t('storageCleanup.deleting') : t('storageCleanup.deleteSelected')}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
