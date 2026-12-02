-- In-app path of what a notification is about (e.g. the request to handle),
-- so the bell can open it. Additive: older rows keep an empty link.
ALTER TABLE notifications ADD COLUMN link text NOT NULL DEFAULT '';
