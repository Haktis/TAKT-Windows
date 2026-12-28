<script lang="ts">
  import { onMount } from 'svelte';
  import { replaceState } from '$app/navigation';
  import projectorCSS from '../../projector/screen.css?url';
  import { get, post } from '../lib/api';
  import type { Prefs } from '../lib/types';
  let advanced = $state(false);
  let classic = $state(false);
  onMount(() => {
    void start();
  });
  async function start() {
    const params = new URLSearchParams(location.search);
    advanced = params.has('advanced');
    if (advanced) return;
    if (params.get('view') !== 'proxy') {
      const prefs = await get<Prefs>('preferences').catch(() => null);
      const design = params.has('classic')
        ? 'classic'
        : params.has('projector')
          ? 'projector'
          : prefs?.design;
      if (prefs && design && design !== prefs.design) {
        await post('preferences', { id: '', prefs: { ...prefs, design } }).catch(() => null);
      }
      if (params.has('projector')) replaceState('/', {});
      classic = design === 'classic';
      if (classic) return;
    }
    void import('../../projector/index.js').catch(() => (advanced = true));
  }
</script>

<svelte:head>
  {#if !classic && !advanced}<link rel="stylesheet" href={projectorCSS} />{/if}
</svelte:head>

{#if classic}
  {#await import('../legacy/Classic.svelte') then app}
    <app.default />
  {/await}
{:else if advanced}
  {#await import('./Advanced.svelte') then app}
    <app.default />
  {/await}
{:else}
  <svg aria-hidden="true" width="0" height="0" style="position:absolute">
    <defs>
      <filter
        id="phosphor"
        x="0%"
        y="0%"
        width="100%"
        height="100%"
        color-interpolation-filters="sRGB"
      >
        <feColorMatrix id="mix" type="matrix" values="1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  0 0 0 1 0" />
      </filter>
    </defs>
  </svg>
  <main id="screen" aria-label="TAKT">
    <canvas id="glass" aria-hidden="true"></canvas>
    <canvas id="ink" aria-hidden="true"></canvas>
    <div id="tube"></div>
    <div id="synopsis"></div>
    <nav aria-label="Position">
      <button aria-label="Home"></button><button aria-label="Popular"></button><button
        aria-label="History"
      ></button>
    </nav>
    <button id="project" aria-label="Inspect selected frame"></button>

    <div id="tools">
      <button id="find" aria-label="Search" aria-keyshortcuts="/">⌕</button>
      <button id="load" aria-label="Open torrent">↥</button>
      <button id="toolsMore" aria-label="Original interface">⋯</button>
    </div>
    <input type="file" id="picker" hidden accept=".torrent" />
    <div id="finder" hidden>
      <div class="search-head">
        <button id="titleMode" class="milled">TITLES</button>
        <button id="releaseMode" class="milled">RELEASES</button>
        <span id="searchReadout">00</span>
        <button id="dismiss" aria-label="Close search">×</button>
      </div>
      <div class="query-track">
        <input
          id="query"
          role="combobox"
          aria-controls="results"
          aria-expanded="true"
          aria-autocomplete="list"
          type="search"
          aria-label="Title or magnet"
          autocomplete="off"
          spellcheck="false"
        />
      </div>
      <div class="search-body">
        <div id="results" role="listbox" aria-label="Results"></div>
        <section id="preview" hidden>
          <div class="print"><img id="searchPoster" alt="" /></div>
          <div id="previewTitle"></div>
          <div id="previewFacts"></div>
          <div id="previewLine"></div>
          <div id="searchActions"></div>
        </section>
      </div>
    </div>
    <div id="message" aria-live="polite" hidden></div>
    <button id="return" aria-label="Return"></button>
    <button id="resume" aria-label="Resume"></button>
  </main>
{/if}
