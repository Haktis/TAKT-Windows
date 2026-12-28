// Short attack and a longer release. The second contraction is softer.
export function lobe(ms: number, attack: number, release: number) {
  if (ms < 0 || ms >= attack + release) return 0;
  const t = ms < attack ? ms / attack : 1 - (ms - attack) / release;
  return t * t * (3 - 2 * t);
}

export const echoDelay = 1000 / 23.976;
export function contraction(age: number) {
  return lobe(age, 135, 205) + 0.53 * lobe(age - 285, 115, 320);
}
