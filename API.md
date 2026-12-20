# Containership API

## Запуск ЛР3

Запустите PostgreSQL и MinIO из Docker Compose основного проекта. В PowerShell из корня этой версии укажите отдельную базу данных, затем запустите Go-сервер. Команда `createdb` нужна только для новой БД.

```powershell
docker exec container_loading_postgres createdb -U postgres containership_stage3_verify
$env:DATABASE_DSN = 'host=127.0.0.1 port=5433 user=postgres password=postgres dbname=containership_stage3_verify sslmode=disable'
$env:MINIO_BUCKET = 'containership-stage3-verify'
go run ./cmd/containership -addr 127.0.0.1:8093
```

API слушает `http://127.0.0.1:8093`. Браузерная форма доступна на `/containerships/add`. `currentCreator()` возвращает константу `fixedCreatorID = 1`. Middleware передаёт этот ID обработчикам, которые читают его через `identity(c)`. Вход и выход являются заглушками ЛР3.

## Два шага добавления

| Шаг | Сколько обязательных полей | Вход | Результат |
|---|---:|---|---|
| Далее | **3** | `name` — название до 150 символов. `image` — JPEG, PNG или WebP. `video` — MP4, WebM или MOV. Каждый файл до 50 МБ. Формат `multipart/form-data` | Сервер сохраняет файлы в MinIO и создаёт черновик. `POST /api/containerships` возвращает `201` |
| Опубликовать | **3** | `short_description` — описание до 500 символов. `capacity` — целое 1–100000 TEU. `draft` — осадка больше нуля и не больше 30 м. Формат JSON для API | `PUT /api/containerships/publish` возвращает `200`. Статус становится `published` |

Расширенный API создания также принимает необязательные `ship_type`, `capacity` и `draft`, а публикация принимает необязательный `ship_type`. Эти поля не входят в обязательные три поля на первом шаге веб-формы и в запросе 04 коллекции. Сервер сам задаёт `id`, `status`, `creator_id`, даты и пути к сохранённым файлам.

## Десять методов коллекции

| № | Метод и URL | Входные данные | Ответ |
|---:|---|---|---|
| 01 | `POST /api/users/register` | JSON `login` 3–50 символов, `password` 8–72 байта, `name` до 100 символов | `201`, данные пользователя `id`, `login`, `name`. Занятый логин → `409` |
| 02 | `POST /api/users/auth` | Тело не требуется | `200`, `creator_id: 1`, `mode: "fixed_creator"` |
| 03 | `GET /api/containerships` | Query `minCapacity` и `maxCapacity`, целые TEU. Пример `8000` и `20000` | `200`, опубликованные карточки с `is_creator` 0/1 |
| 04 | `POST /api/containerships` | `multipart/form-data`: `name`, `image`, `video` | `201`, `data.id`, `status: "draft"`, пути к медиа. При существующем черновике → `409` |
| 05 | `GET /api/containerships/draft` | Без параметров | `200`, черновик текущего создателя или `data: null` |
| 06 | `PUT /api/containerships/publish` | JSON `short_description`, `capacity`, `draft` | `200`, карточка со статусом `published`. Без черновика → `404` |
| 07 | `GET /api/containerships/feed` | Без параметров — первая карточка. Для перехода `id` и `next=true`. Допустимы `minCapacity`, `maxCapacity` | `200`, `containership`, `is_liked` 0/1, `like_count`, `has_next` |
| 08 | `POST /api/containerships/{id}/like` | ID в пути и JSON `{"liked":1}`. Значение `0` снимает лайк | `200`, `liked`, `like_count` |
| 09 | `DELETE /api/containerships/{id}` | ID опубликованной карточки создателя в пути | `200`, `id`, `deleted: true`. Недоступная запись → `404` |
| 10 | `POST /api/users/logout` | Тело не требуется | `200`, `mode: "fixed_creator"` |

Служебный `GET /api/media/{name}` выдаёт файл из MinIO и используется шаблонами. Он находится вне десятки методов бизнес-сценария. При ошибке API возвращает JSON с полем `error`.

## Таблицы PostgreSQL

| Таблица | Поля |
|---|---|
| `users` | `id` BIGINT PK, `name` VARCHAR(100), `login` VARCHAR(50) UNIQUE, `password_hash` VARCHAR(100) |
| `containerships` | `id` BIGINT PK, `name` VARCHAR(150), `ship_type` VARCHAR(80), `short_description` VARCHAR(500), `status` VARCHAR(20), `image_url` и `video_url` TEXT, `capacity` BIGINT, `draft` NUMERIC, `created_at` TIMESTAMP, `formed_at` TIMESTAMP, `creator_id` BIGINT FK → `users.id` |
| `containership_likes` | `id` BIGINT PK, `user_id` BIGINT FK → `users.id`, `containership_id` BIGINT FK → `containerships.id`. Пара (`user_id`, `containership_id`) уникальна |

`created_at` фиксирует создание, `formed_at` заполняется при публикации. Частичный уникальный индекс разрешает один черновик на создателя. Статусы меняются только по цепочке `draft → published → deleted`. Список и лента показывают опубликованные записи. Пароль хранится в виде bcrypt-хэша и не возвращается в ответах.
