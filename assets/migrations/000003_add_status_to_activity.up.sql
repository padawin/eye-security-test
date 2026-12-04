CREATE TYPE activity_status AS ENUM ('created', 'enriching', 'enriched', 'error', 'done');
CREATE TYPE activity_error_cause AS ENUM ('enrichment', 'analytics');

ALTER TABLE activity ADD COLUMN status activity_status NOT NULL DEFAULT 'created';
ALTER TABLE activity ADD COLUMN error_source activity_error_cause;
ALTER TABLE activity ADD COLUMN error TEXT;
