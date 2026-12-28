<script lang="ts">
  // The kit's spinner: eight spokes, the brightest one walking round.
  let { size = 16 }: { size?: number } = $props()
  const alphas = [0.55, 0.48, 0.41, 0.34, 0.27, 0.2, 0.13, 0.06]
</script>

<svg class="spinner shrink-0" width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
  {#each alphas as a, i (i)}
    <rect x="14" y="1" width="4" height="10" rx="2" fill="currentColor" opacity={a} transform="rotate({-i * 45} 16 16)" />
  {/each}
</svg>

<style>
  .spinner {
    animation: turn 0.8s steps(8) infinite;
  }
  @keyframes turn {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: breathe 2s ease-in-out infinite;
    }
  }
</style>
