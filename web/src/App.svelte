<script lang="ts">
  import { fetchData, inlineData } from './lib/data';
  import type { PageData } from './lib/types';
  import Home from './views/Home.svelte';
  import LocationView from './views/Location.svelte';
  import NotFound from './views/NotFound.svelte';

  const initial = inlineData();
  let data = $state<PageData | null>(initial);
  let failed = $state(false);

  if (!initial) {
    fetchData(location.pathname).then(
      (d) => (data = d),
      () => (failed = true),
    );
  }
</script>

{#if data?.view === 'home'}
  <Home home={data.home} />
{:else if data?.view === 'location'}
  <LocationView page={data.page} />
{:else if data?.view === 'admin'}
  {#await import('./views/Admin.svelte') then Admin}
    <Admin.default me={data.me} />
  {/await}
{:else if data?.view === 'join'}
  {#await import('./views/Join.svelte') then Join}
    <Join.default join={data.join} />
  {/await}
{:else if data?.view === 'notfound'}
  <NotFound />
{:else if failed}
  <p class="status">Couldn't load this page. Try again in a moment.</p>
{/if}
