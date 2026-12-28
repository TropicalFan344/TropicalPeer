<script lang="ts">
  // A link's short code, for a device that can't scan or click the link:
  // where to type it, the code, and how long it works.
  import { onDestroy } from 'svelte'
  import { Copy, Check, RefreshCw, X } from '@lucide/svelte'
  import Progress from './ui/Progress.svelte'
  import type { Link } from '../api'
  import { t } from '../i18n.svelte'

  let {
    link,
    busy,
    takeFocus = $bindable(),
    onnew,
    onstop,
  }: { link: Link; busy: boolean; takeFocus: boolean; onnew: () => void; onstop: () => void } = $props()

  // A code just asked for takes the focus, which also reads it out.
  let codeEl: HTMLElement | undefined = $state()
  $effect(() => {
    if (!takeFocus || !link.code || !codeEl) return
    codeEl.focus()
    takeFocus = false
  })

  const totalMs = 10 * 60 * 1000
  let now = $state(Date.now())
  const timer = setInterval(() => (now = Date.now()), 500)
  onDestroy(() => clearInterval(timer))
  const left = $derived(Math.max(0, link.codeEnds - now))
  const leftText = $derived(`${Math.floor(left / 60000)}:${String(Math.floor((left % 60000) / 1000)).padStart(2, '0')}`)

  // Near the end, a fresh code is one press away for someone still typing.
  const endingSoon = $derived(left < 2 * 60 * 1000)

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
  <p class="sr-only" role="status">{copied ? t('common.copied') : link.codeEnded}</p>
  {#if link.code}
    <p class="text-sm text-muted">
      {where[0]}<span class="selectable font-medium [overflow-wrap:anywhere] text-ink">{link.codePage}</span>{where[1]}
    </p>
    <div class="mt-2 flex items-center gap-2 rounded-lg bg-ground p-2 pl-4">
      <div
        bind:this={codeEl}
        class="selectable min-w-0 flex-1 rounded-sm font-mono text-2xl font-semibold tracking-wide [overflow-wrap:anywhere] max-sm:text-xl"
        role="group"
        aria-label={`${where[0]}${link.codePage}${where[1]} ${link.code}`}
        tabindex="-1"
      >
        {link.code}
      </div>
      <button class="shrink-0 rounded-md p-2 text-muted hover:bg-surface-2 hover:text-ink pointer-coarse:p-[13px]" aria-label={t('pair.copyCode')} onclick={copy}>
        {#if copied}<Check size={18} class="text-ok" />{:else}<Copy size={18} />{/if}
      </button>
    </div>
    <div class="mt-3"><Progress value={left / totalMs} height={6} label={t('pair.timeLeft')} /></div>
    <div class="mt-1 flex flex-wrap items-center justify-between gap-x-4 text-sm text-muted">
      <span class="tabular-nums">{t('pair.expiresIn', { time: leftText })}</span>
      <div class="-mr-1.5 ml-auto flex flex-wrap justify-end gap-1">
        {#if endingSoon}
          <button class="btn-quiet" disabled={busy} onclick={onnew}><RefreshCw size={15} /> {t('pair.newCode')}</button>
        {/if}
        <button class="btn-quiet" onclick={onstop}><X size={16} /> {t('links.codeStop')}</button>
      </div>
    </div>
  {:else}
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 text-sm">
      <span class="min-w-0 text-muted">{link.codeEnded}</span>
      <button class="btn-secondary max-sm:!px-3 max-sm:!py-1.5 max-sm:text-sm" disabled={busy} onclick={onnew}><RefreshCw size={15} /> {t('pair.newCode')}</button>
    </div>
  {/if}
</div>
