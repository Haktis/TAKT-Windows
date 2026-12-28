<script lang="ts">
  import Icon from './Icon.svelte';
  import type { Release } from './types';
  import type { CheckMode } from './sourceScan';
  import { size } from './types';
  import {
    counted,
    engineSummary,
    hasLocal,
    playbackSummary,
    reportedSeeds,
    trackerSeeds,
    requirement,
    mbps,
    streamFit
  } from './streamFit';
  let {
    row,
    play,
    check,
    checking,
    checkMode,
    scanning,
    detailing,
    auto,
    toggle,
    problem
  }: {
    row: Release;
    play: (inspect: boolean) => void;
    check: (mode?: CheckMode) => void;
    checkMode?: CheckMode;
    scanning: boolean;
    detailing: boolean;
    checking: boolean;
    auto: boolean;
    toggle: () => void;
    problem: string;
  } = $props();
  let signal = $derived(row.evidence);
  let startup = $derived(signal?.playback?.startup);
  let tracker = $derived(trackerSeeds(row));
  let reports = $derived(reportedSeeds(row));
  let live = $derived(signal?.live);
  let fit = $derived(streamFit(row));
  let need = $derived(requirement(row));
  const rate = $derived(live?.millis ? ((live.rate || 0) * 8) / 1e6 : undefined);
  const languagesFirst = <T extends { lang?: string }>(items?: T[]) =>
    [...(items || [])].sort((a, b) => Number(b.lang === 'RUS') - Number(a.lang === 'RUS'));
  let allSubs = $state('');
  let allAudio = $state('');
  let audio = $derived(languagesFirst(row.audio));
  let subs = $derived(languagesFirst(row.subs));

  let tests = $state(false);
  let stream = $state(false);
  let tracks = $state(true);
  let indexers = $state(false);
  const canTest = $derived(row.live ? row.sampleable || row.checkable : row.checkable || auto);
  function runTest(mode?: CheckMode) {
    if (mode === 'header') tracks = true;
    else if (!mode) indexers = true;
    else stream = true;
    check(mode);
  }
  const status = $derived(
    checking && checkMode
      ? checkMode === 'header'
        ? 'Reading…'
        : checkMode === 'speed'
          ? 'Measuring…'
          : 'Checking…'
      : scanning && !hasLocal(row)
        ? 'Finding peers…'
        : hasLocal(row) || live
          ? fit.label
          : ''
  );
  const sourceCount = $derived(row.reports?.length || row.trackers.length);
  const video = $derived(
    [row.quality, row.dimensions, row.encode, ...(row.range || [])].filter(Boolean).join(' · ')
  );
</script>

<div class="controls">
  <div class="actions source-actions">
    <button class="primary" onclick={() => play(true)}><Icon name="search" />Inspect</button>
    <button onclick={() => play(false)}><Icon name="play" />Play</button>
    {#if canTest}
      <button
        class={['end', { active: tests }]}
        aria-expanded={tests}
        onclick={() => (tests = !tests)}
      >
        <Icon name="pulse" />Tests
      </button>
    {/if}
  </div>
  {#if canTest && tests}
    <div class="row tests" role="group" aria-label="Release tests">
      {#if row.live}
        {#if row.sampleable}
          <button disabled={checking} onclick={() => runTest('deep')}>Peers</button>
          <button disabled={checking} onclick={() => runTest('speed')}>Speed</button>
          {#if !row.inspected && !row.headerBytes}
            <button disabled={checking} onclick={() => runTest('header')}>Header</button>
          {/if}
        {:else if row.checkable}
          <button disabled={checking || detailing} onclick={() => runTest('resolve')}>
            Peers
          </button>
        {/if}
      {:else}
        {#if row.checkable}
          <button onclick={() => runTest()} disabled={checking || !!signal?.scraped}>
            Tracker
          </button>
        {/if}
        <button aria-label="Automatic tracker checks" aria-pressed={auto} onclick={toggle}>
          {auto ? '[×]' : '[ ]'} Auto
        </button>
      {/if}
    </div>
  {/if}
  {#if problem}<p class="problem">{problem}</p>{/if}
</div>

<h3>{row.name}</h3>
{#if row.caution}<p class="problem">[?] {row.caution}</p>{/if}
<div class="spec">
  {#if video}<div>{video}</div>{/if}
  <div>{[size(row.size), row.format, row.edition].filter(Boolean).join(' · ')}</div>
</div>

{#snippet fold(label: string, expanded: boolean)}
  <span aria-hidden="true">{expanded ? '−' : '+'}</span>
  {label}
{/snippet}

<section>
  <button class="fold" aria-expanded={stream} onclick={() => (stream = !stream)}>
    {@render fold('Stream', stream)}
    <span class="summary">
      {#if status}<b>{status}</b>{/if}
      {#if rate != null}<span>
          {mbps(rate)}{#if need}
            · {(rate / need.target).toFixed(1)}×{/if}
        </span>
      {:else if need}<span>{mbps(need.target)} target</span>
      {:else if !status}—{/if}
    </span>
  </button>
  <dl class="facts" hidden={!stream}>
    {#if signal?.peers}<dt>Engine</dt>
      <dd>{engineSummary(row)}</dd>{/if}
    {#if live?.peers}
      <dt>Local</dt>
      <dd>{counted(live.seeds, 'full seed')} · {counted(live.peers, 'peer')}</dd>
    {/if}
    {#if live?.windowMs}
      <dt>Probe</dt>
      <dd>
        {(live.windowMs / 1000).toFixed(1)} s · {live.peers
          ? counted(live.peakSeeds ?? live.seeds, 'full seed') + ' at once'
          : 'no peer reply'}{#if live.candidates}
          · {counted(live.candidates, 'candidate')}{/if}
      </dd>
    {/if}
    {#if need}
      <dt>Bitrate</dt>
      <dd>{mbps(need.average)} · {need.assumed ? '~' : ''}{Math.round(need.duration / 60)} min</dd>
      {#if rate != null}<dt>Target</dt>
        <dd>{mbps(need.target)}</dd>{/if}
    {/if}
    {#if rate != null && live}
      <dt>Sample</dt>
      <dd>{size(live.bytes || 0)} · {live.senders || 0} sending</dd>
    {/if}
    {#if signal?.playback}
      <dt>Playback</dt>
      <dd>{playbackSummary(row)}</dd>
      {#if startup?.millis}
        <dt>Startup</dt>
        <dd>
          {mbps((startup.bytes * 8) / startup.millis / 1000)} · {size(startup.bytes)} · {(
            startup.millis / 1000
          ).toFixed(1)} s
        </dd>
      {/if}
    {/if}
    {#if !need && !live?.windowMs && !live?.peers && rate == null && !hasLocal(row)}<dt>Local</dt>
      <dd>—</dd>{/if}
  </dl>
</section>
<section>
  <button class="fold" aria-expanded={tracks} onclick={() => (tracks = !tracks)}>
    {@render fold('Tracks', tracks)}
    <span class="summary">
      {row.inspected ? 'Inspected file' : detailing ? 'Reading…' : row.from || 'Listing'}
    </span>
  </button>
  <dl class="facts" hidden={!tracks}>
    <dt>Audio</dt>
    <dd>
      {#each audio.slice(0, allAudio === row.id ? audio.length : 4) as track}
        <div>
          <b>{track.lang || '—'}</b>
          {[track.kind, track.variant, track.studio, track.inferred ? 'Inferred' : '']
            .filter(Boolean)
            .join(' · ')}
        </div>
      {:else}{row.multi ? 'Multiple tracks' : row.languages?.join(' · ') || 'Unknown'}{/each}
      {#if audio.length > 4}<button
          class="more"
          onclick={() => (allAudio = allAudio === row.id ? '' : row.id)}
        >
          {allAudio === row.id ? 'Less' : '+' + (audio.length - 4) + ' more'}
        </button>{/if}
    </dd>
    <dt>Subtitles</dt>
    <dd>
      {#each subs.slice(0, allSubs === row.id ? subs.length : 4) as sub}
        <div>
          <b>{sub.lang || '—'}</b>
          {[sub.format, ...(sub.types || [])].filter(Boolean).join(' · ') || 'Listed'}
        </div>
      {:else}{row.inspected || (row.noSubs && row.headerBytes)
          ? 'None detected'
          : row.noSubs
            ? 'None listed'
            : 'Unknown'}{/each}
      {#if subs.length > 4}<button
          class="more"
          onclick={() => (allSubs = allSubs === row.id ? '' : row.id)}
        >
          {allSubs === row.id ? 'Less' : '+' + (subs.length - 4) + ' more'}
        </button>{/if}
    </dd>
  </dl>
</section>
<section>
  <button class="fold" aria-expanded={indexers} onclick={() => (indexers = !indexers)}>
    {@render fold('Swarm', indexers)}
    <span class="summary">
      {#if checking && !checkMode}<b>Checking…</b>
      {:else if signal?.result === 'unavailable'}No tracker reply
      {:else if signal?.result === 'unsupported'}Unsupported
      {:else if tracker != null}<b>{tracker} on tracker</b>
      {:else if reports != null}{reports} reported{/if}
      {#if sourceCount}<span>{counted(sourceCount, 'indexer')}</span>{/if}
    </span>
  </button>
  <div hidden={!indexers} class="reports">
    {#if tracker != null}
      <div class="report">
        <span>
          Tracker
          {#if signal?.scraped && signal.seeds === tracker}
            {new Date(signal.scraped).toLocaleTimeString([], {
              hour: '2-digit',
              minute: '2-digit'
            })}
          {/if}
        </span>
        <span>
          {counted(tracker, 'seed')}{#if signal?.seeds === tracker && signal?.leechers != null}
            · {counted(signal.leechers, 'leecher')}{/if}
        </span>
      </div>
    {/if}
    {#each row.reports || [] as report}
      <div class="report">
        <span>{report.tracker}{report.via ? ' · ' + report.via : ''}</span>
        <span>
          {report.seeds ?? '—'} seeds{report.peers != null ? ' · ' + report.peers + ' peers' : ''}
        </span>
      </div>
    {:else}
      <div class="report">
        <span>{row.trackers.join(' · ') || 'Indexers'}</span><span>{reports ?? '—'} seeds</span>
      </div>
    {/each}
  </div>
</section>

<style>
  .controls {
    position: sticky;
    top: 0;
    z-index: 2;
    background: var(--surface);
    padding-top: 1rem;
    border-bottom: 1px solid var(--border);
    padding-bottom: 0.6rem;
  }
  .source-actions {
    margin: 0;
    gap: 0.45rem;
    font-size: 0.94rem;
  }
  .source-actions button {
    padding: 0.45rem 0.8rem;
    min-height: 2.5rem;
    font-size: 0.95rem;
  }
  .source-actions button:not(.primary) {
    background: var(--base);
  }
  .source-actions button:not(.primary):hover {
    background: var(--tint);
  }
  @media (max-width: 1280px) {
    .source-actions button {
      padding: 0.35rem 0.65rem;
    }
    .source-actions button :global(svg) {
      display: none;
    }
  }
  .fold {
    color: var(--strong);
  }
  .tests button {
    color: var(--hot);
  }
  .tests {
    font-size: 0.9rem;
    color: var(--soft);
    gap: 0 1.25rem;
    padding-top: 0.35rem;
  }
  .tests button {
    padding: 0.1rem 0;
  }
  .tests button[aria-pressed='true'],
  b {
    color: var(--hot);
    font-weight: 550;
  }
  h3 {
    font-size: 1.05rem;
    margin: 0.95rem 0 0.45rem;
  }
  .spec,
  .facts,
  .reports,
  .summary {
    font-size: 0.92rem;
    font-variant-numeric: tabular-nums;
    line-height: 1.6;
  }
  .spec {
    margin-bottom: 1rem;
    color: var(--soft);
  }
  .problem {
    margin-top: 0.45rem;
  }
  section {
    border-top: 1px solid var(--line);
  }
  .fold {
    display: flex;
    width: 100%;
    gap: 0.55rem;
    align-items: baseline;
    white-space: normal;
    text-transform: uppercase;
    letter-spacing: 0.09em;
    font: 600 0.85rem var(--mono);
    padding: 0.75rem 0;
  }
  .fold > span:first-child {
    color: var(--soft);
    width: 1ch;
  }
  .summary {
    display: flex;
    align-items: baseline;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 0 0.9rem;
    margin-left: auto;
    text-align: right;
    font: 550 0.93rem var(--sans);
    text-transform: none;
    letter-spacing: 0;
    color: var(--soft);
  }
  .facts,
  .reports {
    margin: 0 0 1rem 1.55ch;
  }
  .facts {
    grid-template-columns: 9ch minmax(0, 1fr);
    gap: 0.4rem 1ch;
  }
  .facts[hidden] {
    display: none;
  }
  .report {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0 0.6rem;
  }
  .report span:last-child,
  .more {
    color: var(--soft);
  }
  .more {
    font-size: 0.82rem;
    padding: 0;
  }
  .more:hover {
    color: var(--hot);
  }
  @media (max-width: 900px) {
    .controls {
      padding-bottom: 0.35rem;
    }
    h3 {
      margin-top: 0.55rem;
    }
    .fold {
      padding: 0.45rem 0;
    }
  }
</style>
