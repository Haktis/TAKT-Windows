<script lang="ts">
  import Icon from './Icon.svelte';
  import { onMount, untrack } from 'svelte';
  import type { Status, Prefs } from './types';
  import { get, post } from './api';
  import Routes from './Routes.svelte';
  import { toError, size } from './types';
  let {
    prefs,
    back,
    save,
    themeName
  }: { prefs: Prefs; back: () => void; save: (v: Prefs) => void; themeName: string } = $props();
  let p = $state<Prefs>(untrack(() => ({ ...prefs }))),
    status = $state<Status>();
  let routing = $state(false);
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
      <Icon name="back" />Back
    </button>
    <h2>{routing ? 'Network' : 'Settings'}</h2>
    {#if routing}
      <button class="end" onclick={services}>Refresh</button>
    {:else}
      {#if status?.network}<button class="secondary" onclick={() => (routing = true)}>
          <Icon name="network" />Network
        </button>{/if}
      <button class="primary end" onclick={submit}>
        <Icon name="done" />{done ? 'Saved' : 'Save'}
      </button>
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
      <div class="eyebrow"><Icon name="layers" />Sources</div>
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
      <div class="row switches">
        <button
          type="button"
          aria-pressed={p.wide}
          onclick={() => {
            p.wide = !p.wide;
            done = false;
          }}
        >
          <span class="switch"></span> Prefer ultrawide
        </button>
        <button
          type="button"
          aria-pressed={p.packs}
          onclick={() => {
            p.packs = !p.packs;
            done = false;
          }}
        >
          <span class="switch"></span> Prefer season packs
        </button>
      </div>
      <div class="eyebrow"><Icon name="play" />Playback</div>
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
          <span class="switch"></span> Play next episode
        </button>
        <button
          type="button"
          aria-pressed={p.reduced}
          onclick={() => {
            p.reduced = !p.reduced;
            done = false;
          }}
        >
          <span class="switch"></span> Reduced motion
        </button>
      </div>
    </form>
    <aside>
      <div class="eyebrow"><Icon name="pulse" />Services</div>
      {#if status}
        <dl class="facts">
          <dt>Theme</dt>
          <dd class="palette"><span aria-hidden="true"></span>{themeName}</dd>
          <dt>mpv</dt>
          <dd class={['status', { online: status.mpv }]}>{status.mpv ? 'Ready' : 'Missing'}</dd>
          <dt>ffprobe</dt>
          <dd class={['status', { online: status.probe }]}>{status.probe ? 'Ready' : 'Missing'}</dd>
          <dt>Engine</dt>
          <dd class={['status', { online: status.engine }]}>
            {status.engine ? 'TorrServer  ·  ' + size(status.cache) : 'Offline'}
          </dd>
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
          <a href={status.jackett} target="_blank" rel="noreferrer">Open Jackett</a>
          <button onclick={services}><Icon name="refresh" />Check</button>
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
              Proxy Jackett
            </a><button onclick={() => (routing = true)}>Edit routes</button>
          </div>
        {/if}
        {#if status.indexers?.length}<details>
            <summary>Configured indexers</summary>
            <p class="muted">{status.indexers.map((v) => v.name).join(' · ')}</p>
          </details>{/if}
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
    grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr);
    gap: clamp(2rem, 6vw, 8rem);
  }
  form {
    overflow: auto;
    padding: 1.6rem 2rem 1rem 0.1rem;
  }
  aside {
    background: var(--surface);
    padding: 1.7rem 2rem;
    border-radius: 0.7rem;
    align-self: start;
    max-height: 100%;
  }
  .facts {
    gap: 0.76rem 2rem;
  }
  .facts dd {
    font-weight: 650;
  }
  .status::before {
    content: '';
    display: inline-block;
    width: 0.55em;
    height: 0.55em;
    border-radius: 50%;
    background: var(--muted);
    margin-right: 0.65em;
  }
  .online::before {
    background: var(--hot);
  }
  .switch {
    display: inline-block;
    width: 2.35em;
    padding: 0.2em;
    background: var(--line);
    border-radius: 1em;
  }
  .switch::before {
    content: '';
    display: block;
    width: 0.97em;
    height: 0.97em;
    border-radius: 50%;
    background: var(--text);
    transition: transform 0.15s ease;
  }
  [aria-pressed='true'] .switch {
    background: var(--hot);
  }
  [aria-pressed='true'] .switch::before {
    background: var(--base);
    transform: translateX(100%);
  }
  summary {
    cursor: pointer;
    color: var(--hot);
  }
  details {
    margin: 1rem 0;
  }
  .eyebrow {
    margin-bottom: 1.45rem;
  }
  @media (max-width: 600px) {
    aside {
      padding: 1.2rem;
    }
    .toolbar {
      gap: 0.5rem;
    }
    .toolbar button.secondary,
    .toolbar button.primary {
      padding-inline: 0.7rem;
    }
    .toolbar h2 {
      order: -1;
      width: 100%;
    }
  }
  input,
  select {
    width: 100%;
  }
  label {
    display: grid;
    grid-template-columns: minmax(9rem, 1fr) minmax(0, 1.65fr);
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
    margin-top: 0.9rem;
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
  @media (min-width: 941px) and (max-height: 900px) {
    form {
      padding-block: 0.65rem;
    }
    .eyebrow {
      margin-bottom: 0.85rem;
    }
    label {
      margin-bottom: 0.56rem;
    }
    input,
    select {
      padding-block: 0.45rem;
    }
    .switches {
      margin: 0.5rem 0 1.3rem;
    }
  }
  @media (max-width: 940px) {
    .settings {
      display: block;
      overflow: auto;
    }
    form {
      padding-right: 0;
    }
    .settings aside {
      margin-top: 1rem;
      max-height: none;
    }
  }
</style>
