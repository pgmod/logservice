# logservice - Сервис публичного логирования

может использоваться для алертов в телеграм внутри CI\CD пайцплайнов, благодаря простому HTTP api

Например для gitlab ci:
``` yml
before_script:
  - echo "Отправка уведомления..."
  - |
    curl \
    -d "Начата сборка $CI_PROJECT_NAME $CI_COMMIT_BRANCH \
    ($CI_COMMIT_REF_NAME-$CI_COMMIT_SHORT_SHA) на $CI_RUNNER_DESCRIPTION" \
    -X POST https://example.com/tg_alert --connect-timeout 5 --max-time 5 || true
```
Сервис работает без авторизации, так же досмтупна веб панель для просмотра старых логов(redis)
в .env файле можно указать один или несколько идентификаторов чата телеграм для отправки сообщений

Для старта ветки необходимо послать post запрос на `https://example.com/thread` со строкой `init` в теле. После этого сообщения будут переадресовываться в телеграм

Поддерживается простое форматирование, так же реализована частичная совместимость с ntfy 
пример клиента - https://github.com/pgmod/ntfyclient
