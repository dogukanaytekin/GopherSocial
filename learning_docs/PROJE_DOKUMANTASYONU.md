# TiagoProj — Go Backend Proje Dokümantasyonu

> Kurs takip edilerek geliştirilen bir sosyal medya API backend'i. Go, PostgreSQL, chi router kullanıyor.

---

## İçindekiler

1. [Proje Genel Bakış](#1-proje-genel-bakış)
2. [Dizin Yapısı](#2-dizin-yapısı)
3. [Mimari ve Katmanlar](#3-mimari-ve-katmanlar)
4. [Uygulama Akışı (main.go'dan Requeste)](#4-uygulama-akışı)
5. [Veritabanı Şeması](#5-veritabanı-şeması)
6. [API Endpointleri](#6-api-endpointleri)
7. [Katmanlar Arası Bağlantı](#7-katmanlar-arası-bağlantı)
8. [Paket Detayları](#8-paket-detayları)
9. [Best Practices — Neler Uygulandı?](#9-best-practices--neler-uygulandı)
10. [Eksikler ve İyileştirme Önerileri](#10-eksikler-ve-iyileştirme-önerileri)
11. [Geliştirme Ortamı](#11-geliştirme-ortamı)

---

## 1. Proje Genel Bakış

Bu proje basit bir **sosyal medya platformu backend'i**dir. Kullanıcılar post oluşturabilir, postları okuyabilir, silebilir ve postlara yorum yapabilir.

**Teknoloji Stack'i:**

| Araç | Versiyon | Kullanım Amacı |
|---|---|---|
| Go | 1.25 | Ana programlama dili |
| PostgreSQL | 16.3 | İlişkisel veritabanı |
| chi router | v5 | HTTP routing ve middleware |
| go-playground/validator | v10 | Input validasyonu |
| lib/pq | v1.10 | PostgreSQL driver |
| Air | - | Hot-reload (geliştirme) |
| golang-migrate | - | Veritabanı migration yönetimi |
| Docker Compose | - | Yerel PostgreSQL ortamı |

---

## 2. Dizin Yapısı

```
TiagoProj/
│
├── cmd/                          ← Uygulamanın giriş noktaları (main paketleri)
│   ├── api/                      ← HTTP API uygulaması
│   │   ├── main.go               ← Başlangıç noktası, bağımlılıkları birleştirir
│   │   ├── api.go                ← Router kurulumu, HTTP sunucu yapılandırması
│   │   ├── posts.go              ← Post HTTP handler'ları
│   │   ├── health.go             ← Health check endpoint'i
│   │   ├── json.go               ← JSON yardımcı fonksiyonları
│   │   └── errors.go             ← Hata response'ları
│   │
│   └── migrate/
│       └── migrations/           ← SQL migration dosyaları (sıralı)
│           ├── 000001_create_users.up.sql
│           ├── 000001_create_users.down.sql
│           ├── 000002_posts_create.up.sql
│           ├── 000003_alter_post_table.up.sql
│           ├── 000004_alter_posts_with_tags_updated.up.sql
│           └── 000005_add_comments.up.sql
│
├── internal/                     ← Dışarıya export edilmeyen iç paketler
│   ├── db/
│   │   └── db.go                 ← Veritabanı bağlantı havuzu
│   ├── env/
│   │   └── env.go                ← Çevre değişkeni okuma yardımcıları
│   ├── modal/                    ← Domain modelleri (struct'lar)
│   │   ├── users.go              ← User struct
│   │   ├── Post.go               ← Post struct
│   │   └── comments.go           ← Comment struct
│   └── store/                    ← Veri erişim katmanı (repository pattern)
│       ├── storage.go            ← Repository interface tanımları
│       ├── PostgresPostRepository.go
│       ├── PostgresUserRepository.go
│       └── PostgresCommentRepository.go
│
├── bin/                          ← Derlenen binary çıktısı
├── .air.toml                     ← Air hot-reload yapılandırması
├── .envrc                        ← Ortam değişkenleri (direnv)
├── docker-compose.yml            ← PostgreSQL container kurulumu
├── Makefile                      ← Kısayol komutlar (migrate vb.)
├── go.mod                        ← Go modül tanımı
└── go.sum                        ← Bağımlılık checksum'ları
```

### Neden bu yapı?

Go topluluğunun benimsediği **"Standard Go Project Layout"** anlayışını takip ediyor:

- `cmd/` → Birden fazla binary üretebilecek giriş noktaları (api, migrate araçları ayrı)
- `internal/` → Bu modülün dışından import edilemeyen kod (Go derleyici seviyesinde zorunlu)
- Repository pattern ile HTTP katmanı veritabanından habersiz

---

## 3. Mimari ve Katmanlar

```
┌──────────────────────────────────────────────────────────────┐
│                        HTTP İSTEĞİ                           │
└─────────────────────────┬────────────────────────────────────┘
                          │
                          ▼
┌──────────────────────────────────────────────────────────────┐
│                   MIDDLEWARE KATMANI                         │
│  RequestID → RealIP → Logger → Recoverer → Timeout(61s)      │
└─────────────────────────┬────────────────────────────────────┘
                          │
                          ▼
┌──────────────────────────────────────────────────────────────┐
│                    HANDLER KATMANI  (cmd/api/)               │
│                                                              │
│  posts.go          health.go         errors.go              │
│  ─────────         ─────────         ─────────              │
│  createPost        healthCheck       internalServerError     │
│  getPost                             badRequestResponse      │
│  deletePost                          notFoundResponse        │
│                                                              │
│  json.go — writeJson / readJSON / writeJSONError             │
└─────────────────────────┬────────────────────────────────────┘
                          │
                          │  store.Storage interface aracılığıyla
                          ▼
┌──────────────────────────────────────────────────────────────┐
│                  STORE / REPOSITORY KATMANI (internal/store/)│
│                                                              │
│  Storage struct                                              │
│  ├── Posts    PostRepository    (interface)                  │
│  ├── Users    UserRepository    (interface)                  │
│  └── Comments CommentRepository (interface)                  │
│                                                              │
│  Gerçek implementasyonlar:                                   │
│  PostgresPostRepository                                      │
│  PostgresUserRepository                                      │
│  PostgresCommentRepository                                   │
└─────────────────────────┬────────────────────────────────────┘
                          │
                          │  *sql.DB (bağlantı havuzu)
                          ▼
┌──────────────────────────────────────────────────────────────┐
│                  VERİTABANI KATMANI                          │
│                PostgreSQL 16.3                               │
│                                                              │
│  users  ←──── posts  ←──── comments                         │
└──────────────────────────────────────────────────────────────┘
```

---

## 4. Uygulama Akışı

### Başlangıç Akışı (main.go)

```
main()
  │
  ├─ 1. Konfigürasyon yükle (env package aracılığıyla)
  │      ADDR, DB_ADDR, DB_MAXOPENCONNS, DB_MAXIDLECONNS, ENV...
  │
  ├─ 2. Veritabanı bağlantı havuzu oluştur (internal/db)
  │      sql.DB → PostgreSQL
  │
  ├─ 3. Storage katmanı oluştur (internal/store)
  │      Storage{
  │        Posts:    &PostgresPostRepository{db},
  │        Users:    &PostgresUserRepository{db},
  │        Comments: &PostgresCommentRepository{db},
  │      }
  │
  ├─ 4. Application struct oluştur
  │      application{config, store}
  │
  └─ 5. HTTP sunucuyu başlat
         app.mount() → chi router + middleware
         http.ListenAndServe(":8080", router)
```

### HTTP İstek Akışı (örnek: GET /v1/posts/5)

```
İstek gelir: GET /v1/posts/5
  │
  ├─ chi router URL parametresini parse eder: postID = "5"
  │
  ├─ getPostHandler çalışır
  │    │
  │    ├─ chi.URLParam(r, "postID") → "5"
  │    ├─ strconv.ParseInt("5", 10, 64) → int64(5)
  │    │
  │    ├─ store.Posts.GetById(ctx, 5)
  │    │    └─ SQL: SELECT id, title, user_id, content, tags, created_at, updated_at
  │    │             FROM posts WHERE id = $1
  │    │
  │    ├─ store.Comments.GetByPostID(ctx, 5)
  │    │    └─ SQL: SELECT c.id, c.post_id, c.user_id, c.content, c.created_at,
  │    │                  u.username, u.id FROM comments c
  │    │             JOIN users u ON u.id = c.user_id
  │    │             WHERE c.post_id = $1 ORDER BY c.created_at DESC
  │    │
  │    ├─ post.Comments = comments (yorumları posta ekle)
  │    │
  │    └─ writeJson(w, 200, post) → JSON response
  │
  └─ Response: 200 OK + JSON body
```

---

## 5. Veritabanı Şeması

### Tablolar ve İlişkiler

```
┌─────────────────────┐
│       users         │
├─────────────────────┤
│ id         BIGSERIAL│◄──────────────────────┐
│ email      CITEXT   │                       │
│ username   CITEXT   │                       │
│ password   BYTEA    │                       │
│ created_at TIMESTAMP│                       │
└─────────────────────┘                       │
                                              │
┌─────────────────────┐                       │
│       posts         │                       │
├─────────────────────┤                       │
│ id         BIGSERIAL│◄──────────┐           │
│ user_id    BIGINT   │───────────┼───────────┘
│ title      TEXT     │           │       FK: posts.user_id → users.id
│ content    TEXT     │           │
│ tags       VARCHAR[]│           │
│ created_at TIMESTAMP│           │
│ updated_at TIMESTAMP│           │
└─────────────────────┘           │
                                  │
┌─────────────────────┐           │
│      comments       │           │
├─────────────────────┤           │
│ id         BIGSERIAL│           │
│ post_id    BIGINT   │───────────┘  FK: comments.post_id → posts.id
│ user_id    BIGINT   │──────────────FK: comments.user_id → users.id
│ content    TEXT     │
│ created_at TIMESTAMP│
└─────────────────────┘
```

### Migration Sırası

```
000001 → users tablosunu oluştur (citext extension ile)
000002 → posts tablosunu oluştur (temel hali)
000003 → posts.user_id için foreign key ekle
000004 → posts tablosuna tags[] ve updated_at sütunları ekle
000005 → comments tablosunu oluştur
```

Her migration'ın `.up.sql` (uygula) ve `.down.sql` (geri al) dosyaları var — bu **geriye dönük migration** best practice'idir.

---

## 6. API Endpointleri

**Base URL:** `http://localhost:8080`

| Method | Endpoint | Açıklama | Response |
|--------|----------|----------|----------|
| GET | `/v1/health` | Sunucu sağlık kontrolü | 200 + `{status, env, version}` |
| POST | `/v1/posts` | Yeni post oluştur | 201 + post nesnesi |
| GET | `/v1/posts/{postID}` | Tek post getir (yorumlarıyla) | 200 + post + comments |
| DELETE | `/v1/posts/{postID}` | Post sil | 204 No Content |

### POST /v1/posts — Request Body

```json
{
  "title": "Başlık",        // zorunlu, max 100 karakter
  "content": "İçerik...",   // zorunlu, max 1000 karakter
  "tags": ["go", "api"]     // isteğe bağlı
}
```

### GET /v1/posts/{postID} — Response

```json
{
  "id": 1,
  "title": "Başlık",
  "content": "İçerik...",
  "user_id": 1,
  "tags": ["go", "api"],
  "created_at": "2024-01-01T00:00:00Z",
  "updated_at": "2024-01-01T00:00:00Z",
  "comments": [
    {
      "id": 1,
      "post_id": "1",
      "user_id": 2,
      "content": "Yorum metni",
      "created_at": "2024-01-01T00:01:00Z",
      "user": {
        "id": 2,
        "username": "ahmet",
        "email": "ahmet@example.com",
        "created_at": "..."
      }
    }
  ]
}
```

---

## 7. Katmanlar Arası Bağlantı

### Interface Neden Kritik?

`internal/store/storage.go` dosyasındaki interface tanımı projenin iskeletidir:

```go
// Tanım: ne yapabileceğini söyler, nasıl yapacağını değil
type PostRepository interface {
    Create(ctx context.Context, post *modal.Post) error
    GetById(ctx context.Context, id int64) (*modal.Post, error)
    DeleteById(ctx context.Context, id int64) error
}

// Storage, tüm repository'leri bir arada tutar
type Storage struct {
    Posts    PostRepository
    Users    UserRepository
    Comments CommentRepository
}
```

**Faydası:** Handler'lar `store.Posts.GetById()` çağırır, ama bunun PostgreSQL mi, SQLite mi, yoksa mock mu olduğunu bilmez. Gelecekte test yazarken gerçek veritabanı yerine sahte (mock) implementasyon geçirebilirsin.

```
application.store.Posts  ──→  PostRepository (interface)
                                    ▲
                          PostgresPostRepository (implementasyon)
```

### Dependency Injection Akışı

```go
// main.go
db, _ := db.New(cfg.db.addr, ...)           // *sql.DB oluştur

store := store.NewStorage(db)               // db'yi repo'lara geç

app := &application{                        // store'u app'e geç
    config: cfg,
    store:  store,
}

// posts.go handler'ı
func (app *application) getPostHandler(...) {
    post, _ := app.store.Posts.GetById(...)  // app üzerinden ulaş
}
```

Bu kalıbın adı **Dependency Injection** — bağımlılıkları dışarıdan veriyorsun, içeride yaratmıyorsun.

---

## 8. Paket Detayları

### `cmd/api/json.go` — JSON Yardımcıları

```go
// Tüm başarılı yanıtlar buradan geçer
func writeJson(w http.ResponseWriter, status int, data any) error {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    return json.NewEncoder(w).Encode(data)
}

// Tüm gelen body'ler buradan parse edilir
// - MaxBytes(1MB): büyük request saldırılarını engeller
// - DisallowUnknownFields(): ekstra alanları reddeder
func readJSON(w http.ResponseWriter, r *http.Request, data any) error {
    maxBytes := 1_048_576
    r.Body = http.MaxBytesReader(w, r.Body, int64(maxBytes))
    decoder := json.NewDecoder(r.Body)
    decoder.DisallowUnknownFields()
    return decoder.Decode(data)
}
```

### `cmd/api/errors.go` — Standart Hata Yanıtları

Tüm hata yanıtları tek yerden yönetilir. HTTP status kodu + log birlikte:

```go
func (app *application) internalServerError(w http.ResponseWriter, r *http.Request, err error) {
    log.Printf("internal server error: %s path: %s error: %s", r.Method, r.URL.Path, err)
    writeJSONError(w, http.StatusInternalServerError, "the server encountered a problem")
}
```

### `internal/env/env.go` — Konfigürasyon Okuma

```go
// Çevre değişkeni yoksa fallback döner
func GetString(key, fallback string) string {
    val, ok := os.LookupEnv(key)
    if !ok { return fallback }
    return val
}

func GetInt(key string, fallback int) int {
    val, ok := os.LookupEnv(key)
    if !ok { return fallback }
    valAsInt, err := strconv.Atoi(val)
    if err != nil { return fallback }
    return valAsInt
}
```

### `internal/db/db.go` — Bağlantı Havuzu

```go
func New(addr string, maxOpenConns, maxIdleConns int, maxIdleTime string) (*sql.DB, error) {
    db, err := sql.Open("postgres", addr)
    
    db.SetMaxOpenConns(maxOpenConns)    // Aynı anda max açık bağlantı
    db.SetMaxIdleConns(maxIdleConns)    // Boşta bekleyen max bağlantı
    db.SetConnMaxIdleTime(duration)     // Boşta bağlantı ne kadar yaşar

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    db.PingContext(ctx)                 // Gerçekten bağlandı mı kontrol et
    
    return db, nil
}
```

**Neden bağlantı havuzu?** Her HTTP isteğinde yeni TCP bağlantısı açmak çok pahalı. Havuz sayesinde bağlantılar yeniden kullanılır.

---

## 9. Best Practices — Neler Uygulandı?

### ✅ Repository Pattern

Veri erişim kodu handler'lardan ayrılmış. Handler SQL bilmiyor, repository HTTP bilmiyor.

```
Handler → Interface → Repository → SQL
```

### ✅ Interface ile Bağımlılık Tersine Çevirme

`PostRepository` interface'i sayesinde handler kodu PostgreSQL'e bağımlı değil. Test veya farklı bir DB için implementasyonu değiştirmek yeterli.

### ✅ Dependency Injection

`application` struct'ı tüm bağımlılıkları constructor'dan alıyor. Global değişken yok.

### ✅ Context Kullanımı

Tüm veritabanı çağrıları `context.Context` alıyor. Bu, istek iptal edildiğinde veya timeout olduğunda DB sorgusunu da iptal etmeye olanak tanır.

### ✅ HTTP Timeout'ları

```go
ReadTimeout:  10 * time.Second,
WriteTimeout: 30 * time.Second,
IdleTimeout:  time.Minute,
```

Sonsuz bekleyen bağlantılar sunucuyu çökertebilir. Timeout'lar bunu önler.

### ✅ Middleware Stack

chi'nin standart middleware'leri kullanılmış:
- `RequestID` — Her isteğe benzersiz ID
- `RealIP` — Proxy arkasında gerçek IP
- `Logger` — Request log'u
- `Recoverer` — Panic'i yakalar, 500 döner, sunucu çökmez
- `Timeout` — 61 saniye request timeout

### ✅ MaxBytesReader

Gelen JSON body 1MB ile sınırlandırılmış. Büyük payload saldırılarına karşı koruma.

### ✅ Standart Hata Formatı

Tüm hatalar tek yerden (`errors.go`) yönetilir. İstemciye tutarlı JSON hata yanıtı gelir.

### ✅ Migration Yönetimi

Sıralı ve geri alınabilir migration'lar. Hem `up` hem `down` dosyası mevcut.

### ✅ Docker Compose ile Yerel DB

Geliştirici ortamı için PostgreSQL container'ı hazır. `docker compose up -d` ile başlat.

### ✅ Environment Variable ile Konfigürasyon

Hard-coded değer yok (DB şifresi dışında). Her ortam için farklı değerler `.envrc` veya sistem env ile verilir.

### ✅ internal/ Paketi

`internal/` dizini Go derleyicisi tarafından korunur. Bu modülün dışından import edilemez. İç implementasyonlar güvende.

---

## 10. Eksikler ve İyileştirme Önerileri

### Mevcut Sorunlar

| Sorun | Yer | Açıklama |
|-------|-----|----------|
| **Bug: Yanlış tablo** | `PostgresUserRepository.go:17` | `users` tablosu yerine `posts` tablosuna insert ediyor |
| **Hardcoded UserID** | `posts.go:35` | Her post `UserID = 1` ile oluşturuluyor — auth yok |
| **Tip uyumsuzluğu** | `modal/comments.go` | `Comment.PostID` `string` yerine `int64` olmalı |
| **Paket adı typo** | `internal/modal/` | `modal` değil `model` olmalıydı |
| **Eksik handler** | `posts.go` | `updatePostHandler` comment'te, implemente edilmemiş |

### Sıradaki Adımlar (Kurs Devam Ederse)

```
1. Authentication
   └─ JWT token ile kullanıcı girişi
   └─ Middleware ile korunan endpoint'ler
   └─ Hardcoded UserID = 1 kaldırılır

2. CRUD Tamamlama
   └─ PUT /v1/posts/{id} — post güncelleme
   └─ POST /v1/posts/{id}/comments — yorum ekleme

3. Pagination
   └─ GET /v1/posts?page=1&limit=20

4. Test Yazımı
   └─ Repository mock'ları (interface sayesinde kolay)
   └─ Handler testleri

5. Structured Logging
   └─ log/slog veya zap ile JSON log

6. Graceful Shutdown
   └─ SIGTERM/SIGINT sinyalinde açık bağlantıları kapat
```

---

## 11. Geliştirme Ortamı

### Kurulum

```bash
# 1. PostgreSQL başlat
docker compose up -d

# 2. Ortam değişkenlerini yükle (direnv kuruluysa)
direnv allow

# 3. Migration'ları uygula
make migrate-up

# 4. Geliştirme sunucusunu başlat (hot-reload)
air

# veya direkt derleyip çalıştır
go run ./cmd/api
```

### Makefile Komutları

```bash
make migrate-up          # Migration'ları uygula
make migrate-down        # Son migration'ı geri al
make migration name=xxx  # Yeni migration dosyası oluştur
```

### Bağlantı Bilgileri (docker-compose.yml)

```
Host:     localhost
Port:     5433
Database: social
User:     admin
Password: adminpassword
```

### Sunucu

```
URL:  http://localhost:8080
Port: :8080 (ADDR env değişkeniyle değiştirilebilir)
```

---

## Özet Şema

```
.envrc / ortam değişkenleri
        │
        ▼
    main.go
    ├── env.GetString/GetInt → config struct
    ├── db.New() → *sql.DB (bağlantı havuzu)
    ├── store.NewStorage(*sql.DB) → Storage{Posts, Users, Comments}
    └── application{config, store}
              │
              ▼
          api.go
          ├── chi.NewRouter()
          ├── Middleware zinciri
          └── Route tanımları → handler method'ları
                    │
                    ▼
              posts.go / health.go
              ├── readJSON → input parse + validate
              ├── app.store.Posts.XxxMethod() → repository
              │           │
              │           ▼
              │   PostgresPostRepository
              │   └── sql.DB.QueryRowContext(ctx, SQL, args...)
              │               │
              │               ▼
              │           PostgreSQL
              │
              └── writeJson → JSON response
```

---

*Bu döküman projenin mevcut haliyle (Mayıs 2026) hazırlanmıştır.*
