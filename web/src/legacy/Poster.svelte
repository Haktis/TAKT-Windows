<script lang="ts">
  import type { Title } from '../lib/types';
  let { title }: { title: Title } = $props();
  let broken = $state('');
</script>

<div class="poster">
  {#if title.poster && broken !== title.poster}
    <img
      alt=""
      draggable="false"
      loading="eager"
      src={'/api/poster?id=' + encodeURIComponent(title.poster)}
      onerror={() => (broken = title.poster || '')}
    />
  {:else}
    <div class="blank" aria-hidden="true">
      <span>[TAKT]</span>
      <svg viewBox="0 0 300 150">
        {#each [-3, -2, -1, 0, 1, 2, 3] as v}
          <path
            d={'M0 ' +
              (72 + v * 5) +
              ' C90 ' +
              (50 + v * 4) +
              ' 100 ' +
              (110 + v * 3) +
              ' 128 72 Q138 ' +
              (24 + v * 6) +
              ' 149 76 T172 75 C188 ' +
              (40 + v * 6) +
              ' 235 ' +
              (110 + v * 3) +
              ' 300 ' +
              (74 + v * 3)}
            fill="none"
            stroke="currentColor"
            stroke-width={v === 0 ? 1.6 : 0.8}
            stroke-dasharray={v % 2 ? '3 4' : ''}
          />
        {/each}
      </svg>
      <strong>{title.name}</strong>
    </div>
  {/if}
</div>

<style>
  .poster {
    width: 100%;
    height: 100%;
    aspect-ratio: 2/3;
    background: var(--raised);
    position: relative;
    overflow: hidden;
  }
  img {
    width: 100%;
    height: 100%;
    display: block;
    object-fit: cover;
  }
  .blank {
    position: absolute;
    inset: 0;
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 7%;
    color: var(--dim);
    border: 1px solid var(--border);
  }
  .blank span {
    font-size: clamp(1rem, 1.5vw, 2.1rem);
    letter-spacing: 0.3em;
    padding-left: 0.3em;
  }
  .blank strong {
    color: var(--soft);
    text-align: center;
    line-height: 1.35;
    max-width: 84%;
    font-weight: 500;
    overflow-wrap: anywhere;
    display: -webkit-box;
    overflow: hidden;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
  }
  svg {
    width: 100%;
  }
</style>
