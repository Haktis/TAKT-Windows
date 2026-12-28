<script module lang="ts">
  const icons = {
    home: 'M3 10 12 3l9 7v10H15v-6H9v6H3Z',
    search: 'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0ZM16 16l5 5',
    discover: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0ZM16.3 7.7l-2.8 5.8-5.8 2.8 2.8-5.8Z',
    bookmark: 'M6 3h12v18l-6-4-6 4Z',
    history: 'M3 4v5h5M3 9a9 9 0 1 1-.1 6M12 7v5l3 2',
    folder: 'M2 19V5h7l2 2h10v3M2 19l3-8h17l-3 8Z',
    settings:
      'M9.8 2h4.4l.7 2.7 2 .9 2.4-1.3 2.3 3.9-2 2 .2 1.8-.2 1.8 2 2-2.3 3.9-2.4-1.3-2 .9-.7 2.7H9.8l-.7-2.7-2-.9-2.4 1.3-2.3-3.9 2-2-.2-1.8.2-1.8-2-2 2.3-3.9 2.4 1.3 2-.9ZM15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0Z',
    play: 'M6 4v16l14-8Z',
    layers: 'm2 8 10-5 10 5-10 5Zm0 4 10 5 10-5M2 16l10 5 10-5',
    tracks: 'M3 6h3m4 0h11M3 12h11m4 0h3M3 18h5m4 0h9M6 4h4v4H6zm8 6h4v4h-4zm-6 6h4v4H8z',
    series: 'M2 8h20v13H2ZM5 4h14M10 12l4 2.5-4 2.5Z',
    left: 'm15 5-7 7 7 7',
    right: 'm9 5 7 7-7 7',
    back: 'm10 5-7 7 7 7M3 12h18',
    arrow: 'm14 5 7 7-7 7M21 12H3',
    close: 'M5 5l14 14M19 5 5 19',
    done: 'm4 12 5 5L20 6',
    film: 'M3 3h18v18H3zM7 3v18M17 3v18M3 9h4M3 15h4M17 9h4M17 15h4M7 12h10',
    pulse: 'M1 12h5l3-8 5 16 3-8h6',
    sound: 'M3 10v4M7.5 6v12M12 2v20M16.5 8v8M21 10v4',
    refresh: 'M21 4v6h-6M3 20v-6h6M3.3 9a9 9 0 0 1 17.1 0m.3 6a9 9 0 0 1-17.1 0',
    network: 'M12 3a9 9 0 1 1-.01 0M3 12h18M12 3q-8 9 0 18 8-9 0-18',
    info: 'M12 3a9 9 0 1 1-.01 0M12 11v5m0-9v.3',
    up: 'M12 17V3M6 9l6-6 6 6M3 15v6h18v-6',
    down: 'm6 9 6 6 6-6',
    stop: 'M5 5h14v14H5Z',
    dice: 'M3 3h18v18H3zM8 8h.1M16 8h.1M12 12h.1M8 16h.1M16 16h.1',
    next: 'M4 5v14l11-7zM19 5v14',
    hd: 'M2 5h20v14H2zM6 10v4M10 10v4M6 12h4M14 10h2q3 2 0 4h-2Z'
  };
</script>

<script lang="ts">
  let { name, solid = false }: { name: keyof typeof icons; solid?: boolean } = $props();
</script>

<svg
  viewBox="0 0 24 24"
  fill={solid || name === 'play' ? 'currentColor' : 'none'}
  stroke="currentColor"
  stroke-width="1.85"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  <path d={icons[name]} />
</svg>

<style>
  svg {
    width: 1.24em;
    height: 1.24em;
    flex: none;
    vertical-align: -0.22em;
  }
</style>
