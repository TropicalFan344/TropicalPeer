// Getting a link by its short code, like 7-orchid-tiger, instead of by
// scanning or clicking it. The number brings us to the link's owner through
// the server; the words never leave this page. The owner's app and we run a
// PAKE (CPace) over them, we prove we got the same key, and it sends the
// link encrypted with that key. The other side is internal/linkshare/code.go;
// the PAKE matches filippo.io/cpace.
import { ed25519, RistrettoPoint } from '@noble/curves/ed25519'
import { hkdf } from '@noble/hashes/hkdf'
import { hmac } from '@noble/hashes/hmac'
import { sha256 } from '@noble/hashes/sha2'
import { words } from './words'

export type Code = { number: string; text: string }
// error: the message for it, from the page's texts
export type CodeResult = { link: string; secret: string } | { error: string }

const errors = ['codeWrong', 'codeGone', 'codePair', 'codeLimit']
const answerLimit = 20_000

/**
 * Reads a typed code ("7 Orchid tiger"). A word no code has is a typo: saying
 * so here (unknown) saves one of the code's tries. Undefined: not a code at all.
 */
export function parseCode(input: string): Code | { unknown: string } | undefined {
  // NFKC: full-width letters and digits, from Chinese or Japanese keyboards.
  // Keyboards also turn - into other dashes, and ー sits on its key in Japanese.
  const parts = input
    .normalize('NFKC')
    .toLowerCase()
    .split(/[\s\p{Pd}\u2212\u30fc_.]+/u)
    .filter(Boolean)
  if (parts.length !== 3 || !/^\d{1,5}$/.test(parts[0]) || !parts.slice(1).every((w) => /^\p{L}+$/u.test(w))) return
  const unknown = parts.slice(1).find((w) => !words.has(w))
  if (unknown) return { unknown }
  return { number: parts[0], text: parts.join('-') }
}

const enc = new TextEncoder()
const fromB64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))
const toB64 = (b: Uint8Array) => btoa(String.fromCharCode(...b))

function context(number: string): Uint8Array {
  const parts = ['cpace-r255', 'tropicalpeer-link-owner', 'tropicalpeer-link-page', 'tropicalpeer-link-code/1 ' + number]
  return Uint8Array.from(
    parts.flatMap((p) => {
      const b = enc.encode(p)
      return [b.length >> 8, b.length & 255, ...b]
    }),
  )
}

/** CPace's answering side: our message and the shared key. */
function exchange(code: Code, msgA: Uint8Array): { msgB: Uint8Array; key: Uint8Array } {
  if (msgA.length !== 48) throw new Error('bad message')
  const generator = RistrettoPoint.hashToCurve(hkdf(sha256, enc.encode(code.text), msgA.slice(0, 16), context(code.number), 64))
  // 64 random bytes, so reducing them leaves no bias worth the name.
  let r = 0n
  for (const b of crypto.getRandomValues(new Uint8Array(64))) r = (r << 8n) | BigInt(b)
  const secret = (r % (ed25519.CURVE.n - 1n)) + 1n
  const msgB = generator.multiply(secret).toRawBytes()
  const theirs = RistrettoPoint.fromHex(msgA.slice(16)) // refuses an invalid point
  if (theirs.equals(RistrettoPoint.ZERO)) throw new Error('bad message')
  const shared = theirs.multiply(secret).toRawBytes()
  return { msgB, key: hmac(sha256, new Uint8Array([...msgA, ...msgB]), shared) }
}

const derive = (key: Uint8Array, purpose: string) => hkdf(sha256, key, undefined, 'tropicalpeer link code ' + purpose, 32)

async function open(key: Uint8Array, box: Uint8Array): Promise<{ link: string; secret: string }> {
  const k = await crypto.subtle.importKey('raw', derive(key, 'link'), 'AES-GCM', false, ['decrypt'])
  // The key opens exactly one message, so the nonce is all zeros.
  const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: new Uint8Array(12) }, k, box)
  const l = JSON.parse(new TextDecoder().decode(plain))
  if (!/^[A-Z2-7]{16}$/.test(l.link) || !/^[\w-]+$/.test(l.secret)) throw new Error('bad link')
  return l
}

/** Asks the code's owner for the link. */
export function redeem(code: Code): Promise<CodeResult> {
  return new Promise((resolve) => {
    const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws')
    let key: Uint8Array | undefined
    let opening = false // the link arrived; the server hanging up is fine now
    const finish = (r: CodeResult) => {
      clearTimeout(timer)
      resolve(r) // only the first counts
      ws.close()
    }
    // Once connected, the server answers at once: silence is the owner's app.
    let connected = false
    const timer = setTimeout(() => finish({ error: connected ? 'codeSilent' : 'codeOffline' }), answerLimit)
    ws.onopen = () => {
      connected = true
      ws.send(JSON.stringify({ type: 'code', number: code.number }))
    }
    ws.onclose = ws.onerror = () => {
      if (!opening) finish({ error: 'codeOffline' })
    }
    ws.onmessage = (ev) => {
      try {
        const m = JSON.parse(ev.data)
        if (m.type === 'error') {
          // An older server doesn't know codes and calls the link gone.
          finish({ error: m.error === 'busy' ? 'codeBusy' : errors.includes(m.error) ? m.error : 'codeGone' })
        } else if (m.type === 'ended') {
          if (!opening) finish({ error: 'codeGone' })
        } else if (m.type === 'signal' && m.data.pake && !key) {
          const x = exchange(code, fromB64(m.data.pake))
          key = x.key
          ws.send(JSON.stringify({ type: 'signal', data: { pake: toB64(x.msgB), proof: toB64(derive(key, 'page proof')) } }))
        } else if (m.type === 'signal' && m.data.box && key) {
          opening = true
          open(key, fromB64(m.data.box)).then(finish, () => finish({ error: 'codeWrong' }))
        }
      } catch {
        finish({ error: 'codeOffline' })
      }
    }
  })
}
