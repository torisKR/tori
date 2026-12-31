# Tori: bağımsız uygulama ve oyun geliştirme için yapay zekâ ajanı çalışma alanı

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [Türkçe](README.tr.md) · [Tiếng Việt](README.vi.md)

Tori, [Alma](https://github.com/yetone/alma) temelinde geliştirilmiş bağımsız bir açık kaynak projesidir. Gerçek yerel masaüstü, arka uç ve mobil uygulama kaynak yapısını ayrı bir bot kitaplığıyla değiştirmek yerine korur. Mevcut çalışmalar oda görevleri için sınırlı mantıksal kabul, çevrimdışı doğrulama ve şeffaf kaynak ve kullanım durumu üzerine yoğunlaşır.

> **Kurulabilir bir sürüm değil, geliştirme amaçlı kaynak kod anlık görüntüsüdür.** Go arka ucu ve yerel Go masaüstü uygulaması Linux (amd64) üzerinde derlendi. Gerçek çalıştırılabilir dosyalar başlatılmadı veya paketlenmedi. Node paketleme, macOS/Windows/iOS/Android derlemeleri, tam çalışma zamanı yalıtımı ve gerçek CPU/RAM tasarrufu henüz doğrulanmadı.

**Kurulum dağıtımı henüz mevcut değil.** GitHub Releases, Homebrew (macOS) ve WinGet (Windows) aynı doğrulanmış sürüm çıktılarını kullanacak şekilde planlanıyor. [Dağıtım taslağı ve sürüm doğrulama koşulları](docs/TORI-DISTRIBUTION-DRAFT.md).

## Hızlı başlangıç: çevrimdışı demo

İncelenmiş bir kaynak kod kopyasının kökünden, kurulu Go 1.26.0 veya uyumlu daha yeni bir sürümle çalıştırın. Üçüncü taraf Go modülü ya da kimlik bilgisi gerekmez.

```sh
go run ./cmd/tori-demo --profile eco
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
```

Bağımsız CLI metni İngilizce ve Korece sunulur; dilden bağımsız JSON çıktısı `synthetic: true` olarak işaretlenir. Sabit yapay rollerle bahsetme planını ve çalışma yuvalarını sınar. Ajan veya model başlatmaz, sağlayıcı çağırmaz, özel projeleri okumaz ve GitHub'da değişiklik yapmaz. Bu, çalışan botların raporu, güvenlik sınırı veya uygulama performansı kıyaslaması değildir. [İlk çalıştırma kılavuzu ve beklenen çıktı](docs/DEMO.ko-en.md).

## Uygulama kaynak kodu

| Bileşen | Kaynak dizini |
| --- | --- |
| Yerel masaüstü istemcisi (Go/MyGo) | [`desktop-native/`](desktop-native/) |
| Go arka ucu ve bot koordinasyon kaynakları | [`server-go/`](server-go/) |
| Node arka ucu / Sidecar | [`electron/`](electron/) |
| SwiftUI iPhone/iPad istemcisi | [`ios-native/`](ios-native/) |
| Kotlin/Compose Android istemcisi | [`android-native/`](android-native/) |
| Paylaşılan API sözleşmeleri ve dil dosyaları | [`shared/`](shared/) |
| Web sitesi ve ayrı hizmet kaynakları | [`website/`](website/), [`relay-server/`](relay-server/), [`share-server/`](share-server/) |

Sabitlenmiş Alma kaynak aktarımı karşılama ekranını, Tori'nin tarafsız marka varlıklarını, çalışma zamanı kimliğini ve seçili hizmet/paketleme sınırlarını değiştirir. Korumalı müzik, üst projenin markası, incelenmemiş varlıklar ve test verileri, işletim iş akışları ve hizmet kimlikleri bilerek dışarıda bırakılmıştır. [Uygulama kaynak aktarımı ve kökeni](docs/ALMA-APP-IMPORT.md).

## Mevcut kapsam ve sınırlar

| Profil | Eşzamanlı düşünme yuvaları | Eşzamanlı sınıflandırma yuvaları |
| --- | ---: | ---: |
| `balanced` (üst proje varsayılanı) | 6 | 8 |
| `eco` | 2 | 2 |
| `focus` | 1 | 1 |

Bunlar bağımsız mantıksal oda görevi kabul yuvalarıdır; işletim sistemi işlem sayısı, CPU veya RSS sınırı değildir. `TORI_BOT_PROFILE` başlangıçta okunur, çalışma sırasında boyut değişikliği yapılmaz. Arka uç için ayar yoksa `balanced`, masaüstü kaynak önizleme yapılandırmasında ise varsayılan `eco` seçilir. Gerçek oda kuyruğu gizli hat tahsisini kabul anına dek erteler; burada yalnızca yapay testler doğrulanmıştır. Bahsetme ayrıştırıcısının çıktısı sözcüksel bir plandır, çalıştırma yetkisi değildir. [Oda kuyruğu ve yapay testler](docs/ROOM-QUEUE.md).

- Claude/Codex yerel denetleyici önizleme tercihleri yalnızca bellekte tutulur; otomatik hesap değiştirme, kimlik bilgisi aktarımı veya sağlayıcı hesap durumu değişikliği yoktur. Devralınan kullanım yolu kaynak okumalarını planlayabilir ve yalnızca pasif önbellek okuması değildir; bu önizleme yeni yoklama veya periyodik sorgulama eklemez. Eksik veya eski kullanım sıfır değil bilinmeyendir; raporlayan sunucunun toplamı tek bir cihazın kotası olmak zorunda değildir. Kiro terminalinin gözlemlenmesi kurulum, oturum açma veya kullanımı doğrulamaz; eşleştirilmiş cihazın kotası yoksa alternatif sorgu yapılmaz. [Hesap ve kullanım önizleme sınırları](docs/TORI-ACCOUNT-PREFERENCES.md).
- Ayrı Linux kaynak örnekleyicisi yapay test iş yüklerini gözlemler. Örneklenen CPU/RSS sonuçları gerçek Tori uygulamasının performans ölçümü veya kaynak sınırlama garantisi değildir. [Linux kaynak örnekleyicisi](tools/resource-sampler/README.md).
- Odaklı ön denetim yapay bir Linux dizinini kontrol eder; bir başlatıcı veya yalıtım kanıtı değildir. **Belgelenen çalışma zamanı yalıtımı ve derleme gereksinimleri bağımsız olarak doğrulanana kadar gerçek yerel uygulamayı, arka ucu, ön denetim çalıştırılabilir dosyasını veya devralınan öz testi başlatmayın; uygulamayı paketlemeyin ya da yayımlamayın.** Şu anda yalnızca bağımsız çevrimdışı demonun ve kapsamı sınırlı yapay testlerin çalıştırılması doğrulanmıştır. Gerçek kullanıcı ev dizininde test yapmayın; Alma verilerini, kimlik bilgilerini veya hizmet kimliklerini yeniden kullanmayın. Varsayılan önizleme başlatma ve paketleme takma adları devre dışıdır. [Kaynak önizleme ön denetimi](docs/TORI-PREVIEW-PREFLIGHT.md) · [Kaynak önizleme sınırları](TORI_SOURCE_PREVIEW.md).

## Kaynak doğrulaması

Kök Go modülü ve Go arka ucu Go 1.26.0, yerel masaüstü Go 1.27.3 bildirir. Node ve mobil hedeflerin kendi araçları gerekir. Kök Go modülü kontrollerini ve kaynak envanteri doğrulayıcısını depo kökünden çalıştırın. Go komutları iç içe uygulama modüllerini test etmez:

```sh
go test -race ./...
go vet ./...
python3 tools/verify_alma_app_import.py
```

Aktarım doğrulayıcısı eksiksiz, incelenmiş bir kaynak kod kopyası gerektirir. Mevcut CI ayrıca gerçek Linux Go arka ucunu ve yerel masaüstünü başlatmadan derler.

## Atıf ve katkı

Özgün Alma telif hakkı ve özgün MIT lisansı korunur; ilgili bitişik üçüncü taraf bildirimleri geçerliliğini sürdürür. Özgün paketlenmiş varlıkların tümü burada yoktur ve tema kökenleri dağıtım için tamamen doğrulanmamıştır. Tori resmî Alma ürünü değildir; bağlantı veya onay anlamına gelmez. Bu depo üst projenin hizmetlerini veya sürüm yapılandırmalarını kullanma yetkisi vermez.

[Alma kaynak kökeni](docs/ALMA-APP-IMPORT.md) · [Kaynak manifestosu](docs/alma-import/summary.json) · [Özgün Tori marka varlıkları](docs/ALMA-BRAND-ASSETS.md) · [Tema bildirimleri](docs/theme-licenses/NOTICE.md) · [NOTICE](NOTICE) · [MIT lisansı](LICENSE)

Issue açmadan önce katkı ve güvenlik politikalarını okuyun. Kimlik bilgilerini, özel günlükleri veya kişisel verileri yayımlamayın.

[Katkı kılavuzu](CONTRIBUTING.md) · [Güvenlik politikası](SECURITY.md) · [GitHub Issues](https://github.com/torisKR/tori/issues)
