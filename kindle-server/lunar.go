package main

import (
	"fmt"
	"time"
)

// LunarDate holds Beijing solar, Chinese lunar, and Sexagenary (GanZhi) calendar fields.
type LunarDate struct {
	SolarYear    int
	SolarMonth   int
	SolarDay     int
	SolarMonthCN string
	WeekdayCN    string
	LunarYear    int
	LunarMonth   int
	LunarDay     int
	IsLeapMonth  bool
	LunarText    string
	GanZhiYear   string
	GanZhiMonth  string
	GanZhiDay    string
	GanZhiFull   string
}

func beijingLocation() *time.Location {
	return time.FixedZone("CST", 8*3600)
}

var (
	heavenlyStems = [...]string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}
	earthlyBranch = [...]string{"子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"}
	solarMonthsCN = [...]string{
		"", "一月", "二月", "三月", "四月", "五月", "六月",
		"七月", "八月", "九月", "十月", "十一月", "十二月",
	}
	weekdaysCN = [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	lunarMonthsCN = [...]string{
		"", "正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊",
	}
	lunarDayTenPrefix = [...]string{"初", "十", "廿", "三十"}
	lunarDayUnits     = [...]string{"日", "一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
)

// 1900-2100 Chinese lunar year table:
// bits 0..3: leap month (1..12, 0 if none)
// bits 4..15: normal months 1..12 (1 = 30 days, 0 = 29 days)
// bit 16: leap month days (1 = 30 days, 0 = 29 days)
var lunarInfo = [201]uint32{
	0x04bd8, 0x04ae0, 0x0a570, 0x054d5, 0x0d260, 0x0d950, 0x16554, 0x056a0, 0x09ad0, 0x055d2, // 1900-1909
	0x04ae0, 0x0a5b6, 0x0a4d0, 0x0d250, 0x1d255, 0x0b540, 0x0d6a0, 0x0ada2, 0x095b0, 0x14977, // 1910-1919
	0x04970, 0x0a4b0, 0x0b4b5, 0x06a50, 0x06d40, 0x1ab54, 0x02b60, 0x09570, 0x052f2, 0x04970, // 1920-1929
	0x06566, 0x0d4a0, 0x0ea50, 0x06e95, 0x05ad0, 0x02b60, 0x186e3, 0x092e0, 0x1c8d7, 0x0c950, // 1930-1939
	0x0d4a0, 0x1d8a6, 0x0b550, 0x056a0, 0x1a5b4, 0x025d0, 0x092d0, 0x0d2b2, 0x0a950, 0x0b557, // 1940-1949
	0x06ca0, 0x0b550, 0x15355, 0x04da0, 0x0a5b0, 0x14573, 0x052b0, 0x0a9a8, 0x0e950, 0x06aa0, // 1950-1959
	0x0aea6, 0x0ab50, 0x04b60, 0x0aae4, 0x0a570, 0x05260, 0x0f263, 0x0d950, 0x05b57, 0x056a0, // 1960-1969
	0x096d0, 0x04dd5, 0x04ad0, 0x0a4d0, 0x0d4d4, 0x0d250, 0x0d558, 0x0b540, 0x0b6a0, 0x195a6, // 1970-1979
	0x095b0, 0x049b0, 0x0a974, 0x0a4b0, 0x0b27a, 0x06a50, 0x06d40, 0x0af46, 0x0ab60, 0x09570, // 1980-1989
	0x04af5, 0x04970, 0x064b0, 0x074a3, 0x0ea50, 0x06b58, 0x055c0, 0x0ab60, 0x096d5, 0x092e0, // 1990-1999
	0x0c960, 0x0d954, 0x0d4a0, 0x0da50, 0x07552, 0x056a0, 0x0abb7, 0x025d0, 0x092d0, 0x0cab5, // 2000-2009
	0x0a950, 0x0b4a0, 0x0baa4, 0x0ad50, 0x055d9, 0x04ba0, 0x0a5b0, 0x15176, 0x052b0, 0x0a930, // 2010-2019
	0x07954, 0x06aa0, 0x0ad50, 0x05b52, 0x04b60, 0x0a6e6, 0x0a4e0, 0x0d260, 0x0ea65, 0x0d530, // 2020-2029
	0x05aa0, 0x076a3, 0x096d0, 0x04afb, 0x04ad0, 0x0a4d0, 0x1d0b6, 0x0d250, 0x0d520, 0x0dd45, // 2030-2039
	0x0b5a0, 0x056d0, 0x055b2, 0x049b0, 0x0a577, 0x0a4b0, 0x0aa50, 0x1b255, 0x06d20, 0x0ada0, // 2040-2049
	0x14b63, 0x09370, 0x049f8, 0x04970, 0x064b0, 0x168a6, 0x0ea50, 0x06b20, 0x1a6c4, 0x0aae0, // 2050-2059
	0x0a2e0, 0x0d2e3, 0x0c960, 0x0d557, 0x0d4a0, 0x0da50, 0x05d55, 0x056a0, 0x0a6d0, 0x055d4, // 2060-2069
	0x052d0, 0x0a9b8, 0x0a950, 0x0b4a0, 0x0b6a6, 0x0ad50, 0x055a0, 0x0aba4, 0x0a5b0, 0x052b0, // 2070-2079
	0x0b273, 0x06930, 0x07337, 0x06aa0, 0x0ad50, 0x14b55, 0x04b60, 0x0a570, 0x054e4, 0x0d160, // 2080-2089
	0x0e968, 0x0d520, 0x0daa0, 0x16aa6, 0x056d0, 0x04ae0, 0x0a9d4, 0x0a2d0, 0x0d150, 0x0f252, // 2090-2099
	0x0d520, // 2100
}

// 24 solar terms minute offsets from 1900-01-06 02:05:00 CST.
var sTermInfo = [24]int64{
	0, 21208, 42467, 63836, 85337, 107014, 128867, 150921,
	173149, 195551, 218072, 240693, 263343, 285989, 308563, 331033,
	353350, 375494, 397447, 419210, 440795, 462224, 483532, 504758,
}

func lunarLeapMonth(year int) int {
	return int(lunarInfo[year-1900] & 0x0f)
}

func lunarLeapDays(year int) int {
	if lunarLeapMonth(year) == 0 {
		return 0
	}
	if lunarInfo[year-1900]&0x10000 != 0 {
		return 30
	}
	return 29
}

func lunarMonthDays(year, month int) int {
	if lunarInfo[year-1900]&(uint32(0x10000)>>uint(month)) != 0 {
		return 30
	}
	return 29
}

func lunarYearDays(year int) int {
	sum := 348
	for i := uint32(0x8000); i > 0x08; i >>= 1 {
		if lunarInfo[year-1900]&i != 0 {
			sum++
		}
	}
	return sum + lunarLeapDays(year)
}

func formatLunarDayCN(day int) string {
	switch day {
	case 10:
		return "初十"
	case 20:
		return "二十"
	case 30:
		return "三十"
	default:
		if day < 1 || day > 30 {
			return fmt.Sprintf("%d", day)
		}
		return lunarDayTenPrefix[day/10] + lunarDayUnits[day%10]
	}
}

func formatLunarMonthCN(month int, isLeap bool) string {
	if month < 1 || month > 12 {
		return ""
	}
	prefix := ""
	if isLeap {
		prefix = "闰"
	}
	return prefix + lunarMonthsCN[month] + "月"
}

func solarTermDateCST(year, termIndex int) (int, int) {
	// Tropical year length in milliseconds (31556925974.7 ms), anchored at 1900-01-06 02:05:00 CST.
	cst := beijingLocation()
	base := time.Date(1900, 1, 6, 2, 5, 0, 0, cst)
	offsetMs := int64(float64(year-1900)*31556925974.7) + sTermInfo[termIndex]*60000
	dt := base.Add(time.Duration(offsetMs) * time.Millisecond).In(cst)
	return int(dt.Month()), dt.Day()
}

func positiveMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func sexagenaryName(stemIdx, branchIdx int) string {
	return heavenlyStems[positiveMod(stemIdx, 10)] + earthlyBranch[positiveMod(branchIdx, 12)]
}

// ComputeLunarDate calculates solar Chinese labels, Chinese lunar date, and Sexagenary (GanZhi) pillars in Beijing time.
func ComputeLunarDate(t time.Time) LunarDate {
	cst := beijingLocation()
	bt := t.In(cst)
	sy, sm, sd := bt.Year(), int(bt.Month()), bt.Day()

	out := LunarDate{
		SolarYear:    sy,
		SolarMonth:   sm,
		SolarDay:     sd,
		SolarMonthCN: solarMonthsCN[sm],
		WeekdayCN:    weekdaysCN[int(bt.Weekday())],
	}

	// Day GanZhi works for any year (1900-01-31 is 甲辰日, index 40).
	baseUTC := time.Date(1900, 1, 31, 0, 0, 0, 0, time.UTC)
	curUTC := time.Date(sy, time.Month(sm), sd, 0, 0, 0, 0, time.UTC)
	diffDays := int(curUTC.Sub(baseUTC) / (24 * time.Hour))
	dayCycle := positiveMod(40+diffDays, 60)
	out.GanZhiDay = sexagenaryName(dayCycle%10, dayCycle%12) + "日"

	// Year GanZhi switches at Lichun (立春, termIndex 2).
	lichunM, lichunD := solarTermDateCST(sy, 2)
	gzYear := sy
	if sm < lichunM || (sm == lichunM && sd < lichunD) {
		gzYear--
	}
	yearStem := positiveMod(gzYear-4, 10)
	yearBranch := positiveMod(gzYear-4, 12)
	out.GanZhiYear = sexagenaryName(yearStem, yearBranch) + "年"

	// Month GanZhi switches at the Jie solar term of each Gregorian month (termIndex 0, 2, ..., 22).
	jieM, jieD := solarTermDateCST(sy, 2*(sm-1))
	var solarMonthFromYin int
	if sm == 1 {
		if sd < jieD || sm < jieM {
			solarMonthFromYin = 10 // 子月
		} else {
			solarMonthFromYin = 11 // 丑月
		}
	} else {
		if sm < jieM || (sm == jieM && sd < jieD) {
			solarMonthFromYin = positiveMod(sm-3, 12)
		} else {
			solarMonthFromYin = positiveMod(sm-2, 12)
		}
	}
	monthStem := positiveMod((yearStem%5)*2+2+solarMonthFromYin, 10)
	monthBranch := positiveMod(2+solarMonthFromYin, 12)
	out.GanZhiMonth = sexagenaryName(monthStem, monthBranch) + "月"
	out.GanZhiFull = fmt.Sprintf("%s %s %s", out.GanZhiYear, out.GanZhiMonth, out.GanZhiDay)

	// Chinese lunar date (supported range 1900-01-31 .. 2100-12-31).
	if diffDays >= 0 && sy <= 2100 {
		offset := diffDays
		ly := 1900
		for ly <= 2100 {
			yd := lunarYearDays(ly)
			if offset < yd {
				break
			}
			offset -= yd
			ly++
		}
		if ly <= 2100 {
			leap := lunarLeapMonth(ly)
			for lm := 1; lm <= 12; lm++ {
				md := lunarMonthDays(ly, lm)
				if offset < md {
					out.LunarYear = ly
					out.LunarMonth = lm
					out.LunarDay = offset + 1
					out.IsLeapMonth = false
					break
				}
				offset -= md
				if lm == leap {
					ld := lunarLeapDays(ly)
					if offset < ld {
						out.LunarYear = ly
						out.LunarMonth = lm
						out.LunarDay = offset + 1
						out.IsLeapMonth = true
						break
					}
					offset -= ld
				}
			}
			if out.LunarMonth > 0 {
				out.LunarText = "农历 " + formatLunarMonthCN(out.LunarMonth, out.IsLeapMonth) + formatLunarDayCN(out.LunarDay)
			}
		}
	}

	return out
}
