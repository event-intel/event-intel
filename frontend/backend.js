/* Интеграционный слой фронтенда с бэкендом Event-Intel.
   Все сетевые вызовы собраны здесь; остальной код работает только с Backend.*.

   Используемые ручки (все защищены Bearer JWT, кроме /login и /health):
   Auth-stub (:8081)
   - POST  {AUTH}/login                       {email,password} -> {token, companies:[{id,name}]}
   - GET   {AUTH}/companies/{stubId}          -> {id,name,redirect_url}  (redirect_url содержит company_id=synthetic_u)
   Core backend (:8080)
   - GET   {API}/api/v1/users/me              -> {id,email}
   - GET   {API}/api/v1/companies/{id}        -> профиль компании (id = synthetic_u, например U_67)
   - GET   {API}/api/v1/companies/{id}/related?q= -> граф связанных компаний
   - GET   {API}/api/v1/companies/{id}/insights?limit&cursor&q -> {items:[{id,company_id,title,summary}], next_cursor}
   - GET   {API}/api/v1/insights/{insightId}  -> полный инсайт (event_facts, alfa_bank_position, ...)
   - POST  {API}/api/v1/insights/{insightId}/chat              -> get-or-create thread {id,insight_id,created_at}
   - GET   {API}/api/v1/chats/{chatId}/messages?limit&cursor   -> {items:[{id,thread_id,role,content,created_at}], next_cursor}
   - POST  {API}/api/v1/chats/{chatId}/messages {content}       -> {user:{...},assistant:{...}}

   Базовые адреса вычисляются по hostname страницы (порты публикуются docker compose),
   но их можно переопределить до загрузки backend.js:
     window.ALFA_CONFIG = { authBase: 'http://localhost:8081', apiBase: 'http://localhost:8080' };
*/
window.Backend = (() => {
 const authKey = 'alfa-auth-session';
 const mapKey = 'alfa-company-map';
 const conf = window.ALFA_CONFIG || {};
 const host = location.hostname || 'localhost';
 const AUTH_BASE = String(conf.authBase || ('http://' + host + ':8081')).replace(/\/+$/, '');
 const API_BASE = String(conf.apiBase || ('http://' + host + ':8080')).replace(/\/+$/, '');

 function session() {
  try {
   const s = JSON.parse(sessionStorage.getItem(authKey) || 'null');
   return s?.accessToken && s?.user?.id && s.expiresAt > Date.now() ? s : null;
  } catch { return null; }
 }
 function requireSession(token) {
  const s = session();
  if (!s || (token !== undefined && s.accessToken !== token)) throw new Error('Войдите в аккаунт ещё раз.');
  return s;
 }

 /* ---------- низкоуровневый HTTP ---------- */
 const STATUS_HINTS = {
  400: 'Проверьте введённые данные.',
  401: 'Войдите в аккаунт ещё раз.',
  404: 'Ресурс не найден или недоступен для вашего аккаунта.',
  429: 'Слишком много запросов. Попробуйте позже.',
  502: 'Сервис временно недоступен. Попробуйте позже.',
  503: 'ML-сервис временно недоступен. Попробуйте позже.',
  504: 'ML-сервис не ответил вовремя. Попробуйте позже.'
 };
 async function request(base, path, { method = 'GET', body, auth = true } = {}) {
  const headers = {};
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const s = auth ? session() : null;
  if (auth) {
   if (!s) throw new Error('Войдите в аккаунт ещё раз.');
   headers.Authorization = 'Bearer ' + s.accessToken;
  }
  let response;
  try {
   response = await fetch(base + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
   throw new Error('Сервер недоступен (' + base + '). Проверьте, что бэкенд запущен: docker compose up -d backend auth-stub');
  }
  let data = null;
  try { data = await response.json(); } catch { /* пустое тело */ }
  if (!response.ok) {
   const code = data?.error?.code || '';
   const message = data?.error?.message || STATUS_HINTS[response.status] || 'Ошибка сервера (' + response.status + '). Попробуйте позже.';
   if (response.status === 401 && code !== 'invalid_credentials') {
    sessionStorage.removeItem(authKey);
    sessionStorage.removeItem('alfa-selected-company');
    window.dispatchEvent(new CustomEvent('alfa:unauthorized'));
   }
   const error = new Error(message);
   error.status = response.status;
   error.code = code;
   throw error;
  }
  return data;
 }

 /* ---------- утилиты ---------- */
 function decodeJwtPayload(token) {
  try {
   const raw = atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/'));
   const bytes = Uint8Array.from(raw, ch => ch.charCodeAt(0));
   return JSON.parse(new TextDecoder().decode(bytes)) || {};
  } catch { return {}; }
 }
 function localCompanies(user) {
  try {
   const list = JSON.parse(localStorage.getItem('alfa-companies:' + encodeURIComponent(user.id)) || '[]');
   return Array.isArray(list) ? list : [];
  } catch { return []; }
 }

 /* ---------- кэш соответствия stub_id -> synthetic_u ---------- */
 function readMap() {
  try { const m = JSON.parse(sessionStorage.getItem(mapKey) || 'null'); return Array.isArray(m) ? m : null; } catch { return null; }
 }
 function rememberMapEntry(entry) {
  if (!entry?.synthetic) return;
  const map = readMap() || [];
  const i = map.findIndex(m => m.stubId === entry.stubId || m.synthetic === entry.synthetic);
  if (i >= 0) map[i] = { ...map[i], ...entry }; else map.push(entry);
  try { sessionStorage.setItem(mapKey, JSON.stringify(map)); } catch {}
 }
 /* Резолвит все компании пользователя: numeric stub id -> synthetic_u через auth-stub. */
 async function ensureCompanyMap() {
  const s = requireSession();
  const cached = readMap();
  if (cached && cached.length) return cached;
  const resolved = await Promise.all((s.companies || []).map(async company => {
   const stubId = String(company.id);
   if (!/^\d+$/.test(stubId)) return { stubId: null, synthetic: stubId, name: company.name }; // уже synthetic
   try {
    const info = await request(AUTH_BASE, '/companies/' + encodeURIComponent(stubId), { method: 'GET' });
    const synthetic = info.redirect_url ? new URL(info.redirect_url).searchParams.get('company_id') : null;
    return synthetic ? { stubId, synthetic, name: info.name || company.name } : null;
   } catch { return null; }
  }));
  const map = resolved.filter(Boolean);
  try { sessionStorage.setItem(mapKey, JSON.stringify(map)); } catch {}
  return map;
 }

 /* ---------- публичный API ---------- */
 return {
  session,
  bases: { AUTH_BASE, API_BASE },

  /* POST /login — реальный вход через auth-stub. Возвращает и сохраняет сессию. */
  async login({ login, password }) {
   const email = String(login || '').trim();
   if (!email || !password) throw new Error('Введите email и пароль.');
   const data = await request(AUTH_BASE, '/login', { method: 'POST', auth: false, body: { email, password } });
   if (!data?.token) throw new Error('Сервер авторизации не вернул токен.');
   const payload = decodeJwtPayload(data.token);
   const user = { id: payload.user_id || ('user:' + email.toLowerCase()), email: payload.email || email, login: email };
   const sessionData = {
    accessToken: data.token,
    expiresAt: payload.exp ? payload.exp * 1000 : Date.now() + 24 * 3600 * 1000,
    user,
    companies: Array.isArray(data.companies) ? data.companies.map(c => ({ id: String(c.id), name: c.name })) : []
   };
   sessionStorage.setItem(authKey, JSON.stringify(sessionData));
   sessionStorage.removeItem('alfa-selected-company');
   sessionStorage.removeItem(mapKey);
   return { accessToken: sessionData.accessToken, expiresAt: sessionData.expiresAt, user, companies: sessionData.companies };
  },

  /* Компании пользователя: компании из сессии auth-stub и реальные компании из core backend. */
  async listCompanies(token) {
   const s = requireSession(token);
   const server = (s.companies || []).map(({ id, name }) => ({ id: String(id), name }));
   let backendCompanies = [];
   try {
    const list = await request(API_BASE, '/api/v1/companies', { method: 'GET' });
    if (Array.isArray(list)) {
     backendCompanies = list.map(c => ({ id: c.id, name: c.name || ('Компания ' + c.id), synthetic: c.id }));
    }
   } catch {}
   const map = await ensureCompanyMap().catch(() => []);
   const seen = new Set();
   const result = [];
   for (const c of backendCompanies) {
    seen.add(c.id);
    result.push(c);
   }
   for (const c of server) {
    const synthetic = map.find(m => m.stubId === c.id)?.synthetic || c.id;
    if (!seen.has(synthetic)) {
     seen.add(synthetic);
     result.push(c);
    }
   }
   return result;
  },

  /* token, id: numeric stub id -> резолвит synthetic_u через auth-stub;
     synthetic_u (U_67, U_...) -> проверяет доступ и грузит профиль через core backend. */
  async getCompany(token, id) {
   requireSession(token);
   const value = String(id == null ? '' : id);
   if (!value) throw new Error('Компания не выбрана.');
   if (/^\d+$/.test(value)) { // числовой id из auth-stub
    const s = requireSession(token);
    const stub = (s.companies || []).find(c => String(c.id) === value);
    const info = await request(AUTH_BASE, '/companies/' + encodeURIComponent(value), { method: 'GET' });
    const synthetic = info.redirect_url ? new URL(info.redirect_url).searchParams.get('company_id') : null;
    if (!synthetic) throw new Error('Сервер не вернул идентификатор компании.');
    const name = info.name || stub?.name || ('Компания ' + synthetic);
    rememberMapEntry({ stubId: value, synthetic, name });
    return { id: synthetic, stubId: value, name };
   }
   const profile = await request(API_BASE, '/api/v1/companies/' + encodeURIComponent(value), { method: 'GET' });
   const entry = (await ensureCompanyMap().catch(() => [])).find(m => m.synthetic === value);
   const name = profile.name || entry?.name || profile.main_okved_name || ('Компания ' + value);
   rememberMapEntry({ stubId: value, synthetic: value, name });
   return { id: value, name, profile };
  },

  /* GET /api/v1/users/me — проверка живости токена. */
  me() { return request(API_BASE, '/api/v1/users/me', { method: 'GET' }); },

  /* GET /api/v1/companies/{id} — профиль компании. */
  companyProfile(companyId) {
   return request(API_BASE, '/api/v1/companies/' + encodeURIComponent(companyId), { method: 'GET' });
  },

  /* GET /api/v1/companies/{id}/insights — персональная лента. */
  insights(companyId, { q, cursor, limit, cached } = {}) {
   const params = new URLSearchParams();
   if (q) params.set('q', q);
    if (cursor) params.set('cursor', cursor);
    if (cached) params.set('cached', 'true');
   params.set('limit', String(limit || 20));
   return request(API_BASE, '/api/v1/companies/' + encodeURIComponent(companyId) + '/insights?' + params, { method: 'GET' });
  },

  /* GET /api/v1/insights/{id} — полный инсайт. */
  insight(insightId) {
   return request(API_BASE, '/api/v1/insights/' + encodeURIComponent(insightId), { method: 'GET' });
  },

  /* POST /api/v1/insights/{id}/chat — get-or-create треда (идемпотентно). */
  chatThread(insightId) {
   return request(API_BASE, '/api/v1/insights/' + encodeURIComponent(insightId) + '/chat', { method: 'POST' });
  },

  /* GET /api/v1/chats/{id}/messages — история сообщений. */
  chatMessages(chatId, { cursor, limit } = {}) {
   const params = new URLSearchParams();
   if (cursor) params.set('cursor', cursor);
   params.set('limit', String(limit || 50));
   return request(API_BASE, '/api/v1/chats/' + encodeURIComponent(chatId) + '/messages?' + params, { method: 'GET' });
  },

  /* POST /api/v1/chats/{id}/messages — отправить сообщение, получить пару {user, assistant}. */
  sendChatMessage(chatId, content) {
   return request(API_BASE, '/api/v1/chats/' + encodeURIComponent(chatId) + '/messages', { method: 'POST', body: { content } });
  },

  /* POST /api/v1/companies/{id}/insights/generate — сгенерировать персональную ленту инсайтов. */
  generateFeed(companyId) {
   return request(API_BASE, '/api/v1/companies/' + encodeURIComponent(companyId) + '/insights/generate', { method: 'POST' });
  },

  /* Создать компанию на core backend (POST /api/v1/companies). */
  async createCompany(token, data) {
   requireSession(token);
   const company = {
    type: data.type || 'ООО',
    name: String(data.name || '').trim(),
    industries: Array.isArray(data.industries)
     ? [...new Set(data.industries.map(v => String(v).trim()).filter(Boolean))]
     : String(data.industries || '').split(/[,;\n]/).map(v => v.trim()).filter(Boolean),
    country: String(data.country || '').trim(),
    city: String(data.city || '').trim()
   };
   if (!['ИП', 'ООО'].includes(company.type) || !company.name || !company.industries.length || !company.country || !company.city) {
    throw new Error('Заполните все поля компании.');
   }
   if (company.name.length > 160 || company.country.length > 80 || company.city.length > 100 || company.industries.some(v => v.length > 100)) {
    throw new Error('Проверьте длину значений в форме.');
   }
   const created = await request(API_BASE, '/api/v1/companies', { method: 'POST', body: company });
   const record = {
    id: created.synthetic_u,
    synthetic: created.synthetic_u,
    name: created.name || company.name,
    profile: created
   };
   rememberMapEntry({ stubId: created.synthetic_u, synthetic: created.synthetic_u, name: record.name });
   return record;
  }
 };
})();
