-- Drop index "idx_owners_unique_identifier" from table: "owners"
DROP INDEX "idx_owners_unique_identifier";
-- Create index "idx_owners_unique_identifier" to table: "owners"
CREATE UNIQUE INDEX "idx_owners_unique_identifier" ON "owners" ("unique_identifier") WHERE (deleted_at IS NULL);
