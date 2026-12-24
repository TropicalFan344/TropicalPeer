<script lang="ts">
  import { dur } from '../motion'
  import { onDestroy } from 'svelte'
  import { slide } from 'svelte/transition'
  import { Folder, TriangleAlert } from '@lucide/svelte'
  import Bed from './Bed.svelte'
  import TextCard from './TextCard.svelte'
  import TextBody from './TextBody.svelte'
  import OfferFiles from './OfferFiles.svelte'
  import { app, deviceOffers, linkOffers, respondOffer } from '../state.svelte'
  import { formatSize, runsCode } from '../format'
  import { isAndroid, type Offer } from '../api'
  import { t, what } from '../i18n.svelte'

  let now = $state(Date.now())
  const timer = setInterval(() => (now = Date.now()), 1000)
  onDestroy(() => clearInterval(timer))

  function remaining(expiresAt: number) {
    const s = Math.max(0, Math.round((expiresAt - now) / 1000))
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
  }

  // Phone toasts sit at the top of the screen, just under any offers, so they
  // never cover Accept and Decline (see Toasts.svelte).
  let stripHeight = $state(0)
  // Texts nobody has seen yet wait here too, under the offers (which expire).
  const unread = $derived(app.texts.filter((x) => x.unread && x.direction === 'receive').reverse())
  const stripShown = $derived(app.offers.length > 0 || unread.length > 0)
  // An offer expires, a text waits: while one is showing, texts fold to one.
  const textsShown = $derived(app.offers.length ? 1 : 3)
  $effect(() => {
    const root = document.documentElement.style
    root.setProperty('--offer-h', `${stripShown ? stripHeight : 0}px`)
    return () => root.setProperty('--offer-h', '0px')
  })

  // Devices' offers expire, so each device shows. One that sends many at once
  // shows its first, and a row that accepts them all or unfolds the rest.
  // People on links can wait: one at a time here, and the rest answer on
  // their link's card.
  let unfolded = $state<string[]>([])
  const groups = $derived.by(() => {
    const byPeer = new Map<string, Offer[]>()
    for (const o of deviceOffers()) byPeer.set(o.peerId, [...(byPeer.get(o.peerId) ?? []), o])
    const list = [...byPeer].map(([id, all]) => {
      const fold = all.length > 2 && !unfolded.includes(id)
      return { id, all, shown: fold ? all.slice(0, 1) : all, folded: fold ? all.slice(1) : [] }
    })
    const link = linkOffers().slice(0, 1)
    return link.length ? [...list, { id: 'links', all: link, shown: link, folded: [] }] : list
  })
  const firstExpiry = (offers: Offer[]) => Math.min(...offers.map((o) => o.expiresAt || Infinity))
  const program = (offers: Offer[]) => offers.flatMap((o) => o.files).find((f) => runsCode(f.name))

  // The countdown ticks, so screen readers get the time once with the offer,
  // and one reminder near the end.
  const minutes = new Map<string, number>()
  function minutesFor(o: Offer) {
    if (!minutes.has(o.id)) minutes.set(o.id, Math.max(1, Math.round((o.expiresAt - Date.now()) / 60_000)))
    return minutes.get(o.id)!
  }
  const soon = $derived(deviceOffers().find((o) => o.expiresAt && o.expiresAt - now <= 30_000)?.peerName ?? '')
  const moreOnLinks = $derived(Math.max(0, linkOffers().length - 1))

  function shortDir(dir: string) {
    const sep = dir.includes('\\') ? '\\' : '/' // as the system writes it
    const parts = dir.split(/[\\/]/).filter(Boolean)
    return parts.length > 2 ? `…${sep}${parts.slice(-2).join(sep)}` : dir
  }
</script>

{#if stripShown}
  <!-- Sticky: an offer must be seen wherever the page is scrolled to, since it expires. -->
  <!-- Never more than part of the screen: past that it scrolls by itself. -->
  <div class="sticky top-0 z-20 flex max-h-[60dvh] shrink-0 flex-col gap-px overflow-y-auto overscroll-contain bg-offer-ink/25 *:shrink-0" aria-live="polite" bind:offsetHeight={stripHeight}>
    {#each groups as group (group.id)}
      {#each group.shown as offer (offer.id)}
        {@const shown = offer.files.slice(0, 3)}
        <!-- Phone: the sentence on top, answers as two full-width buttons under it, in thumb reach. -->
        <section
          class="on-offer flex items-center gap-5 bg-offer px-10 py-4 text-offer-ink max-sm:flex-wrap max-sm:gap-x-3.5 max-sm:gap-y-3 max-sm:px-4"
          aria-label={t('offer.label', { name: offer.peerName })}
          transition:slide={{ duration: dur(220) }}
        >
          <Bed name={offer.peerName} id={offer.peerId} size={44} edge="var(--offer-muted)" />
          <div class="min-w-0 flex-1">
            <h2 class="text-[17px] leading-snug font-medium">
              {t(offer.fromLink ? 'offer.wantsLink' : 'offer.wants', { name: offer.peerName, what: what(offer.files) })}
            </h2>
            {#if offer.fromLink}
              <!-- The name is generated: nothing says who this really is. -->
              <p class="mt-0.5 text-sm text-offer-ink">{t('offer.linkWarning', { name: offer.peerName })}</p>
              {#if offer.visitorNote}
                <!-- Their own words, never made into links. -->
                <p class="mt-1 text-sm text-offer-ink select-text [overflow-wrap:anywhere]">{t('offer.theySay', { note: offer.visitorNote })}</p>
              {/if}
              <div class="mt-1.5"><OfferFiles files={offer.files} muted="text-offer-muted" /></div>
            {/if}
            <div class="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-sm text-offer-muted">
              <span class="font-medium text-offer-ink">{formatSize(offer.total)}</span>
              {#if offer.files.length > 1 && !offer.fromLink}
                <span class="truncate">
                  {shown.map((f) => f.name).join(', ')}{offer.files.length > 3 ? `, ${t('offer.more', { count: offer.files.length - 3 })}` : ''}
                </span>
              {/if}
              {#if !offer.fromLink && program([offer])}
                <!-- Paired, but a program is still worth a second look. -->
                <span class="flex min-w-0 items-center gap-1 font-medium text-offer-ink">
                  <TriangleAlert size={13} strokeWidth={2} class="shrink-0" aria-hidden="true" />
                  {#if offer.files.length > 1}<span class="min-w-0 truncate">{program([offer])!.name}:</span>{/if}
                  <span class="whitespace-nowrap">{t('offer.program')}</span>
                </span>
              {/if}
              {#if !isAndroid}
                <!-- On Android received files always go to Downloads/TropicalPeer. -->
                <span class="flex items-center gap-1" title={offer.saveDir}>
                  <Folder size={13} /> {shortDir(offer.saveDir)}
                </span>
              {/if}
              {#if offer.expiresAt}
                <span class="sr-only">{t('offer.declinesSr', { count: minutesFor(offer) })}</span>
                <span class="text-offer-muted tabular-nums sm:hidden" aria-hidden="true">{t('offer.declinesIn', { time: remaining(offer.expiresAt) })}</span>
              {/if}
            </div>
            {#if offer.note}
              <!-- The sender's words: they help decide. -->
              <div class="mt-2 border-l-2 border-offer-muted/60 pl-3 text-[15px] select-text">
                <TextBody body={offer.note} lines={4} tone="text-offer-ink" />
              </div>
            {/if}
          </div>
          {#if offer.expiresAt}
            <!-- Hidden from screen readers: the strip is a live region, and this ticks. -->
            <span class="text-sm whitespace-nowrap text-offer-muted tabular-nums max-sm:hidden" aria-hidden="true">
              {t('offer.declinesIn', { time: remaining(offer.expiresAt) })}
            </span>
          {/if}
          <div class="flex gap-2 max-sm:w-full max-sm:gap-3">
            <button
              class="rounded-md border border-offer-ink/60 px-4 py-2 font-medium whitespace-nowrap text-offer-ink transition-colors
                hover:bg-offer-ink/10 active:bg-offer-ink/15 max-sm:min-h-11 max-sm:flex-1"
              onclick={() => respondOffer(offer, false)}
            >
              {t('offer.decline')}
            </button>
            <button
              class="rounded-md bg-offer-ink px-4 py-2 font-medium whitespace-nowrap text-offer transition-opacity hover:opacity-90
                active:opacity-85 max-sm:min-h-11 max-sm:flex-1"
              onclick={() => respondOffer(offer, true)}
            >
              {t('offer.accept')}
            </button>
          </div>
        </section>
      {/each}
      {#if group.folded.length}
        {@const from = group.all[0]!.peerName}
        <div class="on-offer flex flex-wrap items-center gap-x-5 gap-y-2 bg-offer px-10 py-2.5 text-sm text-offer-ink max-sm:px-4">
          <span class="min-w-0 flex-1 font-medium [overflow-wrap:anywhere] max-sm:basis-full">
            {t('offer.moreFrom', { count: group.folded.length, name: from })}
            {#if program(group.folded)}
              <span class="ml-1 inline-flex items-center gap-1 whitespace-nowrap">
                <TriangleAlert size={13} strokeWidth={2} aria-hidden="true" /> {t('offer.program')}
              </span>
            {/if}
          </span>
          {#if firstExpiry(group.folded) < Infinity}
            <span class="whitespace-nowrap text-offer-muted tabular-nums max-sm:basis-full" aria-hidden="true">
              {t('offer.declinesIn', { time: remaining(firstExpiry(group.folded)) })}
            </span>
          {/if}
          <div class="flex gap-2 max-sm:w-full max-sm:gap-3">
            <button
              class="rounded-md border border-offer-ink/60 px-4 py-1.5 font-medium whitespace-nowrap transition-colors
                hover:bg-offer-ink/10 active:bg-offer-ink/15 pointer-coarse:min-h-11 max-sm:flex-1"
              onclick={() => (unfolded = [...unfolded, group.id])}
            >
              {t('offer.review')}
            </button>
            <button
              class="rounded-md border border-offer-ink/60 px-4 py-1.5 font-medium whitespace-nowrap transition-colors
                hover:bg-offer-ink/10 active:bg-offer-ink/15 pointer-coarse:min-h-11 max-sm:flex-1"
              onclick={() => [...group.all].forEach((o) => respondOffer(o, true))}
            >
              {t('offer.acceptAll', { count: group.all.length })}
            </button>
          </div>
        </div>
      {/if}
    {/each}
    <p class="sr-only">{soon && t('offer.declinesSoon', { name: soon })}</p>
    {#if moreOnLinks}
      <div class="on-offer flex bg-offer">
        <button
          class="flex-1 px-10 py-2 text-left text-sm font-medium text-offer-ink underline-offset-2 hover:underline max-sm:px-4"
          onclick={() => (app.page = 'links')}
        >
          {t('offer.moreOnLinks', { count: moreOnLinks })}
        </button>
      </div>
    {/if}
    <!-- The newest three (one beside an offer); every text is on the Transfers page. -->
    {#each unread.slice(-textsShown) as text (text.id)}
      <TextCard {text} />
    {/each}
    {#if unread.length > textsShown}
      <button
        class="bg-primary-soft px-10 py-2 text-left text-sm font-medium text-primary underline-offset-2 hover:underline max-sm:px-4"
        onclick={() => (app.page = 'transfers')}
      >
        {t('text.moreUnread', { count: unread.length - textsShown })}
      </button>
    {/if}
  </div>
{/if}
