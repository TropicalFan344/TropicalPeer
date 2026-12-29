// Typed wrappers around the Go methods (internal/desktopapp on desktop,
// mobile/ on Android; see backend.ts) and the events they emit.
import * as backend from './backend'
import { call, isAndroid, isLinux, isMac, type PickedFile } from './backend'

export { isAndroid, isLinux, isMac, type PickedFile }

export interface DeviceInfo {
  name: string
  id: string
  port: number
  version: string
}

export interface ServerStatus {
  address: string
  online: boolean
  error: string
}

export interface Settings {
  serverHost: string
  serverPort: number
  listenPort: number
  downloadDir: string
  portMapping: boolean
}

export interface Network {
  serverAddr: string
  serverOnline: boolean
  serverError: string
  rttMs: number // server round trip, 0 = unknown
  relay: boolean // the server relays when direct paths fail
  detection: boolean // the server supports router detection
  publicAddr: string
  router: 'unknown' | 'open' | 'restricted' | 'strict'
  portMapping: boolean // forwarding turned on in settings
  forwarded: string // "UPnP 203.0.113.7:7778" when the router forwards our port
  mappingErr: string
  checking: boolean
}

export type Policy = 'ask' | 'auto' | 'block'

export interface Peer {
  id: string
  name: string
  policy: Policy
  maxAutoSize: number
  saveDir: string
  addedAt: number
  /** The peer removed this device: sending fails until the two pair again. */
  removedUs: boolean
  /** From the rendezvous server; '' when it can't be known (older server or app, or not connected). */
  presence: 'online' | 'offline' | ''
  /** When it was last seen online (unix ms; 0 = never). */
  lastSeen: number
}

export type PeerUpdate = Pick<Peer, 'name' | 'policy' | 'maxAutoSize' | 'saveDir'>

export interface Invite {
  code: string
  expiresAt: number
}

export type TransferStatus =
  | 'connecting'
  | 'waiting'
  | 'sending'
  | 'receiving'
  | 'done'
  | 'declined'
  | 'failed'
  | 'cancelled'
  | 'paused'

export interface Transfer {
  id: string
  peerId: string
  peerName: string
  direction: 'send' | 'receive'
  status: TransferStatus
  files: { name: string; size: number }[]
  fileIndex: number
  done: number
  total: number
  speed: number
  relayed: boolean // runs through the rendezvous server's relay
  upgraded: boolean // moved from the relay to a direct path mid-transfer
  resuming: boolean // send: the connection dropped; trying to pick up where it stopped
  pausedByPeer: boolean // paused on the other device, not here
  error: string
  saveDir: string // receive: destination folder
  saved: string[] // receive: full paths of saved files
  startedAt: number
  endedAt: number
  note: string // a few words that go with the files
  noteLost: boolean // send: the other device is too old to show the note
  fromLink: boolean // receive: sent back through a share link; can't be paused
  canResume: boolean // receive: it broke off; the other device can be asked for the rest
}

/** What changes while bytes flow; the rest of the row arrives as 'transfer:update'. */
export type TransferProgress = Pick<Transfer, 'id' | 'fileIndex' | 'done' | 'speed'>

export const isActive = (t: Transfer) =>
  t.status === 'connecting' || t.status === 'waiting' || t.status === 'sending' || t.status === 'receiving'

export interface Offer {
  id: string
  peerId: string
  peerName: string
  files: { name: string; size: number }[]
  total: number
  saveDir: string
  expiresAt: number
  note: string // the sender's words with the files
  fromLink: boolean // someone who opened a share link, not a paired device
  visitorNote: string // who they say they are; proves nothing
}

/** A short text between paired devices (internal/appcore/texts.go). */
export interface TextMsg {
  id: string
  peerId: string
  peerName: string
  direction: 'send' | 'receive'
  body: string
  at: number // unix ms
  unread: boolean // received, not yet copied or closed
  relayed: boolean
}

/** Longest text body, in UTF-8 bytes (protocol.MaxTextBytes). */
export const maxTextBytes = 32 << 10
/** Longest note that goes with files (protocol.MaxNoteBytes). */
export const maxNoteBytes = 4 << 10

/** A text's size as sent: UTF-8 bytes. */
export const textBytes = (s: string) => new TextEncoder().encode(s).length

/** One browser that opened a link (internal/appcore/links.go). */
export interface Visitor {
  session: string
  name: string // generated, e.g. "Orchid Tiger"
  status: 'connecting' | 'waiting' | 'sending' | 'downloaded' | 'asking' | 'replying' | 'done' | 'cancelled' | 'failed' | 'refused' | 'interrupted'
  done: number
  total: number
  speed: number
  error: string
  seenAt: number
  relayed: boolean // connected through the server's relay
  gotFiles: boolean // downloaded the shared files, whatever it does now
  replyDone: number // the batch it is sending here
  replyTotal: number
  sentFiles: number // its files saved here so far
  sentBytes: number
}

/** Files anyone with the link can download in a browser, or a request for files. */
export interface Link {
  id: string
  url: string
  qr: string[] // rows of modules, '1' = dark
  files: { name: string; size: number }[]
  total: number
  unlimited: boolean
  replies: boolean // people who open it may offer files back
  ask: boolean // it only asks for files: nothing to download
  purpose: string // what it asks for, in the owner's words
  ended: string // why it stopped working; '' while it works
  offline: boolean // lost the server for now; trying to get back
  createdAt: number
  codes: boolean // the server can give it a short code
  codePage: string // the address to type the code at
  code: string // the short code that works now; '' = none
  codeEnds: number // unix ms
  codeEnded: string // why the last code stopped working by itself
  visitors: Visitor[]
}

/** New versions (see internal/appcore/updates.go). */
export interface Update {
  state: 'idle' | 'checking' | 'current' | 'downloading' | 'ready' | 'installing' | 'failed' | 'unsupported'
  current: string
  version: string // the newer version, when there is one
  done: number
  total: number
  error: string
  checkedAt: number // unix ms
  auto: boolean
  restartAt: number // unix ms when it installs by itself; 0 = not scheduled
}

export const api = {
  getDevice: () => call<DeviceInfo>('GetDevice'),
  getServerStatus: () => call<ServerStatus>('GetServerStatus'),
  getNetwork: () => call<Network>('GetNetwork'),
  recheckNetwork: () => call<void>('RecheckNetwork'),
  /** Restarts networking in place, applying the listening port. */
  restart: () => call<void>('Restart'),
  getSettings: () => call<Settings>('GetSettings'),
  saveSettings: (s: Settings) => call<void>('SaveSettings', s),
  setDeviceName: (name: string) => call<void>('SetDeviceName', name),
  /** Desktop only: Android decides where received files go. */
  chooseFolder: (title: string, start: string) => call<string>('ChooseFolder', title, start),
  listPeers: () => call<Peer[]>('ListPeers'),
  removePeer: (id: string) => call<void>('RemovePeer', id),
  /** Saves the order the user arranged the peers in. */
  reorderPeers: (ids: string[]) => call<void>('ReorderPeers', ids),
  updatePeer: (id: string, u: PeerUpdate) => call<Peer>('UpdatePeer', id, u),
  startInvite: () => call<Invite>('StartInvite'),
  cancelInvite: () => call<void>('CancelInvite'),
  joinWithCode: (code: string) => call<Peer>('JoinWithCode', code),
  pickFiles: backend.pickFiles,
  pickFolder: backend.pickFolder,
  pickMedia: backend.pickMedia,
  /** Desktop only: saves a pasted file (base64) and returns its path to send. */
  savePasted: (name: string, data: string) => call<string>('SavePasted', name, data),
  /** note (may be empty) is shown with the offer on the other device. */
  sendFiles: (peerId: string, files: PickedFile[], note = '') =>
    call<Transfer>(isAndroid ? 'SendDocuments' : 'SendFiles', peerId, files, note),
  cancelTransfer: (id: string) => call<void>('CancelTransfer', id),
  retryTransfer: (id: string) => call<Transfer>('RetryTransfer', id),
  pauseTransfer: (id: string) => call<void>('PauseTransfer', id),
  resumeTransfer: (id: string) => call<Transfer>('ResumeTransfer', id),
  listTransfers: () => call<Transfer[]>('ListTransfers'),
  clearFinishedTransfers: () => call<void>('ClearFinishedTransfers'),
  listOffers: () => call<Offer[]>('ListOffers'),
  respondOffer: (id: string, accept: boolean) => call<void>('RespondOffer', id, accept),
  /** Resolves once the text was shown on the other device. */
  sendText: (peerId: string, body: string) => call<TextMsg>('SendText', peerId, body),
  listTexts: () => call<TextMsg[]>('ListTexts'),
  markTextRead: (id: string) => call<void>('MarkTextRead', id),
  /** Opens an http(s) link in the system browser; anything else is refused. */
  openUrl: backend.openUrl,
  showFile: backend.showFile,
  /** Android: hands text (a link) to another app through the share menu. */
  shareText: backend.shareText,
  openFolder: backend.openFolder,
  getUpdate: () => call<Update>('GetUpdate'),
  checkForUpdate: () => call<Update>('CheckForUpdate'),
  setAutoUpdate: (on: boolean) => call<void>('SetAutoUpdate', on),
  /** Restarts into the new version (computer) or opens Android's installer. */
  installUpdate: () => call<void>('InstallUpdate'),
  postponeUpdate: () => call<void>('PostponeUpdate'),
  linksAvailable: () => call<boolean>('LinksAvailable'),
  listLinks: () => call<Link[]>('ListLinks'),
  createLink: (files: PickedFile[], unlimited: boolean, replies: boolean) =>
    call<Link>(isAndroid ? 'CreateLinkDocuments' : 'CreateLink', files, unlimited, replies),
  createAskLink: (purpose: string, unlimited: boolean) => call<Link>('CreateAskLink', purpose, unlimited),
  stopLink: (id: string) => call<void>('StopLink', id),
  setLinkUnlimited: (id: string, on: boolean) => call<void>('SetLinkUnlimited', id, on),
  setLinkReplies: (id: string, on: boolean) => call<void>('SetLinkReplies', id, on),
  newLinkCode: (id: string) => call<void>('NewLinkCode', id),
  stopLinkCode: (id: string) => call<void>('StopLinkCode', id),
  cancelLinkVisitor: (id: string, session: string) => call<void>('CancelLinkVisitor', id, session),
}

interface EventMap {
  'server:status': ServerStatus
  'network:changed': Network
  'device:changed': DeviceInfo
  'node:error': string
  'peers:changed': Peer[]
  'pair:done': Peer
  'pair:failed': string
  'transfer:update': Transfer
  'transfer:progress': TransferProgress
  'transfers:cleared': null
  'offer:new': Offer
  'offer:closed': { id: string; reason: string }
  'peer:removedUs': Peer
  'update:changed': Update
  'link:update': Link
  'link:removed': string
  'text:new': TextMsg
  'text:update': TextMsg
}

export function on<K extends keyof EventMap>(event: K, fn: (data: EventMap[K]) => void): () => void {
  return backend.subscribe(event, fn as (data: unknown) => void)
}

// Go errors arrive as rejected promises carrying a plain string.
export function errorText(e: unknown): string {
  if (typeof e === 'string') return e
  if (e instanceof Error) return e.message
  return String(e)
}
