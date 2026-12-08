# WifiMon — catatan pengembangan (Stage 3)

Status per 9 Des 2026. Dokumentasi lengkap: README.md dan folder `docs/`. Framework: Laravel for Go v0.2.0 (beta), dibuat dengan `laravel new WifiMon --go`
(Laravel CLI 0.5.2). UI memakai `html/template` + htmx + Tailwind v4 + Chart.js (React/Inertia bawaan dihapus).

## Yang sudah jalan

| Bagian | Status |
|---|---|
| Driver modem HG8145X6 (`support/router/huawei.go`) | Baca: login, daftar perangkat, stasiun Wi-Fi (RSSI), status SSID, counter WAN (64-bit) & per SSID (32-bit), daftar MAC filter, logout. Sudah diuji langsung ke modem (read-only). |
| Antrean sesi modem (`router.Queue`) | Satu sesi admin pada satu waktu, selalu logout. Jika modem menjawab "user lain sudah login" (s1321) agent mundur 3 menit (`ROUTER_BUSY_BACKOFF`), tidak memaksa. |
| Agent (`laravel wifimon:agent`) | Tick 15 dtk: siklus modem tiap `WIFIMON_TRAFFIC_INTERVAL` (45 dtk), daftar perangkat tiap `WIFIMON_DEVICE_INTERVAL` (90 dtk), eksekusi antrean kontrol. Tick 60 dtk: rekonsiliasi jadwal. Rollup tiap 5 menit, pembersihan tiap jam. |
| Jadwal SSID anak | Prioritas: override manual > libur (mingguan default Sabtu+Minggu, atau tanggal) nyala seharian > jendela nyala hari kerja > nyala (default). Bila status modem beda dari keputusan, dibuat `control_actions`. |
| Blokir MAC per perangkat | Tombol di halaman perangkat → `control_actions` → agent. |
| Bandwidth | `traffic_samples` (selisih + bps, menangani wrap 32-bit & reset), rollup `traffic_hourly`. Sampel mentah disimpan 14 hari. |
| DNS logger (`support/dnslog`) | Forwarder UDP/TCP (miekg/dns) → `DNS_UPSTREAM`. Mencatat waktu, IP klien, domain, tipe; ditandai MAC & SSID perangkat dari poll terakhir. Abaikan `.arpa/.local/.lan/.home` dan nama tanpa titik. Mentah 30 hari (`DNS_RETENTION_DAYS`), rollup harian `dns_daily` 1 tahun. Diuji lokal di `127.0.0.1:15353`. |
| Halaman | Login, Dashboard (auto-refresh 30 dtk), Perangkat + detail (nama penanda, grup, situs 7 hari, blokir, "jangan catat riwayat situs" + hapus riwayat, penanda "perangkat ini"), Jadwal (jendela nyala, libur mingguan, tanggal libur, override), Bandwidth (1j/6j/24j/7h), Riwayat situs (filter perangkat/SSID/domain/rentang), Log aktivitas. Responsif HP. |
| Tes | `go test ./...` — 11 tes fitur + unit parser/guard/queue/DNS. Semua memakai `ROUTER_DRIVER=fake`; tidak ada tulis ke modem. |

## Yang masih DRY-RUN

Semua penulisan ke modem lewat `router.Guard`. Selama `WIFIMON_ROUTER_WRITE=false` (default) driver **tidak dipanggil**:
aksi dicatat dengan status **Dry-run** di Log aktivitas.

- `SetSSIDEnabled` — `set.cgi?y=...WLANConfiguration.N`, body `y.Enable=0|1` + token (sesuai uji 8 Des).
- `Block` — `add.cgi` WLANMacFilter per SSID (`WIFIMON_BLOCK_SSID_SLOTS`, default 1,2,5) lalu `WlanMacFilterRight=1`; menolak bila mode filter whitelist.
- `Unblock` — `del.cgi` entri MAC tsb; bila daftar kosong → `WlanMacFilterRight=0`.

Menyalakan tulis = ubah `.env` jadi `WIFIMON_ROUTER_WRITE=true` dan restart agent. **Perlu konfirmasi terpisah dari pemilik untuk tiap fitur sebelum dinyalakan.**
Catatan: aksi dry-run lama tidak dikirim ulang; setelah write aktif, rekonsiliasi menit berikutnya membuat aksi baru bila status modem masih beda. Dalam dry-run, aksi yang sama paling sering dicatat tiap 30 menit.

## Cara menjalankan

Prasyarat: Go 1.27, Node 22+, PostgreSQL (lihat `.env.example`). Kredensial modem **hanya** di environment user Windows (`ROUTER_USER`, `ROUTER_PASS`), tidak di `.env`.

```sh
cp .env.example .env          # isi DATABASE_URL, APP_KEY (laravel key:generate), WIFIMON_SSID_NAMES
npm install && npm run build
laravel migrate
laravel user:create --email you@example.com --name "Nama"   # password acak dicetak sekali
laravel router:probe          # uji baca modem sekali (hanya angka, tanpa MAC/IP)
laravel dev                   # server + agent + vite (hot reload)
```

Tanpa `laravel dev`: `go build -o wifimon.exe .` lalu jalankan dua proses:
`wifimon.exe serve --host 127.0.0.1 --port 8088` dan `wifimon.exe wifimon:agent`.
Hanya **satu** agent boleh jalan (satu sesi modem).

Akses dari HP (WiFi rumah): jalankan server dengan `--host 0.0.0.0`, profil WiFi Windows harus **Private**, dan aturan firewall masuk TCP 8088 khusus profil Private dari `192.168.100.0/24`. Lalu buka `http://<IP-laptop>:8088`. IP laptop dari DHCP bisa berubah; sebaiknya dibuat tetap.

## Catatan penting

- **Riwayat situs hanya terisi untuk perangkat yang memakai DNS WifiMon.** Default dengar di `127.0.0.1:15353` (uji lokal saja;
  port 5353 dipakai mDNS Windows). Untuk dipakai HP: set `DNS_LISTEN=<IP laptop>:53`, izinkan di firewall, laptop perlu IP tetap,
  lalu atur DNS manual di HP (opsi B di FINDINGS) atau DNS DHCP modem (opsi A — mengubah modem, perlu persetujuan). DoH/Private DNS di HP harus dimatikan.
- MAC acak (privasi) ditandai "acak" di daftar perangkat; blokir & riwayat per perangkat hanya konsisten bila MAC acak dimatikan untuk jaringan tsb di HP.
- Modem bisa mencantumkan MAC yang sama dua kali; poller menggabungkannya (yang online dipakai).
- Selama agent jalan, login admin lewat browser ke modem bisa sesekali ditolak (sesi agent hanya beberapa detik). Sebaliknya, bila Anda login di browser, agent menunggu.
- Label SSID di UI dari `WIFIMON_SSID_NAMES` (mis. `1=Rumah,2=Rumah-anak,5=Rumah_5G`), tidak ditulis di kode.
- Sebelum push: `gitleaks git .` (terpasang lewat `go install`, di `%USERPROFILE%gobin`) + grep manual untuk MAC, IP perangkat, dan nama SSID.

## Hal terbuka

1. ~~Persetujuan `WIFIMON_ROUTER_WRITE`~~ — aktif sejak 9 Des 2026 00:02.
2. DNS: opsi A sudah aktif (lihat bagian "DNS lewat WifiMon").
3. ~~Layanan Windows~~ — terpasang (lihat docs/OPERATIONS.md).
4. Ganti password: menu gembok di samping tombol keluar (`/akun/password`). Tambah user: `laravel user:create`.
5. Jendela jadwal per grup/perangkat (saat ini hanya SSID anak); blokir terjadwal per perangkat (mis. TV) belum ada.
6. Repeater pihak ketiga tidak terkelola modem; klien di belakangnya terlihat sebagai IP repeater saja.

## Production di laptop (Windows)

- Salinan rilis terpisah di `%USERPROFILE%\wifimon-app` (exe + `public/` + `.env` production), sehingga edit di repo tidak mengganggu aplikasi yang sedang jalan.
- Dua layanan Windows lewat WinSW: `wifimon-web` (`serve --host 0.0.0.0 --port 8088`) dan `wifimon-agent`. Start otomatis (delayed), restart bila gagal, log bergulir di `wifimon-app\storage\logs`.
- Layanan berjalan sebagai LocalSystem sehingga tidak melihat env user; kredensial modem dibaca dari `ROUTER_CREDENTIALS_FILE` (file `KEY=value` di folder secrets, ACL terbatas).
- Pasang/perbarui: `deploy\windows\deploy.ps1` (PowerShell Admin; pertama kali dengan `-WinSW <path WinSW-x64.exe>`).
- Backup harian: tugas Task Scheduler "WifiMon Backup" (SYSTEM, 02:00) menjalankan `deploy\windows\backup.ps1` dengan `-EnvFile` dan `-BackupDir` eksplisit (SYSTEM punya `%USERPROFILE%` sendiri). pg_dump format custom, simpan 14 hari.
- Laptop tidak tidur/hibernasi saat dicolok listrik (`powercfg /change standby-timeout-ac 0` dan `hibernate-timeout-ac 0`), dan menutup layar saat dicolok tidak melakukan apa-apa (`powercfg /setacvalueindex SCHEME_CURRENT SUB_BUTTONS LIDACTION 0`).
- `WIFIMON_ROUTER_WRITE=true` di `.env` rilis sejak 9 Des 2026 00:02 (disetujui pemilik: kontrol SSID anak + blokir MAC). Kembali ke dry-run: set `false` lalu restart `wifimon-agent` dan `wifimon-web`.

## DNS lewat WifiMon (opsi A, aktif sejak 8 Des 2026)

- Agent produksi mendengarkan DNS di `0.0.0.0:53` (`DNS_LISTEN` di `.env` rilis), diteruskan ke modem. Firewall: aturan "WifiMon DNS 53 UDP/TCP (LAN)", hanya profil Private dan subnet LAN.
- Modem: reservasi DHCP statis untuk laptop (IP tetap), dan DNS pool utama DHCP = `<IP laptop>,<IP modem>` (`set.cgi?z=...LANHostConfigManagement`, hanya `z.X_HW_DNSList`). Nilai lama: kosong (klien memakai modem).
- Perangkat memakai DNS baru setelah tersambung ulang ke WiFi atau saat lease DHCP diperbarui (lease 24 jam).
- DNS cadangan = modem: bila laptop mati, internet tetap jalan, tetapi sebagian query bisa lewat cadangan dan tidak tercatat.
- Mengembalikan: kosongkan DNS di halaman DHCP modem (atau skrip discovery `s6-dhcp-dns.js --revert`), hapus reservasi statis di halaman Static DHCP, lalu set `DNS_LISTEN` kembali ke `127.0.0.1:15353` dan restart `wifimon-agent`.
