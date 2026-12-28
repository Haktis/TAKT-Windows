<script lang="ts">
  import type { Title } from './types';
  let { title }: { title: Title } = $props();
  let broken = $state('');
  // Generate a unique print for a local file or an unavailable poster.
  let seed = $derived(
    [...(title.id + title.name)].reduce((s, c) => (s * 31 + c.charCodeAt(0)) >>> 0, 73)
  );
</script>

<div class="poster">
  {#if title.poster && broken !== title.poster}
    <img
      alt=""
      draggable="false"
      loading="lazy"
      src={'/api/poster?id=' + encodeURIComponent(title.poster)}
      onerror={() => (broken = title.poster || '')}
    />
  {:else}
    <div class="blank" aria-hidden="true">
      <svg
        style:transform={seed % 2 ? 'scaleX(-1)' : 'none'}
        viewBox="0 0 160 240"
        preserveAspectRatio="xMidYMid slice"
      >
        <circle
          cx={38 + (seed % 84)}
          cy={48 + (seed % 34)}
          r={22 + (seed % 20)}
          fill="var(--hot)"
        />
        {#each Array(42) as _, i}
          <path
            d={'M-5 ' +
              (92 + i * 3) +
              ' Q35 ' +
              (35 + (seed % 89) + i * 3.8) +
              ' 86 ' +
              (112 + i * 2.35) +
              ' T186 ' +
              (99 + (seed % 38) + i * 3)}
            stroke={i % 5 === 0 ? 'var(--hot)' : 'var(--echo)'}
            stroke-width="1.25"
            fill="var(--raised)"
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
    background: var(--raised);
    position: relative;
    border-radius: var(--radius);
    overflow: hidden;
    container-type: inline-size;
  }
  .poster::after {
    content: '';
    position: absolute;
    inset: 0;
    border: 1px solid #ffffff13;
    border-radius: inherit;
  }
  img,
  svg,
  .blank {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    display: block;
    object-fit: cover;
  }
  .blank {
    background: linear-gradient(150deg, var(--raised), var(--echo));
    color: var(--text);
  }
  .blank strong {
    position: absolute;
    bottom: 11%;
    left: 0;
    right: 0;
    text-align: center;
    padding: 0 6%;
    font: 780 10cqw/1.1 var(--sans);
    text-shadow: 0 1px 3px var(--base);
    letter-spacing: -0.04em;
    white-space: normal;
    overflow-wrap: anywhere;
    display: -webkit-box;
    overflow: hidden;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
  }
</style>
