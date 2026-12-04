<div align="center">

<img src="docs/images/appicon.svg" width="88" height="88" alt="Validex">

# Validex

**API geliştirme, doğrulama, entegrasyon ve yük testi süreçleri için tek çatıda yerel mühendislik çalışma alanı.**

*HTTP İstemcisi · Mock Sunucu · JSON Lab · Backend Lab (MCP, Webhook, Güvenli AI Paketi) · Yük Testi · CLI*

<p>
  <img src="https://img.shields.io/badge/S%C3%BCr%C3%BCm-v2.0.0-2EA043?style=for-the-badge" alt="Sürüm v2.0.0">
  <img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26+">
  <img src="https://img.shields.io/badge/Wails%20v3-Sistem%20WebView-1F2937?style=for-the-badge" alt="Wails v3">
  <img src="https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-Platformlar%20Aras%C4%B1-1F6FEB?style=for-the-badge" alt="Platformlar Arası">
  <img src="https://img.shields.io/badge/TR%20%2F%20EN-%C3%87ift%20Dil-4B5563?style=for-the-badge" alt="TR / EN">
</p>

<p>
  <a href="#genel-bakış">Genel Bakış</a> &nbsp;·&nbsp;
  <a href="#çalışma-alanları">Çalışma Alanları</a> &nbsp;·&nbsp;
  <a href="#ekran-görüntüleri">Ekran Görüntüleri</a> &nbsp;·&nbsp;
  <a href="#kurulum-ve-çalıştırma">Kurulum ve Çalıştırma</a> &nbsp;·&nbsp;
  <a href="#komut-satırı-validex-cli">CLI</a> &nbsp;·&nbsp;
  <a href="#mimari-ve-geliştirici-haritası">Geliştirici Haritası</a>
</p>

<br>

<img src="docs/images/screenshots/requests.png" width="100%" alt="Validex Requests çalışma alanı">

<sub><i>Requests çalışma alanı: sözdizimi vurgulu JSON editörü, cURL aktarımı, koleksiyon yönetimi, yanıt sözleşmesi doğrulaması ve bağlantı zaman çizelgesi.</i></sub>

</div>

---

## Genel Bakış

Modern yazılım ekipleri günlük geliştirmede bir yandan REST servislerini ve OpenAPI sözleşmelerini doğrularken, diğer yandan MCP sunucularını test etmek, webhook teslimatlarını doğrulamak, hassas verileri maskeleyerek hata kaydı paylaşmak ve servislerin yük altındaki davranışını ölçmek için çok sayıda ayrı araca başvurmak zorunda kalıyor.

**Validex**, bu iş akışlarının tamamını yalnızca **Go** ile derlenen, dış bağımlılık ve bulut hesabı gerektirmeyen tek bir yerel çalışma alanında birleştirir. Masaüstü uygulaması işletim sisteminin kendi WebView motorunu kullanır; tarayıcı tabanlı taşınabilir sunucu paketi ise kurulum gerektirmeden tek yürütülebilir dosya ile çalışır. Tüm koleksiyonlar, ortam değişkenleri ve test planları kullanıcının kendi dosya sisteminde açık JSON/YAML biçiminde saklanır.

| Kriter | Geleneksel Electron Tabanlı Araçlar | **Validex Masaüstü** | **Validex Taşınabilir Sunucu** |
| --- | --- | --- | --- |
| **Dağıtım Boyutu** | 250 – 450 MB | **8,7 MB `.dmg` / 17 MB `.app` / 18 MB `.exe`** | **~5 MB `.zip` / `.tar.gz`** |
| **Çalışma Zamanı** | Gömülü Chromium ve Node.js | Sistem WebView (`WKWebView`, `WebView2`, `WebKitGTK`) | Saf Go ikilisi, varsayılan tarayıcıda anında açılır |
| **Veri ve Gizlilik** | Bulut senkronizasyonu ve hesap gereksinimi | **%100 yerel ve çevrimdışı**, sıfır telemetri | **%100 yerel**, kendi klasöründe (`ValidexData/`) saklanır |
| **Derleme Zinciri** | Node.js, npm ve yüzlerce paket | **Yalnızca Go 1.26+** (yerleşik Go `esbuild`) | **Yalnızca Go 1.26+** (`CGO_ENABLED=0` çapraz derleme) |
| **Çalışma Modeli** | Çoklu arka plan süreci | Tek süreç, açık ağ portu yok | Yerel `127.0.0.1:<boş-port>` |

---

## Çalışma Alanları

Validex, birbirini tamamlayan beş ana çalışma alanı ve aynı çekirdeği paylaşan bir komut satırı aracından (`validex-cli`) oluşur.

### 1. Requests — API İstemcisi ve Sözleşme Doğrulama
- **İstek ve Koleksiyon Yönetimi:** HTTP/HTTPS istekleri, cURL komutunu yapıştırarak anında içe aktarma, Postman Collection v2.1 ve OpenAPI 3.x içe/dışa aktarma, ortam değişkenleri ve gizli alan maskeleme.
- **Sözdizimi Vurgulu JSON Editörü:** Açık ve koyu temaya otomatik uyum sağlayan, satır numaralı, yatay kaydırmada hizasını koruyan JSON Request/Response editörü; tek tıkla biçimlendirme (`Format`) ve küçültme (`Minify`).
- **Yanıt Analizi:** OpenAPI şemasına göre otomatik yanıt sözleşmesi kontrolü, çerez/başlık inceleme ve DNS, TCP Connect, TLS, TTFB aşamalarını gösteren bağlantı zaman çizelgesi.

### 2. Mock Server — Yerel Servis Simülasyonu
- **Hızlı Rota Tanımı:** Özel HTTP metodları, durum kodları, yanıt başlıkları, gövde şablonları ve yapay gecikme süreleriyle yerel uç noktalar oluşturma.
- **OpenAPI'den Otomatik Üretim:** Mevcut bir OpenAPI dokümanını içe aktararak tüm uç noktalar için tek tıkla mock rotaları türetme.
- **Canlı Trafik Günlüğü:** Mock sunucuya ulaşan her isteği gerçek zamanlı olarak başlık ve gövde detaylarıyla izleme.

### 3. JSON Lab — Yapısal Veri ve Şema Araçları
- **Biçimlendirme ve Karşılaştırma:** Büyük JSON belgelerinde doğrulama, sıralı biçimlendirme, küçültme ve alan bazlı yapısal Diff karşılaştırması.
- **Sorgu ve Dönüşüm:** JSONPath sorguları, JSON çıktısından otomatik JSON Schema çıkarımı ve Java DTO tanımlarından örnek JSON payload üretimi.
- **Tema Paletleri:** Açık ve koyu tema destekli **Firefox**, **GitHub** ve **Dracula** sözdizimi renk paletleri (Requests çalışma alanıyla senkron).

### 4. Backend Lab — MCP, Webhook ve Güvenli Hata Analizi *(v2.0)*
Backend ekiplerinin günlük entegrasyon ve hata ayıklama ihtiyaçları için sıfırdan tasarlanan üç modül:
- **MCP Inspector:** Node.js veya npm kurmadan hem **Streamable HTTP / SSE** hem de yerel **`stdio`** Model Context Protocol sunucularına doğrudan bağlanır. `tools/list`, `resources/list` ve `prompts/list` şemalarını otomatik olarak etkileşimli formlara dönüştürür; canlı çağrı sonuçlarını ve ham JSON-RPC 2.0 trafiğini gecikme değerleriyle birlikte sunar.
- **Webhook Catcher & Replay:** Tek tıkla yerel `127.0.0.1` üzerinde webhook yakalayıcı açar. Stripe (`t=...,v1=...`), GitHub (`sha256=...`) ve genel hex/base64 imzalarını sabit zamanlı (constant-time) HMAC doğrulamasından geçirir. Yakalanan payload'ı düzenleyerek hedef yerel servise tekli (`1× Replay`) veya eşzamanlı çift teslimat (`2× Double-Delivery Idempotency`) testi gönderir.
- **Güvenli AI Hata Paketi & Auth/Crypto Lab:** Aktif istek/yanıtı veya ham log/cURL kayıtlarını tamamen yerel makinede tarayarak Bearer/JWT belirteçlerini, API anahtarlarını, çerezleri, şifreleri, e-posta ve IP bilgilerini otomatik maskeler (`[REDACTED_*]`) ve dış araçlara güvenle aktarılabilecek temiz bir Markdown hata raporu üretir. Aynı sekmede çevrimdışı **JWT çözümleme ve PEM/JWKS imza doğrulama** ile **SHA-256/512, HMAC, Base64/Base64URL, UUID v4, ULID, Epoch ve Cron** yardımcı araçları yer alır.

### 5. Performance & Load Testing — Görsel Yük Mühendisliği *(v2.0)*
Saf Go tabanlı yüksek verimli yük motorunu (`internal/perftest`) görsel bir mühendislik konsoluyla birleştirir:
- **Çok Adımlı Senaryo ve İstek Zincirleme:** Adım ekleme, sıralama ve kayıtlı koleksiyonlardan tek tıkla çok adımlı senaryo oluşturma. Her adımda `JSONPath`, `Header`, `Cookie` veya `Regex` çıkarıcılarıyla (`Extractor`) yanıt değerlerini yakalayıp sonraki adımlara `{{değişken}}` olarak aktarma ve adım bazlı doğrulama kuralları tanımlama.
- **Hazır Yük Profilleri ve Çoklu Aşamalar:** Tek tıkla uygulanabilen **Smoke**, **Steady Load**, **Stress**, **Spike**, **Constant RPS** (open-model arrival rate) ve **Breakpoint** profilleri; aşama değişikliklerini anlık gösteren **SVG yük eğrisi önizlemesi**.
- **Veri Besleyici (Data Feeder) ve SLA Kuralları:** Başlık satırlı CSV veya JSON dizisiyle her iterasyona sıralı ya da deterministik rastgele test verisi besleme; 11 farklı motor metriği için global veya adım bazlı SLA geçme/kalma kapıları; VU başına izole cookie jar, bağlantı modu (`warm/cold`), HTTP/1.1 zorlama ve sunucu korelasyon başlıkları.
- **Telemetri ve Otomatik Darboğaz Analizi:** Canlı çift SVG grafik (`P50/P95/P99` gecikme ve `RPS`/hata akışı), gecikme histogramı, HTTP durum kodu ve hata nedeni kırılımı, adım bazlı performans tablosu, faz zamanlamaları (`DNS/Connect/TLS/Write/TTFB/Download`), Apdex skoru, filtrelenebilir örnek inceleyici ve baseline karşılaştırması. Motor sonuçları otomatik analiz ederek yük üretici doygunluğu, HTTP 429/503 baskısı, TTFB darboğazı ve kuyruk gecikme sapmalarını doğrudan raporlar.
- **Raporlama ve CI/CD Aktarımı:** Hassas verileri sunucu sınırında maskelenmiş **JSON**, gömülü grafikli **HTML Yönetici Raporu**, **CSV zaman serisi**, panoya **Markdown özeti** ve doğrudan CI/CD hatlarında çalıştırılabilen **`k6` (`.js`) betiği** dışa aktarımı. İkinci sekmede tek URL için bağımsız **Cold Network Probe** aracı korunur.

### Arayüz Ergonomisi
- **Açık / Koyu** tema, **Kompakt / Rahat** yerleşim yoğunluğu ve anlık **Türkçe / English** dil desteği.
- **Duyarlı Bölünmüş Panel (Split-Pane):** Konteyner tabanlı yerleşim kuralları sayesinde pencere veya bölme çubuğu daraltıldığında araç çubukları, tablolar ve kartlar üst üste binmeden yeniden hizalanır.
- **Klavye Odaklı Kullanım:** Komut Paleti (`Cmd/Ctrl+K`), hızlı sekme ve çalışma alanı geçişleri (`Cmd/Ctrl+1–5`, `Cmd/Ctrl+B`, `L`, `W`, `/`).
- **Taşınabilir (Portable) Mod:** Çalıştırılabilir dosyanın yanında `.validex-portable` işaretçisi veya `ValidexData/` klasörü bulunduğunda tüm yapılandırma ve veriler aynı dizinde tutulur.

---

## Ekran Görüntüleri

<table>
  <tr>
    <td width="50%" align="center" valign="top">
      <b>Mock Server</b><br>
      <img src="docs/images/screenshots/mock-server.png" width="100%" alt="Validex Mock Server çalışma alanı"><br>
      <sub>Özel rotalar veya OpenAPI şemalarından yerel mock sunucu ve canlı istek günlüğü.</sub>
    </td>
    <td width="50%" align="center" valign="top">
      <b>JSON Lab</b><br>
      <img src="docs/images/screenshots/json-lab.png" width="100%" alt="Validex JSON Lab çalışma alanı"><br>
      <sub>Biçimlendirme, yapısal Diff, JSONPath sorgulama, şema çıkarımı ve tema paletleri.</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center" valign="top">
      <b>Backend Lab</b><br>
      <img src="docs/images/screenshots/diagnostics.png" width="100%" alt="Validex Backend Lab çalışma alanı"><br>
      <sub>MCP Inspector (HTTP/SSE + stdio), Webhook Catcher &amp; Replay (HMAC + 2× Idempotency) ve Güvenli AI Hata Paketi + Auth/Crypto Lab.</sub>
    </td>
    <td width="50%" align="center" valign="top">
      <b>Performance &amp; Load Testing</b><br>
      <img src="docs/images/screenshots/performance.png" width="100%" alt="Validex Performance çalışma alanı"><br>
      <sub>Çok adımlı senaryolar, hazır yük profilleri, CSV Data Feeder, canlı SVG grafikler, otomatik darboğaz tespiti ve k6 dışa aktarımı.</sub>
    </td>
  </tr>
</table>

---

## Kurulum ve Çalıştırma

**Ön Koşullar:** Yalnızca **Go 1.26+** ve **GNU Make** yeterlidir. Node.js veya npm gerektirmez.  
*(Linux masaüstü derlemesi için `pkg-config`, `libgtk-3-dev` ve `libwebkit2gtk-4.1-dev` paketleri gerekir; sunucu modunda ek sistem kütüphanesi gerekmez.)*

### Masaüstü Uygulaması
```bash
# Geliştirme modunda derle ve başlat
make dev

# Mevcut işletim sistemini algıla ve üretim paketini oluştur:
# • macOS   -> build/bin/Validex.app + build/bin/Validex-2.0.0-arm64.dmg
# • Windows -> build/bin/validex.exe
# • Linux   -> build/bin/validex
make build
```

### Taşınabilir Yerel Sunucu Paketi (~5 MB)
Çift tıklandığında `127.0.0.1` üzerinde boş bir porttan başlayıp varsayılan tarayıcıyı otomatik açan tek dosyalık sunucu paketleri:

```bash
# Çalıştırıldığı işletim sistemi ve mimari için üretir
make portable-server

# Hedef platformu açıkça belirleyerek çapraz derleme:
make portable-server OS=windows              # -> Windows x64 (.zip)
make portable-server OS=linux                # -> Linux x64 (.tar.gz)
make portable-server OS=darwin ARCH=arm64    # -> macOS Apple Silicon (.zip)
make portable-server OS=darwin ARCH=amd64    # -> macOS Intel (.zip)

# Yerel makinede arka planda doğrudan çalıştırma:
make server          # Başlatır ve erişim adresini yazdırır
make server-status   # Çalışma durumunu ve URL bilgisini gösterir
make server-stop     # Sunucuyu temiz biçimde durdurur
```

---

## Komut Satırı (`validex-cli`)

Aynı doğrulama, koleksiyon ve yük testi motorunu doğrudan terminalden veya CI/CD iş akışlarınızdan çalıştırabilirsiniz:

```bash
make build-cli

# OpenAPI şema denetimi ve koleksiyon çalıştırma
./build/bin/validex-cli lint --file openapi.sample.yaml --json
./build/bin/validex-cli run --file collection.sample.json

# Yük testi planı doğrulama ve CI için JUnit çıktısı üretme
./build/bin/validex-cli perf validate --file examples/performance-plan.sample.yaml --json
./build/bin/validex-cli perf run --file examples/performance-plan.sample.yaml --format junit > performance-junit.xml
```

---

## `make` Komut Rehberi

| Komut | İşlev |
| --- | --- |
| **`make help`** | Tüm kullanılabilir hedefleri listeler |
| **`make version`** | `internal/appidentity/VERSION` kaynağından aktif sürümü gösterir |
| **`make dev`** | Arayüzü Go `esbuild` ile derler ve uygulamayı başlatır |
| **`make build`** | İşletim sistemine uygun masaüstü üretim paketini oluşturur |
| **`make clean`** | Çalışan sunucuyu durdurur; derleme ve geçici dosyaları temizler |
| **`make server`** / **`server-status`** / **`server-stop`** | Yerel HTTP sunucusunu yönetir (`PORT=8080` verilebilir) |
| **`make portable-server`** | Mevcut veya belirtilen (`OS=`, `ARCH=`) platform için taşınabilir sunucu paketi üretir |
| **`make portable`** | Mevcut platform için masaüstü taşınabilir paketini üretir |
| **`make build-cli`** | Bağımsız `validex-cli` aracını derler |
| **`make build-windows`** | Windows için tüm çıktıları (`.exe` masaüstü/sunucu/CLI + masaüstü & sunucu portable `.zip`) tek komutla üretir (`ARCH=arm64` destekler) |
| **`make build-macos`** | macOS için tüm çıktıları (`Validex.app`, `.dmg`, masaüstü/sunucu/CLI ikilileri + masaüstü & sunucu portable `.zip`) tek komutla üretir |
| **`make build-dmg`** / **`make build-exe`** | Doğrudan macOS `.dmg` veya Windows `.exe` üretir |
| **`make test`** / **`make lint`** / **`make ci`** | Frontend derlemesi, Go birim testleri, `-race` kontrolü ve `go vet` |
| **`make test-e2e`** | Üretim arayüzü üzerinde Chrome/Chromium Godog kabul testlerini çalıştırır |

---

## Mimari ve Geliştirici Haritası

Proje, yeni katılan geliştiricilerin sorumluluk sınırlarını hızlıca kavrayabileceği katmanlı bir Go + çerçevesiz TypeScript yapısına sahiptir:

```text
validex/
├── cmd/
│   ├── validex/                 # Tek kod tabanı, iki dağıtım modu
│   │   ├── main.go              # Ortak giriş: sürüm/kimlik bayrakları ve mod yönlendirmesi
│   │   ├── desktop_wails.go     # (!serveronly) Wails v3 yerel pencere ve dosya diyalogları
│   │   ├── desktop_headless.go  # (serveronly) Saf Go taşınabilir sunucu girişi
│   │   ├── handler.go           # //go:embed arayüz sunumu ve /__validex__/invoke köprüsü
│   │   ├── server.go            # Loopback HTTP sunucu, DNS-rebinding ve CSRF koruması
│   │   ├── portable.go          # Portable dizin algılama (--portable, --data-dir)
│   │   ├── window_state.go      # Pencere boyutu ve konum kalıcılığı
│   │   └── frontend/src/        # Çerçevesiz (Vanilla) TypeScript arayüzü ve CSS
│   ├── validex-build/           # Saf Go derleme, paketleme ve sunucu yönetim aracı
│   └── validex-cli/             # Bağımsız komut satırı aracı
├── internal/
│   ├── uibuild/                 # Go esbuild frontend derleyicisi ve platform paketleyici
│   ├── canbridge/               # Arayüz ↔ Go çekirdeği köprüsü ve görev çalışma zamanı
│   ├── httpexec/                # HTTP yürütme, httptrace zamanlamaları ve güvenlik sınırları
│   ├── perftest/                # VU / arrival-rate yük testi motoru, histogram ve raporlama
│   ├── mcpclient/               # Sıfır-npm Model Context Protocol (HTTP/SSE + stdio) istemcisi
│   ├── webhookcatcher/          # Yerel Webhook yakalayıcı, HMAC doğrulama ve 1×/2× Replay
│   ├── diagnostics/             # Çevrimdışı JWT doğrulama, Crypto/HMAC ve Güvenli AI maskeleme
│   ├── mockserver/              # Dinamik yerel mock sunucu motoru
│   ├── core/ & openapilint/     # OpenAPI ayrıştırma, yanıt sözleşmesi ve lint kuralları
│   ├── runner/ & assertions/    # Koleksiyon yürütücü ve doğrulama motoru
│   └── appidentity/             # Tek kaynaklı sürüm (VERSION) ve SHA-256 kimlik paketi
├── tests/e2e/                   # Chrome/Chromium Godog (Gherkin) uçtan uca kabul testleri
└── docs/                        # Teknik mimari, performans planı ve entegrasyon rehberleri
```

### Katkı Kuralları
1. **Tek Noktadan Sürüm Yönetimi:** Sürüm yükseltmek için yalnızca [internal/appidentity/VERSION](internal/appidentity/VERSION) dosyasını güncellemek yeterlidir; `Makefile`, Go ikilileri, dağıtım paketleri ve TypeScript arayüzü sürümü bu dosyadan otomatik alır.
2. **Arayüz Geliştirme:** `cmd/validex/frontend/src/` altındaki değişiklikler `make frontend` veya `make dev` ile yerleşik Go `esbuild` üzerinden derlenip ikiliye gömülür.
3. **Köprü Kontratı:** `internal/canbridge/` tarafına eklenen her yeni metot [internal/canbridge/invoke.go](internal/canbridge/invoke.go), [internal/uibuild/build.go](internal/uibuild/build.go), [cmd/validex/frontend/src/lib/backend.ts](cmd/validex/frontend/src/lib/backend.ts) ve [tests/e2e/fixtures/native_bridge.js](tests/e2e/fixtures/native_bridge.js) dosyalarında eşlenik olarak tanımlanır ve otomatik kontrat testleriyle doğrulanır.
4. **Ortak Çalışma Zamanı:** [cmd/validex/handler.go](cmd/validex/handler.go) hem masaüstü (Wails) hem de taşınabilir sunucu modunda aynı köprüyü çalıştırır; geliştirilen her özellik iki dağıtım biçiminde eşzamanlı olarak sunulur.

---

## İlgili Dokümantasyon

- [Mimari ve Veri Akışı](architect.md)
- [Performans Testi Planları ve CLI Kullanımı](docs/performance-testing.md)
- [Protokol Adaptörü Sözleşmesi](docs/protocol-adapters.md)
- [Test Rehberi](examples/testlerin-nasil-calistigi.md)
- [Uygulama Kimliği ve Kurumsal Kayıt](docs/security-registration.md)
- [Üçüncü Taraf Lisansları](THIRD_PARTY_NOTICES.md)
