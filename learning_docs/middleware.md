# Go Middleware — Derinlemesine Rehber

## 1. Temel: `http.Handler` Interface'i

Go'da her şey bu interface üzerine kurulu:

```go
type Handler interface {
    ServeHTTP(ResponseWriter, *Request)
}
```

Bir handler, HTTP isteğini alıp cevabı yazan herhangi bir şeydir. `ServeHTTP` metoduna sahip olan her tip bu interface'i karşılar.

Go aynı zamanda `http.HandlerFunc` adında bir type adapter sağlar:

```go
type HandlerFunc func(ResponseWriter, *Request)

func (f HandlerFunc) ServeHTTP(w ResponseWriter, r *Request) {
    f(w, r)
}
```

Yani `func(w http.ResponseWriter, r *http.Request)` imzasına sahip herhangi bir fonksiyon, `http.HandlerFunc(...)` ile `http.Handler`'a dönüştürülebilir. Bu dönüşüm projede middleware yazarken aktif olarak kullanılıyor.

---

## 2. Middleware Nedir?

Middleware, bir `http.Handler` alıp başka bir `http.Handler` döndüren fonksiyondur:

```go
func someMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // isteği işlemeden ÖNCE çalışan kod
        next.ServeHTTP(w, r)
        // isteği işledikten SONRA çalışan kod
    })
}
```

`next` parametresi, zincirdeki bir sonraki handler'dır. `next.ServeHTTP(w, r)` çağrıldığında kontrol ona geçer. Çağrılmazsa istek orada durur — bu authentication middleware'lerinde kasıtlı olarak kullanılır.

---

## 3. Projenizdeki Global Middleware'ler

`api.go` satır 33-38:

```go
r.Use(middleware.RequestID)
r.Use(middleware.RealIP)
r.Use(middleware.Logger)
r.Use(middleware.Recoverer)
r.Use(middleware.Timeout(61 * time.Second))
```

`r.Use(...)` ile eklenen middleware'ler o router'a gelen **tüm istekler** için çalışır. Chi bunları bir zincir (chain) olarak tutar. İstek geldiğinde sıraya göre her middleware çalışır, en sonda asıl handler çalışır.

### Zincir nasıl görünür?

```
HTTP Request
    ↓
RequestID   → request'e benzersiz bir ID atar (X-Request-Id header)
    ↓
RealIP      → proxy arkasındaysa gerçek client IP'yi yazar
    ↓
Logger      → method, path, status, süre loglar
    ↓
Recoverer   → handler panic atarsa 500 döner, server çökmez
    ↓
Timeout     → 61 saniyeyi geçen istekleri keser
    ↓
Asıl Handler (createPostHandler, getPostHandler, vb.)
    ↓
HTTP Response (zincir tersine döner, her middleware kendi sonrasını çalıştırır)
```

Cevap dönerken zincir tersine işler — `Logger` handler bittikten sonra status code'u ve süreyi loglayabilir çünkü `next.ServeHTTP(w, r)` çağrısından sonrasına kod yazabilirsiniz.

### `Recoverer` nasıl çalışır? (iç mekanizma)

```go
func Recoverer(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        defer func() {
            if rvr := recover(); rvr != nil {
                // 500 yaz
                http.Error(w, http.StatusText(http.StatusInternalServerError), 500)
            }
        }()
        next.ServeHTTP(w, r) // handler buradan panic atsa bile defer kurtarır
    })
}
```

`defer` + `recover()` kombinasyonu Go'da panic'ten dönmenin standart yoludur. Bu middleware olmasa herhangi bir handler'da oluşan bir panic tüm server process'ini çökertir.

---

## 4. Route-Scoped Middleware: `getPostMiddleware`

`api.go` satır 44-49:

```go
r.Route("/{postID}", func(r chi.Router) {
    r.Use(app.getPostMiddleware)   // sadece bu sub-router için
    r.Get("/", app.getPostHandler)
    r.Delete("/", app.deletePostHandler)
    r.Patch("/", app.updatePostHandler)
})
```

`getPostMiddleware` yalnızca `/{postID}` altındaki route'lara uygulanır. `/posts/` veya `/health` rotaları için çalışmaz. Bu, middleware'i sadece ihtiyaç duyulan yerde kullanmanın doğru yoludur — gereksiz DB sorgusu çalışmaz.

### `getPostMiddleware` implementasyonu

`posts.go` satır 135-161:

```go
func (app *application) getPostMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        ctx := r.Context()

        // 1. URL parametresini al
        idParam := chi.URLParam(r, "postID")

        // 2. String'i int64'e çevir
        id, err := strconv.ParseInt(idParam, 10, 64)
        if err != nil {
            app.internalServerError(w, r, err)
            return  // next.ServeHTTP çağrılmıyor → zincir burada kesildi
        }

        // 3. Veritabanından postu çek
        post, err := app.store.Posts.GetById(ctx, id)
        if err != nil {
            switch {
            case errors.Is(err, store.ErrNotFound):
                app.notFoundResponse(w, r, err)
            default:
                app.internalServerError(w, r, err)
            }
            return  // yine zincir kesildi
        }

        // 4. Postu context'e göm, isteği güncelle
        ctx = context.WithValue(ctx, "post", post)
        next.ServeHTTP(w, r.WithContext(ctx))
        //                  ↑
        //   next'e güncellenmiş context'li request gönderiliyor
    })
}
```

**Kritik nokta:** Her hata durumunda `return` var ve `next.ServeHTTP` çağrılmıyor. Post bulunamazsa asıl handler hiç çalışmaz. Bu middleware'in "guard" görevi gördüğü anlamına gelir — geçer ya da keser.

Başarı durumunda ise post context'e yerleştirilir ve `next.ServeHTTP(w, r.WithContext(ctx))` ile zincir devam eder.

---

## 5. Middleware'de Erken Dönüş (Early Return)

Bu pattern authentication middleware'inin temelidir. Henüz projede yazılmamış ama mantık tamamen aynı:

```go
func (app *application) authMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        token := r.Header.Get("Authorization")
        if token == "" {
            writeJSONError(w, http.StatusUnauthorized, "missing token")
            return  // next çağrılmıyor, handler çalışmıyor
        }

        user, err := app.store.Users.GetByToken(r.Context(), token)
        if err != nil {
            writeJSONError(w, http.StatusUnauthorized, "invalid token")
            return
        }

        ctx := context.WithValue(r.Context(), "user", user)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

`next` çağrılmadığı sürece handler'a ulaşılmaz. Middleware hem kapı bekçisidir hem de veri taşıyıcısıdır.

---

## 6. Middleware'in İmzası — Neden Hep Aynı?

Chi'nin `r.Use()` metodu şu tip fonksiyonu bekler:

```go
func(http.Handler) http.Handler
```

Bu, Go'da middleware'in standart imzasıdır. `net/http`'nin kendisi de bunu tanır. Kendi middleware'ini yazmak için bu imzaya uymak yeterli.

`app.getPostMiddleware` bir metod olduğu için imzası şöyle görünür:

```go
func (app *application) getPostMiddleware(next http.Handler) http.Handler
```

Chi, `r.Use(app.getPostMiddleware)` dediğinde bu metodu `func(http.Handler) http.Handler` olarak ele alır — method receiver Go'nun method value mekanizmasıyla otomatik bind edilir.

---

## 7. Middleware'de `before` ve `after` Kodu

```go
func timingMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()          // BEFORE: handler çalışmadan önce

        next.ServeHTTP(w, r)         // asıl handler çalışır

        elapsed := time.Since(start) // AFTER: handler bittikten sonra
        log.Printf("request took %v", elapsed)
    })
}
```

Chi'nin `middleware.Logger`'ı tam olarak böyle çalışır. `next.ServeHTTP` döndükten sonra response status'unu ve süreyi loglayabilmek için `next` çağrısından sonrasına kod yazar.

---

## 8. Middleware Zincirinin Çalışma Sırası (Önemli)

```go
r.Use(A)
r.Use(B)
r.Use(C)
r.Get("/foo", handler)
```

İstek geldiğinde çalışma sırası:

```
A.before → B.before → C.before → handler → C.after → B.after → A.after
```

`r.Use` sırası önemlidir. `Logger`'ı `Recoverer`'dan önce eklerseniz, handler panic attığında logger önce çalışır ve recovery öncesinde log yazmaya çalışır — bu istenmeyen davranışa yol açabilir. Projede `Logger` → `Recoverer` sırası bu yüzden doğrudur.

---

## 9. Özet: Middleware Yazma Kuralları

1. `func(next http.Handler) http.Handler` imzasına uymak zorundasın.
2. Her zaman bir `http.HandlerFunc` döndürürsün.
3. Hata varsa `return` yap, `next` çağırma.
4. Context'e veri ekleyeceksen `r.WithContext(ctx)` ile güncellenmiş request'i geç.
5. "Before" kodu `next.ServeHTTP`'den önce, "after" kodu sonra yazılır.
6. `r.Use()` sırası execution sırasını belirler — düşünerek sırala.
