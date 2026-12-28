<script lang="ts">
  import PageHeader from '../components/PageHeader.svelte'
  import { Link2, Upload } from '@lucide/svelte'
  import { flip } from 'svelte/animate'
  import { slide } from 'svelte/transition'
  import LinkCard from '../components/LinkCard.svelte'
  import { app, pickAndShareLink } from '../state.svelte'
  import { isAndroid } from '../api'
  import { drag } from '../drop.svelte'
  import { t } from '../i18n.svelte'
  import { dur, easeSpring } from '../motion'
</script>

<PageHeader title={t('links.title')}>
  <!-- The empty block below carries its own New link button. -->
  {#if app.linksAvailable && app.links.length}
    <button class="btn-primary" data-new-link onclick={pickAndShareLink}><Link2 size={16} /> {t('links.new')}</button>
  {/if}
</PageHeader>

<div class="page">
  <p class="max-w-[60ch] text-muted">{t('links.subtitle')}</p>

  {#if !app.linksAvailable}
    <section class="pt-4">
      <h2 class="text-[17px] font-bold">{t(app.server.online ? 'links.unsupportedTitle' : 'links.offlineTitle')}</h2>
      <p class="mt-2 max-w-[60ch] text-muted">{t(app.server.online ? 'links.unsupportedBody' : 'links.offlineBody')}</p>
      <button class="btn-secondary mt-4" onclick={() => (app.page = 'network')}>{t('links.seeNetwork')}</button>
    </section>
  {:else if app.links.length === 0}
    <!-- Empty: the whole block is where files go. -->
    <section
      class="flex flex-col items-start gap-2 rounded-xl border border-dashed p-8 transition-colors duration-200
        {drag.active ? 'border-primary bg-primary-soft' : 'border-transparent max-sm:border-line'}"
    >
      <Upload size={20} strokeWidth={1.75} class="mb-1 text-muted" />
      <h2 class="text-[17px] font-bold">{t('links.emptyTitle')}</h2>
      <p class="max-w-[60ch] text-muted">{t(isAndroid ? 'links.emptyBodyTouch' : 'links.emptyBody')}</p>
      <button class="btn-primary mt-3" data-new-link onclick={pickAndShareLink}><Link2 size={16} /> {t('links.new')}</button>
    </section>
  {:else}
    {#if drag.active}
      <div
        class="rounded-xl border border-dashed border-primary bg-primary-soft px-5 py-4 text-sm font-medium"
        transition:slide={{ duration: dur(180), easing: easeSpring }}
      >
        {t('links.dropHint')}
      </div>
    {/if}
    <div class="flex flex-col gap-4">
      {#each app.links as link (link.id)}
        <div data-link animate:flip={{ duration: dur(260), easing: easeSpring }} transition:slide={{ duration: dur(220), easing: easeSpring }}>
          <LinkCard {link} />
        </div>
      {/each}
    </div>
  {/if}
</div>
