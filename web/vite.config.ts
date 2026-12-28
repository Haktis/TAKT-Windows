import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  // The renderer shares a single animation clock, canvas state and input loop.
  // Compile its ordered sections into one ES module without runtime script injection.
  plugins: [
    {
      name: 'takt-projector',
      enforce: 'pre',
      transform(code, id) {
        if (!id.endsWith('/projector/index.js')) return;
        const parts = [
          'type',
          'proof',
          'surfaces',
          'drum',
          'transport',
          'lens',
          'sources',
          'tracks',
          'popular',
          'settings',
          'calibration',
          'controls',
          'catalogue',
          'art',
          'discovery',
          'preferences',
          'session',
          'panel'
        ];
        const source = parts
          .map((name) => {
            const path = join(dirname(id), name + '.js');
            this.addWatchFile(path);
            return readFileSync(path, 'utf8');
          })
          .join('\n');
        return code.replace('// @instrument', () => source);
      }
    },
    sveltekit({ adapter: adapter(), paths: { relative: false } })
  ],
  build: { sourcemap: false }
});
