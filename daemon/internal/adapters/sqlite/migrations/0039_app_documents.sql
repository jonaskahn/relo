CREATE TABLE IF NOT EXISTS app_documents (
	namespace TEXT NOT NULL,
	id TEXT NOT NULL,
	schema_version INTEGER NOT NULL,
	body TEXT NOT NULL CHECK (json_valid(body) AND length(body) <= 262144),
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (namespace, id)
);
