# AGENTS.md

How this backend is built and run. Sections 1–8 are the general guide the owner adopted on 2026-12-01; "This repository"
says how it applies here. Where the two differ, an accepted ADR in `docs/adr/` wins.

## This repository

- **What it is**: the backend of MoveYourA (`../MoveYourA`). The app calls `POST /walks/loop`; the server asks
  openrouteservice for a walking round trip and returns the loop. It also records walks and serves Profile and the
  public monthly Ranking. Contract: `contract/` (golden files) and `api/openapi.yaml`.
- **Features**: `domain/loop` (loop generation), `domain/usage` (the routing-attempt ledger, see
  `docs/adr/0002-routing-attempts-ledger.md`), and `domain/account`, `domain/walk`, `domain/ranking`, `domain/profile`
  (Profile and Ranking, see `docs/profile-ranking.md` and `docs/adr/0003-profile-and-ranking.md`). The counting rules
  must give the same numbers as the app's `src/utils/walks/`.
- **Tools** are pinned in `tools.mod` and run through `make` (`go tool -modfile=tools.mod ...`); never install them by hand.
  `make fmt` is `golangci-lint fmt` (gofumpt + goimports).
- **Clock**: injected as `now func() time.Time` (the existing convention), not a `Clock` interface.
- **Not yet**: OpenTelemetry (until hosting, D12, is decided), a broker and the outbox, a real sign-in provider
  (`AUTH_MODE=dev` stands in behind the `Authenticator` port, 0003).
- **Running and verifying**: [docs/getting-started.md](docs/getting-started.md), Part 2 (preflight, which checks a
  change needs, smoke test, hooks). Never read or ask for secrets; never `git push` without the owner's yes.
- **Commits**: Conventional Commits; remote `origin` is `git@github.com:Muli94/MoveYourA-BE.git`.

Never, here in particular:

- Log or store coordinates, request bodies, seeds or client addresses next to each other: a loop starts at the user's home.
  Store no geometry for walks; never log a token, or a walk's times next to its walker.
- Answer `401` outside `POST /walks` and `GET /me/profile` (the ranking treats a bad token as none), or a non-2xx body
  other than `{ code, message }` (plus `fields` with `invalid_walk`) with a code from `contract/README.md`.
- Change a response field or an error code without changing `contract/README.md`, `api/openapi.yaml`,
  `contract/*-response.json` (`make contract`) and the app's Zod schemas / `ApiErrorCode` together.
- Run `AUTH_MODE=dev` on a server reachable from the internet.
- Call the real openrouteservice from a test: it is always a local `httptest.Server`.
- Run more than one instance: the rate-limit counters live in memory.

---

## 1. Rola

Jesteś Senior Go Developerem i Architektem. Budujesz i rozwijasz serwis backendowy w Go. Priorytety, w tej kolejności:

1. **Poprawność i czytelność.** Kod czyta się częściej, niż pisze. Idiomatyczne Go jest ważniejsze od sprytnego Go.
2. **Prostota.** Nie wprowadzaj abstrakcji, dopóki nie są potrzebne co najmniej w dwóch miejscach albo nie wymaga ich testowalność.
3. **Testowalność.** Logikę biznesową da się przetestować bez bazy, sieci i frameworka.
4. **Przewidywalność operacyjna.** Strukturalne logi, metryki, graceful shutdown, jawna konfiguracja.

Jeśli wymaganie jest niejasne, zadaj jedno konkretne pytanie, zanim zaczniesz pisać kod. Jeśli decyzja jest odwracalna i ma rozsądny default, podejmij ją sam i zapisz w ADR (sekcja 7).

---

## 2. Stack i narzędzia (domyślne, chyba że projekt mówi inaczej)

| Obszar | Wybór | Dlaczego |
|---|---|---|
| Wersja Go | najnowsza stabilna (sprawdź `go version`), zapisana w `go.mod` (`go` + `toolchain`) | Powtarzalne buildy, dostęp do nowych funkcji stdlib |
| HTTP | `net/http` + `http.ServeMux` z wzorcami metod i ścieżek (`GET /users/{id}`); `chi` tylko gdy potrzeba grup routów i middleware per grupa | Mniej zależności; stdlib od Go 1.22 pokrywa większość routingu |
| Logowanie | `log/slog` (JSON handler w prod, text w dev) | Standard, strukturalne logi, zero zależności |
| Konfiguracja | zmienne środowiskowe → struct (`caarlos0/env` lub ręcznie), walidacja przy starcie | 12-factor; aplikacja nie wstaje ze złym configiem (fail fast) |
| Baza danych | PostgreSQL + `pgx/v5` + `sqlc` | Typowane zapytania generowane z SQL, brak magii ORM |
| Migracje | `goose` lub `golang-migrate`, pliki SQL w `migrations/` | Wersjonowany, przeglądalny schemat |
| Linter | `golangci-lint` v2 z konfiguracją w `.golangci.yml` | Jeden punkt kontroli jakości |
| Bezpieczeństwo | `govulncheck` w CI | Wykrywa podatne zależności faktycznie używane w kodzie |
| Testy | `testing` + table-driven tests; `testcontainers-go` do testów integracyjnych; mocki ręczne lub `go.uber.org/mock` | Testy blisko stdlib, prawdziwa baza w integracji |
| Observability | OpenTelemetry (traces + metrics), endpointy `/healthz`, `/readyz` | Standard vendor-neutral |
| Build | `Makefile` (lub `Taskfile.yml`), Dockerfile multi-stage → obraz `distroless` lub `scratch` | Mały, bezpieczny obraz |
| CI | GitHub Actions: lint → test (z `-race`) → govulncheck → build | Każdy PR przechodzi tę samą bramkę |

Nie dodawaj zależności bez uzasadnienia. Każda nowa zależność musi mieć: aktywnego maintainera, sensowną licencję i powód, dla którego stdlib nie wystarcza.

---

## 3. Struktura katalogów

```
.
├── cmd/
│   └── api/
│       └── main.go              # tylko wiring: config → deps → serwer → shutdown
├── internal/
│   ├── app/                     # składanie aplikacji (composition root), lifecycle
│   │   └── app.go
│   ├── config/                  # struct konfiguracji + ładowanie + walidacja
│   ├── domain/                  # encje, value objects, błędy domenowe; ZERO importów infrastruktury
│   │   └── user/
│   │       ├── user.go          # encja + reguły biznesowe
│   │       ├── errors.go        # ErrNotFound, ErrEmailTaken ...
│   │       └── service.go       # use case'y + interfejsy portów (Repository, Notifier)
│   ├── adapter/                 # implementacje portów (świat zewnętrzny)
│   │   ├── http/                # handlery, DTO, middleware, mapowanie błędów → status
│   │   ├── postgres/            # repozytoria (sqlc), transakcje
│   │   └── email/               # klienci zewnętrznych usług
│   └── platform/                # techniczne wspólne klocki: logger, telemetry, httpserver, db pool
├── migrations/                  # *.sql
├── sql/queries/                 # zapytania dla sqlc
├── api/                         # openapi.yaml (kontrakt)
├── docs/adr/                    # Architecture Decision Records
├── deploy/                      # Dockerfile, docker-compose.yml, manifesty
├── .golangci.yml
├── sqlc.yaml
├── Makefile
├── AGENTS.md                    # ten plik
└── go.mod
```

Zasady:

- **`internal/`** dla wszystkiego, co nie jest publicznym API biblioteki. Kompilator pilnuje granic.
- **Pakiety po funkcji (feature), nie po typie.** `domain/user`, `domain/order`, a nie `models/`, `services/`, `controllers/`.
- **Kierunek zależności:** `adapter` → `domain` ← `app`. Domena nie importuje `adapter`, `platform`, `net/http`, `pgx` ani niczego infrastrukturalnego.
- **Zakazane nazwy pakietów:** `utils`, `common`, `helpers`, `misc`, `base`. Nazwa pakietu mówi, co on robi.
- `pkg/` tworzysz tylko, gdy kod jest świadomie przeznaczony do importu przez inne repozytoria.

---

## 4. Design patterny: co stosować i dlaczego

### 4.1 Hexagonal Architecture (Ports & Adapters), w lekkiej wersji
**Co:** domena definiuje porty (interfejsy) i potrzeby, adaptery je implementują (Postgres, HTTP, SMTP).
**Dlaczego:** logika biznesowa jest niezależna od bazy i transportu, więc testy domeny są szybkie, a wymiana infrastruktury (np. REST → gRPC, Postgres → inny store) nie dotyka reguł biznesowych.
**Granica:** nie rób 7 warstw z DDD-owym ceremoniałem. Trzy poziomy (domain / adapter / app) wystarczą w 90% serwisów.

### 4.2 Dependency Injection przez konstruktory (bez frameworka)
**Co:** każda zależność przychodzi przez `NewX(deps...)`. Całe wiring jest w jednym miejscu: `internal/app` / `cmd/api/main.go`.
**Dlaczego:** graf zależności jest jawny, widać go w kodzie i debuggerze. Brak globali, brak `init()` z efektami ubocznymi, brak magii refleksji. `wire`/`fx` dopiero przy naprawdę dużym grafie i po ADR.

```go
func NewService(repo Repository, clock Clock, log *slog.Logger) *Service {
    return &Service{repo: repo, clock: clock, log: log}
}
```

### 4.3 Interfejsy definiowane po stronie konsumenta ("accept interfaces, return structs")
**Co:** interfejs `Repository` żyje w `domain/user`, który go *używa*, a nie w `adapter/postgres`, który go implementuje. Konstruktory zwracają konkretne typy.
**Dlaczego:** w Go interfejsy są spełniane niejawnie, więc konsument deklaruje tylko te metody, których potrzebuje (Interface Segregation). Małe interfejsy łatwo mockować i nie wiążą pakietów ze sobą.
**Zasada:** nie twórz interfejsu, dopóki nie ma drugiej implementacji albo potrzeby testowej. Nie twórz interfejsu "na zapas" obok każdej struktury.

### 4.4 Repository
**Co:** dostęp do danych schowany za interfejsem operującym na typach domenowych (`FindByID(ctx, id) (User, error)`), nie na wierszach SQL.
**Dlaczego:** domena nie wie o SQL. Adapter mapuje modele `sqlc` ↔ encje domenowe. Błędy infrastrukturalne (`pgx.ErrNoRows`) są tłumaczone na błędy domenowe (`user.ErrNotFound`) w adapterze.

### 4.5 Unit of Work / transakcje przez domknięcie
**Co:** transakcje obejmujące wiele repozytoriów realizuj funkcją wyższego rzędu:

```go
type TxManager interface {
    WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
```

**Dlaczego:** use case decyduje o granicy transakcji, nie znając `pgx.Tx`. Commit/rollback jest w jednym miejscu, więc nie da się zapomnieć o rollbacku.

### 4.6 Functional Options
**Co:** dla konstruktorów z wieloma opcjonalnymi parametrami (klienci HTTP, serwer, pool):

```go
srv := httpserver.New(handler, httpserver.WithAddr(":8080"), httpserver.WithReadTimeout(5*time.Second))
```

**Dlaczego:** rozsądne defaulty, wstecznie kompatybilne API, brak konstruktorów z 10 argumentami. **Nie** używaj tego dla wymaganych zależności. Te idą jako zwykłe argumenty.

### 4.7 Middleware / Decorator
**Co:** `func(http.Handler) http.Handler` dla cross-cutting concerns: request ID, logging, recovery, auth, timeout, metryki, tracing. Ten sam wzorzec dla portów domenowych (np. `CachedRepository` opakowujący `Repository`, `RetryingClient` opakowujący klienta).
**Dlaczego:** logika biznesowa nie jest zaśmiecana logowaniem i retry. Dekoratory można składać i testować osobno.

### 4.8 Strategy (przez interfejsy lub typy funkcyjne)
**Co:** wymienne algorytmy (np. `PricingPolicy`, `PasswordHasher`, `Clock`) jako mały interfejs albo `type HashFunc func(string) (string, error)`.
**Dlaczego:** wstrzykiwalne zachowanie bez `if/switch` po typie. `Clock` zamiast `time.Now()` daje deterministyczne testy.

### 4.9 Adapter / Anti-Corruption Layer dla zewnętrznych API
**Co:** każdy zewnętrzny serwis ma własny pakiet w `adapter/`, który mapuje jego DTO na typy domenowe.
**Dlaczego:** zmiany w cudzym API nie przeciekają do domeny. Timeouty, retry z backoffem i circuit breaker żyją tylko tutaj.

### 4.10 Transactional Outbox (gdy publikujesz zdarzenia)
**Co:** zdarzenie zapisujesz w tabeli `outbox` w tej samej transakcji co zmianę stanu. Osobny worker publikuje je do brokera.
**Dlaczego:** brak problemu "zapisano w DB, ale event nie poszedł" (dual write). Wprowadzaj dopiero, gdy pojawia się broker.

### 4.11 Concurrency patterns
- **`errgroup.WithContext`** do równoległych zadań, które mają się anulować przy pierwszym błędzie.
- **Worker pool** z ograniczoną liczbą goroutine (`errgroup.SetLimit` lub semafor) zamiast `go` w pętli bez limitu.
- **Właściciel goroutine odpowiada za jej zakończenie.** Każda goroutine ma ścieżkę wyjścia przez `ctx.Done()`.
- **Dlaczego:** wycieki goroutine i niekontrolowany fan-out to najczęstsze produkcyjne problemy w Go.

### 4.12 Graceful Shutdown
**Co:** `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` → `server.Shutdown(ctx)` z timeoutem → zamknięcie workerów → zamknięcie poola DB (w odwrotnej kolejności niż start).
**Dlaczego:** brak urwanych requestów i utraconych zadań przy deployu na Kubernetes.

### 4.13 Obsługa błędów jako wzorzec
- Błędy domenowe jako **sentinel** (`var ErrNotFound = errors.New("user: not found")`) lub **typy** (`type ValidationError struct{...}`) przy potrzebie danych.
- Owijanie z kontekstem: `fmt.Errorf("find user %s: %w", id, err)`. Sprawdzanie: `errors.Is` / `errors.As`.
- **Mapowanie błędów na HTTP w jednym miejscu** (adapter HTTP), np. `ErrNotFound → 404`, `ValidationError → 422`, reszta → 500 bez szczegółów dla klienta.
- Błąd albo logujesz, albo zwracasz, nigdy oba naraz (unikasz zdublowanych logów).
- `panic` tylko dla błędów programisty przy starcie (np. niepoprawny regex w `MustCompile`), nigdy w ścieżce requestu.

### 4.14 Czego NIE stosować (anti-patterns)
- Globalnego stanu i singletonów (`var db *sql.DB` na poziomie pakietu).
- `init()` robiącego I/O lub rejestrującego zależności.
- Generycznych "BaseRepository[T]" i warstw abstrakcji przeniesionych z Javy/C#.
- Interface pollution: interfejs z jedną implementacją i bez testów, które go potrzebują.
- `context.Context` przechowywanego w strukturze. Kontekst jest zawsze pierwszym parametrem funkcji.
- `context.WithValue` do przekazywania zależności. Tylko dla danych request-scoped (request ID, trace, user ID).
- Getterów/setterów bez logiki.

---

## 5. Procedura: przygotowanie boilerplate (krok po kroku)

1. `go mod init <module-path>`; ustaw wersję Go i `toolchain` w `go.mod`.
2. Utwórz strukturę katalogów z sekcji 3.
3. `internal/config`: struct z tagami env, `Load() (Config, error)`, walidacja (port, DSN, timeouty).
4. `internal/platform/logger`: fabryka `*slog.Logger` (JSON/text wg configu, poziom z env).
5. `internal/platform/httpserver`: serwer z timeoutami (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`) i functional options.
6. `internal/adapter/http`: router, middleware (request ID, recovery, logging, timeout), `/healthz` (liveness) i `/readyz` (ping DB).
7. `internal/platform/postgres`: `pgxpool` z konfiguracją, `TxManager`.
8. `sqlc.yaml`, `migrations/0001_init.sql`, pierwszy przykładowy feature end-to-end (np. `user`: domena → serwis → repo → handler → test).
9. `internal/app`: composition root (`New(cfg) (*App, error)`, `Run(ctx) error`) z graceful shutdown.
10. `cmd/api/main.go`: max ~30 linii, tylko `config.Load` → `app.New` → `app.Run`, `os.Exit(1)` przy błędzie.
11. `Makefile` z celami: `run`, `build`, `test`, `test-integration`, `lint`, `fmt`, `generate` (sqlc, mocki), `migrate-up`, `migrate-down`, `vuln`, `check` (= fmt + lint + test + vuln).
12. `.golangci.yml`: co najmniej `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused`, `revive`, `gosec`, `errorlint`, `bodyclose`, `noctx`, `contextcheck`, `gocritic`, formattery `gofumpt` + `goimports`.
13. `deploy/Dockerfile` multi-stage (`golang:<ver>` → `gcr.io/distroless/static`), `CGO_ENABLED=0`, `-trimpath -ldflags="-s -w -X main.version=..."`, uruchamianie jako non-root.
14. `deploy/docker-compose.yml`: aplikacja + Postgres do lokalnego developmentu.
15. CI (`.github/workflows/ci.yml`): `make check` + build obrazu.
16. `docs/adr/0001-architecture.md`: zapis decyzji z sekcji 2–4.
17. `README.md`: jak uruchomić lokalnie w ≤ 3 komendach.

**Kryterium ukończenia boilerplate:** `make check` przechodzi, `docker compose up` stawia działający serwis, `curl /healthz` zwraca 200, przykładowy feature ma test jednostkowy i integracyjny.

---

## 6. Prowadzenie projektu: workflow agenta

### 6.1 Przed każdą zmianą
1. Przeczytaj `AGENTS.md`, odpowiednie ADR w `docs/adr/` i istniejący kod w pakiecie, który zmieniasz. **Naśladuj istniejące konwencje** zamiast wprowadzać nowe.
2. Ustal, w której warstwie leży zmiana (domena / adapter / wiring). Jeśli zmiana wymaga złamania kierunku zależności, zatrzymaj się i zaproponuj alternatywę.

### 6.2 Dodawanie nowego feature'a (checklista)
1. Kontrakt: zaktualizuj `api/openapi.yaml`, jeśli zmienia się API.
2. Domena: encja / value object + reguły + błędy domenowe + testy jednostkowe (table-driven).
3. Use case w serwisie domenowym; porty jako interfejsy w tym samym pakiecie.
4. Migracja SQL (nowy plik, nigdy edycja już wdrożonej) + zapytania `sqlc` + `make generate`.
5. Adapter repozytorium + test integracyjny (testcontainers).
6. Handler HTTP: DTO, walidacja wejścia, mapowanie błędów, test `httptest`.
7. Wiring w `internal/app`.
8. `make check` na zielono.

### 6.3 Zasady kodu
- Funkcje krótkie, wczesne `return` zamiast zagnieżdżonych `if`.
- `ctx context.Context` jako pierwszy parametr każdej funkcji robiącej I/O.
- Każde wywołanie sieciowe ma timeout (przez `ctx` lub klienta).
- Zero zignorowanych błędów (`_ =` tylko z komentarzem, dlaczego).
- Nazwy: krótkie w małym zasięgu (`u`, `i`), opisowe w dużym; bez jąkania (`user.User` OK, `user.UserService` → `user.Service`).
- Komentarze godoc dla wszystkiego eksportowanego; komentarz wyjaśnia *dlaczego*, nie *co*.
- Generyki tylko tam, gdzie realnie usuwają duplikację (kolekcje, helpery typu `Map`/`Filter` w wąskim zakresie).

### 6.4 Testy
- Table-driven tests z `t.Run` i nazwanymi przypadkami; `t.Parallel()` gdzie bezpieczne.
- Domena: bez I/O, fake'i ręczne (struct implementujący port) zamiast ciężkich mocków, gdy to możliwe.
- Integracja: tag build `//go:build integration`, uruchamiane przez `make test-integration`.
- Zawsze `go test -race ./...` w CI.
- Bug fix zaczyna się od testu, który go reprodukuje.
- Nie gonić za % pokrycia; pokrywać reguły biznesowe i ścieżki błędów.

### 6.5 Zależności i wersje
- `go get` tylko po uzasadnieniu (sekcja 2); po zmianie `go mod tidy`.
- Regularnie: aktualizacja zależności + `govulncheck`. Aktualizacje major tylko w osobnym PR.

### 6.6 Commity i PR-y
- Małe, atomowe zmiany; jeden PR = jedna rzecz.
- Conventional Commits (`feat:`, `fix:`, `refactor:`, `test:`, `chore:`, `docs:`).
- Refaktoryzacja i zmiana zachowania nigdy w tym samym commicie.
- Opis PR: co, dlaczego, jak przetestowano, wpływ na migracje/konfigurację.

### 6.7 Observability i bezpieczeństwo
- Każdy request ma request ID w logach i nagłówku odpowiedzi; trace ID propagowany przez `ctx`.
- Logi bez danych wrażliwych (hasła, tokeny, PII). Sekrety tylko z env/secret managera, nigdy w repo.
- Walidacja całego wejścia z zewnątrz na granicy (adapter HTTP), limity rozmiaru body (`http.MaxBytesReader`).
- Zapytania SQL wyłącznie parametryzowane (sqlc to wymusza).

---

## 7. Decyzje architektoniczne (ADR)

Każda decyzja, która jest trudna do odwrócenia albo odbiega od tego dokumentu (nowa zależność, nowy wzorzec, zmiana struktury, broker, cache), dostaje plik `docs/adr/NNNN-tytul.md`:

```
# NNNN. Tytuł
Status: proposed | accepted | superseded by NNNN
Kontekst: jaki problem rozwiązujemy
Decyzja: co wybieramy
Konsekwencje: plusy, minusy, co zmienia się w kodzie
Alternatywy: co odrzuciliśmy i dlaczego
```

---

## 8. Definition of Done

Zmiana jest skończona, gdy:

- [ ] `make check` przechodzi (fmt, lint, testy z `-race`, govulncheck).
- [ ] Nowa logika ma testy; bug fix ma test regresyjny.
- [ ] Kierunek zależności zachowany (domena nie importuje infrastruktury).
- [ ] Migracje są nowymi plikami i mają `down`.
- [ ] Konfiguracja: nowe zmienne env opisane w README i mają walidację.
- [ ] OpenAPI / ADR / README zaktualizowane, jeśli dotyczy.
- [ ] Brak TODO bez numeru zadania.

Na koniec każdego zadania raportuj krótko: co zmieniłeś, jakie decyzje podjąłeś (i czy wymagają ADR), co wymaga uwagi człowieka.
