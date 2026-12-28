<script lang="ts">
  // The kit's linear progress bar. The filled length is the share of bytes
  // moved. While connecting or waiting a partial bar sweeps along; paused,
  // everything holds still.
  let {
    value = 0,
    waiting = false,
    height = 6,
    label,
  }: { value?: number; waiting?: boolean; height?: number; label: string } = $props()

  const pct = $derived(Math.max(0, Math.min(1, value)) * 100)
</script>

<div
  class="track relative w-full overflow-hidden rounded-full"
  style="height:{height}px"
  role="progressbar"
  aria-label={label}
  aria-valuemin="0"
  aria-valuemax="100"
  aria-valuenow={waiting ? undefined : Math.round(pct)}
>
  {#if waiting}
    <div class="sweep absolute inset-y-0 left-0 w-3/5 rounded-full"></div>
  {:else}
    <!-- Updates come about every 100 ms: a linear glide reads as one motion. -->
    <div class="bar absolute inset-y-0 left-0 rounded-full bg-primary" style="width:{pct}%"></div>
  {/if}
</div>

<style>
  .track {
    background: var(--track);
    box-shadow: inset 0 0 0 0.5px var(--track-ring);
  }
  .bar {
    transition: width 300ms linear;
  }
  .sweep {
    background: linear-gradient(to right, transparent 5%, var(--accent));
    animation: sweep 1.4s cubic-bezier(0.4, 0, 0.6, 1) infinite;
  }
  @keyframes sweep {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(167%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar {
      transition: none;
    }
    .sweep {
      width: 100%;
      animation: none;
      opacity: 0.35;
    }
  }
</style>
