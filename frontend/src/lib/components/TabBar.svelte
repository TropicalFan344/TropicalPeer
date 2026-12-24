<script lang="ts">
  // The phone's navigation: the jungle rail laid along the bottom edge, its
  // shoreline curve now on top. Same four places as the desktop rail.
  import { Users, ArrowLeftRight, Link2, Settings } from '@lucide/svelte'
  import { app, activeTransfers, activeVisitors, deviceOffers, linkOffers, type Page } from '../state.svelte'
  import { t } from '../i18n.svelte'
  import { scale } from 'svelte/transition'
  import { dur, easeOutExpo } from '../motion'
  import { nav, swipePages, navIndicator, scrubTo, scrubEnd } from '../nav.svelte'

  const items: { page: Page; label: string; icon: typeof Users }[] = [
    { page: 'peers', label: 'nav.peers', icon: Users },
    { page: 'transfers', label: 'nav.transfers', icon: ArrowLeftRight },
    { page: 'links', label: 'nav.links', icon: Link2 },
    { page: 'settings', label: 'nav.settings', icon: Settings },
  ]

  const active = $derived(activeTransfers().length)
  const downloading = $derived(activeVisitors())
  // The desktop rail shows the server line at all times; here a dot on
  // Settings speaks up only when something is wrong or still connecting.
  const serverDot = $derived(app.server.online ? '' : app.server.error ? 'bg-rail-alert' : 'bg-rail-info')
  const current = (page: Page) => app.page === page || (page === 'settings' && app.page === 'network')
  // Mid-swipe the item nearest the finger lights up, before the page settles.
  const lit = (page: Page, i: number) => (swipePages ? nav.near === i : current(page))

  // Dragging along the bar: the pill swells under the finger and slides with
  // it, the pages follow, and letting go lands on the tab underneath. A tap
  // is still a tap; only a sideways move past the slop starts a drag.
  const SLOP = 6
  let bar: HTMLElement
  let press: { id: number; x0: number; y0: number; tick: number } | null = null
  let scrubbing = $state(false)
  let swallow = false

  const posAt = (clientX: number) => {
    const r = bar.getBoundingClientRect()
    return Math.max(0, Math.min(items.length - 1, ((clientX - r.left) / r.width) * items.length - 0.5))
  }

  function onpointerdown(e: PointerEvent) {
    if (!swipePages || press || (e.pointerType === 'mouse' && e.button !== 0)) return
    press = { id: e.pointerId, x0: e.clientX, y0: e.clientY, tick: Math.round(posAt(e.clientX)) }
  }
  function onpointermove(e: PointerEvent) {
    if (!press || e.pointerId !== press.id) return
    if (!scrubbing) {
      const dx = Math.abs(e.clientX - press.x0)
      const dy = Math.abs(e.clientY - press.y0)
      if (dy > SLOP && dy > dx) press = null
      if (!press || dx < SLOP) return
      scrubbing = true
      bar.setPointerCapture(e.pointerId) // keep following above or beside the bar
    }
    const x = posAt(e.clientX)
    // A light tick each time the finger crosses onto another tab.
    if (Math.round(x) !== press.tick) {
      press.tick = Math.round(x)
      navigator.vibrate?.(6)
    }
    scrubTo(x)
  }
  function onpointerend(e: PointerEvent) {
    if (!press || e.pointerId !== press.id) return
    press = null
    if (!scrubbing) return
    scrubbing = false
    // The finger lifting isn't a tap on the tab it ended over.
    swallow = true
    setTimeout(() => (swallow = false), 0)
    scrubEnd(e.type === 'pointerup' ? Math.round(posAt(e.clientX)) : nav.near)
  }
  function onclickcapture(e: MouseEvent) {
    if (swallow) {
      e.stopPropagation()
      e.preventDefault()
    }
  }
</script>

<!-- z-35: above a card being moved (z-30), below dialogs (z-40). -->
<nav class="rail shore relative z-[35] shrink-0 bg-rail text-rail-ink sm:hidden" aria-label={t('nav.main')}>
  <div
    bind:this={bar}
    role="presentation"
    class="bar relative mx-[calc(var(--sal)+8px)] mr-[calc(var(--sar)+8px)] flex h-[var(--tabbar)] items-stretch"
    {onpointerdown}
    {onpointermove}
    onpointerup={onpointerend}
    onpointercancel={onpointerend}
    {onclickcapture}
  >
    <!-- One raised pill under the current item, sliding between them (and
         tracking the finger while a page is swiped). -->
    <span use:navIndicator={(x) => `translateX(${x * 100}%)`} class="pointer-events-none absolute top-0 left-0 flex h-full w-1/4 justify-center pt-[calc((var(--tabbar)_-_52px)/2)] {swipePages ? '' : 'glide'}" aria-hidden="true">
      <span class="pill h-8 w-16 rounded-full bg-rail-raised" class:scrubbing></span>
    </span>
    {#each items as item, i (item.page)}
      {@const on = lit(item.page, i)}
      <button
        class="relative flex flex-1 flex-col items-center justify-center gap-1 text-xs font-medium transition-colors duration-200
          {on ? 'text-rail-ink' : 'text-rail-muted active:text-rail-ink'}"
        aria-current={current(item.page) ? 'page' : undefined}
        onclick={() => (app.page = item.page)}
      >
        <span class="icon relative flex h-8 w-16 items-center justify-center" class:on>
          <item.icon size={22} strokeWidth={1.75} />
          {#if item.page === 'transfers' && active}
            <span class="badge bg-rail-ink text-rail" in:scale={{ start: 0.6, duration: dur(180), easing: easeOutExpo }}>{active}</span>
          {:else if item.page === 'links' && linkOffers().length}
            <span class="badge bg-rail-alert text-rail-alert-ink" in:scale={{ start: 0.6, duration: dur(180), easing: easeOutExpo }}>{linkOffers().length}</span>
          {:else if item.page === 'links' && downloading}
            <span class="badge bg-rail-ink text-rail" in:scale={{ start: 0.6, duration: dur(180), easing: easeOutExpo }}>{downloading}</span>
          {:else if item.page === 'peers' && deviceOffers().length}
            <span class="badge bg-rail-alert text-rail-alert-ink" in:scale={{ start: 0.6, duration: dur(180), easing: easeOutExpo }}>{deviceOffers().length}</span>
          {:else if item.page === 'settings' && serverDot}
            <span class="absolute top-1 right-4 size-2 rounded-full ring-2 ring-[var(--cut)] {serverDot}" aria-hidden="true"></span>
            <span class="sr-only">{t(app.server.error ? 'server.unreachableSr' : 'server.connectingSr')}</span>
          {/if}
        </span>
        {t(item.label)}
      </button>
    {/each}
  </div>
  <div class="h-[var(--sab)]"></div>
</nav>

<style>
  /* Without a pager to drive it, the pill glides to the new item. */
  .glide {
    transition: transform 320ms var(--ease-out-expo);
  }
  @media (prefers-reduced-motion: reduce) {
    .glide {
      transition-duration: 0ms;
    }
  }
  /* The bar takes sideways drags itself (see onpointermove). */
  .bar {
    touch-action: none;
  }
  /* Held and dragged, the pill swells into a lens over the tabs, and
     springs back when let go. */
  .pill {
    transition:
      scale 360ms cubic-bezier(0.34, 1.56, 0.64, 1),
      background-color 200ms;
  }
  .pill.scrubbing {
    scale: 1.22 1.14;
    background-color: color-mix(in oklab, var(--rail-raised), var(--rail-ink) 14%);
    transition-duration: 200ms;
    transition-timing-function: var(--ease-out-expo);
  }
  @media (prefers-reduced-motion: reduce) {
    .pill {
      transition: background-color 200ms;
    }
    .pill.scrubbing {
      scale: none;
    }
  }
  .badge {
    position: absolute;
    top: -2px;
    right: 6px;
    min-width: 18px;
    height: 18px;
    padding-inline: 5px;
    border-radius: 9999px;
    font-size: 11px;
    font-weight: 600;
    line-height: 18px;
    text-align: center;
    box-shadow: 0 0 0 2px var(--cut);
  }
  /* Badges and the dot are cut out of whatever lies under them: the bar, or
     the pill on the lit tab. */
  .icon {
    --cut: var(--rail);
  }
  .icon.on {
    --cut: var(--rail-raised);
  }
  /* The shoreline: where the jungle meets the pavement, one long slow curve
     (the desktop rail's edge, turned to lie along the top). */
  .shore::before {
    content: '';
    position: absolute;
    left: 0;
    right: 0;
    top: -9px;
    height: 10px;
    background: var(--rail);
    mask: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 100 10' preserveAspectRatio='none'%3E%3Cpath d='M0 10V7C22-1 40-1 58 4S88 11 100 6v4z'/%3E%3C/svg%3E")
      no-repeat 0 0 / 100% 100%;
    pointer-events: none;
  }
</style>
