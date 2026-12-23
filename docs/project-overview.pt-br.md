# Contexto do Projeto — Ledger em Go

> Versão em inglês: [project-overview.md](./project-overview.md). As duas versões devem ser atualizadas juntas.
>
> Fontes: conversas do projeto do ChatGPT "Ledger em Go" (*Documentação para ledger em Go* e *Documentação para ledger em Go (1)*) e o código do repositório no commit `9ef1469`.
> Para instruções de execução, veja o [`README.md`](../README.md).

Documentação inicial do projeto: [Ledger em Go](https://chatgpt.com/g/g-p-6aefd4b3f97c8191bc88b938025d71e8-ledger-em-go/project).

## 1. Finalidade

Construir um **sistema financeiro em Go** cujo núcleo é um **ledger (livro-razão) de partidas dobradas**. O ledger é a fonte de verdade de todas as movimentações financeiras.

Requisitos da visão original:

- Ter um ledger financeiro **consistente, rastreável e auditável**.
- Oferecer ao usuário **uma ou mais carteiras (wallets)** que respeitem o ledger.
- Trabalhar com **diferentes ativos**: moedas fiduciárias, criptoativos e ativos sem lastro.
- Guardar o **histórico de transações** e listá-lo respeitando a **privacidade** de cada carteira.
- Autenticar cada usuário por **login (CPF/CNPJ) e senha**.
- Usar **criptografia e blockchain**, ser **descentralizado** e **auditável por qualquer indivíduo**, sem expor dados pessoais.
- **Processar grandes volumes** de dados.

### Princípio orientador

> O ledger é a fonte de verdade financeira. A wallet é a interface e a identidade operacional que dá acesso aos recursos registrados nele. A blockchain pode fortalecer a verificação distribuída, mas não substitui as regras contábeis nem resolve a privacidade sozinha.

### Ordem de desenvolvimento

1. **Domínio financeiro e regras do ledger**: partidas dobradas, ativos, reversões, invariantes. ← *fase atual*
2. **Persistência e transações**: constraints, atomicidade, consistência dos saldos.
3. **Wallets e operações financeiras**: depósitos, transferências, saques, consulta de saldo.
4. **Identidade e autorização**: login CPF/CNPJ, senhas seguras, permissões por carteira.
5. **Auditoria e integridade criptográfica**: histórico imutável, hashes, assinaturas e, depois, blockchain.
6. **Escalabilidade e descentralização**: replicação, concorrência, processamento assíncrono, particionamento, testes de carga.

Segurança, testes e observabilidade acompanham todas as fases. O que fica para depois é a complexidade da blockchain, não a integridade dos registros.

Entre os próximos passos está o serviço **Payments**, que vai gerenciar as integrações com meios e plataformas de pagamento (seção 6.8), e uma _aplicação separada para os dados pessoais e bancários_, com banco próprio e dados criptografados (seção 6.9).

## 2. Estado atual (resumo)

O projeto tem uma API HTTP em camadas (API → Handlers → Services → Domain → Repositories → PostgreSQL/GORM) que permite:

- criar, listar, consultar e desativar **carteiras**, criando o **titular** automaticamente quando ele não existe (buscado pelo identificador `PAÍS:TIPO:DOCUMENTO`) ou usando um já existente (`owner.id`), vinculando opcionalmente uma **conta externa** (`wallet.accountId`);
- criar, listar e consultar **transações** de 12 tipos, que alteram os saldos das carteiras e contabilizam os lançamentos correspondentes dentro de uma transação de banco atômica;
- criar **titulares**, **ativos** (com as contas contábeis do plano de contas), **cotações** e **contas externas** (`Account`).

As entidades contábeis (`LedgerAccount`, `LedgerTransaction`, `LedgerEntry`), de ativos (`Asset`, `AssetPrice`) e de contas externas (`Account`, `AccountIdentifier`) estão **modeladas e mapeadas no banco**. Cada transação `COMPLETED` também é **contabilizada no ledger**, na mesma transação de banco que altera os saldos: uma `LedgerTransaction` `POSTED` com seus `LedgerEntry` equilibrados (seções 4.9 e 4.10 e [Contabilização das operações](./chart-of-accounts.pt-br.md#contabilização-das-operações)). As transações criadas antes de a contabilização existir não foram preenchidas retroativamente.

## 3. Arquitetura

| Camada | Pacote | Responsabilidade |
|---|---|---|
| API | `packages/api` | Rotas Gin, log estruturado de requisição/resposta com `requestId`, recovery de panics, Swagger UI em desenvolvimento (`/docs`) |
| Handlers | `packages/handlers` | Decodificar o payload, chamar os serviços, mapear erros para status HTTP |
| Container | `packages/container` | Raiz de composição: monta os repositórios e os serviços uma única vez e os entrega à API (`API()`) e aos futuros consumidores de fila (`Consumers()`), que compartilham as mesmas instâncias |
| Serviços | `packages/services` | Casos de uso, validações, geração de UUIDs, controle transacional |
| Domínio | `packages/domain` | Entidades e enums |
| Persistência | `packages/infra/database/models` | Modelos GORM e conversão `ToDomain`/`FromDomain` |
| Repositórios | `packages/infra/database/repositories` | `GormRepository[M, E]` genérico: `Create`, `GetByID`, `FindOne`, `FindAll`, `Update`, `Delete`, `Transaction`, e as opções de consulta `ForUpdate` e `Join` |
| Migrações | `loader/`, `migrations/`, `atlas.hcl` | Schema gerado pelo Atlas a partir dos modelos GORM |

Decisões de modelagem:

- **O modelo de domínio é separado do modelo de persistência.** No domínio, os relacionamentos usam um ID (`OwnerID string`) e um ponteiro opcional (`Owner *Owner`). O ponteiro só é preenchido quando a relação é carregada (join/preload).
- **IDs opcionais são ponteiros** (`*string`) quando a relação pode não existir, como a origem de um depósito ou o destino de um saque. Os campos opcionais não devem existir só por conveniência: a obrigatoriedade segue as regras de cada `TransactionType`.
- **Todos os IDs são UUID** e todos os modelos têm `CreatedAt`, `UpdatedAt` e `DeletedAt` (exclusão lógica).

## 4. Entidades do domínio (`packages/domain`)

> A documentação de referência das entidades, em inglês, fica em [`packages/domain/doc.go`](../packages/domain/doc.go) (`go doc ./packages/domain`).

Associações entre entidades. Na relação `x:y`, cada registro da segunda entidade se liga a `x` registros da primeira, e cada registro da primeira se liga a `y` registros da segunda. `0..1` indica um vínculo opcional.

| Entidade | Relação | Entidade | Descrição |
|---|---|---|---|
| `Owner` | 1:N | `Wallet` | |
| `Owner` | 1:N | `Account` | |
| `Account` | 1:N | `AccountIdentifier` | |
| `Account` | 0..1:N | `Wallet` | Cada carteira aponta para no máximo uma conta externa (`AccountID`), mas uma conta pode ser associada a várias carteiras |
| `Asset` | 1:N | `Wallet` | |
| `Asset` | 1:N | `AssetPrice` | Como ativo cotado (`AssetID`) |
| `Asset` | 1:N | `AssetPrice` | Como ativo de cotação (`QuoteAssetID`) |
| `Asset` | 1:N | `Transaction` | |
| `Asset` | 1:N | `LedgerAccount` | |
| `Asset` | 1:N | `LedgerEntry` | |
| `Wallet` | 0..1:N | `Transaction` | Como origem (`SourceWalletID`) |
| `Wallet` | 0..1:N | `Transaction` | Como destino (`DestinationWalletID`) |
| `Transaction` | 0..1:N | `Transaction` | Reversões (`ReversalOriginID`) |
| `Transaction` | 1:0..1 | `LedgerTransaction` | No máximo uma contabilização por transação (`TransactionID`) |
| `LedgerTransaction` | 0..1:N | `LedgerTransaction` | Reversões (`ReversalOriginID`) |
| `LedgerTransaction` | 1:N | `LedgerEntry` | |
| `LedgerAccount` | 1:N | `LedgerEntry` | |

Regras dessas associações que o schema do banco não garante:

- A conta externa de uma carteira deve pertencer ao mesmo titular da carteira. Isso é validado na criação da carteira (`validateWalletAccount`), mas não pelo schema do banco.
- Uma transação pode ter várias reversões no banco (inclusive `FAILED`), mas o serviço só aceita uma reversão `COMPLETED` por original.
- O ativo de um `LedgerEntry` deve ser o mesmo da sua `LedgerAccount`.

Há três "contas" diferentes, e elas não devem ser confundidas:

| Entidade | Representa | Pertence a | Guarda saldo? |
|---|---|---|---|
| `Wallet` | Posição do titular em um ativo **dentro da plataforma** | Um titular (owner) | Sim (projeção operacional) |
| `Account` | Conta **externa** do titular (banco ou endereço cripto) | Um titular (pode servir várias carteiras) | Não |
| `LedgerAccount` | Conta do **plano de contas contábil** | O sistema | Não (calculado pelos lançamentos) |

### 4.1 `Owner`: titular

A pessoa física (ownerType: `INDIVIDUAL`) ou jurídica (ownerType: `COMPANY`) dona das carteiras e contas externas. Antes se chamava `AccountHolder` e foi renomeada para `Owner` porque é dona de várias carteiras e contas externas, e não de uma única conta.

- `CountryCode`: país (jurisdição) do documento do titular, do tipo `CountryCode` compartilhado com `Account`: `US`, `BR`, `EU` ou `COUNTRY_UNKNOWN`, representado por string vazia. No banco é `NOT NULL` com padrão `''` (desconhecido), para que os titulares já existentes continuem válidos.
- `UniqueIdentifier`: documento único (CPF/CNPJ no Brasil, SSN/EIN nos EUA), com índice único no banco. O formato do identificador é `PAÍS:TIPO:DOCUMENTO` (ex.: `BR:INDIVIDUAL:12345678909`), em que `PAÍS` é o `CountryCode`, `TIPO` é o `OwnerType` e `DOCUMENTO` é o documento normalizado, sem pontuação, espaços ou símbolos (só letras e dígitos). O identificador inteiro é convertido para maiúsculas, então `ab12` e `AB12` geram o mesmo valor. O identificador é montado por `resolveOwnerUniqueIdentifier` (em `services/owner_validate.go`), compartilhada pela criação (`Create`), pela consulta (`FindByUniqueIdentifier`, que recebe o país, o tipo e o documento) e pela criação de carteira. Um valor que já tem três partes separadas por `:` é um identificador pré-montado: o documento dele é normalizado de novo e o país e o tipo precisam ser os informados, senão é rejeitado com `400`. O país desconhecido é aceito na consulta (titulares antigos, `:TIPO:DOCUMENTO`). O índice único cobre só os titulares que não foram excluídos (`WHERE deleted_at IS NULL`), então um titular excluído logicamente não impede um novo cadastro. A API recebe o documento com ou sem pontuação, junto com `ownerType` e `countryCode`. É dado pessoal sensível: deve ser normalizado e nunca aparecer em registros públicos de auditoria. Está planejado guardá-lo criptografado em uma aplicação separada, com um HMAC determinístico para verificar a unicidade (seção 6.9).
- **Validação na criação** (`validateOwner`, em `services/owner_validate.go`): `OwnerType` deve ser `INDIVIDUAL` ou `COMPANY`, `CountryCode` deve ser `BR`, `US` ou `EU` (um titular novo não aceita `COUNTRY_UNKNOWN`, porque o formato do documento depende do país), o identificador deve ter o país e o tipo do titular, e o documento deve ser válido para eles:

  | País | `INDIVIDUAL` | `COMPANY` |
  |---|---|---|
  | `BR` | CPF: 9 caracteres alfanuméricos e os dois dígitos verificadores | CNPJ: 12 caracteres alfanuméricos (o CNPJ alfanumérico vale desde julho de 2026) e os dois dígitos verificadores |
  | `US` | SSN: 9 dígitos, sem área `000`, `666` ou `9XX` (ITIN não é aceito), grupo `00` ou série `0000` | EIN: 9 dígitos |
  | `EU` | Qualquer documento não vazio (a UE não tem um documento comum) | Qualquer documento não vazio |

  No CPF e no CNPJ, as letras ficam antes dos dígitos verificadores, que são sempre numéricos. Cada caractere vale o seu código ASCII menos 48 (os dígitos mantêm o valor, e `A` = 17), então os documentos só numéricos são validados pela mesma regra. Documentos com todos os caracteres iguais (ex.: `111.111.111-11`) são rejeitados. Um titular inválido é rejeitado com `400`. A busca pelo identificador continua aceitando `COUNTRY_UNKNOWN`, para encontrar titulares já cadastrados.
- O `Owner` não é uma identidade de autenticação. Login e senha serão uma responsabilidade separada.
- **Criação** (`POST /owner`, `OwnerService.Create`): um titular com o mesmo identificador único é rejeitado com `409`, verificado antes da inserção e também quando uma inserção concorrente viola o índice único (o repositório a expõe como `repositories.ErrDuplicatedKey`, então os serviços não dependem do driver do banco). A criação de carteira busca o titular pelo identificador ou por `owner.id`, e o cria quando ele não existe.

### 4.2 `Wallet`: carteira

A posição financeira de um titular em **um único ativo** dentro da plataforma, por exemplo "carteira BRL do João". Antes se chamava `Account` e foi renomeada para não ser confundida com [Account (Conta Externa)](#43-account-conta-externa) ou `LedgerAccount`.

- **Um ativo por carteira.** Quem tem BRL e BTC tem duas carteiras. Isso facilita validar, contabilizar e conciliar.
- **Unicidade por `ATIVO:TITULAR:TIPO` entre as carteiras ativas** (planejada, ainda não garantida pelo banco nem pelo serviço). Um titular pode ter várias carteiras do mesmo ativo, desde que de tipos diferentes: uma `CHECKING_CUSTODY` e uma `SAVINGS` em BRL, mas não duas `SAVINGS` `ACTIVE` em BRL. O status entra na regra: carteiras `INACTIVE` não contam, então depois de desativar uma carteira o titular pode criar outra do mesmo ativo e tipo, e o histórico da desativada é preservado. Reativar uma carteira só será permitido se não houver outra `ACTIVE` com o mesmo `ATIVO:TITULAR:TIPO`. No banco, será um índice único parcial em `wallets`: `UNIQUE (asset_id, owner_id, type) WHERE status = 'ACTIVE' AND deleted_at IS NULL`. Um índice comum com o status como quarta coluna não serviria, porque impediria ter duas carteiras `INACTIVE` com o mesmo `ATIVO:TITULAR:TIPO` e faria falhar a desativação da segunda.
- **Saldos**, em inteiros na menor unidade do ativo. Os três estados são mutuamente exclusivos, então o total é a soma deles:

  | Saldo | Significado |
  |---|---|
  | `FreeBalance` | Disponível para movimentação |
  | `ReservedBalance` | Comprometido com uma operação em andamento (ex.: agendamento, obrigação futura) |
  | `HoldBalance` | Bloqueado temporariamente por uma restrição ou análise (ex.: disputa). Também é o estado intermediário das transferências |

- Os saldos são uma **projeção**, não a fonte de verdade. Eles precisam poder ser reconstruídos a partir dos lançamentos do ledger e conciliados com eles.
- `Type` (`WalletType`) define **para que** a carteira serve. Já `Asset.Type` define **o que** ela guarda.

  | Constante | Valor | Significado | Conta externa |
  |---|---|---|---|
  | `WALLET_CHECKING_CUSTODY` | `CHECKING_CUSTODY` | Como uma conta-corrente: depósitos, saques e transferências internas, sem rendimentos | Opcional, para receber valores |
  | `WALLET_CHECKING_EXTERNAL` | `CHECKING_EXTERNAL` | Pagamentos para contas bancárias fora da plataforma | Obrigatória |
  | `WALLET_SAVINGS` | `SAVINGS` | Como uma poupança: recursos que podem render, por exemplo pelo CDI | Não aceita |
  | `WALLET_INVESTMENT` | `INVESTMENT` | Posições de investimento; movimentação conforme o vencimento, o resgate, o título e o ativo | Opcional |
  | `WALLET_CRYPTO_CUSTODY` | `CRYPTO_CUSTODY` | Custódia de um criptoativo dentro da plataforma, sem rendimentos | Não aceita |
  | `WALLET_CRYPTO_EXTERNAL` | `CRYPTO_EXTERNAL` | Transferências para uma carteira cripto fora da plataforma | Obrigatória (endereço cripto) |

  A regra de conta externa é validada na criação da carteira (`walletTypeAccountRules`, em `services/wallet_validate.go`), e uma carteira inválida é rejeitada com `400`. Um `YIELD` só é aceito quando a carteira que gerou o rendimento é `SAVINGS` ou `INVESTMENT` (ver a seção 5). As carteiras `*_EXTERNAL` exigem o `accountId` de uma conta externa (`POST /account`) do mesmo titular com o tipo correspondente: `BANK` para `CHECKING_EXTERNAL` e `CRYPTO` para `CRYPTO_EXTERNAL` (`validateWalletAccount`), e carteiras de um ativo `INACTIVE` não são criadas (`validateWalletAsset`). Em `INVESTMENT`, o destino dos valores após o vencimento ou o resgate depende do título e do ativo; ver as regras de negócio na seção 5. As carteiras `*_EXTERNAL` são aceitas em operações de pagamento e transferência para fora da plataforma, mas não em operações de rendimento ou mudança de estado do saldo. O tipo não muda as contas contábeis usadas: todas as carteiras de um ativo usam as mesmas contas do [plano de contas](./chart-of-accounts.pt-br.md).
- `Status`: `ACTIVE` | `INACTIVE`. "Excluir" uma carteira é desativá-la, o que preserva o histórico.
- `Version`: reservado para optimistic locking (ainda não aplicado).
- `AccountID`: conta externa da carteira, usada como origem de depósitos e destino de saques e pagamentos. É obrigatória, opcional ou proibida conforme o `Type` (tabela acima). Uma carteira aponta para no máximo uma conta externa, e uma conta externa pode servir várias carteiras do mesmo titular.

### 4.3 `Account`: conta externa

A conta financeira do titular **fora da plataforma**. É a origem e o destino das entradas e saídas de recursos. Está planejado mover seus dados bancários e as chaves de pagamento para uma aplicação separada (seção 6.9).

- Pertence a um `Owner` (`OwnerID`) e pode estar ligada a várias carteiras dele (`wallets.account_id`). Há um índice por `owner_id` + `currency` para consultar as contas de um titular por moeda.

- `Kind`: `BANK` (banco ou instituição de pagamento) ou `CRYPTO` (endereço em uma blockchain). Define quais campos são preenchidos.
- Campos bancários: `Currency`, `InstitutionName`, `BranchCode` (agência), `AccountNumber`, `RoutingCode` (código de compensação do país), `IBAN`, `BIC/SWIFT`.
- Campos cripto: `CryptoNetwork`, `CryptoAddress`, `CryptoMemo` (memo/tag exigido por algumas redes).
- `CountryCode`: país da conta, do tipo `CountryCode` compartilhado com `Owner` (`US`, `BR`, `EU` ou `COUNTRY_UNKNOWN`, representado por string vazia, ex.: contas cripto).
- **Validação** (`validateAccount`, em `services/account_validate.go`): titular com UUID válido, país conhecido (aceita `COUNTRY_UNKNOWN`) e campos conforme o `Kind`. Uma conta `BANK` exige `Currency` e `AccountNumber` ou `IBAN`, e uma conta `CRYPTO` exige `CryptoNetwork` e `CryptoAddress`. Nenhum dos tipos aceita os campos do outro. É chamada na criação da conta externa (`POST /account`), depois de converter a moeda para maiúsculas, e o titular precisa existir (`404` caso contrário). As chaves de pagamento não podem ser cadastradas pela API.

### 4.4 `AccountIdentifier`: chave de pagamento

Um apelido que endereça uma `Account` em um trilho de pagamento sem os dados bancários completos, como uma **chave PIX**.

- `Network`: `BR_PIX`, `EU_SEPA`, `US_WIRE`, `UNKNOWN`.
- `Type`: `PERSONAL_CODE` (CPF/SSN), `CORPORATE_CODE` (CNPJ/EIN), `PHONE`, `EMAIL`, `RANDOM`.

### 4.5 `Asset`: ativo

Generaliza a antiga lista fixa de moedas (`USD`, `EUR`, `BRL`). Carteiras, transações, contas contábeis e lançamentos referenciam um ativo. Um ativo é criado por `POST /asset` (`validateAsset`: nome, tipo, status, código com letras maiúsculas e dígitos de até 10 caracteres e de 0 a 18 casas decimais; um código duplicado é rejeitado com `409`), que também cria as contas contábeis dele na mesma transação de banco: `1001`, `2001`, `2002`, `2003`, `3101`, `4001` e `5001` para `FIAT` e `CRYPTO`, e `2001`, `2002`, `2003`, `3101` e `5002` para `UNBACKED`.

- `Type`: Moedas fiduciárias (`FIAT`) como BRL, USD e EUR; Criptomoedas (`CRYPTO`) como BTC, ETH e USDT; Ativos não respaldados (`UNBACKED`) como `POINTS`.
- `DecimalPlaces`: a precisão do ativo. Valores são guardados como `valor × 10^DecimalPlaces` em `int64`, **nunca em float**. Exemplos: R$ 100,50 = `10050` (2 casas de precisão); 0,00000001 BTC = `1` (8 casas de precisão).
- **Limite de saldo.** O maior `int64` é `9223372036854775807`, cerca de 9,22 quintilhões na menor unidade. Ele limita cada transação e o total de cada carteira (livre, reservado e retido somados):

  | Casas decimais | Limite por carteira | Exemplo |
  |---|---|---|
  | 2 | cerca de 92 quatrilhões | BRL, USD, EUR |
  | 6 | cerca de 9,22 trilhões | USDT |
  | 8 | cerca de 92 bilhões | BTC |
  | 9 | cerca de 9,22 bilhões | Limite aceito para ativos novos |
  | 18 | cerca de 9,22 | ETH |

  O ETH mantém as 18 casas (wei), porque uma carteira com mais de 9,22 ETH é considerada improvável. Quem precisar de mais deve dividir o valor entre carteiras. Outras criptomoedas também usam 18 casas na sua rede, e para as de baixo valor unitário (ex.: SHIB) 9,22 unidades não valeriam quase nada. Validações:

  - **Criação do ativo** (`validateAsset`): no máximo 9 casas decimais, exceto para os ativos de alto valor unitário listados em `highPrecisionAssets` (só o ETH), que aceitam até 18, o máximo que um `int64` comporta. Um token com 18 casas deve ser cadastrado com no máximo 9, perdendo as frações menores.
  - **Crédito em uma carteira** (`validateWalletCapacity`): rejeitado com `422` e gravado como `FAILED` quando o total da carteira passaria do limite, com o limite em unidades na mensagem. Vale para todo tipo que credita uma carteira, inclusive reversões.
  - **Valor da requisição**: um número acima do limite é rejeitado com `400`, indicando o campo.

  Somas de várias carteiras ou lançamentos (ex.: o total de uma conta no ledger) podem passar de `int64`, então devem ser feitas com `numeric` no banco ou `big.Int` em Go. Números JSON acima de 2^53 perdem precisão em clientes JavaScript, o que acontece a partir de cerca de 0,009 ETH.
- Valores de ativos diferentes **nunca são somados nem compensados entre si**.

### 4.6 `AssetPrice`: cotação

Histórico de preços de um ativo (`Asset`) expresso em outro (`QuoteAsset`), por exemplo 1 BTC = R$ 350.000,00 em uma data. Serve para calcular o **valor de mercado** das carteiras sem alterar seus saldos.

- `Price` é o valor de **uma unidade** do ativo na **menor unidade do `QuoteAsset`**. Em USD (2 casas), 1 BTC = US$ 95.000,00 é `9500000`. Deve ser positivo (`validateAssetPrice`, em `services/asset_price_validate.go`, que também exige os dois ativos e `RecordedAt`; é chamada por `POST /asset-price`, que busca os dois ativos pelo código (`404` quando não existem) e usa a hora atual quando `recordedAt` é omitido).
- O seed grava uma cotação por ativo em USD (a moeda fiduciária mais utilizada para cotações), inclusive `USD` cotado em si mesmo (`100`). `POINTS` é derivado de R$ 0,50 × cotação do BRL (US$ 0,18), ou seja `9`. Em cotações pequenas o inteiro em centavos perde precisão (BRL e POINTS).
- **Valorização não é rendimento.** Se 1 BTC passa de R$ 300 mil para R$ 350 mil, a quantidade do titular continua igual e não há transação. Um rendimento (`YIELD`) aumenta a **quantidade** de ativos e gera lançamentos.

### 4.7 `Transaction`: operação de negócio

Uma operação financeira pedida à plataforma. Ela descreve **o que** aconteceu: tipo, valor, ativo, carteiras e status. **Como** isso entra na contabilidade é responsabilidade do ledger (`LedgerTransaction` + `LedgerEntry`).

- Tipos (`TransactionType`), em três grupos:

  | Grupo | Constante | Valor | Significado |
  |---|---|---|---|
  | Movimentações | `TRANSACTION_DEPOSIT` | `DEPOSIT` | Entrada de recursos em uma carteira, normalmente vindos de fora da plataforma |
  | | `TRANSACTION_WITHDRAWAL` | `WITHDRAWAL` | Saída de recursos de uma carteira, normalmente para fora da plataforma |
  | | `TRANSACTION_TRANSFER` | `TRANSFER` | Transferência entre duas carteiras da plataforma |
  | | `TRANSACTION_REVERSAL` | `REVERSAL` | Reversão de uma transação concluída (por erro ou disputa), com o efeito inverso da original |
  | Receitas, custos e negociação | `TRANSACTION_YIELD` | `YIELD` | Rendimento de investimentos ou de saldo remunerado. Aumenta a quantidade do ativo |
  | | `TRANSACTION_FEE` | `FEE` | Tarifa cobrada por um serviço ou operação |
  | | `TRANSACTION_PURCHASE` | `PURCHASE` | Compra de um ativo ou serviço, paga pela carteira de origem |
  | | `TRANSACTION_SALE` | `SALE` | Venda de um ativo ou serviço, recebida pela carteira de destino |
  | Mudança de estado do saldo | `TRANSACTION_RESERVE` | `RESERVE` | Reserva de saldo para uma operação agendada ou obrigação futura (livre → reservado) |
  | | `TRANSACTION_RELEASE` | `RELEASE` | Liberação do saldo reservado (reservado → livre) |
  | | `TRANSACTION_HOLD` | `HOLD` | Retenção de saldo por uma operação pendente ou disputa (livre → retido) |
  | | `TRANSACTION_UNHOLD` | `UNHOLD` | Liberação do saldo retido (retido → livre) |

  As carteiras aceitas e o efeito de cada tipo nos saldos estão na seção 5. A contabilização de cada tipo está em [Contabilização das operações](./chart-of-accounts.pt-br.md#contabilização-das-operações).
- Status (`TransactionStatus`): `PENDING` → `COMPLETED` | `FAILED`. Transações rejeitadas por regra de negócio também são gravadas, como `FAILED`.
- `SourceWalletID` e `DestinationWalletID` são opcionais, porque nem toda operação tem os dois lados.
- `ReferenceID`: identifica a operação ou evento externo que originou a transação (ex: ID da ordem de compra, ID do agendamento de um pagamento).
- `ReversalOriginID`: a transação original, quando esta é uma reversão.
- Uma transação concluída **nunca é editada nem excluída**. Erros são corrigidos com uma reversão.

### 4.8 `LedgerAccount`: conta contábil

Uma conta do **plano de contas**. Define como cada movimentação é classificada na contabilidade.

- É uma categoria contábil **persistente**, criada na configuração do plano de contas (ou quando surge uma nova necessidade contábil), e **não a cada operação**. Uma mesma conta, como "Saldo disponível dos usuários", recebe lançamentos de milhares de carteiras.
- **Não guarda saldo.** O saldo é calculado a partir dos `LedgerEntry` dela.
- `Type` (`LedgerAccountType`): a natureza contábil da conta.

  | Constante | Valor | Significado | Direção normal | Classe do código |
  |---|---|---|---|---|
  | `LEDGER_ACCOUNT_ASSET` | `ASSET` | Ativo: o que a plataforma possui ou custodia (ex.: reservas em bancos e em carteiras cripto) | `DEBIT` | `1` |
  | `LEDGER_ACCOUNT_LIABILITY` | `LIABILITY` | Passivo: o que a plataforma deve (ex.: os saldos das carteiras dos titulares) | `CREDIT` | `2` |
  | `LEDGER_ACCOUNT_EQUITY` | `EQUITY` | Patrimônio líquido: capital próprio da plataforma e resultado das conversões entre ativos | `CREDIT` | `3` |
  | `LEDGER_ACCOUNT_REVENUE` | `REVENUE` | Receita: o que a plataforma ganha (ex.: tarifas cobradas) | `CREDIT` | `4` |
  | `LEDGER_ACCOUNT_EXPENSE` | `EXPENSE` | Despesa: o que a plataforma gasta (ex.: rendimentos pagos e emissão de pontos) | `DEBIT` | `5` |

  A classe é o primeiro dígito da base do código da conta (ver [Faixas de código](./chart-of-accounts.pt-br.md#faixas-de-código)).
- `NormalBalanceDirection`: o lado que **aumenta** o saldo da conta. `ASSET` e `EXPENSE` aumentam por `DEBIT`; `LIABILITY`, `EQUITY` e `REVENUE` aumentam por `CREDIT`. O campo serve para **interpretar** o saldo, não para restringir lançamentos: uma conta de ativo também recebe créditos. Ele deve ser compatível com `Type`, o que é verificado por `validateLedgerAccount` (em `services/ledger_validate.go`, junto com status, código, nome e ativo). O motivo de cada tipo crescer por um lado está na [equação contábil](#61-partidas-dobradas).
- `Code` (único) e `Name`. Por exemplo, `2001 - Saldo disponível dos usuários`.
- `AssetID`: cada conta contábil pertence a um único ativo. Contas com a mesma finalidade são duplicadas por ativo, e, como `Code` é único, cada cópia precisa de um código próprio (ex.: `2001-BRL`, `2001-USD`).
- `Status`: `ACTIVE` (aceita lançamentos) | `INACTIVE`. Não muda quando operações são contabilizadas.

O plano de contas inicial (faixas de código, contas, ativos de cada conta e contabilização das operações) está em [Plano de Contas Inicial](./chart-of-accounts.pt-br.md).
Resumo das contas base:

| Código | Conta | Tipo | Saldo normal |
|---|---|---|---|
| 1001 | Reservas da plataforma | ASSET | DEBIT |
| 2001 | Saldo disponível dos usuários | LIABILITY | CREDIT |
| 2002 | Saldo reservado dos usuários | LIABILITY | CREDIT |
| 2003 | Saldo retido dos usuários | LIABILITY | CREDIT |
| 3101 | Conversão de ativos | EQUITY | CREDIT |
| 4001 | Receita com tarifas | REVENUE | CREDIT |
| 5001 | Despesas com rendimentos | EXPENSE | DEBIT |
| 5002 | Despesas com programa de pontos | EXPENSE | DEBIT |

### 4.9 `LedgerTransaction`: contabilização

O registro contábil de uma `Transaction`. Agrupa os lançamentos gerados por aquela operação.

- `TransactionID` é único: uma contabilização principal por operação.
- `Status`: `PENDING` → `POSTED` | `FAILED`. Esse ciclo é independente do status da `Transaction`.
- `PostedAt`: o momento da contabilização.
- `ReversalOriginID`: a contabilização revertida, quando esta é uma reversão. A reversão reproduz os lançamentos originais com as direções invertidas, e o efeito líquido é zero.
- Depois de `POSTED`, é **imutável** (o banco ainda não garante isso). Toda transação `COMPLETED` tem uma `LedgerTransaction` `POSTED`, gravada na mesma transação de banco dos saldos (`LedgerService`); as transações `FAILED` não têm nenhuma.

### 4.10 `LedgerEntry`: lançamento

Uma linha **imutável** de débito ou crédito no livro-razão. É aqui que os **valores** ficam.

- `Amount` é sempre positivo. O lado vem de `Direction` (`DEBIT` | `CREDIT`), numa coluna única em vez de colunas separadas de débito e crédito.
- `AssetID` deve ser o mesmo ativo da conta contábil.
- `Sequence` dá uma ordem determinística aos lançamentos de uma mesma `LedgerTransaction`, a partir de 1. Serve para ordenação, auditoria, replay e detecção de lançamentos ausentes ou duplicados. **Não** é a ordem cronológica global do ledger.
- `validateLedgerEntries` (em `services/ledger_validate.go`) verifica os lançamentos de uma `LedgerTransaction`, cada um com a conta contábil carregada: todos da mesma contabilização, `Amount` positivo, `Direction` válida, conta `ACTIVE` e do mesmo ativo do lançamento, e `Sequence` de 1 até o número de lançamentos, sem lacunas nem repetições (em qualquer ordem). Também exige pelo menos dois lançamentos e, para cada ativo, Σ débitos = Σ créditos (comparados com somas exatas, que podem passar de `int64`, já que uma transferência lança o valor 3 vezes).
- `WalletID` é a carteira afetada pelo lançamento, opcional. Os lançamentos das contas de saldo dos usuários (`2001`, `2002` e `2003`) a informam, então uma única conta contábil guarda o saldo agregado de todos os usuários enquanto o lançamento identifica a carteira individual; os lançamentos das demais contas não têm carteira. O saldo de cada carteira pode ser reconstruído a partir dos seus lançamentos.

## 5. Conceitos implementados

- **Saldos em inteiros na menor unidade do ativo**, com três estados: livre, reservado e retido.
- **Ativos genéricos** (fiat, cripto, sem lastro) com precisão configurável. As carteiras são criadas pelo código do ativo.
- **Seed de ativos e cotações** (`make seed`): BRL, USD, EUR, BTC, ETH, USDT e POINTS com uma cotação em USD cada, idempotente e separado das migrações de schema.
- **Seed do plano de contas inicial** (`make seed`): 47 `LedgerAccount` (uma conta base por ativo, código `BASE-ATIVO`, todas `ACTIVE`), idempotente por `code` e conforme [Plano de Contas Inicial](./chart-of-accounts.pt-br.md).
- **Cada carteira guarda um único ativo** e é ligada a um titular. O titular é criado automaticamente quando não existe, e seu documento é único.
- **Validação do titular**: tipo, país e documento (CPF/CNPJ numéricos ou alfanuméricos, com dígitos verificadores; SSN/EIN), com `400` para um titular inválido (seção 4.1).
- **Validações usadas pelos fluxos de criação**: titular, ativo, conta externa por `Kind`, cotação positiva, compatibilidade entre `NormalBalanceDirection` e `Type` (inclusive quando as contas contábeis de um novo ativo são montadas) e lançamentos (conta ativa, mesmo ativo, `Sequence` sem lacunas, pelo menos dois lançamentos e débitos = créditos por ativo).
- **Seis tipos de carteira** (`WalletType`), com a regra de conta externa de cada tipo validada na criação: obrigatória em `CHECKING_EXTERNAL` e `CRYPTO_EXTERNAL`, proibida em `SAVINGS` e `CRYPTO_CUSTODY`, opcional em `CHECKING_CUSTODY` e `INVESTMENT`.
- **Novas carteiras começam com saldos zerados.** "Excluir" é desativar (`INACTIVE`), e o soft delete preserva o histórico.
- **Validações de transação**: tipo suportado, valor positivo, carteiras aceitas pelo tipo, carteiras distintas, ativas e do mesmo ativo, e saldo suficiente. As carteiras podem ser de tipos e titulares diferentes, mas um `YIELD` precisa ser gerado por uma carteira `SAVINGS` ou `INVESTMENT`: a origem, quando informada (o rendimento pode então ser creditado em uma carteira de outro tipo), ou o destino.
- **Transferência em duas etapas via retenção**: origem livre → origem retida → destino retido → destino livre. Isso impede que uma transferência fique pela metade.
- **Carteiras e efeito de cada tipo de transação** (`transactionWalletRules` e `applyTransaction`):

  | Tipo | Origem | Destino | Efeito |
  |---|---|---|---|
  | `DEPOSIT` | não aceita | obrigatória | destino: livre += valor |
  | `WITHDRAWAL` | obrigatória | não aceita | origem: livre −= valor |
  | `TRANSFER` | obrigatória | obrigatória | origem → destino (saldo livre) |
  | `YIELD` | opcional (carteira que gerou o rendimento; não é debitada) | obrigatória | destino: livre += valor |
  | `SALE` | opcional (comprador) | obrigatória | transferência ou só crédito no destino |
  | `FEE`, `PURCHASE` | obrigatória | opcional (receita ou vendedor) | transferência ou só débito na origem |
  | `RESERVE` / `RELEASE` | obrigatória | não aceita | livre ↔ reservado |
  | `HOLD` / `UNHOLD` | obrigatória | não aceita | livre ↔ retido |

- **Vencimento e resgate de investimentos (regras de negócio planejadas)**: o comportamento depende do título e do ativo.
  - Ações e criptoativos não têm período de vencimento; os valores saem por resgate.
  - Papéis do Tesouro e fundos têm vencimento; ao fim do prazo, os valores seguem diretamente para a carteira principal do titular no mesmo ativo.
  - Em RDBs (caixinhas/cofrinhos), quando o vencimento já passou, o valor vai para `FreeBalance` da carteira `INVESTMENT`. A posição continua registrada como investimento até o resgate do usuário, mas o valor em `FreeBalance` não gera rendimentos.
  - Todo resgate solicitado pelo usuário transfere o valor diretamente para a carteira principal do titular no mesmo ativo. No ato do resgate, não há uma etapa intermediária que libere o valor para `FreeBalance` da carteira de investimentos.

  **Implementação atual**: créditos em uma carteira `INVESTMENT` (depósitos, rendimentos e transferências recebidas) vão para `HoldBalance`. A validação rejeita toda transação de saída da carteira, inclusive `WITHDRAWAL`, e o sistema ainda não registra vencimento nem confirmação de vencimento. Portanto, as regras acima descrevem o comportamento desejado; o fluxo de vencimento e resgate ainda precisa ser implementado.
- **Reversão de transações** (`REVERSAL`): exige `reversalOriginId` e uma original `COMPLETED` que não seja reversão nem tenha sido revertida. O valor é o mesmo da original. A reversão troca origem e destino (nas mudanças de estado do saldo, mantém a carteira; na de `YIELD`, deixa de fora a carteira geradora, que nunca foi debitada) e aplica o efeito inverso. A ligação com a original fica em `ReversalOriginID`.
- **Concorrência**: as carteiras são travadas com `SELECT ... FOR UPDATE`, sempre na mesma ordem de ID, e a transação original de uma reversão também é travada. Isso evita saldos inconsistentes, deadlocks e reversões duplicadas. Foi testado com transferências concorrentes contra o PostgreSQL.
- **Atomicidade**: travamento das carteiras, validação, atualização dos saldos e gravação da transação acontecem numa única transação de banco. Uma transação rejeitada depois de carregar as carteiras é gravada como `FAILED` nessa mesma transação de banco, sem alterar os saldos. A transação contábil e seus lançamentos são gravados nessa mesma transação de banco, e erros do banco desfazem tudo.
- **Transação completa pela API**: `AssetID` vem das carteiras, e `Description`, `ReferenceID` e `ReversalOriginID` são informados na requisição. Os erros viram `400` (inválida), `404` (carteira inexistente) e `422` (saldo insuficiente, ou conta contábil inexistente ou inativa: `ErrLedgerNotConfigured`).
- **Contabilização no ledger** (`LedgerService`, `ledger_operations.go`): depois que o efeito nos saldos é aplicado em memória e antes de as carteiras serem gravadas, os lançamentos que o espelham são montados, validados (`validateLedgerAccount`, `validateLedgerEntries`) e então gravados com a `LedgerTransaction` `POSTED`. As contas contábeis são carregadas pelo código (`BASE-ATIVO`) dentro da transação de banco. `PURCHASE` e `SALE` com uma única carteira passam pela `3101`, e os ativos `UNBACKED` usam a `5002` em depósitos e rendimentos, rejeitando `WITHDRAWAL` e `FEE` sem carteira de destino (`400`, `FAILED`). Uma conta contábil inexistente, inativa ou inválida deixa a transação `FAILED` (`422`).
- **Reversão no ledger**: uma `REVERSAL` contabiliza os lançamentos da transação contábil original com as direções invertidas (mesmas contas, valores e carteiras), na ordem inversa, ligando a nova transação contábil à original (`ReversalOriginID`). Uma transação sem `LedgerTransaction` `POSTED` (criada antes de a contabilização existir) é rejeitada com `400` e gravada como `FAILED`.
- **Endpoints de criação**: `POST /owner`, `/asset`, `/asset-price`, `/account`, `/wallet` e `/transaction` (ver [`packages/api/doc.go`](../packages/api/doc.go)), com `409` para titulares e ativos duplicados.
- **Raiz de composição** (`packages/container`): o `main.go` monta o container uma única vez a partir da conexão com o banco; `API()` e `Consumers()` constroem sob demanda e sempre devolvem a mesma instância, sobre os mesmos repositórios e serviços. Ainda não existe nenhum consumidor.
- **Endurecimento da entrada**: identificadores em qualquer formato de UUID são convertidos para a forma canônica (minúsculas, com hífens) antes de serem comparados ou travados, então uma carteira informada nunca é ignorada; entradas de texto livre (nome do ativo, campos da conta externa, `description`, `referenceId` e filtros) rejeitam caracteres de controle e UTF-8 inválido (`400`); o corpo da requisição é limitado a 1 MiB (`413`) e o servidor tem timeouts de leitura, escrita e ociosidade.
- **Erros e logs**: respostas `500` devolvem um texto genérico, e o erro real (inclusive os do PostgreSQL) só é registrado nos logs; um erro do banco ao gravar uma transação `FAILED` prevalece sobre o erro de negócio (`500` e rollback); os logs das requisições mascaram os campos sensíveis (seção 6.9) e o logger do GORM parametriza as consultas; as mensagens de erro não carregam documentos. A API ainda não tem autenticação e só deve ser exposta em uma rede privada.
- **Estouro de saldo e ativos inativos**: um aumento que passaria do limite `int64` da carteira (seção 4.5) é rejeitado em toda operação de saldo (`422`, gravado como `FAILED`, carteiras inalteradas), e as transações de um ativo `INACTIVE`, de qualquer tipo, inclusive reversões, são rejeitadas com `400` (gravadas como `FAILED`): os saldos que restam não podem ser movidos nem sacados enquanto o ativo estiver `INACTIVE`.
- **Criação atômica de titular e carteira**: um novo titular é criado na mesma transação de banco da sua carteira (`INSERT ... ON CONFLICT DO NOTHING` seguido de nova consulta), então requisições concorrentes compartilham um único titular e uma carteira rejeitada não deixa nenhum para trás. Desativar uma carteira a trava (`FOR UPDATE`) numa transação de banco, então uma alteração concorrente de saldo não é sobrescrita.
- **Outras regras de entrada**: os campos de texto de uma conta externa são aparados e a moeda de uma conta bancária deve ter 3 letras maiúsculas (contas repetidas continuam permitidas); uma cotação não pode ser registrada com mais de 5 minutos no futuro (`400`).
- **Entidades contábeis, de ativos, de cotações e de contas externas** modeladas no domínio e mapeadas no banco.
- **Repositório genérico** com filtros por exemplo, joins e transações (`WithDB`).
- **Migrações com Atlas** geradas a partir dos modelos GORM e sincronizadas com eles.
- **Constraints no banco**: `CHECK` de valor positivo (`transactions.amount`, `ledger_entries.amount`), de saldos não negativos (`wallets`) e de direção válida (`ledger_entries.direction`), além de `UNIQUE (ledger_transaction_id, sequence)`.
- **Observabilidade**: log estruturado de cada requisição e resposta (parâmetros, corpo, IP, `requestId`, status, duração) e logs com contexto por handler.
- **Documentação da API (Swagger)**: especificação OpenAPI 3.1 montada na inicialização a partir da documentação de cada rota (`RouteDocs`) e dos tipos e tags do código, com [openapi-go](https://github.com/swaggest/openapi-go), e exposta sem autenticação: o Swagger UI em `/docs` e a especificação em `/docs.json`. Só é exposta quando `APP_ENV` é exatamente `dev`: um valor ausente ou diferente a desativa.
- **Configuração por variáveis de ambiente**, Docker Compose (PostgreSQL e Redis) e Makefile.
- **Testes unitários** das operações de saldo da carteira (inclusive erros), do efeito e da reversão de cada tipo de transação, da preservação dos saldos quando falta saldo e da validação da entrada e das carteiras de cada tipo.

## 6. Conceitos: implementados e planejados

As seções 6.1 (partidas dobradas) e 6.2 (reversões contábeis) descrevem regras que **já estão implementadas** (ver a seção 5); as demais seções são planejadas.

### 6.1 Partidas dobradas

Toda movimentação registra **pelo menos dois lançamentos**, e em cada transação **Σ débitos = Σ créditos, por ativo**.

| Categoria | Aumenta com | Diminui com |
|---|---|---|
| Ativo, Despesa | Débito | Crédito |
| Passivo, Patrimônio líquido, Receita | Crédito | Débito |

O saldo de uma conta contábil é **Débitos − Créditos** quando o saldo normal é `DEBIT`, e **Créditos − Débitos** quando é `CREDIT`.

#### Equação contábil

**Débito e crédito são os dois lados de um lançamento** (débito à esquerda, crédito à direita), e não sinônimos de "diminuir" e "aumentar". O efeito de cada lado depende de onde a conta fica na equação contábil:

```
Ativo = Passivo + Patrimônio líquido
```

Receitas aumentam o patrimônio líquido e despesas o reduzem. Levando as duas para a equação:

```
Ativo + Despesas = Passivo + Patrimônio líquido + Receitas
 (lado do débito)          (lado do crédito)
```

- As contas do lado esquerdo (`ASSET`, `EXPENSE`) aumentam com débito.
- As contas do lado direito (`LIABILITY`, `EQUITY`, `REVENUE`) aumentam com crédito.
- Receita e despesa ficam em lados opostos porque têm efeitos opostos no patrimônio líquido.
- Como cada transação lança o mesmo valor nos dois lados (Σ débitos = Σ créditos), a equação nunca deixa de fechar.

Na plataforma, o lado de cada conta fica assim:

| Lado | Conta | Representa |
|---|---|---|
| Esquerdo | `1001` Reservas da plataforma (ativo) | O dinheiro que bancos e custódias guardam para a plataforma |
| Direito | `2001`–`2003` Saldos dos usuários (passivo) | O que a plataforma deve aos titulares |
| Direito | `4001` Receita com tarifas | O que a plataforma ganha, que aumenta o patrimônio líquido |
| Esquerdo | `5001` e `5002` Despesas | O que a plataforma gasta, que reduz o patrimônio líquido |

O mesmo lado pode aumentar uma conta e diminuir outra. Quem decide é o tipo da conta:

| Operação | Débito | Crédito | Efeito |
|---|---|---|---|
| Depósito de R$ 100 | `1001` (ativo) | `2001` (passivo) | As duas **aumentam**: a plataforma tem mais dinheiro e deve mais ao titular |
| Saque de R$ 30 | `2001` (passivo) | `1001` (ativo) | As duas **diminuem** |
| Tarifa de R$ 2 | `2001` (passivo) | `4001` (receita) | O que é devido ao titular diminui, e a receita aumenta |
| Rendimento de R$ 5 | `5001` (despesa) | `2001` (passivo) | A despesa aumenta, e o que é devido ao titular aumenta |

A posição dos ativos no lado do débito é uma **convenção histórica** das partidas dobradas, que antes se chamavam "Deve" (débito) e "Haver" (crédito). Na página de cada pessoa, o débito registrava o que ela devia ao comerciante (um direito dele, ou seja, um ativo), e o crédito registrava o que ela entregou a ele (uma dívida dele, ou seja, um passivo). O sistema funcionaria com os lados invertidos: o que importa é que fiquem opostos e que os dois lados sempre fechem.

Por isso um depósito é um **crédito** no saldo do titular, assim como o "crédito na conta" do extrato bancário. Do ponto de vista da plataforma, o saldo do titular é uma dívida com ele, e o passivo aumenta com crédito.

Regras: equilíbrio, atomicidade, imutabilidade, reversão (em vez de edição), separação por ativo e rastreabilidade (todo lançamento pertence a uma transação identificável).

Contabilização conceitual de cada operação (a contabilização implementada, com as três etapas de uma transferência, está em [Contabilização das operações](./chart-of-accounts.pt-br.md#contabilização-das-operações)):

| Operação | Débito | Crédito |
|---|---|---|
| Depósito de R$ 100 | 1001 Reservas da plataforma | 2001 Disponível (carteira do João) |
| Saque de R$ 30 | 2001 Disponível (carteira do João) | 1001 Reservas da plataforma |
| Transferência João → Maria | 2001 Disponível (João) | 2001 Disponível (Maria) |
| Reserva | 2001 Disponível (João) | 2002 Reservado (João) |
| Confirmação da reserva | 2002 Reservado (João) | 2001 Disponível (Maria) |
| Rendimento de R$ 50 | 5001 Despesas com rendimentos | 2001 Disponível (João) |
| Tarifa | 2001 Disponível (João) | 4001 Receita com tarifas |

A contrapartida real de um rendimento depende da origem econômica dele. Pode ser uma obrigação, uma conta de liquidação etc., não necessariamente uma despesa. A recomendação é ter **contas contábeis separadas por estado de saldo** (disponível, reservado e retido), para facilitar a conciliação.

### 6.2 Reversões contábeis

- Só transações contabilizadas podem ser revertidas, e **uma única vez**. Implementado: uma transação sem `LedgerTransaction` contabilizada é rejeitada com `400`.
- A reversão cria uma nova `Transaction` (`REVERSAL`) e uma nova `LedgerTransaction`, com os lançamentos invertidos. As duas ficam ligadas por `ReversalOriginID`. A original fica intacta.
- Campos que podem ser acrescentados: `ReversedBy` e `ReversalReason`.
- **Reversão não é cancelamento.** Uma transação pendente é cancelada liberando o valor reservado (status `CANCELLED`). Uma transação contabilizada precisa de reversão.

### 6.3 Idempotência

Uma entidade `IdempotencyKey` (`Key`, `OwnerID`, `Operation`, `RequestHash`, `TransactionID`, `Status` `PROCESSING|COMPLETED|FAILED`, `Response`, `ExpiresAt`) com `UNIQUE(owner_id, operation, key)`.

- Se a chave já existe e está concluída, a resposta anterior é devolvida.
- Se a chave já existe com um `RequestHash` diferente, a requisição é rejeitada.
- A chave e a transação financeira são gravadas de forma atômica.

O plano é começar pela criação de transações.

### 6.4 Concorrência

- O bloqueio pessimista já está implementado (ver seção 5).
- Usar optimistic locking com `Wallet.Version` como complemento.
- Usar `SERIALIZABLE` só onde necessário, com política de retry. As constraints `CHECK` e `UNIQUE` básicas já existem (ver seção 5).
- Testar transferências simultâneas.

### 6.5 Conciliação e reconstrução de saldos

- **Equilíbrio**: validar Σ débitos − Σ créditos = 0 por ativo em cada contabilização (já validado por `validateLedgerEntries` antes de gravar).
- **Conciliação** (`ReconciliationService`): comparar os saldos materializados (livre, reservado, retido) com os saldos calculados pelo ledger, gerar relatórios de divergência e **não** corrigir nada automaticamente.
- **Reconstrução** (`BalanceReconstructionService`): recalcular o saldo de uma conta ou carteira a partir dos lançamentos, ordenados e interpretados pelo saldo normal, inclusive em uma data passada.
- **Snapshots** (`BalanceSnapshot`: `LedgerAccountID`, ativo, saldos de débito e crédito, `LastEntrySequence`) para acelerar reconstruções. Snapshots e saldos materializados são **projeções** e nunca substituem os lançamentos.

### 6.6 Auditoria imutável

- Uma entidade `AuditLog` (`ActorID`, `EventType`, `EntityType`, `EntityID`, `Payload`, `PreviousHash`, `EventHash`, `CreatedAt`), com eventos como `WALLET_CREATED`, `TRANSACTION_COMPLETED`, `TRANSACTION_REVERSED` e `LEDGER_ENTRY_POSTED`.
- **Hash chaining**: Hₙ = SHA256(Hₙ₋₁ + eventoₙ), calculado sobre uma representação canônica do evento.
- Proibir `UPDATE`/`DELETE` em lançamentos contabilizados e em eventos de auditoria, com permissões específicas no banco.
- Publicar **checkpoints** dos hashes, assinados ou ancorados em blockchain, para detectar a reescrita da cadeia inteira.
- Nunca incluir CPF, CNPJ, senhas ou chaves nos eventos públicos.

### 6.7 Rendimentos e valorização

- Suportar os dois tipos, **em registros separados**:
  - **Rendimento por quantidade**: transação `YIELD` com lançamentos.
  - **Valorização de mercado**: calculada com `AssetPrice`, sem lançamentos.

### 6.8 Integração com o serviço Payments

Um dos próximos passos é integrar o Ledger com o **Payments**, um serviço separado que vai gerenciar as integrações com os diferentes meios e plataformas de pagamento:

- PIX;
- cartões de crédito e débito;
- transferências bancárias (ex.: SEPA, wire, TED, DOC...);
- carteiras de criptoativos.

Divisão de responsabilidades:

| Sistema | Responsabilidade |
|---|---|
| Ledger | Carteiras, saldos, regras das transações e contabilização. Continua sendo a fonte de verdade financeira e não conhece o protocolo de cada meio de pagamento |
| Payments | Comunicação com bancos, processadoras de cartão e redes cripto: iniciar cobranças e pagamentos, acompanhar sua situação e informar o resultado ao Ledger |

Fluxos previstos:

- **Entrada** (`DEPOSIT`): o Payments confirma o recebimento, e o Ledger credita a carteira.
- **Saída** (`WITHDRAWAL` e os pagamentos das carteiras `CHECKING_EXTERNAL` e `CRYPTO_EXTERNAL`): o Ledger reserva o saldo e pede o pagamento ao Payments. Na confirmação, o saldo reservado é debitado. Na falha, é liberado.
- **Estorno**: um pagamento devolvido ou contestado (ex.: chargeback de cartão) gera uma `REVERSAL`, e a transação original não é editada.

O que o Ledger precisa ter para isso:

- Transações que ficam `PENDING` até a confirmação externa e podem ser canceladas (`CANCELLED`). Hoje toda transação é concluída ou rejeitada na própria requisição.
- As contas de valores em liquidação (`11xx`) do [plano de contas](./chart-of-accounts.pt-br.md#fora-do-plano-inicial).
- Idempotência (seção 6.3), porque a mesma confirmação pode chegar mais de uma vez.
- Uma ligação com o pagamento externo. `ReferenceID` já pode guardar o identificador gerado pelo Payments.
- Conciliação entre as transações do Ledger e os pagamentos do Payments.

O Ledger não deve receber nem guardar dados de cartão.

A definir: a forma de comunicação (HTTP, eventos ou os dois), a autenticação entre os serviços e o que acontece quando o Payments fica sem resposta.

### 6.9 Dados pessoais e bancários em uma aplicação separada

A ideia é tirar do Ledger os dados pessoais dos titulares e os dados bancários das contas, guardando-os em **outra aplicação, com um banco de dados separado e os dados criptografados com base em um salt e um secret**. Assim, um vazamento do banco do Ledger não expõe quem são os titulares, e o ledger pode ser auditado sem dados pessoais. O nome dessa aplicação ainda não foi definido.

| Dado | Hoje no Ledger | Planejado |
|---|---|---|
| Documento do titular | `Owner.UniqueIdentifier`, em texto puro | Na aplicação separada, criptografado. O Ledger guarda só uma referência opaca |
| Dados bancários e cripto da conta externa | Campos bancários e cripto de `Account`, em texto puro | Na aplicação separada, criptografados. O Ledger guarda só a referência da conta |
| Chaves de pagamento (CPF, telefone, e-mail) | `AccountIdentifier.Value`, em texto puro | Na aplicação separada, criptografadas |
| Tipo e país do titular, carteiras, saldos e transações | Ledger | Continuam no Ledger |

Como proteger os dados:

- **Secret**: valor secreto da aplicação, guardado fora do banco (variável de ambiente ou cofre de segredos) e nunca gravado junto com os dados. Quem obtém só o banco não consegue ler os dados.
- **Salt**: valor aleatório por registro, guardado junto com ele. Não é secreto. Faz com que o mesmo documento gere resultados diferentes e que cada registro tenha a própria chave.
- **Criptografia**: a chave de cada registro é derivada do secret e do salt (ex.: HKDF), e o dado é cifrado com um algoritmo autenticado (ex.: AES-256-GCM, com um nonce novo a cada gravação). Precisa ser reversível, porque os dados bancários são lidos para fazer pagamentos. Um hash com salt não serviria.
- **Busca e unicidade**: como o salt muda a cada registro, o dado cifrado não serve para procurar um titular nem para impedir duplicados. Para isso, é guardado também um HMAC determinístico de `PAÍS:TIPO:DOCUMENTO`, com um secret diferente do da criptografia e índice único. Sem o secret, o HMAC não pode ser testado contra todos os CPFs possíveis, o que um hash simples permitiria.
- **Troca de secret**: cada registro guarda a versão do secret usado, para que ele possa ser trocado aos poucos.
- **Acesso**: só serviços autorizados leem os dados, e cada leitura é registrada em auditoria.

Impacto no Ledger:

- A validação do documento (`validateOwner`) e o uso de `UniqueIdentifier` na busca do titular mudam de lugar ou passam a usar a referência opaca.
- Os logs das requisições já mascaram os campos sensíveis (`uniqueIdentifier`, `accountNumber`, `iban`, `bic`, `routingCode`, `branchCode`, `cryptoAddress`, `cryptoMemo`...) em qualquer profundidade do corpo e nos parâmetros de consulta, omitem corpos que não são JSON ou são grandes demais, e o logger do GORM parametriza as consultas, então os dados ficam fora dos logs. Os nomes dos campos mascarados mudarão quando os dados forem para a aplicação separada.
- Os titulares, as contas e as chaves já cadastrados precisam ser migrados, e as colunas em texto puro, removidas.

A definir: o nome da aplicação, se o Payments lê os dados direto dela ou por meio do Ledger, como os secrets são guardados e trocados, e como excluir os dados de um titular (LGPD/GDPR) sem perder o histórico financeiro.

### 6.10 Fases posteriores

- **Identidade**: login por CPF/CNPJ e senha com hash seguro (OWASP), sessões, autorização por carteira e privacidade do histórico. A proteção do documento está na seção 6.9.
- **Criptografia e blockchain**: assinaturas (Ed25519), consenso (referências: Hyperledger Fabric, CometBFT, Ethereum), um ledger auditável publicamente sem dados pessoais e integração com redes cripto.
- **Escala**: Kafka ou processamento assíncrono, particionamento, replicação, SQL distribuído (CockroachDB), base analítica (ClickHouse) e testes de carga.

### 6.11 Referências de estudo

TigerBeetle, Formance, Modern Treasury (ledger), PostgreSQL (isolamento e locking), GORM (transações e locking), Hyperledger Fabric, CometBFT, Ethereum, pacote `crypto` do Go, OWASP Cheat Sheets, OpenID Connect e Apache Kafka.

## 7. Divergências entre o código e o modelo planejado

- As transações criadas **antes** de a contabilização no ledger existir não têm `LedgerTransaction` nem `LedgerEntry` (não foram preenchidas retroativamente) e, por isso, não podem ser revertidas (`400`).
- `PURCHASE` e `SALE` com uma única carteira contabilizam apenas uma metade da conversão entre ativos (pela `3101`), já que uma transação tem um único ativo. O sistema não liga as duas metades.
- `WITHDRAWAL` e `FEE` sem carteira de destino de um ativo `UNBACKED` (como `POINTS`) não têm conta contábil de contrapartida e são rejeitados (`400`, gravados como `FAILED`).
- As carteiras `CHECKING_EXTERNAL` e `CRYPTO_EXTERNAL` podem ser criadas, mas ainda não são usadas em pagamentos e transferências para fora da plataforma, e as chaves de pagamento (`AccountIdentifier`) não podem ser cadastradas pela API.
- A unicidade `ATIVO:TITULAR:TIPO` entre as carteiras ativas ainda não é garantida: o mesmo titular pode ter duas carteiras `ACTIVE` do mesmo ativo e tipo.
- Os lançamentos ainda não são imutáveis no banco (`UPDATE` e `DELETE` não são bloqueados) e os saldos das carteiras não são conciliados automaticamente com os lançamentos. Os seeds ainda gravam direto no banco, sem passar pelas validações.
- Titulares cadastrados antes da validação podem ter documentos inválidos ou `COUNTRY_UNKNOWN`, e continuam sendo encontrados pela busca.
- A API ainda não tem autenticação nem autorização e só deve ser exposta em uma rede privada (ver a seção 6.10).

## 8. Checklist de funcionalidades e conceitos

### Fundamentos do domínio

- [x] Representação monetária em inteiros na menor unidade do ativo (sem float)
- [x] Entidade genérica de ativos (`Asset`) com tipo (fiat, cripto, sem lastro) e casas decimais
- [x] Carteira de um único ativo, ligada a um titular
- [x] Saldos separados em livre, reservado e retido
- [x] Distinção entre `Wallet`, `Account` (conta externa) e `LedgerAccount` (conta contábil)
- [x] Regras de partidas dobradas documentadas
- [x] Entidades contábeis modeladas (`LedgerAccount`, `LedgerTransaction`, `LedgerEntry`)
- [x] Entidade de cotações modelada (`AssetPrice`)
- [x] Entidades de conta externa e chaves de pagamento modeladas (`Account`, `AccountIdentifier`)
- [x] Seed de ativos suportados
- [x] Validar o limite do `int64`: casas decimais por ativo, saldo total da carteira e valor da requisição
- [x] Plano de contas inicial cadastrado (seed de `LedgerAccount`, ver [`chart-of-accounts.pt-br.md`](./chart-of-accounts.pt-br.md))
- [x] Validar a compatibilidade entre `NormalBalanceDirection` e `LedgerAccount.Type` (`validateLedgerAccount`, chamada quando as contas contábeis de um novo ativo são criadas)
- [x] Validar o titular na criação: `OwnerType` (`INDIVIDUAL` | `COMPANY`), `CountryCode` suportado (`BR`, `US` ou `EU`) e documento não vazio
- [x] Validar o formato do documento conforme o país e o tipo do titular (dígitos verificadores de CPF/CNPJ, numéricos ou alfanuméricos, e formato de SSN/EIN)
- [x] Validar os campos da conta externa conforme o `Kind` (`validateAccount`, chamada por `POST /account`)
- [x] Validar que o `Price` de uma cotação é positivo (`validateAssetPrice`, chamada por `POST /asset-price`)
- [x] Validar que o ativo de um `LedgerEntry` é o mesmo da sua `LedgerAccount` (`validateLedgerEntries`, chamada ao contabilizar cada transação)
- [x] Aceitar lançamentos só em contas contábeis `ACTIVE` (`validateLedgerEntries`)
- [x] Validar que a `Sequence` dos lançamentos de uma `LedgerTransaction` começa em 1 e não tem lacunas (`validateLedgerEntries`)
- [x] Regra de conta externa por `WalletType` (obrigatória, opcional ou proibida)
- [x] Aceitar `YIELD` só quando a carteira que gerou o rendimento é `SAVINGS` ou `INVESTMENT` (a origem, quando informada, ou o destino)
- [x] Travar o saldo de `INVESTMENT` até o resgate ou vencimento do investimento
- [x] Usar `CHECKING_EXTERNAL` e `CRYPTO_EXTERNAL` nos pagamentos e transferências para fora da plataforma

### Persistência

- [x] PostgreSQL com GORM
- [x] Separação entre modelos de domínio e de persistência
- [x] Repositório genérico (CRUD, filtros, joins, transações)
- [x] Geração de migrações com Atlas a partir dos modelos GORM
- [x] Transações atômicas no banco
- [x] UUIDs como identificadores
- [x] Documento do titular único (índice único)
- [x] Exclusão lógica (soft delete) e desativação de carteiras
- [x] Migração versionada sincronizada com os modelos atuais
- [x] `UNIQUE (ledger_transaction_id, sequence)` em `ledger_entries`
- [x] Constraints `CHECK` (valor > 0, direção válida, saldos ≥ 0)
- [x] Unicidade `ATIVO:TITULAR:TIPO` entre as carteiras `ACTIVE` (índice único parcial `UNIQUE (asset_id, owner_id, type) WHERE status = 'ACTIVE' AND deleted_at IS NULL` em `wallets`, com erro de validação na criação e na reativação)
- [ ] Persistir cada investimento realizado, incluindo data e hora, valor, título, período de vencimento, rendimento e período de rendimento, status (em processamento, liquidado ou falhou) e modalidade/prazo de resgate (imediato, diário, mensal, semestral ou anual); prazos maiores de resgate correspondem a rendimentos maiores

### Carteiras e titulares

- [x] Criar carteira, criando o titular quando ele não existe
- [x] Listar carteiras com filtros
- [x] Consultar carteira com ativo, titular e conta externa
- [x] Desativar carteira preservando o histórico
- [x] Novas carteiras com saldos zerados
- [x] Vincular conta externa (`Account`) pela API, habilitando `CHECKING_EXTERNAL` e `CRYPTO_EXTERNAL`
- [x] Validar que a conta externa de uma carteira pertence ao mesmo titular e tem o tipo correspondente ao da carteira
- [ ] Consulta, alteração e exclusão de contas externas, e CRUD de chaves de pagamento (só existe a criação de contas)
- [x] Endpoints de criação de ativos e cotações
- [x] Criar titulares, ativos (com suas contas contábeis), cotações e contas externas pela API, com `409` para titulares e ativos duplicados
- [x] Rejeitar a criação de carteiras de ativos `INACTIVE`

### Transações

- [x] Criar transação com validações (valor positivo, carteiras distintas, mesmo ativo, ativas, saldo suficiente)
- [x] Transferência em duas etapas via retenção, sem conclusão parcial
- [x] Aplicação dos 12 tipos de transação aos saldos
- [x] Gravação de transações rejeitadas como `FAILED`
- [x] Listar e consultar transações com filtros
- [x] Preencher `AssetID` da transação a partir das carteiras
- [x] Informar `Description` e `ReferenceID` pela API
- [x] Usar `ReservedBalance` em `RESERVE`/`RELEASE`
- [x] Depósitos e saques com uma carteira só (sem exigir duas carteiras internas)
- [x] Transações com carteira opcional (`YIELD`, `SALE`, `FEE`, `PURCHASE`) e entre carteiras de tipos diferentes
- [x] Reversão de transações concluídas, ligada à original e sem reversão dupla
- [x] Respostas `400`/`404`/`422` conforme o tipo de erro da transação
- [x] Rejeitar ativos `INACTIVE` e estouro de saldo nas transações
- [x] Registrar no ledger a contrapartida externa de depósitos e saques (reservas da plataforma `1001`)
- [ ] Fluxo de vencimento e resgate de investimentos conforme o título e o ativo
- [ ] Cancelamento de transações pendentes (`CANCELLED`)

### Núcleo contábil (Marco 1)

- [x] Gerar `LedgerTransaction` e `LedgerEntry` para cada transação
- [x] Validar o equilíbrio débito = crédito por ativo
- [ ] Lançamentos imutáveis (bloquear `UPDATE`/`DELETE` depois de `POSTED`)
- [x] Referência à carteira afetada em `LedgerEntry`
- [x] Contas contábeis por estado de saldo (disponível, reservado, retido: `2001`, `2002` e `2003` no seed do plano de contas)
- [x] Reversões contábeis ligadas à original, sem reversão dupla
- [ ] Idempotência das requisições (`IdempotencyKey`)
- [x] Bloqueio pessimista (`SELECT ... FOR UPDATE`) em ordem determinística
- [ ] Optimistic locking com `Wallet.Version`
- [ ] Reconstrução de saldos pelo histórico de lançamentos
- [ ] Conciliação entre saldos materializados e o ledger
- [ ] Snapshots de saldo (`BalanceSnapshot`)

### Rendimentos e valorização

- [x] Tipo de transação `YIELD`
- [x] Modelagem de cotações (`AssetPrice`)
- [x] Contabilização de rendimentos (despesa `5001`/`5002` × passivo do usuário `2001`; a contrapartida como obrigação não é modelada)
- [ ] Cálculo do valor de mercado das carteiras a partir das cotações

### Auditoria e observabilidade

- [x] Logs estruturados de requisições e respostas HTTP com `requestId`
- [x] Logs com contexto por handler
- [ ] Trilha de auditoria imutável (`AuditLog`)
- [ ] Hash chaining dos eventos de auditoria
- [ ] Checkpoints assinados ou ancorados em blockchain

### Testes

- [x] Testes unitários das operações de saldo da carteira
- [x] Testes da aplicação de todos os tipos de transação
- [x] Testes de preservação dos saldos em caso de falha (saldo insuficiente e transações inválidas)
- [ ] Testes do fluxo completo de `TransactionService.Create` (status `COMPLETED`/`FAILED` e rollback no banco)
- [ ] Testes automatizados de concorrência (hoje validados só manualmente, contra um PostgreSQL local)
- [ ] Testes de integração com banco real
- [ ] Testes dos handlers e da API

### Infraestrutura

- [x] Configuração por variáveis de ambiente
- [x] Docker Compose (PostgreSQL e Redis)
- [x] Makefile (run, build, test, migrações)
- [x] Health check
- [x] Raiz de composição (`packages/container`) compartilhada pela API e pelos futuros consumidores de fila
- [x] Limite do corpo da requisição (1 MiB), timeouts do servidor e respostas `500` genéricas, com os erros reais só nos logs
- [x] Documentação da API (OpenAPI/Swagger) apenas em modo desenvolvimento
- [ ] Uso do Redis (cache)
- [ ] Lint (`go vet`, `golangci-lint`) e CI

### Diagramas

- [ ] Desenhar os principais fluxos no [Mermaid](https://mermaid.js.org/intro/) (ex.: criação de transação com a contabilização, reversão, criação de carteira com o titular e a integração com o Payments), dentro dos documentos Markdown para que o GitHub os renderize
- [ ] Desenhar o banco de dados no [DBDiagram](https://dbdiagram.io/home) (DBML), com as tabelas, colunas, índices e relacionamentos, mantido em sincronia com as migrações

### Integração com o Payments

- [ ] Definir a comunicação e a autenticação entre o Ledger e o Payments
- [ ] Transações `PENDING` até a confirmação do Payments, com conclusão, falha e cancelamento
- [ ] Contas de valores em liquidação (`11xx`) no plano de contas
- [ ] Depósitos confirmados pelo Payments
- [ ] Saques e pagamentos executados pelo Payments, com reserva do saldo até a confirmação
- [ ] Estornos e contestações informados pelo Payments (`REVERSAL`)
- [ ] Conciliação entre as transações do Ledger e os pagamentos do Payments
- [ ] Meios de pagamento no Payments: PIX, cartões de crédito e débito, transferências bancárias e carteiras de criptoativos

### Dados pessoais e bancários em aplicação separada

- [ ] Definir o nome, o contrato e o controle de acesso da aplicação
- [ ] Banco de dados separado para os dados pessoais e bancários
- [ ] Criptografia dos dados do titular, da conta externa e das chaves de pagamento com base em salt e secret
- [ ] HMAC determinístico do documento para busca e unicidade
- [ ] Guardar os secrets fora do banco, com versão e troca
- [ ] Trocar os dados pessoais e bancários do Ledger por referências opacas e migrar os registros existentes
- [x] Mascarar dados pessoais e bancários nos logs das requisições (e parametrizar os logs do banco)
- [ ] Auditoria das leituras dos dados

### Identidade e segurança (fase 4)

- [ ] Login por CPF/CNPJ e senha com hash seguro
- [ ] Autenticação via token JWT ou sessão, com expiração e renovação
- [ ] Autorização por carteira e privacidade do histórico

### Descentralização e escala (fases 5 e 6)

- [ ] Assinaturas digitais das operações
- [ ] Blockchain e consenso distribuído
- [ ] Ledger auditável publicamente sem exposição de dados pessoais
- [ ] Processamento assíncrono (Kafka), particionamento e replicação
- [ ] Testes de carga para grandes volumes
