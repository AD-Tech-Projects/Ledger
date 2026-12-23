# Project Context — Ledger in Go

> Portuguese version: [project-overview.pt-br.md](./project-overview.pt-br.md). Both versions must be updated together.
>
> Sources: conversations of the ChatGPT project "Ledger em Go" (*Documentação para ledger em Go* and *Documentação para ledger em Go (1)*) and the repository code at commit `9ef1469`.
> For execution instructions, see the [`README.md`](../README.md).

Initial project documentation: [Ledger em Go](https://chatgpt.com/g/g-p-6aefd4b3f97c8191bc88b938025d71e8-ledger-em-go/project).

## 1. Purpose

Build a **financial system in Go** whose core is a **double-entry bookkeeping ledger**. The ledger is the source of truth of all financial movements.

Requirements of the original vision:

- Have a **consistent, traceable and auditable** financial ledger.
- Offer the user **one or more wallets** that respect the ledger.
- Work with **different assets**: fiat currencies, crypto assets and unbacked assets.
- Keep the **transaction history** and list it respecting the **privacy** of each wallet.
- Authenticate each user by **login (CPF/CNPJ) and password**.
- Use **cryptography and blockchain**, be **decentralized** and **auditable by any individual**, without exposing personal data.
- **Process large volumes** of data.

### Guiding principle

> The ledger is the financial source of truth. The wallet is the interface and the operational identity that gives access to the funds recorded in it. Blockchain can strengthen distributed verification, but it does not replace the accounting rules nor solve privacy by itself.

### Development order

1. **Financial domain and ledger rules**: double-entry bookkeeping, assets, reversals, invariants. ← *current phase*
2. **Persistence and transactions**: constraints, atomicity, balance consistency.
3. **Wallets and financial operations**: deposits, transfers, withdrawals, balance queries.
4. **Identity and authorization**: CPF/CNPJ login, secure passwords, permissions per wallet.
5. **Audit and cryptographic integrity**: immutable history, hashes, signatures and, later, blockchain.
6. **Scalability and decentralization**: replication, concurrency, asynchronous processing, partitioning, load tests.

Security, tests and observability accompany all phases. What is left for later is the complexity of blockchain, not the integrity of the records.

Among the next steps are the **Payments** service, which will manage the integrations with payment methods and platforms (section 6.8), and a _separate application for personal and banking data_, with its own database and encrypted data (section 6.9).

## 2. Current state (summary)

The project has a layered HTTP API (API → Handlers → Services → Domain → Repositories → PostgreSQL/GORM) that allows:

- creating, listing, querying and deactivating **wallets**, creating the **owner** automatically when it does not exist (looked up by the `COUNTRY:TYPE:DOCUMENT` identifier) or using an existing one (`owner.id`), optionally linking an **external account** (`wallet.accountId`);
- creating, listing and querying **transactions** of 12 types, which change the wallet balances and post the corresponding ledger entries inside an atomic database transaction;
- creating **owners**, **assets** (with the ledger accounts of the chart of accounts), **asset prices** and **external accounts** (`Account`).

The accounting entities (`LedgerAccount`, `LedgerTransaction`, `LedgerEntry`), the asset entities (`Asset`, `AssetPrice`) and the external account entities (`Account`, `AccountIdentifier`) are **modeled and mapped in the database**. Each `COMPLETED` transaction is also **posted to the ledger**, in the same database transaction that changes the balances: one `POSTED` `LedgerTransaction` with its balanced `LedgerEntry` records (sections 4.9 and 4.10 and [Posting of the operations](./chart-of-accounts.md#posting-of-the-operations)). Transactions created before the posting existed were not backfilled.

## 3. Architecture

| Layer | Package | Responsibility |
|---|---|---|
| API | `packages/api` | Gin routes, structured request/response logs with `requestId`, panic recovery, Swagger UI in development (`/docs`) |
| Handlers | `packages/handlers` | Decode the payload, call the services, map errors to HTTP status codes |
| Container | `packages/container` | Composition root: builds the repositories and the services once and hands them to the API (`API()`) and to the future queue consumers (`Consumers()`), which share the same instances |
| Services | `packages/services` | Use cases, validations, UUID generation, transaction control |
| Domain | `packages/domain` | Entities and enums |
| Persistence | `packages/infra/database/models` | GORM models and `ToDomain`/`FromDomain` conversion |
| Repositories | `packages/infra/database/repositories` | Generic `GormRepository[M, E]`: `Create`, `GetByID`, `FindOne`, `FindAll`, `Update`, `Delete`, `Transaction`, and the `ForUpdate` and `Join` query options |
| Migrations | `loader/`, `migrations/`, `atlas.hcl` | Schema generated by Atlas from the GORM models |

Modeling decisions:

- **The domain model is separate from the persistence model.** In the domain, relationships use an ID (`OwnerID string`) and an optional pointer (`Owner *Owner`). The pointer is only filled when the relationship is loaded (join/preload).
- **Optional IDs are pointers** (`*string`) when the relationship may not exist, such as the source of a deposit or the destination of a withdrawal. Optional fields must not exist just for convenience: whether they are required follows the rules of each `TransactionType`.
- **All IDs are UUIDs** and all models have `CreatedAt`, `UpdatedAt` and `DeletedAt` (soft delete).

## 4. Domain entities (`packages/domain`)

> The reference documentation of the entities, in English, is in [`packages/domain/doc.go`](../packages/domain/doc.go) (`go doc ./packages/domain`).

Associations between entities. In the relation `x:y`, each record of the second entity is linked to `x` records of the first, and each record of the first is linked to `y` records of the second. `0..1` indicates an optional link.

| Entity | Relation | Entity | Description |
|---|---|---|---|
| `Owner` | 1:N | `Wallet` | |
| `Owner` | 1:N | `Account` | |
| `Account` | 1:N | `AccountIdentifier` | |
| `Account` | 0..1:N | `Wallet` | Each wallet points to at most one external account (`AccountID`), but an account can be associated with several wallets |
| `Asset` | 1:N | `Wallet` | |
| `Asset` | 1:N | `AssetPrice` | As the quoted asset (`AssetID`) |
| `Asset` | 1:N | `AssetPrice` | As the quote asset (`QuoteAssetID`) |
| `Asset` | 1:N | `Transaction` | |
| `Asset` | 1:N | `LedgerAccount` | |
| `Asset` | 1:N | `LedgerEntry` | |
| `Wallet` | 0..1:N | `Transaction` | As source (`SourceWalletID`) |
| `Wallet` | 0..1:N | `Transaction` | As destination (`DestinationWalletID`) |
| `Transaction` | 0..1:N | `Transaction` | Reversals (`ReversalOriginID`) |
| `Transaction` | 1:0..1 | `LedgerTransaction` | At most one posting per transaction (`TransactionID`) |
| `LedgerTransaction` | 0..1:N | `LedgerTransaction` | Reversals (`ReversalOriginID`) |
| `LedgerTransaction` | 1:N | `LedgerEntry` | |
| `LedgerAccount` | 1:N | `LedgerEntry` | |

Rules of these associations that the database schema does not guarantee:

- The external account of a wallet must belong to the same owner as the wallet. This is validated on wallet creation (`validateWalletAccount`), but not by the database schema.
- A transaction can have several reversals in the database (including `FAILED` ones), but the service only accepts one `COMPLETED` reversal per original.
- The asset of a `LedgerEntry` must be the same as that of its `LedgerAccount`.

There are three different kinds of "account", and they must not be confused:

| Entity | Represents | Belongs to | Stores a balance? |
|---|---|---|---|
| `Wallet` | The owner's position in an asset **inside the platform** | An owner | Yes (operational projection) |
| `Account` | **External** account of the owner (bank or crypto address) | An owner (can serve several wallets) | No |
| `LedgerAccount` | Account of the accounting **chart of accounts** | The system | No (calculated from the entries) |

### 4.1 `Owner`: owner

The natural person (ownerType: `INDIVIDUAL`) or legal entity (ownerType: `COMPANY`) that owns the wallets and external accounts. It used to be called `AccountHolder` and was renamed to `Owner` because it owns several wallets and external accounts, and not a single account.

- `CountryCode`: country (jurisdiction) of the owner's document, of the `CountryCode` type shared with `Account`: `US`, `BR`, `EU` or `COUNTRY_UNKNOWN`, represented by an empty string. In the database it is `NOT NULL` with default `''` (unknown), so that the existing owners remain valid.
- `UniqueIdentifier`: unique document (CPF/CNPJ in Brazil, SSN/EIN in the US), with a unique index in the database. The identifier format is `COUNTRY:TYPE:DOCUMENT` (e.g. `BR:INDIVIDUAL:12345678909`), where `COUNTRY` is the `CountryCode`, `TYPE` is the `OwnerType` and `DOCUMENT` is the normalized document, without punctuation, spaces or symbols (only letters and digits). The whole identifier is converted to uppercase, so `ab12` and `AB12` generate the same value. The identifier is built by `resolveOwnerUniqueIdentifier` (in `services/owner_validate.go`), shared by the creation (`Create`), the lookup (`FindByUniqueIdentifier`, which receives the country, the type and the document) and the wallet creation. A value that already has three parts separated by `:` is a pre-built identifier: its document is normalized again and its country and type must be the informed ones, otherwise it is rejected with `400`. The unknown country is accepted on lookup (legacy owners, `:TYPE:DOCUMENT`). The unique index covers only the owners that were not deleted (`WHERE deleted_at IS NULL`), so a soft-deleted owner does not block a new registration. The API receives the document with or without punctuation, together with `ownerType` and `countryCode`. It is sensitive personal data: it must be normalized and never appear in public audit records. The plan is to store it encrypted in a separate application, with a deterministic HMAC to check uniqueness (section 6.9).
- **Validation on creation** (`validateOwner`, in `services/owner_validate.go`): `OwnerType` must be `INDIVIDUAL` or `COMPANY`, `CountryCode` must be `BR`, `US` or `EU` (a new owner does not accept `COUNTRY_UNKNOWN`, because the document format depends on the country), the identifier must have the country and type of the owner, and the document must be valid for them:

  | Country | `INDIVIDUAL` | `COMPANY` |
  |---|---|---|
  | `BR` | CPF: 9 alphanumeric characters and the two check digits | CNPJ: 12 alphanumeric characters (the alphanumeric CNPJ is in force since July 2026) and the two check digits |
  | `US` | SSN: 9 digits, without area `000`, `666` or `9XX` (ITIN is not accepted), group `00` or serial `0000` | EIN: 9 digits |
  | `EU` | Any non-empty document (the EU has no common document) | Any non-empty document |

  In the CPF and the CNPJ, the letters come before the check digits, which are always numeric. Each character is worth its ASCII code minus 48 (digits keep their value, and `A` = 17), so numeric-only documents are validated by the same rule. Documents with all characters equal (e.g. `111.111.111-11`) are rejected. An invalid owner is rejected with `400`. The lookup by identifier still accepts `COUNTRY_UNKNOWN`, to find owners that are already registered.
- The `Owner` is not an authentication identity. Login and password will be a separate responsibility.
- **Creation** (`POST /owner`, `OwnerService.Create`): an owner with the same unique identifier is rejected with `409`, checked before the insert and also when a concurrent insert violates the unique index (the repository exposes it as `repositories.ErrDuplicatedKey`, so the services do not depend on the database driver). The wallet creation finds the owner by the identifier or by `owner.id`, and creates it when it does not exist.

### 4.2 `Wallet`: wallet

The financial position of an owner in **a single asset** inside the platform, for example "João's BRL wallet". It used to be called `Account` and was renamed so as not to be confused with [Account (External Account)](#43-account-external-account) or `LedgerAccount`.

- **One asset per wallet.** Whoever has BRL and BTC has two wallets. This makes it easier to validate, post and reconcile.
- **Uniqueness by `ASSET:OWNER:TYPE` among the active wallets** (planned, not yet guaranteed by the database or by the service). An owner can have several wallets of the same asset, as long as they are of different types: one `CHECKING_CUSTODY` and one `SAVINGS` in BRL, but not two `ACTIVE` `SAVINGS` in BRL. The status is part of the rule: `INACTIVE` wallets do not count, so after deactivating a wallet the owner can create another one of the same asset and type, and the history of the deactivated one is preserved. Reactivating a wallet will only be allowed if there is no other `ACTIVE` one with the same `ASSET:OWNER:TYPE`. In the database, it will be a partial unique index on `wallets`: `UNIQUE (asset_id, owner_id, type) WHERE status = 'ACTIVE' AND deleted_at IS NULL`. A regular index with the status as a fourth column would not work, because it would prevent having two `INACTIVE` wallets with the same `ASSET:OWNER:TYPE` and would make the deactivation of the second one fail.
- **Balances**, as integers in the smallest unit of the asset. The three states are mutually exclusive, so the total is their sum:

  | Balance | Meaning |
  |---|---|
  | `FreeBalance` | Available to be moved |
  | `ReservedBalance` | Committed to an ongoing operation (e.g. scheduling, future obligation) |
  | `HoldBalance` | Temporarily blocked by a restriction or review (e.g. dispute). It is also the intermediate state of transfers |

- The balances are a **projection**, not the source of truth. They must be able to be rebuilt from the ledger entries and reconciled with them.
- `Type` (`WalletType`) defines **what** the wallet is **for**. `Asset.Type`, in turn, defines **what** it holds.

  | Constant | Value | Meaning | External account |
  |---|---|---|---|
  | `WALLET_CHECKING_CUSTODY` | `CHECKING_CUSTODY` | Like a checking account: deposits, withdrawals and internal transfers, without yields | Optional, to receive funds |
  | `WALLET_CHECKING_EXTERNAL` | `CHECKING_EXTERNAL` | Payments to bank accounts outside the platform | Required |
  | `WALLET_SAVINGS` | `SAVINGS` | Like a savings account: funds that can earn yield, for example by the CDI rate | Not accepted |
  | `WALLET_INVESTMENT` | `INVESTMENT` | Investment positions; movements depend on maturity, redemption, the security and the asset | Optional |
  | `WALLET_CRYPTO_CUSTODY` | `CRYPTO_CUSTODY` | Custody of a crypto asset inside the platform, without yields | Not accepted |
  | `WALLET_CRYPTO_EXTERNAL` | `CRYPTO_EXTERNAL` | Transfers to a crypto wallet outside the platform | Required (crypto address) |

  The external account rule is validated on wallet creation (`walletTypeAccountRules`, in `services/wallet_validate.go`), and an invalid wallet is rejected with `400`. A `YIELD` is only accepted when the wallet that generated the yield is `SAVINGS` or `INVESTMENT` (see section 5). The `*_EXTERNAL` wallets require the `accountId` of an external account (`POST /account`) of the same owner with the kind of the type: `BANK` for `CHECKING_EXTERNAL` and `CRYPTO` for `CRYPTO_EXTERNAL` (`validateWalletAccount`), and wallets of an `INACTIVE` asset are not created (`validateWalletAsset`). For `INVESTMENT`, where funds go after maturity or redemption depends on the security and the asset; see the business rules in section 5. `*_EXTERNAL` wallets are accepted for payments and transfers outside the platform, but not for yield or balance-state operations. The type does not change the ledger accounts used: all wallets of an asset use the same accounts of the [chart of accounts](./chart-of-accounts.md).
- `Status`: `ACTIVE` | `INACTIVE`. "Deleting" a wallet means deactivating it, which preserves the history.
- `Version`: reserved for optimistic locking (not applied yet).
- `AccountID`: external account of the wallet, used as the source of deposits and the destination of withdrawals and payments. It is required, optional or forbidden according to the `Type` (table above). A wallet points to at most one external account, and an external account can serve several wallets of the same owner.

### 4.3 `Account`: external account

The owner's financial account **outside the platform**. It is the source and the destination of the funds that enter and leave. The plan is to move its banking data and the payment keys to a separate application (section 6.9).

- It belongs to an `Owner` (`OwnerID`) and can be linked to several of their wallets (`wallets.account_id`). There is an index on `owner_id` + `currency` to query the accounts of an owner by currency.

- `Kind`: `BANK` (bank or payment institution) or `CRYPTO` (address on a blockchain). It defines which fields are filled.
- Bank fields: `Currency`, `InstitutionName`, `BranchCode` (branch), `AccountNumber`, `RoutingCode` (the country's clearing code), `IBAN`, `BIC/SWIFT`.
- Crypto fields: `CryptoNetwork`, `CryptoAddress`, `CryptoMemo` (memo/tag required by some networks).
- `CountryCode`: country of the account, of the `CountryCode` type shared with `Owner` (`US`, `BR`, `EU` or `COUNTRY_UNKNOWN`, represented by an empty string, e.g. crypto accounts).
- **Validation** (`validateAccount`, in `services/account_validate.go`): owner with a valid UUID, known country (accepts `COUNTRY_UNKNOWN`) and fields according to the `Kind`. A `BANK` account requires `Currency` and `AccountNumber` or `IBAN`, and a `CRYPTO` account requires `CryptoNetwork` and `CryptoAddress`. Neither kind accepts the fields of the other. It is called when an external account is created (`POST /account`), after converting the currency to upper-case, and the owner must exist (`404` otherwise). The payment keys cannot be registered through the API.

### 4.4 `AccountIdentifier`: payment key

An alias that addresses an `Account` on a payment rail without the full banking data, such as a **PIX key**.

- `Network`: `BR_PIX`, `EU_SEPA`, `US_WIRE`, `UNKNOWN`.
- `Type`: `PERSONAL_CODE` (CPF/SSN), `CORPORATE_CODE` (CNPJ/EIN), `PHONE`, `EMAIL`, `RANDOM`.

### 4.5 `Asset`: asset

Generalizes the former fixed list of currencies (`USD`, `EUR`, `BRL`). Wallets, transactions, ledger accounts and entries reference an asset. An asset is created by `POST /asset` (`validateAsset`: name, type, status, code with upper-case letters and digits up to 10 characters and 0 to 18 decimal places; a duplicated code is rejected with `409`), which also creates its ledger accounts in the same database transaction: `1001`, `2001`, `2002`, `2003`, `3101`, `4001` and `5001` for `FIAT` and `CRYPTO`, and `2001`, `2002`, `2003`, `3101` and `5002` for `UNBACKED`.

- `Type`: fiat currencies (`FIAT`) such as BRL, USD and EUR; cryptocurrencies (`CRYPTO`) such as BTC, ETH and USDT; unbacked assets (`UNBACKED`) such as `POINTS`.
- `DecimalPlaces`: the precision of the asset. Amounts are stored as `value × 10^DecimalPlaces` in `int64`, **never as float**. Examples: R$ 100.50 = `10050` (2 decimal places); 0.00000001 BTC = `1` (8 decimal places).
- **Balance limit.** The largest `int64` is `9223372036854775807`, about 9.22 quintillion in the smallest unit. It limits each transaction and the total of each wallet (free, reserved and on hold together):

  | Decimal places | Limit per wallet | Example |
  |---|---|---|
  | 2 | about 92 quadrillion | BRL, USD, EUR |
  | 6 | about 9.22 trillion | USDT |
  | 8 | about 92 billion | BTC |
  | 9 | about 9.22 billion | Limit accepted for new assets |
  | 18 | about 9.22 | ETH |

  ETH keeps its 18 places (wei), because a wallet with more than 9.22 ETH is considered unlikely. Whoever needs more has to split it between wallets. Other cryptocurrencies also use 18 places on their network, and for the ones of low unit value (e.g. SHIB) 9.22 units would be worth almost nothing. Validations:

  - **Asset creation** (`validateAsset`): at most 9 decimal places, except for the assets of high unit value listed in `highPrecisionAssets` (only ETH), which accept up to 18, the most an `int64` supports. A token with 18 places must be registered with at most 9, losing the smaller fractions.
  - **Credit to a wallet** (`validateWalletCapacity`): rejected with `422` and recorded as `FAILED` when the total of the wallet would exceed the limit, with the limit in units in the message. It applies to every type that credits a wallet, including reversals.
  - **Amount of a request**: a number above the limit is rejected with `400`, naming the field.

  Sums of several wallets or entries (e.g. the total of an account in the ledger) may exceed `int64`, so they must be done with `numeric` in the database or `big.Int` in Go. JSON numbers above 2^53 lose precision in JavaScript clients, which happens from about 0.009 ETH.
- Amounts of different assets are **never added together nor offset against each other**.

### 4.6 `AssetPrice`: price

Price history of an asset (`Asset`) expressed in another one (`QuoteAsset`), for example 1 BTC = R$ 350,000.00 on a date. It is used to calculate the **market value** of the wallets without changing their balances.

- `Price` is the value of **one unit** of the asset in the **smallest unit of the `QuoteAsset`**. In USD (2 decimal places), 1 BTC = US$ 95,000.00 is `9500000`. It must be positive (`validateAssetPrice`, in `services/asset_price_validate.go`, which also requires both assets and `RecordedAt`; it is called by `POST /asset-price`, which finds both assets by code (`404` when unknown) and uses the current time when `recordedAt` is omitted).
- The seed stores one price per asset in USD (the fiat currency most used for quotes), including `USD` quoted in itself (`100`). `POINTS` is derived from R$ 0.50 × the BRL price (US$ 0.18), that is, `9`. For small prices the integer in cents loses precision (BRL and POINTS).
- **Appreciation is not yield.** If 1 BTC goes from R$ 300 thousand to R$ 350 thousand, the owner's quantity stays the same and there is no transaction. A yield (`YIELD`) increases the **quantity** of assets and generates entries.

### 4.7 `Transaction`: business operation

A financial operation requested from the platform. It describes **what** happened: type, amount, asset, wallets and status. **How** it enters the accounting is the responsibility of the ledger (`LedgerTransaction` + `LedgerEntry`).

- Types (`TransactionType`), in three groups:

  | Group | Constant | Value | Meaning |
  |---|---|---|---|
  | Movements | `TRANSACTION_DEPOSIT` | `DEPOSIT` | Funds entering a wallet, usually coming from outside the platform |
  | | `TRANSACTION_WITHDRAWAL` | `WITHDRAWAL` | Funds leaving a wallet, usually going outside the platform |
  | | `TRANSACTION_TRANSFER` | `TRANSFER` | Transfer between two wallets of the platform |
  | | `TRANSACTION_REVERSAL` | `REVERSAL` | Reversal of a completed transaction (due to an error or dispute), with the opposite effect of the original |
  | Revenue, costs and trading | `TRANSACTION_YIELD` | `YIELD` | Yield from investments or from an interest-bearing balance. It increases the quantity of the asset |
  | | `TRANSACTION_FEE` | `FEE` | Fee charged for a service or operation |
  | | `TRANSACTION_PURCHASE` | `PURCHASE` | Purchase of an asset or service, paid by the source wallet |
  | | `TRANSACTION_SALE` | `SALE` | Sale of an asset or service, received by the destination wallet |
  | Balance state change | `TRANSACTION_RESERVE` | `RESERVE` | Reserve of balance for a scheduled operation or future obligation (free → reserved) |
  | | `TRANSACTION_RELEASE` | `RELEASE` | Release of the reserved balance (reserved → free) |
  | | `TRANSACTION_HOLD` | `HOLD` | Hold of balance due to a pending operation or dispute (free → on hold) |
  | | `TRANSACTION_UNHOLD` | `UNHOLD` | Release of the balance on hold (on hold → free) |

  The accepted wallets and the effect of each type on the balances are in section 5. The posting of each type is in [Posting of the operations](./chart-of-accounts.md#posting-of-the-operations).
- Status (`TransactionStatus`): `PENDING` → `COMPLETED` | `FAILED`. Transactions rejected by a business rule are also recorded, as `FAILED`.
- `SourceWalletID` and `DestinationWalletID` are optional, because not every operation has both sides.
- `ReferenceID`: identifies the operation or external event that originated the transaction (e.g. purchase order ID, payment schedule ID).
- `ReversalOriginID`: the original transaction, when this one is a reversal.
- A completed transaction is **never edited or deleted**. Errors are corrected with a reversal.

### 4.8 `LedgerAccount`: ledger account

An account of the **chart of accounts**. It defines how each movement is classified in the accounting.

- It is a **persistent** accounting category, created when the chart of accounts is configured (or when a new accounting need arises), and **not on each operation**. The same account, such as "Users' available balance", receives entries from thousands of wallets.
- **It does not store a balance.** The balance is calculated from its `LedgerEntry` records.
- `Type` (`LedgerAccountType`): the accounting nature of the account.

  | Constant | Value | Meaning | Normal direction | Code class |
  |---|---|---|---|---|
  | `LEDGER_ACCOUNT_ASSET` | `ASSET` | Asset: what the platform owns or holds in custody (e.g. reserves in banks and in crypto wallets) | `DEBIT` | `1` |
  | `LEDGER_ACCOUNT_LIABILITY` | `LIABILITY` | Liability: what the platform owes (e.g. the balances of the owners' wallets) | `CREDIT` | `2` |
  | `LEDGER_ACCOUNT_EQUITY` | `EQUITY` | Equity: the platform's own capital and the result of conversions between assets | `CREDIT` | `3` |
  | `LEDGER_ACCOUNT_REVENUE` | `REVENUE` | Revenue: what the platform earns (e.g. fees charged) | `CREDIT` | `4` |
  | `LEDGER_ACCOUNT_EXPENSE` | `EXPENSE` | Expense: what the platform spends (e.g. yields paid and points issued) | `DEBIT` | `5` |

  The class is the first digit of the base of the account code (see [Code ranges](./chart-of-accounts.md#code-ranges)).
- `NormalBalanceDirection`: the side that **increases** the account balance. `ASSET` and `EXPENSE` increase by `DEBIT`; `LIABILITY`, `EQUITY` and `REVENUE` increase by `CREDIT`. The field is used to **interpret** the balance, not to restrict entries: an asset account also receives credits. It must be compatible with `Type`, which is checked by `validateLedgerAccount` (in `services/ledger_validate.go`, together with status, code, name and asset). The reason why each type grows on one side is in the [accounting equation](#61-double-entry-bookkeeping).
- `Code` (unique) and `Name`. For example, `2001 - Users' available balance`.
- `AssetID`: each ledger account belongs to a single asset. Accounts with the same purpose are duplicated per asset, and, since `Code` is unique, each copy needs its own code (e.g. `2001-BRL`, `2001-USD`).
- `Status`: `ACTIVE` (accepts entries) | `INACTIVE`. It does not change when operations are posted.

The initial chart of accounts (code ranges, accounts, assets of each account and posting of the operations) is in [Initial Chart of Accounts](./chart-of-accounts.md).
Summary of the base accounts:

| Code | Account | Type | Normal balance |
|---|---|---|---|
| 1001 | Platform reserves | ASSET | DEBIT |
| 2001 | Users' available balance | LIABILITY | CREDIT |
| 2002 | Users' reserved balance | LIABILITY | CREDIT |
| 2003 | Users' balance on hold | LIABILITY | CREDIT |
| 3101 | Asset conversion | EQUITY | CREDIT |
| 4001 | Fee revenue | REVENUE | CREDIT |
| 5001 | Yield expenses | EXPENSE | DEBIT |
| 5002 | Points program expenses | EXPENSE | DEBIT |

### 4.9 `LedgerTransaction`: posting

The accounting record of a `Transaction`. It groups the entries generated by that operation.

- `TransactionID` is unique: one main posting per operation.
- `Status`: `PENDING` → `POSTED` | `FAILED`. This cycle is independent of the `Transaction` status.
- `PostedAt`: the moment of the posting.
- `ReversalOriginID`: the reversed posting, when this one is a reversal. The reversal reproduces the original entries with the directions inverted, and the net effect is zero.
- After `POSTED`, it is **immutable** (not enforced by the database yet). Every `COMPLETED` transaction has one `POSTED` ledger transaction, persisted in the same database transaction as the balances (`LedgerService`); `FAILED` transactions have none.

### 4.10 `LedgerEntry`: entry

An **immutable** debit or credit line in the ledger. This is where the **amounts** are kept.

- `Amount` is always positive. The side comes from `Direction` (`DEBIT` | `CREDIT`), in a single column instead of separate debit and credit columns.
- `AssetID` must be the same asset as the ledger account's.
- `Sequence` gives a deterministic order to the entries of the same `LedgerTransaction`, starting from 1. It is used for ordering, auditing, replay and detection of missing or duplicate entries. It is **not** the global chronological order of the ledger.
- `validateLedgerEntries` (in `services/ledger_validate.go`) checks the entries of a `LedgerTransaction`, each one with its ledger account loaded: all from the same posting, positive `Amount`, valid `Direction`, `ACTIVE` account of the same asset as the entry, and `Sequence` from 1 to the number of entries, without gaps or repetitions (in any order). It also requires at least two entries and, for each asset, Σ debits = Σ credits (compared with exact sums, which may exceed `int64`, since a transfer posts its amount 3 times).
- `WalletID` is the optional wallet affected by the entry. The entries of the users' balance accounts (`2001`, `2002` and `2003`) carry it, so a single ledger account holds the aggregate balance of all users while the entry identifies the individual wallet; the entries of the other accounts have no wallet. The balance of each wallet can be rebuilt from its entries.

## 5. Implemented concepts

- **Balances as integers in the smallest unit of the asset**, with three states: free, reserved and on hold.
- **Generic assets** (fiat, crypto, unbacked) with configurable precision. Wallets are created by the asset code.
- **Asset and price seed** (`make seed`): BRL, USD, EUR, BTC, ETH, USDT and POINTS with one USD price each, idempotent and separate from the schema migrations.
- **Initial chart of accounts seed** (`make seed`): 47 `LedgerAccount` records (one base account per asset, code `BASE-ASSET`, all `ACTIVE`), idempotent by `code` and according to the [Initial Chart of Accounts](./chart-of-accounts.md).
- **Each wallet holds a single asset** and is linked to an owner. The owner is created automatically when it does not exist, and its document is unique.
- **Owner validation**: type, country and document (numeric or alphanumeric CPF/CNPJ, with check digits; SSN/EIN), with `400` for an invalid owner (section 4.1).
- **Validations used by the creation flows**: owner, asset, external account by `Kind`, positive price, compatibility between `NormalBalanceDirection` and `Type` (also when the ledger accounts of a new asset are built), and entries (active account, same asset, `Sequence` without gaps, at least two entries and debits = credits per asset).
- **Six wallet types** (`WalletType`), with the external account rule of each type validated on creation: required in `CHECKING_EXTERNAL` and `CRYPTO_EXTERNAL`, forbidden in `SAVINGS` and `CRYPTO_CUSTODY`, optional in `CHECKING_CUSTODY` and `INVESTMENT`.
- **New wallets start with zero balances.** "Deleting" means deactivating (`INACTIVE`), and the soft delete preserves the history.
- **Transaction validations**: supported type, positive amount, wallets accepted by the type, distinct and active wallets of the same asset, and sufficient balance. The wallets can be of different types and owners, but a `YIELD` must be generated by a `SAVINGS` or `INVESTMENT` wallet: the source, when informed (the yield can then be credited to a wallet of another type), or the destination.
- **Two-step transfer via hold**: source free → source on hold → destination on hold → destination free. This prevents a transfer from being left halfway.
- **Wallets and effect of each transaction type** (`transactionWalletRules` and `applyTransaction`):

  | Type | Source | Destination | Effect |
  |---|---|---|---|
  | `DEPOSIT` | not accepted | required | destination: free += amount |
  | `WITHDRAWAL` | required | not accepted | source: free −= amount |
  | `TRANSFER` | required | required | source → destination (free balance) |
  | `YIELD` | optional (wallet that generated the yield; not debited) | required | destination: free += amount |
  | `SALE` | optional (buyer) | required | transfer or only a credit to the destination |
  | `FEE`, `PURCHASE` | required | optional (revenue or seller) | transfer or only a debit from the source |
  | `RESERVE` / `RELEASE` | required | not accepted | free ↔ reserved |
  | `HOLD` / `UNHOLD` | required | not accepted | free ↔ on hold |

- **Investment maturity and redemption (planned business rules)**: behavior depends on the security and the asset.
  - Stocks and crypto assets have no maturity period; funds leave through redemption.
  - Treasury securities and funds have a maturity date; when the term ends, the funds go directly to the owner's primary wallet for the same asset.
  - For RDBs (investment pots/savings jars), once the maturity date has passed, the amount moves to `FreeBalance` in the `INVESTMENT` wallet. The position remains recorded as an investment until the user redeems it, but the amount in `FreeBalance` does not earn yield.
  - Every user-requested redemption transfers the amount directly to the owner's primary wallet for the same asset. The redemption itself does not first release the amount to `FreeBalance` in the investment wallet.

  **Current implementation**: credits to an `INVESTMENT` wallet (deposits, yields and incoming transfers) go to `HoldBalance`. Validation rejects every outgoing transaction from the wallet, including `WITHDRAWAL`, and the system does not yet record maturity or maturity confirmation. Therefore, the rules above describe the intended behavior; the maturity and redemption flow still needs to be implemented.
- **Transaction reversal** (`REVERSAL`): requires `reversalOriginId` and a `COMPLETED` original that is not a reversal and has not been reversed. The amount is the same as the original. The reversal swaps source and destination (in balance state changes, it keeps the wallet; in the reversal of a `YIELD`, it leaves out the generating wallet, which was never debited) and applies the opposite effect. The link to the original is in `ReversalOriginID`.
- **Concurrency**: the wallets are locked with `SELECT ... FOR UPDATE`, always in the same ID order, and the original transaction of a reversal is also locked. This avoids inconsistent balances, deadlocks and duplicate reversals. It was tested with concurrent transfers against PostgreSQL.
- **Atomicity**: wallet locking, validation, balance updates and the recording of the transaction happen in a single database transaction. A transaction rejected after loading the wallets is recorded as `FAILED` in that same database transaction, without changing the balances. The ledger transaction and its entries are persisted in that same database transaction, and errors of the database roll everything back.
- **Complete transaction through the API**: `AssetID` comes from the wallets, and `Description`, `ReferenceID` and `ReversalOriginID` are informed in the request. Errors become `400` (invalid), `404` (wallet not found) and `422` (insufficient balance, or a ledger account missing or inactive: `ErrLedgerNotConfigured`).
- **Ledger posting** (`LedgerService`, `ledger_operations.go`): after the balance effect is applied in memory and before the wallets are saved, the entries that mirror it are built, validated (`validateLedgerAccount`, `validateLedgerEntries`) and then saved with the `POSTED` ledger transaction. The ledger accounts are loaded by code (`BASE-ASSET`) inside the database transaction. `PURCHASE` and `SALE` with a single wallet go through `3101`, and `UNBACKED` assets use `5002` for deposits and yields, rejecting `WITHDRAWAL` and `FEE` without a destination wallet (`400`, `FAILED`). A missing, inactive or invalid ledger account leaves the transaction `FAILED` (`422`).
- **Ledger reversal**: a `REVERSAL` posts the entries of the original ledger transaction with the directions inverted (same accounts, amounts and wallets), in the reverse order, linking the new ledger transaction to the original (`ReversalOriginID`). A transaction without a `POSTED` ledger transaction (created before the posting existed) is rejected with `400` and recorded as `FAILED`.
- **Creation endpoints**: `POST /owner`, `/asset`, `/asset-price`, `/account`, `/wallet` and `/transaction` (see [`packages/api/doc.go`](../packages/api/doc.go)), with `409` for duplicated owners and assets.
- **Composition root** (`packages/container`): `main.go` builds the container once from the database connection; `API()` and `Consumers()` lazily build and always return the same instance, over the same repositories and services. No consumer exists yet.
- **Input hardening**: identifiers in any UUID format are converted to the canonical form (lower-case, hyphenated) before being compared or locked, so an informed wallet is never ignored; free-text inputs (asset name, external account fields, `description`, `referenceId` and filters) reject control characters and invalid UTF-8 (`400`); the request body is limited to 1 MiB (`413`) and the server has read, write and idle timeouts.
- **Errors and logs**: `500` responses return a generic text, and the real error (including the PostgreSQL ones) is only logged; a database error while recording a `FAILED` transaction wins over the business error (`500` and rollback); the request logs mask the sensitive fields (section 6.9) and the GORM logger parameterizes the queries; the error messages do not carry documents. The API has no authentication yet and must only be exposed on a private network.
- **Balance overflow and inactive assets**: an increase that would exceed the `int64` limit of the wallet (section 4.5) is rejected in every balance operation (`422`, recorded as `FAILED`, wallets unchanged), and the transactions of an `INACTIVE` asset, of every type including reversals, are rejected with `400` (recorded as `FAILED`): the balances that remain cannot be moved or withdrawn while the asset is `INACTIVE`.
- **Atomic owner and wallet creation**: a new owner is created in the same database transaction as its wallet (`INSERT ... ON CONFLICT DO NOTHING` followed by a new lookup), so concurrent requests share a single owner and a rejected wallet leaves none behind. Deactivating a wallet locks it (`FOR UPDATE`) in a database transaction, so a concurrent balance change is not overwritten.
- **Other input rules**: the text fields of an external account are trimmed and the currency of a bank account must be 3 upper-case letters (repeated accounts are still allowed); an asset price cannot be recorded more than 5 minutes in the future (`400`).
- **Accounting, asset, price and external account entities** modeled in the domain and mapped in the database.
- **Generic repository** with filters by example, joins and transactions (`WithDB`).
- **Atlas migrations** generated from the GORM models and in sync with them.
- **Database constraints**: `CHECK` for positive amounts (`transactions.amount`, `ledger_entries.amount`), non-negative balances (`wallets`) and valid direction (`ledger_entries.direction`), in addition to `UNIQUE (ledger_transaction_id, sequence)`.
- **Observability**: structured log of each request and response (parameters, body, IP, `requestId`, status, duration) and logs with context per handler.
- **API documentation (Swagger)**: OpenAPI 3.1 specification built at startup from the documentation of each route (`RouteDocs`) and from the types and tags of the code, with [openapi-go](https://github.com/swaggest/openapi-go), and exposed without authentication: the Swagger UI in `/docs` and the specification in `/docs.json`. It is only exposed when `APP_ENV` is exactly `dev`: a missing or different value disables it.
- **Configuration by environment variables**, Docker Compose (PostgreSQL and Redis) and Makefile.
- **Unit tests** of the wallet balance operations (including errors), of the effect and reversal of each transaction type, of the preservation of the balances when the balance is insufficient and of the validation of the input and the wallets of each type.

## 6. Concepts: implemented and planned

Sections 6.1 (double-entry bookkeeping) and 6.2 (accounting reversals) describe rules that are **already implemented** (see section 5); the other sections are planned.

### 6.1 Double-entry bookkeeping

Every movement records **at least two entries**, and in each transaction **Σ debits = Σ credits, per asset**.

| Category | Increases with | Decreases with |
|---|---|---|
| Asset, Expense | Debit | Credit |
| Liability, Equity, Revenue | Credit | Debit |

The balance of a ledger account is **Debits − Credits** when the normal balance is `DEBIT`, and **Credits − Debits** when it is `CREDIT`.

#### Accounting equation

**Debit and credit are the two sides of an entry** (debit on the left, credit on the right), and not synonyms of "decrease" and "increase". The effect of each side depends on where the account sits in the accounting equation:

```
Assets = Liabilities + Equity
```

Revenue increases equity and expenses reduce it. Bringing both into the equation:

```
Assets + Expenses = Liabilities + Equity + Revenue
   (debit side)            (credit side)
```

- The accounts on the left side (`ASSET`, `EXPENSE`) increase with a debit.
- The accounts on the right side (`LIABILITY`, `EQUITY`, `REVENUE`) increase with a credit.
- Revenue and expense are on opposite sides because they have opposite effects on equity.
- Since each transaction posts the same amount on both sides (Σ debits = Σ credits), the equation always holds.

On the platform, the side of each account is as follows:

| Side | Account | Represents |
|---|---|---|
| Left | `1001` Platform reserves (asset) | The money that banks and custodians keep for the platform |
| Right | `2001`–`2003` Users' balances (liability) | What the platform owes to the owners |
| Right | `4001` Fee revenue | What the platform earns, which increases equity |
| Left | `5001` and `5002` Expenses | What the platform spends, which reduces equity |

The same side can increase one account and decrease another. The account type is what decides:

| Operation | Debit | Credit | Effect |
|---|---|---|---|
| Deposit of R$ 100 | `1001` (asset) | `2001` (liability) | Both **increase**: the platform has more money and owes more to the owner |
| Withdrawal of R$ 30 | `2001` (liability) | `1001` (asset) | Both **decrease** |
| Fee of R$ 2 | `2001` (liability) | `4001` (revenue) | What is owed to the owner decreases, and revenue increases |
| Yield of R$ 5 | `5001` (expense) | `2001` (liability) | The expense increases, and what is owed to the owner increases |

The position of assets on the debit side is a **historical convention** of double-entry bookkeeping, whose sides used to be called "Deve" (debit, "owes") and "Haver" (credit, "to have") in Portuguese. On each person's page, the debit recorded what they owed to the merchant (a right of the merchant, that is, an asset), and the credit recorded what they handed over to the merchant (a debt of the merchant, that is, a liability). The system would work with the sides inverted: what matters is that they are opposite and that both sides always match.

That is why a deposit is a **credit** to the owner's balance, just like the "account credit" in a bank statement. From the platform's point of view, the owner's balance is a debt to them, and liabilities increase with a credit.

Rules: balance, atomicity, immutability, reversal (instead of editing), separation by asset and traceability (every entry belongs to an identifiable transaction).

Conceptual posting of each operation (the implemented posting, with the three steps of a transfer, is in [Posting of the operations](./chart-of-accounts.md#posting-of-the-operations)):

| Operation | Debit | Credit |
|---|---|---|
| Deposit of R$ 100 | 1001 Platform reserves | 2001 Available (João's wallet) |
| Withdrawal of R$ 30 | 2001 Available (João's wallet) | 1001 Platform reserves |
| Transfer João → Maria | 2001 Available (João) | 2001 Available (Maria) |
| Reserve | 2001 Available (João) | 2002 Reserved (João) |
| Confirmation of the reserve | 2002 Reserved (João) | 2001 Available (Maria) |
| Yield of R$ 50 | 5001 Yield expenses | 2001 Available (João) |
| Fee | 2001 Available (João) | 4001 Fee revenue |

The real counterpart of a yield depends on its economic origin. It can be an obligation, a settlement account etc., not necessarily an expense. The recommendation is to have **separate ledger accounts per balance state** (available, reserved and on hold), to make reconciliation easier.

### 6.2 Accounting reversals

- Only posted transactions can be reversed, and **only once**. Implemented: a transaction without a posted `LedgerTransaction` is rejected with `400`.
- The reversal creates a new `Transaction` (`REVERSAL`) and a new `LedgerTransaction`, with the entries inverted. Both are linked by `ReversalOriginID`. The original remains intact.
- Fields that may be added: `ReversedBy` and `ReversalReason`.
- **Reversal is not cancellation.** A pending transaction is cancelled by releasing the reserved amount (status `CANCELLED`). A posted transaction needs a reversal.

### 6.3 Idempotency

An `IdempotencyKey` entity (`Key`, `OwnerID`, `Operation`, `RequestHash`, `TransactionID`, `Status` `PROCESSING|COMPLETED|FAILED`, `Response`, `ExpiresAt`) with `UNIQUE(owner_id, operation, key)`.

- If the key already exists and is completed, the previous response is returned.
- If the key already exists with a different `RequestHash`, the request is rejected.
- The key and the financial transaction are recorded atomically.

The plan is to start with transaction creation.

### 6.4 Concurrency

- Pessimistic locking is already implemented (see section 5).
- Use optimistic locking with `Wallet.Version` as a complement.
- Use `SERIALIZABLE` only where necessary, with a retry policy. The basic `CHECK` and `UNIQUE` constraints already exist (see section 5).
- Test simultaneous transfers.

### 6.5 Reconciliation and balance reconstruction

- **Balance**: validate Σ debits − Σ credits = 0 per asset in each posting (already validated by `validateLedgerEntries` before persisting).
- **Reconciliation** (`ReconciliationService`): compare the materialized balances (free, reserved, on hold) with the balances calculated by the ledger, generate divergence reports and **not** correct anything automatically.
- **Reconstruction** (`BalanceReconstructionService`): recalculate the balance of an account or wallet from the entries, ordered and interpreted by the normal balance, including at a past date.
- **Snapshots** (`BalanceSnapshot`: `LedgerAccountID`, asset, debit and credit balances, `LastEntrySequence`) to speed up reconstructions. Snapshots and materialized balances are **projections** and never replace the entries.

### 6.6 Immutable audit

- An `AuditLog` entity (`ActorID`, `EventType`, `EntityType`, `EntityID`, `Payload`, `PreviousHash`, `EventHash`, `CreatedAt`), with events such as `WALLET_CREATED`, `TRANSACTION_COMPLETED`, `TRANSACTION_REVERSED` and `LEDGER_ENTRY_POSTED`.
- **Hash chaining**: Hₙ = SHA256(Hₙ₋₁ + eventₙ), calculated over a canonical representation of the event.
- Forbid `UPDATE`/`DELETE` on posted entries and on audit events, with specific permissions in the database.
- Publish **checkpoints** of the hashes, signed or anchored on a blockchain, to detect the rewriting of the whole chain.
- Never include CPF, CNPJ, passwords or keys in public events.

### 6.7 Yields and appreciation

- Support both types, **in separate records**:
  - **Yield by quantity**: `YIELD` transaction with entries.
  - **Market appreciation**: calculated with `AssetPrice`, without entries.

### 6.8 Integration with the Payments service

One of the next steps is to integrate the Ledger with **Payments**, a separate service that will manage the integrations with the different payment methods and platforms:

- PIX;
- credit and debit cards;
- bank transfers (e.g. SEPA, wire, TED, DOC...);
- crypto asset wallets.

Division of responsibilities:

| System | Responsibility |
|---|---|
| Ledger | Wallets, balances, transaction rules and posting. It remains the financial source of truth and does not know the protocol of each payment method |
| Payments | Communication with banks, card processors and crypto networks: start charges and payments, follow their status and report the result to the Ledger |

Planned flows:

- **Inbound** (`DEPOSIT`): Payments confirms the receipt, and the Ledger credits the wallet.
- **Outbound** (`WITHDRAWAL` and the payments of the `CHECKING_EXTERNAL` and `CRYPTO_EXTERNAL` wallets): the Ledger reserves the balance and requests the payment from Payments. On confirmation, the reserved balance is debited. On failure, it is released.
- **Refund**: a returned or disputed payment (e.g. card chargeback) generates a `REVERSAL`, and the original transaction is not edited.

What the Ledger needs to have for this:

- Transactions that stay `PENDING` until the external confirmation and can be cancelled (`CANCELLED`). Today every transaction is completed or rejected in the request itself.
- The accounts for amounts in settlement (`11xx`) of the [chart of accounts](./chart-of-accounts.md#outside-the-initial-chart).
- Idempotency (section 6.3), because the same confirmation may arrive more than once.
- A link to the external payment. `ReferenceID` can already store the identifier generated by Payments.
- Reconciliation between the Ledger transactions and the Payments payments.

The Ledger must not receive or store card data.

To be defined: the form of communication (HTTP, events or both), the authentication between the services and what happens when Payments does not respond.

### 6.9 Personal and banking data in a separate application

The idea is to take the owners' personal data and the accounts' banking data out of the Ledger, keeping them in **another application, with a separate database and the data encrypted based on a salt and a secret**. This way, a leak of the Ledger database does not expose who the owners are, and the ledger can be audited without personal data. The name of this application has not been defined yet.

| Data | Today in the Ledger | Planned |
|---|---|---|
| Owner's document | `Owner.UniqueIdentifier`, in plain text | In the separate application, encrypted. The Ledger keeps only an opaque reference |
| Banking and crypto data of the external account | Bank and crypto fields of `Account`, in plain text | In the separate application, encrypted. The Ledger keeps only the account reference |
| Payment keys (CPF, phone, e-mail) | `AccountIdentifier.Value`, in plain text | In the separate application, encrypted |
| Owner type and country, wallets, balances and transactions | Ledger | Remain in the Ledger |

How to protect the data:

- **Secret**: a secret value of the application, kept outside the database (environment variable or secret vault) and never stored together with the data. Whoever obtains only the database cannot read the data.
- **Salt**: a random value per record, stored together with it. It is not secret. It makes the same document generate different results and gives each record its own key.
- **Encryption**: the key of each record is derived from the secret and the salt (e.g. HKDF), and the data is encrypted with an authenticated algorithm (e.g. AES-256-GCM, with a new nonce on each write). It must be reversible, because the banking data is read to make payments. A salted hash would not work.
- **Lookup and uniqueness**: since the salt changes on each record, the encrypted data cannot be used to look up an owner or to prevent duplicates. For this, a deterministic HMAC of `COUNTRY:TYPE:DOCUMENT` is also stored, with a secret different from the encryption one and a unique index. Without the secret, the HMAC cannot be tested against all possible CPFs, which a simple hash would allow.
- **Secret rotation**: each record stores the version of the secret used, so that it can be rotated gradually.
- **Access**: only authorized services read the data, and each read is recorded in the audit.

Impact on the Ledger:

- The document validation (`validateOwner`) and the use of `UniqueIdentifier` in the owner lookup move elsewhere or start using the opaque reference.
- The request logs already mask the sensitive fields (`uniqueIdentifier`, `accountNumber`, `iban`, `bic`, `routingCode`, `branchCode`, `cryptoAddress`, `cryptoMemo`...) at any depth of the body and in the query parameters, omit bodies that are not JSON or are too large, and the GORM logger parameterizes the queries, so the data stays out of the logs. The masked field names will change when the data moves to the separate application.
- The owners, accounts and keys already registered must be migrated, and the plain text columns removed.

To be defined: the name of the application, whether Payments reads the data directly from it or through the Ledger, how the secrets are stored and rotated, and how to delete an owner's data (LGPD/GDPR) without losing the financial history.

### 6.10 Later phases

- **Identity**: login by CPF/CNPJ and password with a secure hash (OWASP), sessions, authorization per wallet and history privacy. The protection of the document is in section 6.9.
- **Cryptography and blockchain**: signatures (Ed25519), consensus (references: Hyperledger Fabric, CometBFT, Ethereum), a publicly auditable ledger without personal data and integration with crypto networks.
- **Scale**: Kafka or asynchronous processing, partitioning, replication, distributed SQL (CockroachDB), analytical database (ClickHouse) and load tests.

### 6.11 Study references

TigerBeetle, Formance, Modern Treasury (ledger), PostgreSQL (isolation and locking), GORM (transactions and locking), Hyperledger Fabric, CometBFT, Ethereum, Go `crypto` package, OWASP Cheat Sheets, OpenID Connect and Apache Kafka.

## 7. Divergences between the code and the planned model

- Transactions created **before** the ledger posting existed have no `LedgerTransaction` or `LedgerEntry` (they were not backfilled) and, therefore, cannot be reversed (`400`).
- `PURCHASE` and `SALE` with a single wallet post only one half of the conversion between assets (through `3101`), since a transaction has a single asset. The system does not link the two halves.
- `WITHDRAWAL` and `FEE` without a destination wallet of an `UNBACKED` asset (such as `POINTS`) have no counterpart ledger account and are rejected (`400`, recorded as `FAILED`).
- `CHECKING_EXTERNAL` and `CRYPTO_EXTERNAL` wallets can be created, but are not used in payments and transfers to outside the platform yet, and the payment keys (`AccountIdentifier`) cannot be registered through the API.
- The `ASSET:OWNER:TYPE` uniqueness among the active wallets is not guaranteed yet: the same owner can have two `ACTIVE` wallets of the same asset and type.
- The ledger entries are not immutable in the database yet (`UPDATE` and `DELETE` are not blocked) and the wallet balances are not reconciled with the entries automatically. The seeds still write directly to the database, without going through the validations.
- Owners registered before the validation may have invalid documents or `COUNTRY_UNKNOWN`, and are still found by the lookup.
- The API has no authentication or authorization yet and must only be exposed on a private network (see section 6.10).

## 8. Checklist of features and concepts

### Domain foundations

- [x] Monetary representation as integers in the smallest unit of the asset (no float)
- [x] Generic asset entity (`Asset`) with type (fiat, crypto, unbacked) and decimal places
- [x] Single-asset wallet, linked to an owner
- [x] Balances separated into free, reserved and on hold
- [x] Distinction between `Wallet`, `Account` (external account) and `LedgerAccount` (ledger account)
- [x] Double-entry bookkeeping rules documented
- [x] Accounting entities modeled (`LedgerAccount`, `LedgerTransaction`, `LedgerEntry`)
- [x] Price entity modeled (`AssetPrice`)
- [x] External account and payment key entities modeled (`Account`, `AccountIdentifier`)
- [x] Seed of supported assets
- [x] Validate the `int64` limit: decimal places per asset, total balance of the wallet and amount of the request
- [x] Initial chart of accounts registered (`LedgerAccount` seed, see [`chart-of-accounts.md`](./chart-of-accounts.md))
- [x] Validate the compatibility between `NormalBalanceDirection` and `LedgerAccount.Type` (`validateLedgerAccount`, called when the ledger accounts of a new asset are created)
- [x] Validate the owner on creation: `OwnerType` (`INDIVIDUAL` | `COMPANY`), supported `CountryCode` (`BR`, `US` or `EU`) and non-empty document
- [x] Validate the document format according to the owner's country and type (check digits of CPF/CNPJ, numeric or alphanumeric, and SSN/EIN format)
- [x] Validate the external account fields according to the `Kind` (`validateAccount`, called by `POST /account`)
- [x] Validate that the `Price` of an asset price is positive (`validateAssetPrice`, called by `POST /asset-price`)
- [x] Validate that the asset of a `LedgerEntry` is the same as that of its `LedgerAccount` (`validateLedgerEntries`, called when posting each transaction)
- [x] Accept entries only in `ACTIVE` ledger accounts (`validateLedgerEntries`)
- [x] Validate that the `Sequence` of the entries of a `LedgerTransaction` starts at 1 and has no gaps (`validateLedgerEntries`)
- [x] External account rule per `WalletType` (required, optional or forbidden)
- [x] Accept `YIELD` only when the wallet that generated the yield is `SAVINGS` or `INVESTMENT` (the source, when informed, or the destination)
- [x] Lock the `INVESTMENT` balance until the redemption or maturity of the investment
- [x] Use `CHECKING_EXTERNAL` and `CRYPTO_EXTERNAL` in payments and transfers to outside the platform

### Persistence

- [x] PostgreSQL with GORM
- [x] Separation between domain and persistence models
- [x] Generic repository (CRUD, filters, joins, transactions)
- [x] Migration generation with Atlas from the GORM models
- [x] Atomic database transactions
- [x] UUIDs as identifiers
- [x] Unique owner document (unique index)
- [x] Soft delete and wallet deactivation
- [x] Versioned migration in sync with the current models
- [x] `UNIQUE (ledger_transaction_id, sequence)` in `ledger_entries`
- [x] `CHECK` constraints (amount > 0, valid direction, balances ≥ 0)
- [x] `ASSET:OWNER:TYPE` uniqueness among the `ACTIVE` wallets (partial unique index `UNIQUE (asset_id, owner_id, type) WHERE status = 'ACTIVE' AND deleted_at IS NULL` on `wallets`, with a validation error on creation and reactivation)
- [ ] Persist each investment made, including its date and time, amount, title, maturity period, yield and yield period, status (processing, settled, or failed), and redemption schedule/term (immediate, daily, monthly, semiannual, or annual); longer redemption terms correspond to higher yields

### Wallets and owners

- [x] Create a wallet, creating the owner when it does not exist
- [x] List wallets with filters
- [x] Query a wallet with asset, owner and external account
- [x] Deactivate a wallet preserving the history
- [x] New wallets with zero balances
- [x] Link an external account (`Account`) through the API, enabling `CHECKING_EXTERNAL` and `CRYPTO_EXTERNAL`
- [x] Validate that the external account of a wallet belongs to the same owner and has the kind of the wallet type
- [ ] Query, update and delete of external accounts, and CRUD of payment keys (only the creation of accounts exists)
- [x] Asset and price creation endpoints
- [x] Create owners, assets (with their ledger accounts), asset prices and external accounts through the API, with `409` for duplicated owners and assets
- [x] Reject the creation of wallets of `INACTIVE` assets

### Transactions

- [x] Create a transaction with validations (positive amount, distinct wallets, same asset, active, sufficient balance)
- [x] Two-step transfer via hold, without partial completion
- [x] Application of the 12 transaction types to the balances
- [x] Recording of rejected transactions as `FAILED`
- [x] List and query transactions with filters
- [x] Fill the transaction `AssetID` from the wallets
- [x] Inform `Description` and `ReferenceID` through the API
- [x] Use `ReservedBalance` in `RESERVE`/`RELEASE`
- [x] Deposits and withdrawals with a single wallet (without requiring two internal wallets)
- [x] Transactions with an optional wallet (`YIELD`, `SALE`, `FEE`, `PURCHASE`) and between wallets of different types
- [x] Reversal of completed transactions, linked to the original and without double reversal
- [x] `400`/`404`/`422` responses according to the type of transaction error
- [x] Reject `INACTIVE` assets and balance overflows in transactions
- [x] Record the external counterpart of deposits and withdrawals in the ledger (platform reserves `1001`)
- [ ] Investment maturity and redemption flow according to the security and asset
- [ ] Cancellation of pending transactions (`CANCELLED`)

### Accounting core (Milestone 1)

- [x] Generate `LedgerTransaction` and `LedgerEntry` for each transaction
- [x] Validate the balance debit = credit per asset
- [ ] Immutable entries (block `UPDATE`/`DELETE` after `POSTED`)
- [x] Reference to the affected wallet in `LedgerEntry`
- [x] Ledger accounts per balance state (available, reserved, on hold: `2001`, `2002` and `2003` in the chart of accounts seed)
- [x] Accounting reversals linked to the original, without double reversal
- [ ] Request idempotency (`IdempotencyKey`)
- [x] Pessimistic locking (`SELECT ... FOR UPDATE`) in a deterministic order
- [ ] Optimistic locking with `Wallet.Version`
- [ ] Balance reconstruction from the entry history
- [ ] Reconciliation between the materialized balances and the ledger
- [ ] Balance snapshots (`BalanceSnapshot`)

### Yields and appreciation

- [x] `YIELD` transaction type
- [x] Price modeling (`AssetPrice`)
- [x] Posting of yields (expense `5001`/`5002` × user liability `2001`; the obligation counterpart is not modeled)
- [ ] Calculation of the market value of the wallets from the prices

### Audit and observability

- [x] Structured logs of HTTP requests and responses with `requestId`
- [x] Logs with context per handler
- [ ] Immutable audit trail (`AuditLog`)
- [ ] Hash chaining of the audit events
- [ ] Checkpoints signed or anchored on a blockchain

### Tests

- [x] Unit tests of the wallet balance operations
- [x] Tests of the application of all transaction types
- [x] Tests of balance preservation on failure (insufficient balance and invalid transactions)
- [ ] Tests of the complete `TransactionService.Create` flow (`COMPLETED`/`FAILED` status and database rollback)
- [ ] Automated concurrency tests (today validated only manually, against a local PostgreSQL)
- [ ] Integration tests with a real database
- [ ] Tests of the handlers and the API

### Infrastructure

- [x] Configuration by environment variables
- [x] Docker Compose (PostgreSQL and Redis)
- [x] Makefile (run, build, test, migrations)
- [x] Health check
- [x] Composition root (`packages/container`) shared by the API and the future queue consumers
- [x] Request body limit (1 MiB), server timeouts and generic `500` responses, with the real errors only in the logs
- [x] API documentation (OpenAPI/Swagger) only in development mode
- [ ] Use of Redis (cache)
- [ ] Lint (`go vet`, `golangci-lint`) and CI

### Diagrams

- [ ] Draw the main flows in [Mermaid](https://mermaid.js.org/intro/) (e.g. transaction creation with the ledger posting, reversal, wallet creation with its owner and the integration with Payments), inside the Markdown documents so GitHub renders them
- [ ] Draw the database in [DBDiagram](https://dbdiagram.io/home) (DBML), with the tables, columns, indexes and relationships, kept in sync with the migrations

### Integration with Payments

- [ ] Define the communication and the authentication between the Ledger and Payments
- [ ] `PENDING` transactions until the Payments confirmation, with completion, failure and cancellation
- [ ] Accounts for amounts in settlement (`11xx`) in the chart of accounts
- [ ] Deposits confirmed by Payments
- [ ] Withdrawals and payments executed by Payments, with the balance reserved until the confirmation
- [ ] Refunds and disputes reported by Payments (`REVERSAL`)
- [ ] Reconciliation between the Ledger transactions and the Payments payments
- [ ] Payment methods in Payments: PIX, credit and debit cards, bank transfers and crypto asset wallets

### Personal and banking data in a separate application

- [ ] Define the name, the contract and the access control of the application
- [ ] Separate database for the personal and banking data
- [ ] Encryption of the owner, external account and payment key data based on salt and secret
- [ ] Deterministic HMAC of the document for lookup and uniqueness
- [ ] Keep the secrets outside the database, with versioning and rotation
- [ ] Replace the personal and banking data of the Ledger with opaque references and migrate the existing records
- [x] Mask personal and banking data in the request logs (and parameterize the database logs)
- [ ] Audit of the data reads

### Identity and security (phase 4)

- [ ] Login by CPF/CNPJ and password with a secure hash
- [ ] Authentication via JWT token or session, with expiration and renewal
- [ ] Authorization per wallet and history privacy

### Decentralization and scale (phases 5 and 6)

- [ ] Digital signatures of the operations
- [ ] Blockchain and distributed consensus
- [ ] Publicly auditable ledger without exposing personal data
- [ ] Asynchronous processing (Kafka), partitioning and replication
- [ ] Load tests for large volumes
