# server — Zabbix / Wazuh / NOC

ไฟล์สำหรับติดตั้งบน Zabbix และ Wazuh ตัวกลางของ GO Along ตัว Backend (ticket, enroll, NOC ingest, dashboard) ยังไม่ได้เริ่มเขียน

```
zabbix/helpdesk_agent_template.yaml   trapper items ที่ agent ส่งมา (health + patch)
zabbix/goalong_firmware_snmp.yaml     firmware Fortigate / Cisco ผ่าน SNMP เทียบกับ baseline
zabbix/goalong_noc_mediatype.yaml     webhook ส่ง High / Disaster เข้า NOC (มี script แยกไว้ที่ goalong_noc_webhook.js)
wazuh/helpdesk_rules.xml              rules ของ event จาก agent (id 100500–100524)
wazuh/custom-goalong-noc              integration ส่ง alert level ≥10 เข้า NOC
wazuh/ossec-snippets.xml              config ตัวอย่าง (A–D)
```

template ทั้งหมดเป็น export format 7.0 ซึ่ง import เข้า Zabbix 8.0 ได้

## Zabbix: agent template
1. Import `zabbix/helpdesk_agent_template.yaml`
2. สร้าง host ที่มีชื่อตรงกับ `zabbix.host` ใน config ของ agent (ถ้าไม่ตั้ง จะใช้ชื่อเครื่อง) แล้ว link template
   - ในอนาคต Backend ควรสร้าง host ให้อัตโนมัติผ่าน Zabbix API ตอน enroll
3. ถ้า Zabbix server อยู่ใน tailnet ให้ agent ใช้ tailnet IP:10051 ได้เลย

ถ้า host หรือ template ไม่ตรง Zabbix จะตอบ `failed: N` กลับมา และ agent จะ log เตือน

### Patch triggers (PC / Mac)
| Trigger | Severity | ปรับค่าได้ที่ |
|---|---|---|
| security update ค้างนานเกินกำหนด | Average | `{$PATCH.SEC.GRACE}` = 14d |
| ไม่ได้ติดตั้งอัปเดตเลยเกินกำหนด | Warning | `{$PATCH.MAX.AGE}` = 30 |
| ค้างรีบูตนานเกินกำหนด | Warning | `{$PATCH.REBOOT.GRACE}` = 3d |
| OS หมดระยะ support | Average | `{$OS.EOL.REGEX}` (Windows 7/8/10) |
| ไม่ได้เช็คอัปเดตเกิน 2 วัน | Warning | |

severity ของ PC จงใจตั้งไว้ต่ำกว่า High เพื่อไม่ให้หน้า NOC ท่วม ให้ไปดูในรายงาน compliance แทน

## Zabbix: firmware Fortigate / Cisco
Import `zabbix/goalong_firmware_snmp.yaml` แล้ว link กับ host ที่มี SNMP interface
- ตั้ง `{$FW.MIN}` เป็นเวอร์ชันขั้นต่ำที่อนุมัติ (เช่น `7.2.10`, `15.2(7)`) ตั้งได้ทั้งระดับ host และระดับลูกค้า ถ้าปล่อยว่างจะไม่เช็ค
- ถ้า firmware ต่ำกว่าค่านี้จะเป็น **High** และขึ้นหน้า NOC
- Zabbix ไม่รู้ว่า firmware ล่าสุดคือเวอร์ชันไหน ต้องอัปเดต `{$FW.MIN}` เองเมื่อ vendor ออก advisory
- OID ของ Fortigate (`fgSysVersion`) ยังไม่ได้เทียบกับ MIB ของเวอร์ชันที่ลูกค้าใช้

## Wazuh: event จาก agent
Copy `wazuh/helpdesk_rules.xml` ไปไว้ที่ `/var/ossec/etc/rules/` แล้ว restart wazuh-manager

## NOC: staff monitor ทุกลูกค้า
ส่งเข้า NOC เฉพาะ alert ระดับ High ขึ้นไป แยกลูกค้าด้วย `tenant`

**Zabbix**
1. Import `zabbix/goalong_noc_mediatype.yaml` แล้วแก้ค่า `url` และ `token`
2. ใส่ host tag `tenant=<tenant_id>` ทุก host (ต้องใส่ที่ host เพราะ template ใช้ร่วมกันทุกลูกค้า)
3. สร้าง Action: Trigger severity ≥ High → ส่งผ่าน media type "GO Along NOC" และเปิดส่ง Recovery ด้วย
4. ตั้ง trigger dependency ให้เครื่องปลายทางขึ้นกับ switch / firewall เพื่อให้ NOC หาต้นเหตุได้

**Wazuh**
1. Copy `wazuh/custom-goalong-noc` ไปไว้ที่ `/var/ossec/integrations/` (`chown root:wazuh`, `chmod 750`)
2. เพิ่ม `<integration>` (snippet D) ใน ossec.conf ของ manager
3. ใส่ `<labels>` tenant (snippet C) ใน ossec.conf ของ wazuh-agent ทุกเครื่อง

### Contract ของ NOC ingest (สำหรับ Backend)
`POST /ingest/zabbix` และ `POST /ingest/wazuh` พร้อม header `Authorization: Bearer <token>`

```json
{"source":"zabbix|wazuh","event_id":"...","status":"problem|resolved","severity":"critical|high|...",
 "tenant_id":"t-a","host":"SRV-FILE-01","host_ip":"...","problem":"...","started_at":"..."}
```
- การแปลงระดับ: Zabbix Disaster และ Wazuh level ≥12 → `critical`; Zabbix High และ Wazuh level 10–11 → `high`
- Wazuh ไม่มี recovery ต้องให้ staff ปิดเรื่องเองในหน้า NOC
- รวม alert ด้วย key `tenant_id + ปัญหา` (Zabbix ใช้ trigger เดียวกัน, Wazuh ใช้ `rule_id`)
- ถ้า alert ไม่มี `tenant_id` ให้ Backend เก็บไว้ในกลุ่ม "ไม่ทราบลูกค้า" ห้ามทิ้ง
