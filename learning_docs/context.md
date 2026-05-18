# Go `context` Paketi — Derinlemesine Rehber

## 1. `context.Context` Nedir?

`context.Context` bir interface'dir:

```go
type Context interface {
    Deadline() (deadline time.Time, ok bool)
    Done() <-chan struct{}
    Err() error
    Value(key any) any
}
```

Dört metodu var:
- `Deadline()` — bu context'in ne zaman iptal edileceğini söyler
- `Done()` — context iptal edildiğinde kapanan bir channel
- `Err()` — iptal sebebini döner (`context.Canceled` veya `context.DeadlineExceeded`)
- `Value(key)` — context'e gömülmüş bir değeri anahtarıyla getirir

Bu rehberde ağırlıklı olarak `Value` üzerinde duracağız çünkü projede bu kullanılıyor. Deadline ve Done kısmı ayrı bir bölümde ele alınacak.

---

## 2. Her HTTP İsteğinin Bir Context'i Var

`net/http` paketi her gelen istek için bir context oluşturur ve bunu `*http.Request`'e bağlar. `r.Context()` çağrısıyla alınır:

```go
func (app *application) someHandler(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context()  // bu isteğe ait context
}
```

Bu context, istemci bağlantıyı keserse veya server timeout uygularsa otomatik olarak iptal edilir. `database/sql`, `net/http` client ve diğer standart kütüphaneler bu iptal sinyalini dinler — context iptal edildiğinde çalışan DB sorgusu da iptal edilir.

---

## 3. Context Neden Değiştirilemez (Immutable)?

`context.Context` immutable'dır. Bir context'e değer ekleyemezsin, sadece üzerine **yeni bir context türetirsin**:

```go
ctx := r.Context()             // orijinal context
ctx2 := context.WithValue(ctx, "post", post)  // yeni context, post eklenmiş
// ctx hâlâ değişmedi
```

`context.WithValue` çağrısı mevcut context'i mutate etmez. Eski context'i parent olarak alan yeni bir context nesnesi döndürür. Bu yeni context parent'ın tüm özelliklerini miras alır ve üstüne bir key-value çifti ekler.

Bu immutability kasıtlıdır: context goroutine'ler arasında paylaşılır. Mutate edilseydi data race oluşurdu.

---

## 4. `r.WithContext(ctx)` — Request Nasıl Güncellenir?

Context immutable olduğu için request de immutable olmak zorundadır. `r.WithContext(ctx)` mevcut `*http.Request`'i mutate etmez, aynı request'in shallow copy'sini döndürür, sadece context alanı değiştirilmiş olur:

```go
// posts.go satır 157-159
ctx = context.WithValue(ctx, "post", post)
next.ServeHTTP(w, r.WithContext(ctx))
```

Adım adım:
1. `context.WithValue(ctx, "post", post)` → post'u içeren yeni context
2. `r.WithContext(ctx)` → yeni context'e sahip yeni `*http.Request`
3. `next.ServeHTTP(w, r.WithContext(ctx))` → bir sonraki handler bu yeni request'i alır

Orijinal `r` değişmez. Bu, middleware'lerin birbirini etkilemeden bağımsız çalışabilmesini sağlar.

---

## 5. `getPostMiddleware` ve `getPostFromContext` — Projedeki Kullanım

### Middleware tarafı (posts.go satır 157):

```go
ctx = context.WithValue(ctx, "post", post)
next.ServeHTTP(w, r.WithContext(ctx))
```

`"post"` string anahtarıyla `*modal.Post` tipindeki post context'e gömüldü.

### Handler tarafı (posts.go satır 78-79):

```go
post := app.getPostFromContext(ctx)
```

```go
func (app *application) getPostFromContext(ctx context.Context) *modal.Post {
    return ctx.Value("post").(*modal.Post)
}
```

`ctx.Value("post")` çağrısı `any` (yani `interface{}`) döner. Go'nun type system'i bu aşamada tipi bilmez. `.(*modal.Post)` kısmı **type assertion** — "bu `any` değer aslında `*modal.Post` türünde, o şekilde al" der.

Eğer o key altında gerçekten `*modal.Post` yoksa (nil ya da başka bir tip), bu satır panic atar. Güvenli yazımı:

```go
func (app *application) getPostFromContext(ctx context.Context) (*modal.Post, bool) {
    post, ok := ctx.Value("post").(*modal.Post)
    return post, ok
}
```

`ok` false olursa type assertion başarısız olmuş demektir ve panic yerine kontrollü hata dönebilirsin. Projede middleware her zaman post'u koyduğu garantilendiğinden tek-değerli assertion kullanılmış.

---

## 6. Context Değer Zinciri (Value Chain)

Context'ler bir ağaç oluşturur. `WithValue` her çağrıldığında yeni bir node eklenir:

```
Background Context
    └── r.Context()  (net/http tarafından oluşturulan)
            └── WithValue("post", post)     ← getPostMiddleware ekliyor
                    └── WithValue("user", user)  ← gelecekte auth middleware ekleyecek
```

`ctx.Value("post")` çağrıldığında Go bu zinciri yukarı doğru tarar:
1. En son context'te "post" var mı? → varsa döndür
2. Yoksa parent context'te ara
3. Ta ki root'a ulaşana kadar

Bu yüzden her handler, zincirdeki tüm middleware'lerin eklediği değerlere erişebilir.

---

## 7. Context Key Sorunu — String Key'lerin Tehlikesi

Projede string key kullanılıyor:

```go
context.WithValue(ctx, "post", post)
ctx.Value("post")
```

Bu çalışır ama bir sorunu var: farklı paketler veya middleware'ler aynı string key'i kullanırsa birbirinin verisinin üzerine yazabilir ya da yanlış veriyi okuyabilir. `"post"` key'i iki ayrı pakette kullanılsa sadece sonuncusu görünür (zincirde en yakın olanı alınır) ve bu sessiz bir bug'a yol açar.

Go'nun resmi önerisi özel bir unexported tip kullanmaktır:

```go
type contextKey string

const postKey contextKey = "post"

context.WithValue(ctx, postKey, post)
ctx.Value(postKey)
```

`contextKey` tipi string ile aynı underlying type'a sahip olsa bile Go'nun type system'i onları farklı tip olarak görür. Başka bir paket `"post"` string'ini key olarak kullansa bile `contextKey("post")` ile çakışmaz çünkü tipler farklıdır. Bu küçük değişiklik key collision'larını tamamen ortadan kaldırır.

---

## 8. Context ve DB Sorguları — Projedeki Kullanım

`store.go`'daki tüm interface metodlarına bakın:

```go
type PostRepository interface {
    GetById(context.Context, int64) (*modal.Post, error)
    Create(context.Context, *modal.Post) error
    DeleteById(context.Context, int64) error
    UpdatePost(context.Context, *modal.Post) error
}
```

Her metod `context.Context` alıyor. Neden?

`database/sql` paketindeki `QueryRowContext`, `ExecContext` gibi metodlar context'i dinler. İstemci isteği iptal ederse (bağlantıyı keserse) ya da timeout dolduğunda:

1. `r.Context()` iptal sinyali alır
2. Bu sinyal `getPostMiddleware`'den `updatePostHandler`'a geçen context'e yayılır
3. DB query context'i dinlediği için sorgu da iptal edilir
4. DB bağlantısı gereksiz yere meşgul edilmez

Projede `middleware.Timeout(61 * time.Second)` bu mekanizmanın bir parçası: 61 saniye geçerse context'i iptal eder, açık DB sorguları otomatik kesilir.

Eski `Query`, `Exec` metodları context almaz — timeout ve cancellation çalışmaz. Bu yüzden context'li versiyonlar tercih edilmelidir.

---

## 9. `context.Background()` ve `context.TODO()`

Projede handler'lar dışında context oluşturulması gerektiğinde (test kodu, migration script'leri gibi) bu ikisi kullanılır:

```go
ctx := context.Background()  // boş, iptal edilemez, hiçbir değer yok
ctx := context.TODO()         // aynı şey, "buraya sonra context eklenecek" semantiği taşır
```

`Background()` root context'tir. `net/http`'nin her istek için oluşturduğu context, arka planda `Background()` üzerine kurulur.

---

## 10. Context'e Ne Koyulmalı, Ne Koyulmamalı?

**Koyulabilir:**
- Request-scoped veriler: authenticated user, fetched resource (post gibi), request ID, trace ID
- Middleware'den handler'a geçmesi gereken veriler

**Koyulmamalı:**
- Fonksiyon parametresi olarak geçilebilecek şeyler — context bir kaçış yolu değil
- Opsiyonel yapılandırma — bu configler struct'ta durmalı
- Tip güvenliği önemli olan herhangi bir şey — `ctx.Value` her zaman `any` döner, type assertion gerektirir

Kural şudur: eğer bir değer request'in var olmasıyla var oluyor ve request bitince anlamı kalmıyorsa context'e gider. Eğer fonksiyonun logic'i için gerçekten gerekli bir parametreyse, fonksiyon imzasına ekle.

---

## 11. Özet

| Kavram | Açıklama |
|---|---|
| `r.Context()` | Request'e ait context'i alır |
| `context.WithValue(ctx, key, val)` | Yeni değer içeren yeni context döndürür, orijinali değişmez |
| `r.WithContext(ctx)` | Güncellenmiş context'e sahip yeni `*http.Request` döndürür |
| `ctx.Value(key)` | Key'e karşılık gelen değeri döndürür, `any` tipinde |
| `.(*T)` type assertion | `any`'yi bilinen tipe dönüştürür, yanlış tipse panic atar |
| `ok` idiom | Güvenli type assertion, panic yerine bool döner |
| Context zinciri | `WithValue` çağrıları iç içe context ağacı oluşturur, `Value` zinciri yukarı tarar |
