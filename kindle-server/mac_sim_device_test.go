//go:build darwin && boxsim

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func simDeviceFiles(root string) error {
	dicts := []NativeDictItem{
		{ID: "english", Name: "随身英汉词典", Format: "StarDict", Entries: 86420, Size: 8123456, Preferred: true},
		{ID: "plants", Name: "植物与自然词汇", Format: "MDict", Entries: 3240, Size: 2156800},
		{ID: "chinese", Name: "古汉语常用字", Format: "StarDict", Entries: 6180, Size: 3080240},
	}
	if err := simWrite(root, "kindle-legado/data/dictionaries/index.json", dicts); err != nil {
		return err
	}
	words := [][3]string{
		{"horizon", "地平线，视野", "A sail appeared on the horizon."},
		{"meander", "蜿蜒，漫步", "The river meanders through the town."},
		{"orbit", "轨道，环绕运行", "The satellite entered orbit at dawn."},
		{"margin", "页边空白，边缘", "She drew a tiny boat in the margin."},
		{"fern", "蕨类植物", "A fern grew between the stones."},
		{"ridge", "山脊", "Snow covered the ridge."},
		{"tide", "潮汐，潮流", "We walked out at low tide."},
		{"departure", "出发，离开", "The letter arrived just before departure."},
		{"熹微", "天色微明", "晨光熹微，街上渐渐有了行人。"},
		{"潺潺", "形容流水的声音", "隔窗传来潺潺水声。"},
		{"深邃", "深远，深奥", "海底的深邃让人安静下来。"},
		{"氤氲", "烟气、云气等弥漫", "茶香在窗前氤氲。"},
		{"栉比", "像梳齿一样密集排列", "沿街的房屋鳞次栉比。"},
		{"倏忽", "很快地，忽然", "窗外的景物倏忽而过。"},
		{"静谧", "安静，宁静", "静谧的夜色里，灯塔亮了。"},
		{"踌躇", "犹豫，拿不定主意", "他在站台前踌躇了一会儿。"},
	}
	for i, w := range words {
		item := VocabularyItem{Term: w[0], Meaning: w[1], Example: w[2], Book: simTitles[i].name, Hits: i%7 + 1}
		if err := simWrite(root, "kindle-legado/data/source-state/vocabulary/"+vocabFilename(w[0], i%4 == 3), item); err != nil {
			return err
		}
	}
	for file, data := range map[string]any{
		"fonts/Go-Regular.ttf": goregular.TTF, "fonts/Go-Mono.ttf": gomono.TTF,
		"documents/旅途随笔.txt": simTitles[0].line, "documents/摘录/夜读.md": "# 夜读\n\n" + simTitles[2].line,
		"kindle-legado/exports/山海之间.md": "# 山海之间\n\n> " + simTitles[0].line,
	} {
		if err := simWrite(root, file, data); err != nil {
			return err
		}
	}
	for i, name := range []string{"月出", "远山", "冬至", "潮汐", "晨光", "溪谷"} {
		img := image.NewGray(image.Rect(0, 0, 536, 724))
		for x := 0; x < 536; x++ {
			for y := 0; y < 724; y++ {
				v := 236 - y/12
				if dx, dy := x-(120+61*i), y-(170+34*i); dx*dx+dy*dy < 75*75 {
					v = 255
				}
				img.SetGray(x, y, color.Gray{Y: uint8(v)})
			}
			for n := 0; n < 6; n++ {
				edge := 325 + n*66 + int(58*math.Sin(float64(x)/92+float64(n+i)*1.5)+22*math.Cos(float64(x)/36+float64(n*i)))
				for y := edge; y < 724; y++ {
					img.SetGray(x, y, color.Gray{Y: uint8(164 - n*26)})
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		if err := simWrite(root, "kindle-legado/inbox/wallpapers/"+name+".png", buf.Bytes()); err != nil {
			return err
		}
	}
	for _, i := range simInbox {
		if err := simWrite(root, "kindle-legado/inbox/books/"+simTitles[i].name+".txt", simTitles[i].line); err != nil {
			return err
		}
	}
	return writeWallpaperSettings(root, WallpaperSettings{Mode: 2, Name: "月出.png"})
}

var simInbox = []int{26, 27}

func (s *macSim) simBattery(key string) BatteryHistoryResponse {
	now := time.Now().Unix()
	hours := 48
	switch key {
	case "24h":
		hours = 24
	case "7d":
		hours = 168
	default:
		key = "since_charge"
	}
	level := s.cfg.Battery
	result := BatteryHistoryResponse{OK: true, Range: key, CurrentLevel: level, CurrentStatus: "Discharging", CurrentTempValid: true, CurrentTempC: 26.5,
		HasChargeRecord: true, LastChargeLevel: 100, LastChargeAt: now - 48*3600, SinceLastChargeSec: 48 * 3600, SinceLastFullSec: 48 * 3600,
		WindowStart: now - int64(hours)*3600, WindowEnd: now, AvgDrainPerHour: float64(100-level) / 48, AvgDrainPerDay: float64(100-level) / 2}
	if level < 100 {
		result.EstRemainingHours = float64(level) / result.AvgDrainPerHour
	}
	for h := hours; h >= 0; h-- {
		pct := level + (100-level)*h/48
		if h > 48 {
			pct = 36 + (h-49)/3
		}
		ts := now - int64(h)*3600
		hour := time.Unix(ts, 0).Hour()
		result.Samples = append(result.Samples, BatterySample{Timestamp: ts, Level: pct, Full: h == 48, Charging: h == 48 || h == 49, Reading: hour == 8 || hour == 21, TempC: 26.5})
	}
	result.PeriodDeltaPct = level - result.Samples[0].Level
	result.PeriodDropPct = 100 - level
	if hours == 24 {
		result.PeriodDropPct = -result.PeriodDeltaPct
	}
	return result
}

func (s *macSim) simDevice(w http.ResponseWriter, r *http.Request) bool {
	switch r.Method + " " + r.URL.Path {
	case "GET /api/sync/config", "POST /api/sync/apply-legado-webdav":
		if r.Method == "POST" {
			var req struct{ Enabled *bool }
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Enabled == nil {
				writeJSONError(w, 400, "请选择同步方式")
				return true
			}
			s.discovery.lan = *req.Enabled
		}
		st := s.status(r.Host)
		data := s.data.buildSyncConfigPayload()
		data["deviceId"], data["deviceName"], data["deviceAlias"] = st.DeviceID, simName, simName
		data["model"], data["modelCode"], data["requirePin"] = st.Model, st.ModelCode, true
		data["lanSyncEnabled"] = s.discovery.lan
		data["legadoWebdav"] = map[string]bool{"configured": true, "matchesBox": s.discovery.lan}
		if list, ok := data["readingDevices"].([]DeviceReadingSummary); ok {
			for i := range list {
				if list[i].IsSelf {
					list[i].DeviceID, list[i].DeviceName, list[i].ModelCode = st.DeviceID, simName, st.ModelCode
				}
			}
		}
		writeJSON(w, 200, data)
	case "GET /api/battery/history":
		writeJSON(w, 200, s.simBattery(r.URL.Query().Get("range")))
	case "GET /api/screenshot":
		http.ServeFile(w, r, filepath.Join(s.data.root, "kindle-legado/inbox/wallpapers/月出.png"))
	case "GET /api/device/light", "POST /api/device/light":
		if r.Method == "POST" {
			var req struct{ Frontlight, Warmth *int }
			valid := func(n *int) bool { return n == nil || *n >= 0 && *n <= 24 }
			if json.NewDecoder(r.Body).Decode(&req) != nil || !valid(req.Frontlight) || !valid(req.Warmth) || req.Frontlight == nil && req.Warmth == nil {
				writeJSONError(w, 400, "无效的灯光参数")
				return true
			}
			if req.Frontlight != nil {
				s.light.Frontlight = *req.Frontlight
			}
			if req.Warmth != nil {
				s.light.Warmth = *req.Warmth
			}
		}
		s.light.HasWarmth = s.cfg.Model != "KT6"
		writeJSON(w, 200, map[string]any{"ok": true, "light": s.light})
	case "GET /api/dictionary/native", "POST /api/dictionary/native/action":
		st := readNativeDictStatus(s.data.root, nil, nil)
		st.LegadoRunning = s.cfg.Reader == "running"
		if r.Method == "GET" {
			writeJSON(w, 200, st)
			return true
		}
		var req struct{ Action, ID string }
		if !st.Supported || json.NewDecoder(r.Body).Decode(&req) != nil || req.Action != "prefer" && req.Action != "remove" {
			writeJSONError(w, 400, "仅可设置首选或移除模拟词典")
			return true
		}
		index := slices.IndexFunc(st.Items, func(d NativeDictItem) bool { return d.ID == req.ID })
		if index < 0 {
			writeJSONError(w, 404, "未找到词典")
			return true
		}
		if req.Action == "remove" {
			st.Items = slices.Delete(st.Items, index, index+1)
			if len(st.Items) > 0 && !slices.ContainsFunc(st.Items, func(d NativeDictItem) bool { return d.Preferred }) {
				st.Items[0].Preferred = true
			}
		} else {
			for i := range st.Items {
				st.Items[i].Preferred = i == index
			}
		}
		if err := writeJSONAtomic(nativeDictIndexPath(s.data.root), st.Items); err != nil {
			writeJSONError(w, 500, "无法保存词典")
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "status": st})
	default:
		return false
	}
	return true
}
