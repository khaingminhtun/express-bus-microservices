-- +goose Up
ALTER TABLE users
    ALTER COLUMN full_name SET DEFAULT '',
    ADD COLUMN phone TEXT UNIQUE,
    ADD COLUMN avatar_object_key TEXT,
    ADD COLUMN roles TEXT[] NOT NULL DEFAULT ARRAY['PASSENGER']::TEXT[];

UPDATE users SET roles = ARRAY['PASSENGER', role] WHERE role <> 'PASSENGER';

ALTER TABLE users
    DROP COLUMN role,
    ADD CONSTRAINT users_roles_check CHECK (
        roles @> ARRAY['PASSENGER']::TEXT[]
        AND roles <@ ARRAY['PASSENGER', 'GATE_OWNER', 'GATE_OFFICER', 'DRIVER', 'SUPER_ADMIN']::TEXT[]
        AND array_position(roles, NULL) IS NULL
    );

-- +goose Down
ALTER TABLE users ADD COLUMN role TEXT;
UPDATE users SET role = CASE
    WHEN 'SUPER_ADMIN' = ANY(roles) THEN 'SUPER_ADMIN'
    WHEN 'GATE_OWNER' = ANY(roles) THEN 'GATE_OWNER'
    WHEN 'GATE_OFFICER' = ANY(roles) THEN 'GATE_OFFICER'
    WHEN 'DRIVER' = ANY(roles) THEN 'DRIVER'
    ELSE 'PASSENGER'
END;

ALTER TABLE users
    ALTER COLUMN role SET NOT NULL,
    ADD CHECK (role IN ('PASSENGER', 'GATE_OWNER', 'GATE_OFFICER', 'DRIVER', 'SUPER_ADMIN')),
    ALTER COLUMN full_name DROP DEFAULT,
    DROP COLUMN roles,
    DROP COLUMN phone,
    DROP COLUMN avatar_object_key;
