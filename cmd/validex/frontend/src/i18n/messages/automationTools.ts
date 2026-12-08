import { defineMessages } from "./defineMessages.js";

export const automationToolsMessages = defineMessages(
  {






    "mock.eyebrow": "LOCAL · LOOPBACK ONLY",
    "mock.title": "Mock Server",
    "mock.description.before":
      "Generate real HTTP responses from OpenAPI examples or your own routes. The server listens only on",
    "mock.description.after":
      "and is not exposed to other devices on your network.",
    "mock.state.processing": "Processing…",
    "mock.state.running": "Running",
    "mock.state.stopped": "Stopped",
    "mock.state.refreshing": "Reading server status",
    "mock.state.activeRoutes": "{enabled}/{total} routes active",
    "mock.state.localConnection": "Local connection",
    "mock.server.controls": "Mock server controls",
    "mock.port": "Port",
    "mock.portAria": "Mock server port",
    "mock.portModeAria": "Mock server port selection",
    "mock.portAuto": "Automatic",
    "mock.portManual": "Choose port",
    "mock.portNumber": "Port number",
    "mock.cors": "Allow browser CORS",
    "mock.portHintAuto":
      "Validex will find an available local port automatically.",
    "mock.portHintManual":
      "The server will use this exact local port.",
    "mock.portInvalidTitle": "Choose a valid port",
    "mock.portInvalid":
      "Enter a whole number from 1 through 65535.",
    "mock.action.stop": "Stop",
    "mock.action.start": "Start",
    "mock.action.add": "Add",
    "mock.action.importOpenAPI": "Import OpenAPI",
    "mock.action.delete": "Delete",
    "mock.action.apply": "Apply changes",
    "mock.action.addFirst": "Add first route",
    "mock.action.activeResponse": "Active response",
    "mock.action.clearHistory": "Clear history",
    "mock.startBlocked": "Apply route changes first.",
    "mock.dirtyNotice":
      "Route changes have not been applied to the server yet. Use “Apply changes” before starting.",
    "mock.technicalDetails": "Technical details",
    "mock.lastError.title":
      "The mock server could not complete its last operation",
    "mock.lastError.description":
      "Review the server's latest error details.",
    "mock.routes.aria": "Mock route list",
    "mock.routes.title": "Routes",
    "mock.routes.count":
      "{count} definitions · edit, then apply changes",
    "mock.routes.empty.title": "No routes yet",
    "mock.routes.empty.description":
      "Add a route or import response examples from an OpenAPI file.",
    "mock.routes.dirty": "Unapplied changes",
    "mock.routes.synced": "Synced with server",
    "mock.route.enabled": "Enabled route",
    "mock.route.disabled": "Disabled route",
    "mock.editor.aria": "Selected mock route",
    "mock.editor.empty": "Select a route to edit",
    "mock.editor.emptyDescription":
      "Choose a route from the list or add a new definition.",
    "mock.editor.description": "Deterministic HTTP response",
    "mock.editor.useResponse":
      "Copy the active request's latest response to this route",
    "mock.editor.noResponse":
      "The active request tab has no response",
    "mock.delete.title": "Delete mock route?",
    "mock.delete.description":
      "{method} {path} will be removed from the editable route list.",
    "mock.delete.confirm": "Delete route",
    "mock.field.method": "Method",
    "mock.field.path": "Path",
    "mock.field.pathHint":
      "Begin with /; use {name} segments for path parameters.",
    "mock.field.status": "Status",
    "mock.field.delay": "Delay (ms)",
    "mock.field.enabled": "Enabled",
    "mock.field.headers": "Headers · JSON object",
    "mock.field.headersAria": "Response headers JSON",
    "mock.field.headersHint":
      "Optional JSON object with text header names and values.",
    "mock.field.body": "Response body · JSON",
    "mock.field.bodyAria": "Response body",
    "mock.field.bodyHint": "A valid JSON value returned as the response body.",
    "mock.hits.title": "Hit history",
    "mock.hits.summary":
      "{total} total requests · showing the latest {visible}",
    "mock.hits.empty":
      "No requests received yet. Start the server and send an HTTP request to the URL above.",
    "mock.hits.column.time": "Time",
    "mock.hits.column.method": "Method",
    "mock.hits.column.path": "Path",
    "mock.hits.column.route": "Route",
    "mock.hits.column.status": "Status",
    "mock.hits.column.duration": "Duration",
    "mock.hits.matched": "Matched",
    "mock.hits.notMatched": "Not matched",
    "mock.refresh.failed":
      "The mock server status could not be read from the desktop backend.",
    "mock.operation.failed":
      "The mock server operation could not be completed by the desktop backend.",
    "mock.activeResponse.invalid":
      "The active response is not JSON and could not be copied to the mock route body.",
    "mock.activeResponse.copied":
      "The response from {name} was copied to the selected mock route. Save the changes to apply it.",
    "mock.routes.invalid.title": "Route validation failed",
    "mock.routes.applied": "{count} routes applied to the mock server.",
    "mock.import.confirm":
      "Unapplied route changes may be replaced by the OpenAPI import. Continue?",
    "mock.import.success":
      "OpenAPI response examples were converted into mock routes.",
    "mock.copy.success": "Mock server URL copied to the clipboard.",
    "mock.copy.urlAria": "Copy mock server URL {url}",
    "mock.copy.failed": "Clipboard is not available.",
    "mock.stop.success": "Mock server stopped.",
    "mock.start.success":
      "Mock server started on the loopback address.",
    "mock.history.cleared": "Hit history cleared.",
    "mock.backend.title": "Lost connection to the Validex backend",
    "mock.backend.hint":
      "Make sure the desktop application is running and try again.",
    "mock.operation.title": "Mock server operation failed",
    "mock.operation.resultMessage":
      "The desktop backend could not apply the operation result.",
    "mock.error.routes": "The mock routes could not be applied.",
    "mock.error.alreadyRunning": "The mock server is already running.",
    "mock.error.start": "The mock server could not be started.",
    "mock.error.stop": "The mock server could not be stopped.",
    "mock.error.runtime": "The desktop runtime is not ready yet.",
    "mock.error.fileDialog":
      "The system file picker could not be completed.",
    "mock.error.invalidOpenAPI":
      "Mock routes could not be generated from this OpenAPI document.",
    "mock.error.hint":
      "Check the routes, port, server status, and file permissions.",
    "mock.validation.routeLabel": "Route {index}",
    "mock.validation.idRequired": "{label}: route ID cannot be empty.",
    "mock.validation.idDuplicate":
      "{label}: route ID “{id}” is duplicated.",
    "mock.validation.methodRequired": "{label}: select an HTTP method.",
    "mock.validation.path":
      "{label}: path must start with “/”.",
    "mock.validation.signatureDuplicate":
      "{label}: {signature} is defined more than once.",
    "mock.validation.status":
      "{label}: final status must be between 200 and 599.",
    "mock.validation.delay":
      "{label}: delay must be between 0 and 600000 ms.",
    "mock.validation.headersObject":
      "{label}: headers must be a valid JSON object.",
    "mock.validation.headersString":
      "{label}: header names and values must be strings.",
    "mock.validation.body":
      "{label}: response body must be valid JSON.",

    "json.eyebrow": "LOCAL · READ ONLY",
    "json.title": "JSON Lab",
    "json.description":
      "Format, compare, and query JSON data; derive a schema or mock example from a Java response DTO.",
    "json.meta.private": "Content stays on this device",
    "json.tabs.label": "JSON tools",
    "json.palette.label": "Color palette",
    "json.tab.format": "Formatter",
    "json.tab.diff": "Diff",
    "json.tab.query": "JSONPath",
    "json.tab.schema": "Schema",
    "json.tab.dto": "Java DTO → JSON",
    "json.mode.format.description":
      "Pretty-print, minify, or sort JSON keys without sending data off this device.",
    "json.mode.diff.description":
      "Compare two JSON documents and optionally ignore changing fields.",
    "json.mode.query.description":
      "Read one value or branch with a focused JSONPath expression.",
    "json.mode.schema.description":
      "Infer a reusable JSON Schema from a representative example.",
    "json.mode.dto.description":
      "Create a realistic JSON example from a Java record or response class.",
    "json.difference.same":
      "The JSON documents match with the selected ignore rules.",
    "json.difference.aria": "JSON differences",
    "json.difference.added": "Added",
    "json.difference.removed": "Removed",
    "json.difference.changed": "Changed",
    "json.difference.type": "Type changed",
    "json.difference.before": "Before",
    "json.difference.after": "After",
    "json.notice.noDifference": "No differences found.",
    "json.notice.differences": "{count} differences found.",
    "json.notice.queryReady": "JSONPath result is ready.",
    "json.notice.formatted": "JSON formatted.",
    "json.notice.minified": "JSON minified.",
    "json.notice.sorted": "JSON keys sorted.",
    "json.notice.schemaCreated": "JSON Schema created.",
    "json.notice.dtoCreated":
      "A mock JSON example was created from the response DTO.",
    "json.input.source": "A · Source",
    "json.input.dto": "Java response DTO",
    "json.input.json": "JSON input",
    "json.input.dtoDescription":
      "Paste a record or a class with fields",
    "json.input.jsonDescription": "Paste or type JSON",
    "json.action.clear": "Clear",
    "json.action.format": "Format",
    "json.action.minify": "Minify",
    "json.action.sort": "Sort keys",
    "json.action.query": "Query",
    "json.query.pathHelp":
      "Start with $; for example $.users[0].name.",
    "json.action.schema": "Create schema",
    "json.action.mock": "Create mock JSON",
    "json.dto.hint": "You can copy the output into a mock route body.",
    "json.diff.target": "B · Compared",
    "json.diff.targetDescription": "Compare changes with A",
    "json.diff.targetAria": "JSON to compare",
    "json.diff.ignore": "Ignored JSONPaths",
    "json.diff.ignoreAria": "JSONPath expressions to ignore",
    "json.diff.ignoreHelp":
      "Enter one JSONPath per line or separate paths with commas.",
    "json.action.compare": "Compare",
    "json.result.title": "Result",
    "json.result.description": "The operation result appears here",
    "json.result.aria": "JSON operation result",
    "json.result.empty.title": "No result yet",
    "json.result.empty.description":
      "Run one of the operations on the left.",
    "json.copy.action": "Copy",
    "json.copy.copied": "Copied",
    "json.copy.failed": "Clipboard is not available.",
    "json.error.empty": "JSON content is empty.",
    "json.error.invalid": "Invalid JSON: {details}",
    "json.error.pathRoot": "JSONPath must start with $.",
    "json.error.pathUnsupported":
      "This JSONPath expression is not supported.",
    "json.error.pathMissing": "No value was found for {path}.",
    "json.error.dtoEmpty": "Java response DTO content is empty.",
    "json.error.dtoUnsupported":
      "No supported record or class with fields was found.",
  },
  {






    "mock.eyebrow": "YEREL · YALNIZCA GERİ DÖNGÜ",
    "mock.title": "Mock Sunucu",
    "mock.description.before":
      "OpenAPI örneklerinden veya kendi rotalarınızdan gerçek HTTP yanıtları üretin. Sunucu yalnızca",
    "mock.description.after":
      "üzerinde dinler; ağınızdaki diğer cihazlara açılmaz.",
    "mock.state.processing": "İşleniyor…",
    "mock.state.running": "Çalışıyor",
    "mock.state.stopped": "Durduruldu",
    "mock.state.refreshing": "Sunucu durumu okunuyor",
    "mock.state.activeRoutes": "{enabled}/{total} rota etkin",
    "mock.state.localConnection": "Yerel bağlantı",
    "mock.server.controls": "Mock sunucu denetimleri",
    "mock.port": "Port",
    "mock.portAria": "Mock sunucu portu",
    "mock.portModeAria": "Mock sunucu port seçimi",
    "mock.portAuto": "Otomatik",
    "mock.portManual": "Port seç",
    "mock.portNumber": "Port numarası",
    "mock.cors": "Tarayıcı CORS’una izin ver",
    "mock.portHintAuto":
      "Validex kullanılabilir bir yerel portu otomatik bulur.",
    "mock.portHintManual":
      "Sunucu tam olarak bu yerel portu kullanır.",
    "mock.portInvalidTitle": "Geçerli bir port seçin",
    "mock.portInvalid":
      "1 ile 65535 arasında bir tam sayı girin.",
    "mock.action.stop": "Durdur",
    "mock.action.start": "Başlat",
    "mock.action.add": "Ekle",
    "mock.action.importOpenAPI": "OpenAPI içe aktar",
    "mock.action.delete": "Sil",
    "mock.action.apply": "Değişiklikleri uygula",
    "mock.action.addFirst": "İlk rotayı ekle",
    "mock.action.activeResponse": "Etkin yanıt",
    "mock.action.clearHistory": "Geçmişi temizle",
    "mock.startBlocked": "Önce rota değişikliklerini uygulayın.",
    "mock.dirtyNotice":
      "Rota değişiklikleri henüz sunucuya uygulanmadı. Başlatmadan önce “Değişiklikleri uygula” düğmesini kullanın.",
    "mock.technicalDetails": "Teknik ayrıntı",
    "mock.lastError.title":
      "Mock sunucu son işlemi tamamlayamadı",
    "mock.lastError.description":
      "Sunucunun son hata ayrıntısını inceleyin.",
    "mock.routes.aria": "Mock rota listesi",
    "mock.routes.title": "Rotalar",
    "mock.routes.count":
      "{count} tanım · düzenleyip değişiklikleri uygulayın",
    "mock.routes.empty.title": "Henüz rota yok",
    "mock.routes.empty.description":
      "Bir rota ekleyin veya OpenAPI dosyasındaki yanıt örneklerini içe aktarın.",
    "mock.routes.dirty": "Uygulanmamış değişiklik var",
    "mock.routes.synced": "Sunucuyla eşitlendi",
    "mock.route.enabled": "Etkin rota",
    "mock.route.disabled": "Devre dışı rota",
    "mock.editor.aria": "Seçili mock rota",
    "mock.editor.empty": "Düzenlemek için bir rota seçin",
    "mock.editor.emptyDescription":
      "Listeden bir rota seçin veya yeni bir tanım ekleyin.",
    "mock.editor.description": "Öngörülebilir HTTP yanıtı",
    "mock.editor.useResponse":
      "Etkin isteğin son yanıtını bu rotaya aktar",
    "mock.editor.noResponse":
      "Etkin istek sekmesinde yanıt yok",
    "mock.delete.title": "Mock rota silinsin mi?",
    "mock.delete.description":
      "{method} {path} düzenlenebilir rota listesinden kaldırılacak.",
    "mock.delete.confirm": "Rotayı sil",
    "mock.field.method": "Metot",
    "mock.field.path": "Yol",
    "mock.field.pathHint":
      "/ ile başlayın; yol parametreleri için {name} bölümlerini kullanın.",
    "mock.field.status": "Durum",
    "mock.field.delay": "Gecikme (ms)",
    "mock.field.enabled": "Aktif",
    "mock.field.headers": "Yanıt üstbilgileri · JSON nesnesi",
    "mock.field.headersAria": "JSON yanıt üstbilgileri",
    "mock.field.headersHint":
      "Metin üstbilgi adları ve değerlerinden oluşan isteğe bağlı JSON nesnesi.",
    "mock.field.body": "Yanıt gövdesi · JSON",
    "mock.field.bodyAria": "Yanıt gövdesi",
    "mock.field.bodyHint":
      "Yanıt gövdesi olarak döndürülecek geçerli bir JSON değeri.",
    "mock.hits.title": "Hit geçmişi",
    "mock.hits.summary":
      "{total} toplam istek · son {visible} kayıt gösteriliyor",
    "mock.hits.empty":
      "Henüz istek alınmadı. Sunucuyu başlatıp yukarıdaki URL’ye bir HTTP isteği gönderin.",
    "mock.hits.column.time": "Saat",
    "mock.hits.column.method": "Metot",
    "mock.hits.column.path": "Yol",
    "mock.hits.column.route": "Rota",
    "mock.hits.column.status": "Durum",
    "mock.hits.column.duration": "Süre",
    "mock.hits.matched": "Eşleşti",
    "mock.hits.notMatched": "Eşleşmedi",
    "mock.refresh.failed":
      "Mock sunucu durumu masaüstü arka ucundan okunamadı.",
    "mock.operation.failed":
      "Mock sunucu işlemi masaüstü arka ucunda tamamlanamadı.",
    "mock.activeResponse.invalid":
      "Etkin yanıt JSON değil; mock rota gövdesine aktarılamadı.",
    "mock.activeResponse.copied":
      "{name} yanıtı seçili mock rotaya aktarıldı. Uygulamak için değişiklikleri kaydedin.",
    "mock.routes.invalid.title": "Rota doğrulanamadı",
    "mock.routes.applied": "{count} rota mock sunucuya uygulandı.",
    "mock.import.confirm":
      "Uygulanmamış rota değişiklikleri OpenAPI içe aktarımıyla değişebilir. Devam edilsin mi?",
    "mock.import.success":
      "OpenAPI yanıt örnekleri mock rotalara dönüştürüldü.",
    "mock.copy.success": "Mock sunucu URL’si panoya kopyalandı.",
    "mock.copy.urlAria": "{url} mock sunucu URL’sini kopyala",
    "mock.copy.failed": "Pano kullanılamadı.",
    "mock.stop.success": "Mock sunucu durduruldu.",
    "mock.start.success":
      "Mock sunucu geri döngü adresinde başlatıldı.",
    "mock.history.cleared": "Hit geçmişi temizlendi.",
    "mock.backend.title": "Validex backend bağlantısı kesildi",
    "mock.backend.hint":
      "Masaüstü uygulamasının çalıştığını kontrol edip yeniden deneyin.",
    "mock.operation.title": "Mock server işlemi tamamlanamadı",
    "mock.operation.resultMessage":
      "Masaüstü backend’i işlem sonucunu uygulayamadı.",
    "mock.error.routes": "Mock route’ları uygulanamadı.",
    "mock.error.alreadyRunning": "Mock server zaten çalışıyor.",
    "mock.error.start": "Mock server başlatılamadı.",
    "mock.error.stop": "Mock server durdurulamadı.",
    "mock.error.runtime": "Desktop runtime henüz hazır değil.",
    "mock.error.fileDialog":
      "Sistem dosya seçicisi tamamlanamadı.",
    "mock.error.invalidOpenAPI":
      "Bu OpenAPI belgesinden mock route üretilemedi.",
    "mock.error.hint":
      "Route, port, sunucu durumu ve dosya izinlerini kontrol edin.",
    "mock.validation.routeLabel": "{index}. route",
    "mock.validation.idRequired": "{label}: route ID boş olamaz.",
    "mock.validation.idDuplicate":
      "{label}: “{id}” route ID’si tekrarlanıyor.",
    "mock.validation.methodRequired": "{label}: HTTP method seçin.",
    "mock.validation.path":
      "{label}: path “/” ile başlamalı.",
    "mock.validation.signatureDuplicate":
      "{label}: {signature} birden fazla kez tanımlanmış.",
    "mock.validation.status":
      "{label}: final status 200–599 arasında olmalı.",
    "mock.validation.delay":
      "{label}: gecikme 0–600000 ms arasında olmalı.",
    "mock.validation.headersObject":
      "{label}: headers geçerli bir JSON object olmalı.",
    "mock.validation.headersString":
      "{label}: header adları ve değerleri string olmalı.",
    "mock.validation.body":
      "{label}: response body geçerli JSON olmalı.",

    "json.eyebrow": "YEREL · SALT OKUNUR",
    "json.title": "JSON Laboratuvarı",
    "json.description":
      "JSON verisini biçimlendirin, karşılaştırın ve sorgulayın; şema veya Java yanıt DTO’sundan mock örneği çıkarın.",
    "json.meta.private": "İçerik cihazdan çıkmaz",
    "json.tabs.label": "JSON araçları",
    "json.palette.label": "Renk paleti",
    "json.tab.format": "Biçimlendirici",
    "json.tab.diff": "Karşılaştırma",
    "json.tab.query": "JSONPath",
    "json.tab.schema": "Şema",
    "json.tab.dto": "Java DTO → JSON",
    "json.mode.format.description":
      "Veriyi cihazdan çıkarmadan JSON’u okunaklı biçimlendirin, küçültün veya anahtarları sıralayın.",
    "json.mode.diff.description":
      "İki JSON içeriğini karşılaştırın ve değişken alanları isteğe bağlı olarak yok sayın.",
    "json.mode.query.description":
      "Odaklı bir JSONPath ifadesiyle tek bir değeri veya dalı okuyun.",
    "json.mode.schema.description":
      "Temsili bir örnekten yeniden kullanılabilir JSON Schema üretin.",
    "json.mode.dto.description":
      "Java record veya response class’tan gerçekçi bir JSON örneği oluşturun.",
    "json.difference.same":
      "JSON içerikleri seçilen ignore kurallarıyla aynı.",
    "json.difference.aria": "JSON farkları",
    "json.difference.added": "Eklendi",
    "json.difference.removed": "Silindi",
    "json.difference.changed": "Değişti",
    "json.difference.type": "Tip değişti",
    "json.difference.before": "Önce",
    "json.difference.after": "Sonra",
    "json.notice.noDifference": "Fark bulunamadı.",
    "json.notice.differences": "{count} fark bulundu.",
    "json.notice.queryReady": "JSONPath sonucu hazır.",
    "json.notice.formatted": "JSON formatlandı.",
    "json.notice.minified": "JSON küçültüldü.",
    "json.notice.sorted": "JSON anahtarları sıralandı.",
    "json.notice.schemaCreated": "JSON Schema oluşturuldu.",
    "json.notice.dtoCreated":
      "Response DTO’dan mock JSON örneği oluşturuldu.",
    "json.input.source": "A · Kaynak",
    "json.input.dto": "Java yanıt DTO’su",
    "json.input.json": "JSON girdisi",
    "json.input.dtoDescription":
      "Record veya field içeren class yapıştırın",
    "json.input.jsonDescription": "JSON yapıştırın veya yazın",
    "json.action.clear": "Temizle",
    "json.action.format": "Biçimlendir",
    "json.action.minify": "Küçült",
    "json.action.sort": "Anahtarları sırala",
    "json.action.query": "Sorgula",
    "json.query.pathHelp":
      "$ ile başlayın; örneğin $.users[0].name.",
    "json.action.schema": "Schema oluştur",
    "json.action.mock": "Mock JSON oluştur",
    "json.dto.hint":
      "Çıktıyı bir mock route body’sine kopyalayabilirsiniz.",
    "json.diff.target": "B · Karşılaştırılan",
    "json.diff.targetDescription": "Değişiklikleri A ile karşılaştırın",
    "json.diff.targetAria": "Karşılaştırılacak JSON",
    "json.diff.ignore": "Ignore JSONPath’leri",
    "json.diff.ignoreAria": "Yok sayılacak JSONPath ifadeleri",
    "json.diff.ignoreHelp":
      "Her satıra bir JSONPath yazın veya ifadeleri virgülle ayırın.",
    "json.action.compare": "Karşılaştır",
    "json.result.title": "Sonuç",
    "json.result.description": "İşlem sonucu burada görünür",
    "json.result.aria": "JSON işlem sonucu",
    "json.result.empty.title": "Henüz sonuç yok",
    "json.result.empty.description":
      "Soldaki işlemlerden birini çalıştırın.",
    "json.copy.action": "Kopyala",
    "json.copy.copied": "Kopyalandı",
    "json.copy.failed": "Pano kullanılamadı.",
    "json.error.empty": "JSON içeriği boş.",
    "json.error.invalid": "Geçersiz JSON: {details}",
    "json.error.pathRoot": "JSONPath $ ile başlamalıdır.",
    "json.error.pathUnsupported":
      "Bu JSONPath ifadesi desteklenmiyor.",
    "json.error.pathMissing": "{path} için değer bulunamadı.",
    "json.error.dtoEmpty": "Java response DTO içeriği boş.",
    "json.error.dtoUnsupported":
      "Desteklenen record veya field içeren class bulunamadı.",
  },
);
