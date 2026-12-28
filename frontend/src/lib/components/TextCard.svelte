<script lang="ts">
  import { dur } from '../motion'
  // A received text nobody has seen yet, at the top of every page (inside
  // the offer strip). Calmer than an offer: it waits, and nothing expires.
  import { slide } from 'svelte/transition'
  import { Copy } from '@lucide/svelte'
  import Bed from './Bed.svelte'
  import TextBody from './TextBody.svelte'
  import { copyText, markTextRead } from '../state.svelte'
  import type { TextMsg } from '../api'
  import { t, timeOfDay } from '../i18n.svelte'

  let { text }: { text: TextMsg } = $props()

  const time = $derived(timeOfDay(text.at))
</script>

<section
  class="banner flex flex-wrap items-start gap-3 p-4 sm:py-3 sm:pr-3.5 sm:pl-2.5"
  aria-label={t('text.fromLabel', { name: text.peerName })}
  transition:slide={{ duration: dur(220) }}
>
  <Bed name={text.peerName} id={text.peerId} size={36} />
  <div class="min-w-0 flex-1">
    <h2 class="flex items-baseline gap-3 text-sm leading-snug font-bold">
      <span class="min-w-0 truncate">{t('text.fromTitle', { name: text.peerName })}</span>
      <span class="shrink-0 text-sm font-normal text-muted tabular-nums">{time}</span>
    </h2>
    <div class="mt-1 max-h-[40vh] overflow-y-auto select-text">
      <TextBody body={text.body} lines={6} />
    </div>
  </div>
  <div class="flex w-full gap-2 *:flex-1">
    <button
      class="btn-secondary pointer-coarse:min-h-11"
      onclick={() => markTextRead(text)}
    >
      {t('text.dismiss')}
    </button>
    <button class="btn-primary pointer-coarse:min-h-11" onclick={() => copyText(text)}>
      <Copy size={16} />
      {t('text.copy')}
    </button>
  </div>
</section>
