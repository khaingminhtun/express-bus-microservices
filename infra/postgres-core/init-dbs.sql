CREATE ROLE auth_user LOGIN PASSWORD 'auth_dev_pass';
CREATE ROLE fleet_user LOGIN PASSWORD 'fleet_dev_pass';
CREATE ROLE booking_user LOGIN PASSWORD 'booking_dev_pass';
CREATE ROLE notif_user LOGIN PASSWORD 'notif_dev_pass';

CREATE DATABASE auth_db OWNER auth_user;
CREATE DATABASE fleet_db OWNER fleet_user;
CREATE DATABASE booking_db OWNER booking_user;
CREATE DATABASE notif_db OWNER notif_user;

REVOKE ALL ON DATABASE auth_db FROM PUBLIC;
REVOKE ALL ON DATABASE fleet_db FROM PUBLIC;
REVOKE ALL ON DATABASE booking_db FROM PUBLIC;
REVOKE ALL ON DATABASE notif_db FROM PUBLIC;

GRANT ALL ON DATABASE auth_db TO auth_user;
GRANT ALL ON DATABASE fleet_db TO fleet_user;
GRANT ALL ON DATABASE booking_db TO booking_user;
GRANT ALL ON DATABASE notif_db TO notif_user;

\connect auth_db
GRANT ALL ON SCHEMA public TO auth_user;

\connect fleet_db
GRANT ALL ON SCHEMA public TO fleet_user;

\connect booking_db
GRANT ALL ON SCHEMA public TO booking_user;

\connect notif_db
GRANT ALL ON SCHEMA public TO notif_user;
