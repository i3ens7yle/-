package main

// ไทม์ชีทแบบมืออาชีพ: กะ/ตารางงาน, ลา, วันหยุดตามประเพณี, OT, ค่าจ้างตามกฎหมายแรงงานไทย,
// การแก้ไขที่ต้องมีเหตุผลและตรวจสอบย้อนหลังได้, ปิดงวด, ตรวจนาฬิกาคอม

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Shift struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Start    string `json:"start"`
	End      string `json:"end"`
	BreakMin int    `json:"breakMin"`
}

type Leave struct {
	EmpID string `json:"empId"`
	Date  string `json:"date"`
	Type  string `json:"type"` // sick / personal / annual / unpaid
}

type Holiday struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

// กติกาคำนวณ — ค่าเริ่มต้นตาม พ.ร.บ.คุ้มครองแรงงาน (ปรับได้)
type Rules struct {
	GraceMin         int     `json:"graceMin"`         // มาสายไม่เกินกี่นาทีไม่นับว่าสาย
	OTMinMin         int     `json:"otMinMin"`         // ทำเกินเวลาขั้นต่ำกี่นาทีจึงเริ่มนับ OT
	OTRoundMin       int     `json:"otRoundMin"`       // ปัด OT ลงทีละกี่นาที
	OTAuto           bool    `json:"otAuto"`           // นับ OT อัตโนมัติ (ปิด = เจ้าของร้านต้องอนุมัติรายวัน)
	OTRate           float64 `json:"otRate"`           // ล่วงเวลาวันทำงาน (มาตรา 61) 1.5 เท่า
	HolidayRate      float64 `json:"holidayRate"`      // ทำงานวันหยุดที่ได้ค่าจ้างอยู่แล้ว (มาตรา 62(1)) เพิ่ม 1 เท่า
	HolidayOTRate    float64 `json:"holidayOTRate"`    // ล่วงเวลาในวันหยุด (มาตรา 63) 3 เท่า
	DayOffRate       float64 `json:"dayOffRate"`       // ลูกจ้างรายวันทำงานวันหยุดประจำสัปดาห์ (มาตรา 62(2)) 2 เท่า
	HoursPerDay      float64 `json:"hoursPerDay"`      // เวลาทำงานปกติ/วัน (ไม่เกิน 8)
	PayHolidays      bool    `json:"payHolidays"`      // จ่ายค่าจ้างวันหยุดตามประเพณีให้ลูกจ้างรายวัน (มาตรา 56)
	DeductLate       bool    `json:"deductLate"`       // ไม่จ่ายค่าจ้างช่วงที่มาสาย/กลับก่อน (ตามสัดส่วนเวลา)
	SickPaidDays     int     `json:"sickPaidDays"`     // ลาป่วยได้ค่าจ้าง/ปี (มาตรา 57) 30
	PersonalPaidDays int     `json:"personalPaidDays"` // ลากิจได้ค่าจ้าง/ปี (มาตรา 57/1) 3
	AnnualPaidDays   int     `json:"annualPaidDays"`   // ลาพักร้อน/ปี (มาตรา 30) 6
}

type Schedule struct {
	Shifts   []Shift                      `json:"shifts"`
	Roster   map[string]map[string]string `json:"roster"` // วันที่ → รหัสพนักงาน → รหัสกะ | "OFF" (แก้เฉพาะวัน)
	Leaves   []Leave                      `json:"leaves"`
	Holidays []Holiday                    `json:"holidays"`
	OTOK     map[string]bool              `json:"otApproved"` // "รหัส|วันที่"
	Locks    map[string]int64             `json:"locks"`      // เดือนที่ปิดงวดแล้ว → เวลาที่ปิด
	Rules    Rules                        `json:"rules"`
}

var leaveLabel = map[string]string{"sick": "ลาป่วย", "personal": "ลากิจ", "annual": "ลาพักร้อน", "unpaid": "ลาไม่รับค่าจ้าง"}
var thaiWeekdays = []string{"อา", "จ", "อ", "พ", "พฤ", "ศ", "ส"}

func defaultRules() Rules {
	return Rules{GraceMin: 5, OTMinMin: 30, OTRoundMin: 30, OTAuto: true, OTRate: 1.5, HolidayRate: 1, HolidayOTRate: 3,
		DayOffRate: 2, HoursPerDay: 8, PayHolidays: true, SickPaidDays: 30, PersonalPaidDays: 3, AnnualPaidDays: 6}
}

// วันหยุดตามประเพณีที่วันที่ตายตัว (วันพระ เช่น มาฆะ/วิสาขะ/อาสาฬหะ เปลี่ยนทุกปี ให้เจ้าของร้านเพิ่มเอง)
func fixedHolidays(year int) []Holiday {
	list := [][2]string{
		{"01-01", "วันขึ้นปีใหม่"}, {"04-06", "วันจักรี"}, {"04-13", "วันสงกรานต์"}, {"04-14", "วันสงกรานต์"},
		{"04-15", "วันสงกรานต์"}, {"05-01", "วันแรงงานแห่งชาติ"}, {"05-04", "วันฉัตรมงคล"},
		{"06-03", "วันเฉลิมพระชนมพรรษาพระราชินี"}, {"07-28", "วันเฉลิมพระชนมพรรษา ร.10"}, {"08-12", "วันแม่แห่งชาติ"},
		{"10-13", "วันนวมินทรมหาราช"}, {"10-23", "วันปิยมหาราช"}, {"12-05", "วันพ่อแห่งชาติ"}, {"12-10", "วันรัฐธรรมนูญ"},
		{"12-31", "วันสิ้นปี"},
	}
	out := []Holiday{}
	for _, h := range list {
		out = append(out, Holiday{Date: fmt.Sprintf("%d-%s", year, h[0]), Name: h[1]})
	}
	return out
}

func (s *Store) loadSchedule() error {
	s.sch = Schedule{}
	err := readJSON(s.path("schedule.json"), &s.sch)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("อ่าน schedule.json ไม่ได้: %w", err)
	}
	fresh := errors.Is(err, fs.ErrNotExist)
	if fresh {
		s.sch.Rules = defaultRules()
		s.sch.Shifts = []Shift{{ID: "S1", Name: "กะเย็น", Start: "16:00", End: "01:00", BreakMin: 60}}
		y := nowFunc().In(ict).Year()
		s.sch.Holidays = append(fixedHolidays(y), fixedHolidays(y+1)...)
	}
	if s.sch.Roster == nil {
		s.sch.Roster = map[string]map[string]string{}
	}
	if s.sch.OTOK == nil {
		s.sch.OTOK = map[string]bool{}
	}
	if s.sch.Locks == nil {
		s.sch.Locks = map[string]int64{}
	}
	if s.sch.Leaves == nil {
		s.sch.Leaves = []Leave{}
	}
	if s.sch.Holidays == nil {
		s.sch.Holidays = []Holiday{}
	}
	if s.sch.Shifts == nil {
		s.sch.Shifts = []Shift{}
	}
	if s.sch.Rules.HoursPerDay <= 0 {
		s.sch.Rules.HoursPerDay = 8
	}
	if fresh {
		return s.saveSchedule()
	}
	return nil
}

func (s *Store) saveSchedule() error { return writeJSON(s.path("schedule.json"), s.sch) }

// ───────────────────────── ประวัติการแก้ไข ─────────────────────────

type AuditRec struct {
	TS     int64  `json:"ts"`
	Action string `json:"action"`
	Detail string `json:"detail"`
	Reason string `json:"reason,omitempty"`
}

func (s *Store) audit(action, detail, reason string) {
	b, _ := json.Marshal(AuditRec{TS: nowMS(), Action: action, Detail: detail, Reason: reason})
	f, err := os.OpenFile(s.path("audit.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

func (s *Store) readAudit(limit int) []map[string]string {
	b, _ := os.ReadFile(s.path("audit.jsonl"))
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	out := []map[string]string{}
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		var a AuditRec
		if json.Unmarshal([]byte(lines[i]), &a) == nil && a.TS > 0 {
			out = append(out, map[string]string{"when": tOf(a.TS).Format("02/01/2006 15:04"), "action": a.Action, "detail": a.Detail, "reason": a.Reason})
		}
	}
	return out
}

// ───────────────────────── นาฬิกาคอม ─────────────────────────

type clockState struct {
	Checked int64   `json:"checked"`
	Offset  float64 `json:"offsetSec"` // คอมเร็วกว่าเวลาจริงกี่วินาที (ติดลบ = ช้ากว่า)
	Source  string  `json:"source"`
	Known   bool    `json:"known"`
}

// เทียบนาฬิกาคอมกับเวลาจากอินเทอร์เน็ต (ถ้าไม่มีเน็ตก็ข้าม)
func checkClock() (clockState, error) {
	c := http.Client{Timeout: 6 * time.Second}
	for _, u := range []string{"https://www.google.com/", "https://www.cloudflare.com/", "https://www.microsoft.com/"} {
		t0 := time.Now()
		resp, err := c.Head(u)
		if err != nil {
			continue
		}
		t1 := time.Now()
		resp.Body.Close()
		srv, err := http.ParseTime(resp.Header.Get("Date"))
		if err != nil {
			continue
		}
		mid := t0.Add(t1.Sub(t0) / 2)
		host := strings.TrimSuffix(strings.TrimPrefix(u, "https://"), "/")
		return clockState{Checked: time.Now().UnixMilli(), Offset: math.Round(mid.Sub(srv).Seconds()), Source: host, Known: true}, nil
	}
	return clockState{}, errors.New("ไม่มีอินเทอร์เน็ต")
}

func (c clockState) warning() string {
	if !c.Known || math.Abs(c.Offset) <= 120 {
		return ""
	}
	dir := "เร็ว"
	if c.Offset < 0 {
		dir = "ช้า"
	}
	return fmt.Sprintf("นาฬิกาคอมเครื่องนี้%sไป %d นาที — ตั้งเวลาให้ตรง (Windows: ตั้งค่า > เวลาและภาษา > ซิงค์ทันที)", dir, int(math.Round(math.Abs(c.Offset)/60)))
}

// ───────────────────────── คำนวณรายวัน ─────────────────────────

type PunchView struct {
	TS      int64  `json:"ts"`
	Time    string `json:"time"`
	Type    string `json:"type"`
	Label   string `json:"label"`
	Channel string `json:"channel"`
	Photo   string `json:"photo,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Flags   string `json:"flags,omitempty"`
	Voided  bool   `json:"voided,omitempty"`
}

type DayRow struct {
	Date        string      `json:"date"`
	Label       string      `json:"label"`
	Weekday     int         `json:"weekday"`
	Plan        string      `json:"plan"` // รหัสกะ / "OFF" / "" (ไม่มีตาราง)
	PlanLabel   string      `json:"planLabel"`
	PlanCustom  bool        `json:"planCustom"` // แก้เฉพาะวันนี้
	Holiday     string      `json:"holiday,omitempty"`
	Leave       string      `json:"leave,omitempty"`
	Punches     []PunchView `json:"punches"`
	In          string      `json:"in"`
	Out         string      `json:"out"`
	WorkedMin   int         `json:"workedMin"`
	LateMin     int         `json:"lateMin"`
	EarlyMin    int         `json:"earlyMin"`
	OTMin       int         `json:"otMin"`
	OTPending   int         `json:"otPending"`
	HolidayMin  int         `json:"holidayMin"`
	HolidayOT   int         `json:"holidayOTMin"`
	DayOffMin   int         `json:"dayOffMin"`
	DayOffOT    int         `json:"dayOffOTMin"`
	Status      string      `json:"status"`
	StatusLabel string      `json:"statusLabel"`
	Notes       []string    `json:"notes"`
	Edited      bool        `json:"edited"`
	Paid        bool        `json:"-"` // ลาแบบได้ค่าจ้าง (คำนวณตอนสรุป)
}

var statusLabel2 = map[string]string{
	"PRESENT": "มาทำงาน", "LATE": "มาสาย", "INCOMPLETE": "ลงเวลาไม่ครบ", "WORKING": "กำลังทำงาน", "ABSENT": "ขาดงาน",
	"LEAVE": "ลา", "HOLIDAY": "วันหยุดนักขัตฤกษ์", "HOLIDAY_WORK": "ทำงานวันหยุดนักขัตฤกษ์", "OFF": "วันหยุด",
	"DAYOFF_WORK": "ทำงานวันหยุดประจำสัปดาห์", "NONE": "-", "FUTURE": "",
}

func (s *Store) shiftByID(id string) *Shift {
	for i := range s.sch.Shifts {
		if s.sch.Shifts[i].ID == id {
			return &s.sch.Shifts[i]
		}
	}
	return nil
}

func hasSchedule(e *Employee) bool {
	for _, v := range e.Schedule {
		if v != "" {
			return true
		}
	}
	return false
}

func (s *Store) planFor(e *Employee, date string, wd int) (string, bool) {
	if m := s.sch.Roster[date]; m != nil {
		if v, ok := m[e.ID]; ok {
			return v, true
		}
	}
	if !hasSchedule(e) {
		return "", false
	}
	if wd < len(e.Schedule) && e.Schedule[wd] != "" && s.shiftByID(e.Schedule[wd]) != nil {
		return e.Schedule[wd], false
	}
	return "OFF", false
}

func (s *Store) holidayOn(date string) string {
	for _, h := range s.sch.Holidays {
		if h.Date == date {
			return h.Name
		}
	}
	return ""
}

func (s *Store) leaveOn(empID, date string) string {
	for _, l := range s.sch.Leaves {
		if l.EmpID == empID && l.Date == date {
			return l.Type
		}
	}
	return ""
}

func (s *Store) isLocked(date string) bool { return len(date) >= 7 && s.sch.Locks[date[:7]] > 0 }

func atTime(date, hhmm string) int64 {
	t, _ := time.ParseInLocation("2006-01-02 15:04", date+" "+hhmm, ict)
	return t.UnixMilli()
}

type pair struct{ in, out *Punch }

// จับคู่ เข้า→ออก ของพนักงาน 1 คน แยกตามวันทำงาน (กะดึก: นับเป็นวันที่เข้างาน)
func (s *Store) pairsByDate(empID string) map[string][]pair {
	maxMs := int64(s.set.MaxShiftHours) * 3600000
	out := map[string][]pair{}
	add := func(p pair) {
		d := ""
		if p.in != nil {
			d = shiftDay(p.in.TS)
		} else {
			d = shiftDay(p.out.TS)
		}
		out[d] = append(out[d], p)
	}
	var pending *Punch
	for i := range s.punches {
		p := &s.punches[i]
		if p.ID != empID {
			continue
		}
		if p.Type == "IN" {
			if pending != nil {
				add(pair{pending, nil})
			}
			pending = p
		} else if pending != nil && p.TS-pending.TS <= maxMs {
			add(pair{pending, p})
			pending = nil
		} else {
			if pending != nil {
				add(pair{pending, nil})
			}
			pending = nil
			add(pair{nil, p})
		}
	}
	if pending != nil {
		add(pair{pending, nil})
	}
	return out
}

func (s *Store) planLabel(plan string) string {
	switch plan {
	case "":
		return "ไม่มีตาราง"
	case "OFF":
		return "วันหยุด"
	}
	if sh := s.shiftByID(plan); sh != nil {
		return sh.Name + " " + sh.Start + "–" + sh.End
	}
	return plan
}

func monthDays(month string) []string {
	t, err := time.ParseInLocation("2006-01", month, ict)
	if err != nil {
		return nil
	}
	out := []string{}
	for d := t; d.Month() == t.Month(); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func (s *Store) timesheet(e *Employee, month string) []DayRow {
	r := s.sch.Rules
	today := shiftDay(nowMS())
	maxMs := int64(s.set.MaxShiftHours) * 3600000
	byDate := s.pairsByDate(e.ID)
	voidBy := map[string][]Punch{}
	for _, v := range s.voided {
		if v.ID == e.ID {
			voidBy[shiftDay(v.TS)] = append(voidBy[shiftDay(v.TS)], v)
		}
	}
	rows := []DayRow{}
	for _, date := range monthDays(month) {
		t, _ := time.ParseInLocation("2006-01-02", date, ict)
		wd := int(t.Weekday())
		row := DayRow{Date: date, Weekday: wd, Label: fmt.Sprintf("%s %d", thaiWeekdays[wd], t.Day()), Punches: []PunchView{}, Notes: []string{}}
		row.Plan, row.PlanCustom = s.planFor(e, date, wd)
		row.PlanLabel = s.planLabel(row.Plan)
		row.Holiday = s.holidayOn(date)
		row.Leave = s.leaveOn(e.ID, date)
		sh := s.shiftByID(row.Plan)

		pairs := byDate[date]
		var firstIn, lastOut int64
		raw, missing, working := 0, 0, false
		for _, p := range pairs {
			for _, x := range []*Punch{p.in, p.out} {
				if x == nil {
					continue
				}
				row.Punches = append(row.Punches, PunchView{TS: x.TS, Time: tOf(x.TS).Format("15:04"), Type: x.Type, Label: typeLabel[x.Type],
					Channel: x.Channel, Photo: x.Photo, Reason: x.Reason, Flags: x.Flags})
				if x.Channel == "manual" {
					row.Edited = true
				}
			}
			if p.in != nil && (firstIn == 0 || p.in.TS < firstIn) {
				firstIn = p.in.TS
			}
			if p.out != nil && p.out.TS > lastOut {
				lastOut = p.out.TS
			}
			switch {
			case p.in != nil && p.out != nil:
				raw += int((p.out.TS - p.in.TS) / 60000)
			case p.in != nil && nowMS()-p.in.TS < maxMs:
				working = true
			default:
				missing++
				if p.in == nil {
					row.Notes = append(row.Notes, "ลืมลงเวลาเข้า")
				} else {
					row.Notes = append(row.Notes, "ลืมลงเวลาออก")
				}
			}
		}
		for _, v := range voidBy[date] {
			row.Punches = append(row.Punches, PunchView{TS: v.TS, Time: tOf(v.TS).Format("15:04"), Type: v.Type, Label: typeLabel[v.Type], Channel: v.Channel, Photo: v.Photo, Voided: true})
			row.Edited = true
		}
		sort.SliceStable(row.Punches, func(a, b int) bool { return row.Punches[a].TS < row.Punches[b].TS })
		if firstIn > 0 {
			row.In = hm(firstIn)
		}
		if lastOut > 0 {
			row.Out = hm(lastOut)
		}

		// เวลาทำงาน − พัก (ตามกะ เมื่อทำงานเกิน 5 ชม.)
		capacity := int(r.HoursPerDay * 60)
		brk := 0
		if sh != nil {
			start, end := atTime(date, sh.Start), atTime(date, sh.End)
			if end <= start {
				end += 86400000
			}
			if raw >= 300 {
				brk = sh.BreakMin
			}
			capacity = int((end-start)/60000) - sh.BreakMin
			if firstIn > 0 {
				if late := int((firstIn - start) / 60000); late > r.GraceMin {
					row.LateMin = late
				}
			}
			if lastOut > 0 && !working {
				if early := int((end - lastOut) / 60000); early > r.GraceMin {
					row.EarlyMin = early
				}
			}
		} else if e.Start != "" && firstIn > 0 { // ไม่มีกะ: ใช้เวลาเริ่มงานของพนักงาน
			if late := int((firstIn - atTime(date, e.Start)) / 60000); late > r.GraceMin && late < 720 {
				row.LateMin = late
			}
		}
		row.WorkedMin = raw - brk
		if row.WorkedMin < 0 {
			row.WorkedMin = 0
		}
		ot := row.WorkedMin - capacity
		if ot < r.OTMinMin || ot <= 0 {
			ot = 0
		} else if r.OTRoundMin > 0 {
			ot = ot / r.OTRoundMin * r.OTRoundMin
		}
		normal := row.WorkedMin - ot
		if normal > capacity {
			normal = capacity
		}
		if !r.OTAuto && !s.sch.OTOK[e.ID+"|"+date] {
			row.OTPending, ot = ot, 0
		}
		switch {
		case row.Holiday != "" && row.WorkedMin > 0:
			row.HolidayMin, row.HolidayOT = normal, ot
		case row.Plan == "OFF" && row.WorkedMin > 0:
			row.DayOffMin, row.DayOffOT = normal, ot
		default:
			row.OTMin = ot
		}

		// สถานะ
		has := len(pairs) > 0
		switch {
		case date > today:
			row.Status = "FUTURE"
		case has && missing > 0:
			row.Status = "INCOMPLETE"
		case has && working && raw == 0:
			row.Status = "WORKING"
		case has && row.Holiday != "":
			row.Status = "HOLIDAY_WORK"
		case has && row.Plan == "OFF":
			row.Status = "DAYOFF_WORK"
		case has && row.LateMin > 0:
			row.Status = "LATE"
		case has:
			row.Status = "PRESENT"
		case row.Leave != "":
			row.Status = "LEAVE"
		case row.Holiday != "":
			row.Status = "HOLIDAY"
		case row.Plan == "OFF":
			row.Status = "OFF"
		case row.Plan != "" && date < today:
			row.Status = "ABSENT"
		case row.Plan != "":
			row.Status = "FUTURE" // วันนี้ยังไม่มา (ยังไม่ถือว่าขาด)
		default:
			row.Status = "NONE"
		}
		row.StatusLabel = statusLabel2[row.Status]
		if row.Status == "LEAVE" {
			row.StatusLabel = leaveLabel[row.Leave]
		}
		if row.LateMin > 0 {
			row.Notes = append(row.Notes, fmt.Sprintf("สาย %d นาที", row.LateMin))
		}
		if row.EarlyMin > 0 {
			row.Notes = append(row.Notes, fmt.Sprintf("กลับก่อน %d นาที", row.EarlyMin))
		}
		if row.OTPending > 0 {
			row.Notes = append(row.Notes, fmt.Sprintf("OT %s ชม. รออนุมัติ", hours(row.OTPending)))
		}
		if row.Leave != "" && has {
			row.Notes = append(row.Notes, "มีวันลาแต่มาทำงาน")
		}
		for _, p := range row.Punches {
			if p.Flags != "" && !p.Voided {
				row.Notes = append(row.Notes, p.Flags)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func hours(min int) string { return strconv.FormatFloat(float64(min)/60, 'f', -1, 64) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// ───────────────────────── ค่าจ้างรายเดือน ─────────────────────────

type PayRow struct {
	EmpID       string             `json:"empId"`
	Name        string             `json:"name"`
	PayType     string             `json:"payType"`
	Rate        float64            `json:"rate"`
	DaysWorked  int                `json:"daysWorked"`
	WorkedH     float64            `json:"workedH"`
	LateCount   int                `json:"lateCount"`
	LateMin     int                `json:"lateMin"`
	EarlyMin    int                `json:"earlyMin"`
	Absent      int                `json:"absent"`
	Incomplete  int                `json:"incomplete"`
	Leaves      map[string]int     `json:"leaves"`
	PaidLeave   int                `json:"paidLeave"`
	UnpaidLeave int                `json:"unpaidLeave"`
	HolidayDays int                `json:"holidayDays"`
	OTH         float64            `json:"otH"`
	OTPendingH  float64            `json:"otPendingH"`
	HolidayH    float64            `json:"holidayH"`
	HolidayOTH  float64            `json:"holidayOTH"`
	DayOffH     float64            `json:"dayOffH"`
	DayOffOTH   float64            `json:"dayOffOTH"`
	Pay         map[string]float64 `json:"pay"` // base, holiday, leave, ot, holidayWork, dayOff, deduct
	Total       float64            `json:"total"`
}

// ลาแบบได้ค่าจ้าง: นับสะสมทั้งปี ไม่เกินสิทธิ์ตามกฎหมาย
func (s *Store) paidLeave(empID, date, typ string) bool {
	limit := map[string]int{"sick": s.sch.Rules.SickPaidDays, "personal": s.sch.Rules.PersonalPaidDays, "annual": s.sch.Rules.AnnualPaidDays}[typ]
	used := 0
	for _, l := range s.sch.Leaves {
		if l.EmpID == empID && l.Type == typ && l.Date[:4] == date[:4] && l.Date <= date {
			used++
		}
	}
	return used <= limit
}

func (s *Store) payroll(e *Employee, rows []DayRow) PayRow {
	r := s.sch.Rules
	p := PayRow{EmpID: e.ID, Name: e.Name, PayType: e.payType(), Rate: e.Rate, Leaves: map[string]int{}, Pay: map[string]float64{}}
	workedMin, otMin, otPend, holMin, holOT, offMin, offOT := 0, 0, 0, 0, 0, 0, 0
	normalDays := 0
	for i := range rows {
		d := &rows[i]
		workedMin += d.WorkedMin
		otMin += d.OTMin
		otPend += d.OTPending
		holMin += d.HolidayMin
		holOT += d.HolidayOT
		offMin += d.DayOffMin
		offOT += d.DayOffOT
		p.LateMin += d.LateMin
		p.EarlyMin += d.EarlyMin
		if d.LateMin > 0 {
			p.LateCount++
		}
		switch d.Status {
		case "PRESENT", "LATE", "INCOMPLETE", "WORKING":
			p.DaysWorked++
			normalDays++
		case "HOLIDAY_WORK", "DAYOFF_WORK":
			p.DaysWorked++
		case "ABSENT":
			p.Absent++
		case "LEAVE":
			p.Leaves[d.Leave]++
			if d.Leave != "unpaid" && s.paidLeave(e.ID, d.Date, d.Leave) {
				p.PaidLeave++
			} else {
				p.UnpaidLeave++
			}
		}
		if d.Status == "INCOMPLETE" {
			p.Incomplete++
		}
		if d.Holiday != "" && d.Status != "FUTURE" {
			p.HolidayDays++
		}
	}
	h := func(m int) float64 { return round2(float64(m) / 60) }
	p.WorkedH, p.OTH, p.OTPendingH, p.HolidayH, p.HolidayOTH, p.DayOffH, p.DayOffOTH = h(workedMin), h(otMin), h(otPend), h(holMin), h(holOT), h(offMin), h(offOT)

	if e.payType() == "monthly" {
		daily := e.Rate / 30
		hourly := daily / r.HoursPerDay
		p.Pay["base"] = e.Rate
		p.Pay["ot"] = p.OTH * hourly * r.OTRate
		p.Pay["holidayWork"] = p.HolidayH*hourly*r.HolidayRate + p.HolidayOTH*hourly*r.HolidayOTRate
		p.Pay["dayOff"] = p.DayOffH*hourly*r.HolidayRate + p.DayOffOTH*hourly*r.HolidayOTRate
		p.Pay["deduct"] = float64(p.Absent+p.UnpaidLeave) * daily
		if r.DeductLate {
			p.Pay["deduct"] += float64(p.LateMin+p.EarlyMin) * hourly / 60
		}
	} else {
		hourly := e.Rate / r.HoursPerDay
		p.Pay["base"] = float64(normalDays) * e.Rate
		if r.PayHolidays {
			p.Pay["holiday"] = float64(p.HolidayDays) * e.Rate
		}
		p.Pay["leave"] = float64(p.PaidLeave) * e.Rate
		p.Pay["ot"] = p.OTH * hourly * r.OTRate
		p.Pay["holidayWork"] = p.HolidayH*hourly*r.HolidayRate + p.HolidayOTH*hourly*r.HolidayOTRate
		p.Pay["dayOff"] = p.DayOffH*hourly*r.DayOffRate + p.DayOffOTH*hourly*r.HolidayOTRate
		if r.DeductLate {
			p.Pay["deduct"] = float64(p.LateMin+p.EarlyMin) * hourly / 60
		}
	}
	for k, v := range p.Pay {
		p.Pay[k] = round2(v)
	}
	p.Total = round2(p.Pay["base"] + p.Pay["holiday"] + p.Pay["leave"] + p.Pay["ot"] + p.Pay["holidayWork"] + p.Pay["dayOff"] - p.Pay["deduct"])
	return p
}

func (e *Employee) payType() string {
	if e.PayType == "monthly" {
		return "monthly"
	}
	return "daily"
}

func (s *Store) payrollMonth(month string) ([]PayRow, map[string][]DayRow) {
	rows := []PayRow{}
	sheets := map[string][]DayRow{}
	for i := range s.emps {
		e := &s.emps[i]
		ts := s.timesheet(e, month)
		worked := false
		for _, d := range ts {
			if len(d.Punches) > 0 || d.Leave != "" {
				worked = true
			}
		}
		if !e.Active && !worked {
			continue
		}
		sheets[e.ID] = ts
		rows = append(rows, s.payroll(e, ts))
	}
	return rows, sheets
}

// ───────────────────────── API ─────────────────────────

func monthOf(r *http.Request) string {
	m := r.URL.Query().Get("m")
	if _, err := time.Parse("2006-01", m); err != nil {
		return shiftDay(nowMS())[:7]
	}
	return m
}

func monthLabel(month string) string {
	t, _ := time.ParseInLocation("2006-01", month, ict)
	return thaiMonths[t.Month()-1] + " " + strconv.Itoa(t.Year()+543)
}

func (s *Store) apiSchedule(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	emps := []map[string]any{}
	for _, e := range s.emps {
		if e.Active {
			sc := e.Schedule
			if len(sc) != 7 {
				sc = make([]string, 7)
			}
			emps = append(emps, map[string]any{"id": e.ID, "name": e.Name, "schedule": sc})
		}
	}
	return map[string]any{"shifts": s.sch.Shifts, "rules": s.sch.Rules, "holidays": s.sch.Holidays, "employees": emps}, nil
}

func (s *Store) apiSaveShifts(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		Shifts []Shift `json:"shifts"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	clean := []Shift{}
	for i, sh := range in.Shifts {
		sh.Name, sh.Start, sh.End = strings.TrimSpace(sh.Name), strings.ReplaceAll(strings.TrimSpace(sh.Start), ".", ":"), strings.ReplaceAll(strings.TrimSpace(sh.End), ".", ":")
		if sh.Name == "" && sh.Start == "" {
			continue
		}
		if sh.ID == "" {
			for n := 1; ; n++ {
				if id := "S" + strconv.Itoa(n); !seen[id] && s.shiftByID(id) == nil {
					sh.ID = id
					break
				}
			}
		}
		if minutesOf(sh.Start) < 0 || minutesOf(sh.End) < 0 || sh.Name == "" {
			return nil, uerr(fmt.Sprintf("กะแถวที่ %d: ต้องมีชื่อ และเวลาแบบ 16:00", i+1), "BAD")
		}
		sh.BreakMin = clamp(sh.BreakMin, 0, 240)
		sh.Start, sh.End = fmt.Sprintf("%02d:%02d", minutesOf(sh.Start)/60, minutesOf(sh.Start)%60), fmt.Sprintf("%02d:%02d", minutesOf(sh.End)/60, minutesOf(sh.End)%60)
		seen[sh.ID] = true
		clean = append(clean, sh)
	}
	s.sch.Shifts = clean
	desc := []string{}
	for _, sh := range clean {
		desc = append(desc, fmt.Sprintf("%s %s–%s พัก %d นาที", sh.Name, sh.Start, sh.End, sh.BreakMin))
	}
	s.audit("แก้ไขกะ", strings.Join(desc, " / "), "")
	return map[string]any{"shifts": s.sch.Shifts}, s.saveSchedule()
}

func (s *Store) apiSaveEmpSchedule(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		Items []struct {
			ID       string   `json:"id"`
			Schedule []string `json:"schedule"`
		} `json:"items"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	for _, it := range in.Items {
		e := s.emp(it.ID)
		if e == nil || len(it.Schedule) != 7 {
			continue
		}
		sc := make([]string, 7)
		has := false
		for i, v := range it.Schedule {
			if v == "OFF" || s.shiftByID(v) != nil {
				sc[i] = v
				has = true
			}
		}
		if !has {
			sc = nil
		}
		old := strings.Join(e.Schedule, ",")
		e.Schedule = sc
		if old != strings.Join(sc, ",") {
			parts := []string{}
			for i, v := range sc {
				parts = append(parts, thaiWeekdays[i]+":"+s.planLabel(v))
			}
			s.audit("แก้ตารางงานประจำสัปดาห์", e.Name+" → "+strings.Join(parts, ", "), "")
		}
	}
	return nil, s.saveEmployees()
}

func (s *Store) apiSaveRules(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		Rules    Rules     `json:"rules"`
		Holidays []Holiday `json:"holidays"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	x := in.Rules
	x.GraceMin, x.OTMinMin, x.OTRoundMin = clamp(x.GraceMin, 0, 60), clamp(x.OTMinMin, 0, 240), clamp(x.OTRoundMin, 0, 60)
	x.SickPaidDays, x.PersonalPaidDays, x.AnnualPaidDays = clamp(x.SickPaidDays, 0, 365), clamp(x.PersonalPaidDays, 0, 365), clamp(x.AnnualPaidDays, 0, 365)
	if x.HoursPerDay <= 0 || x.HoursPerDay > 12 {
		x.HoursPerDay = 8
	}
	for _, v := range []*float64{&x.OTRate, &x.HolidayRate, &x.HolidayOTRate, &x.DayOffRate} {
		if *v < 0 || *v > 10 {
			*v = 1
		}
	}
	hol := []Holiday{}
	for _, h := range in.Holidays {
		if _, err := time.Parse("2006-01-02", h.Date); err == nil {
			hol = append(hol, Holiday{Date: h.Date, Name: strings.TrimSpace(h.Name)})
		}
	}
	sort.Slice(hol, func(a, b int) bool { return hol[a].Date < hol[b].Date })
	before, _ := json.Marshal(s.sch.Rules)
	after, _ := json.Marshal(x)
	if string(before) != string(after) {
		s.audit("แก้กติกาคำนวณ", string(after), "")
	}
	if len(hol) != len(s.sch.Holidays) {
		s.audit("แก้วันหยุดนักขัตฤกษ์", fmt.Sprintf("%d วัน → %d วัน", len(s.sch.Holidays), len(hol)), "")
	}
	s.sch.Rules, s.sch.Holidays = x, hol
	return map[string]any{"rules": x, "holidays": hol}, s.saveSchedule()
}

func (s *Store) apiTimesheet(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	month := monthOf(r)
	e := s.emp(r.URL.Query().Get("emp"))
	if e == nil {
		for i := range s.emps {
			if s.emps[i].Active {
				e = &s.emps[i]
				break
			}
		}
	}
	if e == nil {
		return nil, uerr("ยังไม่มีพนักงาน", "BAD")
	}
	rows := s.timesheet(e, month)
	pay := s.payroll(e, rows)
	opts := []map[string]string{}
	for _, sh := range s.sch.Shifts {
		opts = append(opts, map[string]string{"id": sh.ID, "label": s.planLabel(sh.ID)})
	}
	return map[string]any{
		"employee": map[string]any{"id": e.ID, "name": e.Name, "payType": e.payType(), "rate": e.Rate},
		"month":    month, "label": monthLabel(month), "rows": rows, "pay": pay, "shifts": opts,
		"locked": s.sch.Locks[month] > 0, "lockedAt": lockedAt(s.sch.Locks[month]), "otAuto": s.sch.Rules.OTAuto,
	}, nil
}

func lockedAt(ms int64) string {
	if ms == 0 {
		return ""
	}
	return tOf(ms).Format("02/01/2006 15:04")
}

func (s *Store) apiPayroll(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	month := monthOf(r)
	rows, _ := s.payrollMonth(month)
	total := 0.0
	for _, p := range rows {
		total += p.Total
	}
	return map[string]any{"month": month, "label": monthLabel(month), "rows": rows, "total": round2(total),
		"locked": s.sch.Locks[month] > 0, "lockedAt": lockedAt(s.sch.Locks[month]), "rules": s.sch.Rules}, nil
}

func needReason(reason string) error {
	if len([]rune(strings.TrimSpace(reason))) < 3 {
		return uerr("กรุณาใส่เหตุผลการแก้ไข (อย่างน้อย 3 ตัวอักษร)", "BAD")
	}
	return nil
}

// แก้แผนของวัน: กะ / วันหยุด / ลา — ใช้เฉพาะวันนั้น
func (s *Store) apiDayPlan(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		EmpID  string `json:"empId"`
		Date   string `json:"date"`
		Plan   string `json:"plan"` // shiftId | OFF | DEFAULT | leave:sick ...
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	e := s.emp(in.EmpID)
	if _, err := time.Parse("2006-01-02", in.Date); err != nil || e == nil {
		return nil, uerr("ข้อมูลไม่ถูกต้อง", "BAD")
	}
	if s.isLocked(in.Date) {
		return nil, uerr("เดือนนี้ปิดงวดแล้ว — ปลดล็อกก่อนจึงแก้ได้", "LOCKED")
	}
	// ล้างลาของวันนั้นก่อน
	leaves := s.sch.Leaves[:0]
	for _, l := range s.sch.Leaves {
		if !(l.EmpID == e.ID && l.Date == in.Date) {
			leaves = append(leaves, l)
		}
	}
	s.sch.Leaves = leaves
	setRoster := func(v string) {
		if s.sch.Roster[in.Date] == nil {
			s.sch.Roster[in.Date] = map[string]string{}
		}
		s.sch.Roster[in.Date][e.ID] = v
	}
	clearRoster := func() {
		if m := s.sch.Roster[in.Date]; m != nil {
			delete(m, e.ID)
			if len(m) == 0 {
				delete(s.sch.Roster, in.Date)
			}
		}
	}
	label := ""
	switch {
	case strings.HasPrefix(in.Plan, "leave:"):
		typ := strings.TrimPrefix(in.Plan, "leave:")
		if leaveLabel[typ] == "" {
			return nil, uerr("ประเภทการลาไม่ถูกต้อง", "BAD")
		}
		s.sch.Leaves = append(s.sch.Leaves, Leave{EmpID: e.ID, Date: in.Date, Type: typ})
		label = leaveLabel[typ]
	case in.Plan == "DEFAULT":
		clearRoster()
		label = "ตามตารางประจำสัปดาห์"
	case in.Plan == "OFF" || s.shiftByID(in.Plan) != nil:
		setRoster(in.Plan)
		label = s.planLabel(in.Plan)
	default:
		return nil, uerr("ไม่พบกะนี้", "BAD")
	}
	s.audit("แก้แผนรายวัน", fmt.Sprintf("%s วันที่ %s → %s", e.Name, in.Date, label), in.Reason)
	return nil, s.saveSchedule()
}

// เพิ่มเวลาเข้า/ออกย้อนหลัง (ลืมลงเวลา) — ต้องมีเหตุผล
func (s *Store) apiAddPunch(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		EmpID  string `json:"empId"`
		Date   string `json:"date"`
		Time   string `json:"time"`
		Type   string `json:"type"`
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	e := s.emp(in.EmpID)
	if _, err := time.Parse("2006-01-02", in.Date); err != nil || e == nil || (in.Type != "IN" && in.Type != "OUT") {
		return nil, uerr("ข้อมูลไม่ถูกต้อง", "BAD")
	}
	if minutesOf(in.Time) < 0 {
		return nil, uerr("กรุณาใส่เวลา (เช่น 01:05)", "BAD")
	}
	if err := needReason(in.Reason); err != nil {
		return nil, err
	}
	ts := atTime(in.Date, fmt.Sprintf("%02d:%02d", minutesOf(in.Time)/60, minutesOf(in.Time)%60))
	if minutesOf(in.Time) < int(shiftCutoff/time.Minute) { // หลังเที่ยงคืนถึงตี 6 = วันถัดไปของกะนี้
		ts += 86400000
	}
	if s.isLocked(in.Date) {
		return nil, uerr("เดือนนี้ปิดงวดแล้ว — ปลดล็อกก่อนจึงแก้ได้", "LOCKED")
	}
	if ts > nowMS()+60000 {
		return nil, uerr("เพิ่มเวลาในอนาคตไม่ได้", "BAD")
	}
	for _, p := range s.punches {
		if p.ID == e.ID && p.TS == ts {
			ts++ // กันซ้ำกับรายการเดิมพอดี
		}
	}
	p := Punch{TS: ts, ID: e.ID, Name: e.Name, Type: in.Type, Channel: "manual", DeviceName: "เพิ่มโดยเจ้าของร้าน", Reason: strings.TrimSpace(in.Reason), By: "owner"}
	if err := s.appendPunch(p); err != nil {
		return nil, err
	}
	s.audit("เพิ่มเวลาย้อนหลัง", fmt.Sprintf("%s %s %s", e.Name, typeLabel[in.Type], tOf(ts).Format("02/01/2006 15:04")), in.Reason)
	return nil, nil
}

// ยกเลิกรายการลงเวลา (ไม่ลบจริง เก็บประวัติไว้) — ต้องมีเหตุผล
func (s *Store) apiVoidPunch(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		EmpID  string `json:"empId"`
		TS     int64  `json:"ts"`
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := needReason(in.Reason); err != nil {
		return nil, err
	}
	for _, p := range s.punches {
		if p.ID == in.EmpID && p.TS == in.TS {
			if s.isLocked(shiftDay(p.TS)) {
				return nil, uerr("เดือนนี้ปิดงวดแล้ว — ปลดล็อกก่อนจึงแก้ได้", "LOCKED")
			}
			if err := s.appendPunch(Punch{TS: nowMS(), ID: p.ID, Name: p.Name, Kind: "void", RefTS: p.TS, By: "owner", Reason: strings.TrimSpace(in.Reason)}); err != nil {
				return nil, err
			}
			s.audit("ยกเลิกรายการลงเวลา", fmt.Sprintf("%s %s %s", p.Name, typeLabel[p.Type], tOf(p.TS).Format("02/01/2006 15:04")), in.Reason)
			return nil, nil
		}
	}
	return nil, uerr("ไม่พบรายการนี้", "BAD")
}

func (s *Store) apiApproveOT(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		EmpID   string `json:"empId"`
		Date    string `json:"date"`
		Approve bool   `json:"approve"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	e := s.emp(in.EmpID)
	if e == nil {
		return nil, uerr("ไม่พบพนักงาน", "BAD")
	}
	if s.isLocked(in.Date) {
		return nil, uerr("เดือนนี้ปิดงวดแล้ว", "LOCKED")
	}
	key := e.ID + "|" + in.Date
	if in.Approve {
		s.sch.OTOK[key] = true
	} else {
		delete(s.sch.OTOK, key)
	}
	s.audit(map[bool]string{true: "อนุมัติ OT", false: "ยกเลิกอนุมัติ OT"}[in.Approve], e.Name+" วันที่ "+in.Date, "")
	return nil, s.saveSchedule()
}

// ปิดงวด: ล็อกข้อมูลทั้งเดือนหลังตรวจและจ่ายเงินแล้ว
func (s *Store) apiLock(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		Month  string `json:"month"`
		Lock   bool   `json:"lock"`
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if _, err := time.Parse("2006-01", in.Month); err != nil {
		return nil, uerr("เดือนไม่ถูกต้อง", "BAD")
	}
	if in.Lock {
		s.sch.Locks[in.Month] = nowMS()
		s.audit("ปิดงวด", monthLabel(in.Month), in.Reason)
	} else {
		if err := needReason(in.Reason); err != nil {
			return nil, err
		}
		delete(s.sch.Locks, in.Month)
		s.audit("ปลดล็อกงวด", monthLabel(in.Month), in.Reason)
	}
	return nil, s.saveSchedule()
}

func (s *Store) apiAudit(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	return map[string]any{"items": s.readAudit(300)}, nil
}

func (s *Store) apiIntegrity(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	return map[string]any{"ledger": s.verifyLedger(), "clock": s.clock, "clockWarning": s.clock.warning(),
		"clockChecked": lockedAt(s.clock.Checked)}, nil
}

// พนักงานดูเวลาของตัวเองเดือนนี้ (ใส่ PIN)
func (s *Store) apiMe(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	var in struct {
		ID    string `json:"id"`
		PIN   string `json:"pin"`
		Month string `json:"month"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	e, err := s.auth(in.ID, in.PIN)
	if err != nil {
		return nil, err
	}
	month := in.Month
	if _, err := time.Parse("2006-01", month); err != nil {
		month = shiftDay(nowMS())[:7]
	}
	rows := s.timesheet(e, month)
	pay := s.payroll(e, rows)
	days := []map[string]any{}
	for _, d := range rows {
		if d.Status == "FUTURE" || d.Status == "NONE" || (d.Status == "OFF" && len(d.Punches) == 0) {
			continue
		}
		days = append(days, map[string]any{"label": d.Label, "in": d.In, "out": d.Out, "hours": hours(d.WorkedMin), "status": d.StatusLabel, "notes": d.Notes})
	}
	return map[string]any{"name": e.Name, "label": monthLabel(month), "days": days,
		"summary": map[string]any{"daysWorked": pay.DaysWorked, "hours": pay.WorkedH, "lateCount": pay.LateCount, "lateMin": pay.LateMin, "otH": pay.OTH, "absent": pay.Absent}}, nil
}
