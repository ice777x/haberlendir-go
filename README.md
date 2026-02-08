# Haberlendir Go

Haberlendir, RSS kaynaklarından haber içeriklerini kazıyan (scraping), PostgreSQL veritabanında depolayan ve bu veriler üzerinden hızlı arama sunan yüksek performanslı bir Go API servisidir.

## 🚀 Özellikler

- **Hızlı Kazıma:** Eşzamanlı (concurrency) çalışan worker'lar ile onlarca kaynaktan saniyeler içinde veri toplama.
- **Akıllı Filtreleme:** Tekrarlanan haberleri engelleme ve içerik temizleme.
- **Arama Motoru:** PostgreSQL ILIKE tabanlı başlık araması.
- **Docker Desteği:** Tek komutla tüm altyapıyı ayağa kaldırma.
- **Vintage Estetik:** (Frontend tarafında kullanılan tematik dil ile uyumlu dokümantasyon).

## 🛠️ Kurulum ve Çalıştırma

### Yerel Çalıştırma

Bağımlılıkları yükleyin:
```bash
go mod download
```

Uygulamayı başlatın:
```bash
go run cmd/api/main.go
```

### Docker ile Çalıştırma

Tüm sistemi (API + PostgreSQL) başlatmak için:
```bash
docker-compose up -d
```

## 📡 API Kullanımı

### Temel Endpointler

| Method | Endpoint | Açıklama |
| :--- | :--- | :--- |
| `GET` | `/` | Servis sağlık durumu |
| `GET` | `/api` | Kullanılabilir endpoint listesi |
| `GET` | `/api/news/search` | Haber arama ve listeleme |

### Haber Arama Parametreleri

`GET /api/news/search` endpoint'i şu parametreleri destekler:

- `q`: Arama yapılacak anahtar kelime (başlıkta arar).
- `limit`: Dönecek maksimum sonuç sayısı (varsayılan: 10).
- `skip`: Sayfalama için atlanacak kayıt sayısı (varsayılan: 0).

**Örnek Sorgu:**
```bash
curl -s "http://localhost:3000/api/news/search?q=ekonomi&limit=5"
```

## ⚙️ Yapılandırma (.env)

Uygulama davranışını değiştirmek için kök dizinde bir `.env` dosyası kullanabilirsiniz:

```env
SCRAPE_INTERVAL_SECONDS=60
SCRAPE_WORKERS=8
DB_URL=postgres://user:pass@localhost:5432/haberlendir
# ... diğer ayarlar
```

## 📄 Lisans

Bu proje MIT lisansı ile lisanslanmıştır.
