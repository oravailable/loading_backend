# Атрибуты контейнеровозов

Справочник `containership_attributes` содержит идентификатор, название и единицу измерения. Таблица `containership_attribute_values` содержит идентификаторы контейнеровоза и атрибута и текстовое значение. Составной первичный ключ исключает повтор пары.

Вместимость и осадка остаются числовыми полями контейнеровоза и синхронизируются с вертикальной таблицей. Тип хранится как атрибут «Тип контейнеровоза». При публикации дополнительные пары можно передать в массиве `attributes` существующего метода PUT /api/containerships/publish.

GET списка, ленты и черновика возвращают атрибуты в составе карточки. Отдельного HTTP-метода для атрибутов нет.

Проверка в Adminer

```sql
SELECT id, name, unit FROM containership_attributes ORDER BY id;
SELECT containership_id, attribute_id, value
FROM containership_attribute_values
ORDER BY containership_id, attribute_id;
```
