<script lang="ts">
  import type { ImageInfo } from '../../lib/adminApi';

  let {
    label,
    images,
    value = $bindable(),
    fallback = '',
  }: { label: string; images: ImageInfo[]; value: string | null; fallback?: string } = $props();
  let open = $state(false);
  const current = $derived(images.find((i) => i.id === value) ?? null);
</script>

<div class="picker">
  <span class="label">{label}</span>
  <button type="button" class="current" onclick={() => (open = !open)} aria-expanded={open}>
    {#if current}
      <img src={current.thumb} alt={current.alt} />
      <span>{current.filename || current.alt}</span>
    {:else}
      <span class="none">None{fallback ? ` (${fallback})` : ''}</span>
    {/if}
    <span class="change">{open ? 'Close' : 'Change'}</span>
  </button>
  {#if open}
    <div class="grid">
      <button type="button" class="tile none-tile" class:on={!value} onclick={() => { value = null; open = false; }}>None</button>
      {#each images as img (img.id)}
        <button type="button" class="tile" class:on={img.id === value} title={img.alt}
          onclick={() => { value = img.id; open = false; }}>
          <img src={img.thumb} alt={img.alt} loading="lazy" />
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .picker {
    margin: 12px 0;
  }
  .label {
    display: block;
    font-weight: bold;
    font-size: 14px;
    margin-bottom: 4px;
  }
  .current {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 6px;
    border: 1px solid #ccc;
    border-radius: 6px;
    background: white;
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
  .current span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .current .change {
    flex: none;
    color: #007bff;
    font-size: 14px;
  }
  .none {
    color: #777;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
    gap: 6px;
    margin-top: 6px;
    max-height: 260px;
    overflow-y: auto;
    padding: 2px;
  }
  .tile {
    padding: 0;
    border: 2px solid transparent;
    border-radius: 6px;
    background: #f2f2f2;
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
  .tile.on {
    border-color: #007bff;
  }
  .none-tile {
    color: #555;
  }
</style>
