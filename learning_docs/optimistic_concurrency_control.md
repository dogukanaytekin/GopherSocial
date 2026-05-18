# Optimistic Concurrency Control — Post Update Üzerinden

## 1. Problem: Lost Update

Aynı kayıt üzerinde aynı anda iki kullanıcı işlem yaptığında, koruma olmadan ikincinin yazısı birincininkini sessizce silebilir. Buna **lost update** denir.

Naif bir update sorgusu düşün:

```sql
UPDATE posts SET title = 'yeni' WHERE id = 1
```

İki request paralel gelirse ikisi de geçer. Sonraki yazı önceki yazının üstüne yazar. Önceki kullanıcının değişikliği bir daha geri dönmemek üzere kaybolur, hata da dönmez — fark eden olmaz.

Optimistic Concurrency Control (OCC), bu sessiz kaybı yakalamak için kullanılır. Pattern şudur: her satıra bir `version` kolonu eklenir, update'te bu version koşulu eklenir, version her başarılı update'te bir artar.

---

## 2. Bu projedeki implementasyon

**`internal/modal/Post.go`** — `Version int64` field'ı eklendi.

**`cmd/migrate/migrations/000006_add_version_posts.up.sql`** — DB'ye kolon ekledi:
```sql
ALTER TABLE posts ADD COLUMN version INT DEFAULT 0;
```

**`internal/store/PostgresPostRepository.go`** — `UpdatePost` sorgusu:
```sql
UPDATE posts
SET title = $1, content = $2, updated_at = $3, version = version + 1
WHERE id = $4 AND version = $5
RETURNING version
```

Üç kritik parça:
- `WHERE id = $4 AND version = $5` — sadece elimizdeki version DB'dekiyle aynıysa yaz
- `version = version + 1` — başarılı update sonrası version'ı artır, sonraki yarışmacılar yakalansın
- `RETURNING version` — yeni version'ı response'a koyabilmek için Go tarafına geri al

`QueryRowContext` + `.Scan(&post.Version)` ile dönen version Go struct'a yazılıyor. Hiç satır eşleşmediyse `sql.ErrNoRows` döner, bu `ErrConflict`'e çevrilir; handler bunu 409 Conflict olarak istemciye iletir.

---

## 3. Senaryo: Ali ve Veli aynı anda PATCH atıyor

### Başlangıç durumu

```
posts tablosu:
┌────┬────────┬─────────┐
│ id │ title  │ version │
├────┼────────┼─────────┤
│ 1  │ "Eski" │ 3       │
└────┴────────┴─────────┘
```

İki kullanıcı aynı anda `PATCH /v1/posts/1` çağırıyor. Akış adım adım:

---

### T=0ms — Ali'nin isteği `getPostMiddleware`'e düşüyor

```go
post, _ := app.store.Posts.GetById(ctx, 1)
```

```sql
SELECT id, title, version FROM posts WHERE id = 1
```

DB döner: `id=1, title="Eski", version=3`

Ali'nin Go struct'ı:
```
ali_post = { ID: 1, Title: "Eski", Version: 3 }
```

Context'e konuldu, `updatePostHandler`'a geçti.

---

### T=1ms — Veli'nin isteği `getPostMiddleware`'e düşüyor

Aynı fresh `GetById` çalışıyor. DB hâlâ `version=3`.

Veli'nin Go struct'ı:
```
veli_post = { ID: 1, Title: "Eski", Version: 3 }
```

**Kritik:** İki ayrı goroutine, iki ayrı struct, ikisinin de elinde `Version: 3` var.

---

### T=2ms — Ali'nin handler'ı struct'ı değiştiriyor

```go
post.Title = "Ali'nin Başlığı"
// ali_post.Version hâlâ 3
```

---

### T=3ms — Veli'nin handler'ı struct'ı değiştiriyor

```go
post.Title = "Veli'nin Başlığı"
// veli_post.Version hâlâ 3
```

---

### T=4ms — Ali `UpdatePost`'u çağırıyor

```go
s.db.QueryRowContext(ctx, query, "Ali'nin Başlığı", content, updatedAt, 1, 3)
//                               $1                  $2       $3         $4 $5
```

DB'nin yaptığı:
1. `id=1 AND version=3` koşulu kontrol edilir → DB'de `version=3`, **eşleşti**
2. Satır güncellenir, `version = 3 + 1 = 4` olur
3. `RETURNING version` → `4` döner

DB'nin yeni hali:
```
┌────┬───────────────────┬─────────┐
│ id │ title             │ version │
├────┼───────────────────┼─────────┤
│ 1  │ "Ali'nin Başlığı" │ 4       │
└────┴───────────────────┴─────────┘
```

Ali'nin Go tarafı:
```go
.Scan(&post.Version)   // post.Version: 3 → 4
err = nil
```

Ali → `200 OK`, response: `{ "version": 4, ... }`

---

### T=5ms — Veli `UpdatePost`'u çağırıyor

```go
s.db.QueryRowContext(ctx, query, "Veli'nin Başlığı", content, updatedAt, 1, 3)
//                                                                       $4 $5=3
```

Veli'nin elinde hâlâ `Version: 3` var çünkü middleware'i T=1ms'de çalıştı, Ali'nin sonraki update'inden haberi yok.

DB'nin yaptığı:
1. `id=1 AND version=3` koşulu kontrol edilir
2. DB'de şu an `version=4` (Ali artırdı)
3. **3 ≠ 4 → koşul eşleşmedi → 0 satır güncellendi**
4. `RETURNING` ile dönecek satır yok → boş sonuç

Veli'nin Go tarafı:
```go
err := s.db.QueryRowContext(...).Scan(&post.Version)
// satır yok → err = sql.ErrNoRows
```

`UpdatePost` içinde:
```go
if errors.Is(err, sql.ErrNoRows) {
    return ErrConflict
}
```

Handler:
```go
case errors.Is(err, store.ErrConflict):
    app.conflictResponse(w, r, err)   // 409
```

Veli → `409 Conflict`, mesaj: "resource was modified by another request, please retry"

---

### Son DB durumu

```
┌────┬───────────────────┬─────────┐
│ id │ title             │ version │
├────┼───────────────────┼─────────┤
│ 1  │ "Ali'nin Başlığı" │ 4       │
└────┴───────────────────┴─────────┘
```

Veli'nin değişikliği **kaybolmadı, reddedildi**. Veli artık postu yeniden okuyup üstüne kendi değişikliğini uygulayıp tekrar deneyebilir.

---

## 4. Neden `WHERE version = $5` bu kadar kritik?

Bu koşul olmasaydı sorgu şöyle olurdu:

```sql
UPDATE posts SET title = 'Veli'nin Başlığı' WHERE id = 1
```

Veli, Ali'nin değişikliğini görmeden üstüne yazardı. Lost update gerçekleşirdi, kimse de fark etmezdi.

`version` koşulu aslında "ben bu kaydı okurken DB şu durumdaydı, hâlâ öyle mi?" sorusunu soruyor. Değilse update'i reddediyor.

---

## 5. `version = version + 1` neden gerekli?

Bu artış, **sonraki yarışmacıyı yakalayan işarettir**. Ali update yaptıktan sonra DB'de version 4 olur. Veli `version=3` ile geldiğinde artık eşleşmez. Eğer artırmasaydık, version sürekli 3 kalırdı ve Veli'nin update'i de geçerdi — koruma çalışmaz.

---

## 6. `RETURNING version` ve `Scan` ne için?

İki sebepten dolayı:

1. **Response tutarlılığı** — başarılı update sonrası DB'de version artmış olur. Bunu Go struct'a yazmadan response döndürürsek client'a stale version gönderirdik. Bu projede client şu an version göndermediği için kritik değil ama response'un DB ile tutarlı olması için önemli.

2. **Client-side OCC pattern'i** — eğer client elinde version tutup `If-Match: 4` gibi header'larla update isteseydi, fresh version'ı response'da almak zorunludur. Bu mimari ileride eklenirse zaten hazır olur.

---

## 7. Bu pattern neden çalışır? Isolation level ve row lock

OCC'nin işe yaramasının altında yatan iki garanti var:
1. UPDATE statement'ının atomikliği
2. DB'nin transaction isolation davranışı

### PostgreSQL'in default isolation level'ı: Read Committed

SQL standardında 4 izolasyon seviyesi vardır:

| Seviye | Davranış |
|---|---|
| Read Uncommitted | Diğer transaction'ların commit etmediği veriyi okuyabilir (Postgres bunu desteklemez) |
| **Read Committed** | **Postgres default** — sadece commit edilmiş veri görünür |
| Repeatable Read | Aynı satırı transaction içinde tekrar okuduğunda hep aynı görür |
| Serializable | Sanki transaction'lar sırayla çalışmış gibi davranır |

Bu projede özel bir ayar yapılmadığı için Postgres **Read Committed** modunda çalışıyor. Bu OCC için yeterli.

### Senaryoda fiilen ne oluyor — row lock

Ali'nin ve Veli'nin UPDATE'leri neredeyse aynı anda DB'ye düştüğünde Postgres şunu yapıyor:

```
T=4ms — Ali'nin UPDATE'i:
    Postgres satır 1 üzerinde ROW LOCK alıyor
    WHERE id=1 AND version=3 → eşleşti
    version 3 → 4 yapıldı
    RETURNING version → 4
    (henüz commit yok, lock duruyor)

T=5ms — Veli'nin UPDATE'i:
    Postgres aynı satıra ROW LOCK almaya çalışıyor
    Ali henüz commit etmedi → Veli BEKLİYOR
    (Read Committed altında okuma engellenmez ama UPDATE bekler)

T=6ms — Ali commit ediyor:
    Lock serbest kaldı
    DB'de satır artık: version=4, kalıcı

T=7ms — Veli'nin UPDATE'i kilidi alıyor:
    Postgres satırı YENİDEN OKUYOR — bu kritik
    Şimdi gerçek değer: version=4
    WHERE version=3 → eşleşmedi
    0 satır güncellendi
    RETURNING → boş sonuç
    Veli'ye sql.ErrNoRows döndü
```

### `database/sql`'in transaction modeli

`s.db.ExecContext` veya `s.db.QueryRowContext` çağrıları **otomatik olarak kendi transaction'larında** çalışır (auto-commit). Yani her UPDATE statement'ı tek başına bir transaction. Aynı `*sql.DB` ile farklı goroutine'lerden gelen sorgular farklı transaction'lar olarak işlenir.

Bu yüzden Ali'nin transaction'ı ile Veli'nin transaction'ı tamamen ayrı. Aralarındaki tek bağ DB'nin satır üzerine koyduğu kilit.

### Kritik noktalar

1. **UPDATE atomic** — `WHERE` evaluation'ı ve gerçek yazma aynı kilitli anın içinde. Aralarına başka bir transaction giremez.

2. **Row lock otomatik** — Postgres'te `UPDATE` çalıştırdığında ilgili satırlara `FOR NO KEY UPDATE` türü kilit otomatik alınır. Sen `FOR UPDATE` yazmana gerek yok.

3. **Read Committed yeter** — daha güçlü izolasyona ihtiyaç yok. Read Committed altında UPDATE satırı görmeden önce o satırın güncel commit'li halini görür. WHERE evaluation güncel veriyle yapılır.

4. **Daha güçlüsü kullansak ne olurdu?** — `Repeatable Read` veya `Serializable` altında Veli'nin UPDATE'i 0 satır güncellemek yerine `"could not serialize access due to concurrent update"` exception'ı fırlatırdı. OCC için bu istenmeyen bir karmaşa, Read Committed daha temiz çalışıyor.

5. **`WHERE version=$5` olmasaydı?** — Veli'nin UPDATE'i kilidi aldıktan sonra koşulsuz çalışırdı, Ali'nin değişikliğinin üstüne yazardı. Lost update gerçekleşirdi. Row lock kilit alıyor ama içeride **hangi koşulla yazacağı** sana bağlı — version koşulu olmadan kilit hiçbir işe yaramaz.

### TL;DR

OCC çalışıyor çünkü:
- Ali commit etmeden Veli'nin UPDATE'i o satıra dokunamıyor (row lock)
- Ali commit edince Veli'nin UPDATE'i güncel veriyi yeniden okuyor (Read Committed)
- `WHERE version=$5` koşulu güncel veriyle değerlendiriliyor (UPDATE atomicity)
- Eşleşmezse 0 satır → `sql.ErrNoRows` → biz `ErrConflict` döndürüyoruz

Bu zincirin herhangi bir halkası kırılsa OCC çalışmazdı. Postgres'in default davranışı bu zinciri kuruyor, bu yüzden ekstra konfigürasyona ihtiyaç yok.

---

## 8. Pessimistic vs Optimistic — neden bu seçim?

**Pessimistic locking** (alternatif): update öncesi satırı `SELECT ... FOR UPDATE` ile kilitlersin, diğer transaction'lar bekler. Çakışma olmaz ama:
- Lock süresi boyunca diğer istekler kuyrukta bekler
- Deadlock riski var
- Throughput düşer

**Optimistic locking** (bu proje): kilit yok, çakışma olur olmaz fark edilir. Çakışma nadirse çok daha yüksek throughput sağlar. Çakışma olduğunda client `409` alır, retry eder. Web/CRUD uygulamalarında çakışma nadirdir, OCC neredeyse her zaman daha uygundur.

---

## 9. Pattern'in HTTP karşılığı

| Durum | HTTP status | Anlam |
|---|---|---|
| Update başarılı | `200 OK` | Versiyon arttı, yeni version response'da |
| Kayıt yok | `404 Not Found` | `id` ile post bulunamadı |
| Versiyon eşleşmedi | `409 Conflict` | Başkası güncelledi, retry et |
| Validation hatası | `400 Bad Request` | Payload geçersiz |

`409 Conflict` semantiği önemli — `404` yanlış mesaj verir (kayıt var, sadece değişmiş). Bu projede `ErrConflict` ayrı bir hata olarak tanımlı, handler 409'a çeviriyor.
