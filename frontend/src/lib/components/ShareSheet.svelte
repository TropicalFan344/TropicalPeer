<script lang="ts">
  // Files shared from another app's share menu (Android), or a picture pasted
  // on a computer: one question, which device gets them. Choosing one starts
  // the send and shows Transfers.
  import { Plus, Link2 } from '@lucide/svelte'
  import Dialog from './Dialog.svelte'
  import Bed from './Bed.svelte'
  import AddPeerDialog from './AddPeerDialog.svelte'
  import { app, sendTo, shareLink } from '../state.svelte'
  import { formatAgo, formatSize } from '../format'
  import type { Peer } from '../api'
  import { i18n, t, what as describe } from '../i18n.svelte'
  import { pasted, setPreview } from '../paste.svelte'

  // A pasted file is a path, with no size to hand.
  const files = $derived(
    app.shared.map((f) => (typeof f === 'string' ? { name: f.split(/[\\/]/).pop() ?? f, size: -1 } : f)),
  )
  const what = $derived(describe(files))
  const total = $derived(files.every((f) => f.size >= 0) ? files.reduce((n, f) => n + f.size, 0) : -1)

  let pairing = $state(false)

  // Said before choosing: a send to an offline device would only fail.
  const offlineText = (p: Peer) => {
    const when = p.lastSeen ? formatAgo(p.lastSeen, i18n.lang) : ''
    return when ? t('peer.offlineSeen', { when }) : t('peer.offline')
  }

  function close() {
    app.shared = []
    setPreview('')
  }

  // Or a link, for someone who doesn't have the app.
  async function byLink() {
    const chosen = app.shared
    close()
    app.page = 'links'
    shareLink(chosen)
  }

  async function send(peer: Peer) {
    const chosen = app.shared
    close()
    app.page = 'transfers'
    await sendTo(peer, chosen)
  }
</script>

{#if app.shared.length && !pairing}
  <Dialog title={t('share.send', { what })} onclose={close}>
    {#if pasted.preview}
      <img src={pasted.preview} alt="" class="mb-3 max-h-48 w-full rounded-md bg-surface-2 object-contain" />
    {/if}
    {#if total >= 0}
      <p class="-mt-2 mb-3 text-sm text-muted">{formatSize(total)}</p>
    {/if}
    {#if app.peers.length}
      <ul class="-mx-2 flex flex-col" aria-label={t('share.choose')}>
        {#each app.peers as peer (peer.id)}
          <li>
            <button
              class="flex min-h-15 w-full items-center gap-3.5 rounded-md px-2 text-left hover:bg-surface-2 active:bg-surface-2"
              onclick={() => send(peer)}
            >
              <Bed name={peer.name} id={peer.id} size={40} />
              <span class="min-w-0 flex-1">
                <span class="display line-clamp-2 [overflow-wrap:anywhere] text-[17px] leading-tight font-medium">{peer.name}</span>
                {#if peer.presence === 'offline' && !peer.removedUs}
                  <span class="block truncate text-sm text-muted">{offlineText(peer)}</span>
                {:else}
                  <span class="block font-mono text-[11px] text-muted">{peer.id}</span>
                {/if}
              </span>
            </button>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="text-muted">{t('share.pairFirst')}</p>
      <button class="btn-primary mt-5 w-full" onclick={() => (pairing = true)}>
        <Plus size={18} /> {t('peers.add')}
      </button>
    {/if}
    {#if app.linksAvailable}
      <!-- After the devices: pairing is the main road, the link the side path
           for someone without the app. -->
      <div class="mt-3 border-t border-line pt-3">
        <button
          class="-mx-2 flex min-h-15 w-[calc(100%+1rem)] items-center gap-3.5 rounded-md px-2 text-left hover:bg-surface-2 active:bg-surface-2"
          onclick={byLink}
        >
          <span class="flex size-10 shrink-0 items-center justify-center text-primary"><Link2 size={22} strokeWidth={1.75} /></span>
          <span class="min-w-0 flex-1">
            <span class="block font-medium">{t('links.shareByLink')}</span>
            <span class="block text-sm text-muted">{t('links.shareByLinkHint')}</span>
          </span>
        </button>
      </div>
    {/if}
    <div class="sheet-actions max-sm:hidden">
      <button type="button" class="btn-secondary" onclick={close}>{t('common.cancel')}</button>
    </div>
  </Dialog>
{/if}

{#if pairing}
  <AddPeerDialog onclose={() => (pairing = false)} />
{/if}
