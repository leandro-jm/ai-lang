import { createHash, randomBytes, timingSafeEqual } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { DatabaseSync, type SQLInputValue } from 'node:sqlite';
import { ApiError, handle } from './app.ts';

const db = new DatabaseSync(process.env.DB_PATH ?? 'oncall.db', { timeout: 5000 });
db.exec(readFileSync('db/schema.sql', 'utf8'));
db.exec('PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;');
const queries: Record<string, string> = JSON.parse(readFileSync('db/queries.json', 'utf8'));
const sql = Object.fromEntries(Object.entries(queries).map(([k, s]) => [k, db.prepare(s)]));

function transaction<T>(fn: () => T, write = false): T {
  db.exec(write ? 'BEGIN IMMEDIATE' : 'BEGIN');
  try {
    const result = fn();
    db.exec('COMMIT');
    return result;
  } catch (error) {
    if (db.isTransaction) db.exec('ROLLBACK');
    throw error;
  }
}

const digest = (s: string) => createHash('sha256').update(s).digest();
const passwords = new Map([
  ['admin', digest(process.env.ADMIN_PASSWORD ?? 'oncall-admin')],
  ['viewer', digest(process.env.VIEWER_PASSWORD ?? 'oncall-viewer')]
]);
const sessions = new Map<string, { user: string, expires: number }>();
setInterval(() => {
  const now = performance.now();
  for (const [token, session] of sessions)
    if (session.expires <= now) sessions.delete(token);
}, 60_000).unref();

function login(user: string, password: string) {
  const expected = passwords.get(user);
  if (!expected || !timingSafeEqual(expected, digest(password))) return;
  const token = randomBytes(32).toString('hex');
  sessions.set(token, { user, expires: performance.now() + 8 * 3_600_000 });
  return { token, user };
}

const services = {
  config: JSON.parse(readFileSync('web/config.json', 'utf8')) as { urgentMinutes: number },
  rows: (name: string, ...args: SQLInputValue[]) => sql[name].all(...args),
  run: (name: string, ...args: SQLInputValue[]) => sql[name].run(...args),
  read: <T>(fn: () => T) => transaction(fn),
  write: <T>(fn: () => T) => transaction(fn, true),
  login,
  logout: (token: string) => sessions.delete(token)
};
export type Services = typeof services;
export type Request = {
  method: string, path: string, now: number, token: string,
  user: string | undefined, json: () => unknown
};

const assets = new Map<string, [string, string]>([
  ['/', ['web/index.html', 'text/html']],
  ['/app.js', ['web/app.js', 'text/javascript']],
  ['/style.css', ['web/style.css', 'text/css']]
]);
const limit = 16384;
const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

function send(res: ServerResponse, status: number, data: object, mime = 'application/json') {
  const body = Buffer.isBuffer(data) ? data : Buffer.from(JSON.stringify(data));
  res.writeHead(status, {
    'Content-Type': mime + '; charset=utf-8',
    'Content-Length': body.length,
    'Cache-Control': 'no-store',
    'X-Content-Type-Options': 'nosniff'
  });
  res.end(body);
}

async function serve(req: IncomingMessage, res: ServerResponse) {
  try {
    const chunks: Buffer[] = [];
    let size = 0;
    if (Number(req.headers['content-length']) > limit) {
      req.resume();
      throw new ApiError(413, 'too_large');
    }
    for await (const chunk of req.iterator({ destroyOnReturn: false })) {
      size += chunk.length;
      if (size > limit) {
        req.resume();
        throw new ApiError(413, 'too_large');
      }
      chunks.push(chunk);
    }
    const method = req.method!;
    const path = req.url!.split('?', 1)[0];
    if (method === 'GET' && size) throw new ApiError(400, 'invalid');
    const asset = method === 'GET' && assets.get(path);
    if (asset) return send(res, 200, readFileSync(asset[0]), asset[1]);
    if (path !== '/api' && !path.startsWith('/api/')) throw new ApiError(404, 'not_found');
    const token = req.headers.authorization?.match(/^Bearer ([0-9a-f]{64})$/)?.[1] ?? '';
    const session = sessions.get(token);
    const now = Math.floor(Date.now() / 1000);
    const user = session && session.expires > performance.now() ? session.user : undefined;
    function json(): unknown {
      try { return JSON.parse(utf8.decode(Buffer.concat(chunks, size))); }
      catch { throw new ApiError(400, 'invalid'); }
    }
    const [status, data] = handle({ method, path, now, token, user, json }, services);
    send(res, status, data);
  } catch (error) {
    if (error instanceof ApiError) send(res, error.status, { error: error.message });
    else {
      console.error(error);
      send(res, 500, { error: 'internal' });
    }
  }
}

const port = Number(process.env.PORT ?? 8080);
createServer(serve).listen(port, '127.0.0.1', () => {
  console.log(`OnCall at http://127.0.0.1:${port}`);
});
