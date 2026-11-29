<script lang="ts">
  import type { Home } from '../lib/types';

  let { home }: { home: Home } = $props();
</script>

<main>
  {#each home.chapters as c (c.slug)}
    <a href={c.url} class="cta-button">
      {#if c.image}<img class="photo" src={c.image.card} alt="" />{/if}
      <span class="label">{c.location}</span>
      {#if c.profile}<img class="profile" src={c.profile.thumb} alt="" />{/if}
    </a>
  {:else}
    <p>No chapters yet.</p>
  {/each}
</main>

<style>
  main {
    display: flex;
    flex-wrap: wrap;
    gap: 60px;
    justify-content: center;
    align-items: center;
    min-height: 100vh;
    box-sizing: border-box;
    padding: 40px 20px 80px;
  }
  .cta-button {
    display: inline-block;
    width: 250px;
    height: 250px;
    border-radius: 20px;
    position: relative;
    text-decoration: none;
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
    text-shadow: 3px 3px 6px rgba(0, 0, 0, 0.6);
  }
  .profile {
    width: 100px;
    height: 100px;
    border-radius: 50%;
    border: 4px solid white;
    position: absolute;
    left: 50%;
    bottom: -40px;
    transform: translateX(-50%);
    object-fit: cover;
    background: white;
  }
</style>
