# Статический фронтенд Альфа-Бизнес: nginx отдаёт HTML/CSS/JS,
# браузер обращается напрямую к backend (:8080) и auth-stub (:8081) — CORS уже настроен.
FROM nginx:1.27-alpine
COPY . /usr/share/nginx/html
EXPOSE 80
