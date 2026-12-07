/**
 * ทดสอบไทม์ชีท/เงินเดือน/การแก้ไข/ปิดงวด ด้วยข้อมูลตัวอย่าง (รุ่น demo)
 *   go build -tags demo -o amacamp-demo . && AMACAMP_DEMO=1 AMACAMP_NO_BROWSER=1 AMACAMP_DATA=/tmp/d AMACAMP_PORT=18080 ./amacamp-demo
 *   node dev/e2e_pro.js http://localhost:18080 <โฟลเดอร์ภาพ>
 */
const path = require('path');
const fs = require('fs');
const { chromium, devices } = require('playwright');
const URL0 = process.argv[2] || 'http://localhost:18080';
const OUT = path.resolve(process.argv[3] || 'shots-pro');
fs.mkdirSync(OUT, { recursive: true });
const errors = [];
const shot = (p, n, full = true) => p.screenshot({ path: path.join(OUT, n + '.png'), fullPage: full });

(async () => {
  const b = await chromium.launch();
  const ctx = await b.newContext({ viewport: { width: 1360, height: 900 }, timezoneId: 'Asia/Bangkok', locale: 'th-TH' });
  const p = await ctx.newPage();
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  const dialogs = [];
  p.on('dialog', (d) => { dialogs.push(d.message()); d.accept(d.type() === 'prompt' ? 'ทดสอบ: แก้ไขเพราะกดผิด' : undefined); });

  await p.goto(URL0 + '/admin');
  await p.fill('input[name=pin]', '7788');
  await p.click('button.primary');
  await p.waitForSelector('.tabs');

  // ไทม์ชีทของสมชาย พ.ย.
  await p.click('[data-tab=ts]');
  await p.waitForSelector('table.ts');
  await p.fill('[data-month]', '2026-11'); await p.dispatchEvent('[data-month]', 'change');
  await p.waitForFunction(() => document.querySelector('.sec h2').textContent.includes('พ.ย.'));
  await shot(p, 'p1-timesheet-somchai');

  // มานี: วันที่ 20 ลืมลงเวลาออก → เพิ่มเวลาพร้อมเหตุผล
  await p.selectOption('[data-emp]', 'E02');
  await p.waitForFunction(() => document.querySelector('.sec h2').textContent.includes('มานี'));
  const idx = await p.$$eval('table.ts tbody tr:not(.detail)', (trs) => trs.findIndex((tr) => tr.textContent.includes('ลืมลงเวลาออก')));
  await p.click(`[data-day="${idx}"]`);
  await p.waitForSelector('tr.detail:not(.hidden) .editor');
  await p.selectOption('tr.detail:not(.hidden) [data-ptype]', 'OUT');
  await p.fill('tr.detail:not(.hidden) [data-ptime]', '01:05');
  await p.click('tr.detail:not(.hidden) [data-addp]'); // ไม่มีเหตุผล → ต้องขึ้น error
  await p.waitForFunction(() => document.querySelector('tr.detail:not(.hidden) [data-err]').textContent.includes('เหตุผล'));
  await p.fill('tr.detail:not(.hidden) [data-pwhy]', 'ลืมกดออก ป้าแดงยืนยันว่าปิดร้านพร้อมกัน');
  await shot(p, 'p2-day-editor', false);
  await p.click('tr.detail:not(.hidden) [data-addp]');
  await p.waitForFunction((i) => { const tr = document.querySelectorAll('table.ts tbody tr:not(.detail)')[i]; return tr && tr.textContent.includes('01:05') && !tr.textContent.includes('ลืมลงเวลาออก'); }, idx);

  // เงินเดือน
  await p.click('[data-tab=pay]');
  await p.waitForSelector('.sec h2');
  await p.fill('[data-month]', '2026-11'); await p.dispatchEvent('[data-month]', 'change');
  await p.waitForFunction(() => document.querySelector('.sec h2').textContent.includes('พ.ย.') && document.querySelector('table'));
  await shot(p, 'p3-payroll');
  const [dl] = await Promise.all([p.waitForEvent('download'), p.click('a[href*="export.xlsx"]')]);
  await dl.saveAs(path.join(OUT, 'export.xlsx'));

  // ปิดงวด → แก้ไม่ได้
  await p.click('[data-lock]');
  await p.waitForSelector('[data-unlock]');
  await p.click('[data-tab=ts]');
  await p.waitForSelector('table.ts');
  await p.click('[data-day="3"]');
  const lockedMsg = await p.textContent('tr.detail:not(.hidden)');

  // กะ & ตารางงาน, ตรวจสอบ
  await p.click('[data-tab=sched]');
  await p.waitForSelector('[data-week]');
  await shot(p, 'p4-schedule');
  await p.click('[data-tab=audit]');
  await p.waitForSelector('.sec h2');
  await shot(p, 'p5-audit');
  const auditText = await p.textContent('#body');

  // พิมพ์ไทม์ชีท
  await p.click('[data-tab=ts]');
  await p.waitForSelector('table.ts');
  await p.emulateMedia({ media: 'print' });
  await shot(p, 'p6-print');
  await p.emulateMedia({ media: 'screen' });

  // มือถือพนักงาน: ลงเวลาแล้วดูเวลาของตัวเอง
  const ph = await (await b.newContext({ ...devices['iPhone 13'], timezoneId: 'Asia/Bangkok' })).newPage();
  ph.on('pageerror', (e) => errors.push(e.message));
  await ph.goto(URL0 + '/');
  await ph.waitForSelector('select[name=emp] option[value=E01]', { state: 'attached' });
  await ph.selectOption('select[name=emp]', 'E01');
  await ph.fill('input[name=pin]', '1234');
  await ph.click('button[type=submit]');
  await ph.waitForSelector('[data-me]');
  await ph.click('[data-me]');
  await ph.waitForSelector('[data-back]');
  await shot(ph, 'p7-phone-myhours', false);
  const phoneText = await ph.textContent('main');

  const r = { dialogs, lockedMsg: lockedMsg.trim().slice(0, 60), auditHas: ['เพิ่มเวลาย้อนหลัง', 'ปิดงวด', 'กดเข้างานซ้ำ'].filter((x) => auditText.includes(x)),
    integrityOK: auditText.includes('ปกติ'), phoneShowsMoney: /บาท|฿/.test(phoneText), errors };
  console.log(JSON.stringify(r, null, 1));
  await b.close();
  const pass = r.lockedMsg.includes('ปิดงวด') && r.auditHas.length === 3 && r.integrityOK && !r.phoneShowsMoney && !errors.length;
  console.log(pass ? 'PASS' : 'FAIL');
  if (!pass) process.exitCode = 1;
})().catch((e) => { console.error(e); process.exit(1); });
