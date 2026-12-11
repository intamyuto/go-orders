# Swagger

После запуска приложения Swagger UI доступен по адресу
`http://localhost:8080/swagger/index.html`. Адрес зависит от `HTTP_ADDR`.

После изменения аннотаций в `cmd/api/main.go` или обработчиках выполните
`make swagger` и добавьте обновлённые `docs.go`, `swagger.json` и
`swagger.yaml` в репозиторий. Генератор скачивается при первом запуске.
