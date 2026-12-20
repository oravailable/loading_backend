# containerships — ЛР3

REST API на Go/Gin, GORM, PostgreSQL и MinIO. Предметные поля — вместимость (TEU) и осадка (м). В ЛР3 создатель фиксирован функцией currentCreator(), ID 1. Вход и выход являются заглушками.

Для запуска задайте DATABASE_DSN для отдельной базы PostgreSQL. MinIO по умолчанию доступен на 127.0.0.1:9000. Настройки MINIO_ENDPOINT, MINIO_ROOT_USER, MINIO_ROOT_PASSWORD и MINIO_BUCKET можно изменить. Запуск — go run ./cmd/containership -addr 127.0.0.1:8093.

## Методы

| Метод | URL | Вход | Выход |
|---|---|---|---|
| POST | /api/users/register | JSON login, password, name | 201, id, login, name |
| POST | /api/users/auth | без тела | 200, creator_id |
| GET | /api/containerships | minCapacity, maxCapacity: int | 200, data: массив |
| POST | /api/containerships | multipart name, image, video | 201, data: черновик |
| GET | /api/containerships/draft | без параметров | 200, data: черновик или null |
| PUT | /api/containerships/publish | JSON short_description, capacity, draft; ship_type необязателен | 200, data: опубликованная карточка |
| GET | /api/containerships/feed | id и next=true необязательны, minCapacity, maxCapacity | 200, карточка и признаки лайка |
| POST | /api/containerships/:id/like | JSON liked: 0 или 1 | 200, состояние лайка |
| DELETE | /api/containerships/:id | id в URL | 200, логическое удаление |
| POST | /api/users/logout | без тела | 200 |

## Таблицы

* users — id, name, login, password_hash.
* containerships — id, name, ship_type, short_description, capacity, draft, status, image_url, video_url, creator_id, created_at, formed_at.
* containership_likes — id, user_id, containership_id. Пара user_id и containership_id уникальна.

Коллекция для Postman находится в containerships.postman_collection.json. Для запроса 04 выберите файлы изображения и видео.
