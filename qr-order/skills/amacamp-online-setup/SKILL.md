---
name: amacamp-online-setup
description: Guide the owner of Thai bar "อาม่าแคมป์" (Ama Camp) step by step to put the QR table-ordering system online on Render, test it, attach their own domain, print table QR codes, and edit the menu afterwards. Use when the user asks to set up, deploy, fix, or change the Ama Camp QR ordering system online (Render, โดเมน, เอาขึ้นออนไลน์, พิมพ์ QR, แก้เมนู).
---

# อาม่าแคมป์ · เอาระบบสั่งอาหาร QR ขึ้นออนไลน์

## คุยกับผู้ใช้อย่างไร
- ผู้ใช้เป็นเจ้าของร้าน ไม่มีพื้นฐานคอม ตอบเป็น **ภาษาไทย สั้น ทีละขั้นเดียว** แล้วรอให้เขาส่งภาพหน้าจอหรือบอกผล ก่อนบอกขั้นต่อไป
- บอกตำแหน่งปุ่มให้ชัด: ข้อความบนปุ่ม สี และอยู่มุมไหนของจอ
- ถ้าเขาบอกว่า "ทำไม่เป็น" ให้ลดเหลือขั้นที่เล็กลงอีก อย่าสั่งหลายขั้นพร้อมกัน
- ถ้าควบคุมหน้าจอได้ (computer use) ทำให้ได้ แต่ **ขั้นใส่รหัสผ่าน กดยืนยันสิทธิ์ GitHub และใส่บัตรจ่ายเงิน ให้ผู้ใช้กดเอง**

## ข้อมูลโปรเจกต์ (ทำไว้แล้ว ไม่ต้องเขียนโค้ดเพิ่ม)
- GitHub repository: `i3ens7yle/-` branch `claude/restaurant-qr-code-scan-g0ckgq` (ถ้ารวมเข้า `main` แล้ว ใช้ `main`)
- ไฟล์ `render.yaml` ที่ราก repo สร้างบริการ `amacamp-qr` (Node, แพ็กเกจ starter, ภูมิภาค Singapore, `rootDir: qr-order`) พร้อมที่เก็บข้อมูลถาวร `amacamp-data` 1 GB ที่ `/var/data`
- ตัวแปร: `DATA_DIR=/var/data`, `NODE_VERSION=22`, `STAFF_PIN` (ให้ผู้ใช้ตั้งเอง 6 หลักขึ้นไป)
- ค่าใช้จ่ายประมาณ 7 ดอลลาร์ต่อเดือน + ที่เก็บข้อมูล 0.25 ดอลลาร์ (ให้ผู้ใช้ดูราคาจริงตอนจ่าย)
- คู่มือละเอียด: `qr-order/docs/DEPLOY-ONLINE.md`

## ขั้นตอน (ทำทีละขั้น)
1. เปิด Edge พิมพ์ `dashboard.render.com` กด Enter (Render คือเว็บไซต์ ไม่ใช่โปรแกรม) ถ้ายังไม่มีบัญชี กด Get Started แล้วเลือก GitHub
   - ถ้าเจอหน้า "How did you hear about Render?" เลือกอะไรก็ได้
2. กด **+ New** มุมขวาบน แล้วเลือก **Blueprint**
3. กดปุ่ม **GitHub** ตรงกลางจอ หน้าต่าง GitHub เด้งขึ้น ให้กดปุ่มเขียว **Authorize**
4. ถ้าถามให้ติดตั้ง Render บน GitHub ให้เลือก **Only select repositories** แล้วเลือก `-` และกด **Install**
5. กลับมาที่ Render กด **Connect** ข้าง repository `-`
6. Blueprint Name: `amacamp` · Branch: ตามข้อมูลด้านบน
7. ช่อง **STAFF_PIN** ตั้ง PIN 6 หลักขึ้นไปที่เดายาก และให้ผู้ใช้จดไว้ (ห้าม 123456 หรือ 1234)
8. กด **Deploy Blueprint** หรือ **Apply** แล้วใส่บัตร ผู้ใช้ทำเอง
9. รอ 3–5 นาที จนบริการ `amacamp-qr` เป็นสีเขียว **Live**
10. กดชื่อ `amacamp-qr` แล้วคัดลอกลิงก์ เช่น `https://amacamp-qr.onrender.com`

## ทดสอบหลังขึ้นระบบ
- `ลิงก์/` เห็นเมนูร้านพร้อมโลโก้
- `ลิงก์/staff.html` ใส่ PIN เข้าได้
- `ลิงก์/qr.html` (ต้องล็อกอินพนักงานก่อน) เห็น QR 20 โต๊ะ
- ปิด Wi-Fi มือถือ ใช้เน็ตมือถือสแกน QR โต๊ะใดโต๊ะหนึ่ง สั่ง 1 รายการ แล้วดูว่าขึ้นที่หน้าพนักงานพร้อมเสียงเตือน
- กดปิดบิลโต๊ะทดสอบ แล้วดูหน้ารายงาน `ลิงก์/report.html`

## โดเมนของร้านเอง (ถ้าต้องการ)
1. ซื้อโดเมนจากผู้ขายโดเมน (ประมาณปีละ 400–600 บาท)
2. Render > `amacamp-qr` > **Settings** > **Custom Domains** > Add แล้วใส่ชื่อโดเมน
3. ไปที่หน้าตั้งค่า DNS ของผู้ขายโดเมน แล้วเพิ่มระเบียนตามที่ Render แสดง (ปกติเป็น CNAME ชี้ไปที่ `amacamp-qr.onrender.com`)
4. รอจน Render ขึ้นว่า Verified และมีใบรับรอง HTTPS แล้วเปิดโดเมนทดสอบ
- **ห้ามพิมพ์ QR ติดโต๊ะจนกว่าจะได้ลิงก์สุดท้าย** ถ้าเปลี่ยนโดเมนทีหลัง ต้องพิมพ์ QR ใหม่ทั้ง 20 โต๊ะ

## แก้เมนู ราคา ข้อมูลใบเสร็จ หลังขึ้นออนไลน์
- เมนูหมดชั่วคราว: หน้าพนักงาน แท็บ "เมนูหมด" กดได้ทันที
- ราคา ชื่อ เพิ่ม/ลบเมนู: แก้ `qr-order/menu.json` ใน GitHub (เปิดไฟล์ > ไอคอนดินสอ > แก้ > Commit changes) Render จะอัปเดตเองใน 3–5 นาที ยอดขายเดิมไม่หาย
  - แต่ละรายการมี `id` (ภาษาอังกฤษ ห้ามซ้ำ ห้ามเปลี่ยนของเดิม), `cat` (beer, snack, yum, soup, main, liquor, cocktail, soft), `name`, `price` เป็นตัวเลข
  - ตรวจว่า JSON ถูกต้องก่อนกด Commit (เครื่องหมาย `,` `"` `{}` ครบ)
- ใบเสร็จ ที่อยู่ เลขผู้เสียภาษี VAT: แก้ `qr-order/config.json` ส่วน `receipt`
- PIN: เปลี่ยนที่ Render > `amacamp-qr` > **Environment** > `STAFF_PIN` แล้วกด Save

## ถ้าเกิดปัญหา
- Deploy ไม่ผ่าน (Build failed): เปิดแท็บ **Logs** ใน Render ให้ผู้ใช้ส่งภาพ แล้วอ่านบรรทัดสีแดง
- Render บอกว่า disk ใช้กับแพ็กเกจฟรีไม่ได้: ต้องใช้แพ็กเกจ Starter ขึ้นไป (ตั้งไว้ใน `render.yaml` แล้ว)
- หน้าเว็บขึ้น 502 หรือหมุนนาน: ดูว่าสถานะเป็น Live หรือยัง ถ้ากำลัง Deploy ให้รอ
- QR สแกนแล้วขึ้นว่าโต๊ะไม่ถูกต้อง: ไฟล์ `secret.txt` ในที่เก็บข้อมูลถูกลบหรือเปลี่ยน ให้พิมพ์ QR ใหม่จากหน้า `qr.html`

## ห้ามทำ
- ห้ามลบที่เก็บข้อมูล `amacamp-data` หรือไฟล์ `secret.txt` (ยอดขายหาย และ QR ที่พิมพ์แล้วใช้ไม่ได้)
- ห้ามใส่ PIN รหัสผ่าน หรือเลขบัตรลงในไฟล์ใน GitHub
- ไม่ต้องตรวจเรื่องใบอนุญาตขายสุรา เจ้าของร้านดำเนินการแล้ว
