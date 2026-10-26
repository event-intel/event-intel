АЛЬФА-БИЗНЕС / EVENT-INTEL — фронтенд подключён к бэкенду

Все сетевые вызовы живут в backend.js. Страницы общаются только с объектом
window.Backend; моки удалены.

Запуск
------
1) docker compose up -d
   Фронтенд: http://localhost:3000 (сервис frontend, nginx)
   Бэкенд: http://localhost:8080, auth-stub: http://localhost:8081 (порты проброшены).
2) Без Docker: python -m http.server 3000 --directory frontend
   при работающих backend (8080) и auth-stub (8081).
   Адреса вычисляются по hostname страницы; переопределение до загрузки backend.js:
     window.ALFA_CONFIG = { authBase: 'http://127.0.0.1:8081', apiBase: 'http://127.0.0.1:8080' };

Демо-аккаунты (auth-stub)
------------------------
user1@test.com / pass1 — ИП Компания 1 (U_67), ООО Компания 2 (U_76)
user2@test.com / pass2 — АО Компания 3 (U_80)
user3@test.com / pass3 — ИП Компания 4, ООО Компания 5
user4@test.com / pass4 — АО Компания 6, ИП Компания 7, ООО Компания 8
user5@test.com / pass5 — АО Компания 9
JWT (HS256, 24 часа) хранится в sessionStorage; пароль не сохраняется.

Схема интеграции
----------------
Вход:              POST {auth}/login                      {email,password} -> {token, companies}
Выбор компании:   GET  {auth}/companies/{stubId}          -> {id,name,redirect_url} (redirect содержит company_id=synthetic_u, например U_67)
Профиль компании: GET  {api}/api/v1/companies/{synthetic_u}          -> ОКВЭД, выручка, город, продукты банка
Лента инсайтов:   GET  {api}/api/v1/companies/{synthetic_u}/insights?limit&cursor&q -> {items:[{id,title,summary}], next_cursor}
Детали инсайта:   GET  {api}/api/v1/insights/{id}         -> event_facts, alfa_bank_position, риски, возможности, действия
Тред чата:        POST {api}/api/v1/insights/{id}/chat     -> get-or-create {id, insight_id, created_at}
История:           GET  {api}/api/v1/chats/{id}/messages   -> {items:[{role,content}], next_cursor}
Сообщение:        POST {api}/api/v1/chats/{id}/messages   {content} -> {user, assistant} (лимит 20 сообщений)

auth = :8081, api = :8080. Все /api/v1/* требуют заголовок Authorization: Bearer <token>.
CORS (Access-Control-Allow-Origin: *) уже настроен на обоих Go-сервисах, поэтому
фронтенд можно раздавать с любого порта/хоста.

Что осталось локальным (в бэкенде нет соответствующих ручек)
----------------------------------------------------------
- add-company.html: формы создания компании в API нет, запись хранится в localStorage
  и помечается «демо» в списке; открыть её нельзя — нет synthetic_u.
- Панель «Последние чаты»: списка тредов пользователя в API нет, поэтому в localStorage
  хранится только индекс {insightId, threadId, companyId, title, updated} для навигации.
  Сами сообщения всегда читаются с сервера, чат идемпотентно резолвится по insightId.

Поток пользователя
------------------
login.html -> POST /login (JWT + список компаний) -> index.html («Мои компании»)
-> GET /companies/{stubId} (резолвинг U_67) -> home.html?companyId=U_67
-> news.html?companyId=U_67 (GET .../insights, поиск через параметр q, курсор «Показать ещё»)
-> chat.html?insightId=...&companyId=... (GET insight, POST chat, GET messages,
   POST message — ответ ассистента генерирует ML-агент через gRPC).
401 в любом запросе чистит сессию и возвращает на login.html.

Банковские разделы вне ленты и чатов остаются демонстрационными элементами макета.
