export type TraceColors = { hot: string; accent: string; echo: string };

export type DesktopTheme = {
  name: string;
  scheme: 'dark' | 'light';
  colors: TraceColors & Record<string, string>;
};

// The blocking stylesheet supplies these before the event stream connects.
export function initialTrace(): TraceColors {
  const css = getComputedStyle(document.documentElement);
  const read = (key: string) => css.getPropertyValue('--' + key).trim();
  return { hot: read('hot'), accent: read('accent'), echo: read('echo') };
}

export function applyTheme({ colors, scheme }: DesktopTheme) {
  const root = document.documentElement;
  for (const [key, color] of Object.entries(colors)) {
    root.style.setProperty('--' + key, color);
  }
  root.style.colorScheme = scheme;
  const meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (meta) meta.content = colors.base;
  const icon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (icon) {
    const key = [colors.base, colors.border, colors.text, colors.accent, colors.hot]
      .map((v) => v.slice(1))
      .join('');
    icon.href = '/takt.svg?v=' + key;
  }
}
