![Validex](docs/images/appicon.png)

# Validex

### **Backend geliştiricilerin günlük iş akışı — tek, hızlı, 6,5 MB'lık %100 yerel çalışma alanında.**

*API İstemcisi · İç İçe Koleksiyonlar · Ortam & Gizli Veri Yönetimi · Şeffaf JSON Kayıt · Mock Sunucu · JSON Lab · MCP & Webhook Lab · Yük Testi · Otomatik Güncelleme · CLI*

![Sürüm v3.0.6](https://img.shields.io/badge/S%C3%BCr%C3%BCm-v3.0.6-2EA043?style=for-the-badge) ![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white) ![Wails v3](https://img.shields.io/badge/Wails%20v3-Sistem%20WebView-1F2937?style=for-the-badge) ![Platformlar Arası](https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-Platformlar%20Aras%C4%B1-1F6FEB?style=for-the-badge) ![%100 Yerel](https://img.shields.io/badge/%25100%20Yerel-S%C4%B1f%C4%B1r%20Telemetri-7C3AED?style=for-the-badge) ![TR / EN](https://img.shields.io/badge/TR%20%2F%20EN-%C3%87ift%20Dil-4B5563?style=for-the-badge)

[Neden Validex?](#neden-validex) · [Öne Çıkan Yenilikler](#v306-öne-çıkan-özellikler) · [Ekran Turu](#ekran-ekran-validex-turu) · [Veri Klasörü ve JSON Yapısı](#veri-klasörü-ve-şeffaf-json-yapısı) · [Kurulum](#kurulum-ve-çalıştırma) · [Kısayollar](#klavye-kısayolları) · [CLI](#komut-satırı-validex-cli) · [Mimari](#mimari-ve-geliştirici-haritası)

---

![Validex Requests çalışma alanı](docs/images/screenshots/requests.png)

*Gömülü Chromium taşımadan saniyesinde açılan, bulut hesabı istemeyen, verilerini kendi seçtiğin klasörde okunabilir JSON olarak tutan API ve backend mühendislik aracı.*

---

## Neden Validex?

Bir endpoint'i denemek için 400 MB'lık bulut hesaplı istemciler, yük testi için ayrı terminal araçları, webhook yakalamak için dış tüneller, MCP sunucusu için `npx` kurulumları ve JSON karşılaştırmak için tarayıcı siteleri arasında gidip gelmeye gerek yok.

**Validex**, backend mühendisliğinin en sık kullanılan **7 çalışma alanını** yalnızca **Go 1.26+** ile derlenen tek bir masaüstü uygulamasında (ve ~4,5 MB'lık taşınabilir sunucu paketinde) birleştirir.

| Özellik | Geleneksel Electron Araçları | **Validex Masaüstü (`v3.0.6`)** | **Validex Taşınabilir Sunucu** |
| --- | --- | --- | --- |
| **Paket Boyutu** | 250 – 450 MB | **6,5 MB `.dmg` · 16 MB `.exe`** | **~4,4 MB `.zip` / `.tar.gz`** |
| **Motor & Bellek** | Gömülü Chromium + Node.js | Yerel WebView (`WKWebView`, `WebView2`, `WebKitGTK`) | Saf Go ikilisi, tarayıcıda anında açılır |
| **Veri & Gizlilik** | Hesap zorunlu, bulut senkronizasyonu | **%100 yerel**, seçtiğin klasörde açık JSON dosyaları | **%100 yerel**, taşınabilir tek klasör (`ValidexData/`) |
| **Kapsam** | Yalnızca HTTP İstemcisi | **HTTP + Env Pro + History + Mock + JSON Lab + MCP + Webhook + Load Test + Auto-Update** | Tüm modüller tek ikilide |
| **Göz Konforu & Tema** | Parlak beyaz / koyu | **Yumuşak Mat Light (Soft Slate)** & **Dark Tema** + 3 kod paleti | Aynı arayüz, sıfır bağımlılık |
| **Derleme** | Node.js, npm, yüzlerce paket | **Yalnızca Go 1.26+** (`make release` ile tüm OS'ler) | `CGO_ENABLED=0` tek komut çapraz derleme |

---

## v3.0.6 Öne Çıkan Özellikler

- **Seçilebilir Veri Klasörü & Canlı JSON Senkronizasyonu:** İlk açılışta kayıt klasörünü seç; koleksiyonlar, ortamlar, API'ler ve ayarlar okunabilir JSON dosyaları olarak canlı kaydedilsin. Alt çubuktaki klasör rozetinden her an aç veya değiştir.
- **İç İçe Klasörler (Klasör Altına Klasör):** Koleksiyon içinde sınırsız derinlikte elle klasör ve alt klasör aç (`Auth / OAuth / v2`), yeniden adlandır, taşı veya istek kaydederken doğrudan yeni alt klasör oluştur.
- **Sürtünmesiz URL & Header Akışı:**
  - Yapıştırılan URL'lerdeki boşluk, satır sonu, tırnak, `#fragment` ve eksik `http://`/`https://` otomatik düzeltilir; cURL yapıştırıldığında tek hamlede ayrışır.
  - Query param değerleri düzenlenirken URL kutusu canlı senkronize olur; `Key` ↔ `Value` geçişlerinde odak/veri kaybı yaşanmaz.
  - **Otomatik Header Tekilleştirme:** cURL içe aktarımında, istek gönderiminde ve HTTP motorunda çift `Content-Type`, `Authorization`, `User-Agent`, `Referer`, `Origin` ve birebir aynı header tekrarları otomatik temizlenir (JAX-RS/Jersey/Spring `404`/`415` hatalarını önler).
- **Ayarlanabilir İstek Timeout'u:** Varsayılan **10 dk** (debug breakpoint'ler ve uzun servisler için **1 sn – 24 sa** `sn/dk/sa` seçimi + kopmayan keepalive).
- **Yumuşak Mat Light (Soft Slate) & Dark Tema:** Göz yormayan katmanlı açık tema, sadeleştirilmiş karşılama ekranı ve **Firefox / GitHub / Dracula** JSON sözdizimi paletleri.
- **Yönetici Şifresiz Otomatik Güncelleme:** SHA-256 doğrulamalı uygulama içi güncelleme; kurumsal macOS'ta `/Applications` salt okunur olsa bile `Validex.app/Contents` paket içi atomik + rollback korumalı olarak güncellenir.

---

## Ekran Ekran Validex Turu

### 1. Requests — Akıllı, Hızlı ve Sözleşme Kontrollü API İstemcisi

> *URL veya cURL yapıştır, iç içe klasörlerde düzenle, tek tıkla gönder ve yanıtını sözleşmeye göre doğrula.*

![Validex Requests çalışma alanı](docs/images/screenshots/requests.png)

- **Akıllı İçe Aktarma & Yapıştırma:** Adres çubuğuna **cURL** yapıştırdığında metod, başlıklar, çerezler ve gövde otomatik ayrışır. **Postman Collection v2.1** (iç içe klasörler dahil) ve **OpenAPI 3.x** şemaları eksiksiz içe aktarılır.
- **İç İçe Koleksiyon Klasörleri:** Sol panelden veya **Save Request** penceresinden herhangi bir koleksiyonun ve klasörün altına yeni alt klasör aç (`Auth / OAuth / v2`), istekleri klasörler arasında taşı.
- **Canlı Query Params & Otomatik Header Temizliği:** Params tablosundaki değişiklikler URL'ye anlık yansır; tekrarlanan tekil header'lar (`Content-Type`, `Authorization` vb.) otomatik tekilleştirilir.
- **Detaylı Yanıt & Timeout Kontrolü:** Yan Yana ve Alt Alta modlarda kırpılmadan görünen yanıt sekmeleri (`Body | Headers | Cookies | Timeline | Raw`), OpenAPI sözleşme kontrolü, **DNS → TCP → TLS → TTFB → Download** zaman çizelgesi ve **1 sn – 24 sa** ayarlanabilir timeout (varsayılan **10 dk**).

---

### 2. Environments Pro & Global Değişkenler

> *Canlı ortamda kırmızı güvenlik kalkanı, `.env` yapıştır-uygula ve dinamik değişkenler.*

![Validex Environments Pro editörü](docs/images/screenshots/environments.png)

- **Production Güvenlik Kalkanı & Renk Etiketleri:** `Local`, `Staging`, `Production` ortamlarına renk ata. Adında `prod` geçen ortamlara otomatik kırmızı uyarı çerçevesi gelir — yanlış ortama istek atmayı engeller.
- **Ferah Kenar Çubuğu + `(i)` Rehber:** Sabit açıklama kutuları yerine isteğe bağlı açılan `(i)` Ortam & Değişken Rehberi; uzun URL'lerin kesilmediği 2 satırlı tam genişlikte değişken satırları.
- **3 Sekmeli Geniş Editör:**
  - **Variables Table:** Gizli anahtarlar (`TOKEN`, `SECRET`, `KEY`, `PASSWORD`) otomatik maskelenir ve diske yazılmaz.
  - **Bulk `.env`:** `.env` içeriğini (`export KEY="val"` ve `# yorum` destekli) yapıştırıp tek tıkla uygula.
  - **Effective Preview:** Aktif ortam + Global değişkenlerin birleşimini ve gölgeleme (shadowing) durumunu canlı gör.
- **Hazır Dinamik Değişkenler:** `{{$uuid}}`, `{{$guid}}`, `{{$timestamp}}`, `{{$timestampMs}}`, `{{$isoTimestamp}}`, `{{$randomInt}}`, `{{$randomEmail}}`, `{{$randomString}}`.
- **Güvenli Ekip Paylaşımı:** `Export Safe Template` ile gizli değerleri temizlenmiş şablon JSON dışa aktar.

---

### 3. Request History & Esnek Yerleşim

> *Önceki isteklerine saniyede dön; ekran düzenini tek tıkla Yan Yana veya Alt Alta değiştir.*

![Validex Request History ve Alt Alta düzen](docs/images/screenshots/history.png)

- **Otomatik İstek Geçmişi:** Gönderilen her istek tarih grubu, metod, durum kodu (`200`, `4xx`, `5xx`) ve yanıt süresiyle kaydedilir; arama filtresiyle bulunup tek tıkla yeni sekmede açılır.
- **Yan Yana (`Side by side`) ↔ Alt Alta (`Stacked`):** Geniş monitörde yan yana, dar ekranda veya uzun JSON yanıtlarında alt alta çalış; tercihin yerel olarak saklanır.

---

### 4. Mock Server — OpenAPI'den 2 Saniyede Yerel Mock

> *Backend hazır olmasa bile geliştirme durmasın; gelen trafiği canlı izle.*

![Validex Mock Server çalışma alanı](docs/images/screenshots/mock-server.png)

- **OpenAPI → Mock:** OpenAPI 3.x dosyasındaki tüm endpoint'leri otomatik rotalara ve örnek JSON yanıtlarına dönüştür.
- **Esnek Rota Editörü:** `Method · Path · Status · Delay (ms) · Enabled`, ayrı `Headers` ve `Response body` editörleri ile gecikme ve hata senaryolarını anında simüle et.
- **Canlı Trafik Günlüğü:** Mobil, web veya başka bir mikroservisten gelen istekleri başlık ve gövde detaylarıyla gerçek zamanlı incele.

---

### 5. JSON Lab — Çevrimdışı Büyük JSON Atölyesi

> *Hassas verilerini internetteki araçlara yapıştırma — biçimlendir, karşılaştır, sorgula, DTO üret.*

![Validex JSON Lab çalışma alanı](docs/images/screenshots/json-lab.png)

- **Biçimlendirme & Yapısal Diff:** Tek satırlık dev JSON'ları kırmadan sarmalayan sözdizimi vurgulu editör, anahtar sıralama, küçültme ve renkli yapısal fark karşılaştırması.
- **JSONPath, JSON Schema & Java DTO:** JSONPath sorguları çalıştır, örnek veriden **JSON Schema** çıkar veya **Java DTO** sınıfından tek tıkla örnek JSON payload üret.
- **Senkron Renk Paletleri:** **Firefox**, **GitHub** ve **Dracula** temaları (Soft Slate Light & Dark tema uyumlu).

---

### 6. Backend Lab — MCP Inspector, Webhook Catcher & Güvenli AI Paketi

> *Modern backend ve AI entegrasyon ekipleri için üç uzman araç tek ekranda.*

![Validex Backend Lab çalışma alanı](docs/images/screenshots/diagnostics.png)

- **MCP Inspector (Sıfır Node.js / npm):** **Streamable HTTP / SSE** ve yerel **`stdio`** Model Context Protocol sunucularına bağlan; `tools/list`, `resources/list` ve `prompts/list` şemalarından otomatik form üretip canlı JSON-RPC 2.0 trafiğini incele.
- **Webhook Catcher & Replay:** `127.0.0.1` üzerinde tek tıkla yerel webhook yakalayıcı başlat; **Stripe**, **GitHub** ve genel HMAC imzalarını sabit zamanlı doğrula; yakalanan olayı `1× Replay` veya **`2× Double-Delivery Idempotency`** testiyle hedef servisine yeniden gönder.
- **Güvenli AI Hata Paketi & Auth/Crypto Lab:** İstek/yanıt ve log'lardaki Bearer/JWT token'larını, API anahtarlarını, çerezleri, şifreleri, e-posta ve IP adreslerini yerelde maskeleyip (`[REDACTED_*]`) paylaşılabilir Markdown raporu oluştur. Aynı ekranda çevrimdışı **JWT PEM/JWKS doğrulama**, **SHA-256/512, HMAC, Base64/Base64URL, UUID v4, ULID, Epoch ve Cron** araçları bulunur.

---

### 7. Performance & Load Testing — Görsel Yük Mühendisliği

> *Ayrı araç kurmadan servisinin gerçek sınırlarını ölç, darboğazı gör ve tek tıkla `k6` betiği çıkar.*

![Validex Performance ve Yük Testi çalışma alanı](docs/images/screenshots/performance.png)

- **Çok Adımlı Zincirleme Senaryolar:** Kayıtlı koleksiyonlardan çok adımlı yük testi kur; `JSONPath`, `Header`, `Cookie` veya `Regex` çıkarıcılarıyla token/ID yakalayıp sonraki adıma aktar.
- **Hazır Yük Profilleri & Canlı SVG Eğrisi:** **Smoke**, **Steady Load**, **Stress**, **Spike**, **Constant RPS** ve **Breakpoint** profilleri + **CSV/JSON Data Feeder** + **11 metrikte SLA kapıları**.
- **Canlı Telemetri & Darboğaz Teşhisi:** Çift canlı SVG grafik (`P50/P95/P99` gecikme ve `RPS`/hata), histogram, faz zamanlamaları, Apdex skoru ve otomatik `429/503`/TTFB darboğaz raporu.
- **Rapor & CI/CD Dışa Aktarım:** Maskelenmiş **JSON**, gömülü grafikli **HTML Yönetici Raporu**, **CSV**, **Markdown özeti** ve çalışmaya hazır **`k6` (`.js`)** betiği.

---

### 8. Uygulama İçi Otomatik Güncelleme

> *Yeni sürümü tek tıkla doğrula, indir, güncelle — kurumsal Mac'te yönetici şifresi istemeden.*

![Validex uygulama içi otomatik güncelleme penceresi](docs/images/screenshots/updates.png)

- **Manifest & SHA-256 Doğrulaması:** Açılışta veya alt durum çubuğundaki sürüm butonundan [release.json](build/bin/release.json) denetlenir; paket uygulanmadan önce SHA-256 özeti doğrulanır.
- **Kurumsal macOS & Windows Uyumlu Atomik Değişim:** macOS'ta `/Applications` üst klasörü salt okunur olsa dahi kullanıcıya ait `Validex.app/Contents` paket içi atomik + rollback korumalı olarak güncellenip yeniden açılır; Windows'ta `validex.exe` atomik yenilenir.
- **Sağlam Pencere Yaşam Döngüsü:** macOS'ta kırmızı kapatma tuşu uygulamayı Dock'ta sekmelerinle canlı tutar, harici monitör söküldüğünde pencere ekran dışında kaybolmaz.

---

## Veri Klasörü ve Şeffaf JSON Yapısı

Validex verilerini gizli bir veritabanına gömmez; **senin seçtiğin klasörde** doğrudan açıp okuyabileceğin, yedekleyebileceğin veya ekiple paylaşabileceğin JSON dosyaları halinde canlı tutar:

- **İlk Açılış:** Daha önce klasör seçilmediyse **JSON Kayıt Klasörünü Seçin** penceresi açılır; kendi klasörünü seçebilir veya varsayılan klasörü onaylayabilirsin.
- **İstediğin Zaman Değiştir / Aç:** Alt durum çubuğundaki **`📁 <klasör>`** rozetine tıkla veya üst menüden **`File > Change Data Folder...`** / **`File > Open Data Folder`** seç.
- **Akıllı Geçiş:** Boş klasör seçersen mevcut verilerin yeni klasöre taşınır; içinde Validex JSON'ları bulunan bir klasör seçersen o klasördeki koleksiyon, ortam ve ayarlar anında yüklenir.

| Dosya | İçerik | Güvenlik Notu |
| --- | --- | --- |
| **`collection-library.json`** | Koleksiyonlar, iç içe klasörler ve kayıtlı istekler | Gizli başlık değerleri otomatik temizlenir |
| **`environments.json`** | Ortamlar (Environments) ve global değişkenler | `TOKEN`, `SECRET`, `KEY`, `PASSWORD` değerleri diske yazılmaz |
| **`workspace-settings.json`** | İçe aktarılan OpenAPI/API'ler, istek geçmişi, açık sekmeler, tema, yerleşim ve timeout | Oturum ve tercihler otomatik senkronize edilir |
| **`window-state.json`** | Pencere boyutu ve son konum bilgisi | Çoklu monitör güvenlik kontrolüyle geri yüklenir |

*Seçilen klasör yolu `<UserConfigDir>/Validex/storage-config.json` dosyasında hatırlanır. Taşınabilir (Portable) modda tüm dosyalar doğrudan uygulama yanındaki `ValidexData/` klasöründe tutulur.*

---

## Klavye Kısayolları

| Kısayol | İşlev |
| --- | --- |
| **`Cmd/Ctrl + K`** | Komut Paletini aç (istek, ortam, tema, dil ve tüm eylemler) |
| **`Cmd/Ctrl + W`** | Aktif istek sekmesini kapat (kaydedilmemiş değişiklik varsa onay sorar) |
| **`Cmd/Ctrl + 1` – `5`** | Çalışma alanları arasında anlık geçiş (`Requests`, `Mock`, `JSON`, `Backend Lab`, `Performance`) |
| **`Cmd/Ctrl + B`** | Sol kenar çubuğunu aç / kapat |
| **`Cmd/Ctrl + Shift + R`** | Çalışma alanını yenile |
| **`Cmd/Ctrl + =` / `-` / `0`** | Yakınlaştır / Uzaklaştır / Varsayılan yakınlaştırma |
| **`Cmd/Ctrl + Q`** | Uygulamadan temiz çıkış |

---

## Kurulum ve Çalıştırma

### Hazır Derleme Çıktıları (`build/bin/`)
Derlenmiş `v3.0.6` paketleri işletim sistemine göre ayrılmış klasörlerde hazırdır:

- **macOS (Apple Silicon):** `build/bin/macos/Validex-3.0.6-arm64.dmg` veya `build/bin/macos/Validex.app`
- **Windows (x64):** `build/bin/windows/validex.exe` veya `build/bin/windows/Validex-portable-3.0.6-windows-amd64.zip`
- **Linux (x64):** `build/bin/linux/Validex-server-portable-3.0.6-linux-amd64.tar.gz`

### Kaynaktan Derleme
**Ön Koşullar:** Yalnızca **Go 1.26+** ve **GNU Make** yeterlidir — Node.js veya npm gerekmez.  
*(Linux masaüstü derlemesi için `pkg-config`, `libgtk-3-dev` ve `libwebkit2gtk-4.1-dev` gerekir; sunucu modunda ek sistem kütüphanesi gerekmez.)*

```bash
# Geliştirme modunda derle ve başlat
make dev

# Mevcut işletim sistemini algıla ve üretim paketini oluştur
make build

# İşletim sistemine özel tam paketleme (release.json otomatik güncellenir)
make build-macos      # -> build/bin/macos/ (Validex.app, .dmg, portable .zip, CLI)
make build-windows    # -> build/bin/windows/ (validex.exe, portable .zip, CLI)
make build-linux      # -> build/bin/linux/ (validex-server, CLI, portable .tar.gz)

# Yeni sürüm için tüm OS paketleri + release.json tek komutta:
make release VERSION=3.0.7 NOTES="Sürüm notları"
```

### Taşınabilir Yerel Sunucu Paketi (~4,4 MB)
Çift tıklandığında `127.0.0.1` üzerinde boş porttan başlayıp varsayılan tarayıcıyı açan tek dosyalık sunucu paketleri:

```bash
make portable-server                           # Mevcut OS/mimari için
make portable-server OS=windows                # -> Windows x64 (.zip)
make portable-server OS=linux                  # -> Linux x64 (.tar.gz)
make portable-server OS=darwin ARCH=arm64      # -> macOS Apple Silicon (.zip)

# Yerel arka plan sunucusu yönetimi:
make server          # Başlatır ve URL'yi yazdırır
make server-status   # Çalışma durumunu gösterir
make server-stop     # Temiz biçimde durdurur
```

---

## Komut Satırı (`validex-cli`)

Aynı doğrulama, koleksiyon ve yük testi motorunu doğrudan terminalden veya CI/CD hatlarından çalıştırabilirsin:

```bash
make build-cli

# OpenAPI şema denetimi ve koleksiyon çalıştırma
./build/bin/macos/validex-cli lint --file openapi.sample.yaml --json
./build/bin/macos/validex-cli run --file collection.sample.json

# Yük testi planı doğrulama ve CI için JUnit çıktısı
./build/bin/macos/validex-cli perf validate --file examples/performance-plan.sample.yaml --json
./build/bin/macos/validex-cli perf run --file examples/performance-plan.sample.yaml --format junit > performance-junit.xml
```

---

## `make` Komut Rehberi

| Komut | İşlev |
| --- | --- |
| **`make help`** | Tüm hedefleri listeler |
| **`make version`** | `internal/appidentity/VERSION` kaynağından aktif sürümü gösterir |
| **`make dev`** | Arayüzü Go `esbuild` ile derler ve uygulamayı başlatır |
| **`make build`** | İşletim sistemine uygun masaüstü üretim paketini oluşturur |
| **`make build-macos`** / **`build-windows`** / **`build-linux`** | İlgili OS çıktılarının tamamını üretir ve `build/bin/release.json` dosyasını günceller |
| **`make release`** | `VERSION=3.x.y` ile sürümü basar, tüm OS çıktılarını derler ve SHA-256 doğrulamalı `release.json` üretir |
| **`make release-manifest`** | `build/bin/` altındaki mevcut derlemeler için `release.json` manifestini yeniler |
| **`make server`** / **`server-status`** / **`server-stop`** | Yerel HTTP sunucusunu yönetir (`PORT=8080` verilebilir) |
| **`make portable-server`** | Mevcut veya belirtilen (`OS=`, `ARCH=`) platform için taşınabilir sunucu paketi üretir |
| **`make build-cli`** | Bağımsız `validex-cli` aracını derler |
| **`make clean`** | Çalışan sunucuyu durdurur; derleme ve geçici dosyaları temizler |
| **`make test`** / **`make lint`** / **`make ci`** | Frontend derlemesi, Go birim testleri, `-race` kontrolü ve `go vet` |
| **`make test-e2e`** | Üretim arayüzü üzerinde headless Chrome E2E kabul testlerini çalıştırır |

---

## Mimari ve Geliştirici Haritası

Proje, katmanlı bir Go çekirdeği + çerçevesiz (Vanilla) TypeScript arayüzünden oluşur:

```text
validex/
├── build/bin/                   # OS bazlı derleme çıktıları ve otomatik güncelleme manifesti
│   ├── release.json             # SHA-256 doğrulamalı sürüm manifesti
│   ├── macos/                   # Validex.app, .dmg, portable .zip, ikililer
│   ├── windows/                 # validex.exe, portable .zip, ikililer
│   └── linux/                   # validex-server, CLI, portable .tar.gz
├── cmd/
│   ├── validex/                 # Tek kod tabanı, iki dağıtım modu
│   │   ├── main.go              # Ortak giriş: sürüm/kimlik bayrakları ve kayıt klasörü çözümü
│   │   ├── desktop_wails.go     # (!serveronly) Wails v3 pencere yaşam döngüsü, menüler, klasör seçici
│   │   ├── desktop_headless.go  # (serveronly) Saf Go taşınabilir sunucu girişi
│   │   ├── handler.go           # //go:embed arayüz sunumu, keepalive ve /__validex__/invoke köprüsü
│   │   ├── server.go            # Loopback HTTP sunucu, DNS-rebinding ve CSRF koruması
│   │   ├── portable.go          # Portable dizin algılama (--portable, --data-dir)
│   │   ├── window_state.go      # Pencere boyutu, konum kalıcılığı ve çoklu monitör koruması
│   │   └── frontend/src/        # Çerçevesiz TypeScript arayüzü ve modüler Soft Slate / Dark CSS
│   ├── validex-build/           # Saf Go derleme, paketleme, manifest ve sunucu yönetim aracı
│   └── validex-cli/             # Bağımsız komut satırı aracı
├── internal/
│   ├── uibuild/                 # Go esbuild frontend derleyicisi ve platform paketleyici
│   ├── canbridge/               # Arayüz ↔ Go köprüsü, çalışma alanı JSON depolama ve görev yönetimi
│   ├── updater/                 # SHA-256 doğrulamalı manifest ve macOS/Windows otomatik güncelleme
│   ├── requesttemplate/         # Ortam, Global ve dinamik ($uuid, $timestamp vb.) değişken çözümleyici
│   ├── httpexec/                # HTTP yürütme, tekil header tekilleştirme, httptrace ve sınırlar
│   ├── perftest/                # VU / arrival-rate yük testi motoru, histogram ve raporlama
│   ├── mcpclient/               # Sıfır-npm Model Context Protocol (HTTP/SSE + stdio) istemcisi
│   ├── webhookcatcher/          # Yerel Webhook yakalayıcı, HMAC doğrulama ve 1×/2× Replay
│   ├── diagnostics/             # Çevrimdışı JWT doğrulama, Crypto/HMAC ve Güvenli AI maskeleme
│   ├── mockserver/              # Dinamik yerel mock sunucu motoru
│   ├── core/ & openapilint/     # OpenAPI ayrıştırma, yanıt sözleşmesi ve lint kuralları
│   ├── runner/ & assertions/    # Koleksiyon yürütücü ve doğrulama motoru
│   └── appidentity/             # Tek kaynaklı sürüm (VERSION) ve SHA-256 kimlik paketi
├── tests/e2e/                   # Headless Chrome uçtan uca kabul ve kontrat testleri
└── docs/                        # Teknik mimari, ekran görüntüleri, performans ve entegrasyon rehberleri
```

### Katkı Kuralları
1. **Tek Noktadan Sürüm Yönetimi:** Sürüm yükseltmek için `make release VERSION=3.x.y` çalıştırmak yeterlidir; [internal/appidentity/VERSION](internal/appidentity/VERSION), Go ikilileri, dağıtım paketleri, arayüz ve `build/bin/release.json` otomatik güncellenir.
2. **Arayüz Geliştirme:** `cmd/validex/frontend/src/` altındaki değişiklikler `make frontend` veya `make dev` ile gömülü Go `esbuild` üzerinden derlenir.
3. **Köprü Kontratı:** `internal/canbridge/` tarafına eklenen her yeni metot [internal/canbridge/invoke.go](internal/canbridge/invoke.go), [internal/uibuild/build.go](internal/uibuild/build.go), [cmd/validex/frontend/src/lib/backend.ts](cmd/validex/frontend/src/lib/backend.ts) ve [tests/e2e/fixtures/native_bridge.js](tests/e2e/fixtures/native_bridge.js) dosyalarında eşlenik olarak tanımlanır ve otomatik kontrat testleriyle doğrulanır.
4. **Ortak Çalışma Zamanı:** [cmd/validex/handler.go](cmd/validex/handler.go) hem masaüstü (Wails) hem de taşınabilir sunucu modunda aynı köprüyü çalıştırır.

---

## İlgili Dokümantasyon

- [Mimari ve Veri Akışı](architect.md)
- [Performans Testi Planları ve CLI Kullanımı](docs/performance-testing.md)
- [Protokol Adaptörü Sözleşmesi](docs/protocol-adapters.md)
- [Test Rehberi](examples/testlerin-nasil-calistigi.md)
- [Uygulama Kimliği ve Kurumsal Kayıt](docs/security-registration.md)
- [Üçüncü Taraf Lisansları](THIRD_PARTY_NOTICES.md)
