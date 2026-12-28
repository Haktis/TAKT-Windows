<script lang="ts">
  import Icon from './Icon.svelte';
  import type { Release } from './types';
  import {
    groups,
    groupNames,
    filterGroups,
    facetNames,
    facetOptions,
    groupValue,
    type Filters,
    type Group,
    type Facet,
    type Limit
  } from './sourceTools';
  let {
    rows,
    count,
    filters,
    change,
    manual,
    reset,
    save,
    saved
  }: {
    rows: Release[];
    count: number;
    filters: Filters;
    change: (v: Filters) => void;
    manual: () => void;
    reset: () => void;
    save: () => void;
    saved: boolean;
  } = $props();
  let panel = $state<Group>();
  let bar: HTMLElement;
  let trigger: HTMLButtonElement | undefined;
  const limits: Record<'size' | 'seeds', Limit[]> = {
    size: ['minGiB', 'maxGiB'],
    seeds: ['minSeeds', 'maxSeeds']
  };
  let bounds = $derived(panel === 'size' || panel === 'seeds' ? limits[panel] : undefined);
  function close(focus = false) {
    panel = undefined;
    if (focus) trigger?.focus();
  }
  function outside(e: Event) {
    if (panel && !bar?.contains(e.target as Node)) close();
  }
  function key(e: KeyboardEvent) {
    if (panel && e.key === 'Escape') {
      e.preventDefault();
      close(true);
    }
  }
  function toggle(key: Facet, value: string) {
    const values = filters[key] || [];
    const next = { ...filters };
    if (values.includes(value)) {
      next[key] = values.filter((v) => v !== value);
      if (!next[key]?.length) delete next[key];
    } else next[key] = [...values, value];
    change(next);
  }
  function bound(key: Limit, value: number) {
    const next = { ...filters };
    if (!Number.isFinite(value) || value < 0) delete next[key];
    else next[key] = key.endsWith('Seeds') ? Math.round(value) : value;
    change(next);
  }
  function clear() {
    if (!panel) return;
    const next = { ...filters };
    for (const k of filterGroups[panel]) delete next[k];
    for (const k of bounds || []) delete next[k];
    change(next);
  }
</script>

<svelte:window onpointerdown={outside} onfocusin={outside} onkeydowncapture={key} />
<div class="facets" bind:this={bar}>
  <div class="strip">
    {#each groups as g}
      {const value = $derived(groupValue(g, filters))}
      <button
        class={['facet', { enabled: !!value }]}
        aria-label={groupNames[g] + ' filter'}
        aria-expanded={panel === g}
        onclick={(e) => {
          manual();
          trigger = e.currentTarget;
          panel = panel === g ? undefined : g;
        }}
      >
        <span class="caption">{groupNames[g]}</span>
        <span class="value">{value}</span><Icon name="down" />
      </button>
    {/each}
    <div class="commands">
      <button
        onclick={() => {
          close();
          reset();
        }}
      >
        Reset
      </button>
      <button class={{ active: saved }} onclick={save}>
        {saved ? 'Saved' : 'Save view'}
      </button>
    </div>
  </div>
  {#if panel}
    <div class="sheet" role="group" aria-label={groupNames[panel] + ' options'}>
      <div class="row heading">
        <strong>{groupNames[panel]}</strong>
        <span class="muted">{count} of {rows.length} releases</span>
        <button class="end" onclick={clear}>Clear</button>
        <button class="active" onclick={() => close(true)}>Done</button>
      </div>
      {#if bounds}
        {const label = $derived(panel === 'size' ? 'size in GiB' : 'seeds')}
        {const low = $derived(filters[bounds[0]])}
        {const high = $derived(filters[bounds[1]])}
        <div class="line">
          <span>{panel === 'size' ? 'Size in GiB' : 'Seed count'}</span>
          <div class="row numbers">
            {#each bounds as k, i}
              <input
                aria-label={(i ? 'Maximum ' : 'Minimum ') + label}
                placeholder={i ? 'Max' : 'Min'}
                type="number"
                min="0"
                step={panel === 'seeds' ? 1 : 'any'}
                value={filters[k]}
                oninput={(e) => bound(k, e.currentTarget.valueAsNumber)}
              />
              {#if !i}<span>–</span>{/if}
            {/each}
            {#if panel === 'size'}
              {#each [4, 10, 20, 30, 50] as n}
                <button
                  aria-pressed={high === n}
                  onclick={() => bound('maxGiB', high === n ? NaN : n)}
                >
                  ≤{n} GiB
                </button>
              {/each}
            {:else}
              {#each [1, 5, 10, 25, 50, 100] as n}
                <button
                  aria-pressed={low === n}
                  onclick={() => bound('minSeeds', low === n ? NaN : n)}
                >
                  {n}+
                </button>
              {/each}
            {/if}
          </div>
        </div>
        {#if low != null && high != null && low > high}
          <div class="problem">Minimum exceeds maximum.</div>
        {/if}
      {/if}
      {#each filterGroups[panel] as key}
        {const options = $derived(facetOptions(rows, key, filters[key] || []))}
        {#if options.length > 1 || filters[key]?.length || !options.includes('Unknown') || ['kind', 'audioLang', 'subLang', 'subType', 'quality'].includes(key)}
          <div class="line">
            <span>{facetNames[key]}</span>
            <div class="row choices">
              {#each options as v}
                {const selected = $derived(!!filters[key]?.includes(v))}
                <button
                  aria-pressed={selected}
                  aria-label={facetNames[key] + ' ' + v}
                  onclick={() => toggle(key, v)}
                >
                  <span class="box" aria-hidden="true">
                    {#if selected}<Icon name="done" />{/if}
                  </span>
                  {v}
                </button>
              {/each}
            </div>
          </div>
        {/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .facets {
    position: relative;
    z-index: 4;
  }
  .strip {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr)) auto;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .facet {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    border-right: 1px solid var(--line);
    border-radius: 0;
    padding: 0.48rem 1rem 0.52rem;
    gap: 0.07rem 0.5rem;
    min-width: 0;
    align-items: center;
  }
  .facet:first-child {
    padding-left: 0.6rem;
  }
  .caption {
    color: var(--soft);
    font: 680 0.94rem var(--sans);
    letter-spacing: 0.01em;
    grid-column: 1;
    line-height: 1.55;
  }
  .value {
    grid-column: 2;
    overflow: hidden;
    text-overflow: ellipsis;
    letter-spacing: 0;
    font-size: 0.95rem;
  }
  .facet[aria-expanded='true'],
  .facet:hover {
    background: var(--tint);
  }
  .facet[aria-expanded='true'] .caption,
  .enabled .value,
  .enabled .caption,
  button[aria-pressed='true'] {
    color: var(--hot);
  }
  .enabled {
    box-shadow: inset 0 -2px var(--accent);
  }
  .commands {
    display: flex;
    gap: 1rem;
    justify-content: center;
    align-items: center;
    padding: 0 1rem;
  }
  .commands button {
    font-size: 0.84rem;
    padding: 0.1rem 0;
  }
  .sheet {
    position: absolute;
    inset: calc(100% - 1px) 0 auto;
    max-height: min(46vh, 27rem);
    overflow: auto;
    padding: 0.85rem 1.3rem 1.1rem;
    background: var(--raised);
    border-radius: var(--radius);
    border: 1px solid var(--border);
    border-top-color: var(--hot);
    box-shadow: 0 12px 25px color-mix(in srgb, var(--base) 65%, transparent);
  }
  .heading {
    padding-bottom: 0.55rem;
    border-bottom: 1px solid var(--border);
    margin-bottom: 0.55rem;
  }
  strong {
    font-weight: 550;
    text-transform: uppercase;
    color: var(--hot);
    letter-spacing: 0.08em;
  }
  .line {
    display: grid;
    grid-template-columns: minmax(11rem, 15%) minmax(0, 1fr);
    align-items: baseline;
    padding: 0.23rem 0;
    gap: 0 0.8rem;
  }
  .line > span {
    color: var(--soft);
    font-size: 0.9rem;
  }
  .line .row {
    gap: 0.15rem 1.35rem;
  }
  .line button {
    padding: 0.2rem 0;
    letter-spacing: 0;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .box {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 1em;
    height: 1em;
    border: 1px solid var(--muted);
    border-radius: 0.2em;
  }
  [aria-pressed='true'] .box {
    background: var(--hot);
    color: var(--base);
    border-color: var(--hot);
  }
  .line button span {
    font-weight: 600;
    white-space: nowrap;
    letter-spacing: -0.03em;
  }
  .line input {
    width: 7rem;
  }

  .facet :global(svg) {
    color: var(--muted);
    width: 1rem;
    height: 1rem;
  }
  .facet[aria-expanded='true'] :global(svg) {
    transform: rotate(180deg);
  }
  @media (max-width: 1050px) {
    .facet :global(svg) {
      display: none;
    }
    .value:empty {
      display: none;
    }
    .facet {
      grid-template-columns: minmax(0, 1fr);
      padding: 0.38rem 0.55rem;
      gap: 0 0.25rem;
    }
    .value {
      grid-column: 1;
    }
    .caption {
      letter-spacing: 0.04em;
    }
    .commands {
      padding-left: 0.65rem;
    }
  }
  @media (max-width: 740px) {
    .strip {
      grid-template-columns: repeat(3, minmax(0, 1fr)) auto;
    }
    .commands {
      flex-direction: column;
      grid-column: 4;
      grid-row: 1/3;
      gap: 0.5rem;
    }
    .facet {
      padding: 0.2rem 0.45rem;
    }
    .facet:nth-child(-n + 3) {
      border-bottom: 1px solid var(--border);
    }
    .value {
      font-size: 0.88rem;
    }
    .line {
      grid-template-columns: 1fr;
    }
    .sheet {
      padding: 0.65rem 0.85rem;
    }
    .heading .muted {
      display: none;
    }
    .caption {
      font-size: 0.85rem;
    }
  }
  @media (max-height: 520px) {
    .sheet {
      max-height: 40vh;
    }
  }
</style>
