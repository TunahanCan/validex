# Validex Uygulama Kimliği ve Doğrulama

Validex ikililerini envantere kaydetmek veya dosya bütünlüğünü doğrulamak için
tüm ikililerde yerleşik olan `--identity` ve `--version` komutlarını kullanın.

## Ürün ve Bileşen Bilgileri

| Alan | Değer |
| --- | --- |
| Ürün adı | `Validex` |
| Ortak uygulama kimliği | `com.validex.Validex` |
| Ürün UUID'si | `6a2bf295-cc04-4390-abaf-9ccfcdbc3379` |
| Çalıştırılabilir bileşenler | `desktop` (`validex` / `validex-server`), `cli` (`validex-cli`) |

Bu değerlerin tek kaynağı [internal/appidentity/manifest.json](../internal/appidentity/manifest.json)
dosyasıdır. Masaüstü ve yerel sunucu tek bir saf Go ikilisi olarak çalışır.

## İkili Dosyaların Konumu

| Platform | Masaüstü | Yerel Sunucu (`serveronly`) | CLI |
| --- | --- | --- | --- |
| macOS | `build/bin/Validex.app/Contents/MacOS/Validex` | `build/bin/validex-server` | `build/bin/validex-cli` |
| Windows | `build\bin\validex.exe` | `build\bin\validex-server.exe` | `build\bin\validex-cli.exe` |
| Linux | `build/bin/validex` | `build/bin/validex-server` | `build/bin/validex-cli` |

## Çalışma Sınırları

- **Masaüstü modu:** Arayüz ve Go motoru aynı süreçte bellek içi köprüyle haberleşir; başlangıçta ağ portu açılmaz.
- **Yerel sunucu modu (`validex-server`):** Yalnızca `127.0.0.1` loopback arayüzünde boş bir port dinler; `Host` ve `Origin`/`X-Validex-Request` kontrolleri uygular.
- **Taşınabilir (Portable) mod:** Uygulama yanında `.validex-portable` veya `data/` (`ValidexData/`) bulunduğunda tüm veriler bu klasörde tutulur.

## Terminalden Kimlik ve İmza Doğrulama

Tüm ikililer ağ isteği göndermeden `--identity` (JSON) ve `--version` çıktısı verir:

```bash
./build/bin/Validex.app/Contents/MacOS/Validex --identity
./build/bin/validex-server --identity
./build/bin/validex-cli --identity
```

macOS imza doğrulaması:

```bash
codesign --verify --deep --strict --verbose=2 build/bin/Validex.app
```

Windows SHA-256 ve imza kontrolü (PowerShell):

```powershell
Get-FileHash -LiteralPath .\build\bin\validex.exe -Algorithm SHA256
Get-AuthenticodeSignature -LiteralPath .\build\bin\validex.exe | Format-List
```

Kimlik raporu üretimi [internal/appidentity/identity.go](../internal/appidentity/identity.go)
içinde uygulanır; derleme ve paketleme komutları için [README](../README.md) dosyasına bakın.
