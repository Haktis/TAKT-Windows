<script lang="ts">
  import { streetScene, width, height } from './cinema';
  import type { DesktopTheme } from './theme';

  let { theme, active, reduced }: { theme?: DesktopTheme; active: boolean; reduced: boolean } =
    $props();
  let scene: HTMLCanvasElement;
  let perk = $state(false);
  let visible = $state(typeof document !== 'undefined' && !document.hidden);
  let draw = $state<ReturnType<typeof streetScene>>();
  $effect(() => {
    draw = streetScene(scene, theme);
  });
  $effect(() => {
    if (!draw || !active || !visible) return;
    const frame = draw,
      look = perk;
    if (reduced) {
      frame(0, look);
      return;
    }
    const paint = () => frame(performance.now() / 1000, look);
    paint();
    const id = setInterval(paint, 1000 / 12);
    return () => clearInterval(id);
  });
</script>

<svelte:document onvisibilitychange={() => (visible = !document.hidden)} />
<div class="street" aria-hidden="true">
  <div class="frame">
    <canvas {width} {height} bind:this={scene}></canvas>
    <div
      class="cat"
      role="presentation"
      onpointerenter={() => (perk = true)}
      onpointerleave={() => (perk = false)}
    ></div>
  </div>
</div>

<style>
  .street {
    pointer-events: none;
    position: absolute;
    top: 50%;
    transform: translateY(-50%);
    right: 0;
    width: min(77vw, 166vh);
    max-height: 100%;
    overflow: hidden;
    aspect-ratio: 640/244;
    container-type: size;
    mask-image:
      linear-gradient(to right, transparent, #0001 15%, #000 36%),
      linear-gradient(to top, transparent, #000 14%, #000 91%, #0000);
    mask-composite: intersect;
  }
  /* Keep the cat's hover target in the coordinates of the painted frame, including after cropping. */
  .frame {
    position: absolute;
    top: 50%;
    transform: translateY(-50%);
    width: max(100cqw, calc(100cqh * 760 / 244));
    aspect-ratio: 760/244;
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
    image-rendering: pixelated;
  }
  .cat {
    position: absolute;
    left: 34%;
    top: 73%;
    width: 3%;
    height: 14%;
    pointer-events: auto;
  }
  @media (max-width: 1050px) {
    .street {
      right: -6%;
    }
  }
  @media (max-width: 760px) {
    .street {
      width: 138vw;
      top: 0;
      right: -11%;
      transform: none;
    }
  }
</style>
