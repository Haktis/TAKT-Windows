import { get, post, streamSources, upload } from '../src/lib/api';
import { createDiscovery, mergeEvidence, withListing, withFileHints } from '../src/lib/sourceScan';
import { seedCount, requirement } from '../src/lib/streamFit';
import { episodic, filename, language, titleMeta } from '../src/lib/types';
import { pulse, tracePath } from '../src/lib/trace';
import glass from './glass.frag?raw';
import diaphragm from './diaphragm.frag?raw';
import nativeStocks from './stocks.json';

const glsl = glass.replace('/*DIAPHRAGM*/', diaphragm);
const plate = document.createElement('canvas');
const typeReady = Promise.all(
  ['pt-mono', 'oranienbaum'].flatMap((family) =>
    ['latin', 'cyrillic'].map((alphabet) => {
      const unicodeRange =
        alphabet === 'cyrillic' ? 'U+0400-052F,U+2116' : 'U+0000-03FF,U+2000-206F';
      const face = new FontFace(
        family,
        'url(/fonts/' + family + '-' + alphabet + '-400-normal.woff2)',
        { unicodeRange }
      );
      document.fonts.add(face);
      return face.load();
    })
  )
);
// @instrument
