<script lang="ts">
  import { tracePath } from '../lib/trace';
  type Style = 'minimal' | 'ballistic' | 'classic';
  let { choose, reduced }: { choose: (style: Style) => Promise<void>; reduced: boolean } = $props();

  const modes = ['minimal', 'ballistic'] as const;
  const trace = tracePath(542, 360);
  const cuts = Array.from({ length: 89 }, (_, i) => i % 4 === 0);
  const keys: HTMLButtonElement[] = [];
  let busy = $state(false);
  let error = $state('');
  async function pick(style: Style) {
    if (busy) return;
    busy = true;
    try {
      await choose(style);
    } catch (e) {
      error = e instanceof Error ? e.message : 'OFFLINE';
      busy = false;
    }
  }
  function navigate(e: KeyboardEvent) {
    const at = keys.findIndex((b) => b === document.activeElement);
    const step = ['ArrowLeft', 'ArrowUp'].includes(e.key)
      ? -1
      : ['ArrowRight', 'ArrowDown'].includes(e.key)
        ? 1
        : 0;
    if (step) {
      e.preventDefault();
      keys[at < 0 ? (step > 0 ? 0 : 1) : (at + step + 3) % 3].focus();
    }
  }
</script>

<svelte:window onkeydown={navigate} />
<svelte:head><title>TAKT / INTERFACE</title></svelte:head>
<main class={['choice', { reduced }]} aria-label="Choose interface" aria-busy={busy}>
  <h1>TAKT <span>/</span> INTERFACE</h1>
  <div class="pair">
    {#each modes as mode, index}
      <button
        bind:this={keys[index]}
        aria-label={mode === 'minimal' ? 'Minimal' : 'Ballistic'}
        disabled={busy}
        onclick={() => pick(mode)}
      >
        <svg aria-hidden="true" viewBox="-340 -126 680 472" fill="none">
          <defs>
            <radialGradient id={'light-' + index} cy="26%" r="74%">
              <stop stop-color="#81242c" stop-opacity=".21" />
              <stop offset="1" stop-color="#160609" stop-opacity="0" />
            </radialGradient>
            <path id={'beat-' + index} d={trace} />
          </defs>
          <circle cy="542" r="542" fill={'url(#light-' + index + ')'} />
          <g class="scale" stroke="#fd5662">
            {#each cuts as major, i}
              <path
                transform={'rotate(' + (i - 44) * 0.92 + ' 0 542)'}
                d={index ? 'M0 -16 V' + (major ? -41 : -24) : 'M0 -14 V-20'}
                opacity={index && major ? 0.7 : 0.4}
                stroke-width={index && major ? 2 : 1.4}
              />
            {/each}
            {#if index}
              <circle cy="542" r="589" opacity=".39" />
              <circle cy="542" r="595" stroke-dasharray="2 6" opacity=".55" />
              <circle cy="542" r="528" stroke-width="7" stroke-dasharray="1 5" opacity=".39" />
              {#each [-30, -20, -10, 10, 20, 30] as n}
                <text transform={'rotate(' + n + ' 0 542)'} y="-64" fill="#bf7669" stroke="none">
                  {n > 0 ? '+' : ''}{n}
                </text>
              {/each}
            {/if}
          </g>
          <g class="signal" stroke-linejoin="round">
            <use href={'#beat-' + index} stroke="#ff142a" stroke-width="6" class="bloom" />
            <use href={'#beat-' + index} stroke="#ff354c" stroke-width="4" />
            <use href={'#beat-' + index} stroke="#ffe9e1" stroke-width="1.55" />
          </g>
          {#if index}
            <use
              href={'#beat-' + index}
              stroke="#ff4f57"
              transform="translate(-3 5)"
              opacity=".55"
            />
            <use
              href={'#beat-' + index}
              stroke="#ff4f57"
              transform="translate(4 -6)"
              opacity=".38"
            />
          {/if}
          <g stroke="#ec464c">
            {#if index}
              <circle cy="789" r="540" opacity=".55" />
              <circle cy="789" r="528" stroke-width="5" stroke-dasharray="11 13" opacity=".66" />
              <circle cy="789" r="569" stroke-width="8" stroke-dasharray="1.1 6" opacity=".52" />
              <path d="M0 206 V239" stroke="#ffe1d8" stroke-width="2" />
            {/if}
            <path
              d="M-94 297 L-98 277 L-76 273 M94 297 L98 277 L76 273"
              stroke="#ffb5a7"
              stroke-width="2.3"
            />
          </g>
          <path class="play" d="M-9 274 L12 287 L-9 300Z" fill="#ffb49e" />
        </svg>
        <span class="name">{mode}</span>
      </button>
    {/each}
  </div>
  <button
    class="classic"
    bind:this={keys[2]}
    aria-label="Classic"
    disabled={busy}
    onclick={() => pick('classic')}
  >
    [ CLASSIC ]
  </button>
  {#if error}<output>{error}</output>{/if}
</main>

<style>
  @font-face {
    font-family: choiceTitle;
    src: url(/fonts/oranienbaum-latin-400-normal.woff2);
  }
  @font-face {
    font-family: choiceType;
    src: url(/fonts/pt-mono-latin-400-normal.woff2);
  }
  .choice {
    position: fixed;
    inset: 0;
    background: radial-gradient(ellipse at center, #170b0d 0%, #090809 53%, #050405);
    display: grid;
    grid-template-rows: 1fr auto 1fr;
    justify-items: center;
    font:
      clamp(12px, 1.8vmin, 22px) choiceType,
      monospace;
    color: #d7aaa2;
    text-align: center;
  }
  .choice::after {
    content: '';
    pointer-events: none;
    position: absolute;
    inset: 0;
    background: repeating-linear-gradient(0deg, #05000515 0 1px, transparent 1px 3px);
  }
  h1 {
    font: inherit;
    margin: auto;
    letter-spacing: 0.29em;
  }
  h1 span {
    color: #eb6354;
    margin: 0 0.45em;
  }
  .pair {
    display: flex;
    width: min(100vw, 174vh);
  }
  button {
    position: relative;
    transform: none;
    cursor: pointer;
    font: inherit;
    color: inherit;
    text-transform: uppercase;
    width: 50%;
    display: grid;
    place-items: center;
  }
  svg {
    display: block;
    width: 100%;
    pointer-events: none;
    overflow: hidden;
    mask-image:
      radial-gradient(ellipse 52% 68% at 50% 46%, black 57%, transparent 99%),
      linear-gradient(black 88%, transparent);
    mask-composite: intersect;
  }
  text {
    text-anchor: middle;
    font:
      16px choiceType,
      monospace;
  }
  .bloom {
    filter: blur(7px);
  }
  .play {
    filter: drop-shadow(0 0 9px #ff382a);
  }
  .signal {
    animation: beat 2.4s ease-in-out infinite;
  }
  .scale,
  .play,
  svg,
  .name {
    transition:
      transform 0.48s cubic-bezier(0.15, 0.83, 0.21, 1),
      opacity 0.36s,
      text-shadow 0.34s;
  }
  .scale {
    transform-origin: 0 542px;
  }
  .name {
    position: absolute;
    top: 55%;
    transform: translateY(-50%);
    font:
      400 min(4.2vw, 7.3vh) choiceTitle,
      serif;
    letter-spacing: 0.15em;
    padding-left: 0.15em;
    color: #f0dfda;
    text-shadow:
      0 0 0.34em #fc624d69,
      0 0 0.065em #f88669;
  }
  .classic {
    align-self: center;
    width: auto;
    padding: 1.2em;
    letter-spacing: 0.18em;
  }
  button:is(:hover, :focus-visible) {
    outline: none;
    color: #fff4ea;
    text-shadow: 0 0 9px #fe5149;
  }
  button:is(:hover, :focus-visible) .name {
    color: white;
    text-shadow:
      0 0 0.46em #ff4c3f,
      0 0 0.08em #ffa398;
  }
  button:is(:hover, :focus-visible) .scale {
    transform: rotate(5deg);
  }
  button:is(:hover, :focus-visible) svg {
    transform: scale(1.05);
  }
  .pair:has(:hover, :focus-visible) button:not(:hover, :focus-visible) {
    opacity: 0.64;
  }
  output {
    position: absolute;
    bottom: 1em;
  }
  @keyframes beat {
    0%,
    32%,
    100% {
      opacity: 0.76;
    }
    14%,
    23% {
      opacity: 1;
    }
    19% {
      opacity: 0.82;
    }
  }
  @media (max-aspect-ratio: 1/1) {
    .pair {
      flex-direction: column;
      width: min(97vw, 58vh);
    }
    button {
      width: 100%;
    }
    .name {
      font-size: min(7.5vw, 4.6vh);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .choice * {
      animation: none;
      transition: none;
    }
  }
  .reduced * {
    animation: none;
    transition: none;
  }
</style>
