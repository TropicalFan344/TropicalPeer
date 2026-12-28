<script lang="ts">
  import { dur, easeSpring } from '../motion'
  import { fly } from 'svelte/transition'
  import { CircleCheck, CircleAlert, Info, X } from '@lucide/svelte'
  import { toasts, dismissToast } from '../state.svelte'
  import { t as tr } from '../i18n.svelte'

  const icons = { success: CircleCheck, error: CircleAlert, info: Info }
  const tones = { success: 'text-ok', error: 'text-bad', info: 'text-sea' }

  // Phone: notifications drop in from the top, where Android puts its own.
  const phone = typeof matchMedia !== 'undefined' && matchMedia('(max-width: 639.98px)').matches
</script>

<!-- Desktop: top-right under the toolbar, below any offers. Phone: full width at the top, under the status bar
     and below any offer strip (--offer-h), newest first. -->
<div
  class="pointer-events-none fixed top-[calc(60px+var(--offer-h,0px))] right-4 z-50 flex w-[344px] flex-col-reverse gap-4 max-sm:gap-2
    max-sm:inset-x-3 max-sm:top-[calc(var(--sat)+var(--offer-h,0px)+12px)] max-sm:right-3 max-sm:w-auto"
  aria-live="polite"
>
  {#each toasts as t (t.id)}
    {@const Icon = icons[t.kind]}
    <!-- Errors interrupt a screen reader; the rest wait their turn. -->
    <div
      role={t.kind === 'error' ? 'alert' : undefined}
      class="banner pointer-events-auto flex items-start gap-3 p-3.5 sm:py-3 sm:pr-3.5 sm:pl-2.5"
      transition:fly={{ x: phone ? 0 : 40, y: phone ? -12 : 0, duration: dur(300), easing: easeSpring }}
    >
      <Icon size={18} class="mt-px shrink-0 {tones[t.kind]}" />
      <div class="min-w-0 flex-1 text-sm">
        {t.text}
        {#if t.action}
          <button
            class="mt-1.5 block font-medium text-primary hover:underline max-sm:-my-1.5 max-sm:py-1.5"
            onclick={() => {
              t.action?.run()
              dismissToast(t.id)
            }}
          >
            {t.action.label}
          </button>
        {/if}
      </div>
      <button class="rounded p-0.5 text-muted hover:text-ink max-sm:-m-2 max-sm:p-2" aria-label={tr('common.dismiss')} onclick={() => {
          t.action?.dismissed?.()
          dismissToast(t.id)
        }}>
        <X size={16} />
      </button>
    </div>
  {/each}
</div>
