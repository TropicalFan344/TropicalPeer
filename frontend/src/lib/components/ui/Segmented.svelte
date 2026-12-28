<script lang="ts" generics="T extends string">
  // The kit's segmented control. The accent fill spans the whole control and
  // is clipped to the chosen segment, so it slides without moving layout and
  // keeps its true corner radius; segments differ in width by language.
  let {
    options,
    value,
    label,
    name,
    onchange,
  }: { options: { value: T; label: string }[]; value: T; label: string; name: string; onchange: (v: T) => void } = $props()

  let group = $state<HTMLElement>()
  const els: HTMLElement[] = $state([])
  let fill = $state({ left: 0, right: 0 })
  let glide = $state(false) // no slide on first paint, only on a change

  function measure() {
    const el = els[options.findIndex((o) => o.value === value)]
    if (el && group) fill = { left: el.offsetLeft, right: group.clientWidth - el.offsetLeft - el.offsetWidth }
  }
  $effect(() => {
    void value
    measure()
  })
  $effect(() => {
    if (!group) return
    const ro = new ResizeObserver(measure) // fonts loading, language changes
    ro.observe(group)
    requestAnimationFrame(() => (glide = true))
    return () => ro.disconnect()
  })
</script>

<div bind:this={group} class="relative inline-flex w-fit max-w-full rounded-(--seg-r) bg-fill-2 [--seg-r:6px] max-sm:[--seg-r:999px]" role="radiogroup" aria-label={label}>
  <span
    class="fill absolute inset-0 bg-accent-fill {glide ? 'glide' : ''}"
    style:clip-path="inset(0 {fill.right}px 0 {fill.left}px round var(--seg-r))"
    aria-hidden="true"
  ></span>
  {#each options as o, i (o.value)}
    <label
      bind:this={els[i]}
      class="relative flex min-h-6 cursor-pointer items-center rounded-(--seg-r) px-2.5 text-sm font-medium transition-colors duration-150 max-sm:px-3.5 pointer-coarse:min-h-11
        has-focus-visible:outline-[3.5px] has-focus-visible:outline-primary/50
        {value === o.value ? 'text-primary-ink' : 'text-ink'}"
    >
      <!-- A divider only between two segments that aren't chosen. -->
      {#if i > 0 && value !== o.value && value !== options[i - 1].value}
        <span class="absolute top-1/2 left-0 h-3.5 w-px -translate-y-1/2 rounded-full bg-fill-off max-sm:hidden" aria-hidden="true"></span>
      {/if}
      <input class="sr-only" type="radio" {name} value={o.value} checked={value === o.value} onchange={() => onchange(o.value)} />
      {o.label}
    </label>
  {/each}
</div>

<style>
  .glide {
    transition: clip-path 250ms var(--ease-spring);
  }
  @media (prefers-reduced-motion: reduce) {
    .glide {
      transition: none;
    }
  }
</style>
