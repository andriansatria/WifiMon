# WifiMon

Aplikasi web rumahan untuk **memantau dan mengendalikan** modem ONT Huawei HG8145X6 (kelas HG8145X6-10)
dari laptop yang selalu menyala di jaringan rumah. Dibangun dengan Laravel for Go (beta) + PostgreSQL,
UI server-rendered (html/template + htmx + Tailwind + Chart.js), bisa dibuka dari HP di WiFi rumah.

> Status: produksi di satu laptop Windows sejak 8–9 Des 2026. Kode publik; konfigurasi rumah (IP, MAC, SSID, kredensial) tidak ada di repo.

## Fitur

| Area | Isi |
|---|---|
| Perangkat | Daftar perangkat dari modem (online/offline, SSID/port, IP, RSSI, MAC acak), nama penanda, grup, penanda "Perangkat ini" |
| Bandwidth | Laju WAN & per SSID (sampel tiap ~45 dtk), grafik 1j/6j/24j/7h, rollup per jam |
| Jadwal SSID anak | Jendela nyala per hari kerja, libur mingguan & tanggal libur (nyala seharian), override manual sementara |
| Blokir | Matikan sementara 5 menit / 30 menit / 1 jam (dibuka otomatis, tahan restart) atau blokir permanen per MAC (filter MAC WiFi modem); tombol "Buka sekarang" |
| Riwayat situs | DNS forwarder yang mencatat domain per perangkat/SSID; per perangkat bisa "jangan catat" dan hapus riwayat |
| Log aktivitas | Setiap keputusan jadwal, perintah ke modem (dry-run/sukses/gagal), blokir/buka blokir (manual & otomatis), ganti nama perangkat, login gagal, peringatan agent |
| Akun | Login (dibatasi setelah gagal berulang), ganti password (`/akun/password`), user dibuat lewat CLI |

Semua penulisan ke modem melewati satu pintu (`router.Guard`) dan **dry-run** kecuali `WIFIMON_ROUTER_WRITE=true`.

## Dokumentasi

| Dokumen | Untuk |
|---|---|
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Komponen, siklus agent, aturan jadwal, model data, alur DNS |
| [docs/MODEM-DRIVER.md](docs/MODEM-DRIVER.md) | Endpoint HTTP modem, alur login/token, operasi tulis, keanehan firmware |
| [docs/OPERATIONS.md](docs/OPERATIONS.md) | Runbook: layanan Windows, deploy, backup/restore, log, troubleshooting |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Catatan keputusan arsitektur (ADR) |
| [docs/DEVELOPER-GUIDE.md](docs/DEVELOPER-GUIDE.md) | Panduan programmer: anatomi proyek vs Laravel PHP, alur request, agent, data, resep |
| [docs/TESTING.md](docs/TESTING.md) | Cara menjalankan tes dan cakupannya |
| [CHANGELOG.md](CHANGELOG.md) | Riwayat perubahan |
| [DEV-NOTES.md](DEV-NOTES.md) | Catatan kerja harian pengembang |

## Kebutuhan

- Go 1.27+ (diuji 1.27.4), Node 22+ (untuk build aset; diuji 26.x)
- PostgreSQL (diuji 18.4)
- Laravel CLI (opsional; tanpa CLI pakai `go run . <perintah>`)
- Modem Huawei HG8145X6 dengan akun admin web; laptop di LAN modem

## Mulai cepat (pengembangan)

```sh
cp .env.example .env              # isi DATABASE_URL, APP_KEY, WIFIMON_SSID_NAMES
laravel key:generate
npm install && npm run build
laravel migrate
laravel user:create --email you@example.com --name "Nama"   # password acak dicetak sekali
# kredensial modem di environment user OS (bukan .env):
#   ROUTER_USER=...  ROUTER_PASS=...
laravel router:probe              # uji baca modem sekali (hanya angka)
laravel dev                       # server + agent + vite
```

Produksi (layanan Windows): lihat [docs/OPERATIONS.md](docs/OPERATIONS.md).

## Perintah aplikasi

| Perintah | Fungsi |
|---|---|
| `serve --host H --port P` | Server web |
| `wifimon:agent` | Proses latar: poll modem, jadwal, antrean kontrol, buka blokir sementara, DNS logger, rollup/prune. **Hanya satu yang boleh jalan.** |
| `user:create --email --name` | Buat user (password acak dicetak) |
| `router:probe` | Uji baca modem (tanpa MAC/IP di output) |
| `migrate [--force]` | Migrasi database (wajib `--force` di production) |

## Konfigurasi WifiMon (`.env`)

Variabel framework standar (APP_*, DATABASE_URL, SESSION_*, dll.) mengikuti `.env.example`. Khusus WifiMon:

| Kunci | Default | Keterangan |
|---|---|---|
| `ROUTER_DRIVER` | `huawei` | `huawei` atau `fake` (tes) |
| `ROUTER_URL` | `https://192.168.100.1:80` | Alamat web admin modem (sertifikat self-signed) |
| `ROUTER_USER` / `ROUTER_PASS` | – | **Jangan di `.env`.** Ambil dari environment user OS |
| `ROUTER_CREDENTIALS_FILE` | kosong | File `KEY=value` berisi ROUTER_USER/ROUTER_PASS, dipakai bila env kosong (layanan LocalSystem) |
| `ROUTER_BUSY_BACKOFF` | `180` | Detik menunggu bila modem menjawab "user lain sudah login" |
| `WIFIMON_ROUTER_WRITE` | `false` | `true` = perintah benar-benar dikirim ke modem |
| `WIFIMON_TIMEZONE` | `Asia/Jakarta` | Zona waktu jadwal & rollup harian |
| `WIFIMON_KIDS_SSID_SLOT` | `2` | Slot WLANConfiguration untuk SSID anak |
| `WIFIMON_BLOCK_SSID_SLOTS` | `1,2,5` | SSID yang diberi entri filter MAC saat blokir |
| `WIFIMON_SSID_NAMES` | kosong | Label tampilan per slot, mis. `1=Rumah,2=Rumah-anak,5=Rumah_5G` |
| `WIFIMON_TRAFFIC_INTERVAL` | `45` | Detik antar sampel bandwidth |
| `WIFIMON_DEVICE_INTERVAL` | `90` | Detik antar baca daftar perangkat |
| `DNS_ENABLED` | `true` | Nyalakan DNS logger di agent |
| `DNS_LISTEN` | `127.0.0.1:15353` | Alamat dengar (produksi: `0.0.0.0:53`) |
| `DNS_UPSTREAM` | `192.168.100.1:53` | Tujuan penerusan query |
| `DNS_RETENTION_DAYS` | `30` | Umur query mentah; rollup harian disimpan 1 tahun |
| `APP_TRUSTED_HOSTS` | kosong | Host tambahan selain `APP_URL` yang dilayani di production (mis. nama & IP Tailscale), dipisah koma |

## Lisensi

MIT (mengikuti kerangka Laravel for Go).
