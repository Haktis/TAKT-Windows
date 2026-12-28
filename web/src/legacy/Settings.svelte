<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import type { Status, Prefs } from '../lib/types';
  import { get, post } from '../lib/api';
  import Routes from './Routes.svelte';
  import { toError, size } from '../lib/types';
  let {
    prefs,
    back,
    save,
    themeName
  }: { prefs: Prefs; back: () => void; save: (v: Prefs) => void; themeName: string } = $props();
  let p = $state<Prefs>(untrack(() => ({ ...prefs }))),
    status = $state<Status>();
  let routing = $state(false);
  let portable = $state(false);
  let error = $state(''),
    done = $state(false);
  async function services() {
    try {
      error = '';
      status = await get<Status>('status');
    } catch (e) {
      error = toError(e);
    }
  }
  async function submit() {
    error = '';
    try {
      const data = await post<Prefs>('preferences', { id: '', prefs: p });
      save(data);
      done = true;
    } catch (e) {
      error = toError(e);
    }
  }
  onMount(() => {
    void services();
    void get<{ portable: boolean }>('portable')
      .then((v) => (portable = v.portable))
      .catch(() => {});
  });
</script>

<section class="workspace picker">
  <div class="toolbar">
    <button
      onclick={() => {
        if (routing) routing = false;
        else back();
      }}
    >
      [BACK]
    </button>
    <h2>{routing ? 'Network' : 'Settings'}</h2>
    {#if routing}
      <button class="end" onclick={services}>[REFRESH]</button>
    {:else}
      {#if status?.network}<button onclick={() => (routing = true)}>[NETWORK]</button>{/if}
      {#if portable}<a href="/?view=proxy" data-sveltekit-reload>[PROXY]</a>{/if}
      <button class="primary end" onclick={submit}>{done ? '[SAVED]' : '[SAVE]'}</button>
    {/if}
  </div>
  {#if error}<p class="problem">[!] {error}</p>{/if}
  {#if routing && status?.network}
    {#key status}
      <Routes
        refresh={services}
        network={status.network}
        jackett={status.jackett}
        entries={status.indexers || []}
        updated={(v) => {
          const item = status?.indexers?.find((i) => i.id === v.id);
          if (item) Object.assign(item, v);
        }}
        close={() => (routing = false)}
      />
    {/key}
  {/if}
  <div class="split settings" hidden={routing}>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
      oninput={() => (done = false)}
    >
      <div class="eyebrow">[SOURCES]</div>
      <label>
        Audio language <input
          bind:value={p.audio}
          placeholder="Auto · jpn, rus, eng"
          maxlength="64"
        />
      </label>
      <label>
        Dub / studio <input bind:value={p.dub} placeholder="Any studio" maxlength="128" />
      </label>
      <label>
        Subtitle language <input
          bind:value={p.sub}
          placeholder="Auto · rus, eng, off"
          maxlength="64"
        />
      </label>
      <label>
        Release group <input bind:value={p.group} placeholder="Any group" maxlength="128" />
      </label>
      <label>
        Resolution <select bind:value={p.resolution}>
          <option value="">Highest available</option><option value="2160">2160p</option><option
            value="1080"
          >
            1080p
          </option><option value="720">720p</option>
        </select>
      </label>
      <label>
        Projector UI mode
        <select bind:value={p.uiMode} onchange={() => (done = false)}>
          <option value="ballistic">Ballistic</option>
          <option value="minimal">Minimal</option>
        </select>
      </label>
      <label>
        DPI scale
        <select bind:value={p.uiScale} onchange={() => (done = false)}>
          {#each Array.from({ length: 11 }, (_, i) => 60 + i * 5) as scale}
            <option value={scale}>{scale}%</option>
          {/each}
        </select>
      </label>
      <div class="row switches">
        <button
          type="button"
          aria-pressed={p.wide}
          onclick={() => {
            p.wide = !p.wide;
            done = false;
          }}
        >
          {p.wide ? '[x]' : '[ ]'} Prefer ultrawide
        </button>
        <button
          type="button"
          aria-pressed={p.packs}
          onclick={() => {
            p.packs = !p.packs;
            done = false;
          }}
        >
          {p.packs ? '[x]' : '[ ]'} Prefer season packs
        </button>
      </div>
      <div class="eyebrow">[PLAYBACK]</div>
      <label>
        Picture <select bind:value={p.scale}>
          <option>Fit</option><option>Trim</option><option>Fill</option>
        </select>
      </label>
      <label>
        Compressor <select bind:value={p.compressor}>
          <option>Off</option><option>Gentle</option><option>Night</option>
        </select>
      </label>
      <label>
        TMDB language <select bind:value={p.language}>
          <option value="en">English</option><option value="ru">Русский</option>
        </select>
      </label>
      <div class="row switches">
        <button
          type="button"
          aria-pressed={p.autoplay}
          onclick={() => {
            p.autoplay = !p.autoplay;
            done = false;
          }}
        >
          {p.autoplay ? '[x]' : '[ ]'} Play next episode
        </button>
        <button
          type="button"
          aria-pressed={p.reduced}
          onclick={() => {
            p.reduced = !p.reduced;
            done = false;
          }}
        >
          {p.reduced ? '[x]' : '[ ]'} Reduced motion
        </button>
      </div>
    </form>
    <aside>
      <div class="eyebrow">[SERVICES]</div>
      {#if status}
        <dl class="facts">
          <dt>Theme</dt>
          <dd class="palette"><span aria-hidden="true"></span>{themeName}</dd>
          <dt>mpv</dt>
          <dd>{status.mpv ? 'Ready' : 'Missing'}</dd>
          <dt>ffprobe</dt>
          <dd>{status.probe ? 'Ready' : 'Missing'}</dd>
          <dt>Engine</dt>
          <dd>{status.engine ? 'TorrServer  ·  ' + size(status.cache) : 'Offline'}</dd>
          <dt>Catalogue</dt>
          <dd>
            {status.catalog === 'tmdb'
              ? 'TMDB'
              : status.catalog === 'cinemeta'
                ? 'Cinemeta'
                : 'Off'}
          </dd>
          <dt>Subtitles</dt>
          <dd>
            {status.subProvider === 'opensubtitles'
              ? 'OpenSubtitles API + import'
              : status.subProvider === 'stremio'
                ? 'OpenSubtitles v3 via Stremio + import'
                : 'Local import'}
          </dd>
          {#if status.network}
            <dt>Playback</dt>
            <dd>
              {status.network.engine === 'direct'
                ? 'Direct'
                : status.network.engine === 'system'
                  ? 'System route'
                  : 'Direct route unavailable'}
            </dd>
          {/if}
          <dt>Jackett</dt>
          <dd>{status.jackettIssue || (status.indexers || []).length + ' configured'}</dd>
        </dl>
        <div class="row">
          <a href={status.jackett} target="_blank" rel="noreferrer">[OPEN JACKETT]</a>
          <button onclick={services}>[CHECK]</button>
        </div>
        <p class="muted accounts">
          Add tracker logins in Jackett under <strong>Add indexer</strong>.
          {#if status.network?.ruWeb}
            Manage the separate RuTracker.org browser session in Network.
          {:else if status.indexers?.some((v) => v.id === 'rutracker-ru') && !status.indexers.some((v) => v.id === 'rutracker')}
            Select <strong>RuTracker.org</strong> for your account. RuTracker.RU is a separate site.
          {/if}
        </p>
        {#if status.network?.proxyJackett}
          <div class="row">
            <a href={status.network.proxyJackett} target="_blank" rel="noreferrer">
              [PROXY JACKETT]
            </a><button onclick={() => (routing = true)}>[EDIT ROUTES]</button>
          </div>
        {/if}
        <p class="muted">{status.indexers?.map((v) => v.name).join(' · ') || ''}</p>
        <p class="muted">Provider keys stay in the local configuration file.</p>
        {#if status.catalog === 'tmdb'}<p class="muted">
            This product uses the TMDB API but is not endorsed or certified by TMDB.
          </p>{/if}
      {:else}<p>Checking local services…</p>{/if}
    </aside>
  </div>
</section>

<style>
  .settings {
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
  }
  form {
    overflow: auto;
    padding-right: 2rem;
  }
  label {
    display: grid;
    grid-template-columns: minmax(10rem, 1fr) minmax(0, 1.3fr);
    gap: 1rem;
    align-items: center;
    margin-bottom: 0.75rem;
  }
  .switches {
    margin: 1.25rem 0 2.5rem;
    font-size: 0.95em;
  }
  .switches button {
    letter-spacing: normal;
    color: var(--soft);
    text-align: left;
  }
  .switches button[aria-pressed='true'] {
    color: var(--hot);
  }
  aside p {
    line-height: 1.75;
    margin-top: 2rem;
    overflow-wrap: anywhere;
  }
  .palette {
    display: flex;
    align-items: center;
    gap: 0.8em;
  }
  .palette span {
    display: block;
    flex: none;
    width: 3.6em;
    height: 0.84em;
    border: 1px solid var(--border);
    background: linear-gradient(
      to right,
      var(--base) 25%,
      var(--panel) 25% 50%,
      var(--accent) 50% 75%,
      var(--hot) 75%
    );
  }
  .accounts {
    margin-top: 0.8rem;
  }
  .accounts strong {
    color: var(--text);
    font-weight: 560;
  }
  @media (max-width: 940px) {
    .settings {
      display: block;
      overflow: auto;
    }
    form {
      padding-right: 0;
    }
    aside {
      margin-top: 2.5rem;
    }
  }
</style>
