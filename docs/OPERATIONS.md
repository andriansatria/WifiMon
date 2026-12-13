# Runbook operasional (Windows)

Nilai spesifik rumah (IP laptop, MAC, nama SSID, lokasi secret) **tidak** ada di sini; disimpan di runbook privat di luar repo.
Placeholder: `<IP-laptop>` (mis. 192.168.100.x), `<user>` = profil Windows.

## 1. Topologi produksi

| Hal | Nilai |
|---|---|
| Folder rilis | `%USERPROFILE%\wifimon-app` — `wifimon.exe`, `public/`, `.env` produksi, `storage/logs`, file WinSW |
| Repo pengembangan | terpisah; edit di repo tidak memengaruhi aplikasi yang jalan (view dibaca dari disk saat runtime) |
| Layanan | `wifimon-web` ("WifiMon Web": `serve --host 0.0.0.0 --port 8088`), `wifimon-agent` ("WifiMon Agent": `wifimon:agent`) |
| Pembungkus | WinSW 2.12, LocalSystem, Automatic (delayed), bergantung `postgresql-x64-18`, restart saat gagal 10/30/60 dtk |
| Database | PostgreSQL 18 lokal (`DATABASE_URL` di `.env` rilis) |
| Kredensial modem | `ROUTER_CREDENTIALS_FILE` → file `KEY=value` di folder secrets dengan ACL terbatas (LocalSystem tidak melihat env user) |
| Akses | `http://<IP-laptop>:8088` dari WiFi rumah (firewall: profil **Private**, subnet LAN). Dari luar rumah lewat **Tailscale**: `http://<nama-tailscale>:8088`; aturan firewall terpisah TCP 8088 hanya dari `100.64.0.0/10` dan `fd7a:115c:a1e0::/48`; nama/IP Tailscale didaftarkan di `APP_TRUSTED_HOSTS` (host lain dijawab 400). Port DNS 53 tidak dibuka ke Tailscale |
| DNS | Agent dengar `0.0.0.0:53`, cache memori, diteruskan ke DNS ISP (`DNS_UPSTREAM`, berurutan) dengan modem sebagai upstream terakhir |
| Daya | Dicolok **dan** baterai: tidak tidur/hibernasi otomatis, tutup layar = tidak melakukan apa-apa (`powercfg /set{ac,dc}valueindex SCHEME_CURRENT SUB_SLEEP STANDBYIDLE 0`, `... SUB_BUTTONS LIDACTION 0`, lalu `powercfg /setactive SCHEME_CURRENT`). Baterai kritis tetap Hibernate agar database tidak mati mendadak |

## 2. Deploy / update

Dari PowerShell **Administrator** di folder repo:

```powershell
go test ./...
powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1            # update
powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1 -WinSW C:\path\WinSW-x64.exe   # pemasangan pertama
```

Yang dilakukan skrip:

0. `govulncheck ./...`: cek library Go terhadap database celah resmi Go (butuh internet). Bila ada library rentan yang terpakai, deploy **berhenti** sebelum apa pun diubah. Perbaiki dengan `go get <modul>@<versi perbaikan>`, tes, lalu deploy ulang. Lewati (mis. sedang offline) dengan `-SkipVulnCheck`. Pasang sekali: `go install golang.org/x/vuln/cmd/govulncheck@latest`.
1. `npm run build` (aset) dan `go build -trimpath -o <rilis>\wifimon.next.exe`.
2. Stop kedua layanan → ganti `wifimon.exe` dengan `wifimon.next.exe` → mirror `public/`.
3. `wifimon.exe migrate --force`.
4. Salin XML layanan, pasang bila belum ada, start. Jeda layanan ±5–10 dtk.

**Path exe harus tetap `wifimon.exe`.** Windows Firewall membuat aturan BLOCK per-program saat exe baru pertama kali membuka port dan prompt tidak dijawab (layanan tidak bisa menjawab prompt), dan aturan block menang atas allow. Jangan menjalankan server produksi dari nama exe lain. Skrip deploy tidak pernah menyentuh modem atau `WIFIMON_ROUTER_WRITE`.

Rollback kode: checkout commit sebelumnya lalu deploy ulang. Migrasi hanya maju; kolom tambahan tidak mengganggu versi lama.

## 3. Mengubah konfigurasi

Edit `<rilis>\.env`, lalu restart layanan terkait:

```powershell
Restart-Service wifimon-agent      # interval, DNS, write mode, kredensial
Restart-Service wifimon-web        # APP_URL, sesi, tampilan write mode
```

### Mode tulis modem

- Nyalakan: `WIFIMON_ROUTER_WRITE=true` → restart **kedua** layanan. Hanya dengan persetujuan pemilik.
- Kembali ke dry-run: `false` → restart kedua layanan. Aksi dry-run lama tidak dikirim ulang; rekonsiliasi berikutnya membuat aksi baru bila perlu.

## 4. Backup & restore

Task Scheduler **"WifiMon Backup"** (SYSTEM, harian 02:00):

```powershell
powershell -ExecutionPolicy Bypass -File <repo>\deploy\windows\backup.ps1 -EnvFile <secrets>\postgres.env -BackupDir %USERPROFILE%\wifimon-backups
```

`pg_dump --format=custom --no-owner` → `wifimon-YYYYMMDD-HHmm.dump`, simpan 14 hari. `-EnvFile` dan `-BackupDir` wajib eksplisit karena `%USERPROFILE%` milik SYSTEM berbeda.

Cek: `Get-ScheduledTaskInfo 'WifiMon Backup'` → `LastTaskResult` 0.

Restore (hentikan agent & web dulu):

```powershell
Stop-Service wifimon-agent, wifimon-web
# muat PGHOST/PGPORT/PGUSER/PGPASSWORD dari postgres.env ke environment
& 'C:\Program Files\PostgreSQL\18\bin\pg_restore.exe' --clean --if-exists --no-owner -d wifimon <file.dump>
Start-Service wifimon-web, wifimon-agent
```

Uji restore ke database lain dulu bila ragu: `createdb wifimon_restore` lalu `pg_restore -d wifimon_restore`.

## 5. Log

| Log | Lokasi |
|---|---|
| Layanan (stdout/stderr) | `<rilis>\storage\logs\wifimon-web.*.log`, `wifimon-agent.*.log` (bergulir 5 MB × 5) |
| Aktivitas aplikasi | Halaman **Log** (`/log`) — tabel `activity_logs` |
| Perintah modem | Halaman perangkat / Log, tabel `control_actions` |

## 6. Pemeriksaan kesehatan cepat

```powershell
Get-Service wifimon-web, wifimon-agent                         # Running
curl.exe -s -o NUL -w "%{http_code}" http://<IP-laptop>:8088/login   # 200
nslookup example.com <IP-laptop>                               # ada jawaban
```

Di aplikasi: kartu modem di dashboard ("Baca terakhir berhasil") < 2 menit lalu; halaman Situs bertambah.

## 7. Troubleshooting

| Gejala | Penyebab umum | Tindakan |
|---|---|---|
| HP tidak bisa membuka `:8088` | Server bind ke 127.0.0.1; profil jaringan Public; aturan firewall | `.env` rilis `SERVER_HOST=0.0.0.0`, `SERVER_PORT=8088`; profil WiFi **Private**; aturan allow TCP 8088 Private dari subnet LAN |
| Sempat bisa lalu tidak bisa | Windows membuat aturan **Block** otomatis untuk `wifimon.exe` (atau nama exe lain) | `Get-NetFirewallRule \| ? DisplayName -match wifimon` → nonaktifkan aturan Block (`Disable-NetFirewallRule`) — setelah persetujuan pemilik |
| Error 500 "no route is named …" setelah edit kode | View baru dibaca oleh binary lama | Jangan jalankan produksi dari folder repo; deploy lewat skrip |
| Agent "modem sibuk" terus | Ada yang login web admin modem / sesi menggantung | Logout dari browser; tunggu backoff 3 menit; sesi modem kedaluwarsa sendiri |
| Riwayat situs kosong untuk perangkat | Perangkat belum memperbarui DHCP; memakai DNS cadangan; DNS manual; **Private DNS/DoH** aktif; perangkat diset "jangan catat" | Sambung ulang WiFi; matikan Private DNS di HP; cek sakelar di halaman perangkat. Query muncul setelah flush ±5 dtk |
| Query DNS gagal semua | Agent mati / port 53 dipakai proses lain | Cek layanan & log agent; klien otomatis memakai DNS cadangan (modem) |
| Situs baru pindah IP tapi masih dibuka ke alamat lama | Jawaban lama masih di cache (maks. `DNS_CACHE_MAX_TTL`) | Tunggu TTL habis atau `Restart-Service wifimon-agent` (mengosongkan cache) |
| Backup `LastTaskResult` ≠ 0 | Path env/backup salah untuk SYSTEM | Pakai argumen eksplisit (§4) |
| Perangkat "Diblokir s/d HH:MM" tidak terbuka tepat waktu | Agent mati/restart, atau modem sibuk (s1321) saat batas lewat | Cek `Get-Service wifimon-agent`; buka blokir otomatis jalan pada tick pertama setelah agent hidup (±30 dtk) + siklus router. Darurat: tombol "Buka sekarang" |
| Blokir tidak berpengaruh | Perangkat di belakang extender (modem hanya melihat MAC extender) atau HP berganti MAC acak | Blokir lewat aplikasi extender, atau matikan MAC acak di HP untuk WiFi rumah |
| Banyak "Login gagal" di Log | Salah ketik berulang atau ada yang menebak password | Setelah 5 gagal/menit login ditolak sementara (30/jam per akun); ganti password bila asal tidak dikenal |
| Laptop mati | Internet tetap jalan (DNS cadangan), tidak ada log/jadwal | Jadwal berlanjut saat agent hidup lagi (rekonsiliasi ≤ 1 menit) |
| Listrik padam | Modem (tanpa baterai) ikut mati → internet & WiFi hilang; laptop jalan dengan baterai tetapi tidak bisa mengirim apa pun ke luar | UPS kecil 12 V untuk modem bila ingin tetap online; laptop hibernasi di baterai kritis (2%) |

## 8. DNS lewat WifiMon (opsi A)

Perubahan modem (sekali, dengan persetujuan pemilik, 8 Des 2026 ±23:53 WIB):

1. Reservasi DHCP statis: MAC laptop → `<IP-laptop>`.
2. DNS pool DHCP utama: `<IP-laptop>,192.168.100.1` (sebelumnya kosong = klien memakai modem).

Klien memakai DNS baru setelah sambung ulang atau perpanjangan lease (24 jam).

**Upstream & cache (13 Des 2026, ADR-012).** Di `.env` rilis:

```
DNS_UPSTREAM=<DNS ISP 1>:53,<DNS ISP 2>:53,192.168.100.1:53   # berurutan; modem terakhir
DNS_CACHE_SIZE=5000        # 0 = cache mati
DNS_CACHE_MIN_TTL=10       # detik
DNS_CACHE_MAX_TTL=3600
DNS_CACHE_NEG_TTL=30
```

Setelah mengubah: `Restart-Service wifimon-agent` (perlu PowerShell admin). Selama restart (±beberapa detik) klien memakai DNS cadangan dari DHCP (modem). Mengembalikan ke perilaku lama: `DNS_UPSTREAM=192.168.100.1:53` dan `DNS_CACHE_SIZE=0`, lalu restart agent. Hati-hati: binary sebelum ADR-012 tidak mengerti daftar dipisah koma — ubah `.env` dan deploy binary baru bersamaan.

**Mengembalikan:** kosongkan DNS di halaman DHCP modem (atau skrip discovery `s6-dhcp-dns.js --revert`), hapus reservasi statis, set `DNS_LISTEN=127.0.0.1:15353` di `.env` rilis, restart `wifimon-agent`, lalu nonaktifkan aturan firewall DNS.

## 9. Pengguna

- Tambah user: `wifimon.exe user:create --email … --name …` (dari folder rilis; password acak dicetak sekali).
- Ganti password: menu gembok → `/akun/password`. Sesi lain user tsb otomatis keluar.
