<script lang="ts">
  import Icon from './Icon.svelte';
  import { onMount, tick } from 'svelte';
  import { get, post, upload } from './api';
  import type { Session, Act, Track, SubMatch, FileRow, Title } from './types';
  import {
    language,
    subtitleCodec,
    stamp,
    size,
    filename,
    episodic,
    toError,
    escapeInput,
    nativeButton,
    inForm,
    reveal
  } from './types';
  import Label from './Label.svelte';
  import { counted } from './streamFit';
  let {
    session,
    act,
    back,
    reduced
  }: { session: Session; act: (v: Act) => Promise<void>; back: () => void; reduced: boolean } =
    $props();
  let files = $derived(session.files || []),
    selected = $state(0),
    touched = $state(false);
  let file = $derived(files[selected]),
    media = $derived(session.checked?.[file?.id]);
  let ratio = $derived(
    media?.pictureWidth && media?.pictureHeight && media.width
      ? ((media.pictureWidth / media.pictureHeight) *
          (media.aspect || media.width / (media.height || 1)) *
          (media.height || 1)) /
          media.width
      : 0
  );
  let rows: HTMLElement, picker: HTMLInputElement;
  let audio = $state<Track>(),
    sub = $state<Track>(),
    off = $state(false),
    attached = $state<Track[]>([]);
  let result = $state<SubMatch[]>([]),
    internet = $state(false),
    lang = $state('ru'),
    busy = $state(false),
    error = $state(''),
    queried = $state(false);
  let candidates = $state<Title[]>([]),
    target = $state<Title>(),
    subSeason = $state(1),
    subEpisode = $state(1);
  let sourceName = $state(''),
    trim = $state(false);
  let scanning = $derived(!!session.checking);
  let members = $derived(
    file?.episode && !file.extra
      ? files.filter((v) => !v.extra && !!v.episode && v.season === file?.season)
      : []
  );
  let checked = $derived(members.filter((v) => session.checked?.[v.id]?.width));
  let trackCoverage = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const f of checked) {
      const known = new Set<string>();
      for (const tr of session.checked?.[f.id]?.tracks || []) {
        const code = language(tr.lang);
        const description = tr.kind === 'audio' && tr.name ? ' · ' + tr.name : '';
        known.add((tr.kind === 'audio' ? 'Audio ' : 'Sub ') + code.toUpperCase() + description);
      }
      for (const name of known) counts.set(name, (counts.get(name) || 0) + 1);
    }
    return [...counts.entries()];
  });
  let audioList = $derived(media?.tracks?.filter((t) => t.kind === 'audio') || []);
  let subList = $derived([...(media?.tracks || []).filter((t) => t.kind === 'sub'), ...attached]);
  let coverage = $derived.by(() => {
    if (!members.length) return '';
    const numbers = new Set(members.map((v) => v.episode!));
    const count =
      !file?.season || file.season === session.title.season ? session.title.count : undefined;
    const total = count || Math.max(...numbers);
    const missing = Array.from({ length: Math.min(5000, total) }, (_, i) => i + 1).filter(
      (n) => !numbers.has(n)
    );
    const extra = members.length - numbers.size;
    return [
      numbers.size + (numbers.size === 1 ? ' episode' : ' episodes'),
      missing.length
        ? 'Missing ' + missing.slice(0, 8).join(', ') + (missing.length > 8 ? '…' : '')
        : '',
      extra ? extra + ' duplicate' + (extra > 1 ? 's' : '') : '',
      !missing.length && !extra && count === numbers.size ? 'Complete' : ''
    ]
      .filter(Boolean)
      .join('   ·   ');
  });
  const marked = (a: Track | undefined, t: Track) =>
    a?.id === t.id && a?.origin === t.origin && a?.attachment === t.attachment;
  function audioName(t: Track) {
    const orig = language(session.title.originalLang),
      lang = language(t.lang);
    const role =
      orig === 'UND' || lang === 'UND'
        ? ''
        : orig === lang
          ? 'Original language'
          : 'Other language';
    return (
      [t.name, role, t.default ? 'Default' : ''].filter(Boolean).join(' · ') || 'Track ' + t.id
    );
  }
  function go(i: number) {
    const target = Math.max(0, Math.min(files.length - 1, i));
    if (target === selected) return;
    selected = target;
    if (document.activeElement?.closest('button')) (document.activeElement as HTMLElement).blur();
    audio = undefined;
    sub = undefined;
    off = false;
    trim = false;
    error = '';
    attached = [];
    internet = false;
    result = [];
    queried = false;
    touched = true;
    subtitleDefaults();
    void tick().then(() => reveal(rows));
  }
  function inspect(f: FileRow) {
    void act({ op: 'inspect', file: f.id });
  }
  function play() {
    if (file && !busy) void act({ op: 'play', file: file.id, audio, sub, subOff: off, trim });
  }
  function clicked(i: number) {
    if (selected === i && !scanning) inspect(files[i]);
    else go(i);
  }
  function key(e: KeyboardEvent) {
    if (escapeInput(e) || inForm(e) || nativeButton(e)) return;
    if (!['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) return;
    e.preventDefault();
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp')
      go(selected + (e.key === 'ArrowDown' ? 1 : -1));
    else if (e.key === 'Enter' && file && !media) inspect(file);
    else play();
  }
  function add(t: Track) {
    const existing = subList.find((v) => v.attachment === t.attachment);
    if (!existing) attached = [...attached, t];
    sub = existing || t;
    off = false;
    internet = false;
    error = '';
  }
  async function importFile(f?: File) {
    if (!f || busy) return;
    if (!/\.(ass|srt|vtt|ssa)$/i.test(f.name)) {
      error = 'Choose an ASS, SSA, SRT or WebVTT subtitle.';
      return;
    }
    const id = file.id;
    busy = true;
    error = '';
    try {
      const t = await upload<Track>(f);
      if (file.id === id) add(t);
    } catch (e) {
      error = toError(e);
    } finally {
      busy = false;
      picker.value = '';
    }
  }
  function drop(e: DragEvent) {
    e.preventDefault();
    void importFile(e.dataTransfer?.files[0]);
  }
  function subtitleDefaults() {
    target = session.title.id && session.title.kind !== 'local' ? session.title : undefined;
    subSeason = file?.season ?? session.title.season ?? 1;
    subEpisode = file?.episode || session.title.episode || 1;
    sourceName =
      target?.name ||
      filename(file?.path || '')
        .replace(/\.[^.]+$/, '')
        .replace(/[ ._-]+s\d{1,2}e\d+.*$/i, '')
        .replaceAll('.', ' ')
        .trim() ||
      session.release ||
      '';
    candidates = [];
  }
  function changeTitle() {
    target = undefined;
    candidates = [];
    queried = false;
    result = [];
    error = '';
  }
  function selectCandidate(t: Title) {
    target = t;
    candidates = [];
    sourceName = t.name;
    if (t.kind === 'movie') void find();
  }
  async function find() {
    if (!sourceName.trim()) return;
    busy = true;
    error = '';
    result = [];
    queried = false;
    const id = file.id;
    const text = sourceName;
    try {
      if (!target && session.subProvider === 'stremio') {
        const data = await get<Title[]>('catalog', { kind: 'movie', q: text });
        if (file.id === id && sourceName === text) {
          candidates = data;
          if (!data.length) error = 'No catalogue match. Try an IMDb ID or a shorter title.';
        }
        return;
      }
      const title =
        target?.kind === 'series'
          ? { ...target, season: subSeason, episode: subEpisode }
          : target || {
              id: '',
              kind: file.episode ? 'series' : 'movie',
              name: text,
              season: file.season,
              episode: file.episode
            };
      const rows = await post<SubMatch[]>('subtitles', { title, lang });
      if (id === file.id) {
        result = rows;
        queried = true;
      }
    } catch (e) {
      error = toError(e);
    } finally {
      busy = false;
    }
  }
  async function fetchSub(m: SubMatch) {
    busy = true;
    error = '';
    const id = file.id;
    try {
      const track = await post<Track>('download-sub', { ticket: m.ticket });
      if (file.id === id) add(track);
    } catch (e) {
      error = toError(e);
    } finally {
      busy = false;
    }
  }
  onMount(() => {
    selected = Math.max(
      0,
      files.findIndex((v) => v.id === session.selected)
    );
    subtitleDefaults();
    void tick().then(() => reveal(rows));
  });
</script>

<svelte:window onkeydown={key} ondrop={drop} />
<section class="workspace picker inspector">
  <div class="toolbar">
    <button onclick={back}><Icon name="close" />Cancel</button>
    <h2>{session.title.name || session.release}</h2>
    <span class="muted end">
      {#if session.peers}
        TorrServer · {counted(session.peers, 'peer')}
        {#if session.engineSeeds}
          · {counted(session.engineSeeds, 'full seed')}{/if}
        ·
      {/if}
      {counted(files.length, 'file')}
    </span>
  </div>
  <div class="split">
    <div class="playlist">
      <div class="row">
        <div class="eyebrow"><Icon name="film" />Playlist</div>
        {#if coverage}<p class="muted">{coverage}</p>{/if}
      </div>
      {#if scanning}
        <div class="row">
          <Label name="CHECKING" {reduced} /><span>
            {episodic(files.find((v) => v.id === session.checking) || file)}
          </span><button onclick={() => act({ op: 'stopscan' })}>Stop check</button>
        </div>
      {:else if members.length > 1 && checked.length < members.length}
        <button class="scan" onclick={() => act({ op: 'scan', file: file.id })}>
          <Icon name="search" />Check season tracks
        </button>
      {/if}
      {#if members.length > 1 && checked.length}
        <details open={checked.length > 1}>
          <summary>Inspected {checked.length} / {members.length}</summary>
          <div class="coverage">
            {#each trackCoverage as [name, n]}
              <span class={{ problem: n < checked.length }}>{name} {n}/{checked.length}</span>
            {/each}
          </div>
        </details>
      {/if}
      <div class="scroll" bind:this={rows}>
        {#each files as f, i (f.id)}
          <button
            class={['columns', 'file', { selected: i === selected }]}
            data-current={i === selected}
            onclick={() => clicked(i)}
          >
            <span>{f.extra ? 'Extra' : episodic(f) || '—'}</span><span>
              {filename(f.path)}
            </span><span>{size(f.length)}</span>
          </button>
        {/each}
      </div>
      <p class="muted path">{file?.path}</p>
    </div>
    <aside class="track-pane">
      {#if file}
        <div class="actions pin">
          <button class="primary" onclick={play} disabled={busy}><Icon name="play" />Play</button>
          <button disabled={scanning} onclick={() => inspect(file)}>
            {media ? 'Rescan' : 'Inspect'}
          </button>
          {#if busy}<Label name="READING" {reduced} />{/if}
        </div>
        {#if error}<p class="problem">[!] {error}</p>{/if}
        {#if internet}
          <div class="toolbar">
            <h3>Online subtitles</h3>
            <button
              class="end"
              onclick={() => {
                internet = false;
                error = '';
              }}
            >
              Back
            </button>
          </div>
          <form
            onsubmit={(e) => {
              e.preventDefault();
              void find();
            }}
          >
            <input
              aria-label="Subtitle search"
              placeholder="Title or IMDb ID"
              oninput={changeTitle}
              disabled={busy}
              bind:value={sourceName}
            />
            <select
              aria-label="Subtitle language"
              disabled={busy}
              bind:value={lang}
              onchange={() => {
                queried = false;
                result = [];
              }}
            >
              <option value="ru">RUS</option><option value="en">ENG</option><option value="ja">
                JPN
              </option>
            </select>
            <button type="submit" disabled={busy}>Find</button>
          </form>
          {#if candidates.length}
            <p class="muted">Choose the matching film or series</p>
            {#each candidates as t}
              <button class="columns online" onclick={() => selectCandidate(t)}>
                <span>{t.name}</span><span>{t.year} · {t.kind}</span>
              </button>
            {/each}
          {:else if target?.kind === 'series'}
            <div class="row numbers">
              <label>
                Season <input
                  type="number"
                  min="0"
                  max="999"
                  bind:value={subSeason}
                  oninput={() => {
                    queried = false;
                    result = [];
                  }}
                />
              </label>
              <label>
                Episode <input
                  type="number"
                  min="1"
                  max="9999"
                  bind:value={subEpisode}
                  oninput={() => {
                    queried = false;
                    result = [];
                  }}
                />
              </label>
            </div>
          {/if}
          <p class="muted">
            {session.subProvider === 'stremio'
              ? 'OpenSubtitles v3 via Stremio'
              : 'OpenSubtitles API'} · {media?.fps
              ? media.fps.toFixed(3) + ' fps'
              : 'Match the release name'}
          </p>
          {#if queried && !result.length}<p>No subtitles found for this title.</p>{/if}
          {#each result as row}
            <button class="columns online" disabled={busy} onclick={() => fetchSub(row)}>
              <span>{row.name}</span><span>{row.fps || '—'} fps</span>
            </button>
          {/each}
        {:else}
          {#if media}
            {#if media.warning}<p class="problem">[!] {media.warning}</p>{/if}
            {#if media.width}
              <div class="eyebrow"><Icon name="hd" />Picture</div>
              <p>
                {media.width} × {media.height} · {media.video?.toUpperCase()} · {stamp(
                  media.duration
                )}
              </p>
              <p class="muted">
                Frame {media.aspect?.toFixed(2)}∶1 {media.fps
                  ? '  ·  ' + media.fps.toFixed(3) + ' fps'
                  : ''}
              </p>
              {#if media.pictureWidth && media.pictureHeight}
                <p>
                  Picture {media.pictureWidth} × {media.pictureHeight} · {ratio.toFixed(2)}∶1
                  {Math.abs(ratio - 3440 / 1440) < 0.04 ? ' ULTRAWIDE' : ''}
                </p>
                <button aria-pressed={trim} onclick={() => (trim = !trim)}>
                  {trim ? '[x]' : '[ ]'} Trim bars on playback
                </button>
              {:else if media.measured}
                <p class="muted">No consistent letterbox detected.</p>
              {:else}
                <button disabled={scanning} onclick={() => act({ op: 'measure', file: file.id })}>
                  Check bars
                </button>
              {/if}
            {/if}
            <div class="eyebrow"><Icon name="sound" />Audio</div>
            {#each audioList as t}
              <button
                class="columns track"
                aria-pressed={marked(audio, t)}
                onclick={() => (audio = marked(audio, t) ? undefined : t)}
              >
                <span>{marked(audio, t) ? '[x]' : '[ ]'}</span><span>{language(t.lang)}</span>
                <span>{audioName(t)}</span><span>
                  {t.codec?.toUpperCase()}
                  {t.channels ? t.channels + 'ch' : ''}
                </span>
              </button>
            {:else}<p class="muted">No audio tracks detected</p>{/each}
          {:else}
            <p>{touched ? 'Inspect this file for audio and subtitles.' : session.message}</p>
          {/if}
          <div class="eyebrow">Subtitles</div>
          {#each subList as t}
            <button
              class="columns track"
              aria-pressed={marked(sub, t)}
              onclick={() => {
                off = false;
                sub = marked(sub, t) ? undefined : t;
              }}
            >
              <span>{marked(sub, t) ? '[x]' : '[ ]'}</span><span>{language(t.lang)}</span>
              <span>
                {t.name || 'Track ' + t.id}{t.forced ? ' · Forced' : ''}
                {#if t.cue}<small>{t.cue}</small>{/if}
              </span><span>{subtitleCodec(t)} · {t.origin}</span>
            </button>
          {/each}
          <button
            class="columns no-sub"
            aria-pressed={off}
            onclick={() => {
              off = !off;
              sub = undefined;
            }}
          >
            {off ? '[x]' : '[ ]'} Off
          </button>
          <div class="actions">
            {#if media?.tracks?.some((t) => t.kind === 'sub')}
              <button onclick={() => act({ op: 'cues', file: file.id })} disabled={scanning}>
                {media.cuesChecked ? 'Recheck cues' : 'Check cues'}
              </button>
            {/if}
            <button onclick={() => picker.click()}><Icon name="up" />Import</button>
            {#if session.subProvider !== 'off'}<button
                onclick={() => {
                  internet = true;
                  error = '';
                }}
              >
                Find subtitles
              </button>{/if}
          </div>
          {#if media?.cuesChecked}<p class="muted">
              Opening 45 seconds sampled. Sparse or forced subtitles may appear later.
            </p>{/if}
          <p class="muted">
            {audio || sub || off
              ? 'Unmarked tracks follow saved preferences.'
              : 'Saved tracks and preferences apply automatically.'}
          </p>
        {/if}
      {/if}
      <input
        bind:this={picker}
        type="file"
        accept=".srt,.vtt,.ass,.ssa"
        hidden
        onchange={() => importFile(picker.files?.[0])}
      />
    </aside>
  </div>
</section>

<style>
  .numbers input {
    width: 7ch;
  }
  .inspector .split {
    grid-template-columns: minmax(0, 1.07fr) minmax(0, 1fr);
  }
  .toolbar h2 {
    flex: 1;
    min-width: 10rem;
    font-size: 1.55rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .scan {
    align-self: start;
    color: var(--hot);
  }
  .playlist {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    gap: 1rem;
  }
  summary {
    cursor: pointer;
    color: var(--soft);
  }
  .coverage {
    margin-top: 0.55rem;
    display: flex;
    flex-wrap: wrap;
    gap: 0.45rem 1.3rem;
    font-size: 0.88rem;
    max-height: 14vh;
    overflow: auto;
  }
  .playlist p,
  .playlist .eyebrow {
    margin: 0;
  }
  .path {
    overflow-wrap: anywhere;
  }
  .file,
  .track span:first-child,
  .track span:nth-child(2) {
    font-family: var(--mono);
  }
  .track-pane {
    padding: 0 1.5rem 1.5rem;
    background: var(--surface);
    border-radius: 0.6rem;
  }
  .track-pane .actions button,
  .track-pane .actions button.primary {
    padding: 0.5rem 0.85rem;
    min-height: 2.7rem;
  }
  .columns[aria-pressed='true'],
  .track:hover,
  .no-sub:hover {
    background: var(--tint);
    color: var(--hot);
  }
  .file {
    grid-template-columns: 8ch minmax(0, 1fr) 9ch;
  }
  .track {
    grid-template-columns: 3ch 4ch minmax(0, 1fr) auto;
    grid-gap: 0.8ch;
  }
  .track[aria-pressed='true'] span:first-child,
  .no-sub[aria-pressed='true'] {
    color: var(--hot);
  }
  .track span:nth-child(3) {
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .track small {
    display: block;
    color: var(--soft);
    font-size: 0.92em;
  }
  .track,
  .no-sub,
  .file,
  .online {
    font-size: 0.92em;
  }
  .file span:last-child {
    text-align: right;
  }
  .no-sub {
    grid-template-columns: 1fr;
  }
  .track-pane .eyebrow {
    margin: 1.75rem 0 0.4rem;
  }
  .track-pane p {
    margin: 0.65rem 0;
  }
  .track-pane .pin {
    position: sticky;
    z-index: 2;
    top: 0;
    background: var(--surface);
    padding: 1rem 0;
    margin: 0 0 1rem;
    border-bottom: 1px solid var(--border);
  }
  form {
    display: flex;
    gap: 0.3rem;
    margin: 1.3rem 0;
  }
  form input {
    flex: 1;
    min-width: 0;
  }
  .online {
    grid-template-columns: 1fr auto;
  }
  @media (max-width: 1100px) {
    .numbers input {
      width: 7ch;
    }
    .inspector .split {
      display: block;
      overflow: auto;
    }
    .playlist {
      flex: none;
    }
    .playlist .scroll {
      max-height: 30vh;
      flex: none;
    }
    .inspector .split aside {
      max-height: none;
      overflow: visible;
      margin-top: 1.2rem;
    }
  }
</style>
