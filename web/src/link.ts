// The browser side of share by link: signaling over the server's WebSocket,
// a WebRTC DataChannel to the sender's device, and the checks that keep a
// server in the middle out (see internal/linkshare):
//  1. through the server, prove we have the link's secret ("hello"); only
//     then does the sender admit us and the server give STUN/TURN servers;
//  2. on the DataChannel, prove the secret again and check the sender's
//     signature, made with the key the link ID is a hash of; both bound to
//     the DTLS fingerprints.
import { ed25519 } from '@noble/curves/ed25519'
import { hmac as hmacOf } from '@noble/hashes/hmac'
import { sha256 } from '@noble/hashes/sha2'

export type FileInfo = { name: string; size: number }
// ticket: for coming back after a lost connection (internal/linkshare/resume.go).
// ask: the link only asks for files, for purpose; reply: files may be offered.
export type Hello = { name: string; from: string; files: FileInfo[]; total: number; reply?: boolean; ask?: boolean; purpose?: string; ticket?: string }
// error is a code: 'cancel' (the sender cancelled), 'lost', 'unreadable',
// 'changed' (the file isn't the one we have part of), 'cancelled' (here), or the browser's own message when saving failed (savingFailed).
export type GetResult = { sha256?: string; error?: string; savingFailed?: boolean }

type Handlers = {
  onHello: (h: Hello) => void
  // gone, used, busy, auth, cancel, lost or unreachable
  onError: (code: string) => void
  // The link's owner turned sending files on or off.
  onReplies: (on: boolean) => void
}

const authContext = 'tropicalpeer-link-v2'

// Sending files back (see internal/linkshare/reply.go).
export const maxReplyFiles = 100
const maxOfferBytes = 60_000 // an offer must fit one message
const replyChunk = 64 * 1024
const replyRead = 4 << 20
const replyHighWater = 4 << 20
const replyLowWater = 1 << 20

/** Whether these files fit in one offer. */
export function offerFits(files: File[]) {
  const list = files.map((f) => ({ name: f.name, size: f.size }))
  return files.length <= maxReplyFiles && new TextEncoder().encode(JSON.stringify(list)).length <= maxOfferBytes
}

type ReplyEvent =
  | { type: 'asking'; seconds: number }
  | { type: 'answer'; ok: boolean; error?: string }
  | { type: 'saved'; index: number }
  | { type: 'stop'; code: string }

function b64urlDecode(s: string): Uint8Array {
  const pad = s.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((s.length + 3) % 4)
  return Uint8Array.from(atob(pad), (c) => c.charCodeAt(0))
}

function b64urlEncode(b: Uint8Array): string {
  return btoa(String.fromCharCode(...b)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

// The DTLS fingerprint in a description. Exactly one is accepted: with
// several, the browser's DTLS could accept a certificate by one of them
// while the key check covers another.
function fingerprint(sdp: string | undefined): string {
  const found = new Set<string>()
  for (const line of (sdp ?? '').split(/\r?\n/)) {
    const m = line.match(/^a=fingerprint:(\S+) (\S+)/)
    if (m) found.add(m[1].toLowerCase() + ' ' + m[2].toUpperCase())
  }
  const [only] = found
  if (found.size !== 1 || !only.startsWith('sha-256 ')) throw new Error('no single sha-256 DTLS fingerprint')
  return only.slice('sha-256 '.length)
}

function hexFingerprint(b: Uint8Array): string {
  return Array.from(b, (x) => x.toString(16).toUpperCase().padStart(2, '0')).join(':')
}

// The certificate the sender actually presented, where the browser says
// (Chromium): it must be the one in its description.
function remoteCertMatches(pc: RTCPeerConnection, fp: string): boolean {
  const transport = pc.sctp?.transport as (RTCDtlsTransport & { getRemoteCertificates?: () => ArrayBuffer[] }) | undefined
  const certs = transport?.getRemoteCertificates?.()
  if (!certs?.length) return true // not available here; the single-fingerprint rule stands
  return hexFingerprint(sha256(new Uint8Array(certs[0]))) === fp
}

// The link ID for a public key, as the sender's app makes it
// (rendezvous.LinkIDFor): base32 of the first 10 bytes of a hash.
function linkIDFor(pub: Uint8Array): string {
  const prefix = new TextEncoder().encode('tropicalpeer-link-id\n')
  const h = sha256(new Uint8Array([...prefix, ...pub])).slice(0, 10)
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = 0
  let value = 0
  let out = ''
  for (const b of h) {
    value = (value << 8) | b
    bits += 8
    while (bits >= 5) {
      out += alphabet[(value >>> (bits - 5)) & 31]
      bits -= 5
    }
  }
  return out
}

// With the ticket of a lost connection, the sender takes us for the same
// person and the download can go on.
export async function connect(link: string, secret: string, h: Handlers, ticket?: string) {
  const key = await crypto.subtle.importKey('raw', b64urlDecode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign', 'verify'])
  const payload = (role: string, session: string, senderFP: string, browserFP: string) =>
    new TextEncoder().encode([authContext, role, link, session, senderFP, browserFP].join('\n'))
  const hmac = async (data: Uint8Array) => b64urlEncode(new Uint8Array(await crypto.subtle.sign('HMAC', key, data)))

  const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws')
  let pc: RTCPeerConnection | undefined
  let dc: RTCDataChannel | undefined
  let session = ''
  let finished = false
  let authed = false
  const early: RTCIceCandidateInit[] = []
  let inbox = Promise.resolve()

  // The file being received: chunks go to onChunk, one at a time.
  let current:
    | { onChunk: (b: Uint8Array) => Promise<void>; writes: Promise<void>; resolve: (r: GetResult) => void; broken: boolean }
    | undefined

  // The batch being sent back: what the sender's app says about it.
  let replying: { push: (e: ReplyEvent) => void } | undefined

  const failOnce = (code: string) => {
    if (finished) return
    finished = true
    const c = current
    current = undefined
    // What arrived is saved first, so whoever resumes knows where it ends.
    c?.writes.then(() => c.resolve({ error: ['cancel', 'unreadable', 'changed'].includes(code) ? code : 'lost' }))
    replying?.push({ type: 'stop', code: 'lost' })
    h.onError(code)
    pc?.close()
    ws.close()
  }

  const signal = (data: unknown) => {
    if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'signal', data }))
  }

  ws.onmessage = async (ev) => {
    const m = JSON.parse(ev.data)
    if (m.type === 'error') return failOnce(m.error)
    if (m.type === 'ended') {
      if (!authed) failOnce('gone')
      return
    }
    if (m.type === 'opened') {
      // Prove we have the secret; the sender admits us only then.
      session = m.session
      const hello = await hmac(new TextEncoder().encode([authContext, 'hello', link, session].join('\n')))
      const proof = [authContext, 'resume', link, session].join('\n')
      const resume = ticket && b64urlEncode(hmacOf(sha256, b64urlDecode(ticket), new TextEncoder().encode(proof)))
      signal({ hello, resumes: true, resume })
      return
    }
    if (m.type === 'admitted') {
      pc = new RTCPeerConnection({ iceServers: m.ice ?? [] })
      dc = pc.createDataChannel('files', { ordered: true })
      dc.binaryType = 'arraybuffer'
      pc.onicecandidate = (e) => e.candidate && signal({ candidate: e.candidate.toJSON() })
      pc.onconnectionstatechange = () => {
        if (pc?.connectionState === 'failed') failOnce('unreachable')
      }
      dc.onopen = onOpen
      // One message at a time, in order: checking the sender's key is
      // async, and what follows it (the file list) must wait for it.
      dc.onmessage = (ev) => {
        inbox = inbox.then(() => onMessage(ev)).catch((e) => {
          })
      }
      dc.onclose = () => failOnce('lost')
      const offer = await pc.createOffer()
      await pc.setLocalDescription(offer)
      signal({ sdp: pc.localDescription })
      return
    }
    if (m.type === 'signal' && pc) {
      const d = m.data
      if (d.sdp) {
        await pc.setRemoteDescription(d.sdp)
        for (const c of early.splice(0)) await pc.addIceCandidate(c).catch(() => {})
      } else if (d.candidate) {
        if (pc.remoteDescription) await pc.addIceCandidate(d.candidate).catch(() => {})
        else early.push(d.candidate)
      }
    }
  }
  // Never got through to the server: that's a connection problem, not the
  // end of the link.
  let reached = false
  ws.onerror = () => {
    if (!authed) failOnce(reached ? 'gone' : 'unreachable')
  }
  ws.onopen = () => {
    reached = true
    ws.send(JSON.stringify({ type: 'open', link }))
  }

  let fps: [string, string] = ['', ''] // sender, browser

  async function onOpen() {
    try {
      fps = [fingerprint(pc!.remoteDescription?.sdp), fingerprint(pc!.localDescription?.sdp)]
    } catch {
      return failOnce('auth')
    }
    if (!remoteCertMatches(pc!, fps[0])) return failOnce('auth')
    dc!.send(JSON.stringify({ type: 'auth', mac: await hmac(payload('browser', session, ...fps)) }))
  }

  async function onMessage(ev: MessageEvent) {
    if (typeof ev.data !== 'string') {
      if (!authed || !current) return
      const chunk = new Uint8Array(ev.data as ArrayBuffer)
      const c = current
      c.writes = c.writes
        .then(() => (c.broken ? undefined : c.onChunk(chunk)))
        .catch((e) => {
          // Saving failed, most often because the download was cancelled
          // in the browser: stop the sender instead of letting it send the
          // rest into nowhere.
          if (c.broken) return
          c.broken = true
          if (current === c) current = undefined
          c.resolve({ error: String(e?.message ?? e), savingFailed: true })
          stopSender()
        })
      return
    }
    const m = JSON.parse(ev.data)
    if (!authed) {
      if (m.type === 'error') return failOnce(m.error)
      if (m.type !== 'auth') return
      // Only the sender has the link's key: its ID is a hash of the public
      // key, and the signature covers this connection's fingerprints.
      let ok = false
      try {
        const pub = b64urlDecode(m.pub)
        ok = linkIDFor(pub) === link && ed25519.verify(b64urlDecode(m.sig), payload('sender', session, ...fps), pub)
      } catch {}
      if (!ok) return failOnce('auth')
      authed = true
      ws.close() // signaling is no longer needed
      return
    }
    switch (m.type) {
      case 'hello':
        h.onHello({ ...m, files: m.files ?? [], total: m.total ?? 0 } as Hello)
        break
      case 'end': {
        const c = current
        if (!c) return
        current = undefined
        c.writes.then(() => {
          if (!c.broken) c.resolve({ sha256: m.sha256 })
        })
        break
      }
      case 'replies':
        h.onReplies(!!m.reply)
        break
      case 'replyAsking':
        replying?.push({ type: 'asking', seconds: m.seconds ?? 0 })
        break
      case 'replyAnswer':
        replying?.push({ type: 'answer', ok: !!m.ok, error: m.error })
        break
      case 'saved':
        replying?.push({ type: 'saved', index: m.index ?? 0 })
        break
      case 'replyStop':
        replying?.push({ type: 'stop', code: m.error })
        break
      case 'cancel':
        failOnce('cancel')
        break
      case 'error':
        failOnce(m.error)
        break
    }
  }

  let cancelReply: (() => void) | undefined

  // Sends files, one after the other. code is '' once they are all saved over
  // there, or why not: a code from the sender's app, or 'cancelled',
  // 'unreadable' or 'lost'. saved says how many arrived either way.
  async function sendFiles(
    files: File[],
    note: string,
    on: { asking: (seconds: number) => void; accepted: () => void; file: (index: number) => void; progress: (sent: number) => void },
  ): Promise<{ code: string; saved: number }> {
    const events: ReplyEvent[] = []
    let wake = () => {}
    let stopped = '' // why to stop, as soon as possible
    let saved = 0
    const stop = (code: string) => {
      stopped ||= code
      wake()
    }
    replying = {
      push(e) {
        if (e.type === 'stop') stopped ||= e.code
        events.push(e)
        wake()
      },
    }
    cancelReply = () => stop('cancelled')
    const channel = dc!
    const nextEvent = async (): Promise<ReplyEvent | undefined> => {
      while (!events.length && !stopped) await new Promise<void>((r) => (wake = r))
      return stopped ? undefined : events.shift()
    }
    // Whatever stopped the batch, the app is told we've stopped sending.
    const ended = () => {
      if (stopped !== 'lost') {
        try {
          channel.send(JSON.stringify({ type: 'replyCancel' }))
        } catch {}
      }
      return { code: stopped, saved }
    }
    try {
      channel.send(JSON.stringify({ type: 'offer', note, files: files.map((f) => ({ name: f.name, size: f.size })) }))
      for (;;) {
        const e = await nextEvent()
        if (!e) return ended()
        if (e.type === 'asking') {
          on.asking(e.seconds)
          continue
        }
        if (e.type !== 'answer' || !e.ok) return { code: (e.type === 'answer' && e.error) || 'declined', saved }
        break
      }
      on.accepted()

      channel.bufferedAmountLowThreshold = replyLowWater
      let sent = 0
      for (let i = 0; i < files.length; i++) {
        const file = files[i]
        on.file(i)
        channel.send(JSON.stringify({ type: 'put', index: i }))
        const hash = sha256.create()
        for (let at = 0; at < file.size; ) {
          let block: Uint8Array
          try {
            block = new Uint8Array(await file.slice(at, at + replyRead).arrayBuffer())
          } catch {
            stopped ||= 'unreadable'
            return ended()
          }
          if (!block.length) {
            stopped ||= 'unreadable' // the file got shorter
            return ended()
          }
          for (let k = 0; k < block.length; k += replyChunk) {
            const chunk = block.subarray(k, k + replyChunk)
            hash.update(chunk)
            while (channel.bufferedAmount > replyHighWater && !stopped) {
              await new Promise<void>((r) => {
                wake = r
                channel.onbufferedamountlow = () => r()
              })
            }
            if (stopped) return ended()
            channel.send(chunk)
            sent += chunk.length
            on.progress(Math.max(0, sent - channel.bufferedAmount))
          }
          at += block.length
        }
        const sum = Array.from(hash.digest(), (b) => b.toString(16).padStart(2, '0')).join('')
        channel.send(JSON.stringify({ type: 'fin', index: i, sha256: sum }))
        const e = await nextEvent()
        if (!e) return ended()
        if (e.type !== 'saved' || e.index !== i) {
          stopped ||= 'damaged'
          return ended()
        }
        saved++
      }
      return { code: '', saved }
    } catch {
      stopped ||= 'lost'
      return { code: stopped, saved }
    } finally {
      replying = undefined
      cancelReply = undefined
    }
  }

  function stopSender() {
    finished = true
    try {
      dc?.send(JSON.stringify({ type: 'cancel' }))
    } catch {}
    setTimeout(() => pc?.close(), 300)
  }

  return {
    // from: the part of the file we have already, and its hash.
    get(index: number, onChunk: (b: Uint8Array) => Promise<void>, from?: { offset: number; prefix: string }): Promise<GetResult> {
      return new Promise((resolve) => {
        if (finished || dc?.readyState !== 'open') return resolve({ error: 'lost' })
        current = { onChunk, writes: Promise.resolve(), resolve, broken: false }
        dc.send(JSON.stringify({ type: 'get', index, ...from }))
      })
    },
    // Drops a connection that isn't getting anywhere, without a word.
    abandon() {
      finished = true
      pc?.close()
      ws.close()
    },
    cancel() {
      current?.resolve({ error: 'cancelled' })
      current = undefined
      stopSender()
    },
    sendFiles,
    cancelSend() {
      cancelReply?.()
    },
    // A finished download on a page that can still send files back.
    downloaded() {
      try {
        dc?.send(JSON.stringify({ type: 'downloaded' }))
      } catch {}
    },
    finish() {
      finished = true
      try {
        dc?.send(JSON.stringify({ type: 'done' }))
      } catch {}
      setTimeout(() => pc?.close(), 1000)
    },
  }
}
