# containerships — ЛР2

Go, Gin, GORM, PostgreSQL. Каталог фильтруется в БД по вместимости TEU. Осадка хранится в метрах.

Создайте отдельную БД containership_stage2 в PostgreSQL. По умолчанию приложение подключается к 127.0.0.1:5433. Для другого подключения задайте DATABASE_DSN.

Запуск: go run ./cmd/containership

Откройте http://127.0.0.1:8084/containerships/feed

GET /containerships/feed — одна карточка, id и next=true выбирают следующую с возвратом к первой.
GET /containerships — каталог, minCapacity и maxCapacity задают фильтр.
GET /containerships/add — форма или существующий черновик.
POST /containerships/draft — создать черновик.
POST /containerships/publish — опубликовать черновик.
POST /containerships/delete — логическое удаление через SQL UPDATE.

Таблицы users, containerships, containership_likes создаются миграцией GORM. При первом запуске добавляются демонстрационные записи. Лайки только отображаются. Загруженные файлы на этом этапе не сохраняются. Недоступные URL заменяются локальными медиа.
