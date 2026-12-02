// Package api defines the HTTP routes of the Ledger (router.go), the request/response logging middleware, the panic
// recovery, the health check and the server startup. The handlers live in packages/handlers and are wired, together with
// the services and repositories, by packages/container.
//
// Responses are the JSON of the domain entities. Since they have no json tags, fields are serialized in
// PascalCase (ID, FreeBalance, OwnerID...). Error responses are plain text with the error message.
//
// # Security and limits
//
// The API has no authentication or authorization yet: it must only be exposed on a private network, never directly to the
// internet. The requests have the following protections:
//
//   - The request body is limited to 1 MiB (413 above it), and the HTTP server has read header, read, write and idle timeouts.
//   - Every identifier may be sent in any format accepted as an UUID (upper-case, braces, urn prefix, no hyphens); it is
//     converted to the canonical lower-case form before being compared or locked. Invalid ones answer 400.
//   - Free-text inputs (asset name, external account fields, description, referenceId and query filters) with control
//     characters (including NUL) or invalid UTF-8 are rejected with 400.
//   - 500 responses have the generic text "internal server error": the real error, including the ones of PostgreSQL, is only
//     written to the logs, and no 4xx response carries a database error.
//   - The request logs mask the values of the sensitive fields (uniqueIdentifier, accountNumber, iban, bic, routingCode,
//     branchCode, cryptoAddress, cryptoMemo...) at any depth of the body and in the query parameters, case-insensitively;
//     bodies that are not JSON or are larger than 64 KiB are omitted. The database logs are parameterized ($1, $2...) and only written in development.
//     Error messages do not carry owner documents.
//
// # Swagger
//
// The Swagger UI and the OpenAPI 3.1 specification are exposed without authentication, only when APP_ENV is exactly "dev".
// The specification is built at startup (openapi.go) from the documentation of each route (handlers.RouteDocs) and, by
// reflection, from the types and tags of the request structs and domain entities, so there is nothing to generate. A route
// cannot be registered without its documentation.
//
// # Routes
//
//	Method  Route              Description
//	GET     /health            Health check
//	GET     /docs              Swagger UI, only in development (its static files are in /docs/*any)
//	GET     /docs.json         OpenAPI specification, only in development
//	POST    /owner             Creates an owner
//	POST    /asset             Creates an asset and its ledger accounts of the chart of accounts
//	POST    /asset-price       Records a quote of an asset in a quote asset
//	POST    /account           Creates an external account (bank account or crypto address) of an owner
//	POST    /wallet            Creates a wallet, creating its owner when it does not exist yet
//	GET     /wallets           Lists wallets. Filters: id, status, walletType, assetId, ownerId
//	GET     /wallet/:id        Gets a wallet with its asset, owner and external account
//	DELETE  /wallet/:id        Deactivates the wallet (INACTIVE), preserving its history
//	POST    /transaction       Creates and processes a transaction
//	GET     /transactions      Lists transactions. Filters: id, status, transactionType, sourceWalletId, destinationWalletId
//	GET     /transaction/:id   Gets a transaction with its wallets and their owners
//
// # Creating an owner
//
//	curl -X POST http://localhost:3000/owner \
//	  -H 'Content-Type: application/json' \
//	  -d '{ "uniqueIdentifier": "123.456.789-09", "ownerType": "INDIVIDUAL", "countryCode": "BR" }'
//
// The fields are the same of the owner of a wallet (see below). It answers 201 with the owner, 400 for an invalid owner
// and 409 when an owner with the same unique identifier already exists (checked before the insert and also when a
// concurrent request inserts it first).
//
// # Creating an asset
//
//	curl -X POST http://localhost:3000/asset \
//	  -H 'Content-Type: application/json' \
//	  -d '{ "name": "Gold", "assetType": "CRYPTO", "status": "ACTIVE", "code": "gold", "decimalPlaces": 4 }'
//
// Request fields:
//
//   - name: required.
//   - assetType: FIAT, CRYPTO or UNBACKED.
//   - status: ACTIVE or INACTIVE.
//   - code: letters and digits, up to 10 characters; it is trimmed and converted to upper-case. It is unique: a
//     duplicated code answers 409.
//   - decimalPlaces: from 0 to 9, or to 18 for the assets of high unit value (only ETH). The amounts are int64, so a wallet holds
//     about 9.22 billion units with 9 places and only 9.22 with 18.
//
// In the same database transaction the ledger accounts of the chart of accounts are created, with the names and codes
// of the seed (BASE-CODE): 1001, 2001, 2002, 2003, 3101, 4001 and 5001 for FIAT and CRYPTO assets, and 2001, 2002, 2003,
// 3101 and 5002 for UNBACKED assets. Without them no transaction of the asset could be posted. It answers 201 with the
// asset, 400 for an invalid asset and 409 for a duplicated code.
//
// # Recording an asset price
//
//	curl -X POST http://localhost:3000/asset-price \
//	  -H 'Content-Type: application/json' \
//	  -d '{ "assetCode": "BTC", "quoteAssetCode": "USD", "price": 9500000, "recordedAt": "2026-11-12T00:00:00Z" }'
//
// Request fields:
//
//   - assetCode / quoteAssetCode: registered assets (404 when unknown, 400 when empty).
//   - price: positive integer, the value of one unit of the asset in the smallest unit of the quote asset.
//   - recordedAt: RFC3339, optional; the current time by default. It cannot be more than 5 minutes in the future (400).
//
// It answers 201 with the price, 400 for an invalid price and 404 for an unknown asset.
//
// # Creating an external account
//
//	curl -X POST http://localhost:3000/account \
//	  -H 'Content-Type: application/json' \
//	  -d '{ "ownerId": "<owner-uuid>", "kind": "CRYPTO", "countryCode": "BR", "cryptoNetwork": "ETH", "cryptoAddress": "0x..." }'
//
// Request fields:
//
//   - ownerId: an existing owner (404 otherwise).
//   - kind: BANK (requires currency and accountNumber or iban) or CRYPTO (requires cryptoNetwork and cryptoAddress).
//     A kind does not accept the fields of the other.
//   - countryCode: US, BR, EU or empty.
//   - Every text field is trimmed. Bank fields: currency (converted to upper-case, 3 letters), institutionName, branchCode, accountNumber, routingCode, iban, bic.
//     Crypto fields: cryptoNetwork, cryptoAddress, cryptoMemo.
//
// It answers 201 with the account, 400 for an invalid account and 404 for an unknown owner. The payment identifiers
// (AccountIdentifier, such as PIX keys) cannot be registered through the API yet.
//
// # Creating a wallet
//
//	curl -X POST http://localhost:3000/wallet \
//	  -H 'Content-Type: application/json' \
//	  -d '{
//	    "owner":  { "uniqueIdentifier": "123.456.789-09", "ownerType": "INDIVIDUAL", "countryCode": "BR" },
//	    "wallet": { "status": "ACTIVE", "walletType": "CHECKING_CUSTODY", "assetCode": "BRL" }
//	  }'
//
// Request fields:
//
//   - owner.id: an existing owner, as an alternative to the identity fields below (informing both is rejected with
//     400; an unknown id answers 404). The ids are canonicalized.
//   - ownerType: INDIVIDUAL or COMPANY.
//   - countryCode: US, BR, EU or empty (unknown). It is the jurisdiction of the owner document. Empty only finds
//     owners already registered: a new owner requires US, BR or EU.
//   - uniqueIdentifier: the owner document, with or without punctuation. The owner is looked up and
//     stored by the identifier COUNTRY:TYPE:DOCUMENT in uppercase, keeping only the letters and digits
//     of the document (e.g. "BR:INDIVIDUAL:12345678909"); an owner is created when none is found.
//     A new owner's document must be valid for the country and type: CPF (BR INDIVIDUAL) and CNPJ (BR COMPANY),
//     numeric or alphanumeric, with their check digits; SSN (US INDIVIDUAL) and EIN (US COMPANY) with 9 digits;
//     any document for EU. An invalid owner is rejected with 400.
//   - walletType: CHECKING_CUSTODY, SAVINGS, INVESTMENT, CRYPTO_CUSTODY, CHECKING_EXTERNAL or CRYPTO_EXTERNAL.
//     Invalid wallets are rejected with 400.
//   - wallet.accountId: optional external account (created by POST /account). CHECKING_EXTERNAL and CRYPTO_EXTERNAL
//     wallets require it. The account must exist (404), belong to the owner of the wallet (400, so the owner must
//     already exist) and have the kind of the wallet type: a BANK account for CHECKING_EXTERNAL and a CRYPTO account
//     for CRYPTO_EXTERNAL (400).
//   - assetCode must reference an asset already registered in the database (404 when unknown, 400 when empty) and
//     the asset must be ACTIVE (400).
//   - Everything is validated before a new owner is created, and the new owner is created in the same database transaction
//     as its wallet, so a rejected request or a failure leaves no stray owner behind, and concurrent requests for the same new
//     owner share it.
//   - A pre-built uniqueIdentifier (COUNTRY:TYPE:DOCUMENT) has its document normalized again and must have the informed
//     ownerType and countryCode (400 otherwise).
//   - Every wallet starts with its three balances (free, reserved and hold) set to zero.
//
// # Creating a transaction
//
//	curl -X POST http://localhost:3000/transaction \
//	  -H 'Content-Type: application/json' \
//	  -d '{
//	    "amount": 10000,
//	    "transactionType": "TRANSFER",
//	    "sourceWalletId": "<source-wallet-uuid>",
//	    "destinationWalletId": "<destination-wallet-uuid>",
//	    "description": "Rent payment",
//	    "referenceId": "<external-operation-id>"
//	  }'
//
// Request fields:
//
//   - amount: integer in the smallest unit of the asset (10000 = BRL 100.00), up to 9223372036854775807 (int64; 400 above it).
//     JSON numbers above 2^53 lose precision in JavaScript clients, which happens from about 0.009 ETH (18 places). For REVERSAL it may be omitted
//     (the original amount is used) or must be equal to the original amount.
//   - transactionType: one of the types in the table below.
//   - sourceWalletId / destinationWalletId: source and destination wallets, according to the table below.
//   - reversalOriginId: required only for REVERSAL; the transaction to be reversed.
//   - description / referenceId: optional description and identifier of the external operation that
//     originated the transaction.
//
// Wallets accepted by each transaction type and its balance effect. Informed wallets must be active, distinct
// and hold the same asset, but they may have different wallet types and owners:
//
//	Type              Source                                  Destination                    Balance effect
//	DEPOSIT           not accepted (external origin)          required                       destination free += amount
//	WITHDRAWAL        required                                not accepted (external target) source free -= amount
//	TRANSFER          required                                required                       source free -> destination free, through hold
//	YIELD             optional (wallet that generated it,     required                       destination free += amount
//	                  not debited)
//	SALE              optional (buyer)                        required                       transfer with source; destination free += amount without it
//	FEE               required                                optional (revenue wallet)      transfer with destination; source free -= amount without it
//	PURCHASE          required                                optional (seller)              transfer with destination; source free -= amount without it
//	RESERVE/RELEASE   required                                not accepted                   free -> reserved / reserved -> free
//	HOLD/UNHOLD       required                                not accepted                   free -> hold / hold -> free
//	REVERSAL          not accepted (from the original)        not accepted (from original)   undoes the original effect
//
// # Reversing a transaction
//
// A REVERSAL is accepted only when the original transaction is COMPLETED, is not a reversal itself and was not
// reversed before. The reversal swaps the source and destination wallets of the original transaction; balance
// state changes (RESERVE, RELEASE, HOLD, UNHOLD) keep the same wallet, and the reversal of a YIELD leaves out the
// wallet that generated it, since that wallet was never debited.
//
//	curl -X POST http://localhost:3000/transaction \
//	  -H 'Content-Type: application/json' \
//	  -d '{ "transactionType": "REVERSAL", "reversalOriginId": "<transaction-uuid>", "description": "Wrong recipient" }'
//
// # Transaction errors
//
//	Status  When
//	400     Invalid input or wallets for the type, asset INACTIVE (every type, including reversals), inactive wallet, different assets, yield of a wallet that does not
//	        earn yield, reversal not allowed, WITHDRAWAL or FEE without destination of an UNBACKED asset, reversal of a
//	        transaction that has no posted ledger transaction
//	404     Wallet not found
//	422     Balance rule violated, such as insufficient balance or a wallet that would exceed the int64 limit
//	        (free, reserved and hold together; the message has the limit in units, e.g. 9.223372036854775807 ETH); or a ledger account needed by the posting is missing,
//	        inactive or misconfigured (ErrLedgerNotConfigured). The transaction is recorded as FAILED
//
// Transactions rejected after the validation (including the 400 cases of the ledger posting) are recorded as FAILED,
// leave the balances unchanged and generate no ledger records. Errors of the database roll everything back instead and
// answer 500.
//
// # Ledger posting
//
// A COMPLETED transaction always has a POSTED LedgerTransaction with balanced LedgerEntry records, persisted in the same
// database transaction as the wallets and the transaction. The entries mirror exactly how the balances change
// (X is the asset of the transaction; the accounts are BASE-X, see docs/chart-of-accounts.md). Entries of the accounts
// 2001, 2002 and 2003 carry the affected wallet (WalletID):
//
//	Type                        Entries (debit / credit)
//	DEPOSIT                     1001 / 2001 (destination)
//	WITHDRAWAL                  2001 (source) / 1001
//	TRANSFER, and FEE, PURCHASE 3 steps, 6 entries: 2001 (source) / 2003 (source); 2003 (source) / 2003 (destination);
//	and SALE with both wallets  2003 (destination) / 2001 (destination)
//	RESERVE / RELEASE           2001 / 2002 and 2002 / 2001 (same wallet)
//	HOLD / UNHOLD               2001 / 2003 and 2003 / 2001 (same wallet)
//	YIELD                       5001 / 2001 (destination); the source wallet is not touched
//	FEE without destination     2001 (source) / 4001
//	PURCHASE without destination 2001 (source) / 3101
//	SALE without source         3101 / 2001 (destination)
//	REVERSAL                    the entries of the original ledger transaction with inverted directions, in reverse order
//
// PURCHASE and SALE with a single wallet are each one half of an asset conversion, since a transaction has a single
// asset: the other half is recorded by the transaction of the other asset, through the bridge account 3101.
//
// UNBACKED assets (such as POINTS) have no 1001, 4001 and 5001: DEPOSIT and YIELD debit 5002 (issuing of points)
// instead of 1001/5001, while WITHDRAWAL and FEE without destination have no counterpart account and are rejected as an
// invalid transaction (400, FAILED). The reversal links the new ledger transaction to the original one
// (ReversalOriginID); the original transaction must have a POSTED ledger transaction, so transactions created before the
// posting existed (not backfilled) cannot be reversed (400).
//
// The ledger accounts are loaded by code inside the database transaction; they must exist and be ACTIVE, otherwise the
// transaction is FAILED with 422.
//
// A YIELD must be generated by a SAVINGS or INVESTMENT wallet: the source wallet when it is informed (the yield may then
// be credited to a wallet of another type), otherwise the destination wallet.
//
// Inactive wallets, wallets with different assets and a YIELD of a wallet that does not earn yield also leave the
// transaction recorded as FAILED.
// The wallets involved are locked with SELECT ... FOR UPDATE, always in the same order, and the original
// transaction of a reversal is locked as well, so concurrent operations neither leave inconsistent balances
// nor reverse the same transaction twice.
package api
