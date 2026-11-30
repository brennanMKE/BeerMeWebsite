<!-- The front page: one photo tile per city, in the location page's language. -->
<script lang="ts">
  import type { Home } from '../lib/types';
  import ThemeToggle from './ThemeToggle.svelte';

  let { home }: { home: Home } = $props();
</script>

<div class="page">
  <header>
    <h1>Beer Beer Beer</h1>
    <p>Monthly beer socials. Pick a city.</p>
  </header>
  <main>
    {#each home.locations as c (c.slug)}
      <a href={c.url} class="city">
        {#if c.image}<img class="photo" src={c.image.card} alt="" />{/if}
        <span class="scrim"></span>
        <span class="who">
          {#if c.profile}<img src={c.profile.thumb} alt="" />{/if}
          {c.name}
        </span>
        <span class="name">{c.city}</span>
      </a>
    {:else}
      <p>No locations yet.</p>
    {/each}
  </main>
  <footer class="footer"><ThemeToggle /></footer>
</div>

<style>
  .page {
    max-width: 600px;
    margin: 0 auto;
    padding: 28px 16px;
    box-sizing: border-box;
  }
  h1 {
    margin: 0;
    font-size: 30px;
    font-weight: 800;
    letter-spacing: -0.02em;
  }
  header p {
    margin: 4px 0 0;
    color: var(--muted);
  }
  main {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
    gap: 12px;
    margin-top: 20px;
  }
  .city {
    position: relative;
    display: block;
    height: 220px;
    overflow: hidden;
    border-radius: 14px;
    background: var(--photo-bg);
    color: var(--on-photo);
  }
  .city:hover {
    text-decoration: none;
  }
  .photo {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .scrim {
    position: absolute;
    inset: 0;
    background: var(--scrim);
  }
  .who {
    position: absolute;
    left: 14px;
    top: 12px;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
    font-weight: 600;
  }
  .who img {
    width: 28px;
    height: 28px;
    border: 2px solid var(--on-photo);
    border-radius: 50%;
    object-fit: cover;
  }
  .name {
    position: absolute;
    left: 14px;
    right: 14px;
    bottom: 14px;
    font-size: 34px;
    font-weight: 800;
    line-height: 1;
    letter-spacing: -0.02em;
  }
  .footer {
    display: flex;
    justify-content: flex-end;
    margin-top: 24px;
    font-size: 13px;
  }
  @media (prefers-reduced-motion: no-preference) {
    .photo {
      transition: transform 0.25s;
    }
    .city:hover .photo {
      transform: scale(1.03);
    }
  }
</style>
