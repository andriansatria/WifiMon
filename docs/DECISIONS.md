# Catatan keputusan (ADR)

Format: konteks → keputusan → konsekuensi. Tanggal = WIB.

## ADR-001 Laravel for Go + PostgreSQL, UI server-rendered (8 Des 2026)

- **Konteks:** aplikasi kecil, satu laptop, perlu proses latar yang panjang (poller, DNS server) dan web UI yang ringan di HP.
- **Keputusan:** Laravel for Go v0.2.0 (beta) → satu binary Go untuk web + agent + CLI; PostgreSQL lokal; html/template + htmx + Tailwind + Chart.js. Starter React/Inertia dihapus.
- **Konsekuensi:** deploy = satu exe + `public/`; framework beta → kunci versi di `go.mod`, rujuk dokumen versi terpasang. View dibaca dari disk saat runtime, jadi rilis harus dipisah dari repo (lihat ADR-008).

## ADR-002 Driver HTTP langsung, bukan otomasi browser (8 Des 2026)

- **Konteks:** modem tidak punya API resmi; UI admin berbasis halaman ASP + `set.cgi`.
- **Keputusan:** replikasi alur login/token dan request form dengan HTTP biasa (`support/router/huawei.go`).
- **Konsekuensi:** cepat (sesi beberapa detik), tanpa Chromium; rapuh terhadap update firmware → semua parsing terpusat di `parse.go`, diuji dengan contoh halaman sintetis.

## ADR-003 Satu agent, satu sesi modem, tidak pernah memaksa (8 Des 2026)

- **Konteks:** modem hanya menerima satu sesi admin; login kedua → s1321.
- **Keputusan:** semua akses modem lewat `router.Queue` di proses agent tunggal; selalu logout; saat s1321 mundur 180 dtk.
- **Konsekuensi:** pemilik tetap bisa login ke modem lewat browser kapan saja (agent mengalah); data bisa tertunda beberapa menit selama itu.

## ADR-004 Dry-run default, tulis per persetujuan (8 Des 2026)

- **Konteks:** salah tulis ke modem bisa memutus internet seluruh rumah.
- **Keputusan:** `router.Guard` + `WIFIMON_ROUTER_WRITE=false` default; aksi dicatat sebagai dry-run. Menyalakan tulis butuh persetujuan eksplisit pemilik per fitur.
- **Konsekuensi:** fitur bisa diamati dulu di Log aktivitas. Tulis dinyalakan 9 Des 2026 00:02 untuk jadwal SSID anak + blokir MAC.

## ADR-005 Kendali anak lewat SSID khusus terjadwal, bukan blacklist MAC (8 Des 2026)

- **Konteks:** uji blokir 8 Des: HP dengan MAC acak langsung tersambung lagi dengan MAC baru. Jadwal WiFi bawaan modem mematikan semua SSID.
- **Keputusan:** perangkat anak memakai SSID terpisah (slot 2); WifiMon menyalakan/mematikan SSID itu sesuai jadwal (prioritas: override > tanggal libur > libur mingguan > jendela > default nyala). Blokir MAC tetap ada sebagai alat tambahan.
- **Konsekuensi:** tidak bergantung MAC; perangkat yang tahu password SSID utama bisa menghindar → password SSID utama tidak dibagikan ke anak.

## ADR-006 Riwayat situs lewat DNS forwarder; DNS dibagikan DHCP dengan cadangan modem (8 Des 2026)

- **Konteks:** modem tidak menyimpan daftar domain; DNS per SSID tidak didukung firmware ini (pool kedua hanya via Option 60).
- **Keputusan:** agent menjalankan DNS forwarder yang mencatat query; DHCP modem membagikan `<IP laptop>` sebagai DNS utama dan modem sebagai cadangan (opsi A). Laptop diberi reservasi IP statis.
- **Konsekuensi:** semua perangkat (bukan hanya anak) melewati laptop; bila laptop mati internet tetap jalan via cadangan, tetapi sebagian query tidak tercatat. Private DNS/DoH di perangkat melewati logger. Data sensitif → hanya LAN, retensi 30 hari mentah.

## ADR-007 Akses hanya LAN (8 Des 2026)

- **Keputusan:** server dengar `0.0.0.0:8088`, firewall hanya profil Private + subnet LAN; tidak ada port forward / akses internet. HTTP tanpa TLS di LAN.
- **Konsekuensi:** tidak bisa dibuka dari luar rumah; password login wajib kuat, halaman ganti password disediakan.

## ADR-008 Produksi sebagai layanan Windows dari folder rilis terpisah (8 Des 2026)

- **Konteks:** insiden 500 karena view baru dibaca binary lama; prompt firewall untuk exe baru tidak bisa dijawab oleh layanan.
- **Keputusan:** WinSW (`wifimon-web`, `wifimon-agent`) dari `%USERPROFILE%\wifimon-app`; deploy lewat skrip yang selalu memakai path exe yang sama; backup harian pg_dump; laptop tidak tidur saat dicolok.
- **Konsekuensi:** mulai otomatis setelah reboot; jeda singkat saat deploy.

## ADR-009 Pengecualian riwayat situs per perangkat (9 Des 2026)

- **Konteks:** pemilik ingin perangkatnya sendiri tidak tercatat.
- **Keputusan:** kolom `devices.dns_log_excluded`; query dari IP perangkat tsb tetap diteruskan tetapi tidak disimpan. Riwayat lama **tidak** dihapus otomatis; ada tombol hapus dengan konfirmasi. Halaman menampilkan penanda "Perangkat ini" berdasarkan IP peminta.
- **Konsekuensi:** pengecualian per MAC → perangkat dengan MAC acak baru harus diatur ulang. Alternatif yang lebih andal untuk satu HP: Private DNS (mis. `dns.google`) di HP tsb — tidak melewati logger sama sekali.

## ADR-010 Batasi percobaan login (9 Des 2026)

- **Konteks:** audit keamanan: halaman login terjangkau dari semua SSID rumah dan lewat Tailscale; tanpa batas, password bisa ditebak terus.
- **Keputusan:** `go.laravel.com/rate` dengan dua kunci: 5 gagal/menit per akun+IP dan 30 gagal/jam per akun; login berhasil menghapus hitungan. Setiap gagal dicatat di Log aktivitas.
- **Konsekuensi:** penebak dari satu perangkat melambat drastis; pemilik yang salah ketik berulang menunggu ≤ 1 menit. Kunci per akun bisa dipakai orang lain untuk mengunci pemilik selama ≤ 1 jam — diterima untuk jaringan rumah.

## ADR-011 Blokir sementara dengan batas waktu di database (9 Des 2026)

- **Konteks:** pemilik ingin "matikan sementara" perangkat 5/30/60 menit dari halaman Perangkat dan internet kembali sendiri. Modem tidak punya blokir berjadwal per MAC.
- **Keputusan:** kolom `devices.blocked_until`; blokir dan buka blokir tetap lewat `control_actions` → `router.Guard`; tick agent `block-expiry` (30 dtk) mengantrekan unblock saat batas lewat. Timer **hanya** membuka blokir yang ia pasang: blokir permanen dan blokir langsung di modem punya `blocked_until = NULL`, blokir sementara ditolak di atas blokir permanen, dan buka blokir manual mengosongkan batas. Semua langkah (blokir, buka manual, buka otomatis) dicatat di Log aktivitas.
- **Alternatif ditolak:** job tertunda di antrean (hilang/ganda saat restart dan tidak terlihat di UI); jadwal modem (tidak ada per MAC); menyimpan batas di memori agent (hilang saat restart).
- **Konsekuensi:** tahan restart; ketepatan ±45 dtk; tetap tidak efektif untuk MAC acak dan perangkat di belakang extender (lihat ADR-005) — UI memperingatkan soal extender.

## ADR-012 Cache DNS di forwarder, upstream DNS ISP dengan modem sebagai cadangan (13 Des 2026)

- **Konteks:** browsing terasa lambat walau paket 300 Mbps tercapai. Ukuran 13 Des: query pertama lewat laptop rata-rata 60 ms (p95 146 ms) vs DNS ISP langsung 20 ms, karena forwarder meneruskan ke modem (klien → laptop → modem → ISP, dua kali lewat WiFi 2.4 GHz yang padat) dan tidak menyimpan jawaban.
- **Keputusan:** cache memori di `support/dnslog` (TTL record dibatasi min/maks, negative cache singkat, batas jumlah jawaban); `DNS_UPSTREAM` menjadi daftar berurutan — DNS ISP dulu, modem terakhir sebagai cadangan; timeout per upstream 2 dtk; SERVFAIL/REFUSED dianggap gagal. Query dicatat sebelum cache, jadi riwayat situs tetap lengkap. Semua lewat `.env`; IP DNS ISP tidak ditulis di repo.
- **Alternatif ditolak:** DHCP membagikan modem/ISP sebagai DNS utama (riwayat situs tidak lengkap, perlu ubah modem); cache di disk/DB (tidak perlu untuk umur TTL, menambah tulis); resolver rekursif sendiri (lebih berat, tanpa manfaat nyata).
- **Konsekuensi:** query berulang dijawab dari memori laptop; perubahan IP situs bisa terlambat terlihat hingga `DNS_CACHE_MAX_TTL`; cache kosong setelah restart agent. Bila DNS ISP mati, tiap query cache-miss tertunda ±2 dtk per upstream mati sebelum jatuh ke modem. Tetap tidak menolong bila laptop sendiri tersambung WiFi yang buruk — kabel LAN ke modem tetap disarankan.
