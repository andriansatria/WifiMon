# Arsitektur WifiMon

## 1. Gambaran

```mermaid
flowchart LR
    subgraph Laptop[Laptop Windows - selalu menyala]
        WEB[wifimon serve<br/>web :8088]
        AGENT[wifimon:agent<br/>poll + jadwal + kontrol + DNS :53]
        PG[(PostgreSQL)]
        WEB <--> PG
        AGENT <--> PG
    end
    HP[HP / laptop keluarga] -- HTTP LAN --> WEB
    HP -- DNS (dari DHCP modem) --> AGENT
    AGENT -- HTTP admin, 1 sesi --> MODEM[Modem HG8145X6]
    AGENT -- teruskan DNS --> MODEM
    HP -. DNS cadangan .-> MODEM
```

Dua proses dari satu binary Go:

| Proses | Tugas | Catatan |
|---|---|---|
| `serve` | UI web + form; menulis keinginan pengguna ke database (alias, jadwal, override, permintaan blokir) | Tidak pernah bicara dengan modem |
| `wifimon:agent` | Semua kerja modem, penjadwal, eksekusi antrean kontrol, DNS logger, rollup & pembersihan | Harus **tunggal** — modem hanya menerima satu sesi admin |

Web dan agent hanya berkomunikasi lewat database (`control_actions`, `overrides`, `schedules`, …). Dengan begitu UI tetap jalan walau modem sibuk, dan semua akses modem bisa diserialkan di satu tempat.

## 2. Struktur kode

| Paket | Isi |
|---|---|
| `bootstrap/`, `routes/` | Wiring aplikasi, rute web (`routes/web.go`) |
| `handlers/<resource>` | Handler tipis per resource (`devices`, `deviceblocks`, `devicednslog`, `devicehistory`, `schedules`, `holidays`, `overrides`, `bandwidth`, `sites`, `activity`, `passwords`, `sessions`, `dashboard`) |
| `actions/` | Logika domain: `poll.go` (perangkat), `traffic.go` (sampel & rollup), `schedule.go` (keputusan jadwal + rekonsiliasi), `control.go` (antrean kontrol), `dns.go` (simpan & rollup DNS), `settings.go` |
| `commands/` | `wifimon:agent` (Ticks), `user:create`, `router:probe` |
| `support/router/` | Interface `Driver`, driver Huawei (`huawei.go`, `parse.go`), `Queue` satu-sesi, `Guard` dry-run, `Fake` untuk tes |
| `support/dnslog/` | DNS forwarder UDP/TCP (miekg/dns) + buffer query |
| `services/` | Konstruksi layanan (driver, queue, konfigurasi WifiMon, kredensial) |
| `models/` | Model DB (`Device`, `Schedule`, `Override`, `ControlAction`, …) |
| `resources/views/` | Template html (layout + satu folder per halaman) |
| `deploy/windows/` | Skrip deploy, backup, definisi layanan WinSW |

## 3. Siklus agent (Ticks)

Didefinisikan di `commands/agent.go`. Tick tidak pernah tumpang-tindih dengan dirinya sendiri.

| Tick | Interval | Kerja |
|---|---|---|
| `wifimon-router-cycle` | 15 dtk (langsung saat start) | Di dalam satu sesi modem: sampel counter tiap `WIFIMON_TRAFFIC_INTERVAL` (45 dtk), daftar perangkat + stasiun WiFi + status SSID tiap `WIFIMON_DEVICE_INTERVAL` (90 dtk), lalu jalankan `control_actions` berstatus pending |
| `wifimon-reconcile` | 60 dtk | Hitung keputusan jadwal SSID anak; bila status modem (dari poll terakhir) beda, buat `control_actions` |
| `wifimon-block-expiry` | 30 dtk | Perangkat dengan `blocked_until` ≤ sekarang → antrekan `unblock` (source `timer`), kosongkan `blocked_until`, catat log |
| `wifimon-dns-flush` | 5 dtk (juga saat shutdown) | Kosongkan buffer DNS ke `dns_queries` |
| `wifimon-rollup` | 5 mnt | `traffic_hourly` (2 jam terakhir), `dns_daily` (1 jam terakhir) |
| `wifimon-prune` | 1 jam | Hapus sampel traffic > 14 hari, query DNS > `DNS_RETENTION_DAYS`, rollup DNS > 1 tahun |

Artinya perubahan jadwal biasanya diterapkan dalam ≤ 1 menit (rekonsiliasi) + ≤ 15 dtk (siklus berikut).
Bila modem menjawab **s1321** ("user lain sudah login"), queue berhenti mencoba selama `ROUTER_BUSY_BACKOFF` (180 dtk).

## 4. Akses modem: Queue dan Guard

- `router.Queue.Do(ctx, fn)` mengambil kunci, login, menjalankan `fn`, dan **selalu logout** (juga saat error). Tidak pernah ada dua sesi paralel.
- Login gagal karena s1321 → status "busy" + backoff; tidak ada pemaksaan / kick user lain.
- `router.Guard` membungkus operasi tulis (`SetSSIDEnabled`, `Block`, `Unblock`). Bila `WIFIMON_ROUTER_WRITE=false`, driver tidak dipanggil dan aksi ditandai **dry_run**.

## 5. Penjadwal SSID anak

Keputusan (`actions.Decide`) untuk slot `WIFIMON_KIDS_SSID_SLOT`, urutan prioritas:

1. **Override manual** aktif (belum dibatalkan, sekarang di antara `starts_at`–`ends_at`) → nyala/mati sesuai override.
2. **Tanggal libur** (`holiday_settings.date` = hari ini) → nyala seharian.
3. **Libur mingguan** (`holiday_settings.day_of_week`, default Sabtu & Minggu) → nyala seharian.
4. Tidak ada jendela jadwal untuk hari ini → nyala (default aman).
5. Dalam salah satu jendela `schedules` hari ini → nyala; di luar → **mati**.

Jendela boleh melewati tengah malam (`starts_at` > `ends_at`). Aksi yang sama dalam dry-run paling sering dicatat tiap 30 menit.

## 6. Alur kontrol (blokir & SSID)

```
UI (tombol blokir / jadwal / override)
  → control_actions (status pending, source manual|scheduler, user_id)
  → agent router-cycle → Guard → driver Huawei
  → status done | dry_run | failed (+ error) ; activity_logs
  → poll berikut memperbarui devices.blocked / status SSID
```

Blokir menambah entri filter MAC (mode blacklist) di tiap slot `WIFIMON_BLOCK_SSID_SLOTS` lalu menyalakan filter. Driver menolak bila filter modem dalam mode whitelist. Buka blokir menghapus entri; bila daftar kosong filter dimatikan.

### Blokir sementara (5 / 30 / 60 menit)

```
UI "Matikan sementara" → actions.BlockDevice(minutes)
  → devices.blocked_until = sekarang + menit ; control_actions block (pending) ; activity_logs
agent block-expiry (30 dtk) → blocked_until ≤ sekarang?
  → actions.UnblockDevice(source "timer") → blocked_until = NULL ; control_actions unblock ; activity_logs
```

- Batas waktu disimpan di database, jadi tetap berlaku setelah restart agent/laptop; bila agent mati saat batas lewat, buka blokir terjadi pada tick pertama setelah hidup lagi.
- Timer hanya membuka blokir yang **ia pasang sendiri**: blokir permanen ("Blokir") menyetel `blocked_until = NULL`, dan blokir sementara ditolak bila perangkat sudah diblokir permanen. Perangkat yang diblokir langsung di web modem juga tidak punya `blocked_until`, jadi tidak pernah dibuka otomatis.
- "Buka sekarang" = buka blokir manual (mengosongkan `blocked_until`), sehingga timer tidak mengantrekan unblock kedua.
- Ketepatan: ±30 dtk (tick) + ≤15 dtk (router-cycle) → umumnya < 1 menit dari jam yang ditampilkan.
- Perangkat di belakang extender/repeater tidak bisa diblokir: modem hanya melihat MAC extender. Halaman perangkat menampilkan peringatan ini.
- Perubahan nama perangkat (alias) dicatat di Log aktivitas (kategori `perangkat`).

## 7. DNS logger

```
klien → <IP laptop>:53 (agent, miekg/dns, UDP+TCP)
      → Query{waktu, IP klien, domain, tipe} ke buffer (abaikan .arpa/.local/.lan/.home & nama tanpa titik)
        — dicatat SEBELUM cache, jadi jawaban dari cache tetap masuk riwayat situs
      → cache memori: ada & belum kedaluwarsa → jawab langsung (TTL dihitung mundur)
      → tidak ada → DNS_UPSTREAM berurutan (DNS ISP, lalu modem); gagal/timeout 2 dtk,
        SERVFAIL atau REFUSED → coba upstream berikutnya → jawaban disimpan ke cache
flush 5 dtk → cocokkan IP klien ke perangkat (devices.ip, last_seen_at terbaru)
            → perangkat dns_log_excluded=true: dilewati (tidak disimpan)
            → dns_queries (mac & port/SSID ikut dicatat)
rollup 5 mnt → dns_daily (per hari, IP, MAC, domain: jumlah, first_at, last_at)
```

- Klien memakai DNS ini karena DHCP modem membagikan `<IP laptop>` sebagai DNS utama dan modem sebagai cadangan.
- Bila buffer penuh, query dibuang (tetap diteruskan) dan peringatan dicatat.
- Cache (`support/dnslog/cache.go`, ADR-012): TTL mengikuti record terkecil, dibatasi `DNS_CACHE_MIN_TTL`..`DNS_CACHE_MAX_TTL`; NXDOMAIN/jawaban kosong disimpan maks. `DNS_CACHE_NEG_TTL` (atau SOA minimum bila lebih kecil); SERVFAIL, REFUSED dan jawaban terpotong tidak disimpan. Maks. `DNS_CACHE_SIZE` jawaban; bila penuh, yang kedaluwarsa dibuang lalu yang paling dekat kedaluwarsa. Cache hilang saat agent restart.
- Perangkat dengan DNS manual/Private DNS (DoH/DoT), atau yang memakai DNS cadangan, tidak tercatat.

## 8. Model data

Semua timestamp disimpan dalam UTC (kolom `timestamp` tanpa zona); tampilan dikonversi ke `WIFIMON_TIMEZONE`.

| Tabel | Kolom penting | Keterangan |
|---|---|---|
| `users` | email, password (hash), remember_token | Login web |
| `device_groups` | name (unik) | Grup bebas (mis. "Anak") |
| `devices` | mac (unik), alias, host_name, ip, port (SSID1/SSID2/SSID5/LANx), ip_type, device_group_id, online, random_mac, rssi, blocked, **blocked_until** (batas blokir sementara, NULL = tidak ada timer), **dns_log_excluded**, first_seen_at, last_seen_at | Satu baris per MAC; MAC acak (bit locally-administered) ditandai |
| `schedules` | ssid_slot, day_of_week (0=Min), starts_at, ends_at ("HH:MM"), enabled | Jendela nyala |
| `holiday_settings` | day_of_week **atau** date, label | Libur mingguan / tanggal |
| `overrides` | ssid_slot, enabled, starts_at, ends_at, note, user_id, cancelled_at | Override manual sementara |
| `settings` | key, value | Nilai kunci-nilai aplikasi |
| `control_actions` | kind (ssid_on/ssid_off/block/unblock), target, source, status (pending/done/dry_run/failed), reason, error, user_id, executed_at | Antrean & jejak audit perintah modem |
| `activity_logs` | level, category, message, created_at | Log yang tampil di halaman Log |
| `traffic_samples` | source (wan/ssidN), sampled_at, down/up_counter, down/up_bytes, down/up_bps, interval_seconds | Sampel mentah 14 hari |
| `traffic_hourly` | source, hour, bytes, avg/max bps, samples | Rollup per jam |
| `dns_queries` | queried_at, client_ip, mac, port, domain, qtype | Query mentah (`DNS_RETENTION_DAYS`) |
| `dns_daily` | day, client_ip, mac, port, domain, queries, first_at, last_at | Rollup harian, 1 tahun |
| `sessions`, `cache`, `jobs` … | | Bawaan framework |

Migrasi (maju saja): `0001_*` (bawaan), `2026_12_08_000000_create_wifimon_tables`, `2026_12_09_000000_add_dns_log_excluded_to_devices`, `2026_12_09_010000_add_blocked_until_to_devices`.

### Penghitungan bandwidth

Selisih counter antar sampel. Counter per SSID 32-bit: bila turun dianggap **wrap** (`cur + 2^32 − prev`). Counter WAN 64-bit (`High<<32 + Low`): bila turun dianggap **reset** (reboot modem) dan sampel tidak dihitung.

## 9. Rute web

| Metode | Path | Handler |
|---|---|---|
| GET/POST | `/login` | sessions |
| POST | `/logout` | sessions.Destroy |
| GET | `/` | dashboard |
| GET | `/perangkat`, `/perangkat/{device}` | devices.Index/Show |
| PUT | `/perangkat/{device}` | devices.Update (alias, grup) |
| POST/DELETE | `/perangkat/{device}/blokir` | deviceblocks (POST `minutes` = 0 permanen, 5/30/60 sementara) |
| POST/DELETE | `/perangkat/{device}/abaikan-situs` | devicednslog (jangan catat / catat lagi) |
| DELETE | `/perangkat/{device}/riwayat-situs` | devicehistory (hapus riwayat) |
| GET/POST, DELETE | `/jadwal`, `/jadwal/{schedule}` | schedules |
| PUT/POST, DELETE | `/jadwal/libur`, `/jadwal/libur/{holiday}` | holidays |
| POST, DELETE | `/override`, `/override/{override}` | overrides |
| GET | `/bandwidth`, `/situs`, `/log` | bandwidth, sites, activity |
| GET/PUT | `/akun/password` | passwords |

Semua kecuali login memerlukan sesi. Form memakai CSRF token. Login gagal dibatasi 5/menit per akun+IP dan 30/jam per akun (`go.laravel.com/rate`, cache database) dan setiap kegagalan dicatat di Log aktivitas (kategori `login`).
