package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func (e *tenv) at(s string) {
	e.t.Helper()
	t, err := time.ParseInLocation("2006-01-02 15:04", s, ict)
	if err != nil {
		e.t.Fatal(err)
	}
	e.now = t
}

// ลงเวลาด้วยมือถือ ณ เวลาที่กำหนด
func (e *tenv) punchAt(id, pin, typ, when string) {
	e.t.Helper()
	e.at(when)
	ok(e.t, e.punch(id, pin, typ, map[string]string{"id": "S4F8-B2KQ", "name": "x"}))
}

func rowOf(t *testing.T, rows []DayRow, date string) DayRow {
	t.Helper()
	for _, r := range rows {
		if r.Date == date {
			return r
		}
	}
	t.Fatalf("no row %s", date)
	return DayRow{}
}

func (e *tenv) shopWithSchedule() {
	e.setupShop()
	ok(e.t, e.call(e.admin, "POST", "/api/admin/employees", map[string]any{"employees": []map[string]any{
		{"id": "E01", "name": "สมชาย", "pin": "1234", "rate": 500, "payType": "daily", "active": true},
		{"id": "E02", "name": "มานี", "pin": "0042", "rate": 15000, "payType": "monthly", "active": true},
	}}))
	// สมชาย: หยุดวันจันทร์ ที่เหลือกะเย็น 16:00–01:00 พัก 60 นาที (กะเริ่มต้น)
	ok(e.t, e.call(e.admin, "POST", "/api/admin/emp-schedule", map[string]any{"items": []map[string]any{
		{"id": "E01", "schedule": []string{"S1", "OFF", "S1", "S1", "S1", "S1", "S1"}},
	}}))
	ok(e.t, e.call(e.admin, "POST", "/api/admin/rules", map[string]any{"rules": defaultRules(),
		"holidays": []map[string]string{{"date": "2026-11-10", "name": "วันหยุดทดสอบ"}}}))
}

func TestTimesheetAndThaiPay(t *testing.T) {
	e := newEnv(t)
	e.shopWithSchedule()
	p := func(typ, when string) { e.punchAt("E01", "1234", typ, when) }
	p("IN", "2026-11-02 16:00") // จันทร์ = วันหยุดประจำสัปดาห์ แต่มาทำ
	p("OUT", "2026-11-03 00:00")
	p("IN", "2026-11-03 16:10") // สาย 10 นาที (เกิน 5 นาทีที่ผ่อนให้)
	p("OUT", "2026-11-04 01:30")
	p("IN", "2026-11-04 15:55") // OT: 555 − 480 = 75 นาที → ปัดลงเหลือ 60
	p("OUT", "2026-11-05 02:10")
	p("IN", "2026-11-07 16:00") // กลับก่อน 2 ชม.
	p("OUT", "2026-11-07 23:00")
	p("IN", "2026-11-10 16:00") // ทำงานวันหยุดนักขัตฤกษ์
	p("OUT", "2026-11-11 01:00")
	p("IN", "2026-11-11 16:00") // ลืมลงเวลาออก
	p("IN", "2026-11-12 16:04") // สายไม่เกิน 5 นาที = ไม่สาย
	p("OUT", "2026-11-13 01:00")
	ok(t, e.call(e.admin, "POST", "/api/admin/dayplan", map[string]any{"empId": "E01", "date": "2026-11-06", "plan": "leave:sick", "reason": "ไม่สบาย มีใบรับรองแพทย์"}))
	e.at("2026-12-01 10:00")

	rows := e.s.timesheet(e.s.emp("E01"), "2026-11")
	check := func(date, status string, worked, late, early, ot int) DayRow {
		t.Helper()
		r := rowOf(t, rows, date)
		if r.Status != status || r.WorkedMin != worked || r.LateMin != late || r.EarlyMin != early || r.OTMin != ot {
			t.Fatalf("%s: got %s worked=%d late=%d early=%d ot=%d; want %s %d %d %d %d (notes %v)", date, r.Status, r.WorkedMin, r.LateMin, r.EarlyMin, r.OTMin, status, worked, late, early, ot, r.Notes)
		}
		return r
	}
	// วันหยุดไม่มีกะ → ไม่หักพัก = 8 ชม.
	if r := check("2026-11-02", "DAYOFF_WORK", 480, 0, 0, 0); r.DayOffMin != 480 {
		t.Fatal(r.DayOffMin)
	}
	check("2026-11-03", "LATE", 500, 10, 0, 0)
	check("2026-11-04", "PRESENT", 555, 0, 0, 60)
	check("2026-11-05", "ABSENT", 0, 0, 0, 0)
	check("2026-11-06", "LEAVE", 0, 0, 0, 0)
	check("2026-11-07", "PRESENT", 360, 0, 120, 0)
	if r := check("2026-11-10", "HOLIDAY_WORK", 480, 0, 0, 0); r.HolidayMin != 480 {
		t.Fatal(r.HolidayMin)
	}
	if r := check("2026-11-11", "INCOMPLETE", 0, 0, 0, 0); !strings.Contains(strings.Join(r.Notes, ","), "ลืมลงเวลาออก") {
		t.Fatal(r.Notes)
	}
	check("2026-11-12", "PRESENT", 476, 0, 0, 0)
	check("2026-11-16", "OFF", 0, 0, 0, 0)

	pay := e.s.payroll(e.s.emp("E01"), rows)
	// ค่าแรง 500/วัน = 62.5/ชม.
	want := map[string]float64{"base": 2500, "holiday": 500, "leave": 500, "ot": 93.75, "holidayWork": 500, "dayOff": 1000}
	for k, v := range want {
		if pay.Pay[k] != v {
			t.Fatalf("pay[%s] = %v, want %v (all %v)", k, pay.Pay[k], v, pay.Pay)
		}
	}
	if pay.Total != 5093.75 || pay.Absent != 18 || pay.LateCount != 1 || pay.Incomplete != 1 || pay.PaidLeave != 1 {
		t.Fatalf("%+v", pay)
	}

	// รายเดือน ไม่มีตาราง: OT เกิน 8 ชม./วัน, ลาไม่รับค่าจ้างหัก 1/30
	e.punchAt("E02", "0042", "IN", "2026-11-03 16:00")
	e.punchAt("E02", "0042", "OUT", "2026-11-04 01:00")
	ok(t, e.call(e.admin, "POST", "/api/admin/dayplan", map[string]any{"empId": "E02", "date": "2026-11-20", "plan": "leave:unpaid", "reason": "ธุระส่วนตัว"}))
	e.at("2026-12-01 10:00")
	m := e.s.payroll(e.s.emp("E02"), e.s.timesheet(e.s.emp("E02"), "2026-11"))
	if m.Pay["base"] != 15000 || m.Pay["ot"] != 93.75 || m.Pay["deduct"] != 500 || m.Total != 14593.75 || m.Absent != 0 {
		t.Fatalf("monthly %+v", m)
	}

	// Excel ส่งออกได้ครบทุกแท็บ
	res, err := e.admin.Get(e.srv.URL + "/api/admin/export.xlsx?m=2026-11")
	if err != nil || res.StatusCode != 200 {
		t.Fatal(err)
	}
}

func TestPaidLeaveLimit(t *testing.T) {
	e := newEnv(t)
	e.shopWithSchedule()
	for _, d := range []string{"2026-11-03", "2026-11-04", "2026-11-05", "2026-11-06"} {
		ok(t, e.call(e.admin, "POST", "/api/admin/dayplan", map[string]any{"empId": "E01", "date": d, "plan": "leave:personal", "reason": "ธุระ"}))
	}
	e.at("2026-12-01 10:00")
	pay := e.s.payroll(e.s.emp("E01"), e.s.timesheet(e.s.emp("E01"), "2026-11"))
	if pay.PaidLeave != 3 || pay.UnpaidLeave != 1 || pay.Pay["leave"] != 1500 {
		t.Fatalf("ลากิจได้ค่าจ้าง 3 วัน/ปี: %+v", pay)
	}
}

func TestCorrectionsAuditAndLock(t *testing.T) {
	e := newEnv(t)
	e.shopWithSchedule()
	e.punchAt("E01", "1234", "IN", "2026-11-03 16:00")
	e.at("2026-11-04 10:00")
	// ต้องมีเหตุผล
	fails(t, e.call(e.admin, "POST", "/api/admin/punch-add", map[string]any{"empId": "E01", "date": "2026-11-03", "time": "01:05", "type": "OUT"}), "BAD")
	// พนักงานแก้เองไม่ได้
	fails(t, e.call(e.phone, "POST", "/api/admin/punch-add", map[string]any{"empId": "E01", "date": "2026-11-03", "time": "01:05", "type": "OUT", "reason": "ลืมกด"}), "ADMIN")
	ok(t, e.call(e.admin, "POST", "/api/admin/punch-add", map[string]any{"empId": "E01", "date": "2026-11-03", "time": "01:05", "type": "OUT", "reason": "ลืมกดออก หัวหน้ายืนยัน"}))
	r := rowOf(t, e.s.timesheet(e.s.emp("E01"), "2026-11"), "2026-11-03")
	if r.Out != "01:05" || r.WorkedMin != 485 || !r.Edited || r.Status != "PRESENT" {
		t.Fatalf("%+v", r)
	}
	// ยกเลิกรายการ (ไม่ลบจริง)
	inTS := r.Punches[0].TS
	ok(t, e.call(e.admin, "POST", "/api/admin/punch-void", map[string]any{"empId": "E01", "ts": inTS, "reason": "กดผิดคน"}))
	r = rowOf(t, e.s.timesheet(e.s.emp("E01"), "2026-11"), "2026-11-03")
	if r.Status != "INCOMPLETE" || len(r.Punches) != 2 || !r.Punches[0].Voided {
		t.Fatalf("%+v", r)
	}
	if v := e.s.verifyLedger(); v["ok"] != true || v["signed"] != 3 {
		t.Fatal(v)
	}
	audit := e.s.readAudit(50)
	joined := ""
	for _, a := range audit {
		joined += a["action"] + ":" + a["reason"] + "|"
	}
	for _, want := range []string{"เพิ่มเวลาย้อนหลัง:ลืมกดออก หัวหน้ายืนยัน", "ยกเลิกรายการลงเวลา:กดผิดคน", "แก้ตารางงานประจำสัปดาห์"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("audit missing %q in %s", want, joined)
		}
	}
	// ปิดงวด → แก้ไม่ได้, ปลดล็อกต้องมีเหตุผล
	ok(t, e.call(e.admin, "POST", "/api/admin/lock", map[string]any{"month": "2026-11", "lock": true}))
	fails(t, e.call(e.admin, "POST", "/api/admin/punch-add", map[string]any{"empId": "E01", "date": "2026-11-05", "time": "16:00", "type": "IN", "reason": "เพิ่มให้"}), "LOCKED")
	fails(t, e.call(e.admin, "POST", "/api/admin/dayplan", map[string]any{"empId": "E01", "date": "2026-11-05", "plan": "OFF"}), "LOCKED")
	fails(t, e.call(e.admin, "POST", "/api/admin/lock", map[string]any{"month": "2026-11", "lock": false}), "BAD")
	ok(t, e.call(e.admin, "POST", "/api/admin/lock", map[string]any{"month": "2026-11", "lock": false, "reason": "แก้ค่าแรงผิด"}))
}

func TestLedgerTamperDetection(t *testing.T) {
	e := newEnv(t)
	e.setupShop()
	e.punchAt("E01", "1234", "IN", "2026-11-03 16:00")
	e.punchAt("E01", "1234", "OUT", "2026-11-04 01:00")
	e.punchAt("E02", "0042", "IN", "2026-11-04 16:00")
	path := e.s.path("punches.jsonl")
	orig, _ := os.ReadFile(path)
	if v := e.s.verifyLedger(); v["ok"] != true {
		t.Fatal(v)
	}
	// แก้เวลาเข้างานในไฟล์ด้วย Notepad
	lines := strings.Split(strings.TrimSpace(string(orig)), "\n")
	lines[0] = strings.Replace(lines[0], `"ts":`, `"ts":1`, 1)
	_ = os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	s2, _ := openStore(e.s.dir)
	v := s2.verifyLedger()
	if v["ok"] != false || !strings.Contains(strings.Join(v["problems"].([]string), ","), "บรรทัด 1 ถูกแก้ไข") {
		t.Fatal(v)
	}
	// ลบบรรทัดสุดท้ายทิ้ง
	all := strings.Split(strings.TrimSpace(string(orig)), "\n")
	_ = os.WriteFile(path, []byte(strings.Join(all[:2], "\n")+"\n"), 0o644)
	s3, _ := openStore(e.s.dir)
	v = s3.verifyLedger()
	if v["ok"] != false || !strings.Contains(strings.Join(v["problems"].([]string), ","), "รายการท้ายไฟล์หายไป") {
		t.Fatal(v)
	}
}

func TestOTApprovalAndClockBack(t *testing.T) {
	e := newEnv(t)
	e.shopWithSchedule()
	r := defaultRules()
	r.OTAuto = false
	ok(t, e.call(e.admin, "POST", "/api/admin/rules", map[string]any{"rules": r, "holidays": []any{}}))
	e.punchAt("E01", "1234", "IN", "2026-11-03 16:00")
	e.punchAt("E01", "1234", "OUT", "2026-11-04 03:00") // 11 ชม. − พัก 1 = 10 → OT 2 ชม.
	e.at("2026-11-05 10:00")
	row := rowOf(t, e.s.timesheet(e.s.emp("E01"), "2026-11"), "2026-11-03")
	if row.OTMin != 0 || row.OTPending != 120 {
		t.Fatalf("%+v", row)
	}
	ok(t, e.call(e.admin, "POST", "/api/admin/ot", map[string]any{"empId": "E01", "date": "2026-11-03", "approve": true}))
	if row = rowOf(t, e.s.timesheet(e.s.emp("E01"), "2026-11"), "2026-11-03"); row.OTMin != 120 {
		t.Fatalf("%+v", row)
	}
	// มีคนตั้งนาฬิกาคอมย้อนหลังแล้วลงเวลา
	e.punchAt("E02", "0042", "IN", "2026-11-03 18:00")
	if f := e.s.lastPunch("E02").Flags; !strings.Contains(f, "นาฬิกาคอมเดินย้อนหลัง") {
		t.Fatalf("flags = %q", f)
	}
}

func TestEmployeeSelfView(t *testing.T) {
	e := newEnv(t)
	e.shopWithSchedule()
	e.punchAt("E01", "1234", "IN", "2026-11-03 16:20")
	e.punchAt("E01", "1234", "OUT", "2026-11-04 01:00")
	e.at("2026-11-04 12:00")
	fails(t, e.call(e.phone, "POST", "/api/me", map[string]any{"id": "E01", "pin": "0000"}), "PIN")
	me := ok(t, e.call(e.phone, "POST", "/api/me", map[string]any{"id": "E01", "pin": "1234"}))
	sum := me["summary"].(map[string]any)
	if sum["daysWorked"] != 1.0 || sum["lateCount"] != 1.0 || sum["absent"] != 1.0 {
		t.Fatal(me)
	}
	if _, has := me["pay"]; has {
		t.Fatal("employees should not see pay amounts")
	}
}
