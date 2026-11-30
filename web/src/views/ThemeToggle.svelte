<script lang="ts">
  // System / Light / Dark, for the public pages' footer. Rendered by the
  // app only, so visitors without JavaScript simply follow the system.
  import { setTheme, storedTheme, THEMES, type Theme } from '../lib/theme';

  const names: Record<Theme, string> = { system: 'System', light: 'Light', dark: 'Dark' };
  let theme = $state<Theme>(storedTheme());
</script>

<label class="theme">
  Theme
  <select bind:value={theme} onchange={() => setTheme(theme)}>
    {#each THEMES as t (t)}
      <option value={t}>{names[t]}</option>
    {/each}
  </select>
</label>

<style>
  .theme {
    color: var(--muted-3);
    font-size: 13px;
  }
  select {
    margin-left: 4px;
    padding: 2px 4px;
    border: 1px solid var(--input-border);
    border-radius: 4px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
  }
</style>
