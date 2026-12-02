-- Modify "ledger_entries" table
ALTER TABLE "ledger_entries" ADD COLUMN "wallet_id" uuid NULL, ADD CONSTRAINT "fk_ledger_entries_wallet" FOREIGN KEY ("wallet_id") REFERENCES "wallets" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "idx_ledger_entries_wallet_id" to table: "ledger_entries"
CREATE INDEX "idx_ledger_entries_wallet_id" ON "ledger_entries" ("wallet_id");
