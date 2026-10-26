/* Company context: связывает страницы с реальным API. Идентификаторы двух типов:
   - stub id (числовой, из ответа POST /login) — показывается в «Мои компании»;
   - synthetic_u (U_67) — реальный id компании в core backend, им пользуются
     лента инсайтов и чаты. Резолвинг stub -> synthetic выполняет Backend.getCompany
     через auth-stub GET /companies/{stubId}. */
window.CompanyContext = (() => {
  const storageKey = 'alfa-selected-company';
  const token = () => Backend.session()?.accessToken;
  const api = {
    listForCurrentUser: () => Backend.listCompanies(token()),
    getById: id => Backend.getCompany(token(), id),
    create: data => Backend.createCompany(token(), data)
  };
  let current = null;
  function readStored() {
    try { return JSON.parse(sessionStorage.getItem(storageKey) || 'null'); }
    catch { return null; }
  }
  function remember(company) {
    current = { id: company.id, name: company.name };
    // A blocked browser store must not prevent selection: the destination URL
    // also carries the id and resolves the company before rendering.
    try { sessionStorage.setItem(storageKey, JSON.stringify(current)); } catch {}
    return { ...current };
  }
  /* Компания по умолчанию: первая доступная с сервера (не локальная демо). */
  async function defaultCompanyId() {
    const list = await api.listForCurrentUser();
    const serverCompany = list.find(item => !item.demo);
    if (!serverCompany) throw new Error('У аккаунта нет компаний, подключённых к серверу. Войдите демо-пользователем (например, user1@test.com / pass1).');
    return serverCompany.id; // числовой stub id, дальше резолвится в synthetic_u
  }
  async function load() {
    if (document.body.dataset.page === 'original') return null;
    const id = new URLSearchParams(location.search).get('companyId') || readStored()?.id || await defaultCompanyId();
    return remember(await api.getById(id));
  }
  async function select(id) {
    // Resolve details (stub id -> synthetic_u) before navigating.
    const company = remember(await api.getById(id));
    const page = document.body.dataset.page;
    const target = (page === 'news') ? 'news.html' : 'home.html';
    location.href = target + '?companyId=' + encodeURIComponent(company.id);
  }
  function preserveNavigation() {
    if (!current) return;
    document.querySelectorAll('a[href]').forEach(link => {
      const url = new URL(link.getAttribute('href'), location.href);
      if (url.origin === location.origin && /\/(home|news|chat)\.html$/.test(url.pathname)) {
        url.searchParams.set('companyId', current.id);
        link.setAttribute('href', url.pathname + url.search + url.hash);
      }
    });
  }
  return { api, load, select, preserveNavigation, get current() { return current && {...current}; } };
})();
