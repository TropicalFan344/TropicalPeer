<script lang="ts">
  import { Users, ArrowLeftRight, Link2, Settings, Copy, Check, ChevronRight } from '@lucide/svelte'
  import { app, activeTransfers, activeVisitors, deviceOffers, linkOffers, type Page } from '../state.svelte'
  import Bed from './Bed.svelte'
  import { t } from '../i18n.svelte'
  import { fade, scale } from 'svelte/transition'
  import { zoomFromTitleBar } from '../window'
  import { dur, easeSpring } from '../motion'
  import { swipePages, navIndicator } from '../nav.svelte'

  const items: { page: Page; label: string; icon: typeof Users }[] = [
    { page: 'peers', label: 'nav.peers', icon: Users },
    { page: 'transfers', label: 'nav.transfers', icon: ArrowLeftRight },
    { page: 'links', label: 'nav.links', icon: Link2 },
    { page: 'settings', label: 'nav.settings', icon: Settings },
  ]

  const active = $derived(activeTransfers().length)
  const downloading = $derived(activeVisitors())
  const serverState = $derived(app.server.online ? 'online' : app.server.error ? 'offline' : 'connecting')
  const serverLabel = $derived(t({ online: 'server.online', offline: 'server.unreachable', connecting: 'server.connecting' }[serverState]))
  const serverDot = $derived({ online: 'bg-ok', offline: 'bg-bad', connecting: 'bg-sea' }[serverState])

  let copied = $state(false)
  async function copyId() {
    if (!app.device) return
    await navigator.clipboard.writeText(app.device.id)
    copied = true
    setTimeout(() => (copied = false), 1500)
  }
</script>

<!-- The kit's source list: full height, the window buttons at its head. Above
     anything a page lifts (a card being moved is z-30), below dialogs (z-40). -->
<aside class="relative z-[35] flex w-64 shrink-0 flex-col bg-sidebar">
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="drag h-[52px] shrink-0" ondblclick={zoomFromTitleBar}></div>

  <nav class="relative mx-2.5 flex flex-col" aria-label={t('nav.main')}>
    <!-- The current page's fill, sliding between items. Network has no item
         here (it opens from the status line below), so the fill steps aside. -->
    <span
      use:navIndicator={(x) => `translateY(${x * 32}px)`}
      class="pointer-events-none absolute inset-x-0 top-0 h-8 rounded-lg bg-select transition-opacity duration-200
        {swipePages ? '' : 'glide'} {app.page === 'network' ? 'opacity-0' : ''}"
      aria-hidden="true"
    ></span>
    {#each items as item (item.page)}
      {@const current = app.page === item.page}
      {@const offers = item.page === 'peers' ? deviceOffers().length : item.page === 'links' ? linkOffers().length : 0}
      {@const count = item.page === 'transfers' ? active : item.page === 'links' && !offers ? downloading : 0}
      <button
        class="relative flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-left"
        aria-current={current ? 'page' : undefined}
        onclick={() => (app.page = item.page)}
      >
        <span class="flex w-5 justify-center text-accent-vibrant"><item.icon size={16} strokeWidth={2} /></span>
        <span class="min-w-0 flex-1 truncate">{t(item.label)}</span>
        {#if count}
          <span class="pr-1 font-medium text-muted" in:fade={{ duration: dur(150) }}>{count}</span>
        {/if}
        <!-- Someone is waiting for an answer: worth more than a plain count. -->
        {#if offers}
          <span class="min-w-5 rounded-full bg-bad px-1.5 text-center text-xs font-semibold text-bad-ink" in:scale={{ start: 0.6, duration: dur(180), easing: easeSpring }}>
            {offers}
          </span>
        {/if}
      </button>
    {/each}
  </nav>

  <div class="mt-auto px-2.5 pb-2.5">
    {#if app.device?.id}
      <div class="flex items-center gap-2 px-1.5 py-2">
        <Bed name={app.device.name} id={app.device.id} size={32} />
        <div class="min-w-0 flex-1">
          <div class="truncate font-medium">{app.device.name}</div>
          <div class="selectable truncate font-mono text-[11px] tracking-[-0.03em] text-muted" title={app.device.id}>{app.device.id}</div>
        </div>
        <button
          class="shrink-0 rounded-full p-1.5 text-muted hover:bg-surface-2 hover:text-ink"
          aria-label={copied ? t('device.idCopied') : t('device.copyId')}
          title={t('device.copyIdShort')}
          onclick={copyId}
        >
          {#if copied}<Check size={14} />{:else}<Copy size={14} />{/if}
        </button>
      </div>
    {/if}
    <!-- The server status doubles as the doorway to the Network page. -->
    <button
      class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs {app.page === 'network' ? 'bg-select' : 'hover:bg-select'}"
      title={app.server.error || t('server.networkTitle')}
      aria-current={app.page === 'network' ? 'page' : undefined}
      onclick={() => (app.page = 'network')}
    >
      <span class="relative flex size-2 shrink-0">
        {#if serverState === 'connecting'}
          <span class="absolute inline-flex size-full animate-ping rounded-full opacity-60 {serverDot}"></span>
        {/if}
        <span class="relative inline-flex size-2 rounded-full {serverDot}"></span>
      </span>
      <span class="font-medium whitespace-nowrap">{serverLabel}</span>
      <span class="min-w-0 flex-1 truncate text-muted">{app.server.address}</span>
      <ChevronRight size={14} class="shrink-0 text-muted" aria-hidden="true" />
      <span class="sr-only">{t('server.networkStatus')}</span>
    </button>
  </div>
</aside>

<style>
  .glide {
    transition:
      transform 300ms var(--ease-spring),
      opacity 200ms;
  }
  @media (prefers-reduced-motion: reduce) {
    .glide {
      transition: opacity 200ms;
    }
  }
</style>
