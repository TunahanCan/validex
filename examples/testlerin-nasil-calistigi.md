# Validex Test Rehberi

Validex %100 saf Go araç zinciriyle derlenir ve test edilir (Node.js veya npm
gerekmez). Tüm komutlar depo kökünden çalıştırılır.

## Hızlı Komut Özeti

| Komut | Ne Doğrular? |
| --- | --- |
| `make test` | Go `esbuild` frontend derlemesi + tüm Go birim testleri |
| `make test-report` | JUnit XML, JSON olay kaydı ve HTML coverage (`build/test-artifacts/go/`) |
| `make test-e2e` | Gömülü üretim frontend çıktısı üzerinde Chrome/Chromium Godog kabul senaryoları |
| `make test-e2e-report` | E2E tarayıcı testleri + JUnit ve Go coverage raporları |
| `make test-race` | `go test -race ./...` yarış koşulu denetimi |
| `make lint` | `go vet ./...` statik denetimi |
| `make test-production` | `test` + `test-e2e` + `test-race` + `lint` tam kalite kapısı |
| `make ci` | CI kalite işindeki raporlu test, yarış denetimi ve `go vet` adımları |

## Paket Bazlı Go Testleri

```bash
# Masaüstü kabuğu, portable mod, güvenlik middleware ve sunucu testleri
go test -v ./cmd/validex/...

# Sıfır-CGo kurumsal sunucu (serveronly) testleri
CGO_ENABLED=0 go test -v -tags serveronly ./cmd/validex/...

# Go esbuild frontend derleyici & portable paketleyici testleri
go test -v ./internal/uibuild/...

# HTTP yürütme, OpenAPI, performans ve koleksiyon çekirdek testleri
go test ./...
```

## Tarayıcı Kabul Senaryoları (E2E)

[tests/e2e/suite_test.go](../tests/e2e/suite_test.go), [tests/e2e/features/](../tests/e2e/features/)
altındaki Gherkin senaryolarını Chrome/Chromium üzerinde çalıştırır.
`assets/bridge.js`, E2E düzeneğinin önceden enjekte ettiği `window.canbridge`
nesnesini koruduğu için üretim arayüzü deterministik fixture'larla doğrudan test edilir.

```bash
make test-e2e
# Belirli etiketlerle daraltma:
VALIDEX_E2E_TAGS='@smoke' make test-e2e
VALIDEX_E2E_CHROME=/usr/bin/chromium make test-e2e
```

Başarısız senaryoların ekran görüntüsü, HTML ve konsol kanıtları
`tests/e2e/artifacts/` dizinine yazılır.
