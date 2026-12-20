# Каталог контейнеровозов

Сервис на Go и Gin для просмотра и публикации контейнеровозов. Вместимость указана в TEU, осадка — в метрах.

## Добавление

Перед «Далее» передаются **три поля**: название name, фото image и видео video. В API файлы обязательны. В HTML-форме можно оставить медиа по умолчанию.

В черновике вводятся четыре предметных поля: тип ship_type, описание short_description, вместимость capacity и осадка draft. Описание, вместимость и осадка обязательны для публикации, тип можно опустить. Эти четыре колонки допускают NULL до заполнения. formed_at — отдельное системное время публикации.

id, status, creator_id, formed_at и пути медиа определяет сервер. Файлы сохраняются в MinIO. Один пользователь имеет не более одного черновика. Удаление логическое, повторный лайк не увеличивает счётчик.

## HTTP методы

| № | Метод | URL | Вход | Выход |
|---|---|---|---|---|
| 01 Регистрация | POST | /api/users/register | JSON: login string, password string, name string | 201; data.id integer, data.login string, data.name string |
| 02 Аутентификация | POST | /api/users/auth | Без тела; заглушка с фиксированным создателем | 200; data.creator_id integer, data.mode string |
| 03 Список с фильтром | GET | /api/containerships | Query minCapacity?, maxCapacity? integer, TEU | 200; data array карточек, is_creator integer 0/1 |
| 04 Далее | POST | /api/containerships | multipart/form-data: name string, image file, video file | 201; data object карточки в статусе draft |
| 05 Черновик | GET | /api/containerships/draft | Без ID и тела. JWT не требуется | 200; data object карточки или null |
| 06 Опубликовать | PUT | /api/containerships/publish | JSON: short_description string, capacity integer, draft number, ship_type? string | 200; data object, status published, обновлённые поля |
| 07 Лента | GET | /api/containerships/feed | Query id? integer, next? boolean, minCapacity?, maxCapacity? integer | 200; data.containership object/null, is_liked integer 0/1, like_count integer, has_next boolean |
| 08 Лайк | POST | /api/containerships/{id}/like | Path id integer. JSON liked integer 0/1 | 200; data.liked integer 0/1, data.like_count integer |
| 09 Удаление | DELETE | /api/containerships/{id} | Path id integer; своя опубликованная карточка | 200; data.id integer, data.deleted boolean |
| 10 Деавторизация | POST | /api/users/logout | Без тела. JWT не требуется | 200; data.mode string |

Лента без id возвращает первую карточку. Для следующей используйте id и next=true. После последней выдаётся первая подходящая. Служебный GET /api/media/{name} возвращает двоичный файл и не входит в десять методов бизнес-сценария. Ошибка содержит error string.

## Доступ

Создатель зафиксирован константой fixedCreatorID = 1. Функция currentCreator() служит единственным источником идентификатора, middleware передаёт его в обработчики. Вход и выход являются заглушками. Redis не требуется.

## Таблицы PostgreSQL

### users

| Колонка | Тип | Назначение |
|---|---|---|
| id | BIGINT PK | идентификатор пользователя |
| name | VARCHAR(100) | имя |
| login | VARCHAR(50) UNIQUE | логин |
| password_hash | VARCHAR(100) | bcrypt-хэш, скрыт из JSON |

### containerships

| Колонка | Тип | Назначение |
|---|---|---|
| id | BIGINT PK | идентификатор карточки |
| name | VARCHAR(150) | название |
| image_url | TEXT | путь к фотографии |
| video_url | TEXT | путь к видео |
| ship_type | VARCHAR(80) NULL | тип; необязателен для черновика |
| short_description | VARCHAR(500) NULL | описание; заполняется при публикации |
| capacity | BIGINT NULL | вместимость, TEU; заполняется при публикации |
| draft | NUMERIC NULL | осадка, м; заполняется при публикации |
| status | VARCHAR(20) | draft → published → deleted |
| creator_id | BIGINT FK users.id | назначает сервер |
| formed_at | TIMESTAMPTZ NULL | системное время публикации, вычисляет сервер |

### containership_likes

| Колонка | Тип | Назначение |
|---|---|---|
| id | BIGINT PK | идентификатор отметки |
| user_id | BIGINT FK users.id | автор отметки |
| containership_id | BIGINT FK containerships.id | карточка. UNIQUE(user_id, containership_id) |

## Запуск

PostgreSQL 16, MinIO и Redis 7 описаны в docker-compose.yml. Запустите существующие контейнеры, задайте DATABASE_DSN и выполните go run ./cmd/containership -addr :8093. Если контейнеры уже созданы, используйте docker start с их именами. Миграции находятся в migrations. Перед изменением существующей БД сделайте резервную копию.

## Форматы данных и ограничения

Ответ успешного запроса обёрнут в `data`, ошибка имеет вид `{"error":"описание"}`.
Карточка содержит `id: integer`, `name: string`, `ship_type: string`, `short_description: string`,
`capacity: integer`, `draft: number`, `status: string`, `image_url: string`, `video_url: string`,
`creator_id: integer`, `formed_at: string(date-time) | null`, `like_count: integer`.
Список возвращает `data: array` и добавляет каждой карточке `is_creator: integer (0/1)`.
Лента возвращает `data: {containership: object | null, is_liked: integer (0/1), like_count: integer, has_next: boolean}`.
GET черновика возвращает карточку либо `data: null`.

Перед «Далее» разрешены только текстовое поле `name` и два файловых поля `image`, `video`.
Передача `capacity`, `draft`, `ship_type`, `short_description` или системных полей на первом шаге возвращает 400.
API требует файлы; браузерная форма может использовать медиа по умолчанию. URL файлов с клиента не принимаются.
В PostgreSQL четыре предметных поля нового черновика равны NULL; в JSON модели пустые строки и нули означают, что значения ещё не заполнены.

Публикация принимает JSON:

```json
{"ship_type":"Post-Panamax","short_description":"Контейнеровоз для морских перевозок.","capacity":18000,"draft":14.5}
```

`ship_type` можно опустить. `short_description` обязателен, `capacity` — целое от 1 до 100000,
`draft` — конечное число от 0.01 до 30 метров. Ограничения проверяет сервер.
`id`, `creator_id`, `status`, `formed_at` и имена медиа назначает сервер.
Отмена публикации в черновик не предусмотрена; удаление меняет статус published на deleted.
Повторный `liked=1` не добавляет вторую отметку; `liked=0` снимает её.
В публичный список и ленту попадают только published. Лента циклическая в пределах фильтра.

Основные ошибки: 400 — входные данные, 404 — нет своей записи,
409 — уже есть черновик или занят логин, 503 — недоступны обязательные хранилища.
Служебный GET `/api/media/{name}` не входит в десять бизнес-методов.
