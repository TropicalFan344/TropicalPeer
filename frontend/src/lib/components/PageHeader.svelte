<script lang="ts">
  // A page's title. On desktop it is the window's unified toolbar: it stays
  // put while the page scrolls, holds the page's main action, and drags the
  // window. On a phone it is a large title that scrolls with the page.
  import type { Snippet } from 'svelte'
  import { zoomFromTitleBar } from '../window'

  let { title, leading, children }: { title: string; leading?: Snippet; children?: Snippet } = $props()
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
  class="toolbar drag sticky top-0 z-30 flex min-h-[52px] items-center gap-2 bg-ground px-5 py-2 shadow-[inset_0_-1px_0_var(--bar-line)]
    max-sm:static max-sm:flex-wrap max-sm:px-4 max-sm:pt-5 max-sm:pb-0 max-sm:shadow-none"
  ondblclick={zoomFromTitleBar}
>
  {@render leading?.()}
  <h1 class="min-w-0 flex-1 truncate text-[15px] font-bold text-title-ink max-sm:text-[22px] max-sm:text-ink">{title}</h1>
  {@render children?.()}
</header>
