-- Additive extension: existing containership columns and flows stay unchanged.
BEGIN;

CREATE TABLE IF NOT EXISTS containership_attributes (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    unit VARCHAR(30) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS containership_attribute_values (
    containership_id BIGINT NOT NULL REFERENCES containerships(id) ON DELETE CASCADE,
    attribute_id BIGINT NOT NULL REFERENCES containership_attributes(id) ON DELETE CASCADE,
    value TEXT NOT NULL,
    PRIMARY KEY (containership_id, attribute_id)
);

INSERT INTO containership_attributes (name, unit) VALUES
    ('Тип контейнеровоза', ''),
    ('Вместимость', 'TEU'),
    ('Осадка', 'м')
ON CONFLICT (name) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'containerships' AND column_name = 'ship_type') THEN
        INSERT INTO containership_attribute_values (containership_id, attribute_id, value)
        SELECT c.id, a.id, c.ship_type FROM containerships c
        JOIN containership_attributes a ON a.name = 'Тип контейнеровоза'
        WHERE COALESCE(c.ship_type, '') <> ''
        ON CONFLICT (containership_id, attribute_id) DO NOTHING;
        ALTER TABLE containerships DROP COLUMN ship_type;
    END IF;
END $$;

INSERT INTO containership_attribute_values (containership_id, attribute_id, value)
SELECT c.id, a.id, c.capacity::text
FROM containerships c
JOIN containership_attributes a ON a.name = 'Вместимость'
WHERE c.status = 'published' AND c.capacity IS NOT NULL
ON CONFLICT (containership_id, attribute_id) DO NOTHING;

INSERT INTO containership_attribute_values (containership_id, attribute_id, value)
SELECT c.id, a.id, c.draft::text
FROM containerships c
JOIN containership_attributes a ON a.name = 'Осадка'
WHERE c.status = 'published' AND c.draft IS NOT NULL
ON CONFLICT (containership_id, attribute_id) DO NOTHING;

COMMIT;
