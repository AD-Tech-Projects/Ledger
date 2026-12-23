-- Create partial unique index "idx_wallet_active_owner_asset_type" to table: "wallets"
CREATE UNIQUE INDEX "idx_wallet_active_owner_asset_type" ON "wallets" ("type", "owner_id", "asset_id") WHERE (status = 'ACTIVE' AND deleted_at IS NULL);
