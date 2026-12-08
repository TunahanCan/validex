import { defineMessages } from "./defineMessages.js";

export const diagnosticsProtocolsMessages = defineMessages(
  {
    "diagnostics.eyebrow": "SPRING BOOT · RUNTIME INSPECTION",
    "diagnostics.title": "Diagnostics",
    "diagnostics.description":
      "Analyze API responses, tokens, and runtime data in one workspace.",
    "diagnostics.toolsLabel": "Diagnostics tools",
    "diagnostics.status.busy": "Working…",
    "diagnostics.status.busyDetail":
      "Keep this workspace open while Validex prepares the result.",
    "diagnostics.status.ready": "Ready",
    "diagnostics.field.timeoutMilliseconds": "Timeout (ms)",
    "diagnostics.operation.stale":
      "The input or tool changed; the previous operation result was ignored.",
    "diagnostics.error.operationTitle": "Diagnostics operation failed",
    "diagnostics.error.operationMessage":
      "The diagnostics operation could not be completed.",
    "diagnostics.error.operationHint":
      "Check the input, endpoint access, and timeout, then try again.",
    "diagnostics.error.bridgeTitle": "Validex backend connection was lost",
    "diagnostics.error.bridgeHint":
      "Make sure the desktop app is running, then try again.",
    "diagnostics.error.invalidInputMessage":
      "One or more diagnostics inputs are invalid.",
    "diagnostics.error.invalidInputHint":
      "Review the required fields and their formats, then try again.",
    "diagnostics.error.unsafeMethodMessage":
      "This HTTP method requires explicit approval before it can be sent to multiple environments.",
    "diagnostics.error.unsafeMethodHint":
      "Approve the method only if sending it to every target is intentional.",
    "diagnostics.error.requestFailedMessage":
      "The target service could not be reached.",
    "diagnostics.error.requestFailedHint":
      "Check the endpoint, network access, authentication, and timeout.",
    "diagnostics.error.responseTooLargeMessage":
      "The response is too large to inspect safely.",
    "diagnostics.error.responseTooLargeHint":
      "Narrow the request or reduce the amount of data returned by the target.",
    "diagnostics.error.invalidResponseMessage":
      "The service returned a response that Validex could not inspect.",
    "diagnostics.error.invalidResponseHint":
      "Verify that the endpoint returns the expected diagnostics format.",
    "diagnostics.error.limitExceededMessage":
      "The diagnostics input or result exceeded a safety limit.",
    "diagnostics.error.limitExceededHint":
      "Reduce the input or narrow the scope of the diagnostics operation.",
    "diagnostics.error.diagnosticFailedMessage":
      "The diagnostics operation failed before a result was produced.",
    "diagnostics.error.coverageSpecMissingMessage":
      "No imported OpenAPI specification is available for coverage analysis.",
    "diagnostics.error.coverageSpecMissingHint":
      "Import an OpenAPI specification, then run coverage analysis again.",
    "diagnostics.error.networkOperationInvalidMessage":
      "The URL performance operation could not be started.",
    "diagnostics.error.networkInspectionFailedMessage":
      "The target URL could not be inspected.",
    "diagnostics.error.networkInspectionFailedHint":
      "Check the URL, network access, redirect chain, and per-sample timeout.",
    "diagnostics.error.toolTimeoutMessage":
      "The URL check exceeded its timeout.",
    "diagnostics.error.toolCanceledMessage": "The URL check was canceled.",
    "diagnostics.error.headersJSON": "Headers must be a valid JSON object.",
    "diagnostics.error.headersObject": "Headers must be a JSON object.",
    "diagnostics.error.headersText":
      "Header names and values must be text.",
    "diagnostics.error.headerLine":
      "Header line {line} must use the “Name: value” format.",
    "diagnostics.error.knownLine":
      "Known endpoint line {line} must use the “METHOD /path” format.",
    "diagnostics.error.observedLine":
      "Observed call line {line} must use the “METHOD /path [count]” format.",
    "diagnostics.error.observedCount":
      "Observed count on line {line} must be a positive integer.",


    "diagnostics.jwt.localWarning":
      "The token was decoded locally only. Its signature and trustworthiness were not verified.",
    "diagnostics.jwt.withinDeclaredTimeWindow":
      "Current time is within the declared exp/nbf window (not a token validity check)",
    "diagnostics.jwt.outsideDeclaredTimeWindow":
      "Current time is outside the declared exp/nbf window",
    "diagnostics.jwt.expired": "The token has expired.",
    "diagnostics.jwt.signaturePresent":
      "A signature segment is present, but cryptographic verification was not performed.",
    "diagnostics.jwt.signatureMissing": "The token signature segment is empty.",
    "diagnostics.jwt.signatureVerified": "The RSA signature was cryptographically verified.",
    "diagnostics.jwt.verificationScope": "Verification supports RSA signature, exp/nbf, and requested issuer/audience checks when those stages are reached. RS256, RS384, and RS512 are supported. Verification uses the supplied or retrieved key; it does not establish issuer or key provenance and trust.",
    "diagnostics.jwt.verificationPassed": "Signature and requested claims passed verification",
    "diagnostics.jwt.verificationDidNotPass": "Verification did not establish token validity",
    "diagnostics.jwt.algorithm": "Algorithm",
    "diagnostics.jwt.subject": "Subject",
    "diagnostics.jwt.issuer": "Issuer",
    "diagnostics.jwt.audience": "Audience",
    "diagnostics.jwt.roles": "Roles",
    "diagnostics.jwt.scopes": "Scopes",
    "diagnostics.jwt.tokenLabel": "JWT token",
    "diagnostics.jwt.issuedAt": "Issued at",
    "diagnostics.jwt.expires": "Expires",
    "diagnostics.jwt.notBefore": "Not before",
    "diagnostics.jwt.noRoles": "No role claim found.",
    "diagnostics.jwt.noScopes": "No scope claim found.",
    "diagnostics.jwt.details": "Header and payload",
    "diagnostics.jwt.inputHint":
      "A Bearer prefix is accepted; the token never leaves this device",
    "diagnostics.jwt.inputTitle": "JWT input",
    "diagnostics.jwt.decode": "Decode claims",
    "diagnostics.jwt.emptyTitle": "Waiting for a token",
    "diagnostics.jwt.emptyDescription":
      "Inspect expiration, issuer, audience, role, and scope claims.",
    "diagnostics.jwt.success":
      "JWT claims decoded locally; the signature was not verified.",
    "diagnostics.jwt.tooLarge": "JWT must be no larger than 64 KiB.",
    "diagnostics.jwt.threeParts": "JWT must contain three segments.",
    "diagnostics.jwt.invalidBase64":
      "The JWT segment could not be decoded as base64url.",
    "diagnostics.jwt.invalidJSON":
      "The JWT header and payload must contain valid JSON.",
    "diagnostics.jwt.verificationOptions": "Optional signature verification",
    "diagnostics.jwt.pem": "RSA public key / certificate (PEM)",
    "diagnostics.jwt.jwksURL": "JWKS URL",
    "diagnostics.jwt.expectedIssuer": "Expected issuer",
    "diagnostics.jwt.expectedAudience": "Expected audience",
    "diagnostics.jwt.allowRemote": "Allow the reviewed remote HTTPS JWKS URL",
    "diagnostics.jwt.verify": "Verify signature",
    "diagnostics.jwt.keyRequired": "Enter either a PEM key or a JWKS URL.",
    "diagnostics.jwt.verificationStatus": "Verification",
    "diagnostics.jwt.verificationComplete": "JWT verification completed: {status}.",
    "diagnostics.jwt.verificationFailed": "JWT verification could not be completed.",

    "diagnostics.result.truncationReasons": "Limited sections: {reasons}.",
    "diagnostics.result.sizeLimit": "result size limit",
    "diagnostics.result.reason.aggregate_response_budget":
      "aggregate response data",
    "diagnostics.result.reason.metric_fields": "metric fields",
    "diagnostics.result.reason.mappings_routes": "mapping routes",
    "diagnostics.result.reason.metric_deltas": "metric deltas",
    "diagnostics.result.reason.metric_deadline": "metric deadline",
    "diagnostics.result.reason.responses": "environment responses",
    "diagnostics.result.reason.comparisons": "comparison details",

    "diagnostics.performance.eyebrow":
      "PERFORMANCE LAB · URL BENCHMARK",
    "diagnostics.performance.workspaceDescription":
      "Benchmark one URL and inspect latency, reliability, percentiles, and request-level network details.",
    "diagnostics.performance.benchmarkType":
      "Configurable load · cold connections",
    "diagnostics.performance.targetTitle": "Test a URL",
    "diagnostics.performance.targetDescription":
      "Measure cold end-to-end latency with isolated requests.",
    "diagnostics.performance.url": "Test URL",
    "diagnostics.performance.urlHelp":
      "Validex sends HEAD and uses a bounded GET fallback only when the server rejects HEAD.",
    "diagnostics.performance.methodLabel": "Request strategy",
    "diagnostics.performance.methodValue": "HEAD / GET fallback",
    "diagnostics.performance.timeout": "Timeout",
    "diagnostics.performance.timeoutUnit": "Milliseconds",
    "diagnostics.performance.samples": "Runs",
    "diagnostics.performance.samplesUnit": "runs",
    "diagnostics.performance.run": "Start test",
    "diagnostics.performance.stop": "Stop test",
    "diagnostics.performance.stopping": "Stopping…",
    "diagnostics.performance.cancelRejectedTitle":
      "URL test could not be stopped",
    "diagnostics.performance.cancelRejectedMessage":
      "The backend did not accept the stop command for the active sample.",
    "diagnostics.performance.cancelRejectedHint":
      "Retry Stop; the active request continues until it finishes or reaches its timeout.",
    "diagnostics.performance.cancelFailure":
      "The URL performance stop command could not be completed.",
    "diagnostics.performance.safetyHint":
      "Runs from this device with configurable concurrency (maximum 1,000 measured requests).",
    "diagnostics.performance.confirmLargeRun.title":
      "Run an extended benchmark?",
    "diagnostics.performance.confirmLargeRun.description":
      "Validex will send {count} probes from this device using the selected load settings.",
    "diagnostics.performance.confirmLargeRun.hint":
      "This can take a long time and create meaningful traffic. Confirm that you control or are authorized to test the target.",
    "diagnostics.performance.confirmLargeRun.confirm":
      "Run {count} probes",
    "diagnostics.performance.resultTitle": "Cold request latency",
    "diagnostics.performance.aggregateTitle": "URL performance report",
    "diagnostics.performance.resultDescription":
      "Measured latency, reliability, and throughput for this run. Each request opens a fresh connection; warm-up requests are excluded.",
    "diagnostics.performance.metricsLabel": "Timing summary",
    "diagnostics.performance.fastest": "Fastest",
    "diagnostics.performance.average": "Average",
    "diagnostics.performance.slowest": "Slowest",
    "diagnostics.performance.completedSamples": "Completed samples",
    "diagnostics.performance.successfulSamples": "Successful samples",
    "diagnostics.performance.failedSamples": "Failed samples",
    "diagnostics.performance.errorRate": "Error %",
    "diagnostics.performance.throughput": "Throughput",
    "diagnostics.performance.requestsPerSecond": "{value} req/s",
    "diagnostics.performance.p95": "95th percentile",
    "diagnostics.performance.median": "Median",
    "diagnostics.performance.standardDeviation": "Standard deviation",
    "diagnostics.performance.deviationShort": "Std. dev.",
    "diagnostics.performance.totalDuration": "Wall-clock duration",
    "diagnostics.performance.averageDNS": "Average DNS",
    "diagnostics.performance.averageRequest": "Average HTTP time",
    "diagnostics.performance.redirectedSamples": "Samples with redirects",
    "diagnostics.performance.fallbackSamples": "GET fallbacks",
    "diagnostics.performance.percentilesTitle": "Response-time percentiles",
    "diagnostics.performance.percentileScopeAll":
      "Percentiles include all {count} samples.",
    "diagnostics.performance.percentileScopeLimited":
      "Percentiles use the latest {shown} of {total} samples; all other metrics cover the full run.",
    "diagnostics.performance.runSummaryTitle": "Run health",
    "diagnostics.performance.runSummaryDescription":
      "Reliability and network work observed across the completed probes.",
    "diagnostics.performance.statusDistribution": "Status distribution",
    "diagnostics.performance.networkError": "Network error",
    "diagnostics.performance.errorCode": "ERR · {code}",
    "diagnostics.performance.aggregateReport": "Aggregate report",
    "diagnostics.performance.aggregateHint":
      "Cold-request metrics · {scope}",
    "diagnostics.performance.label": "Label",
    "diagnostics.performance.sampleCount": "Samples",
    "diagnostics.performance.totalLabel": "TOTAL",
    "diagnostics.performance.sample": "Sample",
    "diagnostics.performance.status": "Status",
    "diagnostics.performance.duration": "Duration",
    "diagnostics.performance.dns": "DNS",
    "diagnostics.performance.requestTime": "HTTP time",
    "diagnostics.performance.redirects": "Redirects",
    "diagnostics.performance.method": "Method",
    "diagnostics.performance.headToGet": "HEAD → GET",
    "diagnostics.performance.finalURL": "Final URL",
    "diagnostics.performance.sampleBreakdown": "Run details",
    "diagnostics.performance.durationScale":
      "Bars are relative to the slowest run",
    "diagnostics.performance.retainedSamples":
      "Latest {shown} of {total} runs · bars use the overall slowest run",
    "diagnostics.performance.progress": "Test progress",
    "diagnostics.performance.progressValue": "{completed} / {total}",
    "diagnostics.performance.emptyTitle": "Ready to measure",
    "diagnostics.performance.emptyDescription":
      "Results will appear here after the first run.",
    "diagnostics.performance.success":
      "Completed {count} URL performance samples.",
    "diagnostics.performance.canceled": "URL performance test stopped.",
    "diagnostics.performance.failure":
      "The URL performance test could not be completed.",
    "diagnostics.performance.errorTitle": "URL performance test failed",
    "diagnostics.performance.errorHint":
      "Check the target URL, timeout, and network access, then run the test again.",
    "diagnostics.performance.sampleFailure":
      "The sample did not return a final HTTP response.",
    "diagnostics.performance.completedWithErrors":
      "Completed {count} samples · unsuccessful: {failed}.",
    "diagnostics.performance.urlRequired": "Enter a target URL.",
    "diagnostics.performance.urlInvalid":
      "Enter a valid absolute HTTP or HTTPS URL.",
    "diagnostics.performance.urlProtocol":
      "Only HTTP and HTTPS URLs can be tested.",
    "diagnostics.performance.urlCredentials":
      "Remove the username or password from the URL.",
    "diagnostics.performance.urlFragment":
      "Remove the URL fragment (#…) before running the test.",
    "diagnostics.performance.sampleRange":
      "Runs must be a whole number between 1 and {max}.",
    "diagnostics.performance.timeoutRange":
      "Timeout must be a positive whole number of milliseconds.",



    "diagnostics.log.title": "Application log",
    "diagnostics.log.description":
      "Search runs only on the pasted text and on this device",
    "diagnostics.log.traceLabel": "Trace / correlation ID",
    "diagnostics.log.inputLabel": "Log text to search",
    "diagnostics.log.caseSensitive": "Case-sensitive",
    "diagnostics.log.regex": "Regular expression",
    "diagnostics.log.advancedFilters": "Context and structured filters",
    "diagnostics.log.beforeContext": "Lines before",
    "diagnostics.log.afterContext": "Lines after",
    "diagnostics.log.severities": "Severities",
    "diagnostics.log.startTime": "Start time (RFC3339)",
    "diagnostics.log.endTime": "End time (RFC3339)",
    "diagnostics.log.jsonFields": "JSON fields (path=value)",
    "diagnostics.log.useActiveTitle":
      "Use the trace ID from the active request response",
    "diagnostics.log.noActiveTitle":
      "The active response has no trace ID",
    "diagnostics.log.activeResponseID": "Active response ID",
    "diagnostics.log.search": "Search logs",
    "diagnostics.log.emptyTitle": "Waiting for a log search",
    "diagnostics.log.emptyDescription":
      "Find log lines related to a trace or correlation ID from the response.",
    "diagnostics.log.matchCount": "{count} matches",
    "diagnostics.log.scannedCount": "{count} lines scanned",
    "diagnostics.log.noMatchTitle": "No matches found",
    "diagnostics.log.noMatchDescription":
      "Check the complete ID and the case-sensitivity setting.",
    "diagnostics.log.required":
      "Enter both log text and the trace/correlation ID to search for.",
    "diagnostics.log.success": "{count} log lines found.",
    "diagnostics.log.failure":
      "Trace/correlation ID search could not be completed.",



  },
  {
    "diagnostics.eyebrow": "SPRING BOOT · ÇALIŞMA ZAMANI İNCELEMESİ",
    "diagnostics.title": "Tanılama",
    "diagnostics.description":
      "API yanıtlarını, token’ları ve çalışma zamanı verilerini tek çalışma alanında analiz edin.",
    "diagnostics.toolsLabel": "Tanılama araçları",
    "diagnostics.status.busy": "İşlem sürüyor…",
    "diagnostics.status.busyDetail":
      "Validex sonucu hazırlarken bu çalışma alanını açık tutun.",
    "diagnostics.status.ready": "Hazır",
    "diagnostics.field.timeoutMilliseconds": "Zaman aşımı (ms)",
    "diagnostics.operation.stale":
      "Girdi veya araç değişti; önceki işlemin sonucu yok sayıldı.",
    "diagnostics.error.operationTitle": "Tanılama işlemi tamamlanamadı",
    "diagnostics.error.operationMessage":
      "Tanılama işlemi tamamlanamadı.",
    "diagnostics.error.operationHint":
      "Girdiyi, endpoint erişimini ve timeout değerini kontrol edip yeniden deneyin.",
    "diagnostics.error.bridgeTitle": "Validex backend bağlantısı kesildi",
    "diagnostics.error.bridgeHint":
      "Masaüstü uygulamasının çalıştığını kontrol edip yeniden deneyin.",
    "diagnostics.error.invalidInputMessage":
      "Bir veya daha fazla tanılama girdisi geçerli değil.",
    "diagnostics.error.invalidInputHint":
      "Zorunlu alanları ve biçimlerini kontrol edip yeniden deneyin.",
    "diagnostics.error.unsafeMethodMessage":
      "Bu HTTP metodunun birden fazla ortama gönderilmesi için açık onay gerekiyor.",
    "diagnostics.error.unsafeMethodHint":
      "Yalnızca tüm hedeflere göndermek istediğinizden eminseniz metodu onaylayın.",
    "diagnostics.error.requestFailedMessage":
      "Hedef servise ulaşılamadı.",
    "diagnostics.error.requestFailedHint":
      "Endpoint’i, ağ erişimini, kimlik doğrulamayı ve timeout değerini kontrol edin.",
    "diagnostics.error.responseTooLargeMessage":
      "Yanıt güvenli biçimde incelenemeyecek kadar büyük.",
    "diagnostics.error.responseTooLargeHint":
      "İsteği daraltın veya hedefin döndürdüğü veri miktarını azaltın.",
    "diagnostics.error.invalidResponseMessage":
      "Servis, Validex’in inceleyemediği bir yanıt döndürdü.",
    "diagnostics.error.invalidResponseHint":
      "Endpoint’in beklenen tanılama biçimini döndürdüğünü doğrulayın.",
    "diagnostics.error.limitExceededMessage":
      "Tanılama girdisi veya sonucu güvenlik sınırını aştı.",
    "diagnostics.error.limitExceededHint":
      "Girdiyi azaltın veya tanılama işleminin kapsamını daraltın.",
    "diagnostics.error.diagnosticFailedMessage":
      "Tanılama işlemi sonuç üretilemeden başarısız oldu.",
    "diagnostics.error.coverageSpecMissingMessage":
      "Coverage analizi için içe aktarılmış bir OpenAPI tanımı yok.",
    "diagnostics.error.coverageSpecMissingHint":
      "Bir OpenAPI tanımı içe aktarıp coverage analizini yeniden çalıştırın.",
    "diagnostics.error.networkOperationInvalidMessage":
      "URL performans işlemi başlatılamadı.",
    "diagnostics.error.networkInspectionFailedMessage":
      "Hedef URL incelenemedi.",
    "diagnostics.error.networkInspectionFailedHint":
      "URL’yi, ağ erişimini, yönlendirme zincirini ve örnek zaman aşımını kontrol edin.",
    "diagnostics.error.toolTimeoutMessage":
      "URL kontrolü zaman aşımı sınırını geçti.",
    "diagnostics.error.toolCanceledMessage": "URL kontrolü iptal edildi.",
    "diagnostics.error.headersJSON": "Headers geçerli bir JSON nesnesi değil.",
    "diagnostics.error.headersObject": "Headers bir JSON nesnesi olmalı.",
    "diagnostics.error.headersText":
      "Header adları ve değerleri metin olmalı.",
    "diagnostics.error.headerLine":
      "{line}. header satırı “Ad: değer” biçiminde olmalı.",
    "diagnostics.error.knownLine":
      "{line}. known satırı “METHOD /path” biçiminde olmalı.",
    "diagnostics.error.observedLine":
      "{line}. observed satırı “METHOD /path [count]” biçiminde olmalı.",
    "diagnostics.error.observedCount":
      "{line}. observed count pozitif bir tam sayı olmalı.",


    "diagnostics.jwt.localWarning":
      "Token yalnızca yerel olarak çözüldü. İmza ve token güvenilirliği doğrulanmadı.",
    "diagnostics.jwt.withinDeclaredTimeWindow":
      "Geçerli saat beyan edilen exp/nbf aralığında (token geçerlilik kontrolü değildir)",
    "diagnostics.jwt.outsideDeclaredTimeWindow":
      "Geçerli saat beyan edilen exp/nbf aralığının dışında",
    "diagnostics.jwt.expired": "Token süresi dolmuş.",
    "diagnostics.jwt.signaturePresent":
      "Signature bölümü mevcut fakat cryptographic doğrulama yapılmadı.",
    "diagnostics.jwt.signatureMissing": "Token signature bölümü boş.",
    "diagnostics.jwt.signatureVerified": "RSA imzası kriptografik olarak doğrulandı.",
    "diagnostics.jwt.verificationScope": "Doğrulama, ilgili aşamalara ulaşıldığında RSA imzası, exp/nbf ve istenen issuer/audience kontrollerini destekler. RS256, RS384 ve RS512 desteklenir. Doğrulama sağlanan veya alınan anahtarı kullanır; issuer ya da anahtarın kaynağını ve güvenilirliğini tek başına kanıtlamaz.",
    "diagnostics.jwt.verificationPassed": "İmza ve istenen claim’ler doğrulamayı geçti",
    "diagnostics.jwt.verificationDidNotPass": "Doğrulama token geçerliliğini kanıtlamadı",
    "diagnostics.jwt.algorithm": "Algoritma",
    "diagnostics.jwt.subject": "Konu (sub)",
    "diagnostics.jwt.issuer": "Yayınlayan (iss)",
    "diagnostics.jwt.audience": "Hedef kitle (aud)",
    "diagnostics.jwt.roles": "Roller",
    "diagnostics.jwt.scopes": "Scope’lar",
    "diagnostics.jwt.tokenLabel": "JWT token",
    "diagnostics.jwt.issuedAt": "Düzenlenme zamanı (iat)",
    "diagnostics.jwt.expires": "Bitiş zamanı (exp)",
    "diagnostics.jwt.notBefore": "Geçerlilik başlangıcı (nbf)",
    "diagnostics.jwt.noRoles": "Role claim bulunamadı.",
    "diagnostics.jwt.noScopes": "Scope claim bulunamadı.",
    "diagnostics.jwt.details": "Header ve payload",
    "diagnostics.jwt.inputHint":
      "Bearer prefix’i kullanılabilir; token cihazdan çıkmaz",
    "diagnostics.jwt.inputTitle": "JWT girdisi",
    "diagnostics.jwt.decode": "Claim’leri çöz",
    "diagnostics.jwt.emptyTitle": "Token bekleniyor",
    "diagnostics.jwt.emptyDescription":
      "Expiration, issuer, audience, role ve scope claim’lerini inceleyin.",
    "diagnostics.jwt.success":
      "JWT claim’leri yerel olarak çözüldü; signature doğrulanmadı.",
    "diagnostics.jwt.tooLarge": "JWT boyutu 64 KiB’ı aşmamalıdır.",
    "diagnostics.jwt.threeParts": "JWT üç bölümden oluşmalıdır.",
    "diagnostics.jwt.invalidBase64":
      "JWT bölümü base64url olarak çözülemedi.",
    "diagnostics.jwt.invalidJSON":
      "JWT header ve payload bölümleri geçerli JSON içermeli.",
    "diagnostics.jwt.verificationOptions": "İsteğe bağlı imza doğrulaması",
    "diagnostics.jwt.pem": "RSA public key / sertifika (PEM)",
    "diagnostics.jwt.jwksURL": "JWKS URL",
    "diagnostics.jwt.expectedIssuer": "Beklenen issuer",
    "diagnostics.jwt.expectedAudience": "Beklenen audience",
    "diagnostics.jwt.allowRemote": "İncelenen uzak HTTPS JWKS URL’sine izin ver",
    "diagnostics.jwt.verify": "İmzayı doğrula",
    "diagnostics.jwt.keyRequired": "PEM anahtarı veya JWKS URL’si girin.",
    "diagnostics.jwt.verificationStatus": "Doğrulama",
    "diagnostics.jwt.verificationComplete": "JWT doğrulaması tamamlandı: {status}.",
    "diagnostics.jwt.verificationFailed": "JWT doğrulaması tamamlanamadı.",

    "diagnostics.result.truncationReasons": "Sınırlanan bölümler: {reasons}.",
    "diagnostics.result.sizeLimit": "sonuç boyutu sınırı",
    "diagnostics.result.reason.aggregate_response_budget":
      "toplam yanıt verisi",
    "diagnostics.result.reason.metric_fields": "metrik alanları",
    "diagnostics.result.reason.mappings_routes": "mapping route’ları",
    "diagnostics.result.reason.metric_deltas": "metrik farkları",
    "diagnostics.result.reason.metric_deadline": "metrik zaman aşımı",
    "diagnostics.result.reason.responses": "ortam yanıtları",
    "diagnostics.result.reason.comparisons": "karşılaştırma ayrıntıları",

    "diagnostics.performance.eyebrow":
      "PERFORMANS LAB · URL TESTİ",
    "diagnostics.performance.workspaceDescription":
      "Tek bir URL’yi ölçün; gecikme, güvenilirlik, yüzdelik dilimler ve istek bazında ağ ayrıntılarını inceleyin.",
    "diagnostics.performance.benchmarkType":
      "Ayarlanabilir yük · soğuk bağlantılar",
    "diagnostics.performance.targetTitle": "URL’yi ölç",
    "diagnostics.performance.targetDescription":
      "Bağımsız isteklerle soğuk uçtan uca gecikmeyi ölçün.",
    "diagnostics.performance.url": "Test URL’si",
    "diagnostics.performance.urlHelp":
      "Validex HEAD gönderir; sunucu HEAD’i reddederse yalnızca sınırlı bir GET fallback kullanır.",
    "diagnostics.performance.methodLabel": "İstek yöntemi",
    "diagnostics.performance.methodValue": "HEAD / GET fallback",
    "diagnostics.performance.timeout": "Zaman aşımı",
    "diagnostics.performance.timeoutUnit": "Milisaniye",
    "diagnostics.performance.samples": "Tekrar",
    "diagnostics.performance.samplesUnit": "tekrar",
    "diagnostics.performance.run": "Testi başlat",
    "diagnostics.performance.stop": "Testi durdur",
    "diagnostics.performance.stopping": "Durduruluyor…",
    "diagnostics.performance.cancelRejectedTitle":
      "URL testi durdurulamadı",
    "diagnostics.performance.cancelRejectedMessage":
      "Backend, etkin örnek için durdurma komutunu kabul etmedi.",
    "diagnostics.performance.cancelRejectedHint":
      "Durdur’u yeniden deneyin; etkin istek tamamlanana veya zaman aşımına ulaşana kadar sürer.",
    "diagnostics.performance.cancelFailure":
      "URL performansı durdurma komutu tamamlanamadı.",
    "diagnostics.performance.safetyHint":
      "Ölçüm bu cihazdan ayarlanabilir eşzamanlılıkla çalışır (en fazla 1.000 ölçüm isteği).",
    "diagnostics.performance.confirmLargeRun.title":
      "Uzun benchmark çalıştırılsın mı?",
    "diagnostics.performance.confirmLargeRun.description":
      "Validex seçilen yük ayarlarıyla bu cihazdan {count} ölçüm isteği gönderecek.",
    "diagnostics.performance.confirmLargeRun.hint":
      "Bu işlem uzun sürebilir ve anlamlı miktarda trafik oluşturabilir. Hedefi kontrol ettiğinizi veya test yetkiniz olduğunu doğrulayın.",
    "diagnostics.performance.confirmLargeRun.confirm":
      "{count} ölçümü çalıştır",
    "diagnostics.performance.resultTitle": "Soğuk istek gecikmesi",
    "diagnostics.performance.aggregateTitle": "URL performans raporu",
    "diagnostics.performance.resultDescription":
      "Bu teste ait gecikme, güvenilirlik ve iş hacmi ölçümleri. Her istek yeni bağlantı açar; ısınma istekleri sonuçlara dahil edilmez.",
    "diagnostics.performance.metricsLabel": "Süre özeti",
    "diagnostics.performance.fastest": "En hızlı",
    "diagnostics.performance.average": "Ortalama",
    "diagnostics.performance.slowest": "En yavaş",
    "diagnostics.performance.completedSamples": "Tamamlanan tekrar",
    "diagnostics.performance.successfulSamples": "Başarılı örnek",
    "diagnostics.performance.failedSamples": "Başarısız örnek",
    "diagnostics.performance.errorRate": "Hata %",
    "diagnostics.performance.throughput": "İstek hızı",
    "diagnostics.performance.requestsPerSecond": "{value} istek/sn",
    "diagnostics.performance.p95": "95. yüzdelik",
    "diagnostics.performance.median": "Medyan",
    "diagnostics.performance.standardDeviation": "Standart sapma",
    "diagnostics.performance.deviationShort": "Std. sapma",
    "diagnostics.performance.totalDuration": "Duvar saati süresi",
    "diagnostics.performance.averageDNS": "Ortalama DNS",
    "diagnostics.performance.averageRequest": "Ortalama HTTP süresi",
    "diagnostics.performance.redirectedSamples": "Yönlendirilen örnek",
    "diagnostics.performance.fallbackSamples": "GET fallback",
    "diagnostics.performance.percentilesTitle": "Yanıt süresi yüzdelikleri",
    "diagnostics.performance.percentileScopeAll":
      "Yüzdelikler {count} örneğin tamamını kapsıyor.",
    "diagnostics.performance.percentileScopeLimited":
      "Yüzdelikler son {shown} / {total} örneği kullanıyor; diğer tüm metrikler koşunun tamamını kapsıyor.",
    "diagnostics.performance.runSummaryTitle": "Koşu sağlığı",
    "diagnostics.performance.runSummaryDescription":
      "Tamamlanan ölçümlerde gözlenen güvenilirlik ve ağ işlemleri.",
    "diagnostics.performance.statusDistribution": "Durum dağılımı",
    "diagnostics.performance.networkError": "Ağ hatası",
    "diagnostics.performance.errorCode": "HATA · {code}",
    "diagnostics.performance.aggregateReport": "Toplu rapor",
    "diagnostics.performance.aggregateHint":
      "Soğuk istek metrikleri · {scope}",
    "diagnostics.performance.label": "Etiket",
    "diagnostics.performance.sampleCount": "Örnekler",
    "diagnostics.performance.totalLabel": "TOPLAM",
    "diagnostics.performance.sample": "Örnek",
    "diagnostics.performance.status": "Durum",
    "diagnostics.performance.duration": "Süre",
    "diagnostics.performance.dns": "DNS",
    "diagnostics.performance.requestTime": "HTTP süresi",
    "diagnostics.performance.redirects": "Yönlendirme",
    "diagnostics.performance.method": "Metot",
    "diagnostics.performance.headToGet": "HEAD → GET",
    "diagnostics.performance.finalURL": "Son URL",
    "diagnostics.performance.sampleBreakdown": "Ölçüm detayları",
    "diagnostics.performance.durationScale":
      "Çubuklar en yavaş ölçüme göre ölçeklenir",
    "diagnostics.performance.retainedSamples":
      "Son {shown} / {total} ölçüm · çubuklar genel en yavaş ölçüme göre ölçeklenir",
    "diagnostics.performance.progress": "Test ilerlemesi",
    "diagnostics.performance.progressValue": "{completed} / {total}",
    "diagnostics.performance.emptyTitle": "Ölçüme hazır",
    "diagnostics.performance.emptyDescription":
      "İlk ölçümden sonra sonuçlar burada görünecek.",
    "diagnostics.performance.success":
      "{count} URL performans ölçümü tamamlandı.",
    "diagnostics.performance.canceled": "URL performans testi durduruldu.",
    "diagnostics.performance.failure":
      "URL performans testi tamamlanamadı.",
    "diagnostics.performance.errorTitle": "URL performans testi başarısız",
    "diagnostics.performance.errorHint":
      "Hedef URL’yi, zaman aşımını ve ağ erişimini kontrol edip testi yeniden çalıştırın.",
    "diagnostics.performance.sampleFailure":
      "Örnek, nihai bir HTTP yanıtı döndürmedi.",
    "diagnostics.performance.completedWithErrors":
      "{count} örnek tamamlandı · başarısız: {failed}.",
    "diagnostics.performance.urlRequired": "Bir hedef URL girin.",
    "diagnostics.performance.urlInvalid":
      "Geçerli ve tam bir HTTP veya HTTPS URL’si girin.",
    "diagnostics.performance.urlProtocol":
      "Yalnızca HTTP ve HTTPS URL’leri test edilebilir.",
    "diagnostics.performance.urlCredentials":
      "URL içindeki kullanıcı adı veya parolayı kaldırın.",
    "diagnostics.performance.urlFragment":
      "Testi çalıştırmadan önce URL fragment’ını (#…) kaldırın.",
    "diagnostics.performance.sampleRange":
      "Tekrar sayısı 1 ile {max} arasında bir tam sayı olmalı.",
    "diagnostics.performance.timeoutRange":
      "Zaman aşımı milisaniye cinsinden pozitif bir tam sayı olmalı.",



    "diagnostics.log.title": "Uygulama logu",
    "diagnostics.log.description":
      "Arama yalnız yapıştırılan metinde ve cihazda çalışır",
    "diagnostics.log.traceLabel": "Trace / correlation ID",
    "diagnostics.log.inputLabel": "Aranacak log metni",
    "diagnostics.log.caseSensitive": "Büyük/küçük harf duyarlı",
    "diagnostics.log.regex": "Düzenli ifade",
    "diagnostics.log.advancedFilters": "Bağlam ve yapılandırılmış filtreler",
    "diagnostics.log.beforeContext": "Önceki satırlar",
    "diagnostics.log.afterContext": "Sonraki satırlar",
    "diagnostics.log.severities": "Seviyeler",
    "diagnostics.log.startTime": "Başlangıç zamanı (RFC3339)",
    "diagnostics.log.endTime": "Bitiş zamanı (RFC3339)",
    "diagnostics.log.jsonFields": "JSON alanları (yol=değer)",
    "diagnostics.log.useActiveTitle":
      "Aktif request response’undaki trace ID’yi kullan",
    "diagnostics.log.noActiveTitle":
      "Aktif response’ta trace ID yok",
    "diagnostics.log.activeResponseID": "Aktif response ID",
    "diagnostics.log.search": "Logda ara",
    "diagnostics.log.emptyTitle": "Log araması bekleniyor",
    "diagnostics.log.emptyDescription":
      "Response’taki trace veya correlation ID ile ilgili log satırlarını bulun.",
    "diagnostics.log.matchCount": "{count} eşleşme",
    "diagnostics.log.scannedCount": "{count} satır tarandı",
    "diagnostics.log.noMatchTitle": "Eşleşme bulunamadı",
    "diagnostics.log.noMatchDescription":
      "ID’nin tamamını ve büyük/küçük harf ayarını kontrol edin.",
    "diagnostics.log.required":
      "Log metnini ve aranacak trace/correlation ID’yi girin.",
    "diagnostics.log.success": "{count} log satırı bulundu.",
    "diagnostics.log.failure":
      "Trace/correlation ID araması tamamlanamadı.",



  },
);
