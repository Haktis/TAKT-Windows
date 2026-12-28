<script lang="ts">
  let { name, reduced = false }: { name: string; reduced?: boolean } = $props();
  let displayed = $state('');
  const glyphs = [
    '4@^',
    '8&6',
    '(<c',
    '0)d',
    '3=e',
    '7+f',
    '69g',
    '#4h',
    '1!|',
    '_7j',
    '<{k',
    '1|_',
    'm#^',
    '^~n',
    '0*o',
    '9?p',
    '09q',
    '2?r',
    '5$z',
    '7+t',
    'u_v',
    'v^/',
    'w%#',
    'x*+',
    'y?7',
    '2%z'
  ];
  $effect(() => {
    const value = name;
    if (reduced) {
      displayed = value;
      return;
    }
    const start = performance.now();
    let timer: number;
    function tick() {
      let next = Infinity;
      const elapsed = performance.now() - start;
      displayed = [...value]
        .map((letter, i) => {
          const set = glyphs[letter.charCodeAt(0) - 65];
          if (!set) return letter;
          const age = elapsed - 30 * i;
          const limit = [0, 120, 185, 250].find((n) => age < n);
          if (limit === undefined) return letter;
          next = Math.min(next, limit - age);
          return age < 0 ? ' ' : set[age < 120 ? 0 : age < 185 ? 1 : 2];
        })
        .join('');
      if (next < Infinity) timer = window.setTimeout(tick, Math.ceil(next));
    }
    tick();
    return () => clearTimeout(timer);
  });
</script>

<span aria-label={name} class="label">[<span aria-hidden="true">{displayed || name}</span>]</span>

<style>
  .label {
    white-space: pre;
    text-transform: uppercase;
    letter-spacing: 0.065em;
  }
</style>
