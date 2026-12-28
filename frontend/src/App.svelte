<script lang="ts">
  import { onMount } from 'svelte'
  import { fly } from 'svelte/transition'
  import { CircleAlert } from '@lucide/svelte'
  import Sidebar from './lib/components/Sidebar.svelte'
  import TabBar from './lib/components/TabBar.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import ShareSheet from './lib/components/ShareSheet.svelte'
  import NewLinkDialog from './lib/components/NewLinkDialog.svelte'
  import TextDialog from './lib/components/TextDialog.svelte'
  import OfferStrip from './lib/components/OfferStrip.svelte'
  import PeersPage from './lib/pages/PeersPage.svelte'
  import SettingsPage from './lib/pages/SettingsPage.svelte'
  import TransfersPage from './lib/pages/TransfersPage.svelte'
  import NetworkPage from './lib/pages/NetworkPage.svelte'
  import LinksPage from './lib/pages/LinksPage.svelte'
  import Pager from './lib/components/Pager.svelte'
  import TrafficLights from './lib/components/TrafficLights.svelte'
  import { ownWindowButtons } from './lib/window'
  import { initTooltips } from './lib/tooltips'
  import { WindowIsMaximised } from '../wailsjs/runtime/runtime'
  import { app, initState } from './lib/state.svelte'
  import { initDrop } from './lib/drop.svelte'
  import { isAndroid } from './lib/api'
  import { initBack } from './lib/back'
  import { initPaste } from './lib/paste.svelte'
  import { t, applyLanguage } from './lib/i18n.svelte'
  import { swipePages, navIndex, setNavPos } from './lib/nav.svelte'
  import { dur, easeSpring } from './lib/motion'

  onMount(() => {
    applyLanguage()
    initState()
    if (!isAndroid) {
      initDrop() // files arrive through the picker and share sheet instead
      initPaste()
      initTooltips()
    }
    initBack()
  })

  // On Linux the window draws its own rounded corners, square again when
  // maximised. (Windows rounds a frameless window itself; a Mac keeps its frame.)
  const ownCorners = ownWindowButtons && /Linux/.test(navigator.userAgent)
  function corners() {
    if (ownCorners) WindowIsMaximised().then((max) => document.documentElement.classList.toggle('rounded-window', !max))
  }
  onMount(corners)

  // Desktop: the nav indicator follows the page (the pager drives it on Android).
  $effect(() => {
    if (!swipePages) setNavPos(navIndex(app.page))
  })

  // Desktop: each page opens at its top, settling in from just below.
  let scroller = $state<HTMLElement>()
  $effect(() => {
    void app.page
    if (scroller) scroller.scrollTop = 0
  })
</script>

<!-- Desktop: the sidebar on the left. Phone: content above and the tab bar
     along the bottom. -->
<!-- A window in the background goes quiet, as a Mac's does (app.css). -->
<svelte:window
  onresize={corners}
  onfocus={() => document.documentElement.removeAttribute('data-inactive')}
  onblur={() => !isAndroid && document.documentElement.setAttribute('data-inactive', '')}
/>

{#if ownWindowButtons}
  <TrafficLights />
{/if}

<!-- The keyboard's way past the sidebar, straight to the page. -->
<a
  href="#content"
  class="sr-only rounded-md bg-surface text-sm font-medium text-ink shadow-float focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-[60] focus:px-4 focus:py-2.5"
  onclick={(e) => {
    e.preventDefault()
    document.getElementById('content')?.focus()
  }}>{t('common.skipToContent')}</a
>

<div class="flex h-full max-sm:flex-col">
  <div class="contents max-sm:hidden"><Sidebar /></div>
  <!-- Under the phone's status bar: ground, so scrolled content never runs beneath the clock. -->
  <div class="h-[var(--sat)] shrink-0 bg-ground sm:hidden"></div>
  <main id="content" tabindex="-1" class="flex min-h-0 min-w-0 flex-1 flex-col max-sm:pr-[var(--sar)] max-sm:pl-[var(--sal)]">
    {#if app.fatalError}
      <div class="flex items-center gap-3 border-b border-line bg-heliconia-soft px-10 py-3 text-sm max-sm:px-4">
        <CircleAlert size={18} class="shrink-0 text-bad" />
        <span>{t('app.fatal', { error: app.fatalError })}</span>
      </div>
    {/if}
    <OfferStrip />

    {#if swipePages}
      <Pager />
    {:else}
      <div bind:this={scroller} class="min-h-0 flex-1 overflow-y-auto">
        {#key app.page}
          <div in:fly={{ y: 6, duration: dur(220), easing: easeSpring }}>
            {#if app.page === 'peers'}
              <PeersPage />
            {:else if app.page === 'transfers'}
              <TransfersPage />
            {:else if app.page === 'links'}
              <LinksPage />
            {:else if app.page === 'network'}
              <NetworkPage />
            {:else}
              <SettingsPage />
            {/if}
          </div>
        {/key}
      </div>
    {/if}
  </main>
  <TabBar />
</div>

<ShareSheet />
<NewLinkDialog />
{#if app.sharedText !== null}
  <TextDialog />
{/if}
<Toasts />
