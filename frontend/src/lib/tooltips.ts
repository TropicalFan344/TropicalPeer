// The kit's tooltip in place of the system's, for anything with a title. A
// mouse only: the attribute is set aside while the pointer is over the element,
// so the two never show together, and put back when it leaves.
let tip: HTMLElement | undefined
let owner: HTMLElement | undefined
let text = ''
let timer: ReturnType<typeof setTimeout>

function hide() {
  clearTimeout(timer)
  tip?.remove()
  tip = undefined
  // A title set again meanwhile is newer than the one set aside.
  if (owner && !owner.title) owner.title = text
  owner = undefined
}

function show(el: HTMLElement) {
  if (!el.isConnected) return
  tip = document.createElement('div')
  tip.className = 'tooltip material'
  tip.setAttribute('aria-hidden', 'true')
  tip.textContent = text
  ;(document.getElementById('app') ?? document.body).append(tip)
  const at = el.getBoundingClientRect()
  const { offsetWidth: w, offsetHeight: h } = tip
  tip.style.left = `${Math.max(8, Math.min(innerWidth - w - 8, at.left + at.width / 2 - w / 2))}px`
  tip.style.top = `${at.bottom + h + 14 > innerHeight ? at.top - h - 6 : at.bottom + 6}px`
}

export function initTooltips() {
  document.addEventListener('pointerover', (e) => {
    if (e.pointerType !== 'mouse') return
    const target = e.target as Element
    if (owner?.contains(target)) return
    hide()
    const el = target.closest<HTMLElement>('[title]')
    if (!el?.title) return
    owner = el
    text = el.title
    el.title = ''
    timer = setTimeout(() => show(el), 600)
  })
  document.addEventListener('pointerdown', hide, true)
  document.addEventListener('keydown', hide, true)
  document.addEventListener('scroll', hide, true)
  document.documentElement.addEventListener('pointerleave', hide)
}
