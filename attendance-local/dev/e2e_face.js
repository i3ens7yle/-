/**
 * ทดสอบสแกนหน้าในเบราว์เซอร์จริง (กล้องจำลองจากวิดีโอ .mjpeg)
 *   node dev/e2e_face.js <LOCAL_URL> <โฟลเดอร์รูปทดสอบ> <โฟลเดอร์ภาพผลลัพธ์>
 * โฟลเดอร์รูปทดสอบต้องมี A1-3.jpg, B1-2.jpg (ลงทะเบียน), liveA.mjpeg (คนที่ลงทะเบียน), liveC.mjpeg (คนแปลกหน้า)
 */
const path = require('path');
const fs = require('fs');
const { chromium } = require('playwright');

const LOCAL = process.argv[2] || 'http://localhost:18080';
const MEDIA = path.resolve(process.argv[3] || 'facetest');
const OUT = path.resolve(process.argv[4] || 'shots-face');
fs.mkdirSync(OUT, { recursive: true });
const errors = [];
const shot = (p, n) => p.screenshot({ path: path.join(OUT, n + '.png') });
const api = (p, url, body) => p.evaluate(([u, b]) => fetch(u, b ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(b) } : {}).then((r) => r.json()), [url, body]);

async function launch(video) {
  return chromium.launch({
    args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--enable-unsafe-swiftshader',
      `--use-file-for-fake-video-capture=${path.join(MEDIA, video)}`],
  });
}
async function page(browser, opts, noCamera) {
  const c = await browser.newContext({ timezoneId: 'Asia/Bangkok', locale: 'th-TH', viewport: { width: 1280, height: 900 }, ...opts });
  const p = await c.newPage();
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('console', (m) => { if (m.type() === 'error' && !/401|webgl|WebGL|GPU/i.test(m.text())) errors.push(m.text()); });
  p.on('dialog', (d) => d.accept());
  if (noCamera) await p.addInitScript(() => { navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException('test', 'NotFoundError')); });
  return p;
}

(async () => {
  const t0 = Date.now();
  // ── เจ้าของร้าน: ตั้งรหัส, เพิ่มพนักงาน, ลงทะเบียนหน้าจากรูป ──
  const b1 = await launch('liveA.mjpeg');
  const owner = await page(b1, {}, true);
  await owner.goto(LOCAL + '/admin');
  await owner.fill('input[name=a]', '7788');
  await owner.fill('input[name=b]', '7788');
  await owner.click('button.primary');
  await owner.waitForSelector('[data-add]');
  for (const name of ['สมชาย', 'มานี']) {
    await owner.click('[data-add]');
    const rows = await owner.$$('tbody tr');
    await (await rows[rows.length - 1].$('[name=name]')).fill(name);
  }
  await owner.click('[data-save]');
  await owner.waitForSelector('.okmsg:not(:empty)');

  async function enroll(row, files, expect) {
    await owner.click(`[data-face="${row}"]`);
    await owner.waitForSelector('.enroll [data-consent]');
    await owner.check('.enroll [data-consent]');
    const [fc] = await Promise.all([owner.waitForEvent('filechooser'), owner.click('.enroll [data-file]')]);
    await fc.setFiles(files.map((f) => path.join(MEDIA, f)));
    await owner.waitForFunction((n) => /เก็บแล้ว (\d+)/.exec(document.querySelector('[data-prog]').textContent)[1] >= n, expect, { timeout: 120000 });
    if (row === 0) await shot(owner, 'f1-enroll');
    await owner.waitForFunction(() => !document.querySelector('.enroll [data-err]').textContent.startsWith('กำลังอ่าน'));
    console.log('enroll', row, await owner.textContent('.enroll [data-prog]'), '|', await owner.textContent('.enroll [data-err]'));
    await owner.click('.enroll [data-ok]');
    await owner.waitForSelector('.enroll', { state: 'detached' });
  }
  await enroll(0, ['A1.jpg', 'A2.jpg', 'A3.jpg'], 3);
  await enroll(1, ['B1.jpg', 'B2.jpg'], 1);
  console.log('enroll B err:', await owner.evaluate(() => (document.querySelector('[data-err]') || {}).textContent || ''));
  await owner.waitForSelector('td .tag');
  await shot(owner, 'f2-employees');
  const counts = (await api(owner, '/api/admin/employees')).faces;

  // ── หน้าจอร้าน: กล้องเห็น "สมชาย" เดินมา ──
  const kiosk = await page(b1, { deviceScaleFactor: 1 });
  await kiosk.goto(LOCAL + '/kiosk');
  await kiosk.fill('input[name=pin]', '7788');
  await kiosk.click('button.primary');
  await kiosk.waitForSelector('.live video');
  await kiosk.waitForSelector('.facebanner:not(.hidden)', { timeout: 120000 });
  const bannerA = await kiosk.textContent('.facebanner');
  await shot(kiosk, 'f3-kiosk-recognized');
  const afterIn = (await api(kiosk, '/api/admin/day')).entries;

  // กด "ไม่ใช่ฉัน / ยกเลิก"
  await kiosk.click('[data-undo]');
  await kiosk.waitForFunction(() => document.querySelector('.facebanner').textContent.includes('ยกเลิกแล้ว'));
  const afterUndo = (await api(kiosk, '/api/admin/day')).entries;
  await b1.close();

  // ── คนแปลกหน้าเดินมา ──
  const b2 = await launch('liveC.mjpeg');
  const kiosk2 = await page(b2, { deviceScaleFactor: 1 });
  await kiosk2.goto(LOCAL + '/kiosk');
  await kiosk2.fill('input[name=pin]', '7788');
  await kiosk2.click('button.primary');
  await kiosk2.waitForFunction(() => { const el = document.querySelector('[data-fstatus]'); return el && /ไม่รู้จักใบหน้า/.test(el.textContent); }, null, { timeout: 120000 });
  await kiosk2.waitForTimeout(300);
  await shot(kiosk2, 'f4-kiosk-stranger');
  await kiosk2.waitForTimeout(6000); // ให้เวลาเผื่อจำผิด
  const afterStranger = (await api(kiosk2, '/api/admin/day')).entries;
  await b2.close();

  const result = {
    seconds: Math.round((Date.now() - t0) / 1000), faceCounts: counts, bannerA: bannerA.replace(/\s+/g, ' ').trim(),
    afterIn: afterIn.map((e) => `${e.name} ${e.label} ${e.deviceName}`), afterUndo: afterUndo.length,
    afterStranger: afterStranger.length, errors,
  };
  console.log(JSON.stringify(result, null, 1));
  const pass = /สมชาย/.test(result.bannerA) && /เข้างาน/.test(result.bannerA) && afterIn.length === 1 &&
    afterIn[0].name === 'สมชาย' && result.afterUndo === 0 && result.afterStranger === 0 && !errors.length;
  console.log(pass ? 'PASS' : 'FAIL');
  if (!pass) process.exitCode = 1;
})().catch((e) => { console.error(e); process.exit(1); });
