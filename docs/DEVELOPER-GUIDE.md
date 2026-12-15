# Panduan Developer WifiMon

Panduan ini untuk dua pembaca: programmer yang baru membuka kode WifiMon, dan siapa pun yang sudah kenal
**Laravel (PHP)** dan ingin belajar **Laravel for Go** lewat aplikasi nyata. Semua contoh kode diambil dari
repo ini (kadang dipotong; `...` = baris dihilangkan).

Dokumen lain: [ARCHITECTURE.md](ARCHITECTURE.md) (gambaran komponen), [MODEM-DRIVER.md](MODEM-DRIVER.md)
(protokol modem), [OPERATIONS.md](OPERATIONS.md) (layanan & deploy), [TESTING.md](TESTING.md).

Daftar isi:

1. [Anatomi proyek (dibanding Laravel PHP)](#1-anatomi-proyek)
2. [Siklus hidup request: menelusuri override Jadwal](#2-siklus-hidup-request-override-jadwal)
3. [Sisi latar belakang: agent, tick, driver modem, DNS logger](#3-sisi-latar-belakang)
4. [Lapisan data: migrasi, model, query](#4-lapisan-data)
5. [Resep: menambah sesuatu](#5-resep)
6. [Konvensi](#6-konvensi)
7. [Glosarium & tautan dokumentasi](#7-glosarium--tautan)

---

## 1. Anatomi proyek

Laravel for Go meniru struktur Laravel, tetapi semuanya **kode Go biasa yang dikompilasi jadi satu exe**:
tidak ada container ajaib, facade, atau autoload. Setiap hal didaftarkan secara eksplisit di
`bootstrap/app.go`.

| Folder / file | Isi | Padanan di Laravel PHP |
|---|---|---|
| `main.go` | `laravel.Run(bootstrap.Options())` — titik masuk untuk web, CLI, dan agent | `public/index.php` + `artisan` |
| `bootstrap/app.go` | Mendaftarkan routes, middleware, views, migrasi, command, tick, services | `bootstrap/app.php` + service provider |
| `routes/web.go` | Peta URL → handler | `routes/web.php` |
| `handlers/<resource>/` | Satu paket per resource, fungsi `Index/Show/Store/Update/Destroy` | `app/Http/Controllers/*Controller.php` |
| `models/` | Struct model + helper tampilan | `app/Models` |
| `actions/` | Logika domain WifiMon (jadwal, poll modem, kontrol, DNS) | `app/Actions` / service class |
| `services/` | Objek bersama per proses (setelan .env, antrean modem, buffer DNS) | binding di service container |
| `commands/` | Command CLI + `Ticks` (pekerjaan periodik agent) | `app/Console/Commands` + scheduler |
| `database/migrations/` | Migrasi sebagai fungsi Go, didaftar urut di `migrations.go` | `database/migrations` |
| `resources/views/` | Template `html/template` (`layout.html` + folder per halaman) | Blade di `resources/views` |
| `resources/js/app.ts` | htmx + Chart.js, dibangun Vite | sama (Vite) |
| `support/router/` | Driver modem Huawei, `Guard`, `Queue`, `Fake` | — (kode khusus aplikasi) |
| `support/dnslog/` | Server DNS penerus yang mencatat query | — |
| `tests/feature/` | Tes HTTP & komponen | `tests/Feature` |
| `.env` | Konfigurasi | sama |

Titik masuknya sangat pendek:

```go
// main.go
func main() {
	laravel.Run(bootstrap.Options())
}
```

Dan semua "service provider" ada di satu struct:

```go
// bootstrap/app.go
func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{Web: routes.Web, API: routes.API, Channels: routes.Channels, Health: "/up"},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(web.MiddlewareFunc(sharePath))
			...
		},
		Views:      resources.Views,
		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Commands:   commands.All,
		Ticks:      commands.Ticks,
		Services:   laravel.BuildServices(services.New),
		...
	}
}
```

Perbedaan penting dengan PHP:

- **Satu proses, banyak request.** PHP membangun aplikasi ulang tiap request; di Go proses hidup terus.
  Karena itu objek seperti antrean modem (`router.Queue`) cukup dibuat sekali di `services.New` dan
  aman dipakai bersama (dilindungi mutex).
- **Context ada di mana-mana.** Hampir semua fungsi menerima `ctx context.Context`. Request
  (`*web.Request`) juga sebuah context, jadi `actions.Reconcile(r)` bisa dipanggil langsung dari handler,
  dan fungsi yang sama dipanggil agent dengan context tick.
- **Tidak ada magic method / facade.** Ganti `Auth::user()` dengan `models.CurrentUser(r)`,
  `config('...')` dengan `services.From(r).WifiMon...`, `now()` dengan `date.Now(r)` (bisa "dibekukan"
  di tes).
- **View di-embed ke exe** (`resources/resources.go`, `go:embed`). Ubah view → build ulang exe. Dalam
  mode debug view dibaca dari disk, jadi jangan menjalankan server produksi dari folder repo.

Satu exe yang sama menjalankan tiga peran: `wifimon serve` (web), `wifimon wifimon:agent` (latar belakang),
dan command lain (`migrate`, `user:create`, `router:probe`).

---

## 2. Siklus hidup request: override Jadwal

Kita telusuri apa yang terjadi saat Ibu menekan **Jadwal → Override manual → Paksa: Nyala, 1 jam → Terapkan**.

### 2.1 Form (view)

```html
<!-- resources/views/schedules/index.html -->
<form method="POST" action="/override" class="grid grid-cols-1 gap-3 sm:grid-cols-4">
    {{csrfField}}
    <select class="input" id="state" name="state"><option value="off">Mati</option><option value="on">Nyala</option></select>
    <select class="input" id="minutes" name="minutes">
        <option value="30">30 menit</option><option value="60">1 jam</option> ... <option value="-1">Sampai akhir hari</option>
    </select>
    <input class="input" id="note" name="note" maxlength="120" placeholder="opsional">
    ...
```

`{{csrfField}}` sama seperti `@csrf` di Blade. `{{methodField "DELETE"}}` sama dengan `@method('DELETE')`.

Token kedaluwarsa (419): lewat HTTP biasa browser tidak mengirim `Sec-Fetch-Site`, jadi form yang dibiarkan terbuka melewati umur sesi (120 menit) gagal CSRF. `pageExpired` di `bootstrap/app.go` (`Errors.Respond`) mengubahnya menjadi redirect 302 dengan flash `status` "Sesi kedaluwarsa, silakan coba lagi.": ke `/login` untuk tamu dan untuk POST `/login`, kembali ke halaman sebelumnya untuk pengguna yang masih login. Permintaan JSON, AJAX, dan htmx (`HX-Request`) tetap mendapat 419. Halaman login juga memuat ulang dirinya sendiri setelah 7000 detik (`<meta http-equiv="refresh">`).

### 2.2 Middleware

Urutan yang dilewati request (didaftarkan di `bootstrap/app.go` dan bawaan framework):

1. **Global** — termasuk `trustHosts`: hanya host di `APP_URL` + `APP_TRUSTED_HOSTS` yang dilayani di
   production (host lain → 400). WifiMon mengganti middleware bawaan dengan versi yang membaca daftar host
   per request:

   ```go
   // bootstrap/app.go
   func trustHosts(r *web.Request, next web.Next) *web.Response {
   	extra := services.From(r).WifiMon.TrustedHosts
   	if len(extra) == 0 {
   		return middleware.TrustHosts{}.Handle(r, next)
   	}
   	hosts := append(slices.Clone(extra), appHost(config.From(r).App.URL))
   	return middleware.TrustHosts{Hosts: hosts}.Handle(r, next)
   }
   ```

2. **Web** — sesi, CSRF, `auth.Session[models.User]` (memuat user dari sesi), dan `sharePath` (membagikan
   path ke semua view untuk menandai menu aktif).
3. **Grup route** — `auth.Authenticate{}` menolak tamu (redirect ke `/login`).

### 2.3 Route

```go
// routes/web.go
route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
	...
	route.Post("/override", overrides.Store).Name("overrides.store")
	route.Delete("/override/{override}", overrides.Destroy).Name("overrides.destroy")
})
```

Persis seperti `Route::middleware('auth')->group(...)`. `{override}` dibaca dengan `r.PathValue("override")`.

### 2.4 Validasi (form request)

```go
// handlers/overrides/overrides.go
type OverrideForm struct {
	State   string  `json:"state"`
	Minutes int64   `json:"minutes"`
	Note    *string `json:"note"`
}

func (f *OverrideForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.State, rule.Required, rule.In("on", "off")),
		rule.Field(&f.Minutes, rule.Required, rule.Between[int64](-1, 7*24*60)),
		rule.Field(&f.Note, rule.Max(120)),
	)
}
```

Padanannya `FormRequest::rules()`. Bedanya: aturan menunjuk **field struct**, dan hasilnya sudah bertipe
(`Minutes` langsung `int64`). Pointer (`*string`) dipakai untuk field opsional/nullable.

### 2.5 Handler

```go
// Store forces the kids SSID on or off; Minutes = -1 means until the end of today.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[OverrideForm]()
	if err != nil {
		return web.Fail(err) // gagal validasi → kembali ke form dengan pesan error & old input
	}

	cfg := services.From(r).WifiMon
	now := date.Now(r)
	ends := now.Add(time.Duration(form.Minutes) * time.Minute)
	...
	// batalkan override lain yang masih aktif
	if _, err := db.Table("overrides").WhereEq("ssid_slot", cfg.KidsSlot).WhereNull("cancelled_at").
		WhereGt("ends_at", now).Update(r, db.Values{"cancelled_at": now}); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	o := models.Override{SSIDSlot: int64(cfg.KidsSlot), Enabled: form.State == "on",
		StartsAt: now, EndsAt: ends, Note: form.Note, UserID: &user.ID}
	if err := model.Create(r, &o); err != nil {
		return web.Fail(err)
	}

	actions.Log(r, "info", "jadwal", "Override manual %s: %s sampai %s", ...)
	if err := actions.Reconcile(r); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("status", "Override disimpan. Diterapkan pada siklus agent berikutnya.")
}
```

Pola yang perlu dikenali:

- Tidak ada exception: setiap langkah mengembalikan `error`, dan handler berhenti dengan
  `return web.Fail(err)`.
- `web.Back().With(...)` = `back()->with('status', ...)` (flash message).
- Handler **tidak menyentuh modem**. Ia hanya menyimpan keputusan, menulis log, lalu memanggil
  `actions.Reconcile`.

### 2.6 Action: dari keputusan ke antrean kontrol

```go
// actions/schedule.go
func Reconcile(ctx context.Context) error {
	cfg := services.From(ctx).WifiMon

	decision, err := CurrentDecision(ctx)          // override > libur > jadwal > default nyala
	...
	if err := PutSetting(ctx, "schedule.decision", decision); err != nil { ... }

	ssid, ok, err := SeenSSID(ctx, cfg.KidsSlot)   // status SSID dari poll terakhir
	if err != nil || !ok || ssid.Enabled == decision.Enabled {
		return err                                  // sudah sesuai → tidak ada yang perlu dilakukan
	}
	kind := models.ActionSSIDOff
	if decision.Enabled {
		kind = models.ActionSSIDOn
	}
	... // cegah antrean ganda dalam 30 menit
	return QueueAction(ctx, kind, target, "scheduler", decision.Reason, nil)
}
```

Keputusannya fungsi murni (mudah dites, tanpa database):

```go
// actions/schedule.go
func Decide(now time.Time, loc *time.Location, in ScheduleInputs) Decision {
	for i := range in.Overrides { ... return Decision{Enabled: o.Enabled, Reason: "Override manual: ..."} }
	if label, ok := in.Dates[local.Format(time.DateOnly)]; ok { return Decision{Enabled: true, ...} }
	if in.WeeklyDays[local.Weekday()] { return Decision{Enabled: true, ...} }
	... // tidak ada jendela hari ini → nyala; di dalam jendela → nyala; selain itu → mati
}
```

`QueueAction` hanya menulis baris `control_actions` berstatus `pending`. **Eksekusi ke modem dilakukan
agent** (bagian 3), paling lambat ±15 detik kemudian.

### 2.7 Kembali ke browser

Browser menerima redirect ke halaman Jadwal. Flash `status` tampil di layout. Kartu "Override manual" kini
menampilkan override aktif dengan tombol **Batalkan** (`DELETE /override/{id}` → `overrides.Destroy`).

Ringkasnya:

```
Browser ──POST /override──► middleware ──► overrides.Store
                                             ├─ validasi OverrideForm
                                             ├─ INSERT overrides
                                             ├─ actions.Log           → activity_logs
                                             └─ actions.Reconcile     → control_actions (pending)
                                                                              │
agent (tick router-cycle, ≤15 dtk) ◄─────────────────────────────────────────┘
   └─ Queue.Do: login → ExecutePending → Guard.SetSSIDEnabled → logout
```

---

## 3. Sisi latar belakang

### 3.1 Agent dan tick

`wifimon:agent` adalah **satu-satunya proses yang bicara ke modem**. Ia command "long running" yang
mengaktifkan tick (mirip scheduler Laravel, tetapi dalam hitungan detik):

```go
// commands/agent.go
func (*Agent) Name() string        { return "wifimon:agent" }
func (*Agent) LongRunning() bool   { return true }
func (*Agent) WithTicks() bool     { return true }

var Ticks = []laravel.Tick{
	{Name: "wifimon-router-cycle", Every: 15 * time.Second, Immediately: true, When: onAgent, Run: actions.RouterCycle},
	{Name: "wifimon-reconcile", Every: time.Minute, When: onAgent, Run: actions.Reconcile},
	{Name: "wifimon-block-expiry", Every: 30 * time.Second, When: onAgent, Run: actions.ExpireBlocks},
	{Name: "wifimon-dns-flush", Every: 5 * time.Second, RunOnShutdown: true, When: onAgent, Run: actions.FlushDNS},
	{Name: "wifimon-rollup", Every: 5 * time.Minute, Immediately: true, When: onAgent, Run: rollup},
	{Name: "wifimon-prune", Every: time.Hour, When: onAgent, Run: prune},
}
```

`When: onAgent` memastikan tick hanya berjalan di proses agent, bukan di server web. Sebuah tick tidak
pernah tumpang tindih dengan dirinya sendiri.

| Tick | Tugas |
|---|---|
| router-cycle (15 dtk) | Bila ada aksi pending atau sudah waktunya (lalu lintas ±45 dtk, perangkat ±90 dtk): satu sesi modem untuk baca traffic, perangkat, SSID, blokir, lalu eksekusi aksi pending |
| reconcile (1 mnt) | Hitung ulang keputusan jadwal, antrekan aksi bila berbeda dengan modem |
| block-expiry (30 dtk) | Cari perangkat dengan `blocked_until` yang sudah lewat, antrekan `unblock` (source `timer`) lewat `actions.UnblockDevice` |
| dns-flush (5 dtk) | Tulis buffer query DNS ke database |
| rollup (5 mnt) | Ringkas `traffic_samples` → `traffic_hourly`, `dns_queries` → `dns_daily` |
| prune (1 jam) | Hapus data mentah lama (traffic 14 hari, DNS sesuai `DNS_RETENTION_DAYS`) |

`RouterCycle` memakai tabel `settings` sebagai "jam" (`poll.cycle_at`, `poll.devices_at`) agar interval
tetap benar walau agent di-restart.

### 3.2 Interface driver

```go
// support/router/router.go
// Driver is a modem model. Reads may run freely; writes must only be reached through a Guard.
type Driver interface {
	Login(ctx context.Context) error
	Logout(ctx context.Context) error

	ListDevices(ctx context.Context) ([]Device, error)
	ListStations(ctx context.Context) ([]Station, error)
	ListSSIDs(ctx context.Context) ([]SSID, error)
	ReadTraffic(ctx context.Context) ([]Counter, error)
	GetBlockedList(ctx context.Context) (BlockList, error)

	SetSSIDEnabled(ctx context.Context, slot int, enabled bool) error
	Block(ctx context.Context, mac, label string) error
	Unblock(ctx context.Context, mac string) error
}
```

Ada dua implementasi:

- `Huawei` (`support/router/huawei.go`) untuk modem sungguhan: login dengan token, membaca halaman ASP, dan
  menulis lewat `set.cgi`. Detailnya ada di [MODEM-DRIVER.md](MODEM-DRIVER.md).
- `Fake` (`support/router/fake.go`) menyimpan semua di memori dan mencatat `Logins`, `Logouts`, dan
  `Writes`. Dipakai tes (`ROUTER_DRIVER=fake`) dan demo.

### 3.3 Guard dan Queue: dua pagar pengaman

**Queue** menjamin hanya ada satu sesi admin modem. Modem hanya mengizinkan satu sesi, jadi login ganda
akan "menendang" admin lain.

```go
// support/router/queue.go
func (q *Queue) Do(ctx context.Context, fn func(Driver) error) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if now := q.now(); now.Before(q.pausedUntil) {
		return fmt.Errorf("%w (paused until %s)", ErrBusy, ...)   // sedang mundur
	}
	if err := q.driver.Login(ctx); err != nil {
		if errors.Is(err, ErrBusy) {
			q.pausedUntil = q.now().Add(q.backoff)  // admin lain login → tunggu ROUTER_BUSY_BACKOFF
		}
		return err
	}
	workErr := fn(Guard{Driver: q.driver, Write: q.write})
	... // logout SELALU dijalankan, bahkan bila ctx dibatalkan
	return workErr
}
```

**Guard** membungkus driver. Baca diteruskan, sedangkan tulis menjadi no-op bila
`WIFIMON_ROUTER_WRITE=false`:

```go
func (g Guard) SetSSIDEnabled(ctx context.Context, slot int, enabled bool) error {
	if !g.Write {
		slog.InfoContext(ctx, "router dry-run: would set SSID enable", "slot", slot, "enabled", enabled)
		return ErrDryRun
	}
	return g.Driver.SetSSIDEnabled(ctx, slot, enabled)
}
```

`ExecutePending` (actions/control.go) menerjemahkan hasilnya ke status aksi:

```go
switch {
case errors.Is(runErr, router.ErrDryRun):
	status = models.StatusDryRun
case runErr != nil:
	status, errText = models.StatusFailed, runErr.Error()
}
```

> Aturan emas: **semua** penulisan ke modem lewat `Queue.Do` → `Guard`. Jangan pernah memanggil
> `Huawei.Block` dan sejenisnya langsung.

### 3.4 DNS logger

`support/dnslog` adalah server DNS penerus kecil. Modem membagikan alamat laptop sebagai DNS lewat DHCP.
Setiap query diteruskan ke `DNS_UPSTREAM` dan dicatat ke `Buffer` di memori, tanpa pernah menunggu
database:

```go
// support/dnslog/dnslog.go
// Record keeps the query unless the buffer is full; DNS answers never wait on the database...
func (b *Buffer) Record(q Query) {
	select {
	case b.ch <- q:
	default:
		... // penuh → hitung sebagai "dropped"
	}
}
```

Setiap 5 detik tick `dns-flush` memanggil `actions.FlushDNS` → `SaveDNSQueries`. Fungsi ini mencocokkan IP
klien dengan tabel `devices` untuk mendapat MAC dan SSID, lalu melewati perangkat yang ditandai
"jangan catat":

```go
// actions/dns.go
if d.DNSLogExcluded {
	continue
}
```

Server DNS dijalankan di `Agent.Run` (bukan sebagai tick) karena ia mendengarkan terus:

```go
server := &dnslog.Server{Listen: svc.WifiMon.DNSListen, Upstream: svc.WifiMon.DNSUpstream, Buffer: svc.DNS, ...}
if err := server.Run(ctx); err != nil { ... }
```

### 3.5 Services: objek bersama

```go
// services/services.go
type Services struct {
	WifiMon WifiMon         // setelan dari .env (zona waktu, slot SSID anak, interval, DNS, host tepercaya)
	Router  *router.Queue   // satu antrean per proses
	DNS     *dnslog.Buffer
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
```

`services.New(env, app)` dipanggil **sekali** saat proses mulai. Fungsi ini membaca `.env`
(`env.Bool`, `env.Int`, `env.List`, ...) dan memilih driver berdasarkan `ROUTER_DRIVER`.

> Catatan: server web dan agent adalah dua proses terpisah dengan `Router` masing-masing. Hanya agent yang
> memanggil `Router.Do`. Web cukup menulis ke database (`control_actions`) dan membaca status yang disimpan
> agent di `settings` (`router.status`, `router.ssids`, `schedule.decision`).

---

## 4. Lapisan data

### 4.1 Migrasi

Migrasi berupa fungsi Go dan didaftarkan secara urut. Migrasi hanya maju (tidak ada `down`): untuk
membatalkan, buat migrasi baru.

```go
// database/migrations/2026_12_09_000000_add_dns_log_excluded_to_devices.go
func addDNSLogExcludedToDevices(ctx context.Context) error {
	return schema.Alter(ctx, "devices", func(table *schema.Blueprint) {
		table.Boolean("dns_log_excluded").Default(false)
	})
}
```

```go
// database/migrations/migrations.go
var All = []db.Migration{
	...
	{Name: "2026_12_08_000000_create_wifimon_tables", Run: createWifimonTables},
	{Name: "2026_12_09_000000_add_dns_log_excluded_to_devices", Run: addDNSLogExcludedToDevices},
}
```

Jalankan migrasi dengan `laravel migrate` (dev) atau `wifimon.exe migrate --force` (produksi).

### 4.2 Model

Model adalah struct biasa. Nama tabel diturunkan dari nama struct (bentuk jamak, snake_case) kecuali
diganti dengan `TableName()`:

```go
// models/device.go
type Device struct {
	ID             int64      `json:"id"`
	MAC            string     `json:"mac" db:"mac"`
	Alias          *string    `json:"alias"`             // pointer = kolom nullable
	IP             *string    `json:"ip" db:"ip"`
	...
	DNSLogExcluded bool       `json:"dns_log_excluded" db:"dns_log_excluded"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	DeviceGroup *DeviceGroup `json:"device_group,omitzero" model:"belongs_to"`
}

// models/activity.go
func (TrafficHourly) TableName() string { return "traffic_hourly" }
```

Tag `db:"..."` dipakai untuk nama kolom yang tidak bisa ditebak otomatis dari nama field (singkatan seperti
`MAC`, `IP`, `RSSI`, `DNS...`). Kalau ragu, tulis saja.

Helper tampilan boleh ditaruh di model, misalnya `Device.Label()` dan `Device.PortLabel()`, lalu dipakai di
view sebagai `{{.Device.Label}}`.

### 4.3 Query

Ada dua gaya, keduanya terlihat di kode:

```go
// Query builder tanpa model (≈ DB::table)
db.Table("overrides").WhereEq("ssid_slot", slot).WhereNull("cancelled_at").WhereGt("ends_at", now).
	Update(ctx, db.Values{"cancelled_at": now})

// Query bertipe lewat model (≈ Eloquent)
pending, err := model.Query[models.ControlAction]().WhereEq("status", models.StatusPending).
	OrderBy("id").Limit(20).Get(ctx)

o, err := model.Find[models.Override](r, r.PathValue("override"))
err = model.Create(r, &o)
err = model.Update(r, &o, db.Values{"cancelled_at": date.Now(r)})

// Agregasi dengan SQL mentah sebagian
db.Table("dns_daily").Select("domain").
	SelectRaw("sum(queries) as queries, count(distinct client_ip) as devices").
	WhereGe("day", from.Format(time.DateOnly))
```

Hal yang perlu diingat:

- Waktu disimpan sebagai UTC tanpa zona (`timestamp`). Tampilkan dengan `{{local "02 Jan 15:04" .X}}`.
  Untuk hitungan "hari ini", pakai `cfg.Location` (`WIFIMON_TIMEZONE`).
- Data kecil berbentuk JSON yang ditulis agent disimpan di tabel `settings` lewat
  `actions.Setting` dan `actions.PutSetting`.
- Log untuk pengguna ditulis lewat `actions.Log(ctx, level, kategori, format, ...)` dan muncul di halaman
  Log aktivitas.

### 4.4 Contoh lengkap: menambah kolom

Kasus nyata: fitur "jangan catat riwayat situs" (commit `e81a5da`).

1. Buat file migrasi `database/migrations/YYYY_MM_DD_000000_add_<kolom>_to_<tabel>.go` berisi
   `schema.Alter` (lihat 4.1).
2. Daftarkan di `migrations.go` (paling bawah).
3. Tambah field di struct model (dengan tag `db` bila perlu).
4. Pakai field itu di action (`if d.DNSLogExcluded { continue }`), handler, dan view.
5. Tes, lalu `laravel migrate`.

---

## 5. Resep

### 5.1 Halaman baru

Contoh nyata: halaman publik `/panduan` (`handlers/guide`).

1. **Handler** `handlers/<nama>/<nama>.go`. Satu paket per resource, fungsi CRUD standar:

   ```go
   // Package guide serves the public how-to page ...
   package guide

   type Page struct {
   	KidsSlot int
   	Decision actions.Decision
   	Days     []Day
   }

   func Show(r *web.Request) *web.Response {
   	cfg := services.From(r).WifiMon
   	page := Page{KidsSlot: cfg.KidsSlot}
   	var err error
   	if page.Decision, err = actions.CurrentDecision(r); err != nil {
   		return web.Fail(err)
   	}
   	...
   	return web.View("guide", page)
   }
   ```

2. **Route** di `routes/web.go`, di dalam grup `auth.Authenticate{}` kecuali halaman memang publik:

   ```go
   route.Get("/panduan", guide.Show).Name("guide")
   ```

3. **View** `resources/views/<nama>/index.html` (atau `<nama>.html`). Halaman biasa memakai layout:

   ```html
   {{template "layout" .}}
   {{define "head"}}{{head "Judul"}}{{end}}
   {{define "content"}} ... {{end}}
   ```

   Data handler diakses dengan `.Field` (`{{.Decision.Reason}}`). Fungsi view tambahan (`slotLabel`,
   `local`, `icon`, `str`) didefinisikan di `support/viewfuncs`.

4. **Menu** (bila perlu): tambahkan tautan di `resources/views/layout.html`.

5. **Tes** di `tests/feature/pages_test.go` (lihat 5.4).

6. Bila menambah kelas Tailwind baru: `npm run build`.

> Operasi di luar CRUD (mis. "blokir perangkat") dibuat sebagai **sub-resource** baru dengan paket sendiri,
> bukan fungsi baru di `devices`. Contohnya `POST/DELETE /perangkat/{device}/blokir` →
> `handlers/deviceblocks.Store/Destroy`. Handler itu hanya memvalidasi (`minutes` ∈ 0/5/30/60) lalu
> memanggil `actions.BlockDevice` / `actions.UnblockDevice` (`actions/blocks.go`), yang mengisi atau
> mengosongkan `devices.blocked_until`, mengantrekan aksi, dan menulis Log aktivitas. Tick
> `block-expiry` memakai fungsi yang sama, jadi web dan agent tidak punya dua versi logika.

### 5.2 Setelan `.env` baru

Contoh nyata: `APP_TRUSTED_HOSTS`.

1. Tambah field di `services.WifiMon` dan isi di `services.New`:

   ```go
   // TrustedHosts are extra hosts the web server answers for besides APP_URL (APP_TRUSTED_HOSTS).
   TrustedHosts []string
   ...
   TrustedHosts: env.List("APP_TRUSTED_HOSTS"),
   ```

2. Baca lewat `services.From(ctx).WifiMon.TrustedHosts`. **Jangan pakai `os.Getenv` di middleware atau di
   callback `bootstrap`**: `.env` baru diekspor setelah middleware dibangun, sehingga nilainya kosong.
   Bug ini pernah terjadi (commit `9dd8ff2`).
3. Dokumentasikan di `.env.example` dan tabel konfigurasi `README.md`.
4. Bila perlu nilai berbeda di tes, set di `tests/tests.go` (di sana sudah ada `ROUTER_DRIVER=fake` dan
   `DNS_ENABLED=false`).

Kredensial **tidak** disimpan di `.env`. Kredensial modem diambil dari environment OS atau dari
`ROUTER_CREDENTIALS_FILE`.

### 5.3 Migrasi

Lihat 4.4. Aturan tambahan:

- Jangan mengubah migrasi yang sudah pernah dijalankan di produksi. Buat migrasi baru.
- Nama mengikuti pola `YYYY_MM_DD_HHMMSS_deskripsi`, dan urutan di `All` menentukan urutan eksekusi.
- Di produksi, layanan dihentikan dulu, lalu `migrate --force` (sudah dilakukan oleh `deploy.ps1`).

### 5.4 Tes

Setiap tes memakai database tes bersih dan `ROUTER_DRIVER=fake`:

```go
// tests/feature/agent_test.go
func TestOverridesWinOverTheSchedule(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	saturday := time.Date(2026, 12, 12, 10, 0, 0, 0, jakarta)
	client.TravelTo(saturday)                       // ≈ $this->travelTo()

	client.ActingAs(&user).Post("/override", url.Values{"state": {"off"}, "minutes": {"60"}}).AssertRedirect("/")

	decision, err := actions.CurrentDecision(client.Context())
	...
	client.TravelTo(saturday.Add(61 * time.Minute))
	... // setelah override habis, Sabtu (libur) → nyala
}
```

Tes halaman publik juga memeriksa bahwa data privat tidak bocor:

```go
client.Get("/panduan").AssertOK().AssertSee("Panduan singkat").AssertDontSee(alias).AssertDontSee(device.MAC)
```

Untuk memeriksa apa yang "dikirim" ke modem, ambil `Fake`:

```go
fake := fakeRouter(client.Context())   // helpers_test.go
// fake.Writes, fake.Logins, fake.Logouts
```

Jalankan: `go test ./...` atau `go test ./tests/feature -run Override`. Selengkapnya di
[TESTING.md](TESTING.md).

### 5.5 Operasi baru di driver modem

1. **Riset dulu di luar aplikasi** dengan skrip discovery: agent dihentikan, satu sesi, logout, dan hasilnya
   tidak di-commit. Catat endpoint dan field-nya di [MODEM-DRIVER.md](MODEM-DRIVER.md) tanpa nilai asli.
2. Tambah method di interface `Driver` (`support/router/router.go`).
3. Implementasikan di `Huawei` **dan** di `Fake`. `Fake` cukup mengubah state memori dan menambah ke
   `Writes`.
4. **Bila operasinya menulis:** tambah method di `Guard` yang mengembalikan `ErrDryRun` saat
   `!g.Write`, dengan pola yang sama seperti `Block`. Ini wajib.
5. Tambah jenis aksi di `models` (`ActionXxx` + label di `KindLabel`), eksekusi di `actions/control.go`
   (`execute`), dan antrekan dari handler lewat `actions.QueueAction`. Jangan panggil modem dari handler.
6. Tes dengan `Fake`, termasuk tes bahwa dry-run tidak menulis
   (`TestSchedulerQueuesSSIDOffAndDryRunNeverWritesToTheModem`).
7. Uji ke modem sungguhan hanya dengan persetujuan pemilik, `WIFIMON_ROUTER_WRITE` dinyalakan sementara,
   lalu kembalikan ke keadaan semula.

### 5.6 Deploy (path exe tetap)

```powershell
# PowerShell Administrator, dari folder repo
powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1
```

Isi skripnya (`deploy/windows/deploy.ps1`):

```powershell
go build -trimpath -o "$Target\wifimon.next.exe" .
foreach ($s in $installed) { Stop-Service $s -ErrorAction SilentlyContinue }
Move-Item -Force "$Target\wifimon.next.exe" "$Target\wifimon.exe"
& "$Target\wifimon.exe" migrate --force
... # Start-Service wifimon-web, wifimon-agent
```

Exe dibangun dengan nama sementara lalu **dipindah ke nama yang sama** (`wifimon.exe`). Path yang tetap
mencegah Windows Firewall membuat aturan "Block" baru untuk exe yang belum dikenal (insiden 8 Des).
Jangan menjalankan produksi dari folder repo: view dalam mode debug dibaca dari disk dan bisa tidak cocok
dengan exe. Lihat [OPERATIONS.md](OPERATIONS.md).

---

## 6. Konvensi

- **Pintu tunggal ke modem:** tulis hanya lewat `Queue.Do` → `Guard`. Dry-run adalah default
  (`WIFIMON_ROUTER_WRITE=false`).
- **Repo publik:** jangan commit rahasia, MAC/IP asli, nama SSID, nama perangkat keluarga, atau dump modem.
  Pakai alamat dokumentasi di tes (`192.0.2.x`, MAC `02:00:00:...`). Sebelum push, jalankan
  `gitleaks git . --redact`.
- **Handler ramping dan berbasis resource:** gunakan `Index/Show/Store/Update/Destroy`. Logika domain
  ditaruh di `actions/`.
- **Error dikembalikan, bukan di-panic.** Bungkus dengan konteks (`fmt.Errorf("read traffic: %w", err)`).
- **Komentar seperlunya:** jelaskan *mengapa*, bukan *apa*. Paket diberi komentar `// Package x ...`,
  sedangkan fungsi atau tipe yang diekspor dan tidak jelas dari namanya diberi satu kalimat godoc.
- **Bahasa:** teks UI dan pesan log untuk pengguna memakai bahasa Indonesia. Kode, identifier, dan komentar
  kode memakai bahasa Inggris.
- **Waktu:** gunakan `date.Now(ctx)` (bukan `time.Now()`) agar bisa dibekukan di tes. Simpan UTC, dan
  hitung "hari" dengan `cfg.Location`.
- **Format & cek:** `gofmt -w .`, `go vet ./...`, `go test ./...`. Frontend: `npm run check`,
  `npm run build`.
- **Commit:** pesan dalam bahasa Inggris dalam bentuk imperatif ("Add ...", "Fix ..."), satu perubahan
  logis per commit, dan perbarui `CHANGELOG.md`.
- **API framework:** baca dokumentasi yang dibundel (lihat bagian 7). Jangan menebak dari Laravel PHP.

---

## 7. Glosarium & tautan

| Istilah | Arti |
|---|---|
| SSID anak | SSID di slot `WIFIMON_KIDS_SSID_SLOT` (default 2) yang dijadwalkan nyala/mati |
| Slot | Nomor `WLANConfiguration.{n}` di modem (1–4 = 2.4 GHz, 5–8 = 5 GHz) |
| Override | Paksaan manual nyala/mati sampai waktu tertentu; prioritas tertinggi |
| Decision | Hasil `actions.Decide`: seharusnya nyala atau mati, beserta alasannya |
| Reconcile | Membandingkan keputusan dengan status modem lalu mengantrekan aksi bila beda |
| Control action | Baris `control_actions`: `pending` → `done` / `dry_run` / `failed` |
| Dry-run | Mode aman: aksi dicatat, modem tidak diubah |
| Guard | Pembungkus driver yang memblokir tulis saat dry-run |
| Queue | Antrean satu sesi modem (login → kerja → logout, mundur bila modem sibuk) |
| Tick | Pekerjaan periodik di proses agent (`laravel.Tick`) |
| Agent | Proses `wifimon:agent`. Hanya boleh ada satu |
| Rollup | Ringkasan per jam (traffic) / per hari (DNS) dari data mentah |
| MAC acak | MAC "locally administered" dari fitur privasi HP. Blokir per MAC bisa terlewati |
| `s1321` | Kode error modem "user lain sudah login" → `ErrBusy` |

**Dokumentasi resmi Laravel for Go** dibundel bersama modul untuk versi yang terpasang (v0.2.0). Lokasinya:

```sh
bash .agents/skills/writing-laravel-go-apps/scripts/docs-path.sh
# → C:\Users\<user>\go\pkg\mod\go.laravel.com@v0.2.0\docs
```

Mulai dari `documentation.md`. File yang paling relevan untuk WifiMon:

| Topik | File |
|---|---|
| Struktur & siklus hidup | `structure.md`, `lifecycle.md`, `context.md`, `services.md` |
| HTTP | `routing.md`, `middleware.md`, `handlers.md`, `requests.md`, `responses.md`, `csrf.md`, `session.md` |
| View | `templates.md`, `head.md` |
| Validasi & auth | `validation.md`, `authentication.md`, `passwords.md` |
| Database | `database.md`, `queries.md`, `models.md`, `model-relationships.md`, `migrations.md`, `schema.md`, `factories.md`, `seeding.md` |
| Latar belakang | `console.md`, `scheduling.md`, `tasks.md`, `queues.md` |
| Tes & deploy | `testing.md`, `deployment.md` |

Lainnya:

- Go: <https://go.dev/doc/effective_go>, <https://pkg.go.dev/std>, `html/template`:
  <https://pkg.go.dev/html/template>
- Laravel PHP (untuk perbandingan konsep): <https://laravel.com/docs>
- htmx: <https://htmx.org/docs/>
- Tailwind CSS: <https://tailwindcss.com/docs>
- Chart.js: <https://www.chartjs.org/docs/latest/>
- PostgreSQL: <https://www.postgresql.org/docs/current/>
- WinSW: <https://github.com/winsw/winsw>
