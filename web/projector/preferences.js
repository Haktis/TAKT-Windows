// Global preferences persist to SQLite. The two selectors on a Sources
// search are temporary overrides, including for titles with their own profile.
let profile,
  committed,
  saving = false,
  queued = false;
const prefKey = { colour: 'phosphor', picture: 'scale', studio: 'dub', motion: 'reduced' };
function setFilters(p) {
  for (const [i, name] of ['audio', 'sub'].entries()) {
    const s = p?.[name];
    const value = s ? codeOf(s) : 'ANY';
    if (!prefLists[i].includes(value)) {
      prefLists[i].push(value);
      setDefs[name].push(value);
    }
    prefs[i] = prefLists[i].indexOf(value);
  }
}
function applyPreferences(p) {
  profile = { ...p };
  committed = { ...p };
  setFilters(p);
  for (const k of settingsBanks.slice(0, 2).flat(2)) {
    if (k === 'audio' || k === 'sub') continue;
    const value = p[prefKey[k] || k];
    if (displaySetting(k)) {
      const step = setDefs[k].indexOf((value || 100) + '%');
      option[k] = (step > 0 ? step : setDefs[k].indexOf('100%')) - 1;
      continue;
    }
    const name =
      k === 'language'
        ? value === 'ru'
          ? 'RUS'
          : 'ENG'
        : k === 'resolution' && value
          ? value + 'p'
          : String(value || '').toUpperCase();
    const index =
      k === 'colour' ? stocks.findIndex((t) => t.id === value) : setDefs[k].indexOf(name) - 1;
    option[k] = binary(k) ? Number(!!value) : Math.max(0, index);
    if (k === 'studio' || k === 'group') adjust.custom[k] = index < 0 ? name : '';
  }
  userMotion = !!p.reduced;
  changeStock();
  if (ready) resize();
}
function saveSetting(k) {
  if (!profile) {
    notice('PREFERENCES   /   OFFLINE');
    return;
  }
  const name = settingName(k);
  if (displaySetting(k)) profile[k] = percentValue(k);
  else
    profile[prefKey[k] || k] =
      k === 'colour'
        ? stocks[option.colour].id
        : binary(k)
          ? !!option[k]
          : k === 'picture' || k === 'compressor'
            ? name[0] + name.slice(1).toLowerCase()
            : k === 'language'
              ? option.language
                ? 'ru'
                : 'en'
              : k === 'resolution'
                ? name.replace('p', '').replace('AUTO', '')
                : name === 'ANY'
                  ? ''
                  : k === 'group' || k === 'studio'
                    ? name
                    : name.toLowerCase();
  queued = true;
  void writePreferences();
}
async function writePreferences() {
  if (saving || !queued) return;
  saving = true;
  queued = false;
  const snapshot = { ...profile };
  try {
    const previous = committed;
    committed = await post('preferences', { id: '', prefs: snapshot });
    if (previous.language !== committed.language) {
      for (const [i, p] of pages.entries()) {
        reels[i].length = 0;
        p.page = 0;
        p.end = false;
        p.error = '';
        popular.stops[i] = 0;
      }
      detailKey = '';
      journeys[1] = 0;
      if (arrangement === 1) {
        target = pos = showId = 0;
        loadPopular();
      }
    }
  } catch (e) {
    if (!queued) applyPreferences(committed);
    notice(e.message);
  } finally {
    saving = false;
    refreshGlass();
    if (queued) void writePreferences();
  }
}
let status,
  indexers = [],
  statusBusy = false,
  statusError = '';
const upper = (value) => String(value || '—').toUpperCase();
async function readStatus(retries = 2) {
  if (statusBusy) return;
  statusBusy = true;
  statusError = '';
  try {
    status = await get('status');
    indexers = status.indexers || [];
    const network = status.network || {};
    setDefs.catalogue[1] = upper(status.catalog);
    setDefs.captions[1] = upper(status.subProvider);
    setDefs.posters[1] = upper(network.catalogue);
    setDefs.subroute[1] = upper(network.subtitles);
    setDefs.stream[1] = upper(network.engine);
    option.indexer = Math.max(0, Math.min(indexers.length - 1, option.indexer));
    setDefs.indexer = [
      'INDEXER',
      ...(indexers.length ? indexers.map((v) => upper(v.name)) : ['—'])
    ];
    routeOptions();
    if (
      portable?.portable &&
      retries > 0 &&
      (network.directIssue || network.proxyIssue || !status.engine)
    ) {
      setTimeout(() => {
        if (adjust.on && adjust.panel === 2) void readStatus(retries - 1);
      }, 750);
    }
  } catch (e) {
    statusError = e.message;
  } finally {
    statusBusy = false;
    refreshGlass();
  }
}
function serviceReading(k) {
  if (statusBusy) return '•••';
  if (!status || statusError) return 'OFFLINE';
  if (k === 'routes') return z2(indexers.length) + ' INDEXERS';
  if (k === 'endpoint')
    return portable.address ? (status.network?.proxyOnline ? 'ONLINE' : 'OFFLINE') : 'DIRECT';
  if (k === 'indexer') {
    const v = indexers[option.indexer];
    if (!v) return '00';
    return v.testing
      ? '•••'
      : v.test
        ? v.test.issue
          ? 'OFFLINE'
          : v.test.ms + ' ms'
        : z2(option.indexer + 1) + ' / ' + z2(indexers.length);
  }
  if (k === 'catalogue') return upper(status.network?.catalogue);
  if (k === 'captions') return upper(status.network?.subtitles);
  const flag = { video: 'mpv', probe: 'probe', engine: 'engine' }[k];
  if (flag) return status[flag] ? 'ONLINE' : 'OFFLINE';
  return setDefs[k][0];
}
function routeOptions() {
  const v = indexers[option.indexer];
  const allowed = [v?.automatic && 'AUTO', v?.direct && 'DIRECT', v?.proxy && 'PROXY'].filter(
    Boolean
  );
  setDefs.search = ['SEARCH', ...allowed, v ? 'OFF' : '—'];
  setDefs.download = ['DOWNLOAD', v ? 'SAME' : '—', ...(v?.automatic ? allowed : [])];
  option.search = Math.max(0, setDefs.search.indexOf(upper(v?.route)) - 1);
  option.download = Math.max(0, setDefs.download.indexOf(upper(v?.download)) - 1);
}
async function saveRoute() {
  const v = indexers[option.indexer];
  if (!v) return;
  v.next = {
    id: v.id,
    route: settingName('search').toLowerCase(),
    download: settingName('download').toLowerCase()
  };
  if (v.saving) return;
  v.saving = true;
  while (v.next) {
    const req = v.next;
    v.next = null;
    try {
      Object.assign(v, await post('route', req));
    } catch (e) {
      notice(e.message);
    }
  }
  v.saving = false;
  routeOptions();
  refreshGlass();
}
async function testRoute() {
  const v = indexers[option.indexer];
  if (!v || v.testing || v.route === 'off') return;
  v.testing = true;
  refreshGlass();
  try {
    v.test = await post('test-indexer', { id: v.id, route: v.route });
  } catch (e) {
    notice(e.message);
  } finally {
    v.testing = false;
    refreshGlass();
  }
}
