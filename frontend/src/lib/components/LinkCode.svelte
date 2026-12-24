<script lang="ts">
  // A link's short code, for a device that can't scan or click the link:
  // where to type it, the code, and how long it works.
  import { onDestroy } from 'svelte'
  import { Copy, Check, RefreshCw, X } from '@lucide/svelte'
  import WaveBand from './WaveBand.svelte'
  import { api, type Link } from '../api'
  import { t } from '../i18n.svelte'

  let { link, busy, onnew }: { link: Link; busy: boolean; onnew: () => void } = $props()

  const totalMs = 10 * 60 * 1000
  let now = $state(Date.now())
  const timer = setInterval(() => (now = Date.now()), 500)
  onDestroy(() => clearInterval(timer))
  const left = $derived(Math.max(0, link.codeEnds - now))
  const leftText = $derived(`${Math.floor(left / 60000)}:${String(Math.floor((left % 60000) / 1000)).padStart(2, '0')}`)

  // The address stands out inside the sentence, wherever the language puts it.
  const where = $derived(t('links.codeWhere', { page: '\n' }).split('\n'))

  let copied = $state(false)
  async function copy() {
    await navigator.clipboard.writeText(link.code)
    copied = true
    setTimeout(() => (copied = false), 1500)
  }
</script>

<div class="border-t border-line px-4 py-4">
  {#if link.code}
    <p class="text-sm text-muted">
      {where[0]}<span class="selectable font-medium [overflow-wrap:anywhere] text-ink">{link.codePage}</span>{where[1]}
    </p>
    <div class="mt-2 flex items-center gap-2 rounded-lg bg-ground p-2 pl-4">
      <div class="selectable min-w-0 flex-1 font-mono text-2xl font-semibold tracking-wide [overflow-wrap:anywhere] max-sm:text-xl">{link.code}</div>
      <button class="shrink-0 rounded-md p-2 text-muted hover:bg-surface-2 hover:text-ink" aria-label={t('pair.copyCode')} onclick={copy}>
        {#if copied}<Check size={18} class="text-ok" />{:else}<Copy size={18} />{/if}
      </button>
    </div>
    <div class="mt-3"><WaveBand value={left / totalMs} height={8} label={t('pair.timeLeft')} /></div>
    <div class="mt-1 flex flex-wrap items-center justify-between gap-x-4 text-sm text-muted">
      <span class="tabular-nums">{t('pair.expiresIn', { time: leftText })}</span>
      <button class="btn-quiet -mr-1.5" onclick={() => api.stopLinkCode(link.id)}><X size={16} /> {t('links.codeStop')}</button>
    </div>
  {:else}
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 text-sm">
      <span class="min-w-0 text-muted" role="status">{link.codeEnded}</span>
      <button class="btn-secondary !px-3 !py-1.5 text-sm" disabled={busy} onclick={onnew}><RefreshCw size={15} /> {t('pair.newCode')}</button>
    </div>
  {/if}
</div>
