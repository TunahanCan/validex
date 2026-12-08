# Protokol adaptörü sözleşmesi

[`internal/protocoladapter`](../internal/protocoladapter) paketi, protokole özel
uygulamalar ile onları çağıran host arasında küçük ve doğrulanabilir bir sınır
tanımlar. Bugün yerleşik HTTP adaptörü hazırdır. Aynı sözleşme WebSocket, SSE ve
gRPC adaptörlerinin sonradan eklenebilmesi için streaming yeteneklerini de adlandırır.

Bu paket şu aşamada üçüncü taraf ikili veya script'leri otomatik yükleyen bir
eklenti yöneticisi değildir. Arayüz, registry ve güvenlik metadatası böyle bir
loader'ın güvenli sınırını oluşturur; güvenilmeyen kod için gelecekte ayrıca
process/WASM izolasyonu, imza ve dağıtım politikası gerekir.

## Keşif ve yetenekler

Her adaptör değişmeyen bir `Descriptor` yayınlar:

- `id`, `apiVersion`, `protocol` ve kullanıcıya gösterilen ad;
- request/response, client/server/bidirectional streaming, başlık, body, TLS ve
  trailer gibi deklaratif `capabilities`;
- izin verilen ağ scheme'leri ile zorunlu/opsiyonel host izinleri;
- adaptörün gizli veri kabul edip etmediği.

Capability yalnız işlev keşfidir; yetki vermez. `Registry`, descriptor'ları kayıt
anında doğrular, yinelenen kimliği reddeder, sıralı keşif sunar ve slice'ların
dışarıdan değiştirilmesini önlemek için kopyalarını döndürür. Adaptör API sürümü
uyumsuzsa kayıt başarısız olur.

Tanımlı protokol/scheme eşlemeleri şunlardır:

| Protokol | Scheme | Hazır durum |
| --- | --- | --- |
| HTTP | `http`, `https` | Yerleşik adaptör hazır |
| WebSocket | `ws`, `wss` | Sözleşme hazır, uygulama bekliyor |
| SSE | `http`, `https` | Sözleşme hazır, uygulama bekliyor |
| gRPC | `http`, `https` | Sözleşme hazır, uygulama bekliyor |

## İzin modeli

Bir `Invocation`, benzersiz çağrı kimliği, en fazla 8 MiB protokol JSON'u ve host
tarafından açıkça verilen izinleri taşır. Registry metadata'sı kendi başına izin
oluşturmaz. Şu izinler tanımlıdır:

| İzin | Anlamı |
| --- | --- |
| `network` | Ağ bağlantısı açabilme; bütün protokol adaptörlerinde zorunlu |
| `insecure_tls` | Sertifika ve hostname doğrulamasını kapatabilme |
| `secret_material` | Authorization, Cookie veya API key gibi değerleri kabul edebilme |

Descriptor bilinmeyen capability/izin, protokole uymayan scheme, yinelenen değer,
TLS capability'si olmadan `insecure_tls` veya izin ilan etmeden secret kabulü
belirtirse reddedilir. Çağrı da bilinmeyen, yinelenen veya descriptor tarafından
ilan edilmemiş izni ve eksik zorunlu izni ağ erişiminden önce reddeder.

## Yerleşik HTTP adaptörü

HTTP adaptörü mevcut sınırlı `httpexec.Executor` katmanını kullanır. JSON
configuration alanları `method`, `url`, sıralı `headers`, `body`, `timeoutMs` ve
`insecureSkipVerify` değerleridir. Bilinmeyen JSON alanları kabul edilmez.

- Timeout varsayılan 30 saniye, üst sınır 300 saniyedir.
- İstek/yanıt gövdesi ve response header'ları `httpexec` limitleriyle sınırlıdır.
- TLS doğrulamasını kapatmak ayrıca `insecure_tls` izni ister.
- Adında auth, cookie, API key, secret, password, token, session, JWT, bearer,
  credential veya private key işareti bulunan başlıklar ayrıca `secret_material`
  izni ister.
- Binary payload `[]byte` olarak korunur; adaptör zorla UTF-8 dönüşümü yapmaz.

Streaming adaptörleri senkron `EventSink` üzerinden sıralı event yayınlayabilir;
sink hatası adaptörden çalışmayı durdurmasını ister. Unary HTTP adaptörü terminal
`Result` döndürür ve event üretmek zorunda değildir.

## Yeni adaptör ekleme kontrol listesi

1. `Adapter` arayüzünü uygulayın ve yalnız gerçekten desteklenen capability'leri
   bildirin.
2. Protokol configuration'ını katı decode edin; boyut, süre, frame ve mesaj
   sayılarını ağ çağrısından önce sınırlayın.
3. Ağ, güvensiz TLS ve secret erişimini invocation izinleriyle ayrı ayrı kontrol
   edin. Descriptor'ı yetki kanıtı saymayın.
4. Context iptalini bağlantı, backoff ve stream okuma/yazma döngülerine taşıyın.
5. Event metadata/payload kopyalarını çağrı sonrasında değiştirmeyin; hassas
   alanları log veya hata mesajlarına koymayın.
6. Registry validation, izin reddi, cancellation, kaynak limitleri ve gerçek bir
   loopback sunucusuyla protokol davranışı için test ekleyin.

Harici adaptör yükleme eklendiğinde manifest imzası, sürüm uyumluluğu, hash pinleme,
minimum izin onayı, ağ allowlist'i, subprocess/WASM sandbox'ı, CPU/bellek/süre
kotaları ve kill davranışı bu arayüzün dışında ama host tarafında zorunlu olmalıdır.
