<script lang="ts">
  // A peer's avatar: a circle in one flat colour picked from the device ID,
  // so a device looks the same on every screen.
  // edge: an outline colour, for avatars laid on a coloured field (the offer
  // strip), where one of the same colour would otherwise vanish.
  // ghost: only a dashed outline: a device not paired yet.
  let {
    name,
    id,
    size = 48,
    edge = '',
    ghost = false,
  }: { name: string; id: string; size?: number; edge?: string; ghost?: boolean } = $props()

  // System colours, dark enough
  // for white initials (large text, 3:1+) in both themes.
  const colours = [1, 2, 3, 4, 5, 6, 7].map((i) => `var(--bed-${i})`)

  const hash = $derived.by(() => {
    let h = 0
    for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0
    return h
  })
  const initials = $derived(
    name
      .split(/[\s\-_]+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]!.toUpperCase())
      .join('') || '?',
  )
</script>

<svg width={size} height={size} viewBox="0 0 56 56" class="shrink-0 overflow-visible" aria-hidden="true">
  {#if ghost}
    <circle cx="28" cy="28" r="27" fill="none" stroke="var(--muted)" stroke-width="1.5" stroke-dasharray="4 4" stroke-linecap="round" />
  {:else}
  <circle
    cx="28"
    cy="28"
    r="28"
    style="fill:{colours[(hash >>> 3) % colours.length]}{edge ? `;stroke:${edge};stroke-width:2.5;paint-order:stroke` : ''}"
  />
  <text
    x="28"
    y="29"
    text-anchor="middle"
    dominant-baseline="central"
    fill="#fff"
    style:font-family="var(--font-display)"
    font-weight="600"
    font-size={initials.length > 1 ? 19 : 22}
  >
    {initials}
  </text>
  {/if}
</svg>
