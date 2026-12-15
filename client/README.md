# client — helpdesk agent (Go)

Agent พื้นหลังสำหรับ Windows / macOS

- เก็บสุขภาพเครื่อง (CPU, RAM, Disk, uptime) แล้วส่งเข้า **Zabbix** (trapper) ทุก `interval_seconds`
- เช็ค **patch update** ทุก `patch_interval_hours` (ค่าเริ่มต้น 6 ชม., ตั้ง -1 = ปิด) แล้วส่งเข้า Zabbix
  - Windows: เรียก Windows Update API ผ่าน PowerShell (service รันด้วยสิทธิ์ SYSTEM)
  - macOS: ใช้ `softwareupdate --list` / `--history` และ `sw_vers`
- ส่ง event (ticket, remote session) เข้า **Wazuh** เป็น JSON และส่งเข้า Zabbix item `helpdesk.event` ด้วย
- ฝัง **Tailscale (tsnet)** ไว้ในตัว โดย user ไม่ต้องลง Tailscale เอง และตั้ง `control_url` เป็น Headscale ได้ภายหลัง
- เปิด RustDesk (`21118`) ผ่าน tailnet และสร้าง one-time password ใหม่ทุก session

## เริ่มต้น

```bash
cd client
make deps      # go mod tidy (ดึง tailscale.com, kardianos/service, gopsutil)
make test
make build     # dist/ → windows, mac arm64, mac amd64
```

ติดตั้งเป็น service (ต้องใช้สิทธิ์ admin/root):

```bash
helpdesk-agent -config <path>/config.json install
helpdesk-agent -config <path>/config.json start
```

ดูตัวอย่าง config ได้ที่ `config.example.json` ส่วนการตั้งค่าฝั่ง Zabbix / Wazuh ดูที่ `../server/README.md`

## Wazuh: เลือกวิธีส่ง
- **file mode (แนะนำ)**: agent เขียน JSON lines ลงไฟล์ แล้ว wazuh-agent บนเครื่องอ่านไฟล์นั้น (snippet A ใน `../server/wazuh/ossec-snippets.xml`)
- **syslog mode**: ส่งตรงไปที่ manager ผ่าน tailnet (snippet B)

## โครงสร้าง
```
cmd/agent              service entry (kardianos/service)
internal/agent         loop: collect แล้วกระจายไปทุก sink (sink ล่มตัวเดียวไม่กระทบตัวอื่น) + รอบเช็ค patch
internal/collector     gopsutil
internal/patch         สถานะ patch: Windows / macOS (ตัวอ่านผลแยกไว้ test ได้บนทุก OS)
internal/integrations  zabbix (sender protocol), wazuh (file / syslog)
internal/tailnet       tsnet + forward 21118 ไปหา RustDesk
internal/forward       TCP forwarder (stdlib)
internal/rustdesk      ควบคุม RustDesk ผ่าน CLI โดยไม่แก้ source
```

## สถานะการทดสอบ
- package ที่ใช้แค่ stdlib ผ่าน `go vet` / `go test` และ vet ข้าม OS (windows / darwin) ได้
- `cmd/agent`, `internal/tailnet`, `internal/collector` ต้องรัน `make deps` ก่อนถึงจะ compile ได้ (ยังไม่ได้ compile จริง)
- PowerShell script สำหรับเช็ค patch ยังไม่ได้รันบน Windows จริง
- flag ของ RustDesk CLI (`--get-id`, `--password`) ต้องเช็คกับเวอร์ชันที่จะใช้

## ยังไม่ได้ทำ
- Tray / menu-bar UI และ IPC กับ service
- Backend sink (enroll, ticket API, รับคำสั่ง remote)
- เก็บ secret ใน DPAPI / Keychain
- Code signing (Authenticode) และ notarization บน macOS
