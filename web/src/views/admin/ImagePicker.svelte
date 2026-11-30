<script lang="ts">
  import { tick } from 'svelte';
  import type { ImageInfo } from '../../lib/adminApi';

  let {
    label,
    images,
    value = $bindable(),
    fallback = '',
    hint = '',
  }: { label: string; images: ImageInfo[]; value: string | null; fallback?: string; hint?: string } = $props();
  let open = $state(false);
  let toggle = $state<HTMLButtonElement | null>(null);
  const current = $derived(images.find((i) => i.id === value) ?? null);
  const id = $derived('pick-' + label.toLowerCase().replace(/\W+/g, '-'));
  const name = (i: ImageInfo) => i.alt || i.filename || 'Untitled image';

  // Choosing or pressing Escape closes the grid and puts focus back on the button.
  function close() {
    open = false;
    tick().then(() => toggle?.focus());
  }
  function choose(next: string | null) {
    value = next;
    close();
  }
</script>

<div class="field picker">
  <span class="label" id="{id}-label">{label}</span>
  <button
    type="button"
    class="current"
    bind:this={toggle}
    onclick={() => (open = !open)}
    aria-expanded={open}
    aria-controls="{id}-grid"
    aria-describedby="{id}-label {id}-msg"
  >
    {#if current}
      <img src={current.thumb} alt="" />
      <span class="name">{name(current)}</span>
    {:else}
      <span class="name none">None{fallback ? ` (${fallback})` : ''}</span>
    {/if}
    <span class="change">{open ? 'Close' : 'Change'}</span>
  </button>
  <p class="msg" id="{id}-msg">{hint}</p>
  {#if open}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div
      class="grid"
      id="{id}-grid"
      role="group"
      aria-labelledby="{id}-label"
      onkeydown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation();
          close();
        }
      }}
    >
      <button type="button" class="tile none-tile" aria-pressed={!value} onclick={() => choose(null)}>None</button>
      {#each images as img (img.id)}
        <button type="button" class="tile" aria-pressed={img.id === value} title={name(img)} onclick={() => choose(img.id)}>
          <img src={img.thumb} alt={name(img)} loading="lazy" />
        </button>
      {/each}
      {#if images.length === 0}
        <p class="muted empty">No images have been added for this location yet.</p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .current {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    margin-top: 4px;
    padding: 6px;
    border: 1px solid var(--input-border);
    border-radius: 8px;
    background: var(--surface);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .current img {
    width: 72px;
    height: 44px;
    object-fit: cover;
    border-radius: 4px;
  }
  .name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .change {
    flex: none;
    color: var(--link);
    font-size: 14px;
  }
  .none {
    color: var(--muted);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
    gap: 6px;
    margin-top: 6px;
    max-height: 260px;
    overflow-y: auto;
    padding: 4px;
  }
  .tile {
    padding: 0;
    border: 3px solid transparent;
    border-radius: 8px;
    background: var(--sunken);
    cursor: pointer;
    aspect-ratio: 16 / 10;
    overflow: hidden;
    font: inherit;
  }
  .tile img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  /* The chosen picture: the focus blue, which shows on any photo and on
     both grounds (amber would not, on white). */
  .tile[aria-pressed='true'] {
    border-color: var(--focus);
  }
  .none-tile {
    color: var(--muted);
  }
  .empty {
    grid-column: 1 / -1;
    margin: 6px 0;
  }
</style>
