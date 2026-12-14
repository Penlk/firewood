-- One shared map. NULL boundaries retain the initial radii independently of the zone descriptions.
CREATE TABLE delivery_zones (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    boundaries jsonb CHECK (jsonb_array_length(boundaries) = 3),
    notes text[] NOT NULL CHECK (cardinality(notes) = 3)
);
