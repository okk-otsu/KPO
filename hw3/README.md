# ВышBuild

## Локальное окружение

Нужны Docker Desktop и Docker Compose. Команды выполняются из корня проекта.

```sh
cp .env.example .env
docker compose up -d --build
docker compose ps -a
```

Первый запуск собирает MinIO и клиент `mc` из исходников официальных релизов.
Это может занять несколько минут. PostgreSQL, MinIO, File Store и File Analysis должны получить статус
`healthy`, а `minio-init` — завершиться с кодом `0`. Он создаёт бакет из `S3_BUCKET`;
повторный запуск сохраняет существующий бакет и его содержимое.

При первом создании базы автоматически выполняются SQL-миграции из
`file-store/migrations` по порядку имён.
Если том базы уже существует, скрипт автоматически повторно не выполняется.
Применить текущую схему вручную можно так:

```sh
docker compose exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < file-store/migrations/001_create_submissions.sql
docker compose exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < file-store/migrations/002_add_submission_metadata.sql
```

Адреса для приложения, запущенного на компьютере:

| Компонент | Адрес |
| --- | --- |
| PostgreSQL | `localhost:5432` |
| S3 API | `localhost:9000` |
| Консоль MinIO | http://localhost:9001 |

В консоль MinIO можно войти с `S3_ACCESS_KEY` и `S3_SECRET_KEY` из `.env`.
Бакет называется `submissions`, если оставить настройки из примера.
Порты доступны только с локального компьютера.

Проверка таблицы и бакета:

```sh
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT * FROM submissions;"'
docker compose run --rm --entrypoint /bin/sh minio-init -ec 'mc alias set local http://minio:9000 "$S3_ACCESS_KEY" "$S3_SECRET_KEY" && mc ls "local/$S3_BUCKET"'
```

Для диагностики:

```sh
docker compose logs postgres minio minio-init
```

Остановка с сохранением данных:

```sh
docker compose down
```

`docker compose down -v` удаляет также тома с базой и файлами.

## Запуск File Store

При `docker compose up -d --build` сервис запускается вместе с PostgreSQL и MinIO
и доступен на `http://localhost:8081`.

| Метод | Путь | Результат |
| --- | --- | --- |
| GET | `/health` | Проверка HTTP-сервера |
| POST | `/submissions` | Загрузка multipart-поля `file`, ответ `201` |
| GET | `/submissions` | Массив работ, от новых к старым; пустой список — `[]` |
| GET | `/submissions/{id}` | Метаданные работы |
| GET | `/submissions/{id}/file` | Содержимое файла для скачивания или анализа |

Загрузка требует текстовые multipart-поля `student_id` и `assignment_id`.
Пробелы по краям удаляются; отсутствующие или пустые значения дают `400`.
Идентификаторы — строки произвольного формата.
Метаданные содержат `id`, `student_id`, `assignment_id`, `file_name`, `uploaded_at`.
У сдач, созданных до миграции 002, оба новых поля остаются пустыми:
их исходные значения неизвестны. Новые сдачи требуют оба поля. Для неизвестного ID
получение метаданных и скачивание возвращают `404`. Внутренний ключ S3 в API не выдаётся.

Пример полного сценария (нужен Python 3 для извлечения ID):

```sh
curl --fail http://localhost:8081/health
curl --fail -F 'student_id=student-1' -F 'assignment_id=hw-1' -F 'file=@./project.zip' http://localhost:8081/submissions > /tmp/submission.json
id=$(python3 -c 'import json; print(json.load(open("/tmp/submission.json"))["id"])')
curl --fail http://localhost:8081/submissions
curl --fail "http://localhost:8081/submissions/$id"
curl --fail "http://localhost:8081/submissions/$id/file" -o /tmp/downloaded.zip
cmp ./project.zip /tmp/downloaded.zip
```

Лимит всего multipart-запроса — 32 MiB. Проверка содержимого архива пока не выполняется.
При ошибке сохранения метаданных сервис пытается удалить загруженный объект из S3.
`GET /health` проверяет HTTP-сервер, но не доступность зависимостей.
При остановке сервер ждёт завершения активных запросов до 15 секунд и закрывает пул БД.

Для запуска Go-приложения на компьютере сначала освободите порт контейнера:

```sh
docker compose stop file-store
set -a
source .env
set +a
cd file-store
go run ./cmd/file-store
```

Приложение читает переменные окружения; само файл `.env` оно не загружает.
Настройки из `.env.example` рассчитаны на запуск Go на компьютере.
Compose задаёт сервису внутренние адреса `postgres:5432` и `minio:9000`.

## Postman-коллекция

Коллекция: [file-store.postman_collection.json](docs/postman/file-store.postman_collection.json).
Она покрывает все пять маршрутов текущего file-store, а также ответы `400`, `404` и `413`.
Для полного сценария через Gateway используйте отдельную коллекцию ниже.

1. Запустите `docker compose up -d --build` и импортируйте JSON в Postman.
2. В переменных коллекции проверьте `base_url` (по умолчанию `http://localhost:8081`).
3. В запросе `02 Upload submission` откройте Body → form-data и выберите файл
   для поля `file`. Проверьте переменные `student_id` и `assignment_id`
   (по умолчанию `student-1` и `hw-1`). Можно использовать [sample.zip](docs/postman/sample.zip).
   Не задавайте `Content-Type` вручную: Postman добавляет multipart boundary.
4. Выполните папку «Основной сценарий» по порядку. После загрузки коллекция
   автоматически запоминает `submission_id` и проверяет список, метаданные и
   заголовки скачиваемого файла. Затем выполните папку «Ошибки запросов».
5. Для сохранения скачанного файла используйте Save response → Save to a file.
   Совпадение содержимого можно проверить командой `cmp` из примера выше.

Папка «Ручная проверка лимита» запускается отдельно. Создайте файл на 33 MiB:

```sh
python3 -c 'from pathlib import Path; f = Path("/tmp/large.bin").open("wb"); f.truncate(33 * 1024 * 1024); f.close()'
```

Выберите `/tmp/large.bin` в поле `file` запроса `Oversized upload → 413`.
Ожидается ответ `413`. При запуске через Collection Runner настройте доступ
к локальным файлам и выберите файл загрузки; для `sample.zip` рабочая папка —
`docs/postman`. Не включайте ручную проверку лимита в обычный прогон без `large.bin`.
Каждый успешный запуск загрузки оставляет работу в PostgreSQL и MinIO.

## Полный сценарий ВышBuild

Единая точка входа — http://localhost:8080. Здесь доступны форма загрузки,
карточка отчёта и сводка преподавателя. Все клиентские API вызываются через Gateway.

### Ответственности и данные

- **Gateway** принимает запросы и оркестрирует синхронные HTTP-вызовы. Базы данных у него нет.
- **File Store** сохраняет метаданные сдачи в PostgreSQL, файлы — в MinIO (S3 на локальном Docker-томе). Анализом не занимается.
- **File Analysis** получает метаданные и файл по HTTP из Store, проверяет проект и сохраняет отчёт в собственной PostgreSQL. Отдельная база и том `reports_data` не связаны с таблицами Store.

```mermaid
sequenceDiagram
    participant Client
    participant Gateway
    participant Store
    participant Analyze
    Client->>Gateway: POST /submissions (multipart)
    Gateway->>Store: POST /submissions
    Store-->>Gateway: 201 + submission ID
    Gateway->>Analyze: POST /submissions/{id}/analyze
    Analyze->>Store: GET /submissions/{id}
    Analyze->>Store: GET /submissions/{id}/file
    Note over Analyze: Проверка размера файла и сохранение отчёта
    Analyze-->>Gateway: Отчёт
    Gateway-->>Client: 201 + ID и отчёт
```

Сдача сохраняется до анализа. Неуспешная проверка — нормальный результат:
`201`, `report.success=false`, `status=failed` и причины. Повторный анализ обновляет
единственный отчёт этой сдачи. Новая загрузка создаёт новую попытку с новым ID.
Сводка учитывает все проверенные попытки, а не только последнюю по студенту.

### API Gateway

| Метод | Путь | Результат |
| --- | --- | --- |
| GET | `/health` | Жив ли HTTP-сервер |
| POST | `/submissions` | multipart `student_id`, `assignment_id`, `file`; сохранение и синхронный анализ |
| GET | `/submissions` | Все сохранённые сдачи, включая ещё не проанализированные |
| GET | `/submissions/{id}` | Метаданные |
| GET | `/submissions/{id}/file` | Скачать оригинал |
| POST | `/submissions/{id}/analyze` | Повторить анализ сохранённой сдачи |
| GET | `/reports/{id}` | Отчёт по ID сдачи; `404`, если ещё нет отчёта |
| GET | `/assignments/{id}/reports` | `assignment_id`, `total`, `passed`, `failed`, `reports` |
| GET | `/` | HTML-форма загрузки |
| GET | `/ui/reports/{id}` | HTML-карточка результата и деталей |
| GET | `/ui/assignments?assignment_id=hw-1` | HTML-сводка по заданию |

Пример (после запуска Compose):

```sh
curl --fail -F student_id=student-1 -F assignment_id=hw-1 \
  -F file=@docs/postman/go-project.zip http://localhost:8080/submissions
curl --fail http://localhost:8080/assignments/hw-1/reports
```

### Алгоритм проверки

Выбран простой вариант из задания: проверяется только размер загруженного файла в байтах.

1. File Analysis получает содержимое файла из File Store.
2. Если размер равен 0 байт, сборка считается неуспешной (`success: false`, красный отчёт).
3. Если размер больше 0 байт, сборка считается успешной (`success: true`, зелёный отчёт).
4. Результат и пояснение сохраняются в отчёте.

Даже файл размером 1 байт проходит проверку. Формат и содержимое файла не проверяются,
архивы не распаковываются, код не компилируется и не запускается.
Ограничение размера HTTP-запроса при загрузке остаётся 32 MiB.

### Отказы и повтор

При недоступности Store Gateway возвращает `502` с понятной ошибкой. При недоступности
Analyze после сохранения файла — `502` с `submission_id` и `retry_url`. Файл остаётся в Store;
выполните `POST` по `retry_url`, когда Analyze восстановится. Повторно загружать файл не нужно.
При ошибке БД отчёт не считается сохранённым. При тайм-ауте результат операции может быть
неопределённым: сначала проверьте список сдач/отчёт. Распределённой транзакции нет.
Прямой повтор анализа при недоступном Store возвращает `502`, неизвестная сдача — `404`.
Store и Analysis имеют `restart: on-failure`: если процесс завершится из-за
недоступной БД при старте, Docker повторит запуск. Явный `docker compose stop`
останавливает сервис до ручного запуска. HTTP-клиенты имеют конечные тайм-ауты; анализ ограничен 50 секундами, весь сценарий — 100.
`/health` проверяет только HTTP-сервер. Сервисы корректно завершают активные запросы при остановке.

Ручная проверка отказов (после запуска):

```sh
docker compose stop file-analysis
# Повторите POST /submissions: ожидается 502 и ID сохранённой сдачи.
docker compose start file-analysis
# POST /submissions/<полученный-id>/analyze: ожидается 200.
docker compose stop file-store
curl -i http://localhost:8080/submissions
# Ожидается 502 с текстом ошибки.
docker compose start file-store
```

### Коллекция и проверки

Импортируйте [коллекцию Gateway](docs/postman/gateway.postman_collection.json).
Рабочая папка Postman — `docs/postman`; разрешите доступ к файлам. В загрузках выберите
`go-project.zip` для зелёной проверки и `empty.txt` (0 байт) для красной.
Запускайте запросы по порядку: ID сохраняется автоматически. Коллекция включает загрузку,
чтение файла и метаданных, отчёт, сводку, повтор анализа, HTML и ошибки `400`/`404`.
Коллекция File Store выше остаётся отдельной для проверки его внутренних маршрутов.

```sh
(cd file-store && go test ./... && go vet ./...)
(cd file-analysis && go test ./... && go vet ./...)
(cd gateway && go test ./... && go vet ./...)
docker compose config --quiet
```

Go-тесты проверяют размер файла, передачу загрузки между HTTP-сервисами, ошибки зависимостей,
сохранение ID для повтора и экранирование HTML. Данные и отчёты сохраняются на Docker-томах.
Миграция Analysis применяется при первом создании его базы. Для существующего тома:

```sh
docker compose exec -T analysis-postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d reports' < file-analysis/migrations/001_create_reports.sql
```

После запуска контейнеров сквозной сценарий без Postman:

```sh
python3 scripts/smoke.py
```

Скрипт создаёт две сдачи с уникальным заданием, сравнивает скачанные файлы с оригиналами,
проверяет зелёный и красный отчёты, повтор анализа, сводку, HTML и ответы на неверные запросы.
Для интеграционного теста репозитория отчётов можно задать `TEST_DATABASE_URL` и выполнить
`go test ./internal/repository/postgres -v` из `file-analysis`. Нужны права создания схемы:
тест создаёт и удаляет собственную временную схему, рабочие таблицы не изменяет.
