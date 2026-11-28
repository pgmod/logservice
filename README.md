# logservice - Сервис публичного логирования

Может использоваться для алертов в Telegram внутри CI/CD пайплайнов благодаря простому HTTP API.

Например, для GitLab CI:
```yml
before_script:
- echo "Отправка уведомления..."
- |
    curl \
    -d "Начата сборка $CI_PROJECT_NAME$CI_COMMIT_BRANCH \
    ($CI_COMMIT_REF_NAME-$CI_COMMIT_SHORT_SHA) на $CI_RUNNER_DESCRIPTION" \
    -X POST [https://example.com/tg_alert](https://example.com/tg_alert) --connect-timeout 5 --max-time 5 || true
```
Сервис работает без авторизации, также доступна веб-панель для просмотра старых логов (Redis).
В .env файле можно указать один или несколько идентификаторов чатов Telegram для отправки сообщений.

Для старта ветки необходимо послать POST-запрос на https://example.com/thread со строкой init в теле. После этого сообщения будут переадресовываться в Telegram.

Поддерживается простое форматирование, также реализована частичная совместимость с ntfy.
Пример клиента — https://github.com/pgmod/ntfyclient
