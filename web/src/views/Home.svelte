<script lang="ts">
  import type { Home } from '../lib/types';
  import ThemeToggle from './ThemeToggle.svelte';

  let { home }: { home: Home } = $props();
</script>

<main>
  {#each home.locations as c (c.slug)}
    <a href={c.url} class="cta-button">
      {#if c.image}<img class="photo" src={c.image.card} alt="" />{/if}
      <span class="label">{c.city}</span>
      {#if c.profile}<img class="profile" src={c.profile.thumb} alt="" />{/if}
    </a>
  {:else}
    <p>No locations yet.</p>
  {/each}
</main>
<footer class="footer"><ThemeToggle /></footer>

<style>
  main {
    display: flex;
    flex-wrap: wrap;
    gap: 60px;
    justify-content: center;
    align-items: center;
    /* As before: the tiles fill the first screen; the theme control's
       footer sits just below it. */
    min-height: 100vh;
    box-sizing: border-box;
    padding: 40px 20px 80px;
  }
  .footer {
    padding: 0 0 20px;
  }
  .cta-button {
    display: inline-block;
    width: 250px;
    height: 250px;
    border-radius: 20px;
    position: relative;
    text-decoration: none;
    /* Fixed in both themes: the city's name sits on the photo (or this dark
       tile while it loads), not on the page. */
    color: white;
    background: #333;
  }
  .cta-button:hover {
    text-decoration: none;
  }
  .photo {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    border-radius: 20px;
  }
  .label {
    position: relative;
    display: block;
    font-size: 36px;
    font-weight: bold;
    line-height: 250px;
    /* Fixed: a scrim for white text over the photo. */
    text-shadow: 3px 3px 6px rgba(0, 0, 0, 0.6);
  }
  .profile {
    width: 100px;
    height: 100px;
    border-radius: 50%;
    border: 4px solid var(--surface);
    position: absolute;
    left: 50%;
    bottom: -40px;
    transform: translateX(-50%);
    object-fit: cover;
    background: var(--surface);
  }
</style>
