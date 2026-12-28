<script lang="ts">
  // Window buttons for the frameless window on Windows and Linux (a Mac keeps
  // its own). Grey while the window is in the background, coloured with their
  // glyphs under the pointer.
  import { WindowHide, WindowMinimise, WindowToggleMaximise } from '../../../wailsjs/runtime/runtime'
  import { t } from '../i18n.svelte'

  let focused = $state(document.hasFocus())
</script>

<svelte:window onfocus={() => (focused = true)} onblur={() => (focused = false)} />

<div class="lights fixed top-[19px] left-[18px] z-[60] flex gap-[9px]" class:inactive={!focused}>
  <!-- Closing hides the window: TropicalPeer stays ready to receive. -->
  <button class="close" aria-label={t('window.close')} title={t('window.close')} onclick={WindowHide}>
    <svg viewBox="0 0 14 14" aria-hidden="true"><path d="M4.3 4.3l5.4 5.4M9.7 4.3L4.3 9.7" /></svg>
  </button>
  <button class="min" aria-label={t('window.minimise')} title={t('window.minimise')} onclick={WindowMinimise}>
    <svg viewBox="0 0 14 14" aria-hidden="true"><path d="M3.2 7h7.6" /></svg>
  </button>
  <button class="zoom" aria-label={t('window.zoom')} title={t('window.zoom')} onclick={WindowToggleMaximise}>
    <svg viewBox="0 0 14 14" aria-hidden="true"><path class="solid" d="M3.8 3.8h4.6L3.8 8.4zM10.2 10.2H5.6l4.6-4.6z" /></svg>
  </button>
</div>

<style>
  button {
    width: 14px;
    height: 14px;
    padding: 0;
    border-radius: 50%;
    --wails-draggable: no-drag;
  }
  .close {
    background: linear-gradient(#f46259, #f9918a);
    box-shadow: inset 0 0 0 0.5px rgb(196 0 0 / 0.4);
  }
  .min {
    background: linear-gradient(#f9ac07, #fdd45c);
    box-shadow: inset 0 0 0 0.5px rgb(158 10 0 / 0.4);
  }
  .zoom {
    background: linear-gradient(#60c231, #a4dd87);
    box-shadow: inset 0 0 0 0.5px rgb(0 86 0 / 0.4);
  }
  :global([data-theme='dark']) .close {
    background: #f15e54;
  }
  :global([data-theme='dark']) .min {
    background: #ffbd1c;
  }
  :global([data-theme='dark']) .zoom {
    background: #43bd29;
  }
  .inactive:not(:hover) button {
    background: #e8e8e8;
    box-shadow: inset 0 0 0 0.5px rgb(0 0 0 / 0.2);
  }
  :global([data-theme='dark']) .inactive:not(:hover) button {
    background: #3a3a3a;
    box-shadow: inset 0 0.5px 0 rgb(255 255 255 / 0.25);
  }
  button:active {
    filter: brightness(0.8);
  }
  svg {
    display: block;
    fill: none;
    stroke: rgb(0 0 0 / 0.55);
    stroke-width: 1.3;
    stroke-linecap: round;
    opacity: 0;
  }
  .solid {
    fill: rgb(0 0 0 / 0.55);
    stroke: none;
  }
  .lights:hover svg,
  button:focus-visible svg {
    opacity: 1;
  }
</style>
