<!--
  What just happened ("Published…", "Draft deleted."), from flash() in
  dialog.svelte.ts. The live region stays mounted and only its text changes,
  which is what screen readers announce reliably. It clears itself after a
  while; errors are shown beside the action instead and stay put.
-->
<script lang="ts">
  import { notice } from './dialog.svelte';

  $effect(() => {
    if (notice.id === 0 || notice.text === '') return;
    const timer = setTimeout(() => (notice.text = ''), 9000);
    return () => clearTimeout(timer);
  });
</script>

<div class="notice" class:on={notice.text !== ''}>
  <p role="status">{notice.text}</p>
  {#if notice.text}
    <button type="button" aria-label="Dismiss" onclick={() => (notice.text = '')}>×</button>
  {/if}
</div>

<style>
  .notice {
    position: fixed;
    left: 50%;
    top: 16px;
    z-index: 5;
    display: none;
    align-items: flex-start;
    gap: 10px;
    width: max-content;
    max-width: calc(100% - 32px);
    box-sizing: border-box;
    padding: 10px 12px 10px 16px;
    border: 1px solid var(--success-border);
    border-radius: 8px;
    background: var(--success-bg);
    box-shadow: var(--shadow-popover);
    color: var(--success-strong);
    font-size: 15px;
    text-align: left;
    transform: translateX(-50%);
  }
  .notice.on {
    display: flex;
  }
  p {
    margin: 0;
    line-height: 1.4;
  }
  button {
    flex: none;
    padding: 0 4px;
    border: none;
    border-radius: 4px;
    background: none;
    color: inherit;
    font: inherit;
    font-size: 20px;
    line-height: 1;
    cursor: pointer;
  }
</style>
