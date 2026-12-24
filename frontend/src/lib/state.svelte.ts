// Global reactive app state, kept in sync with the Go backend via events.
import {
  api,
  errorText,
  isActive,
  on,
  type DeviceInfo,
  type Network,
  type Offer,
  type Peer,
  type ServerStatus,
  type PickedFile,
  type Transfer,
  type TransferProgress,
  type Update,
  type Link,
  type TextMsg,
  isAndroid,
} from './api'
import { onShare } from './backend'
import { t, what as describe } from './i18n.svelte'

/** A file pasted into the compose bar, saved and waiting to go. */
export interface Attached {
  path: string
  name: string
  preview: string // object URL of the picture; '' if it isn't one
}

export type Page = 'peers' | 'transfers' | 'links' | 'network' | 'settings'

export const app = $state({
  page: 'peers' as Page,
  device: null as DeviceInfo | null,
  server: { address: '', online: false, error: '' } as ServerStatus,
  network: {
    serverAddr: '',
    serverOnline: false,
    serverError: '',
    rttMs: 0,
    relay: false,
    detection: false,
    publicAddr: '',
    router: 'unknown',
    portMapping: true,
    forwarded: '',
    mappingErr: '',
    checking: false,
  } as Network,
  peers: [] as Peer[],
  transfers: [] as Transfer[], // newest first
  offers: [] as Offer[], // incoming, waiting for an answer, oldest first
  networkCheckedAt: 0, // when network info last arrived (ms)
  shared: [] as PickedFile[], // files shared from another app, waiting for a device (Android)
  restarting: false, // the node is restarting (Settings → Restart)
  settingsFocus: '', // id of a Settings row to bring into view when Settings opens
  // Set when the node can't run (e.g. no network port available).
  fatalError: '',
  update: null as Update | null,
  links: [] as Link[], // newest first
  linksAvailable: false, // the rendezvous server supports links
  // A link being set up: who may download is asked first. Empty = the
  // files are chosen after that question (New link); null = no dialog.
  linkDraft: null as PickedFile[] | null,
  texts: [] as TextMsg[], // sent and received this session, newest first
  // Text shared from another app (Android): TextDialog asks which device.
  sharedText: null as string | null,
  // The open compose bar on a computer's peer card (one at a time): its
  // words go as a text, or with files chosen or dropped onto that card.
  // Pasted pictures wait in it (attached) until the person sends.
  compose: { peerId: '', body: '', attached: [] as Attached[] },
})

export async function initState() {
  onShare(
    (files) => {
      app.shared = files
    },
    (text) => {
      app.sharedText = text
    },
  )
  on('text:new', (x) => {
    if (!app.texts.some((y) => y.id === x.id)) app.texts.unshift(x)
  })
  on('text:update', (x) => {
    const i = app.texts.findIndex((y) => y.id === x.id)
    if (i >= 0) app.texts[i] = x
  })
  on('server:status', (s) => {
    app.server = s
    api.getNetwork().then((n) => {
      app.network = n
    })
    api.linksAvailable().then((a) => (app.linksAvailable = a))
  })
  on('link:update', upsertLink)
  on('link:removed', forgetLink)
  on('network:changed', (n) => {
    app.network = n
    if (!n.checking) app.networkCheckedAt = Date.now()
  })
  on('device:changed', (d) => {
    app.device = d
  })
  on('node:error', (e) => {
    app.fatalError = e
  })
  on('peers:changed', (p) => {
    app.peers = p
  })
  on('peer:removedUs', (p) => toast(t('peer.removedUsToast', { name: p.name }), 'info', 8000))
  on('transfer:update', upsertTransfer)
  on('transfer:progress', applyProgress)
  on('transfers:cleared', () => {
    app.transfers = app.transfers.filter(isActive)
    app.texts = app.texts.filter((x) => x.unread)
  })
  on('offer:new', (o) => {
    app.offers.push(o)
  })
  on('offer:closed', ({ id, reason }) => {
    if (dropOffer(id) && reason) toast(reason, 'info', 6000)
  })
  on('update:changed', applyUpdate)
  api.getUpdate().then(applyUpdate)

  const [device, server, network, peers, transfers, offers, links, linksAvailable, texts] = await Promise.all([
    api.getDevice(),
    api.getServerStatus(),
    api.getNetwork(),
    api.listPeers(),
    api.listTransfers(),
    api.listOffers(),
    api.listLinks(),
    api.linksAvailable(),
    api.listTexts(),
  ])
  app.texts = texts
  app.links = links
  app.linksAvailable = linksAvailable
  app.device = device
  app.server = server
  app.network = network
  app.networkCheckedAt = Date.now()
  app.peers = peers
  app.transfers = transfers
  app.offers = offers
  // A phone may answer an offer from its notification while the app is in
  // the background: pick up what is still waiting when it comes back.
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) return
    api.listOffers().then((o) => (app.offers = o))
    // Or copy a text from its notification.
    api.listTexts().then((x) => (app.texts = x))
  })
}

/** Keeps the update status, and gives notice before an update installs by itself. */
function applyUpdate(u: Update) {
  const prev = app.update
  app.update = u
  if (u.restartAt && u.restartAt !== prev?.restartAt) {
    const ms = Math.max(1000, u.restartAt - Date.now())
    toast(
      t(isAndroid ? 'update.installSoon' : 'update.restartSoon', { version: u.version, s: Math.round(ms / 1000) }),
      'info',
      ms,
      { label: t('update.notNow'), run: () => api.postponeUpdate() },
    )
  }
}

function dropOffer(id: string): boolean {
  const i = app.offers.findIndex((o) => o.id === id)
  if (i < 0) return false
  app.offers.splice(i, 1)
  return true
}

/** Answers an incoming offer. */
export async function respondOffer(offer: Offer, accept: boolean) {
  dropOffer(offer.id)
  try {
    await api.respondOffer(offer.id, accept)
  } catch (e) {
    toast(errorText(e), 'info', 5000)
  }
}

function upsertTransfer(x: Transfer) {
  const i = app.transfers.findIndex((y) => y.id === x.id)
  const prev = i >= 0 ? app.transfers[i] : null
  if (i >= 0) app.transfers[i] = x
  else app.transfers.unshift(x)

  // The files go, the note doesn't: say so while there's time to send it as a text.
  if (x.noteLost && !prev?.noteLost) toast(t('transfer.noteLost', { name: x.peerName }), 'info', 10000)

  // Announce how a transfer ended, once.
  // The other side cancelled while it was paused: nothing was running, so
  // the check below wouldn't notice.
  if (prev?.status === 'paused' && x.status === 'failed' && x.error) toast(x.error, 'info', 6000)
  if (prev && isActive(prev) && !isActive(x)) {
    const what = describe(x.files)
    const name = x.peerName
    if (x.status === 'paused') {
      // Pausing here needs no toast; the other side pausing does.
      if (x.pausedByPeer) toast(t('transfer.toastPaused', { what, name }), 'info', 5000)
    } else if (x.direction === 'receive') {
      if (x.status === 'done') {
        const first = x.saved[0]
        const one = x.saved.length === 1
        toast(
          x.note ? t('transfer.toastReceivedNote', { what, name, note: preview(x.note) }) : t('transfer.toastReceived', { what, name }),
          'success',
          8000,
          first
            ? {
                label: t(one ? (isAndroid ? 'transfer.open' : 'transfer.showFile') : isAndroid ? 'transfer.openLocation' : 'transfer.openFolder'),
                run: () => (one ? showFile(first) : openFolder(x.saveDir)),
              }
            : undefined,
        )
      } else if (x.status === 'failed') toast(x.error || t('transfer.toastReceiveFailed', { name }), 'error', 6000)
    } else {
      // The Transfers page already shows it done.
      if (x.status === 'done') {
        if (app.page !== 'transfers') toast(t('transfer.toastSent', { what, name }))
      }
      else if (x.status === 'declined') toast(t('transfer.toastDeclined', { what, name }), 'info', 5000)
      else if (x.status === 'failed') toast(x.error || t('transfer.toastSendFailed', { name }), 'error', 6000)
    }
  }
}

// Progress changes a row in place, leaving its file list alone (a folder
// can hold thousands of names). A late one doesn't touch a row that ended.
function applyProgress(p: TransferProgress) {
  const x = app.transfers.find((y) => y.id === p.id)
  if (!x || !isActive(x)) return
  x.fileIndex = p.fileIndex
  x.done = p.done
  x.speed = p.speed
}

export const activeTransfers = () => app.transfers.filter(isActive)

// ---- Links ----

export const visitorActive = (v: { status: string }) =>
  v.status === 'connecting' ||
  v.status === 'waiting' ||
  v.status === 'sending' ||
  v.status === 'downloaded' ||
  v.status === 'interrupted' ||
  v.status === 'asking' ||
  v.status === 'replying'

/** Has the shared files; with replies on, the page may still be open. */
export const visitorGotFiles = (v: { status: string; gotFiles?: boolean }) => !!v.gotFiles || v.status === 'done' || v.status === 'downloaded'

/** Offers waiting for an answer from paired devices, and from people on links. */
export const deviceOffers = () => app.offers.filter((o) => !o.fromLink)
export const linkOffers = () => app.offers.filter((o) => o.fromLink)

/** People downloading from links right now. */
export const activeVisitors = () => app.links.reduce((n, l) => n + l.visitors.filter((v) => v.status === 'sending').length, 0)

// Links stopped here: an update still on its way for one must not bring
// its card back.
const removedLinks = new Set<string>()
// Who was already announced as having the files: replying moves a visitor
// away from "downloaded" and back.
const announcedVisitors = new Set<string>()

// Links whose card is gone but that can still be brought back with Undo:
// the link as last heard of, its place in the list, and how to stop it now.
const stopping = new Map<string, { link: Link; at: number; finish: () => void }>()
const undoFor = 6000

function forgetLink(id: string) {
  removedLinks.add(id)
  stopping.delete(id)
  app.links = app.links.filter((l) => l.id !== id)
}

/** Stops a link at once and drops its card. */
export function stopLink(id: string) {
  forgetLink(id)
  api.stopLink(id)
}

/**
 * Drops a link's card and stops the link a few seconds later, unless Undo
 * brings it back: a link that has stopped can't be started again under the
 * same address. Closing the toast stops it right away.
 */
export function stopLinkWithUndo(id: string) {
  const at = app.links.findIndex((l) => l.id === id)
  if (at < 0) return
  const link = app.links[at]!
  removedLinks.add(id)
  app.links = app.links.filter((l) => l.id !== id)
  const finish = () => {
    clearTimeout(timer)
    if (stopping.has(id)) stopLink(id)
  }
  const timer = setTimeout(finish, undoFor)
  stopping.set(id, { link, at, finish })
  toast(t('links.stopping'), 'info', undoFor, {
    label: t('common.undo'),
    run: () => {
      clearTimeout(timer)
      const s = stopping.get(id)
      if (!s) return
      stopping.delete(id)
      removedLinks.delete(id)
      app.links.splice(Math.min(s.at, app.links.length), 0, s.link)
    },
    dismissed: finish,
  })
}

function upsertLink(l: Link) {
  const s = stopping.get(l.id)
  if (s) s.link = l
  if (removedLinks.has(l.id)) return
  const i = app.links.findIndex((x) => x.id === l.id)
  const prev = i >= 0 ? app.links[i] : null
  if (i >= 0) app.links[i] = l
  else app.links.unshift(l)
  // Say when someone finishes, once.
  for (const v of l.visitors) {
    const was = prev?.visitors.find((x) => x.session === v.session)
    if (!l.ask && visitorGotFiles(v) && was && !visitorGotFiles(was) && !announcedVisitors.has(v.session)) {
      announcedVisitors.add(v.session)
      toast(t('links.toastDone', { name: v.name, what: describe(l.files) }))
    }
  }
}

/** New link: asks who may download, then for the files. */
export function pickAndShareLink() {
  app.linkDraft = []
}

/** Asks who may download these files, then makes the link. */
export function shareLink(files: PickedFile[]) {
  if (files.length) app.linkDraft = files
}

/** Makes a link; with no files, opens the file picker first. */
export async function createLink(files: PickedFile[], unlimited: boolean, replies: boolean) {
  if (!files.length) {
    try {
      files = await api.pickFiles()
    } catch (e) {
      toast(t('common.filePickerFailed', { error: errorText(e) }), 'error', 6000)
      return
    }
    if (!files.length) return
  }
  try {
    const l = await api.createLink(files, unlimited, replies)
    upsertLink(l)
  } catch (e) {
    toast(errorText(e), 'error', 6000)
  }
}

/** Makes a link that asks for files; purpose (may be empty) says what for. */
export async function createAskLink(purpose: string, unlimited: boolean) {
  try {
    upsertLink(await api.createAskLink(purpose, unlimited))
  } catch (e) {
    toast(errorText(e), 'error', 6000)
  }
}

/** Starts sending, with note if there is one; reports problems as toasts.
 *  true once it started. */
export async function sendTo(peer: Peer, files: PickedFile[], note = ''): Promise<boolean> {
  if (files.length === 0) return false
  try {
    await api.sendFiles(peer.id, files, note)
    if (note && app.compose.peerId === peer.id) closeCompose()
    return true
  } catch (e) {
    toast(errorText(e), 'error', 6000)
    return false
  }
}

/** What to choose before sending: files, a folder, or photos and videos (Android). */
export type PickKind = 'files' | 'folder' | 'media'

/** Opens the picker for kind, then sends what was chosen, with note.
 *  true once something is on its way. */
export async function pickAndSend(peer: Peer, kind: PickKind = 'files', note = ''): Promise<boolean> {
  let files: PickedFile[]
  try {
    files = await (kind === 'folder' ? api.pickFolder() : kind === 'media' ? api.pickMedia() : api.pickFiles())
  } catch (e) {
    toast(t('common.filePickerFailed', { error: errorText(e) }), 'error', 6000)
    return false
  }
  return files.length ? sendTo(peer, files, note) : false
}

// ---- Texts ----

/** Opens the compose bar on peer's card (a computer), body filled in. */
export function openCompose(peer: Peer, body = '') {
  if (peer.removedUs) {
    toast(t('transfer.removedYou', { name: peer.name }), 'info', 6000)
    return
  }
  if (app.compose.peerId !== peer.id) {
    closeCompose()
    app.compose = { peerId: peer.id, body, attached: [] }
  } else if (body) app.compose.body = body
}

export function closeCompose() {
  for (const a of app.compose.attached) if (a.preview) URL.revokeObjectURL(a.preview)
  app.compose = { peerId: '', body: '', attached: [] }
}

/** Takes a pasted file out of the compose bar. */
export function detach(a: Attached) {
  if (a.preview) URL.revokeObjectURL(a.preview)
  app.compose.attached = app.compose.attached.filter((x) => x !== a)
}

/** The compose bar's words for peer, if its bar is open: they go with files dropped on its card. */
export const composeNote = (peer: Peer) => (app.compose.peerId === peer.id ? app.compose.body.trim() && app.compose.body : '')

/** A note on one line, cut short, for a toast. */
const preview = (s: string) => {
  const line = s.split(/\s+/).filter(Boolean).join(' ')
  return line.length > 80 ? line.slice(0, 80) + '…' : line
}

/** Sends a text; resolves to the error's wording, or '' once it was shown there. */
export async function sendText(peer: Peer, body: string): Promise<string> {
  try {
    const x = await api.sendText(peer.id, body)
    if (!app.texts.some((y) => y.id === x.id)) app.texts.unshift(x)
    toast(t('text.sent', { name: peer.name }))
    return ''
  } catch (e) {
    return errorText(e)
  }
}

/** Marks a received text seen: it leaves the strip at the top. */
export function markTextRead(x: TextMsg) {
  if (!x.unread) return
  const y = app.texts.find((z) => z.id === x.id)
  if (y) y.unread = false
  api.markTextRead(x.id)
}

/** Copies a text to the clipboard, and counts it as seen. */
export async function copyText(x: TextMsg) {
  try {
    await navigator.clipboard.writeText(x.body)
    toast(t('common.copied'))
    markTextRead(x)
  } catch (e) {
    toast(errorText(e), 'error')
  }
}

export async function openUrl(url: string) {
  try {
    await api.openUrl(url)
  } catch (e) {
    toast(errorText(e), 'error')
  }
}

/** Restarts networking without quitting (applies the listening port). */
export async function restartEngine() {
  if (app.restarting) return
  app.restarting = true
  try {
    await api.restart()
    toast(t('settings.restarted'))
  } catch (e) {
    toast(errorText(e), 'error', 6000)
  } finally {
    app.restarting = false
  }
}

// ---- Toasts ----

export interface Toast {
  id: number
  kind: 'success' | 'error' | 'info'
  text: string
  // dismissed: the person closed the toast instead of using the button
  action?: { label: string; run: () => void; dismissed?: () => void }
}

export const toasts = $state<Toast[]>([])
let nextToast = 1

// Two at most: more than that covers the cards (and a whole phone screen).
// The oldest one without a button goes first; one with a button may be the
// only way to its action (Show file, Not now).
const maxToasts = 2

export function toast(text: string, kind: Toast['kind'] = 'success', ms = 3500, action?: Toast['action']) {
  const id = nextToast++
  if (toasts.length >= maxToasts) {
    const plain = toasts.findIndex((x) => !x.action)
    toasts.splice(plain >= 0 ? plain : 0, 1)
  }
  toasts.push({ id, kind, text, action })
  setTimeout(() => dismissToast(id), ms)
}

export function dismissToast(id: number) {
  const i = toasts.findIndex((t) => t.id === id)
  if (i >= 0) toasts.splice(i, 1)
}

// ---- Files on disk ----

export async function showFile(path: string) {
  try {
    await api.showFile(path)
  } catch (e) {
    toast(errorText(e), 'error')
  }
}

export async function openFolder(dir: string) {
  try {
    await api.openFolder(dir)
  } catch (e) {
    toast(errorText(e), 'error')
  }
}
