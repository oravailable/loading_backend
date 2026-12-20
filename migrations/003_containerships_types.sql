-- Types for the existing sample cards; preserve explicitly entered values.
BEGIN;
ALTER TABLE containerships ADD COLUMN IF NOT EXISTS ship_type varchar(80);
UPDATE containerships AS c SET ship_type=v.ship_type
FROM (VALUES
 (1, 'MSC Aurora', 'New Panamax'),
 (2, 'One Spirit', 'New Panamax'),
 (3, 'One Triumph', 'ULCV'),
 (4, 'Atlantic Carrier', 'Post-Panamax'),
 (5, 'Northern Star', 'New Panamax'),
 (6, 'Blue Horizon', 'Post-Panamax'),
 (7, 'Ocean Pioneer', 'New Panamax'),
 (8, 'Draft Containership', 'Post-Panamax'),
 (9, 'Deleted Containership', 'Post-Panamax'),
 (10, 'Demo MSC Aurora', 'ULCV')
) AS v(id,name,ship_type)
WHERE c.id=v.id AND c.name=v.name AND COALESCE(trim(c.ship_type),'')='';
COMMIT;
