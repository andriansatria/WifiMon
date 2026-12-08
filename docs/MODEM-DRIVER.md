# Driver modem Huawei HG8145X6-10

Implementasi: `support/router/huawei.go` (HTTP), `support/router/parse.go` (parser halaman ASP).
Hasil discovery 8 Des 2026 di firmware kelas HG8145X6-10 (konfigurasi ISP "IDXL2"). Firmware lain bisa berbeda.

Web admin melayani **HTTPS di port 80** dengan sertifikat self-signed (`ROUTER_URL=https://192.168.100.1:80`). Driver tidak memakai browser: cukup HTTP biasa dengan cookie.

## 1. Login, token, logout

| Langkah | Request | Catatan |
|---|---|---|
| 1. Token login | `POST /asp/GetRandCount.asp` (body kosong, cookie `Cookie=body:Language:english:id=-1`) | Respons 48 hex; buang BOM |
| 2. Login | `POST /login.cgi` `UserName=<u>&PassWord=<base64(pass)>&Language=english&x.X_HW_Token=<token>` | Sukses → `Set-Cookie: Cookie=sid=<64hex>:Language:english:id=1`. Kirim balik sebagai `Cookie: Cookie=sid=...` |
| 3. Token per halaman (tulis) | Hidden input `id="hwonttoken"` di halaman terkait, atau `POST /html/ssmp/common/GetRandToken.asp` | Wajib di setiap `set.cgi/add.cgi/del.cgi` sebagai `x.X_HW_Token` |
| 4. Logout | `POST /logout.cgi?RequestFile=html/logout.html` body `x.X_HW_Token=<token>` | **Selalu** dilakukan; sesi yang tertinggal mengunci admin lain |

Header `Referer: <ROUTER_URL>/index.asp` dikirim pada setiap request.

## 2. Operasi baca

| Data | Endpoint | Isi |
|---|---|---|
| Perangkat | `POST /html/bbsp/common/GetLanUserDevInfo.asp` | `USERDevice(Domain, IpAddr, MacAddr, Port(SSIDn/LANn), IpType, DevType, DevStatus, PortType, Time, HostName, …)` |
| Stasiun WiFi | `POST /html/amp/wlaninfo/getassociateddeviceinfo.asp` | `stAssociatedDevice(…, MAC, Uptime, RxRate, TxRate, RSSI, Noise, SNR, …)` |
| Status SSID | `GET /html/amp/wlanbasic/WlanBasic.asp?2G` (dan `?5G`) | Enable / SSID per `WLANConfiguration.N` |
| Counter WAN | `GET /html/bbsp/common/get_wan_list_pppwanstat.asp` | `WaninfoStats(…, BytesSentHigh/Low, BytesReceivedHigh/Low, …)` → 64-bit |
| Counter per SSID | `GET /html/amp/wlaninfo/wlaninfo.asp` | `stPacketInfo(domain, totalBytesSent, …, totalBytesReceived, …)` → **32-bit, wrap** |
| Filter MAC | `GET /html/bbsp/wlanmacfilter/wlanmacfilter.asp` | Status filter, mode (0=blacklist, 1=whitelist), daftar entri |

Nilai string di halaman ASP di-escape `\xNN`; parser men-decode-nya.

## 3. Operasi tulis (lewat `router.Guard`)

| Operasi | Request | Diuji |
|---|---|---|
| SSID nyala/mati | `POST /set.cgi?y=InternetGatewayDevice.LANDevice.1.WLANConfiguration.N&RequestFile=html/amp/wlanbasic/WlanBasic.asp` body `y.Enable=0\|1&x.X_HW_Token=<token WlanBasic>` | 8 Des 22:23–22:27: HTTP 200, SSID hilang < 15 dtk, SSID lain tidak terputus (uptime stasiun terus naik), semua field kembali identik saat dinyalakan |
| Blokir MAC | `POST /add.cgi?x=InternetGatewayDevice.X_HW_Security.WLANMacFilter&RequestFile=html/bbsp/wlanmacfilter/wlanmacfilter.asp` (`x.SourceMACAddress`, `x.SSIDName=SSID-n`, `x.DeviceName`, `x.Enable=1`) per slot, lalu `set.cgi?x=InternetGatewayDevice.X_HW_Security` `x.WlanMacFilterRight=1` | 8 Des 22:00–22:05: perangkat keluar < 20 dtk |
| Buka blokir | `POST /del.cgi?x=…WLANMacFilter` body `<domain entri>=` per entri; bila kosong `x.WlanMacFilterRight=0` | Ya, kembali ke kondisi awal |

Operasi yang dilakukan **sekali secara manual** (skrip discovery, bukan bagian aplikasi) — lihat OPERATIONS.md §DNS:

- Reservasi DHCP statis: `add.cgi?x=InternetGatewayDevice.LANDevice.1.LANHostConfigManagement.DHCPStaticAddress` (`x.Yiaddr`, `x.Chaddr`, `x.Enable`).
- DNS pool DHCP utama: `set.cgi?z=InternetGatewayDevice.LANDevice.1.LANHostConfigManagement` hanya field `z.X_HW_DNSList`.

## 4. Keanehan & batasan yang diketahui

| Hal | Dampak | Penanganan |
|---|---|---|
| **Satu sesi admin** | Login kedua ditolak dengan pesan **s1321** ("jumlah user login melebihi batas / user sudah login") — bukan salah password (FailStat tetap 0) | Queue satu sesi, selalu logout, backoff 180 dtk; tidak pernah memaksa. Saat Anda login di browser, agent menunggu |
| Counter SSID 32-bit | Wrap setiap ~4 GB | Delta dengan koreksi 2^32 |
| Counter WAN reset saat reboot | Lonjakan negatif | Sampel dibuang |
| Jadwal WiFi bawaan (`/html/amp/wifische/WlanSchedule.asp`, `X_HW_WLANShutDownCtrl`) | Mematikan **semua** WiFi, tidak per SSID | Tidak dipakai; WifiMon mengatur `WLANConfiguration.N Enable` sendiri |
| Radio on/off (`WiFi.Radio.N Enable`) | Mematikan semua SSID di band itu | Jangan dipakai untuk SSID anak |
| MAC acak HP | HP memakai MAC berbeda per SSID dan bisa ganti MAC setelah diblokir (terbukti 8 Des) | Blokir per-MAC tidak andal untuk HP dengan MAC acak; kendali utama lewat jadwal SSID anak |
| DNS per SSID | Tidak mungkin: pool DHCP kedua hanya dipilih via Option 60; binding per SSID tidak aktif di mode konfigurasi ini | DNS global untuk semua klien (opsi A) |
| Modem tidak menyimpan riwayat domain | Firewall log berbasis paket; parental control hanya counter | DNS logger di laptop |
| HiLink "WiFi cover" aktif | UI modem mengirim parameter `c1=…&w=…` tambahan | Bentuk polos `set.cgi?y=…` terbukti diterima |
| Repeater pihak ketiga | Klien di belakangnya terlihat sebagai IP/MAC repeater | Tidak bisa dikelola per perangkat |

## 5. Menambah dukungan firmware lain

Implementasikan interface `router.Driver` (lihat `support/router/router.go`) dan daftarkan di `services/services.go` lewat `ROUTER_DRIVER`. Gunakan `router.Fake` sebagai contoh perilaku yang diharapkan tes.
