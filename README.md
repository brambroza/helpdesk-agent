# helpdesk-agent

GO Along IT Helpdesk: ระบบแจ้งปัญหา IT, remote support และ monitor ทุกลูกค้า (SaaS multi-tenant)

```
client/   Go agent บนเครื่อง user (Windows / macOS) ทำงานเป็น background service
server/   ฝั่ง GO Along: Zabbix templates, Wazuh rules / integration และ contract ของ NOC ingest
```

| ส่วน | ทำหน้าที่ | สถานะ |
|---|---|---|
| `client/` | เก็บ health + patch แล้วส่งเข้า Zabbix, ส่ง event เข้า Wazuh, tsnet, เปิด RustDesk ผ่าน tailnet | scaffold + tests |
| `server/zabbix` | template ของ agent (health + patch), firmware SNMP (Fortigate / Cisco), webhook ส่งเข้า NOC | ยังไม่ได้ลอง import บน Zabbix จริง |
| `server/wazuh` | rules ของ event, integration ส่งเข้า NOC | ยังไม่ได้ลองบน Wazuh จริง |
| Backend (ticket, enroll, NOC ingest, dashboard) | — | ยังไม่ได้เริ่ม |

รายละเอียดอยู่ใน `client/README.md` และ `server/README.md`
