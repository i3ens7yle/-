package main

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ส่งออกงวดเดือนเป็น Excel: สรุปเงินเดือน, ไทม์ชีทรายวัน, รายการน่าสงสัย, บันทึกดิบ, ประวัติการแก้ไข, กติกาที่ใช้
func (s *Store) exportXLSX(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	month := monthOf(r)
	pays, sheets := s.payrollMonth(month)
	raw := []Punch{}
	for _, e := range s.ledger {
		day := shiftDay(e.TS)
		if e.Kind == "void" {
			day = shiftDay(e.RefTS)
		}
		if strings.HasPrefix(day, month) {
			raw = append(raw, e)
		}
	}
	voidedTS := map[string]bool{}
	for _, v := range s.voided {
		voidedTS[v.ID+fmt.Sprint(v.TS)] = true
	}
	audit := s.readAudit(1000)
	rules := s.sch.Rules
	locked := lockedAt(s.sch.Locks[month])
	shop := s.set.ShopName
	s.mu.Unlock()

	f := excelize.NewFile()
	defer f.Close()
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"EFEAE0"}, Pattern: 1},
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "center"}})
	title, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
	money, _ := f.NewStyle(&excelize.Style{NumFmt: 4})
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 4})

	table := func(sheet string, top int, header []string, data [][]any, widths []float64) {
		hc, _ := excelize.CoordinatesToCellName(1, top)
		_ = f.SetSheetRow(sheet, hc, &header)
		end, _ := excelize.CoordinatesToCellName(len(header), top)
		_ = f.SetCellStyle(sheet, hc, end, head)
		for i, row := range data {
			c, _ := excelize.CoordinatesToCellName(1, top+1+i)
			rr := row
			_ = f.SetSheetRow(sheet, c, &rr)
		}
		for i, wd := range widths {
			col, _ := excelize.ColumnNumberToName(i + 1)
			_ = f.SetColWidth(sheet, col, col, wd)
		}
		_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: top, TopLeftCell: fmt.Sprintf("A%d", top+1), ActivePane: "bottomLeft"})
	}

	// 1) สรุปเงินเดือน
	const s1 = "สรุปเงินเดือน"
	_ = f.SetSheetName("Sheet1", s1)
	status := "ยังไม่ปิดงวด"
	if locked != "" {
		status = "ปิดงวดแล้ว " + locked
	}
	_ = f.SetCellValue(s1, "A1", fmt.Sprintf("%s — สรุปเงินเดือน %s (%s)", shop, monthLabel(month), status))
	_ = f.SetCellStyle(s1, "A1", "A1", title)
	ptype := map[string]string{"daily": "รายวัน", "monthly": "รายเดือน"}
	data := [][]any{}
	var sum float64
	for _, p := range pays {
		data = append(data, []any{p.EmpID, p.Name, ptype[p.PayType], p.Rate, p.DaysWorked, p.WorkedH, p.LateCount, p.LateMin, p.EarlyMin, p.Absent,
			p.PaidLeave, p.UnpaidLeave, p.HolidayDays, p.OTH, p.OTPendingH, round2(p.HolidayH + p.HolidayOTH + p.DayOffH + p.DayOffOTH),
			p.Pay["base"], p.Pay["holiday"], p.Pay["leave"], p.Pay["ot"], round2(p.Pay["holidayWork"] + p.Pay["dayOff"]), p.Pay["deduct"], p.Total})
		sum += p.Total
	}
	data = append(data, []any{"", "รวมทั้งหมด", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", round2(sum)})
	table(s1, 3, []string{"รหัส", "ชื่อ", "ประเภท", "ค่าจ้าง", "วันทำงาน", "ชั่วโมงทำงาน", "สาย (ครั้ง)", "สาย (นาที)", "กลับก่อน (นาที)", "ขาด (วัน)",
		"ลาได้ค่าจ้าง (วัน)", "ลาไม่ได้ค่าจ้าง (วัน)", "วันหยุดนักขัตฤกษ์", "OT (ชม.)", "OT รออนุมัติ (ชม.)", "ทำงานวันหยุด (ชม.)",
		"ค่าแรงปกติ", "ค่าจ้างวันหยุด", "ค่าจ้างวันลา", "ค่าล่วงเวลา", "ค่าทำงานวันหยุด", "หัก", "รวมจ่าย"},
		data, []float64{8, 16, 9, 10, 9, 11, 9, 9, 11, 9, 11, 12, 11, 9, 11, 12, 12, 12, 12, 12, 13, 10, 13})
	last := 3 + len(data)
	_ = f.SetCellStyle(s1, "Q4", fmt.Sprintf("W%d", last), money)
	_ = f.SetCellStyle(s1, fmt.Sprintf("W%d", last), fmt.Sprintf("W%d", last), bold)
	_ = f.SetCellValue(s1, fmt.Sprintf("A%d", last+2), "ลงชื่อผู้จัดทำ ...................................      ลงชื่อผู้อนุมัติ ...................................")

	// 2) ไทม์ชีทรายวัน
	const s2 = "ไทม์ชีท"
	_, _ = f.NewSheet(s2)
	data = [][]any{}
	ids := make([]string, 0, len(sheets))
	for id := range sheets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		for _, d := range sheets[id] {
			if d.Status == "FUTURE" && len(d.Punches) == 0 {
				continue
			}
			name := ""
			if e := s.emp(id); e != nil {
				name = e.Name
			}
			edited := ""
			if d.Edited {
				edited = "มีการแก้ไข"
			}
			ot := float64(d.OTMin+d.HolidayOT+d.DayOffOT) / 60
			data = append(data, []any{id, name, d.Date, thaiWeekdays[d.Weekday], d.PlanLabel, d.In, d.Out, round2(float64(d.WorkedMin) / 60),
				d.LateMin, d.EarlyMin, round2(ot), d.StatusLabel, d.Holiday, strings.Join(d.Notes, " / "), edited})
		}
	}
	table(s2, 1, []string{"รหัส", "ชื่อ", "วันที่", "วัน", "แผน", "เข้า", "ออก", "ชม.ทำงาน", "สาย (นาที)", "กลับก่อน (นาที)", "OT (ชม.)", "สถานะ", "วันหยุด", "หมายเหตุ", "แก้ไข"},
		data, []float64{8, 14, 12, 5, 22, 8, 8, 10, 10, 12, 9, 18, 18, 36, 12})

	// 3) รายการน่าสงสัย
	const s3 = "รายการน่าสงสัย"
	_, _ = f.NewSheet(s3)
	data = [][]any{}
	for _, p := range raw {
		if p.Kind == "" && p.Flags != "" {
			data = append(data, []any{shiftDay(p.TS), hm(p.TS), p.ID, p.Name, typeLabel[p.Type], p.DeviceID, p.Flags})
		}
	}
	table(s3, 1, []string{"วันที่", "เวลา", "รหัส", "ชื่อ", "ประเภท", "รหัสเครื่อง", "เรื่อง"}, data, []float64{12, 8, 8, 16, 10, 13, 48})

	// 4) บันทึกทั้งหมด (สมุดบันทึก รวมรายการที่ถูกยกเลิก)
	const s4 = "บันทึกทั้งหมด"
	_, _ = f.NewSheet(s4)
	data = [][]any{}
	chName := map[string]string{"phone": "มือถือพนักงาน", "kiosk": "เครื่องของร้าน (PIN)", "face": "สแกนหน้า", "manual": "เพิ่มโดยเจ้าของร้าน"}
	for _, p := range raw {
		if p.Kind == "void" {
			data = append(data, []any{tOf(p.TS).Format("2006-01-02"), tOf(p.TS).Format("15:04:05"), p.ID, p.Name, "ยกเลิกรายการ " + tOf(p.RefTS).Format("02/01 15:04"), "", "", "", p.Reason, p.Hash})
			continue
		}
		st := ""
		if voidedTS[p.ID+fmt.Sprint(p.TS)] {
			st = "ถูกยกเลิก"
		}
		data = append(data, []any{tOf(p.TS).Format("2006-01-02"), tOf(p.TS).Format("15:04:05"), p.ID, p.Name, typeLabel[p.Type], chName[p.Channel], p.DeviceName, st, strings.TrimPrefix(p.Reason+" "+p.Flags, " "), p.Hash})
	}
	table(s4, 1, []string{"วันที่", "เวลา", "รหัส", "ชื่อ", "รายการ", "ช่องทาง", "อุปกรณ์", "สถานะ", "เหตุผล / หมายเหตุ", "ลายเซ็น"}, data, []float64{12, 10, 8, 16, 22, 18, 22, 11, 40, 34})

	// 5) ประวัติการแก้ไข
	const s5 = "ประวัติการแก้ไข"
	_, _ = f.NewSheet(s5)
	data = [][]any{}
	for _, a := range audit {
		data = append(data, []any{a["when"], a["action"], a["detail"], a["reason"]})
	}
	table(s5, 1, []string{"เวลา", "การกระทำ", "รายละเอียด", "เหตุผล"}, data, []float64{18, 22, 60, 36})

	// 6) กติกาที่ใช้คำนวณ
	const s6 = "กติกาที่ใช้"
	_, _ = f.NewSheet(s6)
	onoff := func(b bool) string {
		if b {
			return "ใช่"
		}
		return "ไม่"
	}
	data = [][]any{
		{"เวลาทำงานปกติต่อวัน (ชม.)", rules.HoursPerDay},
		{"มาสายไม่เกิน (นาที) ไม่นับสาย", rules.GraceMin},
		{"OT เริ่มนับเมื่อเกิน (นาที)", rules.OTMinMin},
		{"ปัด OT ลงทีละ (นาที)", rules.OTRoundMin},
		{"นับ OT อัตโนมัติ", onoff(rules.OTAuto)},
		{"ล่วงเวลาวันทำงาน (เท่า) ม.61", rules.OTRate},
		{"ทำงานวันหยุด เพิ่ม (เท่า) ม.62(1)", rules.HolidayRate},
		{"ลูกจ้างรายวันทำงานวันหยุดประจำสัปดาห์ (เท่า) ม.62(2)", rules.DayOffRate},
		{"ล่วงเวลาในวันหยุด (เท่า) ม.63", rules.HolidayOTRate},
		{"จ่ายค่าจ้างวันหยุดนักขัตฤกษ์ให้ลูกจ้างรายวัน ม.56", onoff(rules.PayHolidays)},
		{"ลาป่วยได้ค่าจ้าง (วัน/ปี) ม.57", rules.SickPaidDays},
		{"ลากิจได้ค่าจ้าง (วัน/ปี) ม.57/1", rules.PersonalPaidDays},
		{"ลาพักร้อน (วัน/ปี) ม.30", rules.AnnualPaidDays},
		{"ไม่จ่ายช่วงมาสาย/กลับก่อน", onoff(rules.DeductLate)},
	}
	table(s6, 1, []string{"กติกา", "ค่า"}, data, []float64{52, 12})

	name := fmt.Sprintf("amacamp-%s.xlsx", month)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if err := f.Write(w); err != nil {
		http.Error(w, err.Error(), 500)
	}
}
