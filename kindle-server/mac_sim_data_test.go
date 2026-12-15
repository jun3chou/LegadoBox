//go:build darwin && boxsim

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type simConfig struct {
	Model        string `json:"model"`
	Battery      int    `json:"battery"`
	Free         int    `json:"free"`
	Books        int    `json:"books"`
	Reader       string `json:"reader"`
	BoxUpdate    string `json:"boxUpdate"`
	ReaderUpdate string `json:"readerUpdate"`
	Network      string `json:"network"`
	TestBuild    bool   `json:"testBuild"`
}

var simModels = map[string]modelEntry{
	"KT6": modernKindleCodes["3KM"], "PW5": modernKindleCodes["1Q0"],
	"PW6": modernKindleCodes["33W"], "KOA3": modernKindleCodes["0WL"],
}

func simDefault() simConfig {
	return simConfig{Model: "KT6", Battery: 82, Free: 9, Books: 8, Reader: "stopped",
		BoxUpdate: "long", ReaderUpdate: "update", Network: "online", TestBuild: true}
}

func (c simConfig) valid() bool {
	_, modelOK := simModels[c.Model]
	validUpdate := func(v string) bool {
		return v == "latest" || v == "update" || v == "long" || v == "empty" || v == "installed"
	}
	return modelOK && c.Battery >= 0 && c.Battery <= 100 && c.Free >= 0 && c.Free <= 16 &&
		(c.Books == 0 || c.Books == 8 || c.Books == 60) &&
		(c.Reader == "running" || c.Reader == "stopped" || c.Reader == "missing") &&
		(c.Network == "online" || c.Network == "slow" || c.Network == "error" || c.Network == "fail" || c.Network == "offline") &&
		validUpdate(c.BoxUpdate) && validUpdate(c.ReaderUpdate)
}

// Only synthetic files are written. Use the production readers for shelf,
// progress and statistics, including their grouping by local day and year.
func simSeed(root string, count int) error {
	write := func(name string, data any) error {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		var b []byte
		switch v := data.(type) {
		case string:
			b = []byte(v)
		case []byte:
			b = v
		default:
			var err error
			if b, err = json.Marshal(v); err != nil {
				return err
			}
		}
		return os.WriteFile(path, b, 0600)
	}
	titles := [][2]string{{"山海之间", "陈野"}, {"沿河散步", "林青"}, {"天文台的来信", "程夏"}, {"旧城书店", "方明"}, {"植物观察手记", "桑雨"}, {"雪线以北", "季川"}, {"小岛的四季", "南风"}, {"远行之前，写给未来的一封很长的信", "许宁"}}
	now := time.Now()
	shelf := make([]rawShelfEntry, 0, count)
	rt := RawReadingV2{Version: 1, Books: map[string]*RawReadingV2Book{}, Daily: map[string]int64{}}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("demo-%03d", i+1)
		title := titles[i%len(titles)]
		name := title[0]
		if i >= len(titles) {
			name += fmt.Sprintf(" · 卷%d", i/len(titles)+1)
		}
		shelf = append(shelf, rawShelfEntry{ID: id, Name: name, Author: title[1], Source: "local-book", BookURL: "local://" + id, LastOpened: now.Add(-time.Duration(i*5+1) * time.Hour).Unix()})
		book := &RawReadingV2Book{ID: id, Name: name, Daily: map[string]int64{}}
		rt.Books[id] = book
		for j := i; j < 84; j += count {
			day := now.AddDate(0, 0, -j).Format("20060102")
			sec := int64((17 + (j*19+12)%68) * 60)
			book.Daily[day] = sec
			rt.Daily[day] = sec
			book.TotalSec += sec
			rt.TotalSec += sec
		}
		prog := rawProgressEntry{Chapter: fmt.Sprintf("local://%s/%d", id, (i*7+4)%16), Context: "清晨，河面上的薄雾慢慢散开。"}
		if i%6 == 3 {
			prog.FinishedChapter = prog.Chapter
		}
		chapters := make([]rawBookChapterMeta, 16)
		for n := range chapters {
			chapters[n].Title = fmt.Sprintf("第 %d 章 · %s", n+1, title[0])
		}
		if err := write("kindle-legado/data/progress/"+id+".json", prog); err != nil {
			return err
		}
		if err := write("kindle-legado/data/books/"+id+"/index.json", map[string]any{"chapters": chapters}); err != nil {
			return err
		}
		if err := write("kindle-legado/data/books/"+id+"/original.txt", name+"\n\n"+prog.Context); err != nil {
			return err
		}
	}
	if err := write("kindle-legado/data/source-state/kindle-shelf.json", shelf); err != nil {
		return err
	}
	if err := write("kindle-legado/data/source-state/reading-time-v2", FormatReadingTimeV2(rt)); err != nil {
		return err
	}
	return write("documents/模拟文档.txt", "这里是 Mac 模拟设备的临时文档。")
}

func (c simConfig) version(reader bool) string {
	if reader {
		if c.Reader == "missing" {
			return ""
		}
		if c.ReaderUpdate == "latest" || c.ReaderUpdate == "installed" {
			return "0.7.0"
		}
		return "0.6.1"
	}
	if c.BoxUpdate == "installed" {
		return simNextBox()
	}
	if c.TestBuild {
		return AppVersion + "-mac-sim-r52-" + time.Now().Format("20060102")
	}
	return AppVersion
}

func simNextBox() string {
	var major, minor int
	fmt.Sscanf(AppVersion, "%d.%d", &major, &minor)
	return fmt.Sprintf("%d.%d.0", major, minor+1)
}

func (c simConfig) release(reader bool) SelfUpdateCheckResult {
	which, version, name := c.BoxUpdate, simNextBox(), "LegadoBox"
	if reader {
		which, version, name = c.ReaderUpdate, "0.7.0", "开源阅读"
	}
	if which == "latest" && !reader {
		version = AppVersion
	}
	update := which != "latest" && which != "installed" || (reader && c.Reader == "missing")
	note := "## " + name + " · 模拟更新\n- 改善小屏幕下的版本号显示。\n- 切换版本时保留阅读位置。"
	if which == "long" {
		var b strings.Builder
		for i, section := range []string{"书架与分组", "阅读统计", "导入与备份", "离线词典", "搜书与发现", "更新与安装", "休眠与唤醒", "问题修复"} {
			fmt.Fprintf(&b, "## %s\n- **第 %d 节**　这是 %s 的模拟长日志，用于检查滚动、版本切换和正文排版。\n- 长标题和多行内容会在这里换行。切换到其他版本后再回来，确认阅读位置是否保留。\n- 版本号示例 `v%s`。\n", section, i+1, name, version)
		}
		note = b.String()
	}
	if which == "empty" {
		note = ""
	}
	if !reader && which == "latest" {
		note = ""
	}
	msg := "已是最新版本"
	if update {
		msg = "发现模拟新版 v" + version
	}
	return SelfUpdateCheckResult{OK: true, CurrentVersion: c.version(reader), LatestVersion: version, HasUpdate: update,
		ReleaseNotes: note, PublishedAt: time.Now().Format(time.RFC3339), AssetSize: 5022412, DownloadURL: "/__sim/no-package", Message: msg}
}

func (c simConfig) history(reader bool) []releaseNote {
	r := c.release(reader)
	items := []releaseNote{}
	if r.ReleaseNotes != "" {
		items = append(items, releaseNote{Version: r.LatestVersion, Date: r.PublishedAt[:10], Body: r.ReleaseNotes})
	}
	if reader {
		for i, v := range []string{"0.6.1", "0.6.0", "0.5.0"} {
			items = append(items, releaseNote{Version: v, Date: time.Now().AddDate(0, 0, -i-1).Format("2006-01-02"), Body: "## 开源阅读 · 模拟历史\n- 版本 " + v + " 的短日志。"})
		}
	} else {
		items = append(items, boxReleaseNotes()...)
	}
	if len(items) > 10 {
		items = items[:10]
	}
	return items
}
