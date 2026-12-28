import type { Request, Services } from './server.ts';

export class ApiError extends Error {
  readonly status: number;
  constructor(status: number, code: string) {
    super(code);
    this.status = status;
  }
}

function invalid(): never { throw new ApiError(400, 'invalid'); }
function missing(): never { throw new ApiError(404, 'not_found'); }

function fields(value: unknown, ...keys: string[]) {
  if (!value || typeof value !== 'object' || Array.isArray(value) ||
      Object.keys(value).length !== keys.length || !keys.every(k => Object.hasOwn(value, k)))
    invalid();
  return value as Record<string, unknown>;
}

function string(value: unknown) {
  if (typeof value !== 'string' || !value.isWellFormed() || value.includes('\0')) invalid();
  return value;
}

function text(value: unknown, min: number, max: number) {
  const s = string(value).trim();
  const length = [...s].length;
  if (length < min || length > max) invalid();
  return s;
}

function choice(value: unknown, ...options: string[]) {
  const s = string(value).trim();
  return options.includes(s) ? s : invalid();
}

function positive(n: unknown): n is number {
  return typeof n === 'number' && Number.isSafeInteger(n) && n > 0;
}

type Reply = [status: number, body: object];
type Row = ReturnType<Services['rows']>[number];

export function handle({ method, path, user, token, now, json }: Request,
                       { login, logout, config, rows, run, read, write }: Services): Reply {
  if (method === 'POST' && path === '/api/login') {
    const data = fields(json(), 'user', 'password');
    const session = login(string(data.user), string(data.password));
    if (!session) throw new ApiError(401, 'unauthorized');
    return [200, session];
  }
  if (!user) throw new ApiError(401, 'unauthorized');
  if (method === 'POST' && path === '/api/logout') {
    fields(json());
    logout(token);
    return [200, { ok: true }];
  }
  if (method === 'GET' && path === '/api/config') return [200, config];

  const match = /^\/api\/tickets(?:\/([1-9][0-9]*))?$/.exec(path);
  if (!match) missing();
  const id = match[1] ? Number(match[1]) : 0;
  if (match[1] && !positive(id)) missing();

  function decorate(row: Row) {
    const urgent = row.status !== 'done' &&
      (row.priority === 'high' || now - Number(row.created_at) >= config.urgentMinutes * 60);
    return { ...row, urgent };
  }
  function get(id: number) { return decorate(rows('get', id)[0] ?? missing()); }

  if (method === 'GET') {
    if (!id) return [200, { items: rows('list').map(decorate) }];
    return read(() => [200, { ticket: get(id), history: rows('history', id) }]);
  }
  if (id ? method !== 'PUT' && method !== 'DELETE' : method !== 'POST') missing();
  if (user !== 'admin') throw new ApiError(403, 'forbidden');

  function check(changes: number | bigint) {
    if (!changes) {
      get(id);
      throw new ApiError(409, 'conflict');
    }
  }
  if (method === 'DELETE') {
    const { version } = fields(json(), 'version');
    if (!positive(version)) invalid();
    return write(() => {
      check(run('archive', now, user, id, version).changes);
      return [200, { ok: true }];
    });
  }
  const data = fields(json(), 'title', 'site', 'priority', 'owner', 'description',
                      ...(id ? ['status', 'version'] : []));
  const values = [text(data.title, 1, 100), text(data.site, 1, 80),
                  choice(data.priority, 'normal', 'high'),
                  text(data.owner, 0, 60), text(data.description, 0, 1000)];
  if (!id) return write(() => {
    const { lastInsertRowid } = run('insert', ...values, now, now, user);
    return [201, { ticket: get(Number(lastInsertRowid)) }];
  });
  const { version } = data;
  if (!positive(version)) invalid();
  const status = choice(data.status, 'open', 'doing', 'done');
  return write(() => {
    check(run('update', ...values, status, now, user, id, version).changes);
    return [200, { ticket: get(id) }];
  });
}
