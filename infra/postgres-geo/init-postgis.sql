CREATE ROLE tracking_user LOGIN PASSWORD 'tracking_dev_pass';
CREATE DATABASE tracking_db OWNER tracking_user;

REVOKE ALL ON DATABASE tracking_db FROM PUBLIC;
GRANT ALL ON DATABASE tracking_db TO tracking_user;

\connect tracking_db
CREATE EXTENSION IF NOT EXISTS postgis;
GRANT ALL ON SCHEMA public TO tracking_user;
