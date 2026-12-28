<script lang="ts">
  import { onMount } from 'svelte';
  import { get, post } from '../lib/api';
  import type { Title, Item, Open, Detail, Prefs } from '../lib/types';
  import {
    episodic,
    titleMeta,
    trackName,
    stamp,
    pad,
    toError,
    escapeInput,
    nativeButton,
    inForm
  } from '../lib/types';
  import Poster from './Poster.svelte';
  import Label from './Label.svelte';
  type P = {
    title: Title;
    item?: Item;
    active: boolean;
    open: (r: Open) => void;
    sources: (t: Title, auto?: boolean, q?: string) => void;
    view: (t: Title) => void;
    requestLink: (item: Item) => void;
    togglePick?: (t: Title) => void;
    picked?: boolean;
    linking?: Item;
    link?: (t: Title) => void;
    back?: () => void;
    reduced?: boolean;
  };
  let {
    title,
    item,
    active,
    open,
    sources,
    view,
    requestLink,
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
    film.kind === 'series' && !item
      ? { ...film, season, episode: ep, episodeName: episode?.name, count: episodes.length }
      : film
  );
  let progress = $derived(
    item?.duration ? Math.min(100, (item.position / item.duration) * 100) : 0
  );
  let next = $derived(item?.finished && !!item?.files?.length);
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
    if (item && film.kind === 'local' && !auto) {
      sources(film, false, film.name);
      return;
    }
    if (item && auto) open({ history: item.key, next });
    else if (linking) link?.(selection);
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
    if (!item) void load();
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
    if (inForm(e) || nativeButton(e) || item || profile) return;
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
<div class="hero">
  <article>
    {#if back}<button class="back" onclick={back}>[BACK]</button>{/if}
    {#if linking}<p>Link to {linking.file.path}</p>{/if}
    {#if film.kind === 'series' && item}<div class="eyebrow">
        {episodic(film)}{film.episodeName ? '   /   ' + film.episodeName : ''}
      </div>{/if}
    <h1 class={{ long: film.name.length > 28, huge: film.name.length > 55 }}>{film.name}</h1>
    {#if film.original && film.original !== film.name}<div class="original">
        {film.original}
      </div>{/if}
    <p class="meta">{titleMeta(film) || (film.kind === 'local' ? 'Local release' : '')}</p>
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
        <div class="eyebrow">[THIS SERIES]</div>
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
          <button type="submit" class="primary">[SAVE]</button>
          <button type="button" onclick={() => saveProfile(true)}>[USE GLOBAL]</button>
          <button type="button" onclick={() => (profile = undefined)}>[CANCEL]</button>
        </div>
      </form>
    {:else if item}
      <dl>
        <dt>Audio</dt>
        <dd>{trackName(item.audio) || '—'}</dd>
        <dt>Subtitles</dt>
        <dd>{item.subOff ? 'Off' : trackName(item.sub) || '—'}</dd>
      </dl>
      <div class="watch">
        <div>
          <time>{stamp(item.position)}</time><time>
            {item.duration ? stamp(item.duration) : '—'}
          </time>
        </div>
        <div class="progress"><div style:width={progress + '%'}></div></div>
      </div>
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
          <button class="primary" onclick={() => source(true)}>[LINK TITLE]</button>
        {:else}
          <button class="primary" onclick={() => source(true)}>
            {item ? (next ? '[NEXT EPISODE]' : item.finished ? '[REPLAY]' : '[RESUME]') : '[PLAY]'}
          </button>
          {#if item}
            <button onclick={() => open({ history: item.key, inspect: true })}>[TRACKS]</button>
            {#if next}<button onclick={() => open({ history: item.key, restart: true })}>
                [REPLAY]
              </button>{/if}
            {#if film.kind === 'series'}<button onclick={() => view(film)}>[EPISODES]</button>{/if}
          {/if}
          <button onclick={() => source()}>[SOURCES]</button>
          {#if item && film.kind === 'local'}<button onclick={() => requestLink(item)}>
              [LINK TITLE]
            </button>{/if}
          {#if film.kind === 'series'}<button onclick={settings}>[SERIES PREFS]</button>{/if}
          {#if togglePick}<button onclick={() => togglePick?.(film)}>
              {picked ? '[REMOVE PICK]' : '[+ PICK]'}
            </button>{/if}
        {/if}
      </div>{/if}
  </article>
  <div class="hero-poster"><Poster title={film} /></div>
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
    display: grid;
    grid-template-columns: minmax(0, 1.9fr) 1fr;
    align-items: center;
    gap: 6%;
    width: 92%;
    margin: auto;
    height: 100%;
  }
  article {
    max-height: 100%;
    overflow: auto;
    padding: 2rem 0.2rem;
    min-width: 0;
  }
  .hero-poster {
    justify-self: center;
    width: min(100%, 44vh);
    aspect-ratio: 2/3;
  }
  .back {
    margin-bottom: 3.4vh;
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
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.45rem 1.8rem;
    max-width: 52rem;
    margin: 2.4rem 0 2rem;
  }
  dt {
    color: var(--soft);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .watch {
    width: min(100%, 54rem);
    margin-block: 2.3rem;
  }
  .watch > div:first-child {
    display: flex;
    justify-content: space-between;
    font-size: 0.92em;
    color: var(--soft);
  }
  .progress {
    height: 3px;
    background: var(--rail-color);
    margin-top: 0.65rem;
  }
  .progress > div {
    height: 100%;
    background: var(--hot);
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
      width: 100%;
    }
    .hero-poster {
      display: none;
    }
  }
</style>
