# Validex mimarisi

Validex, API isteklerini çalıştırmak ve sonuçlarını incelemek için geliştirilen
bir masaüstü uygulaması ve aynı Go paketlerini kullanan bir komut satırı aracıdır.
Masaüstü çalışma zamanı **Wails v3** (sistem WebView), gömülü **TypeScript**
arayüzü ve aynı süreç içindeki Go `canbridge` motorundan oluşur. Ayrı bir
sidecar süreci veya Node.js/Electron çalışma zamanı yoktur.

Kurulum ve kullanım için [README](README.md) okunabilir.
Bu belge, bileşenlerin birbirine nasıl bağlandığını ve çalışma sınırlarını açıklar.

## Süreçler ve veri akışı

```mermaid
flowchart TD
    UI[TypeScript arayüzü ve store'lar]
    BRIDGE[assets/bridge.js -> window.canbridge.Bridge]
    WAILS[Wails v3 AssetHandler & bellek içi HTTP]
    RT[canbridge.InvocationRuntime]
    APP[canbridge uygulama sınırı]
    SERVICES[Go HTTP, Runner, OpenAPI ve tanılama paketleri]
    CLI[validex-cli]
    FILES[Koleksiyon JSON dosyası]
    NET[Hedef API ve yerel mock sunucu]
    UI -->|window.canbridge.Bridge| BRIDGE
    BRIDGE -->|POST /__validex__/invoke| WAILS
    WAILS --> RT
    RT --> APP
    APP --> SERVICES
    APP --> FILES
    CLI --> SERVICES
    SERVICES --> NET
```

Wails v3 ana süreci pencereyi, sistem menüsünü, gömülü statik dosyaların
sunulmasını (`//go:embed`), doğal dosya diyaloglarını, panoyu ve `canbridge`
yaşam döngüsünü tek süreçte yönetir. WebView kullanıcı etkileşimini ve ekran
durumunu taşır; doğrulanmış çağrılar bellek içi `AssetOptions.Handler` üzerinden
`InvocationRuntime` kuyruklarına ve Go paketlerine aktarılır.

Üretimde arayüz Wails özel protokolü üzerinden bellekteki gömülü statik
dosyalarla açılır. Uygulamanın açılışı sırasında hiçbir TCP/HTTP dinleme portu
açılmaz. Mock sunucu yalnız kullanıcı tarafından başlatıldığında dinler.

## Masaüstü kabuğu ve çağrı sözleşmesi

[Masaüstü giriş noktası](cmd/validex/main.go), uygulama kimliğini (`--identity`,
`--version`) ve taşınabilir mod ayarlarını ([portable.go](cmd/validex/portable.go))
çözer; `canbridge.NewBridge()` örneğini Wails doğal dosya diyaloglarına bağlar,
pencere geometrisini ([window_state.go](cmd/validex/window_state.go)) yükler ve
tekil örnek (single-instance) korumasıyla ana pencereyi açar.

[Bellek içi istek işleyici](cmd/validex/handler.go):
- `GET/HEAD /*` isteklerini `//go:embed` ile ikiliye gömülmüş `frontend/dist`
  çıktısından sıkı CSP (`connect-src 'self'`, `object-src 'none'`,
  `frame-ancestors 'none'`) başlıklarıyla sunar.
- `POST /__validex__/invoke` çağrılarını `canbridge.InvocationRuntime.Dispatch`
  üzerinden çalıştırır (seri koleksiyon kuyruğu, iptal şeridi ve bayt sınırları
  korunur).
- `POST /__validex__/clipboard` çağrılarını doğrudan Wails doğal panosuna
  (`app.Clipboard.SetText`) yönlendirir.

`assets/bridge.js`, `window.canbridge.Bridge` sözleşmesini bu bellek içi
uç noktalara bağlar (E2E testlerinde önceden enjekte edilmiş bir köprü varsa
dokunmaz). Go tarafı tüm JSON alanlarını ve sözleşmeyi yeniden doğrular;
frontend yanıt adaptörleri gerekli dizi ve nesneleri normalleştirir.

## Arayüzün çalışma modeli

Bu bölümdeki kaynak yolları `cmd/validex/frontend/src/` dizinine göredir.
Arayüz `main.ts` üzerinden `native/app.ts` içindeki `mountApp` işleviyle açılır.
İlk aşamada dil, tema ve workspace abonelikleri kurulur; `Bootstrap` sonucundan
sonra uygulama kabuğu yerleştirilir. Başlangıç hatası kullanıcıya yeniden deneme
ve teknik ayrıntıları açma olanağı sunar.

`native/` ekranları ve DOM olaylarını, `features/` işlevlere ait modelleri ve
çalıştırma mantığını, `stores/` paylaşılan durumu barındırır. `core/dom.ts`
HTML üretimi ve bileşen yaşam döngüsü yardımcılarını sağlar. Bir görünüm
kapatıldığında abonelik ve olay temizliği kendi yaşam döngüsünde yapılır.

[Store altyapısı](cmd/validex/frontend/src/core/store.ts) durum okuma, güncelleme
ve abonelik sunar. Kalıcı store'lar yalnız seçilen alanları serileştirir;
başlangıçta veri yükleme tamamlanana kadar yazmayı bekletir. Workspace ve
koleksiyon kütüphanesi farklı depolama davranışlarına sahiptir.

`lib/backend.ts`, ekranların backend erişim noktasıdır. İşlev modelleri IPC
kanalı veya süreç yolu bilmez. Kullanıcıya gösterilen hatalar ve sabit metinler
Türkçe/İngilizce mesaj anahtarlarından üretilir.

Tarayıcıda frontend geliştirmesi yapılabilir; native bridge bulunmadığında
geliştirme başlangıç verisi kullanılır. Ağ işlemlerinin masaüstündeki gerçek
backend davranışı ayrı bir çalışma sınırıdır.

## İstek, koleksiyon ve Performance akışları

Bu dört akışın girişleri ve raporları ayrıdır:

| Akış | Çalıştıran bileşen | Sonuç |
| --- | --- | --- |
| Requests | `canbridge.SendRequest` → `httpexec` | HTTP yanıtı, zaman çizelgesi, içerik ve hata bilgisi |
| Runner | `canbridge.RunCollection` veya CLI → `runner.Run` | Sıralı istek ve assertion raporu |
| Performance / Load | Frontend → `canbridge` → `perftest` | Çok adımlı senaryo, yük aşamaları, threshold ve zaman serisi raporu |
| Performance / Network | Frontend işçileri → `AnalyzeNetwork` → `netinspector` | URL inceleme örnekleri ve toplu istatistikler |

Requests girişinde değişkenler çözümlenir; URL, başlıklar, gövde ve süre sınırı
doğrulanır. `httpexec` HTTP yürütme, yanıt boyutu ve içerik kodlaması işlemlerini
merkezileştirir. Köprü yanıtı ekran için hazırlar; `httptrace` ölçümlerinden
istek hazırlığı, DNS, bağlantı, TLS, gönderim, bekleme ve indirme evrelerini çıkarır.

Requests için aynı anda en fazla dört HTTP isteği çalışır. İstek ve yanıt gövdesi
sınırı 16 MiB, yanıt başlık sınırı 1 MiB, istek zaman aşımı aralığı 1–300.000 ms'dir.
Bu sınırlar [canbridge uygulamasında](internal/canbridge/bridge.go) tanımlıdır;
diğer araçların sınırları kendi seçeneklerinden gelir.

[Runner](internal/runner/run.go), koleksiyon JSON'unu doğrular ve istekleri sırayla
çalıştırır. Koleksiyon değişkenlerini çalışma anındaki değişkenlerle birleştirir;
her isteğin yanıtı üzerinde assertion'ları değerlendirir. Taşıma ve assertion
hataları raporda korunur. Üst context iptali çalışmayı durdurur ve o ana kadarki
raporla birlikte hata döndürür. Rapor gövde ve başlıkları ayrıca bütçelenir.

[Native performans motoru](internal/perftest/manager.go), sürümlü bir planı
doğrulayıp sabit/rampalı VU veya arrival-rate aşamalarını çalıştırır. Setup,
senaryo ve teardown adımları; değişkenler, feeder satırları, assertion ve extractor
zinciri aynı koşu bağlamındadır. Manager başlatma, snapshot, durdurma, bekleme ve
kapanış yaşam döngüsünü taşır. Rapor; sunulan/tamamlanan/düşürülen iterasyonları,
gecikme dağılımlarını, zaman kovalarını, sınırlı örnekleri ve threshold sonuçlarını
içerir. CLI aynı motoru `perf validate` ve `perf run` altında kullanır.

Eski URL inceleme modu da korunur. Frontend çalıştırıcısı örnek sayısı,
eşzamanlılık, ısınma, kademeli başlangıç ve bekleme aralığını arayüzde yönetir.
Her örnek ayrı işlem kimliğiyle `AnalyzeNetwork` çağırır. Isınma örnekleri ölçüm
özetine katılmaz; görünüm kapandığında ve durdurma sırasında gecikmiş sonuçların
yeni oturuma karışması önlenir.

[Network inspector](internal/netinspector/inspector.go) DNS ve HTTP erişilebilirliğini
inceler. HTTP akışı HEAD ile başlar; uygun durumlarda GET'e geçer ve yönlendirmeleri
sınırlar. Performance bu incelemelerin toplam süresi ve sonucunu ölçer; Requests
sekmesindeki özel HTTP gövdesini veya başlıklarını bu çağrıya taşımaz.

Performance / Network frontend modeli yüzdelikleri, hata oranını, histogramı ve hedef
karşılaştırmalarını üretir. Ayrıntılı örnek saklama sayısı ile yüzdelik hesapları
için tutulan süreler ayrı sınırlara sahiptir. Bunlar
`features/diagnostics/model.ts` ve `features/performance/analysis.ts` içindedir.

## Go paketlerinin sorumlulukları

`internal/canbridge`, masaüstü uygulama sınırıdır: giriş doğrulama, kullanıcı hata
modelleri, işlem kimlikleri, dosya seçimleri ve servislerin birleştirilmesi burada
yapılır. Alan işlemleri aşağıdaki paketlerde yürütülür:

| Paket | Sorumluluk |
| --- | --- |
| `httpexec`, `requesttemplate` | HTTP yürütme, kaynak sınırları ve değişken çözümleme |
| `runner`, `assertions` | Koleksiyon akışı, assertion değerlendirmesi ve raporlama |
| `core`, `openapilint` | OpenAPI okuma, yanıt/şema karşılaştırması ve lint bulguları |
| `mockserver`, `protocols` | Yerel mock rotaları ve SSE oturumu |
| `protocoladapter` | Protokol yetenekleri, açık izin metadatası ve HTTP adaptörü sınırı |
| `perftest` | Sürümlü performans planı, yük motoru, metrik ve threshold raporu |
| `diagnostics`, `mcpclient`, `webhookcatcher`, `netinspector` | Çevrimdışı JWT/Crypto/Güvenli AI maskeleme, MCP istemcisi, Webhook yakalayıcı & Replay ve ağ incelemesi |
| `cli`, `appidentity` | Komut sözleşmesi ve uygulama kimliği |

`internal/core` adı OpenAPI işlevlerini kapsar. Diğer alan paketleri kendi
modellerini ve yaşam döngülerini taşır. CLI giriş noktası sinyal context'ini kurar,
komutları `internal/cli` üzerinden yürütür ve sonucu çıkış koduyla bildirir.

## Depolama ve kayıt tutarlılığı

Workspace'in sekme ve görünüm tercihleri renderer `localStorage` alanındadır.
Yanıtlar, çalışıyor/hata durumları ve yalnız oturum için açılmış sekmeler kalıcı
workspace verisine dahil edilmez. Koleksiyon kütüphanesi masaüstünde Go dosya
servisi üzerinden saklanır; native bridge bulunmayan tarayıcı kullanımında
koleksiyon store'u da `localStorage` kullanır.

[Koleksiyon repository'si](internal/canbridge/collection_library_repository.go)
`os.UserConfigDir()/Validex/collection-library.json` dosyasını yönetir.
Linux'ta bu konum genellikle `~/.config/Validex/collection-library.json` olur;
`XDG_CONFIG_HOME` değeri ayarlıysa Go'nun kullanıcı yapılandırma yolu izlenir.

Dosya erişimi süreçler arası kilitle korunur. Kaydetme işlemi, yüklenen revizyonu
yeniden kontrol eder; çakışma varsa başka bir sürecin değişikliğini ezmez.
Yeni belge geçici dosyaya yazılır, senkronize edilir ve platforma uygun değiştirme
işlemiyle yayımlanır. Geçersiz JSON, desteklenmeyen sürüm ve dosya sistemi hataları
başarılı kayıt gibi ele alınmaz.

Frontend kayıt adaptörü yükleme, bekleyen yazma ve hata durumlarını izler.
Kullanıcıya kaydın tamamlandığı ancak backend onayından sonra bildirilir.
Koleksiyon dosyası içe/dışa aktarımı ayrı bir işlevdir; yerel kütüphane belgesinin
şeması ile Runner'ın yürütülebilir koleksiyon şeması aynı sözleşme değildir.

Kalıcı veride tanınan gizli başlık değerleri temizlenir; güvenli değişken
referansları korunur. Workspace gizli ortam değişkenlerini kalıcılaştırmaz.
URL ve istek gövdeleri kaydedilebilir; bu davranış genel bir gizli veri tarayıcısı
veya şifreli kasa sağlamaz.

## Eşzamanlılık, iptal ve kapanış

[InvocationRuntime](internal/canbridge/invocation_runtime.go), çağrıları normal,
iptal ve koleksiyon depolama yollarına ayırır. Normal yolun dolması iptal
çağrılarına ayrılan kapasiteyi tüketmez. Koleksiyon yükleme/kaydetme çağrıları
kabul sırasıyla yürütülür; çağrı sayısı ve argüman baytları iki süreçte de sınırlıdır.

`CancelRequest` istek kimliğini, `CancelToolOperation` araç işlem kimliğini kullanır.
Go context iptali ağ ve araç işlemlerine aktarılır. Arayüz tarafındaki çalıştırıcılar
da kendi zamanlayıcılarını, görünüm yaşam döngüsünü ve geç gelen yanıtları yönetir.

Uygulama kapanırken yeni işler durdurulur, etkin işlemler iptal edilir ve kabul
edilmiş koleksiyon işleri için süreli boşaltma uygulanır. Wails `OnShutdown`
kancası `InvocationRuntime.Close` çağrısını yürütür; mock sunucu ve sahip
olunan boşta HTTP bağlantıları temizlenir.

## Derleme, paket ve uygulama kimliği

[Makefile](Makefile) saf Go geliştirme ve dağıtım girişidir.
[validex-build](cmd/validex-build/main.go) ve
[internal/uibuild](internal/uibuild/build.go), TypeScript/CSS arayüzünü gömülü
Go `esbuild` ile `cmd/validex/frontend/dist/` altına derler; `cmd/validex` bu
çıktıyı `//go:embed` ile tek ikiliye gömer.

`cmd/validex`, Go build tag'leriyle iki biçimde derlenir ve her ikisi de aynı
[handler.go](cmd/validex/handler.go) köprüsünü paylaşır:
- **Masaüstü (`!serveronly`, varsayılan):** [desktop_wails.go](cmd/validex/desktop_wails.go)
  üzerinden Wails v3 pencere, yerel menü ve doğal dosya diyaloglarını açar.
- **Yerel Sunucu (`-tags serveronly`, `CGO_ENABLED=0`):**
  [desktop_headless.go](cmd/validex/desktop_headless.go) ve
  [server.go](cmd/validex/server.go) üzerinden GUI bağımlılığı olmadan
  `127.0.0.1:0` (loopback) portundan hizmet verir; Anti-DNS-Rebinding,
  Anti-CSRF (`X-Validex-Request`, `Origin`, `Sec-Fetch-Site`) ve tek oturumluk
  kontrol jetonlu `POST /__validex__/shutdown` kapanışını uygular.

| Komut | Açıklama / Çıktı |
| --- | --- |
| `make build` | İşletim sistemini otomatik algılar: macOS `Validex.app` + `.dmg`, Windows `validex.exe`, Linux `validex` |
| `make portable-server` | Tıkla-çalıştır taşınabilir sunucu paketi (mevcut OS'u algılar; isteğe bağlı `OS=windows\|linux\|darwin` `ARCH=amd64\|arm64`) |
| `make server` / `server-stop` | Arka planda boş porttan yerel HTTP sunucusunu başlatır / temizce kapatır |
| `make portable` | Mevcut platform için masaüstü taşınabilir paketi üretir |
| `make build-cli` | Bağımsız `validex-cli` komut satırı ikilisini derler |
| `make clean` | Çalışan sunucuyu durdurur; tüm derleme, test, önbellek ve geçici dosyaları temizler |

Kimlik manifesti `internal/appidentity/manifest.json` içindedir. Sürüm ve
revizyon bilgisi derleme anında `-ldflags` ile masaüstü, sunucu ve CLI
ikililerine işlenir (`--version`, `--identity`). İmzalama ve kayıt akışı
[uygulama kimliği belgesinde](docs/security-registration.md) açıklanır.

## Doğrulama sınırları

`make test`, Go `esbuild` frontend derlemesini ve tüm Go birim testlerini
çalıştırır (`cmd/validex`, `cmd/validex-cli`, `internal/uibuild`,
`internal/canbridge` ve alan paketleri).

`make test-e2e`, üretim frontend çıktısını Chrome/Chromium içinde çalıştırır.
Cucumber senaryolarının ana düzeni deterministik native bridge fixture'ı kullanır.

`make test-production`, temel ve E2E testlerine Go yarış denetimi ile `go vet`
ekler. Test kapsamının ayrıntıları ve çalıştırma komutları
[test kılavuzunda](examples/testlerin-nasil-calistigi.md) bulunur.
