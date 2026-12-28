import type { Batch, SourceSearch, Title } from './types';
async function decode<T>(response: Response): Promise<T> {
  if (!response.ok) {
    let message = 'TAKT did not respond';
    try {
      message = (await response.json()).error || message;
    } catch {}
    throw new Error(message);
  }
  return response.json();
}
export async function get<T>(
  name: string,
  params: Record<string, string> = {},
  signal?: AbortSignal
): Promise<T> {
  return decode(await fetch('/api/' + name + '?' + new URLSearchParams(params), { signal }));
}
export async function post<T>(name: string, data: unknown, signal?: AbortSignal): Promise<T> {
  const options =
    data instanceof FormData
      ? { body: data }
      : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) };
  return decode(await fetch('/api/' + name, { method: 'POST', signal, ...options }));
}
export async function upload<T>(file: File, title?: Title): Promise<T> {
  const data = new FormData();
  data.append('file', file);
  if (title) data.append('title', JSON.stringify(title));
  return post('upload', data);
}
export async function streamSources(
  search: SourceSearch,
  signal: AbortSignal,
  update: (b: Batch) => void
) {
  const { title, query, cut } = search;
  const response = await fetch('/api/sources', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title, query, cut }),
    signal
  });
  if (!response.ok || !response.body) throw new Error('Could not contact the release search');
  let pending = '';
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    const lines = (pending + value).split('\n');
    pending = lines.pop() || '';
    for (const line of lines) {
      if (line) update(JSON.parse(line));
    }
  }
}
