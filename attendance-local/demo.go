//go:build demo

package main

// ข้อมูลตัวอย่างสำหรับทดสอบ/ถ่ายภาพหน้าจอเท่านั้น — ไม่รวมในโปรแกรมที่ส่งให้ร้าน
// go build -tags demo ; AMACAMP_DEMO=1 ./amacamp

import (
	"os"
	"sort"
	"time"
)

func init() {
	if os.Getenv("AMACAMP_DEMO") == "1" {
		seedHook = seedDemo
	}
}

func seedDemo(s *Store) {
	if len(s.emps) > 0 {
		return
	}
	s.set.AdminPIN = "7788"
	_ = s.saveSettings()
	week := []string{"S1", "OFF", "S1", "S1", "S1", "S1", "S1"}
	s.emps = []Employee{
		{ID: "E01", Name: "สมชาย", PIN: "1234", Rate: 650, PayType: "daily", Active: true, Schedule: week},
		{ID: "E02", Name: "มานี", PIN: "2222", Rate: 450, PayType: "daily", Active: true, Schedule: []string{"S1", "OFF", "S1", "OFF", "S1", "S1", "S1"}},
		{ID: "E03", Name: "ป้าแดง", PIN: "3333", Rate: 420, PayType: "daily", Active: true, Schedule: week},
		{ID: "E04", Name: "เอก", PIN: "4444", Rate: 15000, PayType: "monthly", Active: true, Schedule: week},
	}
	_ = s.saveEmployees()
	s.sch.Holidays = append(s.sch.Holidays, Holiday{Date: "2026-11-24", Name: "วันลอยกระทง (ร้านกำหนด)"})
	s.sch.Leaves = append(s.sch.Leaves, Leave{EmpID: "E02", Date: "2026-11-13", Type: "sick"})
	_ = s.saveSchedule()
	at := func(d string, hhmm string) int64 { return atTime(d, hhmm) }
	queue := []Punch{}
	add := func(id, typ string, ts int64, ch string) {
		e := s.emp(id)
		queue = append(queue, Punch{TS: ts, ID: id, Name: e.Name, Type: typ, Channel: ch, DeviceName: "iPhone · Safari"})
	}
	start, _ := time.ParseInLocation("2006-01-02", "2026-11-01", ict)
	rnd := uint32(7)
	next := func(n int) int { rnd = rnd*1664525 + 1013904223; return int(rnd>>8) % n }
	for d := start; d.Month() == time.November && d.Day() <= 30; d = d.AddDate(0, 0, 1) {
		date := d.Format("2006-01-02")
		if date > "2026-12-06" {
			break
		}
		for _, e := range s.emps {
			plan, _ := s.planFor(&e, date, int(d.Weekday()))
			if plan == "OFF" || s.leaveOn(e.ID, date) != "" {
				continue
			}
			if e.ID == "E03" && date == "2026-11-18" { // ขาดงาน
				continue
			}
			in := at(date, "15:50") + int64(next(14))*60000
			if next(10) == 0 {
				in = at(date, "16:08") + int64(next(20))*60000 // สาย
			}
			out := at(date, "01:00") + 86400000 + int64(next(40))*60000
			if e.ID == "E01" && (date == "2026-11-07" || date == "2026-11-21") {
				out += 2 * 3600000 // OT
			}
			ch := "phone"
			if e.ID == "E03" {
				ch = "face"
			}
			add(e.ID, "IN", in, ch)
			if (e.ID == "E02" && date == "2026-11-20") || (e.ID == "E03" && date == "2026-11-27") {
				continue // ลืมลงเวลาออก
			}
			add(e.ID, "OUT", out, ch)
		}
	}
	dupTS := at("2026-11-12", "16:02")
	add("E04", "IN", dupTS, "phone")                                            // กดเข้างานซ้ำ (เจ้าของร้านยกเลิกทีหลัง)
	sort.Slice(queue, func(a, b int) bool { return queue[a].TS < queue[b].TS }) // บันทึกตามลำดับเวลาจริง
	for _, p := range queue {
		_ = s.appendPunch(p)
	}
	// การแก้ไขโดยเจ้าของร้าน: เพิ่มเวลาย้อนหลังพร้อมเหตุผล + ยกเลิกรายการที่กดผิด
	_ = s.appendPunch(Punch{TS: at("2026-11-12", "16:00") + 1, ID: "E04", Name: "เอก", Kind: "void", RefTS: dupTS, By: "owner", Reason: "กดเข้างานซ้ำ"})
	s.audit("ยกเลิกรายการลงเวลา", "เอก เข้างาน 12/11/2026 16:00", "กดเข้างานซ้ำ")
	_ = s.appendPunch(Punch{TS: at("2026-11-27", "01:10") + 86400000, ID: "E03", Name: "ป้าแดง", Type: "OUT", Channel: "manual", DeviceName: "เพิ่มโดยเจ้าของร้าน", Reason: "กล้องจำหน้าไม่ได้ หัวหน้ายืนยันเวลา", By: "owner"})
	s.audit("เพิ่มเวลาย้อนหลัง", "ป้าแดง ออกงาน 28/11/2026 01:10", "กล้องจำหน้าไม่ได้ หัวหน้ายืนยันเวลา")
}
