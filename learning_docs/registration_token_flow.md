# Kayıt (Registration) Token Akışı

## Bu Token JWT'den Ne Farklı?

JWT (JSON Web Token), kimliği **doğrulanmış** bir kullanıcının her istekte taşıdığı, sunucunun imzaladığı fakat veritabanında saklamadığı bir token'dır. Stateless'tır — sunucu token'ı "bilmez", sadece imzasını doğrular.

Burada bahsedilen token çok farklı bir amaca hizmet eder:

| | JWT (Auth Token) | Registration Token |
|---|---|---|
| **Amacı** | Her istekte kimlik kanıtlamak | Hesabı bir kez aktive etmek |
| **DB'de saklanır mı?** | Hayır (stateless) | Evet, user ile 1-to-1 |
| **Ömrü** | Kısa (15dk - 1 saat) | Orta (24-72 saat) |
| **Kullanım sayısı** | Her istekte | Tek seferlik, kullanılınca silinir |
| **Kim üretir?** | Sunucu, login sonrası | Sunucu, register sonrası |
| **Nasıl iletilir?** | Response body → client saklar | Email ile kullanıcıya gönderilir |

Kısaca: Registration token, "Bu email adresi gerçekten sana ait mi?" sorusunu cevaplar. JWT ise "Sen kimsin?" sorusunu cevaplar.

---

## Akış (Flow)

```
1. Kullanıcı POST /v1/auth/register { username, email, password }
        │
        ▼
2. Sunucu:
   - User kaydını oluşturur (is_active = false)
   - Rastgele token üretir (crypto/rand, 26 karakter)
   - Token'ı hash'leyerek DB'ye kaydeder (user ile 1-to-1)
   - Token'ı email ile kullanıcıya gönderir
        │
        ▼
3. Kullanıcıya 201 döner: { "message": "check your email" }
   (token response'a yazılmaz, sadece email'e gider)
        │
        ▼
4. Kullanıcı emailindeki linke tıklar:
   PUT /v1/users/activate/{token}
        │
        ▼
5. Sunucu:
   - Token'ı hash'ler, DB'de arar
   - Süresi dolmuş mu kontrol eder
   - User'ı is_active = true yapar
   - Token kaydını siler
        │
        ▼
6. 204 No Content → hesap aktif, artık login olabilir
```

---

## Neden Token DB'de Hash'lenerek Saklanır?

Düz token saklanırsa DB ele geçirildiğinde saldırgan tüm aktivasyon linkleri ele geçirmiş olur. Token SHA-256 ile hash'lenerek saklanır. Kullanıcıya gönderilen token ise ham haliyle — tıpkı password mantığında olduğu gibi.

```
Kullanıcıya gönderilen : "abc123xyz..."          (ham token, sadece emailde)
DB'de saklanan        : sha256("abc123xyz...") → "3f7a9b..."
```

Aktivasyon isteği gelince: gelen token hash'lenir → DB'deki hash ile karşılaştırılır.

---

## DB Tasarımı

### Mevcut `users` tablosuna ekleme

```sql
ALTER TABLE users ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT FALSE;
```

Kullanıcı kayıt olduğunda `is_active = false`, aktive edince `true` olur.

### Yeni `user_invitations` tablosu

```sql
CREATE TABLE IF NOT EXISTS user_invitations (
    token     BYTEA     PRIMARY KEY,           -- sha256 hash
    user_id   BIGINT    NOT NULL UNIQUE,        -- 1-to-1 zorunluluğu UNIQUE ile
    expiry    TIMESTAMP NOT NULL,
    CONSTRAINT fk_user FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE CASCADE
);
```

**Neden `UNIQUE` user_id?**
Her kullanıcının en fazla bir aktif token'ı olmasını garanti eder. Yeni token üretilmek istenirse önce eskisi silinir.

**Neden `ON DELETE CASCADE`?**
User silinince token da otomatik silinir, orphan kayıt kalmaz.

**Neden `BYTEA`?**
SHA-256 çıktısı binary veridir. `TEXT` olarak saklayabilirsiniz ama `BYTEA` daha doğru bir tiptir.

### İlişki Diyagramı

```
┌─────────────────────┐         ┌────────────────────────┐
│       users         │         │    user_invitations     │
├─────────────────────┤         ├────────────────────────┤
│ id         BIGSERIAL│◄────────│ user_id    BIGINT UNIQUE│
│ username   TEXT     │  1-to-1 │ token      BYTEA PK    │
│ email      TEXT     │         │ expiry     TIMESTAMP   │
│ password   BYTEA    │         └────────────────────────┘
│ is_active  BOOLEAN  │
│ created_at TIMESTAMP│
└─────────────────────┘
```

---

## Endpoint Tasarımı

| Method | Path | Açıklama |
|--------|------|----------|
| `POST` | `/v1/auth/register` | Kullanıcı kaydı + token üretimi |
| `PUT` | `/v1/users/activate/{token}` | Token ile hesap aktivasyonu |

### POST /v1/auth/register

**Request:**
```json
{
  "username": "ali",
  "email": "ali@example.com",
  "password": "secret123"
}
```

**Response (201):**
```json
{
  "data": {
    "message": "please check your email to activate your account"
  }
}
```

Token response'a **yazılmaz**. Sadece email ile gider.

### PUT /v1/users/activate/{token}

Token URL'de ham haliyle gelir.  
Sunucu: `sha256(token)` → DB'de arar → aktive eder → token kaydını siler.

**Response:** `204 No Content`

---

## Kodda Token Üretimi (Go)

```go
import (
    "crypto/rand"
    "crypto/sha256"
    "encoding/base32"
)

// 16 byte random → base32 encode → 26 karakter token
func generateToken() (plaintext string, hash []byte, err error) {
    b := make([]byte, 16)
    if _, err = rand.Read(b); err != nil {
        return
    }
    plaintext = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
    h := sha256.Sum256([]byte(plaintext))
    hash = h[:]
    return
}
```

`crypto/rand` kullanılır — `math/rand` güvenlik açığı oluşturur.

---

## Register Handler'ın Tamamlanmış Hali (Taslak)

```go
func (app *application) registerUserHandler(w http.ResponseWriter, r *http.Request) {
    // 1. payload oku & validate et
    // 2. user oluştur (is_active = false)
    // 3. password hash'le
    // 4. user'ı DB'ye kaydet (store.Users.Create)
    // 5. token üret (plaintext + hash)
    // 6. token'ı DB'ye kaydet (store.Users.CreateAndInvite)
    // 7. email gönder (plaintext token ile)  ← ileriki aşamada
    // 8. 201 dön
}
```

Şu an `registerUserHandler`'da adım 4, 5, 6, 7 eksik — handler `Password.Set` sonrasında response dönmeden bitiyor.

---

## Özet

```
Register → user (is_active=false) + token (DB'de hash, emailde ham)
                                          │
                              Kullanıcı emaile tıklar
                                          │
                              PUT /activate/{token}
                                          │
                              is_active=true, token silinir
                                          │
                              Artık login olabilir (JWT ile)
```

Bu akış "invitation-based registration" veya "email verification" olarak da geçer. Sonraki aşamada JWT ile login akışı bu `is_active` kontrolüne dayanacak.
