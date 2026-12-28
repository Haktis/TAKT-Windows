<script lang="ts">
  import { onMount } from 'svelte';
  import { get, post } from './api';
  import type { Title, Item, Detail, Prefs } from './types';
  import { titleMeta, pad, toError, escapeInput, nativeButton, inForm } from './types';
  import Icon from './Icon.svelte';
  import Poster from './Poster.svelte';
  import Label from './Label.svelte';
  type P = {
    title: Title;
    active: boolean;
    sources: (t: Title, auto?: boolean, q?: string) => void;
    togglePick?: (t: Title) => void;
    picked?: boolean;
    linking?: Item;
    link?: (t: Title) => void;
    back?: () => void;
    reduced?: boolean;
  };
  let {
    title,
    active,
    sources,
    togglePick,
    picked = false,
    linking,
    link,
    back,
    reduced = false
  }: P = $props();
  let profile = $state<Prefs>();
  let detail = $state<Detail>(),
    loading = $state(false),
    error = $state(''),
    season = $state(1),
    ep = $state(1),
    request = 0;
  let film = $derived(
    detail?.title?.name ? { ...detail.title, searchName: title.searchName } : title
  );
  let seasons = $derived(detail?.seasons?.slice().sort((a, b) => (a || 999) - (b || 999)) || []);
  let episodes = $derived(
    detail?.episodes?.filter((v) => v.season === season).sort((a, b) => a.number - b.number) || []
  );
  let episode = $derived(episodes.find((v) => v.number === ep));
  let selection = $derived<Title>(
    film.kind === 'series'
      ? { ...film, season, episode: ep, episodeName: episode?.name, count: episodes.length }
      : film
  );
  async function settings() {
    error = '';
    try {
      profile = await get<Prefs>('preferences', { id: film.id });
    } catch (e) {
      error = toError(e);
    }
  }
  async function saveProfile(reset = false) {
    try {
      await post<Prefs>('preferences', { id: film.id, prefs: profile, reset });
      profile = undefined;
    } catch (e) {
      error = toError(e);
    }
  }
  function source(auto = false) {
    if (linking) link?.(selection);
    else sources(selection, auto);
  }
  async function load() {
    const n = ++request;
    error = '';
    loading = true;
    try {
      const data = await get<Detail>('detail', {
        id: title.id,
        kind: title.kind,
        season: String(season)
      });
      if (n !== request) return;
      detail = data;
      if (film.kind === 'series' && seasons.length && !seasons.includes(season)) {
        season = seasons[0];
        ep = 1;
        if (!episodes.length) {
          await load();
          return;
        }
      }
      if (episodes.length && !episode) ep = episodes[0].number;
    } catch (e) {
      if (n === request) error = toError(e);
    } finally {
      if (n === request) loading = false;
    }
  }
  function changeSeason(n: number) {
    season = n;
    ep = 1;
    if (title.id.startsWith('tmdb-')) void load();
    else if (!episode) ep = episodes[0]?.number || 1;
  }
  onMount(() => {
    season = title.season ?? 1;
    ep = title.episode || 1;
    void load();
    return () => {
      request++;
    };
  });
  function key(e: KeyboardEvent) {
    if (!active || escapeInput(e)) return;
    if (profile && e.key === 'Escape') {
      e.preventDefault();
      profile = undefined;
      return;
    }
    if (inForm(e) || nativeButton(e) || profile) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      source(true);
    }
    if (e.key === ' ' && togglePick && !linking) {
      e.preventDefault();
      togglePick(film);
    }
  }
</script>

<svelte:window onkeydowncapture={key} />
<div class="hero picker">
  <button class="back" onclick={back}><Icon name="back" />Back</button>
  <div class="hero-poster"><Poster title={film} /></div>
  <article>
    {#if linking}<p>Link to {linking.file.path}</p>{/if}
    <div class="eyebrow">
      <Icon name={film.kind === 'series' ? 'series' : 'film'} />{film.kind === 'series'
        ? 'Series'
        : 'Film'}
    </div>
    <h1 class={{ long: film.name.length > 28, huge: film.name.length > 55 }}>{film.name}</h1>
    {#if film.original && film.original !== film.name}<div class="original">
        {film.original}
      </div>{/if}
    <p class="meta">
      {titleMeta({ ...film, kind: '' }) || (film.kind === 'local' ? 'Local release' : '')}
    </p>
    {#if loading}<p class="meta"><Label name="METADATA" {reduced} /></p>{/if}
    {#if error}<p class="problem">[!] {error}</p>{/if}
    {#if profile}
      <form
        class="series-prefs"
        onsubmit={(e) => {
          e.preventDefault();
          void saveProfile();
        }}
      >
        <div class="eyebrow">This series</div>
        <label>
          Audio language <input
            bind:value={profile.audio}
            placeholder="Auto · jpn, rus, eng"
            maxlength="64"
          />
        </label>
        <label>
          Dub / studio <input bind:value={profile.dub} placeholder="Any studio" maxlength="128" />
        </label>
        <label>
          Subtitle language <input
            bind:value={profile.sub}
            placeholder="Auto · rus, eng, off"
            maxlength="64"
          />
        </label>
        <label>
          Release group <input bind:value={profile.group} placeholder="Any group" maxlength="128" />
        </label>
        <div class="actions">
          <button type="submit" class="primary">Save</button>
          <button type="button" onclick={() => saveProfile(true)}>Use global</button>
          <button type="button" onclick={() => (profile = undefined)}>Cancel</button>
        </div>
      </form>
    {:else}
      {#if film.overview}<p class="synopsis">{film.overview}</p>{/if}
      {#if film.kind === 'series'}
        <div class="row chooser">
          <label>
            Season
            {#if seasons.length}
              <select value={season} onchange={(e) => changeSeason(+e.currentTarget.value)}>
                {#each seasons as n}<option value={n}>
                    {n === 0 ? 'Specials' : pad(n)}
                  </option>{/each}
              </select>
            {:else}<input type="number" min="0" max="999" bind:value={season} />{/if}
          </label>
          <label>
            Episode
            {#if episodes.length}
              <select bind:value={ep}>
                {#each episodes as v}<option value={v.number}>
                    {pad(v.number)}
                    {v.name}
                  </option>{/each}
              </select>
            {:else}<input type="number" min="1" max="9999" bind:value={ep} />{/if}
          </label>
        </div>
      {/if}
    {/if}
    {#if !profile}<div class="actions">
        {#if linking}
          <button class="primary" onclick={() => source(true)}>Link title</button>
        {:else}
          <button class="primary" onclick={() => source(true)}><Icon name="play" />Play</button>
          <button onclick={() => source()}><Icon name="layers" />Sources</button>
          {#if togglePick}<button aria-pressed={picked} onclick={() => togglePick?.(film)}>
              <Icon name="bookmark" solid={picked} />{picked ? 'Remove pick' : 'Add pick'}
            </button>{/if}
          {#if film.kind === 'series'}<button onclick={settings}>
              <Icon name="tracks" />Series preferences
            </button>{/if}
        {/if}
      </div>{/if}
  </article>
</div>

<style>
  .series-prefs {
    max-width: 37rem;
    margin-top: 1.75rem;
  }
  .series-prefs label {
    grid-template-columns: 18ch 1fr;
    align-items: center;
    margin-top: 0.7rem;
    max-width: 100%;
  }
  @media (max-width: 520px) {
    .series-prefs label {
      grid-template-columns: 1fr;
    }
  }
  .hero {
    height: 100%;
    overflow: auto;
    display: grid;
    grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.35fr);
    grid-template-rows: auto minmax(min-content, 1fr);
    column-gap: 6%;
    row-gap: 1rem;
    align-items: center;
  }
  article {
    max-width: 56rem;
    padding: 1rem 0 2.5rem;
    overflow-wrap: anywhere;
  }
  .hero-poster {
    justify-self: end;
    width: min(100%, 43vh);
    aspect-ratio: 2/3;
    box-shadow: 0 12px 55px var(--tint);
  }
  .back {
    grid-column: 1/-1;
    justify-self: start;
    color: var(--muted);
  }
  .synopsis {
    display: block;
    max-width: 60ch;
    font-size: 1.1rem;
  }
  .actions button[aria-pressed='true'] {
    color: var(--hot);
  }
  h1.long {
    font-size: clamp(2rem, 3.8vw, 4.6rem);
  }
  h1.huge {
    font-size: clamp(1.7rem, 2.4vw, 3rem);
  }
  .original {
    color: var(--soft);
    font-size: 1.2rem;
    margin-top: 0.7rem;
    overflow-wrap: anywhere;
  }
  .chooser {
    margin: 2rem 0;
    align-items: end;
    gap: 1rem;
  }
  label {
    display: grid;
    gap: 0.6rem;
    min-width: 0;
    color: var(--soft);
  }
  select {
    max-width: 100%;
    min-width: 0;
  }
  input {
    width: 7rem;
  }
  .series-prefs input {
    width: 100%;
  }
  @media (max-width: 850px) {
    .hero {
      grid-template-columns: 1fr;
      grid-template-rows: auto auto 1fr;
    }
    .hero-poster {
      width: min(38vw, 26vh);
      justify-self: center;
    }
    .chooser {
      flex-wrap: nowrap;
    }
  }
</style>
