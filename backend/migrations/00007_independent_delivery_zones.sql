-- Seed an unconfigured shop once. An explicitly saved empty array must stay empty.
INSERT INTO delivery_zones (notes) VALUES (ARRAY['', '', '']) ON CONFLICT (singleton) DO NOTHING;
ALTER TABLE delivery_zones ADD COLUMN zones jsonb;

-- Great-circle destinations at 64 bearings, starting due north, as in the original map.
WITH bearings AS (
    SELECT n, vertex, radians(60.218955) AS lat, 30.0 * n / 6371.0088 AS arc, 2 * pi() * vertex / 64 AS bearing
    FROM generate_series(1, 3) AS n CROSS JOIN generate_series(0, 63) AS vertex
), destinations AS (
    SELECT *, asin(sin(lat) * cos(arc) + cos(lat) * sin(arc) * cos(bearing)) AS dest_lat
    FROM bearings
), circles AS (
    SELECT n, jsonb_agg(jsonb_build_array(
        degrees(dest_lat),
        30.283807 + degrees(atan2(sin(bearing) * sin(arc) * cos(lat), cos(arc) - sin(lat) * sin(dest_lat)))
    ) ORDER BY vertex) AS boundary
    FROM destinations
    GROUP BY n
)
UPDATE delivery_zones AS old SET zones = (
    SELECT jsonb_agg(jsonb_build_object(
        'id', '00000000-0000-4000-8000-00000000000' || n,
        'name', 'Зона ' || n,
        'color', (ARRAY['#138258', '#c06b0a', '#3264bf'])[n],
        'price', NULL,
        'description', old.notes[n],
        'boundary', coalesce(old.boundaries -> (n - 1), circles.boundary)
    ) ORDER BY n)
    FROM circles
);

ALTER TABLE delivery_zones
    ALTER COLUMN zones SET NOT NULL,
    ADD CONSTRAINT delivery_zones_size CHECK (jsonb_array_length(zones) <= 50),
    DROP COLUMN boundaries,
    DROP COLUMN notes;
