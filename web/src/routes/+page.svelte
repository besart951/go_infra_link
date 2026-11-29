<script lang="ts">
  import { onMount } from "svelte";

  onMount(() => {
    window.location.replace("/workspace" + window.location.search + window.location.hash);
  });
</script>

<svelte:head>
  <title>InfraLink</title>
  <meta name="referrer" content="no-referrer" />
</svelte:head>

<main>
  <a href="/workspace">Zum Arbeitsbereich</a>
</main>
