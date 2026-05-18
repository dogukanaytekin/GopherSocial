# İlişkili Veri: Gömmek vs ID Bırakmak

## 1. Üç farklı katmanı ayırt etmek

Bu konuyu anlamadan önce zihinde üç farklı şeyin birbirinden ayrı tutulması gerekir:

| Katman | Ne tutar |
|---|---|
| **DB tablosu** | Foreign key olarak sadece `user_id` (int) |
| **Go struct** | Hem `UserID int64` hem de `User User` field'ı tutabilir |
| **JSON response** | Struct'ın JSON serialize edilmiş hali — `json:"-"` ile gizlenmediği sürece struct'taki her şey buraya gelir |

Üç katman birbirinden farklı olmak zorunda değil ama farklı olabilir. Bu farkı yönetmek API tasarımının özüdür.

---

## 2. Bu projedeki durum

### DB tablosu (`000005_add_comments.up.sql`)

```sql
CREATE TABLE comments (
    id bigserial PRIMARY KEY,
    post_id bigserial NOT NULL,
    user_id bigserial NOT NULL,        -- foreign key, sadece sayı
    content TEXT NOT NULL,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);
```

DB'de `users` ve `comments` iki ayrı tablo. `comments.user_id` foreign key ile users tablosunu işaret ediyor. DB'de `comments` tablosunda **kullanıcı adı yoktur**, sadece `user_id` vardır. Bu **normalize** edilmiş klasik bir ilişkisel şema.

### Go struct (`internal/modal/comments.go`)

```go
type Comment struct {
    ID        int64  `json:"id"`
    PostID    string `json:"post_id"`
    UserID    int64  `json:"user_id"`
    Content   string `json:"content"`
    CreatedAt string `json:"created_at"`
    User      User   `json:"user"`   // ← DB'de YOK, struct'ta VAR
}
```

`User` field'ı DB'de bir kolon değil. Struct seviyesinde "comment ile birlikte kullanıcının kim olduğunu da taşımak istiyorum" diyen bir alan.

### Sorgu (`PostgresCommentRepository.GetByPostID`)

```sql
SELECT c.id, c.post_id, c.user_id, c.content, c.created_at, users.username, users.id
FROM comments c
JOIN users ON users.id = c.user_id
WHERE c.post_id = $1
```

`JOIN users` ile iki tabloyu birleştiriyoruz. Her dönen satırda artık hem comment kolonları hem de o commentin sahibi user'ın kolonları var. Sonra Go tarafında `Scan` ile bunları struct'a dağıtıyoruz:

```go
rows.Scan(&c.ID, &c.PostID, &c.UserID, &c.Content, &c.CreatedAt,
          &c.User.Username, &c.User.ID)
//        ↑                ↑
//   c.User struct'ı buradan dolduruluyor
```

`c.User` DB kolonundan değil, **JOIN sonucundan** hydrate ediliyor. Bu pattern'in adı "in-memory hydration" veya "object composition from joined query".

---

## 3. Neden Comment'te `User` gömüldü, Post'ta gömülmedi?

`Post` struct'ı:
```go
type Post struct {
    UserID int64 `json:"user_id"`
    // User field YOK
}
```

`GetById` sorgusu:
```sql
SELECT id, user_id, title, content, tags, created_at, updated_at, version
FROM posts
WHERE id = $1
```

`JOIN users` yok, sadece `user_id` çekiliyor. Yani Post'un yazarı kim, struct'ta bilinmiyor.

Bu **tutarsızlık** ya kasıtlı bir tasarım kararı ya da henüz yapılmamış bir iş. Comment için kullanıcı adı gerekliydi (yorumun altında "kim yazdı" göstermek için), Post için şu an gösterilmiyor.

---

## 4. Karar matrisi: Ne zaman gömerim, ne zaman ID bırakırım?

### Göm (JOIN yap + struct'a koy):

| Durum | Örnek |
|---|---|
| O veri olmadan response anlamsız | Comment'in yanında username şart |
| Her zaman lazım, ayrı istek atmak verimsiz | Post listesi + yazar adı |
| N+1 sorgu problemi var | 100 comment için 100 user sorgusu çekmeyelim |
| Veri küçük ve değişmez | username, kategori adı |

### ID bırak:

| Durum | Örnek |
|---|---|
| Veri çoğu zaman gereksiz | Profilde "post sayısı: 42" — postların kendisi lazım değil |
| Caller zaten o veriyi tutuyor | Kullanıcı kendi postlarını listeliyor, user_id zaten kendisi |
| Veri çok büyük | Post içinde tüm yorumlar dolu liste — sayfalama lazım, ayrı endpoint açılır |
| Veri ayrı bir endpoint'te zaten var | `/users/{id}` çağrılır, gerektiğinde ayrıca alınır |
| Performans hassas | Sıkı bir sorgu, JOIN maliyeti taşımaz |

---

## 5. N+1 sorgu problemi (somut örnek)

JOIN olmadan yapılırsa:

```go
// 1 sorgu
comments, _ := db.Query("SELECT * FROM comments WHERE post_id = $1", postID)

// N sorgu — her comment için ayrı user fetch
for _, c := range comments {
    user, _ := db.Query("SELECT * FROM users WHERE id = $1", c.UserID)
    c.User = user
}
```

10 comment varsa **11 sorgu** gider. 1000 comment varsa **1001 sorgu** gider. Her sorgu network round-trip, her round-trip latency. Bu pattern'e **N+1 problemi** denir, OR/M kullanılan projelerde en yaygın performans bug'ıdır.

JOIN ile aynı iş **1 sorguda** biter:

```sql
SELECT c.*, u.username
FROM comments c
JOIN users ON u.id = c.user_id
WHERE c.post_id = $1
```

100 comment olsa 10000 comment olsa fark etmez, hep tek sorgu.

---

## 6. Hidden field — `User` field'ını gizlemek

Bazen struct'ta tutuyoruz ama JSON'a koymak istemiyoruz. Bunun için `json:"-"` kullanılır:

```go
type User struct {
    ID       int64  `json:"id"`
    Username string `json:"username"`
    Email    string `json:"email"`
    Password int64  `json:"-"`     // JSON'a DAHİL EDİLMEZ
}
```

Projede `User.Password` zaten `json:"-"` ile gizli. Yani Comment'in içine User gömsek bile password response'a sızmaz.

Tersi de geçerli: bir field DB'de yok ama JSON'da olsun istiyorsan, struct'a ekler, `Scan` etmezsin, kod logic'inde doldurursun.

---

## 7. Best practice: katmanları net ayır

Büyük projelerde sık görülen pattern:

```
DB modeli (db.User)        →  DB'den birebir okunan, raw
Domain modeli (User)       →  iş mantığı, içinde method'lar olabilir
API DTO (UserResponse)     →  client'a dönen şekil, gizli alanlar yok
```

Bu projede tek bir struct (`modal.User`, `modal.Post`, `modal.Comment`) üç işi de yapıyor — küçük projelerde mantıklı, büyüdükçe ayırmak gerekir.

İşaretler:
- Aynı struct'ı bazı endpoint'lerde tam, bazılarında kırpılmış gönderiyorsan → ayrı DTO'ya geç
- DB ile API response arasında bambaşka alan isimleri varsa → ayır
- Password gibi alanları her seferinde `json:"-"` ile gizlemek riskliyse → ayrı DTO daha güvenli

---

## 8. Best practice özetler

1. **Struct'taki field DB'de olmak zorunda değil.** JOIN'lerle, hesaplamalarla, ayrı sorgularla doldurabilirsin. Sadece okunabilmesi için bir karşılık olması gerekir.

2. **DB normalize, API denormalize.** DB'de `users` ve `comments` ayrı tablodur (normalize). Response'da bunu birleştirip tek paket göndermek (denormalize) normaldir, beklenir.

3. **N+1'den kaç.** Listede ilişkili veri lazımsa JOIN, lazım değilse hiç çekme. Asla loop içinde tekil sorgu atma.

4. **`json:"-"` ile hassas alanları gizle.** Password, internal flag'ler gibi.

5. **Eşit görünmek için zorla yapma.** Comment'te User var diye Post'a da User koyman gerekmez. Her endpoint'in ihtiyacına göre karar verilir. Endpoint kullanıcı adını gösteriyorsa JOIN at, göstermiyorsa atma.

6. **API contract'i client ile konuş.** Frontend'in ne göstereceği belli olduğunda hangi alanların gömülü, hangilerinin sadece ID olarak gideceği netleşir. Tasarım kararı teknik değil, ürünseldir.

---

## 9. Bu projedeki Comment'te gömülü User akışının özeti

```
HTTP isteği:
    GET /v1/posts/1
        ↓
getPostHandler:
    post := app.getPostFromContext(ctx)         // middleware'den
    comments, _ := store.Comments.GetByPostID() // JOIN'li sorgu
    post.Comments = comments                    // posta yapıştır
    writeJson(post)                             // tek JSON döndür
        ↓
Response:
    {
      "id": 1,
      "title": "...",
      "comments": [
        {
          "id": 1,
          "content": "güzel post",
          "user_id": 42,
          "user": {                  ← JOIN'den geldi
            "id": 42,
            "username": "ali"
          }
        }
      ]
    }
```

Client tek istekte hem postu, hem yorumları, hem yorum sahiplerinin adlarını alıyor. DB'de üç tablo, response'ta tek nesne — bu apaçık denormalize edilmiş bir API shape'i. Doğru tasarımdır.
