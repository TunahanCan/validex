# Performans testi planları

Validex'in native performans motoru, aynı sürümlü planı masaüstünden ve
`validex-cli` üzerinden çalıştırır. Planın JSON Schema sözleşmesi
[`schemas/performance-plan.schema.json`](../schemas/performance-plan.schema.json)
dosyasındadır. Birbiriyle eşdeğer
[JSON](../examples/performance-plan.sample.json) ve
[YAML](../examples/performance-plan.sample.yaml) örnekleri depoda bulunur.

Plan ve rapor JSON Schema dosyaları alan adlarını, veri tiplerini ve temel
sınırları tanımlayan yapısal sözleşmelerdir. Assertion `target`/`operator`
uyumu gibi alanlar arası semantik kurallar ile koşu güvenliği `perf validate`
ve motor tarafından kesin olarak doğrulanır; baseline raporlarının sayaç ve
süre tutarlılığı da `--baseline` yüklenirken ayrıca denetlenir.

## CLI akışı

Önce planı ağ çağrısı yapmadan doğrulayın:

```bash
validex-cli perf validate --file performance-plan.yaml
validex-cli perf validate --file performance-plan.json --json
```

Sonra planı çalıştırın. Hassas değerleri plan dosyasına yazmak yerine, yalnız
çalışma anında kullanılan bir JSON değişken dosyasıyla ezebilirsiniz:

```bash
chmod 600 perf.variables.json
validex-cli perf run \
  --file performance-plan.yaml \
  --variables perf.variables.json \
  --format text
```

`--file -`, `--variables -` ve `--baseline -` standart girdiyi destekler, ancak
aynı çağrıda yalnız biri `-` olabilir. Rapor biçimleri `text`, `json`, `junit`,
tek başına açılabilen `html`, satır bazlı `ndjson` ve tablo araçları için `csv`
değerleridir. CSV çıktısı plan kontrollü hücrelerde spreadsheet formül
çalıştırmasını engeller; text çıktısı terminal kontrol karakterlerini temizler.
JUnit örneği:

```bash
validex-cli perf run --file performance-plan.json \
  --format junit > performance-junit.xml
```

Shell yönlendirmesi yerine `--output report.json` kullanıldığında çıktı aynı
dizinde geçici dosyaya yazılıp senkronize edilir, `0600` izinle atomik olarak
yayımlanır ve symlink hedefleri reddedilir. `--quiet`, çıktı hedefi stdout iken
raporu bastırır; `--no-color` renk üretmeyen mevcut biçimlerle uyumluluk bayrağıdır.

Planı çalıştırmadan tam parser/engine doğrulamasından geçirmek ve seed'i ezmek için:

```bash
validex-cli perf run --file performance-plan.yaml \
  --dry-run --seed 42 --format json
```

`perf fmt`, JSON veya YAML girdiyi doğrulayıp canonical JSON/YAML olarak yazar;
girdiyle aynı `--output` yolu da atomik olarak güncellenebilir. `perf explain`,
ağ çağrısı yapmadan aşama modellerini, azami VU sayısını, süre/iterasyon
sınırlarını, threshold'ları, fingerprint'i ve risk uyarılarını açıklar:

```bash
validex-cli perf fmt --file plan.yaml --format json --output plan.json
validex-cli perf explain --file plan.json --json
```

Önceki JSON raporunu karşılaştırma tabanı yapmak için `--baseline` kullanılır.
Plan ve baseline fingerprint'leri birebir eşleşmiyorsa hedefe yük gönderilmeden
çağrı reddedilir. Sharded planda worker'a özgü `executionFingerprint` de birebir
eşleşmelidir; aynı kaynak planın farklı worker parçaları baseline olarak birbirine
karıştırılmaz. Eşleşirse p95 gecikme, achieved rate ve error rate için mutlak
ve mümkün olduğunda yüzde delta rapora eklenir:

```bash
validex-cli perf run --file plan.json --format json --output current.json
validex-cli perf run --file plan.json --baseline current.json --format html \
  --output comparison.html
```

Tamamlanan bir koşuda bütün threshold'lar geçerse çıkış kodu `0`; geçersiz plan,
motor hatası, iptal veya başarısız threshold için `1`; hatalı CLI kullanımı için
`2` döner. HTTP/assertion hatalarının build'i durdurmasını istiyorsanız planda
`error_rate`, `success_rate` veya `check_failure_rate` threshold'u tanımlayın.

## Plan yaşam döngüsü

Bir planın üç istek grubu vardır:

1. `setup` adımları koşu başında bir kez çalışır ve çıkardığı değişkenleri bütün
   virtual user'lara aktarır.
2. `scenario.steps` her iterasyonda sırayla çalışır. Extractor çıktısı sonraki
   adıma ve aynı VU'nun sonraki iterasyonuna aktarılır.
3. `teardown` adımları yük aşamalarından sonra bir kez çalışır. Setup başarıyla
   tamamlandıysa kullanıcı iptalinde de ayrı, en fazla 10 saniyelik cleanup
   context'iyle denenir; böylece iptal edilen yükün oturum/kaynak temizliği
   atlanmaz.

`{{variable}}` yer tutucuları URL, başlık ve gövdede kullanılabilir. Değer
önceliği plan değişkenleri, çalışma anı `--variables` ezmeleri, feeder satırı ve
adım değişkenleriyle daralan kapsam üzerinden çözülür. `dataFeeder.mode`, sabit
bir seed ile tekrarlanabilir `sequential` veya `random` satır seçimi sunar.

Her adım şu doğrulamaları taşıyabilir:

- `status`, `header`, `body`, `json_path` ve `duration_ms` assertion hedefleri;
- eşitlik, içerme, varlık, sayısal karşılaştırma ve regex operatörleri;
- `header`, `cookie`, `json_path` veya `regex` extractor'ları;
- adım etiketi, değişkeni, timeout'u ve düşünme süresi.

## Yük modelleri

`workload.stages` sıralı çalışır ve her aşama süre, iterasyon ya da modelin
gerektirdiği ikisini tanımlar:

| Model | Gerekli kapasite alanları | Kullanım |
| --- | --- | --- |
| `constant-vus` | `vus` | Sabit sayıda eşzamanlı kullanıcı |
| `ramping-vus` | `durationMs`, `startVUs`, `targetVUs` | Kullanıcı sayısını doğrusal artırma/azaltma |
| `constant-arrival-rate` | `ratePerSecond`, `maxVUs` | Açık modelde sabit sunulan iterasyon hızı |
| `ramping-arrival-rate` | `durationMs`, `startRatePerSecond`, `targetRatePerSecond`, `maxVUs` | Açık modelde değişen sunum hızı |

Arrival-rate modelinde bütün VU'lar doluysa istek kuyruğu sınırsız büyütülmez;
iterasyon `droppedIterations` olarak sayılır. Bu metriğe threshold koymak,
sistemin hedeflenen yükü gerçekten taşıyıp taşımadığını görünür kılar.

`transport.connectionMode` varsayılan `warm` bağlantı yeniden kullanımını veya
her örnekte yeni bağlantı kuran `cold` modu seçer. Cookie jar, redirect,
sıkıştırma, HTTP/1 zorlama, keep-alive, varsayılan timeout ve istek/yanıt boyut
sınırları ayrıca ayarlanabilir. `insecureSkipVerify` yalnız güvenilen test
ortamlarında kullanılmalıdır.

Varsayılan response-body sınırı 4 MiB'dir; plan en fazla 16 MiB request body,
16 MiB response body ve 4 MiB response header sınırı isteyebilir. En fazla dört
content-encoding katmanı açılır. VU başına cookie jar 128 cookie, 32 domain ve
32 KiB ile sınırlıdır; limit aşımı o isteği güvenli bir transport hatası olarak
işaretler. JSONPath/regex çıkarımı yalnız sınırlı response gövdesi üzerinde
çalışır ve extractor girdisi ayrıca 4 MiB'de kesilir.

`correlation.enabled: true`, motorun her isteğe run, iterasyon, VU ve adım
kimliklerini taşıyan çakışmasız `X-Validex-*` başlıkları eklemesini sağlar;
başlık adları planda değiştirilebilir. Bu değerler rapor ve sample'larda
tutulmaz. Uygulama logları ya da trace sistemiyle yük testi sonucunu eşlemek
için kullanılabilir.

Dağıtık çalıştırma için motorun `ShardPlans` yardımcısı, kaynağı en fazla 256
deterministik worker planına böler. Üretilen `shard` alanı grup, sıfır tabanlı
worker indeksi, worker sayısı, kaynak fingerprint'i ve worker'a özgü execution
fingerprint'ini taşır. Aşama offset'leri global iterasyon kimliklerini korur;
ramping-VU profili de her worker'ın ayrı yuvarlama yapması yerine global eğriyi
önce yuvarlayıp deterministik bölüştürmesini sağlar. Bu alan elle üretilmek için
değildir; motor hash'i ve partition metadata'sını tekrar doğrular.
Setup/teardown'ın her worker'da yinelenmesini önlemek için sharded
planlarda lifecycle adımları reddedilir ve bunların dış koordinatör tarafından
bir kez çalıştırılması gerekir. Bu paket raporları doğrulanmış kimlik ve kaynak
sınırlarıyla tutarlı biçimde birleştirebilir; fingerprint'ler imza veya worker
kimlik doğrulaması değildir ve paket uzak worker keşfi/dağıtımı ya da ağ taşıması
sağlamaz.

## Threshold ve rapor semantiği

Threshold metrikleri p50/p90/p95/p99/ortalama/maksimum gecikme, hata/başarı/check
oranı, throughput ve düşürülen iterasyon sayısını kapsar. `scope.stepId` ile tek
adıma, `scope.stageIndex` ile sıfır tabanlı bir yük aşamasına veya `scope.tagKey`
+ `scope.tagValue` ile etiket grubuna daraltılabilir. Bir threshold aynı anda
yalnız bir scope ekseni kullanabilir; throughput ve dropped-iteration kuralları
yalnız global scope'u destekler.
Operatörler `lt`, `lte`, `gt`, `gte` ve `eq` değerleridir.

Rapor toplam metriklerin yanında HTTP durumuna, hata koduna, adıma ve etikete göre
grupları, ayrıca `byStage` altında aşama kırılımını taşır. Tek-worker raporunda
hız alanlarının paydası bilerek ayrıdır: `offeredRate`, arrival scheduler'ın teklif penceresindeki
iterasyonları; `achievedRate`, setup/teardown hariç `loadDurationMs` boyunca
tamamlanan iterasyonları; `requestRate` ise aynı yük penceresindeki logical HTTP
isteklerini/saniyeyi gösterir. Böylece son açık-model cevaplarının drain süresi
sunulan hızı yapay biçimde düşürmez. Throughput threshold'u `requestRate`
üzerinden değerlendirilir. Logical request sayısından ayrı `wireRequests`,
redirect trafiğini; `reusedConnections`, bağlantı yeniden kullanımını gösterir.
`schedulingDelay`, VU/arrival-rate planlama gecikmesini; `timings` ise DNS,
connect, TLS, write, TTFB ve download dağılımlarını taşır. Setup ve teardown
trafiği ana threshold/metrik grubuna karışmadan `lifecycle` altında raporlanır.
Redirect izlenirken DNS/connect/TLS/write süreleri bütün wire hop'larında
toplanır; TTFB logical isteğin başlangıcından son cevabın ilk byte'ına kadardır
ve önceki redirect'leri içerir. Download yalnız son cevabın ilk byte'ından
tamamlanmasına kadar ölçülür. `bytesSent` çözümlenmiş logical request body
boyutunu, `bytesReceived` ise son cevabın decode edilmiş ve sınırlandırılmış
gövdesini sayar; wire header/ara redirect body byte'ları değildir.
Aggregate worker raporunda üç hız da worker'ların en erken başlangıcı ile en geç
bitişi arasındaki ortak wall-clock pencereye normalize edilir; staggered worker
başlangıçları bu nedenle hızı şişirmez.
`generator`, hedef servisin değil yük üreten process'in anlık goroutine ve Go
heap/sys/GC ölçümleridir; birleştirilmiş worker raporunda toplama kapsamı açıkça
belirtilir. Sharded sample'lar kaynak worker'ı `workerIndex` ile gösterir ve
rapordaki `executionFingerprint`, kaynak `fingerprint`'inden ayrı worker
yürütmesini tanımlar.
Zaman kovaları trend çizimi için; sınırlı sample listesi ise hata inceleme için
kullanılır. Percentile hesabı bütün gözlemler üzerinden yapılır; sample sınırına
takılan ayrıntı listesine bağlı değildir. Rapor encoded boyut bütçesine
yaklaşırsa ayrıntılar deterministik sırayla azaltılır; toplam sayaçlar ve koşu
kimliği korunur. `detailsTruncated` ve `truncatedDetails` hangi bölümlerin
çıkarıldığını, sample düzeyindeki `detailsTruncated` ise exemplar ayrıntısının
kısaldığını açıkça belirtir. Bu wire sözleşmesinin şeması ve örneği
[performance-report.schema.json](../schemas/performance-report.schema.json) ile
[performance-report.sample.json](../examples/performance-report.sample.json)
dosyalarındadır.

Varsayılan güvenlik sınırları 1.000 VU, saniyede 100.000 sunum, aşama başına en
fazla 24 saat, planda 64 aşama, toplam 100 adım ve koşunun bütün aşamalarında
toplam 10 milyon iterasyondur. Süreye dayalı aşamalar da aynı koşu-geneli
iterasyon bütçesini paylaşır.
Plan JSON'u 8 MiB, tek VU'nun çözümlenmiş değişken alanı 256 KiB ve tek extractor
değeri 64 KiB ile sınırlıdır. Motor varsayılan olarak koşu başına ve bütün aktif
koşular için 512 MiB tahmini bellek bütçesi, tamamlanmış raporlar için 128 MiB
retention bütçesi uygular. Bu admission hesabı muhafazakâr bir kapasite tahminidir;
Go runtime heap'i için kesin bir kota değildir. Encoded rapor IPC frame sınırının
altında tutulur ve büyük snapshot/report çağrıları tek-slotlu bir kanaldan geçer.
Bu sınırlar yanlışlıkla sınırsız yerel yük üretilmesini engelleyen üst sınırlardır;
hedef sistemi yüklemeye yetki vermez. Testi yalnız sahibi olduğunuz veya açıkça
izin aldığınız ortamlarda çalıştırın.

## Gizli veri ve tekrarlanabilirlik

- Token/parola değerlerini Git'e eklemeyin; adında `token`, `secret`, `password`,
  `authorization`, `cookie` gibi bir işaret bulunan runtime değişkenlerini ayrı
  dosyada tutun.
- Native rapor, plan/runtime değişkeni ve feeder değerlerini, bütün request
  header/query/body değerlerini, dinamik assertion beklentilerini ve extractor
  varsayılanlarını temizler. Metric ve tag-scope değerleri karşılaştırılabilirliği
  koruyan SHA-256 işaretleriyle saklanır; düz tag değeri rapora yazılmaz.
  Fingerprint/hash bir şifreleme veya gizli değeri geri alma mekanizması değildir;
  raporu yine de hassas artifact olarak yönetin.
- Plan `seed` değerini sabitlemek random feeder seçimlerini tekrarlanabilir yapar.
- JSON/YAML örneklerinin aynı fingerprint'i üretmesi, semantik sözleşmenin dosya
  biçiminden bağımsız olduğunu doğrular.
- Fingerprint yürütmeyi etkileyen plan değerlerinin hash'idir; secret veya token
  rotasyonu da fingerprint'i değiştirir. Bu nedenle baseline yalnız tam uyumlu
  planla karşılaştırılır. Rapor seri hale getirilirken hassas değişken ve başlık
  değerleri ayrıca redakte edilir; fingerprint redaksiyonun yerine geçmez.
