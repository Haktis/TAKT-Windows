<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { get, post, upload } from '../lib/api';
  import { none, inForm, nativeButton, escapeInput, toError, stamp } from '../lib/types';
  import type { Title, Item, Session, Prefs, Open, Act, SourceSearch } from '../lib/types';
  import { applyTheme, type DesktopTheme } from '../lib/theme';
  import Signal from './Signal.svelte';
  import Label from './Label.svelte';
  import Film from './Film.svelte';
  import Library from './Library.svelte';
  import Popular from './Popular.svelte';
  import Sources from './Sources.svelte';
  import Inspector from './Inspector.svelte';
  import Settings from './Settings.svelte';
  import classicCSS from './style.css?url';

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
  let current = $derived(history[0]);
  let reduced = $derived(lowMotion || prefs.reduced);
  let playing = $derived(!['idle', 'ended'].includes(session.state));
  let base = $derived(!playing && !activeSearch && !detail);
  let home = $derived(page === 'home' && base);
  let large = $derived(home && !current);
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
      if (s.sources && !activeSearch) {
        const t = s.title;
        sources(t, false, t.kind === 'local' ? t.name : '');
      }
      await tick();
      if (focus?.isConnected) focus.focus({ preventScroll: true });
    }
  }
  onMount(() => {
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
  function show(p: Page) {
    if (playing) return;
    clearTimeout(foldTimer);
    closing = false;
    if (p !== page) previous = page;
    page = p;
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
    show(p);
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
    if (nativeButton(e) && !(e.target as HTMLElement)?.closest('header')) return;
    if (e.key === 'Enter' && base && page === 'home' && current) {
      e.preventDefault();
      void open({ history: current.key, next: current.finished && !!current.files?.length });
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

<svelte:window
  onkeydown={key}
  onpaste={paste}
  ondragover={(e) => e.preventDefault()}
  ondrop={drop}
/>
<svelte:head><link rel="stylesheet" href={classicCSS} /></svelte:head>
<div class={['console', { reduced }]} style:--ui-dpi={(prefs.uiScale || 100) / 100}>
  <header>
    <nav aria-label="Primary">
      <button class="brand" disabled={playing} onclick={() => show('home')} aria-label="TAKT home">
        [TAKT]
      </button>
      <button
        class={{ active: page === 'search' }}
        disabled={playing}
        onclick={() => show('search')}
      >
        [SEARCH]
      </button>
      <button
        class={{ active: page === 'popular' }}
        disabled={playing}
        onclick={() => show('popular')}
      >
        [POPULAR NOW]
      </button>
      <button
        class={{ active: page === 'history' }}
        disabled={playing}
        onclick={() => show('history')}
      >
        [HISTORY]
      </button>
    </nav>
    <nav aria-label="Local controls">
      <button aria-label="Projector" onclick={() => location.assign('/?projector')}>[◉]</button>
      <button class="upload" disabled={playing} onclick={() => picker.click()}>
        [OPEN TORRENT]
      </button>
      <button
        class={{ active: page === 'settings' }}
        disabled={playing}
        onclick={() => show('settings')}
      >
        [SETTINGS]
      </button>
    </nav>
    <input
      hidden
      type="file"
      accept=".torrent,application/x-bittorrent"
      bind:this={picker}
      onchange={() => torrent(picker.files?.[0])}
    />
  </header>

  <Signal {home} {large} {mode} {reduced} colors={theme?.colors} />
  {#if large}
    <div class="ident" aria-label="TAKT, 23.976 Hz">
      <h1>[TAKT]</h1>
      <div>23.976 Hz</div>
    </div>
    <button class="launch" onclick={() => show('search')}>Search a title or paste a magnet</button>
  {/if}
  {#if connection || error}
    <div role="alert" class="alert">
      <span>[!] {connection ? 'Connection lost. Reconnecting to TAKT…' : error}</span>
      {#if !connection}<button onclick={() => (error = '')}>[DISMISS]</button>{/if}
    </div>
  {/if}
  <main class={{ closing }} aria-label="Cinema">
    <div class="layer" hidden={!base}>
      {#if page === 'home'}
        {#if current && ready}
          {#key current.key}
            <Film
              title={current.title}
              item={current}
              active={base}
              {open}
              {sources}
              {view}
              {requestLink}
            />
          {/key}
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
            {open}
            {sources}
            {view}
            {requestLink}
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
              {#if session.state === 'failed'}
                <div class="eyebrow">[!] SOURCE UNAVAILABLE</div>
              {:else}
                <div class="eyebrow"><Label name={session.state.toUpperCase()} {reduced} /></div>
              {/if}
              <h1>{session.title.name || session.release || 'Magnet'}</h1>
              <p>
                {session.message}{session.buffer !== undefined ? '   ' + session.buffer + '%' : ''}
              </p>
              {#if session.active}<p>{stamp(session.position)} / {stamp(session.duration)}</p>{/if}
              <div class="actions">
                {#if session.state === 'failed'}<button
                    class="primary"
                    onclick={() => act({ op: 'retry' })}
                  >
                    [RETRY]
                  </button>{/if}
                {#if !session.active}<button onclick={recover}>[SOURCES]</button>{/if}
                <button onclick={() => act({ op: 'cancel' })}>
                  {session.active ? '[STOP]' : '[CANCEL]'}
                </button>
              </div>
            </div>
          </div>
        {/if}
      </div>
    {/if}
  </main>
</div>
