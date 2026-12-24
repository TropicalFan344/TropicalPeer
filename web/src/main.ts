import { sha256 } from '@noble/hashes/sha2'
import { connect, maxReplyFiles, offerFits, type Hello } from './link'
import { parseCode, redeem } from './code'
import { openSink, type Sink } from './sink'
import { initI18n, t } from './i18n'
import { bed } from './bed'
import '@fontsource-variable/jost'

const view = document.getElementById('view')!
const announce = document.getElementById('announce')!

// Screen readers hear each new state's heading and first line once, not every
// progress tick, and keyboard focus moves to the new state.
function render(html: string) {
  atHome = false
  dropInto = undefined
  view.innerHTML = html
  const heading = view.querySelector('h1')
  const said = [heading?.textContent, view.querySelector('p')?.textContent].filter(Boolean)
  // A pause between the two, unless the heading ends in its own ("Connecting…").
  announce.textContent = said.join(/[.…!?。！？]$/.test(said[0] ?? '') ? ' ' : '. ')
  heading?.setAttribute('tabindex', '-1')
  heading?.focus({ preventScroll: true })
}

function esc(s: string) {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)
}

// Sizes read the same as in the app (frontend/src/lib/format.ts).
function size(bytes: number) {
  if (bytes < 1024) return `${Math.round(bytes)} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let v = bytes / 1024
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v >= 100 || Number.isInteger(v) ? Math.round(v) : v.toFixed(1)} ${units[i]}`
}

// Lucide's shield-check, for the line that says how the files travel.
const shield = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/></svg>`

// On phones a download should land in Downloads like any other; the save
// dialog is only worth its extra step on a computer.
function isPhone() {
  const uad = (navigator as Navigator & { userAgentData?: { mobile: boolean } }).userAgentData
  return uad ? uad.mobile : /Android|iPhone|iPad|Mobile/i.test(navigator.userAgent)
}

type Action = { label: string; run: () => void }

// Buttons for the ways forward; wireActions makes them work once drawn.
const actionButtons = (actions: Action[]) => actions.map((a, i) => `<button class="${i ? 'quiet' : ''}" data-a="${i}">${esc(a.label)}</button>`).join('')
function wireActions(actions: Action[]) {
  view.querySelectorAll<HTMLButtonElement>('button[data-a]').forEach((b) => b.addEventListener('click', () => actions[Number(b.dataset.a)].run()))
}

/** What went wrong, and a button for the way forward if there is one. */
function fail(title: string, detail: string, action?: Action) {
  const actions = action ? [action] : []
  render(`<h1>${esc(title)}</h1><p class="muted">${esc(detail)}</p>${actionButtons(actions)}`)
  wireActions(actions)
}

/** Opens the link anew without reloading, which would fail while offline. */
const reopen = (): Action => ({
  label: t('tryAgain'),
  run: () => {
    connectionGone = false
    onGone = undefined
    hello = undefined
    openPage()
  },
})

/** A failure the page knows by code: gone, used, busy, auth, cancel, lost, unreachable. */
function failWith(code: string) {
  const known = ['gone', 'used', 'busy', 'auth', 'cancel', 'lost', 'unreachable', 'unreadable']
  const c = known.includes(code) ? code : 'unreachable'
  // The rest take a new link from the sender.
  const action = ['busy', 'lost', 'unreachable'].includes(c) ? reopen() : c === 'auth' ? { label: t('codeInstead'), run: enterCode } : undefined
  fail(t(c + 'Title'), t(c + 'Body'), action)
}

// Where the page is, or where a short code takes it (enterCode).
let link = location.pathname.split('/').filter(Boolean).pop() ?? ''
let secret = location.hash.slice(1)

initI18n().then(() => {
  if (/\/r\/?$/.test(location.pathname) && !secret) enterCode()
  else if (!/^[A-Z2-7]{16}$/.test(link) || !secret) failWith('auth')
  else openPage()
})

function openPage() {
  render(`<h1>${esc(t('connectingTitle'))}</h1><p class="muted">${esc(t('connectingBody'))}</p>`)
  start()
}

// The page's own address, without a link: for typing a link's short code.
function enterCode() {
  render(`
    <h1>${esc(t('codeTitle'))}</h1>
    <p class="muted">${esc(t('codeBody'))}</p>
    <form id="code-form" novalidate>
      <label class="field">${esc(t('codeLabel'))}
        <input id="code" class="code" type="text" autocomplete="off" autocapitalize="none"
          autocorrect="off" spellcheck="false" enterkeyhint="go" maxlength="60" aria-describedby="code-hint code-error" />
      </label>
      <p class="muted small" id="code-hint">${esc(t('codeShape'))}</p>
      <p class="bad small" id="code-error" role="alert"></p>
      <button id="code-go">${esc(t('codeGo'))}</button>
    </form>
  `)
  const input = document.getElementById('code') as HTMLInputElement
  const go = document.getElementById('code-go') as HTMLButtonElement
  const error = document.getElementById('code-error')!
  const hint = document.getElementById('code-hint')!
  const say = (key: string, params = {}) => {
    error.textContent = key && t(key, params)
    hint.hidden = key === 'codeShape' // the error says the same
    input.setAttribute('aria-invalid', String(!!key))
  }
  input.focus()
  input.addEventListener('input', () => say(''))
  document.getElementById('code-form')!.addEventListener('submit', async (e) => {
    e.preventDefault()
    if (go.disabled) return
    const code = parseCode(input.value)
    if (!code) {
      say('codeShape')
      input.focus()
      return
    }
    if ('unknown' in code) {
      say('codeWord', { word: code.unknown })
      input.focus()
      return
    }
    say('')
    go.disabled = input.readOnly = true
    go.textContent = t('codeChecking')
    const r = await redeem(code)
    if ('error' in r) {
      go.disabled = input.readOnly = false
      go.textContent = t('codeGo')
      say(r.error)
      input.focus()
      return
    }
    // From here on it's the link's own page, also after a reload.
    link = r.link
    secret = r.secret
    history.replaceState(null, '', link + '#' + secret)
    openPage()
  })
}

async function start() {
  // The service worker streams downloads to disk where the file picker
  // isn't available; register it early so it's ready by the first click.
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('./sw.js', { scope: './' }).catch(() => {})
  }
  // Reloaded after losing the connection: come back as the same person, or
  // a one-person link would still be held for the page that's gone.
  const { session, h, code } = await open(savedTicket())
  if (session && h) showHello(session, h)
  else failWith(code ?? 'unreachable')
}

type Opened = { session?: Session; h?: Hello; code?: string }

/** Opens the link, up to the file list or the reason it failed. */
function open(ticket?: string, attempt?: { abandon?: () => void }): Promise<Opened> {
  return new Promise((resolve) => {
    let session: Session | undefined
    let up = false
    connect(
      link,
      secret,
      {
        onHello: (h) => {
          up = true
          connectionGone = false
          resolve({ session, h })
        },
        onError: (code) => {
          if (!up) return resolve({ code })
          connectionGone = true
          if (fetching) return // the download deals with it
          if (onGone) onGone()
          else failWith(code)
        },
        onReplies: (on) => {
          if (hello) hello.reply = on
          if (atHome && !connectionGone) homeScreen()
        },
      },
      ticket,
    ).then(
      (s) => {
        session = s
        if (attempt) attempt.abandon = s.abandon
      },
      () => resolve({ code: 'unreachable' }),
    )
  })
}

// ---- Coming back after a lost connection ----

// How long the page tries by itself; the sender keeps the person's place on
// a one-person link for as long (holdFor in internal/linkshare/resume.go).
const resumeFor = 10 * 60_000
const resumeWaits = [1, 2, 4, 8, 15, 30].map((s) => s * 1000)
const attemptLimit = 45_000

// The ticket is only stored while the connection is lost, for a reload.
const ticketKey = () => 'resume:' + link
function savedTicket() {
  try {
    const ticket = sessionStorage.getItem(ticketKey()) ?? undefined
    sessionStorage.removeItem(ticketKey())
    return ticket
  } catch {
    return undefined // storage is off
  }
}
function saveTicket(ticket: string) {
  try {
    sessionStorage.setItem(ticketKey(), ticket)
  } catch {}
}

/**
 * Gets a lost download's connection back, showing that it's trying. code is
 * 'cancelled' if the person gave up, or why the link can't be used any more.
 */
async function comeBack(h: Hello, done: number): Promise<Opened> {
  const ticket = h.ticket!
  saveTicket(ticket)
  let wake = () => {}
  let cancelled = false
  let wait = 0 // the next of resumeWaits
  // Now is a good moment: whatever is going on starts over right away.
  const poke = () => {
    if (document.hidden) return
    wait = 0
    wake()
  }
  window.addEventListener('online', poke)
  document.addEventListener('visibilitychange', poke)
  const p = h.total ? (done / h.total) * 100 : 100
  const screen = (trying: boolean) => {
    render(`
      <h1>${esc(t(trying ? 'resumingTitle' : 'stoppedTitle'))}</h1>
      <p>${esc(t(trying ? 'resumingBody' : 'resumeLaterBody', { from: senderName(h) }))}</p>
      <div class="wave-track" role="progressbar" aria-label="${esc(t('downloading'))}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${Math.round(p)}">
        <div class="wave-laid-length" style="clip-path: inset(0 ${100 - p}% 0 0)"><div class="wave-fill"></div></div>
      </div>
      <p class="muted small">${esc(t('progress', { done: size(done), total: size(h.total) }))}</p>
      <button id="now">${esc(t(trying ? 'resumeNow' : 'resumeAgain'))}</button>
      <button class="quiet" id="stop">${esc(t('cancel'))}</button>
    `)
    document.getElementById('now')!.addEventListener('click', poke)
    document.getElementById('stop')!.addEventListener('click', () => {
      cancelled = true
      wake()
    })
  }
  // Waits for ms (undefined: no limit), a button, or the network's return.
  const pause = (ms?: number) =>
    new Promise<void>((resolve) => {
      const timer = ms === undefined ? undefined : setTimeout(resolve, ms)
      wake = () => {
        clearTimeout(timer)
        resolve()
      }
    })
  try {
    for (;;) {
      screen(true)
      const until = Date.now() + resumeFor
      wait = 0
      while (Date.now() < until) {
        await pause(resumeWaits[Math.min(wait++, resumeWaits.length - 1)])
        if (cancelled) return { code: 'cancelled' }
        const attempt: { abandon?: () => void } = {}
        const got = await Promise.race([open(ticket, attempt), pause(attemptLimit).then((): Opened => ({}))])
        if (!got.session) attempt.abandon?.()
        if (cancelled) {
          got.session?.abandon()
          return { code: 'cancelled' }
        }
        // Some answers won't change by trying again; anything else might.
        if (got.session || ['used', 'auth', 'cancel'].includes(got.code ?? '')) {
          savedTicket()
          return got
        }
      }
      screen(false)
      await pause()
      if (cancelled) return { code: 'cancelled' }
    }
  } finally {
    window.removeEventListener('online', poke)
    document.removeEventListener('visibilitychange', poke)
  }
}

type Session = Awaited<ReturnType<typeof connect>>

// ---- Sending files to the link's owner ----

const senderName = (h: Hello) => h.from || t('someone')

// After a finished download the connection only serves for sending files
// back: losing it takes that away, but the download still succeeded.
let connectionGone = false
let onGone: (() => void) | undefined

let hello: Hello | undefined
// The screen the person comes back to, and whether it's showing now.
let homeScreen = () => {}
let atHome = false
// The files picked so far, and what they wrote: both survive a failed try.
let chosen: File[] = []
let visitorWords = ''
let sendingBack = false
let dropInto: ((files: File[]) => void) | undefined

window.addEventListener('beforeunload', (e) => {
  if (sendingBack) e.preventDefault()
})

// Files can be dropped anywhere on a screen that takes them.
const dragsFiles = (e: DragEvent) => !!dropInto && !!e.dataTransfer?.types.includes('Files')
window.addEventListener('dragover', (e) => {
  if (!dragsFiles(e)) return
  e.preventDefault()
  document.body.classList.add('dropping')
})
window.addEventListener('dragleave', (e) => {
  if (!e.relatedTarget) document.body.classList.remove('dropping')
})
window.addEventListener('drop', (e) => {
  document.body.classList.remove('dropping')
  if (!dragsFiles(e)) return
  e.preventDefault()
  const files = Array.from(e.dataTransfer?.files ?? [])
  if (files.length) dropInto?.(files)
})

const canSend = (h: Hello) => !!h.reply && !connectionGone
const picker = '<input type="file" id="pick" multiple hidden>'

function addFiles(files: File[]) {
  const key = (f: File) => `${f.name}/${f.size}/${f.lastModified}`
  const have = new Set(chosen.map(key))
  chosen = chosen.concat(files.filter((f) => !have.has(key(f))))
}

// Wires a button to the file picker on this screen.
function wirePicker(buttonId: string, picked: () => void) {
  const button = document.getElementById(buttonId)
  const pick = document.getElementById('pick') as HTMLInputElement | null
  if (!button || !pick) return
  button.addEventListener('click', () => pick.click())
  pick.addEventListener('change', () => {
    addFiles(Array.from(pick.files ?? []))
    pick.value = ''
    if (chosen.length) picked()
  })
}

function replyControls(h: Hello) {
  if (!canSend(h)) return ''
  return `<button class="secondary" id="reply">${esc(t('replyButton', { from: senderName(h) }))}</button>
    <p class="hint">${esc(t('replyHint'))}</p>${picker}`
}

// Call after drawing a screen people come back to.
function enterHome(session: Session, h: Hello, screen: () => void, button = 'reply') {
  homeScreen = screen
  atHome = true
  if (!canSend(h)) return
  wirePicker(button, () => showReview(session, h))
  dropInto = (files) => {
    addFiles(files)
    showReview(session, h)
  }
}

const fileRows = (files: File[]) => files.map((f) => `<li><span class="name">${esc(f.name)}</span><span class="size">${size(f.size)}</span></li>`).join('')

// Lucide's x and plus, for the review list.
const xIcon = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`
const plusIcon = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`

// One look at what is about to be offered, before anyone is bothered.
function showReview(session: Session, h: Hello) {
  const from = senderName(h)
  const total = chosen.reduce((n, f) => n + f.size, 0)
  const fits = offerFits(chosen)
  render(`
    <h1>${esc(t('replyReviewTitle', { from }))}</h1>
    <p class="muted">${esc(t('replyReviewBody'))}</p>
    <ul class="files">${chosen
      .map(
        (f, i) => `<li><span class="name">${esc(f.name)}</span><span class="size">${size(f.size)}</span>
          <button class="remove" data-i="${i}" aria-label="${esc(t('replyRemove', { name: f.name }))}">${xIcon}</button></li>`,
      )
      .join('')}</ul>
    <div class="under-list">
      <button class="quiet" id="add">${plusIcon}<span>${esc(t('replyAddFiles'))}</span></button>
      <span class="muted small">${esc(t('files', { count: chosen.length }))} · ${size(total)}</span>
    </div>
    ${picker}
    <label class="field"><span>${esc(t('replyNoteLabel'))}</span>
      <input id="note" type="text" maxlength="200" autocomplete="name" value="${esc(visitorWords)}"></label>
    ${fits ? '' : `<p class="bad small" role="alert">${esc(t('replyTooMany', { max: maxReplyFiles }))}</p>`}
    <button id="ask"${fits ? '' : ' disabled'}>${esc(t('replyAsk', { from }))}</button>
    <button class="quiet" id="back">${esc(t('back'))}</button>
  `)
  const note = document.getElementById('note') as HTMLInputElement
  const keepWords = () => (visitorWords = note.value)
  view.querySelectorAll<HTMLButtonElement>('.remove').forEach((b) =>
    b.addEventListener('click', () => {
      keepWords()
      chosen.splice(Number(b.dataset.i), 1)
      if (chosen.length) showReview(session, h)
      else homeScreen()
    }),
  )
  wirePicker('add', () => {
    keepWords()
    showReview(session, h)
  })
  dropInto = (files) => {
    keepWords()
    addFiles(files)
    showReview(session, h)
  }
  document.getElementById('back')!.addEventListener('click', () => {
    keepWords()
    homeScreen()
  })
  document.getElementById('ask')!.addEventListener('click', () => {
    keepWords()
    sendBack(session, h)
  })
}

// How a try ended: the first action is the way forward.
function replyEnded(title: string, body: string, actions: Action[], ok = false) {
  render(`<h1${ok ? ' class="ok"' : ''}>${esc(title)}</h1><p>${esc(body)}</p>${actionButtons(actions)}${picker}`)
  wireActions(actions)
}

const clock = (secs: number) => `${Math.floor(secs / 60)}:${String(secs % 60).padStart(2, '0')}`

async function sendBack(session: Session, h: Hello) {
  const from = senderName(h)
  const files = chosen.slice()
  const total = files.reduce((n, f) => n + f.size, 0)
  const cancel = () => session.cancelSend()
  render(`
    <h1>${esc(t('replyWaitingTitle', { from }))}</h1>
    <p class="muted">${esc(t('replyWaitingBody'))}</p>
    <div class="wave-track waiting" aria-hidden="true"><div class="wave-laid-length"><div class="wave-fill"></div></div></div>
    <p class="muted small" id="left" role="timer"></p>
    <ul class="files">${fileRows(files)}</ul>
    <button class="quiet" id="stop">${esc(t('cancel'))}</button>
  `)
  document.getElementById('stop')!.addEventListener('click', cancel)

  let countdown: ReturnType<typeof setInterval> | undefined
  const started = performance.now()
  let current = 0
  let last = 0
  const tick = (sent: number) => {
    const fill = document.getElementById('fill')
    const bar = document.getElementById('bar')
    const stat = document.getElementById('stat')
    if (!fill || !bar || !stat) return
    const p = total ? (sent / total) * 100 : 100
    const secs = (performance.now() - started) / 1000
    fill.style.clipPath = `inset(0 ${100 - p}% 0 0)`
    bar.setAttribute('aria-valuenow', String(Math.round(p)))
    stat.textContent = t('progress', { done: size(sent), total: size(total) }) + (secs > 1 ? ' · ' + t('perSecond', { speed: size(sent / secs) }) : '')
  }
  const showFile = () => {
    const which = files.length > 1 ? t('fileOf', { n: current + 1, count: files.length }) + ' · ' : ''
    const line = document.getElementById('which')
    if (line) line.textContent = which + files[current].name
  }

  sendingBack = true
  downloading = true
  wentAway = false
  keepAwake(true)
  const whenGone = onGone
  onGone = undefined // while sending, a lost connection is the news
  const { code, saved } = await session
    .sendFiles(files, visitorWords, {
      asking(seconds) {
        const line = document.getElementById('left')
        if (!line) return
        if (!seconds) {
          line.textContent = t('replyWaitingNoLimit')
          return
        }
        const until = performance.now() + seconds * 1000
        const show = () => (line.textContent = t('replyWaitingLeft', { time: clock(Math.max(0, Math.ceil((until - performance.now()) / 1000))) }))
        show()
        countdown = setInterval(show, 1000)
      },
      accepted() {
        clearInterval(countdown)
        render(`
          <h1>${esc(t('replySendingTitle'))}</h1>
          <p class="muted small" id="which"></p>
          <div class="wave-track" id="bar" role="progressbar" aria-label="${esc(t('replySendingTitle'))}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0">
            <div class="wave-laid-length" id="fill" style="clip-path: inset(0 100% 0 0)"><div class="wave-fill"></div></div>
          </div>
          <p class="muted small" id="stat"></p>
          <p class="small">${esc(t('replyKeepOpen'))}</p>
          <button class="quiet" id="stop">${esc(t('cancel'))}</button>
        `)
        document.getElementById('stop')!.addEventListener('click', cancel)
        showFile()
      },
      file(i) {
        current = i
        showFile()
      },
      progress(sent) {
        const now = performance.now()
        if (now - last > 150) {
          last = now
          tick(sent)
        }
      },
    })
    .finally(() => {
      clearInterval(countdown)
      sendingBack = false
      downloading = false
      keepAwake(false)
      onGone = whenGone
    })

  // What arrived doesn't need sending again.
  chosen = chosen.filter((f) => !files.slice(0, saved).includes(f))
  showSendResult(session, h, code, saved, files.length)
}

function showSendResult(session: Session, h: Hello, code: string, saved: number, count: number) {
  const from = senderName(h)
  const back: Action = { label: t('back'), run: () => homeScreen() }
  const change: Action = { label: t('replyChangeFiles'), run: () => showReview(session, h) }
  const again: Action = { label: t('replyAskAgain'), run: () => sendBack(session, h) }
  const title = saved ? t('replyPartialTitle', { saved, count }) : t('replyNotSentTitle')
  switch (code) {
    case '': {
      const more: Action = { label: t('replySendMore'), run: () => document.getElementById('pick')?.click() }
      replyEnded(t('replyDoneTitle'), t('replyDoneBody', { count, from }), h.ask ? [more] : [more, back], true)
      const pick = document.getElementById('pick') as HTMLInputElement
      pick.addEventListener('change', () => {
        addFiles(Array.from(pick.files ?? []))
        if (chosen.length) showReview(session, h)
      })
      dropInto = (files) => {
        addFiles(files)
        showReview(session, h)
      }
      return
    }
    case 'cancelled':
      return chosen.length ? showReview(session, h) : homeScreen()
    case 'noanswer':
      return replyEnded(t('replyNoAnswerTitle', { from }), t('replyNoAnswerBody'), [again, back])
    case 'busy':
      return replyEnded(title, t('replyBusy', { from }), [again, back])
    case 'declined':
      return replyEnded(title, t('replyDeclined', { from }), [change, back])
    case 'off':
    case 'limit':
      // Asking again can't work, so the way to it goes too.
      h.reply = false
      chosen = []
      return replyEnded(title, t(code === 'off' ? 'replyOff' : 'replyLimit', { from }), h.ask ? [] : [back])
    case 'lost':
      if (wentAway) fail(t('replyStoppedTitle'), t('replyBackgroundBody'), reopen())
      return // otherwise the page already says the connection was lost
  }
  const bodies: Record<string, string> = {
    space: 'replySpace',
    invalid: 'replyInvalid',
    stopped: 'replyStopped',
    disk: 'replyDisk',
    damaged: 'replyDamaged',
    unreadable: 'replyUnreadable',
  }
  replyEnded(title, t(bodies[code] ?? 'replyDamaged', { from }), [change, back])
}

const youAppear = (h: Hello) => esc(t('youAppear', { name: '\u0000' })).replace('\u0000', `<b>${esc(h.name)}</b>`)

// A link that only asks for files: choosing them is the whole page.
function showAsk(session: Session, h: Hello) {
  const from = senderName(h)
  render(`
    <div class="sender">${bed(h.from || '?', 52)}<h1>${esc(t('askTitle', { from }))}</h1></div>
    ${h.purpose ? `<p class="purpose">${esc(h.purpose)}</p>` : ''}
    <p class="you">${youAppear(h)}</p>
    <button id="choose">${esc(t('askChoose'))}</button>${picker}
    ${isPhone() ? '' : `<p class="hint">${esc(t('askDrop'))}</p>`}
    <p class="direct">${shield}<span>${esc(t('directUp'))}</span></p>
  `)
  enterHome(session, h, () => showAsk(session, h), 'choose')
}

// A long list would push Download off the screen: past a few files, the rest
// show on request.
const firstFiles = 5
const linkRows = (files: Hello['files']) => files.map((f) => `<li><span class="name">${esc(f.name)}</span><span class="size">${size(f.size)}</span></li>`).join('')

function showHello(session: Session, h: Hello) {
  hello = h
  if (h.ask) return showAsk(session, h)
  const files = t('files', { count: h.files.length })
  const title = t('sending', { from: h.from || t('someone'), files })
  const long = h.files.length > firstFiles + 1
  render(`
    <div class="sender">${bed(h.from || '?', 52)}<h1>${esc(title)}</h1></div>
    <p class="you">${youAppear(h)}</p>
    <ul class="files" id="files" tabindex="-1">${linkRows(long ? h.files.slice(0, firstFiles) : h.files)}</ul>
    ${long ? `<div class="under-list"><button class="quiet" id="all">${esc(t('showAll', { count: h.files.length }))}</button></div>` : ''}
    <button id="dl">${esc(t('download', { size: size(h.total) }))}</button>
    ${replyControls(h)}
    <p class="direct">${shield}<span>${esc(t('direct'))}</span></p>
  `)
  document.getElementById('dl')!.addEventListener('click', () => download(session, h))
  document.getElementById('all')?.addEventListener('click', (e) => {
    const list = document.getElementById('files')!
    list.innerHTML = linkRows(h.files)
    ;(e.currentTarget as HTMLElement).parentElement!.remove()
    list.focus({ preventScroll: true }) // the button that had it is gone
  })
  enterHome(session, h, () => showHello(session, h))
}

// Phones pause pages that leave the screen, which stalls the connection
// until it drops: keep the screen on while downloading, and remember if the
// page went to the background so a failure can say why.
let wakeLock: { release(): Promise<void> } | undefined
let wentAway = false
async function keepAwake(on: boolean) {
  try {
    if (on && !wakeLock) wakeLock = await (navigator as Navigator & { wakeLock?: { request(t: 'screen'): Promise<{ release(): Promise<void> }> } }).wakeLock?.request('screen')
    else if (!on && wakeLock) {
      await wakeLock.release()
      wakeLock = undefined
    }
  } catch {
    // not allowed (e.g. low battery): the note on screen still asks
  }
}
document.addEventListener('visibilitychange', () => {
  if (document.hidden) wentAway = true
  else if (wakeLock === undefined && downloading) keepAwake(true) // the lock is dropped while hidden
})
let downloading = false
let fetching = false // downloading the link's files, which can resume

async function download(session: Awaited<ReturnType<typeof connect>>, h: Hello) {
  let done = 0
  const started = performance.now()
  downloading = true
  fetching = true
  wentAway = false
  keepAwake(true)
  try {
    await downloadAll(session, h, started, (n) => (done += n), () => done)
  } finally {
    downloading = false
    fetching = false
    keepAwake(false)
  }
}

const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')

// A browser takes some 15 seconds to call a connection lost; well before
// that, say that nothing is arriving instead of showing the last speed.
const stallAfter = 4000

async function downloadAll(session: Awaited<ReturnType<typeof connect>>, h: Hello, started: number, add: (n: number) => void, doneSoFar: () => number) {
  let away = 0 // time spent without a connection, which isn't download time
  const seconds = () => (performance.now() - started - away) / 1000
  let stalled = false // nothing has arrived for stallAfter
  const pct = () => (h.total ? (doneSoFar() / h.total) * 100 : 100)
  const progress = (i: number) => {
    const name = h.files[i].name
    const which = h.files.length > 1 ? t('fileOf', { n: i + 1, count: h.files.length }) + ' · ' : ''
    const p = pct()
    render(`
      <h1>${esc(t('downloading'))}</h1>
      <p class="muted small">${esc(which + name)}</p>
      <div class="wave-track" id="bar" role="progressbar" aria-label="${esc(t('downloading'))}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${Math.round(p)}">
        <div class="wave-laid-length" id="fill" style="clip-path: inset(0 ${100 - p}% 0 0)"><div class="wave-fill"></div></div>
      </div>
      <p class="muted small" id="stat"></p>
      <p class="small">${esc(t('keepOpen'))}</p>
      <button class="quiet" id="stop">${esc(t('cancel'))}</button>
    `)
    document.getElementById('stop')!.addEventListener('click', () => {
      session.cancel()
      fail(t('cancelledTitle'), t('cancelledBody'), reopen())
    })
  }
  const tick = () => {
    const fill = document.getElementById('fill')
    const bar = document.getElementById('bar')
    const stat = document.getElementById('stat')
    if (!fill || !bar || !stat) return
    const secs = seconds()
    const done = doneSoFar()
    const p = pct()
    fill.style.clipPath = `inset(0 ${100 - p}% 0 0)`
    bar.setAttribute('aria-valuenow', String(Math.round(p)))
    stat.textContent = t('progress', { done: size(done), total: size(h.total) }) + (stalled ? ' · ' + t('stalled') : secs > 1 ? ' · ' + t('perSecond', { speed: size(done / secs) }) : '')
  }

  const damaged = () => {
    session.cancel() // a one-person link stays taken while this is open
    fail(t('damagedTitle'), t('damagedBody'), reopen())
  }

  for (let i = 0; i < h.files.length; i++) {
    const f = h.files[i]
    let sink: Sink
    try {
      sink = await openSink(f.name, f.size, h.files.length === 1 && !isPhone())
    } catch (e) {
      if ((e as DOMException).name === 'AbortError') {
        showHello(session, h) // the person closed the save dialog
        return
      }
      console.error('saving failed:', e)
      fail(t('saveFailedTitle'), t('saveFailedBody'), { label: t('tryAgain'), run: () => download(session, h) })
      return
    }
    progress(i)
    tick()
    const hash = sha256.create()
    let last = 0
    let have = 0
    let heard = 0 // when the last chunk came; 0 before the first
    const onChunk = (chunk: Uint8Array) => {
      hash.update(chunk)
      add(chunk.byteLength)
      have += chunk.byteLength
      const now = performance.now()
      heard = now
      stalled = false
      if (now - last > 150) {
        last = now
        tick()
      }
      return sink.write(chunk)
    }
    const fetchFile = async (from?: { offset: number; prefix: string }) => {
      heard = 0 // the sender may need a moment before the first chunk
      const watch = setInterval(() => {
        if (stalled || !heard || performance.now() - heard < stallAfter) return
        stalled = true
        announce.textContent = t('stalled')
        tick()
      }, 500)
      try {
        return await session.get(i, onChunk, from)
      } finally {
        clearInterval(watch)
        stalled = false
      }
    }
    let result = await fetchFile()
    while (result.error === 'lost' && h.ticket) {
      // The file so far stays open: get the connection back and ask for the rest.
      const lostAt = performance.now()
      const back = await comeBack(h, doneSoFar())
      away += performance.now() - lostAt
      if (!back.session) {
        await sink.abort().catch(() => {})
        if (back.code === 'cancelled') fail(t('cancelledTitle'), t('cancelledBody'), reopen())
        else failWith(back.code!)
        return
      }
      session = back.session
      h.reply = back.h!.reply
      progress(i)
      tick()
      result = await fetchFile(have ? { offset: have, prefix: hex(hash.clone().digest()) } : undefined)
    }
    if (result.savingFailed) {
      await sink.abort().catch(() => {})
      // Into a file the person chose, only the disk can stop it.
      if (sink.toFile) {
        console.error('saving failed:', result.error)
        fail(t('saveFailedTitle'), t('saveFailedBody'), reopen())
      } else fail(t('cancelledTitle'), t('browserCancelledBody'), reopen())
      return
    }
    if (result.error) {
      await sink.abort()
      if (result.error === 'cancel' || result.error === 'unreadable') failWith(result.error)
      else if (result.error === 'changed') damaged()
      else if (result.error !== 'cancelled') fail(t('stoppedTitle'), t(wentAway ? 'backgroundBody' : 'lostBody'), reopen())
      return
    }
    const got = hex(hash.digest())
    if (got !== result.sha256) {
      await sink.abort()
      damaged()
      return
    }
    try {
      await sink.close()
    } catch (e) {
      // A full disk can show only now, when the browser moves the file in place.
      console.error('saving failed:', e)
      session.cancel()
      fail(t('saveFailedTitle'), t('saveFailedBody'), reopen())
      return
    }
  }
  // With replies on the connection stays up, for sending files back.
  if (h.reply) session.downloaded()
  else session.finish()
  const secs = seconds()
  const stats = t('doneStats', { size: size(h.total), secs: secs.toFixed(1), speed: size(h.total / Math.max(secs, 0.001)) })
  const showDone = () => {
    render(`
      <h1 class="ok">${esc(t('doneTitle'))}</h1>
      <p>${esc(t('doneBody', { count: h.files.length }))}</p>
      <p class="muted small">${esc(stats)}</p>
      ${replyControls(h)}
    `)
    enterHome(session, h, showDone)
  }
  onGone = showDone
  showDone()
}
