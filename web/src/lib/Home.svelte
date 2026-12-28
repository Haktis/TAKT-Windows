<script lang="ts">
  import { tick } from 'svelte';
  import {
    stamp,
    episodic,
    escapeInput,
    inForm,
    trackName,
    titleMeta,
    type Item,
    type Title,
    type Open
  } from './types';
  import Cinema from './Cinema.svelte';
  import Icon from './Icon.svelte';
  import Poster from './Poster.svelte';
  import type { DesktopTheme } from './theme';

  let {
    history,
    active,
    theme,
    reduced,
    open,
    view,
    sources,
    requestLink,
    search,
    discover,
    all
  }: {
    history: Item[];
    active: boolean;
    theme?: DesktopTheme;
    reduced: boolean;
    open: (r: Open) => void;
    view: (t: Title) => void;
    sources: (t: Title, auto?: boolean, q?: string) => void;
    requestLink: (r: Item) => void;
    search: () => void;
    discover: () => void;
    all: () => void;
  } = $props();

  // Keep the latest file for each title here. History still lists every cut and episode.
  let recent = $derived.by(() => {
    const seen = new Set<string>();
    return history.filter(({ title, key }) => {
      const id = title.kind === 'local' || !title.id ? key : title.id;
      if (seen.has(id)) return false;
      seen.add(id);
      return true;
    });
  });
  let selected = $state('');
  let index = $derived(
    Math.max(
      0,
      recent.findIndex((i) => i.key === selected)
    )
  );
  let current = $derived(recent[index]);
  let title = $derived(current?.title);
  let next = $derived(current?.finished && current.files?.length);
  let strip = $state<HTMLDivElement>();
  let start = $state(true),
    end = $state(false);
  let width = $state(0);
  const progress = (item: Item) =>
    item.duration ? Math.min(100, (100 * item.position) / item.duration) : 0;
  let tracks = $derived(
    current
      ? [trackName(current.audio), current.subOff ? 'Subtitles off' : trackName(current.sub)]
          .filter(Boolean)
          .join(' / ')
      : ''
  );
  function update() {
    if (!strip) return;
    start = strip.scrollLeft < 2;
    end = strip.scrollLeft + strip.clientWidth >= strip.scrollWidth - 2;
  }
  $effect(() => {
    width;
    recent;
    active;
    strip;
    void tick().then(update);
  });
  function scroll(direction: number) {
    strip?.scrollBy({
      left: direction * strip.clientWidth * 0.91,
      behavior: reduced ? 'instant' : 'smooth'
    });
  }
  function wheel(e: WheelEvent) {
    if (!strip || e.deltaX || e.ctrlKey || e.shiftKey || !e.deltaY) return;
    const home = strip.closest('.home')!;
    if (home.scrollHeight > home.clientHeight || (e.deltaY > 0 ? end : start)) return;
    e.preventDefault();
    strip.scrollLeft += e.deltaY * (e.deltaMode === 1 ? 30 : 1);
  }
  export function resume() {
    if (current) open({ history: current.key, next: !!next });
  }
  function select(i: number) {
    selected = recent[i].key;
    strip?.children[i]?.scrollIntoView({
      block: 'nearest',
      inline: 'nearest',
      behavior: reduced ? 'instant' : 'smooth'
    });
  }
  function key(e: KeyboardEvent) {
    if (!active || escapeInput(e) || inForm(e) || !current) return;
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      e.preventDefault();
      (document.activeElement as HTMLElement)?.blur();
      select(Math.max(0, Math.min(index + (e.key === 'ArrowRight' ? 1 : -1), recent.length - 1)));
    }
  }
  export function reset() {
    selected = '';
    if (strip) strip.scrollLeft = 0;
  }
</script>

<svelte:window onkeydown={key} />
<div class={['home', { single: recent.length < 2 }]}>
  <div class="hero">
    <Cinema {theme} {active} {reduced} />
    {#if title}
      {#key current.key}
        <article class="feature">
          <div class="eyebrow">
            <Icon name="sound" />{current.finished ? 'Last watched' : 'Continue watching'}
          </div>
          <h1
            class={{ long: title.name.length > 18, huge: title.name.length > 36 }}
            title={title.name}
          >
            {title.name}
          </h1>
          {#if title.episode}
            <p class="episode" title={title.episodeName}>
              <strong>{episodic(title)}</strong>{#if title.episodeName}<span>
                  {title.episodeName}
                </span>{/if}
            </p>
          {:else}
            <p class="meta">{titleMeta(title) || 'Local release'}</p>
          {/if}
          <div class="watch">
            <div class="progress"><div style:width={progress(current) + '%'}></div></div>
            <div class="times">
              <time>
                {stamp(current.position)}
                <span>/ {current.duration ? stamp(current.duration) : '—'}</span>
              </time>
              {#if current.finished}Finished{:else if current.duration > current.position}{Math.ceil(
                  (current.duration - current.position) / 60
                )} min left{/if}
            </div>
          </div>
          <div class="actions">
            <button class="primary" onclick={resume}>
              <Icon name={next ? 'next' : 'play'} />{next
                ? 'Next episode'
                : current.finished
                  ? 'Replay'
                  : 'Resume'}
            </button>
            {#if title.kind === 'series'}<button onclick={() => view(title)}>
                <Icon name="series" />Episodes
              </button>{/if}
            <button onclick={() => sources(title, false, title.kind === 'local' ? title.name : '')}>
              <Icon name="layers" />Sources
            </button>
            <button
              aria-label="Tracks"
              title={tracks || 'Audio & subtitles'}
              onclick={() => open({ history: current.key, inspect: true })}
            >
              <Icon name="tracks" />
            </button>
            {#if next}<button onclick={() => open({ history: current.key, restart: true })}>
                Replay
              </button>{/if}
            {#if title.kind === 'local'}<button onclick={() => requestLink(current)}>
                Link title
              </button>{/if}
          </div>
        </article>
      {/key}
    {:else}
      <article class="welcome">
        <div class="eyebrow"><Icon name="film" />Personal cinema</div>
        <h1>What’s on <br /><em>tonight?</em></h1>
        <div class="actions">
          <button class="primary" onclick={search}><Icon name="search" />Find a title</button>
          <button onclick={discover}><Icon name="discover" />Browse popular</button>
        </div>
      </article>
    {/if}
  </div>
  {#if recent.length > 1}
    <section aria-label="Recently watched">
      <div class="row heading">
        <h2>Recently watched</h2>
        <button class="end" onclick={all}>Full history <Icon name="arrow" /></button>
        {#if !start || !end}
          <button
            class="square"
            aria-label="Previous titles"
            onclick={() => scroll(-1)}
            disabled={start}
          >
            <Icon name="left" />
          </button>
          <button class="square" aria-label="More titles" onclick={() => scroll(1)} disabled={end}>
            <Icon name="right" />
          </button>
        {/if}
      </div>
      <div
        class="strip"
        bind:this={strip}
        bind:clientWidth={width}
        onscroll={update}
        onwheel={wheel}
      >
        {#each recent as item, i (item.key)}
          <button
            class={['tile', { current: index === i }]}
            aria-pressed={index === i}
            onclick={() => (i === index ? resume() : select(i))}
          >
            <span class="image">
              <Poster title={item.title} />
              <span class="progress"><span style:width={progress(item) + '%'}></span></span>
            </span>
            <strong>{item.title.name}</strong>
            <small>
              {episodic(item.title) || item.title.year || 'Local'}{#if item.finished}
                · Finished{:else if item.duration > item.position}
                · {Math.ceil((item.duration - item.position) / 60)} min left{/if}
            </small>
          </button>
        {/each}
      </div>
    </section>
  {/if}
</div>

<style>
  .home {
    height: 100%;
    overflow: auto;
    scrollbar-width: none;
    display: flex;
    flex-direction: column;
    --gap: clamp(1rem, 1.35vw, 2.1rem);
    --posters: 8;
  }
  .hero {
    display: flex;
    align-items: center;
    position: relative;
    min-height: max-content;
    padding: clamp(1.7rem, 3.2vh, 3rem) var(--gutter);
    isolation: isolate;
    flex: 1 1 100%;
    overflow: clip;
  }
  article {
    position: relative;
    width: min(45%, 42rem);
    min-width: 0;
  }
  .feature {
    animation: fade 180ms ease-out;
  }
  @keyframes fade {
    from {
      opacity: 0.5;
    }
  }
  .eyebrow {
    margin-bottom: 1.05rem;
  }
  .welcome h1 {
    font-size: clamp(3.2rem, 6.1vw, 8rem);
    line-height: 1.02;
  }
  em {
    color: var(--hot);
    font-style: normal;
  }
  .welcome .actions {
    margin-top: 2.5rem;
  }
  h1 {
    font-size: clamp(3rem, 4.7vw, 6.2rem);
    line-height: 1.08;
    letter-spacing: -0.047em;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    padding-bottom: 0.075em;
  }
  .long {
    font-size: clamp(2.4rem, 3.55vw, 4.55rem);
  }
  .huge {
    font-size: clamp(1.75rem, 2.45vw, 3rem);
  }
  .meta,
  .episode {
    margin: 0.75rem 0 0;
    font: 550 1.12rem/1.45 var(--sans);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .episode strong {
    font: 600 0.93rem var(--mono);
    letter-spacing: 0.03em;
    color: var(--hot);
  }
  .episode span::before {
    content: '·';
    color: var(--muted);
    margin: 0 0.7em;
  }
  .watch {
    max-width: 29.8rem;
    margin: 1.9rem 0 1.55rem;
  }
  .times {
    display: flex;
    justify-content: space-between;
    margin-top: 0.62rem;
    font: 500 0.84rem var(--mono);
    color: var(--muted);
  }
  time {
    color: var(--text);
  }
  time span {
    color: var(--muted);
  }
  .actions {
    margin: 0;
  }
  .actions button[aria-label='Tracks'] {
    padding-inline: 0.86rem;
  }
  section {
    flex: none;
    padding: 0 var(--gutter) clamp(1.3rem, 2.7vh, 2.4rem);
  }
  .heading {
    gap: 0.65rem;
    margin: 0 0 1rem;
  }
  .heading h2 {
    font-size: 1.5rem;
  }
  .heading .end {
    color: var(--muted);
    font-size: 0.92rem;
    margin-right: 0.65rem;
  }
  .heading .end:hover {
    color: var(--hot);
  }
  .strip {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: calc((100% - (var(--posters) - 1) * var(--gap)) / var(--posters));
    gap: var(--gap);
    margin: -0.45rem;
    padding: 0.45rem;
    overflow: auto;
    scrollbar-width: none;
    scroll-snap-type: x proximity;
    scroll-padding: 0.45rem;
  }
  .tile {
    display: block;
    min-width: 0;
    padding: 0;
    scroll-snap-align: start;
  }
  .image {
    position: relative;
    display: block;
    aspect-ratio: 2/3;
    max-height: 28vh;
    width: 100%;
    margin-bottom: 0.65rem;
    border-radius: var(--radius);
  }
  .image::after {
    content: '';
    position: absolute;
    inset: -0.28rem;
    border: 2px solid transparent;
    border-radius: calc(var(--radius) + 0.25rem);
    transition: border-color 0.15s;
  }
  .current .image::after {
    border-color: var(--hot);
  }
  .current strong {
    color: var(--hot);
  }
  .tile:hover .image::after {
    border-color: var(--text);
  }
  .tile .progress {
    position: absolute;
    bottom: 0.6rem;
    left: 0.6rem;
    right: 0.6rem;
    background: #1a1212ae;
    height: 3px;
  }
  .tile strong,
  .tile small {
    display: block;
    text-overflow: ellipsis;
    overflow: hidden;
  }
  .tile strong {
    font: 720 1.02rem/1.5 var(--sans);
    letter-spacing: -0.015em;
  }
  .tile small {
    font: 450 0.81rem/1.6 var(--mono);
    color: var(--muted);
    margin-top: 0.16rem;
  }
  @media (min-aspect-ratio: 2/1) {
    .home {
      --posters: 9;
    }
  }
  @media (min-aspect-ratio: 23/10) {
    .home {
      --posters: 10;
    }
  }
  @media (min-aspect-ratio: 27/10) {
    .home {
      --posters: 11;
    }
  }
  @media (max-width: 1450px) {
    .home {
      --posters: 7;
    }
  }
  @media (max-width: 1150px) {
    .home {
      --posters: 6;
    }
    article {
      width: 49%;
    }
  }
  @media (max-width: 950px) {
    .home {
      --posters: 5;
    }
    article {
      width: 54%;
    }
  }
  @media (max-height: 760px) and (min-width: 761px) {
    .hero {
      padding-block: 1.1rem;
    }
    .watch {
      margin-block: 1.3rem 1.1rem;
    }
    .heading {
      margin-bottom: 0.8rem;
    }
  }
  @media (max-width: 760px) {
    .home {
      --posters: 4;
    }
    .hero {
      padding-top: 51vw;
      flex: 0 0 auto;
    }
    article {
      width: 100%;
    }
    .welcome h1 br {
      display: none;
    }
    .watch {
      max-width: none;
      margin: 1.25rem 0;
    }
    .eyebrow {
      margin-bottom: 0.55rem;
    }
    .single .hero {
      margin: auto 0;
    }
  }
  @media (max-width: 580px) {
    .home {
      --posters: 3;
    }
    .heading .end {
      font-size: 0.85rem;
      margin-right: 0;
    }
    .heading .end :global(svg) {
      display: none;
    }
    .actions button,
    .actions button.primary {
      font-size: 0.95rem;
      min-height: 3rem;
      padding-inline: 0.79rem;
      gap: 0.45rem;
    }
    .actions {
      gap: 0.52rem;
    }
    .actions button[aria-label='Tracks'] {
      padding-inline: 0.72rem;
    }
    .heading h2 {
      font-size: 1.25rem;
    }
    .tile small {
      font-size: 0.73rem;
    }
  }
  @media (max-width: 410px) {
    .home {
      --posters: 2.45;
    }
  }
</style>
