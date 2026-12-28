<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { get, post, upload } from '../lib/api';
  import { none, inForm, nativeButton, escapeInput, toError, stamp } from '../lib/types';
  import type { Title, Item, Session, Prefs, Open, Act, SourceSearch } from '../lib/types';
  import { applyTheme, type DesktopTheme } from '../lib/theme';
  import Home from '../lib/Home.svelte';
  import Wordmark from '../lib/Wordmark.svelte';
  import Icon from '../lib/Icon.svelte';
  import Signal from '../lib/Signal.svelte';
  import Poster from '../lib/Poster.svelte';
  import Label from '../lib/Label.svelte';
  import Film from '../lib/Film.svelte';
  import Library from '../lib/Library.svelte';
  import Popular from '../lib/Popular.svelte';
  import Sources from '../lib/Sources.svelte';
  import Inspector from '../lib/Inspector.svelte';
  import Settings from '../lib/Settings.svelte';
  import advancedCSS from './style.css?url';

  type Page = 'home' | 'search' | 'popular' | 'history' | 'settings';
  let page = $state<Page>('home'),
    previous = $state<Page>('home');
  let theme = $state.raw<DesktopTheme>();
  let session = $state<Session>({
    id: '',
    state: 'idle',
    revision: -1,
    title: none,
    position: 0,
    duration: 0,
    message: '',
    active: false,
    finished: false
  });
  let history = $state<Item[]>([]),
    picks = $state<Title[]>([]);
  let detail = $state<Title>(),
    activeSearch = $state<SourceSearch>(),
    linking = $state<Item>();
  let error = $state(''),
    connection = $state(false),
    loading = $state(false),
    ready = $state(false);
  let searching = $state(false),
    closing = $state(false),
    lowMotion = $state(false);
  let prefs = $state<Prefs>({
    audio: '',
    dub: '',
    sub: '',
    group: '',
    resolution: '',
    packs: true,
    wide: true,
    autoplay: true,
    language: 'en',
    compressor: 'Off',
    scale: 'Fit',
    reduced: false
  });
  let library = $state<ReturnType<typeof Library>>(),
    picker: HTMLInputElement;
  let focus: HTMLElement | null = null,
    foldTimer = 0,
    events: EventSource;
  let lobby = $state<ReturnType<typeof Home>>();
  let shortlist = $state(false);
  let reduced = $derived(lowMotion || prefs.reduced);
  let playing = $derived(!['idle', 'ended'].includes(session.state));
  let base = $derived(!playing && !activeSearch && !detail);
  let home = $derived(page === 'home' && base);

  let mode = $derived(
    session.active
      ? 'sleep'
      : session.checking
        ? 'resolving'
        : playing
          ? session.state
          : searching || loading
            ? 'resolving'
            : 'idle'
  );
  function report(e: unknown) {
    error = toError(e);
  }
  async function refresh() {
    try {
      history = await get<Item[]>('history');
    } catch (e) {
      report(e);
    }
  }
  async function accept(s: Session, force = false) {
    if (!force && s.revision <= session.revision) return;
    const wasPlaying = playing;
    session = s;
    if (s.state === 'ended' || ((wasPlaying || s.history) && s.state === 'idle')) {
      await refresh();
      if (session.id !== s.id) return;
      if (s.state === 'ended') lobby?.reset();
      if (s.sources && !activeSearch) {
        const t = s.title;
        sources(t, false, t.kind === 'local' ? t.name : '');
      }
      await tick();
      if (focus?.isConnected) focus.focus({ preventScroll: true });
    }
  }
  onMount(() => {
    const requested = new URLSearchParams(location.search).get('advanced');
    if (requested === 'settings' || requested === 'history' || requested === 'search') page = requested;
    if (requested === 'sources' || requested === 'film') {
      try {
        const stored = sessionStorage.getItem('takt.selection');
        sessionStorage.removeItem('takt.selection');
        const selected: SourceSearch | null = stored ? JSON.parse(stored) : null;
        if (selected?.title) {
          if (requested === 'sources') sources(selected.title, false, selected.query);
          else view(selected.title);
        }
      } catch {}
    }
    const mq = matchMedia('(prefers-reduced-motion: reduce)');
    const change = () => (lowMotion = mq.matches);
    change();
    mq.addEventListener('change', change);
    try {
      picks = JSON.parse(sessionStorage.getItem('takt.picks') || '[]');
    } catch {}
    void refresh().then(() => (ready = true));
    get<Prefs>('preferences')
      .then((v) => (prefs = v))
      .catch(report);
    events = new EventSource('/api/events');
    let fresh = true;
    events.onopen = () => {
      connection = false;
      fresh = true;
    };
    events.addEventListener('theme', (event) => {
      const next = JSON.parse(event.data) as DesktopTheme;
      applyTheme(next);
      theme = next;
    });
    events.onmessage = (e) => {
      void accept(JSON.parse(e.data), fresh);
      fresh = false;
    };
    events.onerror = () => (connection = true);
    return () => {
      events.close();
      mq.removeEventListener('change', change);
      clearTimeout(foldTimer);
    };
  });
  async function act(a: Act) {
    try {
      error = '';
      await accept(await post<Session>('action', { id: session.id, ...a }));
    } catch (e) {
      report(e);
    }
  }
  async function open(req: Open) {
    if (loading) return;
    focus = document.activeElement as HTMLElement;
    loading = true;
    error = '';
    try {
      await accept(await post<Session>('open', req));
    } catch (e) {
      report(e);
    } finally {
      loading = false;
    }
  }
  async function torrent(file?: File) {
    if (!file) return;
    if (!file.name.toLowerCase().endsWith('.torrent')) {
      error = 'Open a video release before importing subtitles.';
      return;
    }
    error = '';
    loading = true;
    try {
      await accept(await upload<Session>(file));
    } catch (e) {
      report(e);
    } finally {
      loading = false;
      picker.value = '';
    }
  }
  function show(p: Page, picksOnly = false) {
    if (playing) return;
    clearTimeout(foldTimer);
    closing = false;
    if (p !== page) previous = page;
    page = p;
    if (p === 'home') lobby?.reset();
    if (p === 'popular') shortlist = picksOnly;
    detail = undefined;
    activeSearch = undefined;
    error = '';
    linking = undefined;
    searching = false;
    if (page === 'search') void tick().then(() => library?.focusInput());
    else if (document.activeElement?.closest('header'))
      (document.activeElement as HTMLElement).blur();
    if (page === 'history' || page === 'home') void refresh();
  }
  function dismiss() {
    if (loading) return;
    error = '';
    closing = false;
    if (playing) {
      void act({ op: 'cancel' });
      return;
    }
    if (activeSearch) {
      activeSearch = undefined;
      searching = false;
      return;
    }
    if (detail) {
      detail = undefined;
      return;
    }
    const p = page === 'settings' ? previous : 'home';
    show(p, p === 'popular' && shortlist);
  }
  function back() {
    if (closing || loading) return;
    if (error) {
      error = '';
      return;
    }
    if (reduced || playing || detail || activeSearch) {
      dismiss();
      return;
    }
    closing = true;
    foldTimer = window.setTimeout(dismiss, 116);
  }
  function sources(t: Title, auto = false, query = '') {
    clearTimeout(foldTimer);
    closing = false;
    activeSearch = { title: t, auto, query };
    error = '';
    searching = false;
  }
  function view(t: Title) {
    error = '';
    detail = t;
  }
  function magnet(s: string) {
    void open({ magnet: s.trim() });
  }
  function togglePick(t: Title) {
    picks = picks.some((p) => p.id === t.id) ? picks.filter((p) => p.id !== t.id) : [...picks, t];
    try {
      sessionStorage.setItem('takt.picks', JSON.stringify(picks));
    } catch {}
  }
  async function link(t: Title) {
    if (!linking) return;
    try {
      await post('link', { key: linking.key, title: t });
      show('history');
    } catch (e) {
      report(e);
    }
  }
  function requestLink(item: Item) {
    show('search');
    linking = item;
  }
  function recover() {
    if (!activeSearch) {
      const t = session.title;
      if (t.name) sources(t, false, t.kind === 'local' ? t.name : '');
      else {
        page = 'search';
        detail = undefined;
      }
    }
    void act({ op: 'cancel' });
  }
  function key(e: KeyboardEvent) {
    if (escapeInput(e)) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      if (error || playing || detail || activeSearch || page !== 'home') back();
      return;
    }
    if (inForm(e) || playing || loading) return;
    if (nativeButton(e)) return;
    if (e.key === '/' && !activeSearch && page !== 'settings') {
      e.preventDefault();
      show('search');
      return;
    }
    if (e.key === 'Enter' && base && page === 'home' && history.length) {
      e.preventDefault();
      lobby?.resume();
      return;
    }
    if (e.key.length === 1 && e.key !== ' ' && !activeSearch && page !== 'settings') {
      e.preventDefault();
      if (page !== 'search' || detail) show('search');
      void tick().then(() => library?.type(e.key));
    }
  }
  function paste(e: ClipboardEvent) {
    if (playing || page === 'settings') return;
    const raw = e.clipboardData?.getData('text')?.trim() || '';
    if (/^magnet:\?/i.test(raw)) {
      e.preventDefault();
      magnet(raw);
    } else if (raw && !(e.target as HTMLElement)?.matches?.('input,textarea')) {
      e.preventDefault();
      show('search');
      void tick().then(() => library?.type(raw));
    }
  }
  function drop(e: DragEvent) {
    e.preventDefault();
    if (playing) return;
    const f = e.dataTransfer?.files[0];
    if (f) void torrent(f);
    else {
      const raw =
        e.dataTransfer
          ?.getData('text/uri-list')
          ?.split(/\r?\n/)
          .find((v) => /^magnet:\?/i.test(v)) || e.dataTransfer?.getData('text/plain')?.trim();
      if (raw && /^magnet:\?/i.test(raw)) magnet(raw);
    }
  }
</script>
<svelte:head><link rel="stylesheet" href={advancedCSS} /></svelte:head>

<svelte:window
  onkeydown={key}
  onpaste={paste}
  ondragover={(e) => e.preventDefault()}
  ondrop={drop}
/>
<div class={['console', { reduced }]}>
  <header>
    <a href="/" data-sveltekit-reload aria-label="Return to projector" style="color:#ffc380;font-size:1.6em">‹</a>
    <button class="brand" disabled={playing} onclick={() => show('home')} aria-label="TAKT home">
      <Wordmark />
    </button>
    <nav aria-label="Primary">
      <button class={{ active: page === 'home' }} disabled={playing} onclick={() => show('home')}>
        <Icon name="home" />Home
      </button>
      <button
        class={{ active: page === 'popular' && !shortlist }}
        disabled={playing}
        onclick={() => show('popular')}
      >
        <Icon name="discover" />Popular
      </button>
      <button
        class={{ active: page === 'history' }}
        disabled={playing}
        onclick={() => show('history')}
      >
        <Icon name="history" />History
      </button>
      <button
        class={{ active: page === 'popular' && shortlist }}
        disabled={playing}
        onclick={() => show('popular', true)}
      >
        <Icon name="bookmark" />Picks{#if picks.length}<span>{picks.length}</span>{/if}
      </button>
    </nav>
    <div class="utilities">
      {#if page !== 'search' || !base}<button
          class="finder"
          aria-label="Search titles"
          disabled={playing}
          onclick={() => show('search')}
        >
          <Icon name="search" /><span>Search or paste a magnet</span><kbd>/</kbd>
        </button>{/if}
      <button
        class="upload"
        aria-label="Open torrent"
        title="Open torrent"
        disabled={playing}
        onclick={() => picker.click()}
      >
        <Icon name="folder" /><span>Open torrent</span>
      </button>
      <button
        class={['gear', { active: page === 'settings' }]}
        aria-label="Settings"
        title="Settings"
        disabled={playing}
        onclick={() => show('settings')}
      >
        <Icon name="settings" />
      </button>
    </div>
    <input
      hidden
      type="file"
      accept=".torrent,application/x-bittorrent"
      bind:this={picker}
      onchange={() => torrent(picker.files?.[0])}
    />
  </header>

  {#if connection || error}
    <div role="alert" class="alert">
      <span>[!] {connection ? 'Connection lost. Reconnecting to TAKT…' : error}</span>
      {#if !connection}<button onclick={() => (error = '')}>Dismiss</button>{/if}
    </div>
  {/if}
  <main class={{ closing }} aria-label="Cinema">
    <div class={['layer', { front: page === 'home' }]} hidden={!base}>
      {#if page === 'home'}
        {#if ready}
          <Home
            bind:this={lobby}
            {history}
            active={home}
            {theme}
            {reduced}
            {open}
            {sources}
            {view}
            {requestLink}
            search={() => show('search')}
            discover={() => show('popular')}
            all={() => show('history')}
          />
        {/if}
      {:else if page === 'search' || page === 'history'}
        {#key page}
          <Library
            bind:this={library}
            active={base}
            {history}
            search={page === 'search'}
            {view}
            {open}
            {requestLink}
            {sources}
            {magnet}
            {linking}
            {reduced}
            {back}
            busy={(b) => (searching = b)}
            browse={() => picker.click()}
          />
        {/key}
      {:else if page === 'popular'}
        <Popular
          bind:shortlist
          active={base}
          {picks}
          {togglePick}
          {view}
          {sources}
          {reduced}
          busy={(b) => (searching = b)}
        />
      {:else if page === 'settings'}
        <Settings
          themeName={theme?.name ?? 'Velvet'}
          {prefs}
          {back}
          save={(p) => {
            prefs = p;
          }}
        />
      {/if}
    </div>
    {#if detail}
      <div class="layer" hidden={!!activeSearch || playing}>
        {#key detail.id}
          <Film
            title={detail}
            active={!activeSearch && !playing}
            {sources}
            {togglePick}
            picked={picks.some((p) => p.id === detail?.id)}
            {linking}
            {link}
            {back}
            {reduced}
          />
        {/key}
      </div>
    {/if}
    {#if activeSearch}
      <div class="layer" hidden={playing}>
        {#key activeSearch}
          <Sources
            {prefs}
            request={activeSearch}
            active={!playing}
            busy={(b) => (searching = b)}
            {open}
            {back}
            {reduced}
          />
        {/key}
      </div>
    {/if}
    {#if playing}
      <div class="layer">
        {#if session.state === 'awaiting selection'}
          {#key session.id}
            <Inspector {session} {act} {back} {reduced} />
          {/key}
        {:else}
          <div class="session">
            <div class="session-typography">
              {#if session.title.poster}<div class="session-art">
                  <Poster title={session.title} />
                </div>{/if}
              {#if session.state === 'failed'}
                <div class="eyebrow"><Icon name="info" />Source unavailable</div>
              {:else}
                <div class="eyebrow"><Label name={session.state.toUpperCase()} {reduced} /></div>
              {/if}
              <h1>{session.title.name || session.release || 'Magnet'}</h1>
              <p>
                {session.message}{session.buffer !== undefined ? '   ' + session.buffer + '%' : ''}
              </p>
              {#if session.active}<p>{stamp(session.position)} / {stamp(session.duration)}</p>{/if}
              {#if session.active || session.buffer !== undefined}
                <div class="progress">
                  <div
                    style:width={Math.min(
                      100,
                      session.active && session.duration
                        ? (100 * session.position) / session.duration
                        : session.buffer || 0
                    ) + '%'}
                  ></div>
                </div>
              {/if}
              <div class="actions">
                {#if session.state === 'failed'}<button
                    class="primary"
                    onclick={() => act({ op: 'retry' })}
                  >
                    <Icon name="refresh" />Retry
                  </button>{/if}
                {#if !session.active}<button onclick={recover}>
                    <Icon name="layers" />Sources
                  </button>{/if}
                <button onclick={() => act({ op: 'cancel' })}>
                  <Icon name={session.active ? 'stop' : 'close'} />{session.active
                    ? 'Stop'
                    : 'Cancel'}
                </button>
              </div>
            </div>
          </div>
        {/if}
      </div>
    {/if}
  </main>
  <footer>
    <Signal {home} {mode} {reduced} colors={theme?.colors} />
    <span>23.976 Hz</span>
    <div class="keys">
      {#if playing}
        {#if session.state === 'awaiting selection'}<span>
            <kbd>↑</kbd><kbd>↓</kbd> Select file
          </span>{/if}
        <span><kbd>Esc</kbd> {session.active ? 'Stop' : 'Cancel'}</span>
      {:else if activeSearch}
        <span><kbd>/</kbd> Filter</span><span><kbd>↑</kbd><kbd>↓</kbd> Select</span>
        <span><kbd>Enter</kbd> Inspect</span><span><kbd>Space</kbd> Play</span>
      {:else if detail}
        <span><kbd>Enter</kbd> {linking ? 'Link' : 'Play'}</span>
        {#if !linking}<span><kbd>Space</kbd> Pick</span>{/if}
      {:else if page === 'home'}
        {#if history.length > 1}<span><kbd>←</kbd><kbd>→</kbd> Browse</span>{/if}
        {#if history.length}<span><kbd>Enter</kbd> Continue</span>{/if}
        <span><kbd>/</kbd> Search</span>
      {:else if page === 'popular'}
        <span><kbd>←</kbd><kbd>→</kbd> Browse</span><span><kbd>Space</kbd> Pick</span><span>
          <kbd>Enter</kbd> Details
        </span>
      {:else if page !== 'settings'}
        <span><kbd>↑</kbd><kbd>↓</kbd> Select</span><span><kbd>Enter</kbd> Open</span>
      {/if}
      {#if !home && !playing}<span><kbd>Esc</kbd> Back</span>{/if}
    </div>
  </footer>
</div>
