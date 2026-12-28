// Only the browser demo loads this script. Native builds use ordinary HTTP.
(() => {
  'use strict';
  // Sessions live in the current WASM instance. A reload starts a fresh instance.
  try { sessionStorage.removeItem('oncall-session'); } catch {}
  const network = globalThis.fetch.bind(globalThis);
  const storageKey = 'oncall.ailang.v04.sqlite';
  let canSave = true;

  function storageUnavailable() {
    canSave = false;
    const show = () => {
      const notice = document.createElement('p');
      notice.setAttribute('role', 'alert');
      notice.textContent = 'This browser couldn’t save your changes. You’ll lose any changes in this tab when you reload it.';
      document.body.prepend(notice);
    };
    if (document.body) show();
    else document.addEventListener('DOMContentLoaded', show, {once: true});
  }

  function save(db) {
    if (!canSave) return;
    const bytes = db.export();
    // sql.js reopens the connection on export, resetting per-connection settings.
    db.run('PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;');
    let binary = '';
    for (let i = 0; i < bytes.length; i += 8192) {
      binary += String.fromCharCode(...bytes.subarray(i, i + 8192));
    }
    try {
      localStorage.setItem(storageKey, btoa(binary));
    } catch {
      storageUnavailable();
    }
  }

  async function asset(path) {
    const response = await network(path);
    if (!response.ok) throw new Error(path + ' HTTP ' + response.status);
    return path.endsWith('.wasm') ? response.arrayBuffer() : response.text();
  }

  async function start() {
    const [SQL, wasm, schema, source, queries] = await Promise.all([
      initSqlJs({locateFile: file => '/' + file}),
      asset('/app.wasm'), asset('/schema.sql'), asset('/oncall.ail'), asset('/queries.json')
    ]);
    const go = new Go();
    const {instance} = await WebAssembly.instantiate(wasm, go.importObject);
    go.run(instance);
    let saved;
    try {
      saved = localStorage.getItem(storageKey);
    } catch {
      storageUnavailable();
    }
    const db = new SQL.Database(saved ? Uint8Array.from(atob(saved), ch => ch.charCodeAt(0)) : undefined);
    const handle = globalThis.startOnCall(db, schema, source, queries);
    delete globalThis.startOnCall;
    if (typeof handle !== 'function') throw new Error(handle);
    if (!saved) save(db);
    return {db, handle};
  }

  const ready = start().catch(error => {
    console.error('OnCall failed to start', error);
    return null;
  });

  globalThis.fetch = async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, document.baseURI);
    if (url.origin !== location.origin || !url.pathname.startsWith('/api/')) {
      return network(input, init);
    }
    const req = new Request(input instanceof Request ? input : url, init);
    req.signal.throwIfAborted();
    const [app, buffer] = await Promise.all([ready, req.arrayBuffer()]);
    req.signal.throwIfAborted();
    if (!app) return Response.json({error: 'internal'}, {status: 500});
    // One byte beyond the service limit is enough for it to report 413.
    const body = new Uint8Array(buffer).subarray(0, 16385);
    const [status, json, changed] = app.handle(
      req.method, url.pathname, req.headers.get('Authorization') || '', body
    );
    if (changed) save(app.db);
    return new Response(req.method === 'HEAD' ? null : json, {
      status,
      headers: {'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store'}
    });
  };
})();
