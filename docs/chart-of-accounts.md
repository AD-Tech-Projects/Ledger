# Initial Chart of Accounts

> Portuguese version: [chart-of-accounts.pt-br.md](./chart-of-accounts.pt-br.md). Both versions must be updated together.
>
> Ledger accounts (`LedgerAccount`). For the concept of a ledger account, see section 4.8 of the [Project Context](./project-overview.md).

## Conventions

- **One account per asset.** Each `LedgerAccount` belongs to a single asset (`AssetID`), and amounts of different assets are never added together. That is why each base account is created once for each asset where it makes sense: the seed creates them for the supported assets, and `POST /asset` creates them for each new asset, in the same database transaction (`1001`, `2001`, `2002`, `2003`, `3101`, `4001` and `5001` for backed assets; `2001`, `2002`, `2003`, `3101` and `5002` for unbacked ones).
- **Code.** Since `Code` is unique in the database, the code of each account is `BASE-ASSET`, for example `2001-BRL` and `2001-BTC`. The base identifies the purpose of the account, and the suffix identifies the asset.
- **Name.** It is the name of the base account followed by the asset in parentheses, for example `Saldo disponível dos usuários (BRL)` (users' available balance). The seed registers the names in Portuguese; this document shows them translated, with the registered name in italics in the [Accounts](#accounts) table.
- **Status.** All accounts are created as `ACTIVE`.
- **Balance.** The accounts do not store a balance. The balance is calculated from the entries (`LedgerEntry`) and interpreted by the normal direction: **debits − credits** when the direction is `DEBIT`, and **credits − debits** when it is `CREDIT`.
- **Individual wallet.** The accounts hold the total of all owners. The wallet of each entry is identified by the `WalletID` of `LedgerEntry`, filled in the accounts `2001`, `2002` and `2003`, without separate accounts per wallet or per `WalletType`.

## Code ranges

The base of the code has four digits and follows the hierarchy class → group → account. The meaning of each account type (`LedgerAccountType`) is in section 4.8 of the [Project Context](./project-overview.md#48-ledgeraccount-ledger-account).

| Position | Meaning | Values |
|---|---|---|
| 1st digit | Class: the account type (`LedgerAccountType`) | 1: `ASSET`, 2: `LIABILITY`, 3: `EQUITY`, 4: `REVENUE`, 5: `EXPENSE` |
| 2nd digit | Group within the type | `0` to `9` (e.g. `20xx` obligations to the owners, `31xx` conversion between assets) |
| 3rd and 4th digits | Sequential number of the account within the group | `01` to `99` |

Examples:

- `2003`: `2` liability, `0` obligations to the owners, `03` third account of the group (balance on hold).
- `3101`: `3` equity, `1` conversion between assets, `01` first account of the group.
- `5002`: `5` expense, `0` expenses with the owners, `02` second account of the group (points program).

Each type holds up to 10 groups, and each group up to 99 accounts. The `-ASSET` suffix is not part of the base: it only distinguishes the copies of the same account per asset.

Groups in use and reserved (the ranges marked as reserved have no accounts yet):

| Range | Type | Normal direction | Group |
|---|---|---|---|
| `10xx` | `ASSET` | `DEBIT` | Funds held in custody by the platform (reserves in banks and in crypto wallets) |
| `11xx` | `ASSET` | `DEBIT` | Reserved: amounts in settlement (deposits and withdrawals pending external confirmation) |
| `20xx` | `LIABILITY` | `CREDIT` | Obligations to the owners (wallet balances, by state) |
| `21xx` | `LIABILITY` | `CREDIT` | Reserved: other obligations (e.g. amounts to pass on to partners) |
| `30xx` | `EQUITY` | `CREDIT` | Reserved: the platform's own capital |
| `31xx` | `EQUITY` | `CREDIT` | Accounts for conversion between assets (trading) |
| `40xx` | `REVENUE` | `CREDIT` | Revenue from services (fees) |
| `41xx` | `REVENUE` | `CREDIT` | Reserved: revenue from trading (e.g. conversion spread) |
| `50xx` | `EXPENSE` | `DEBIT` | Expenses with the owners (yields and points program) |

## Accounts

Backed assets: `BRL`, `USD`, `EUR`, `BTC`, `ETH` and `USDT`. `POINTS` is the unbacked internal currency (1 point = R$ 0.50).

| Code | Account | Type | Normal direction | Assets | Description and usage |
|---|---|---|---|---|---|
| `1001` | Platform reserves (*Reservas da plataforma*) | `ASSET` | `DEBIT` | BRL, USD, EUR, BTC, ETH, USDT | Money and crypto assets that the platform keeps in banks and custody wallets on behalf of the owners. It is the counterpart of deposits (debit) and withdrawals (credit). It only changes when funds enter or leave the platform. `POINTS` is unbacked and has no reserve. |
| `2001` | Users' available balance (*Saldo disponível dos usuários*) | `LIABILITY` | `CREDIT` | All | The platform's obligation to the owners for the free balance of the wallets (`FreeBalance`). It is credited by deposits, yields, incoming transfers and purchases, and debited by withdrawals, fees, outgoing transfers and when the balance becomes reserved or on hold. |
| `2002` | Users' reserved balance (*Saldo reservado dos usuários*) | `LIABILITY` | `CREDIT` | All | Obligation for the balance committed to ongoing operations (`ReservedBalance`). Moved by `RESERVE` (credit, from `2001`) and `RELEASE` (debit, back to `2001`). |
| `2003` | Users' balance on hold (*Saldo retido dos usuários*) | `LIABILITY` | `CREDIT` | All | Obligation for the blocked balance (`HoldBalance`). Moved by `HOLD` and `UNHOLD`, and used as the intermediate step of transfers (source free → source on hold → destination on hold → destination free). |
| `3101` | Asset conversion (*Conversão de ativos*) | `EQUITY` | `CREDIT` | All | Bridge account for purchases and sales between different assets. In each asset, the operation closes with debits = credits without adding amounts of distinct assets: the delivered asset goes from `2001-X` to `3101-X`, and the received asset goes from `3101-Y` to `2001-Y`. The balance may be a debit in one asset and a credit in another; the difference between them, valued at the quoted prices, is the result of the conversions. A `PURCHASE` or `SALE` with a single wallet posts one half of the conversion, since a transaction has a single asset. |
| `4001` | Fee revenue (*Receita com tarifas*) | `REVENUE` | `CREDIT` | BRL, USD, EUR, BTC, ETH, USDT | Fees charged to the owners. Counterpart of `FEE` without a destination wallet: debit in `2001-X` and credit in `4001-X`. Unbacked assets have no `4001`, so their `FEE` without a destination wallet is rejected. |
| `5001` | Yield expenses (*Despesas com rendimentos*) | `EXPENSE` | `DEBIT` | BRL, USD, EUR, BTC, ETH, USDT | Yields paid to the owners (`YIELD`): debit in `5001-X` and credit in `2001-X`. When the yield comes from a partner (e.g. a bank that pays interest on a savings pot), the counterpart may be a receivable account instead of an expense. |
| `5002` | Points program expenses (*Despesas com programa de pontos*) | `EXPENSE` | `DEBIT` | POINTS | Issuing of points to the owners, as a cost of the loyalty program: debit in `5002-POINTS` and credit in `2001-POINTS`. It is also the counterpart of the `YIELD` of unbacked assets, which have no `5001`. |

Total: 47 accounts.

| Account | Quantity |
|---|---|
| `1001`, `4001` and `5001` | 6 each |
| `2001`, `2002`, `2003` and `3101` | 7 each |
| `5002` | 1 |

## Posting of the operations

`X` is the asset of the transaction.

| Operation | Debit | Credit |
|---|---|---|
| Deposit (`DEPOSIT`) | `1001-X` | `2001-X` |
| Withdrawal (`WITHDRAWAL`) | `2001-X` | `1001-X` |
| Transfer (`TRANSFER`), by step | `2001-X` (source), then `2003-X` (source → destination) | `2003-X`, then `2001-X` (destination) |
| Reserve / release (`RESERVE` / `RELEASE`) | `2001-X` / `2002-X` | `2002-X` / `2001-X` |
| Hold / unhold (`HOLD` / `UNHOLD`) | `2001-X` / `2003-X` | `2003-X` / `2001-X` |
| Yield (`YIELD`) | `5001-X` | `2001-X` |
| Fee without destination (`FEE`) | `2001-X` | `4001-X` |
| Purchase without destination (`PURCHASE`) | `2001-X` | `3101-X` |
| Sale without source (`SALE`) | `3101-X` | `2001-X` |
| `FEE`, `PURCHASE` and `SALE` with both wallets | The same entries of the transfer, by step | |
| Purchase of US$ 1.00 for R$ 5.51 | `2001-BRL` 551 and `3101-USD` 100 | `3101-BRL` 551 and `2001-USD` 100 |
| Issuing of points (`DEPOSIT` and `YIELD` of unbacked assets) | `5002-POINTS` | `2001-POINTS` |
| Reversal (`REVERSAL`) | The entries of the original with the directions inverted | |

- **Wallet.** The entries of `2001`, `2002` and `2003` carry the affected wallet (`WalletID`); the entries of the other accounts have no wallet.
- **Movements between wallets.** `TRANSFER`, and `FEE`, `PURCHASE` and `SALE` with both wallets, have 3 steps and 6 entries, mirroring how the balances change through the hold balance.
- **Unbacked assets.** They have no `1001`, `4001` and `5001`: `DEPOSIT` and `YIELD` debit `5002-X`, while `WITHDRAWAL` and `FEE` without a destination wallet have no counterpart account and are rejected (`400`, recorded as `FAILED`, balances unchanged).
- **Reversal.** It inverts the entries of the posted ledger transaction of the original (same accounts, amounts and wallets), in the reverse order, and links both (`ReversalOriginID`). A transaction without a posted ledger transaction (created before the posting existed, not backfilled) cannot be reversed.
- **Accounts.** They are loaded by code (`BASE-ASSET`) inside the database transaction and must exist and be `ACTIVE`; otherwise the transaction is `FAILED` (`422`).

## Outside the initial chart

- **Amounts in settlement (`11xx`).** They will be needed when deposits and withdrawals stay `PENDING` until the external confirmation (PIX, blockchain confirmations).
- **Conversion spread revenue (`41xx`).** It will be needed when conversions charge a margin over the quoted price.
- **Own capital (`30xx`).** It will be needed when the platform records its own capital or operates with its own balance.
