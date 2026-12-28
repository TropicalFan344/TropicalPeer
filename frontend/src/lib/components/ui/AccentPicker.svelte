<script lang="ts">
  // One round well per accent; the chosen one wears a ring of its own colour.
  import { accent, accents, setAccent, type Accent } from '../../theme.svelte'
  import { t } from '../../i18n.svelte'

  const names: Record<Accent, string> = {
    blue: 'settings.accentBlue',
    purple: 'settings.accentPurple',
    pink: 'settings.accentPink',
    red: 'settings.accentRed',
    orange: 'settings.accentOrange',
    yellow: 'settings.accentYellow',
    green: 'settings.accentGreen',
    graphite: 'settings.accentGraphite',
  }
  // The swatches show their own colour whatever the chosen accent is.
  const colours: Record<Accent, string> = {
    blue: '#0088ff',
    purple: '#cb30e0',
    pink: '#ff2d55',
    red: '#ff383c',
    orange: '#ff8d28',
    yellow: '#ffcc00',
    green: '#34c759',
    graphite: '#8e8e93',
  }
</script>

<div class="flex flex-wrap items-center gap-2 pointer-coarse:gap-3" role="radiogroup" aria-label={t('settings.accent')}>
  {#each accents as a (a)}
    <label class="relative flex cursor-pointer" title={t(names[a])}>
      <input class="peer sr-only" type="radio" name="accent" value={a} checked={accent.value === a} onchange={() => setAccent(a)} />
      <span
        class="size-5 rounded-full shadow-[inset_0_0_0_1px_rgb(0_0_0/0.15)] transition-transform duration-150 peer-focus-visible:outline-[3.5px]
          peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary/50 pointer-coarse:size-8"
        style:background={colours[a]}
        style:box-shadow={accent.value === a ? `0 0 0 2px var(--ground), 0 0 0 4px ${colours[a]}` : null}
      ></span>
      <span class="sr-only">{t(names[a])}</span>
    </label>
  {/each}
</div>
