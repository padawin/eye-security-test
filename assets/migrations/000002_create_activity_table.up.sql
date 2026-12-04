CREATE TABLE activity (
	-- Import information
	import_id UUID NOT NULL, -- The import_id could be used to query the state of a given import
	import_file TEXT NOT NULL CHECK (import_file <> ''),
    row_identifier VARCHAR(32) NOT NULL PRIMARY KEY, -- The primary key is a concatenation of the row ID + the row date, see src/entities/activity.go
	original_row TEXT NOT NULL, -- Row received from the CSV
	enriched_row TEXT, -- Row received from the enrichment service
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);
