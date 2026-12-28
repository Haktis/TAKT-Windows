// The same exposure is used by the comparison, the settings lens and the canvas renderer.
export function pulse(x: number) {
  if (x >= -24 && x < -13) return (-7 * (x + 24)) / 11;
  if (x >= -13 && x < 0) return 62 + (69 * x) / 13;
  if (x >= 0 && x < 10) return 62 - (83 * x) / 10;
  if (x >= 10 && x < 21) return (-21 * (21 - x)) / 11;
  return 7 * Math.exp(-(((x + 49) / 12) ** 2)) + 10 * Math.exp(-(((x - 42) / 14) ** 2));
}

export function tracePath(r: number, span: number) {
  const points = [];
  for (let x = -span; x <= span; x++) {
    const d = r + pulse(x);
    points.push((Math.sin(x / r) * d).toFixed(2) + ',' + (r - Math.cos(x / r) * d).toFixed(2));
  }
  return 'M' + points.join(' ');
}
