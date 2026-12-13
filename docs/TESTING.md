# Pengujian

```sh
go test ./...                              # semua tes
go test ./tests/feature -run Devices -v    # filter per nama
go vet ./...
govulncheck ./...                          # library Go yang rentan
npm run types:check                        # frontend
```

Tes memakai database tes framework (`tests.New(t)`) dan **`ROUTER_DRIVER=fake`** (`support/router/fake.go`): modem palsu dengan status SSID, perangkat, counter, dan pencatat setiap tulis. Tidak ada tes yang menghubungi modem asli.

Data contoh memakai MAC locally-administered (`02:00:00:…`) dan IP dokumentasi (`192.0.2.x`) — jangan pakai data rumah asli di tes.

## Cakupan (40 tes lulus per 13 Des 2026)

| Berkas | Yang diuji |
|---|---|
| `tests/feature/pages_test.go` | Tamu diarahkan ke login; login (email atau nama pengguna); login gagal berulang dibatasi & dicatat; semua halaman render; alias & grup perangkat; blokir hanya membuat antrean (tidak langsung ke modem); pengecualian riwayat situs (query perangkat dikecualikan tidak disimpan, perangkat lain tetap; hapus riwayat; catat lagi) |
| `tests/feature/blocks_test.go` | Blokir sementara dibuka otomatis setelah waktunya (dengan `client.Travel`); timer tidak pernah membuka blokir permanen; blokir sementara ditolak di atas blokir permanen; "Buka sekarang" mengakhiri blokir sementara lebih awal; durasi selain 0/5/30/60 ditolak; ganti nama perangkat tercatat di log |
| `tests/feature/agent_test.go` | Siklus router menyimpan perangkat & laju traffic; scheduler mengantrikan SSID mati dan **dry-run tidak pernah menulis ke modem**; override menang atas jadwal; prioritas keputusan jadwal; DNS ditandai perangkat & di-rollup |
| `tests/feature/password_test.go` | Ganti password; password lama salah ditolak; tamu tidak bisa membuka halaman |
| `tests/feature/api_test.go` | Endpoint versi API |
| `support/router/router_test.go` | Parser halaman modem (perangkat, stasiun, SSID, traffic, daftar blokir), Guard memblokir tulis saat dry-run, Queue mundur saat modem sibuk |
| `support/dnslog/dnslog_test.go` | Forwarder meneruskan & mencatat query; filter nama lokal/tanpa titik |
| `support/dnslog/cache_test.go` | Cache: TTL dihitung mundur & kedaluwarsa, batas TTL min/maks, NXDOMAIN ikut SOA minimum, SERVFAIL tidak disimpan, batas ukuran (buang yang paling dekat kedaluwarsa), ukuran 0 = mati; server menjawab query berulang dari cache (upstream ditanya sekali) **dan tetap mencatat keduanya di riwayat situs**; fallback ke upstream berikutnya saat timeout/SERVFAIL; parsing `DNS_UPSTREAM` |

## Uji manual di modem asli (8 Des 2026, sebelum fitur dinyalakan)

| Uji | Hasil |
|---|---|
| Blokir/buka blokir MAC (skrip discovery) | Berhasil; HP dengan MAC acak tersambung lagi dengan MAC baru |
| SSID anak mati/nyala | Berhasil; SSID lain tidak terputus |
| DNS per SSID | Tidak didukung firmware |
| Produksi: SSID anak dimatikan oleh scheduler (9 Des 00:03) dan dinyalakan oleh override (00:08) | `control_actions` status done, poll mengonfirmasi |

## Sebelum commit

- `gofmt -l .` kosong, `go vet ./...`, `go test ./...` lulus.
- `govulncheck ./...` bersih (juga dijalankan otomatis oleh `deploy.ps1`), `npm audit` 0 kerentanan.
- Repo publik: `gitleaks git .` + grep manual untuk MAC/IP asli, nama SSID, dump halaman modem.
