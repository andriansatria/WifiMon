# Changelog

Format mengikuti [Keep a Changelog](https://keepachangelog.com/). Waktu = WIB. Belum ada tag versi; acuan = commit.

## [Unreleased]

### Ditambahkan (13 Des 2026)
- **Cache DNS** di forwarder WifiMon (`support/dnslog/cache.go`): jawaban disimpan di memori sesuai TTL record (dibatasi `DNS_CACHE_MIN_TTL`/`DNS_CACHE_MAX_TTL`), NXDOMAIN/jawaban kosong maks. `DNS_CACHE_NEG_TTL`, maks. `DNS_CACHE_SIZE` jawaban (0 = mati). Query dari cache tetap tercatat di riwayat situs (ADR-012).
- `DNS_UPSTREAM` menerima daftar dipisah koma yang dicoba berurutan (timeout 2 dtk per upstream; SERVFAIL/REFUSED → upstream berikutnya). Produksi: DNS ISP dulu, modem terakhir sebagai cadangan.

### Keamanan
- 13 Des 2026: toolchain Go dikunci ke `go1.27.5` (`toolchain` di `go.mod`) dan `golang.org/x/net` v0.64.0 — menutup 6 kerentanan pustaka standar (GO-2026-7037/7038/7039/7049/7051/7052) yang membuat `govulncheck` menghentikan deploy.
- Login dibatasi: maks. 5 gagal/menit per akun+perangkat dan 30 gagal/jam per akun; setelah itu ditolak sementara ("Terlalu banyak percobaan login"). Setiap login gagal dicatat di Log aktivitas (kategori `login`). Temuan audit: halaman login terjangkau dari semua SSID rumah.

### Ditambahkan
- `4b899c6` — **Matikan sementara** per perangkat di halaman Perangkat: 5 menit, 30 menit, 1 jam, atau Blokir (permanen). Batas disimpan di `devices.blocked_until` (migrasi `2026_12_09_010000_add_blocked_until_to_devices`) dan dibuka otomatis oleh tick agent `wifimon-block-expiry` (30 dtk), tahan restart. Lencana "Diblokir s/d HH:MM", tombol "Buka sekarang", peringatan perangkat di belakang extender. Timer tidak pernah membuka blokir permanen atau blokir dari web modem (ADR-011). Blokir, buka manual, dan buka otomatis dicatat di Log aktivitas.
- `4b899c6` — Ganti nama perangkat dicatat di Log aktivitas (kategori `perangkat`, nama lama → baru).
- `deploy.ps1` menjalankan `govulncheck ./...` sebelum build dan berhenti bila ada library Go rentan (`-SkipVulnCheck` untuk melewati).
- Dokumentasi: README, `docs/` (arsitektur, driver modem, operasional, keputusan, pengujian), changelog.
- `docs/DEVELOPER-GUIDE.md`: panduan programmer (anatomi vs Laravel PHP, alur override Jadwal, agent/driver/DNS, data, resep, konvensi, glosarium) dan komentar godoc paket/fungsi utama (tanpa perubahan perilaku).

## 2026-12-09

### Ditambahkan
- `e81a5da` 00:23 — Sakelar per perangkat **"Jangan catat riwayat situs"** (`devices.dns_log_excluded`), tombol "Hapus riwayat perangkat ini", penanda "Perangkat ini" dan lencana "Tak dicatat". Migrasi `2026_12_09_000000_add_dns_log_excluded_to_devices`. Di-deploy 00:23.

### Diubah (operasional)
- `4fb0f48` 00:05 — Catatan: `WIFIMON_ROUTER_WRITE=true` di produksi sejak 00:02 (jadwal SSID anak + blokir MAC, disetujui pemilik).

## 2026-12-08

### Ditambahkan
- `7cb039a` 23:53 — Dokumentasi DNS lewat WifiMon (opsi A) + cara mengembalikan.
- `f3ad1ee` 23:49 — Dokumentasi task backup & pengaturan daya.
- `6556af0` 23:43 — Skrip deploy Windows (WinSW: `wifimon-web`, `wifimon-agent`), skrip backup pg_dump, `ROUTER_CREDENTIALS_FILE`.
- `0d2fbeb` 23:40 — Halaman ganti password (`/akun/password`).
- `9256665` 23:30 — Dokumentasi akses dari HP (LAN).
- `a8795a3` 23:23 — Halaman UI (dashboard, perangkat, jadwal, bandwidth, situs, log), tes fitur, DEV-NOTES.
- `3654147` 23:05 — Driver modem Huawei, poller, penjadwal, antrean kontrol, DNS logger, tabel WifiMon.
- `f09c6ff` 22:54 — Kerangka Laravel for Go (`laravel new --go`).

### Perbaikan / insiden
- Server hanya dengar 127.0.0.1 → tidak bisa dari HP: bind `0.0.0.0`, profil Private, aturan firewall LAN.
- Aturan BLOCK otomatis Windows untuk `wifimon.exe` / `wifimon.new.exe` → dinonaktifkan (dengan persetujuan).
- Error 500 setelah view baru dipakai binary lama → produksi dipindah ke folder rilis terpisah.
- Task backup gagal sebagai SYSTEM (`%USERPROFILE%` berbeda) → argumen path eksplisit.
