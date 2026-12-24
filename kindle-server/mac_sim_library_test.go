//go:build darwin && boxsim

package main

import (
	"fmt"

	"strings"
	"time"
)

// One catalogue for shelf, cloud, search and downloads. Only catalogue IDs
// (never request strings) are used for paths under the disposable root.
type simTitle struct{ name, author, line string }

var simTitles = []simTitle{
	{"山海之间", "陈野", "翻过最后一道岭，海上的渔火正一盏盏亮起来。"},
	{"沿河散步", "林青", "晨雾散到桥下时，摆渡的人才解开缆绳。"},
	{"天文台的来信", "程夏", "信封里夹着一张星图，北边有一颗新添的星。"},
	{"旧城书店", "方明", "旧书散页上还留着春天的借阅日期。"},
	{"植物观察手记", "桑雨", "雨后第二天，窗台的蕨叶展开了最后一圈。"},
	{"雪线以北", "季川", "风把昨晚的脚印吹平，山口只剩下蓝色。"},
	{"小岛的四季", "南风", "岛上的冬天，是从第一班停航的渡轮开始的。"},
	{"远行之前，写给未来的一封很长的信", "许宁", "请把这封信放在旅行箱最底下，回来的路上再拆。"},
	{"城市的背面", "白舟", "穿过车站，清晨的花市已经收摊。"},
	{"春水慢", "余笙", "鸭子游过柳荫，小船在远处打了个转。"},
	{"深海观测站", "沈岸", "接收器里传来鲸群穿越海沟的低鸣。"},
	{"街角咖啡馆", "吴月", "她总在周三的下午坐到靠窗的那张桌子。"},
	{"风的地理", "石原", "沿山脊而行，白桦树梢一齐倒向西方。"},
	{"北方列车", "纪平", "车厢安静下来，月亮在玻璃上陪我们走了一夜。"},
	{"海上灯塔", "叶青", "灯亮三秒，暗七秒，那是归港的人认得的节奏。"},
	{"消失的站台", "严秋", "新地图上没有标出那条通往旧站的小路。"},
	{"森林的日历", "陆遥", "橡果落在屋顶的声音比钟表更准。"},
	{"雨夜电台", "许宁", "最后一首歌播完，值班室的电话又响了。"},
	{"月球邮差", "程夏", "他在环形山背后收到了来自海边的明信片。"},
	{"纸上的博物馆", "叶青", "素描本翻到中间，几片银杏落了下来。"},
	{"穿越旷野", "季川", "地平线的另一头有一条银色的公路。"},
	{"夜航日记", "陈野", "驾驶室的窗外，是一片不分上下的星空。"},
	{"山谷里的学校", "桑雨", "铃声越过操场，回音从山那边传来。"},
	{"长街短巷", "方明", "桂花落了一地，邻居正搬出小凳子。"},
	{"山海图志", "陈野", "旧地图的边缘画着一条通往群岛的航线。"},
	{"观星指南", "程夏", "把手里的红光灯调暗，等眼睛慢慢适应夜色。"},
	{"海风书简", "南风", "潮水退去后，礁石上留下了一行白色的字。"},
	{"午后的图书馆", "林青", "日光顺着书架，一格一格移到地板上。"},
	{"山中的十二个月", "陆遥", "霜降之前，最后一批栗子已经收完了。"},
	{"大河入海", "沈岸", "淡水和海水在这里分成两种颜色。"},
	{"远方的城市", "白舟", "屋顶的观景台在黄昏时准时开放。"},
	{"春日旅行", "吴月", "出门时天还没亮，沿途却开满了花。"},
}
var simChapters = []string{"出发", "路标", "途中", "暮色", "夜谈", "小径", "风起", "远眺", "回声", "小憩", "岔路", "初晴", "相逢", "转弯", "归途", "尾声"}

func simEntry(i int) rawShelfEntry {
	t := simTitles[i%len(simTitles)]
	id := fmt.Sprintf("demo-%03d", i+1)
	if i >= len(simTitles) {
		t.name += " · 续篇"
	}
	return rawShelfEntry{ID: id, Name: t.name, Author: t.author, Source: "local-book", BookURL: "local://" + id, CoverFile: id + ".svg"}
}

func simCover(i int) string {
	b := simEntry(i)
	colors := [][3]string{{"#123f45", "#66a899", "#ffc16d"}, {"#4b3b4a", "#d77c58", "#ffdeb0"}, {"#222d52", "#5576a3", "#f5ce86"}, {"#672f35", "#b75d51", "#eecb8f"}, {"#154536", "#80a766", "#eed8a2"}, {"#354463", "#83a7bd", "#e7e0d2"}}
	p := colors[i%len(colors)]
	title := []rune(b.Name)
	size := min(43, 258/len(title))
	var art strings.Builder
	fmt.Fprintf(&art, `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="464" viewBox="0 0 320 464"><rect width="320" height="464" fill="%s"/><circle cx="%d" cy="%d" r="%d" fill="%s"/>`, p[0], 95+i*43%142, 222+i*19%80, 44+i*7%46, p[2])
	for n := 0; n < 5; n++ {
		y := 270 + 37*n
		fill := p[n%2]
		fmt.Fprintf(&art, `<path d="M0 %d Q%d %d 172 %d T340 %d V464 H0Z" fill="%s" opacity=".85" stroke="%s" stroke-width="1"/>`, y, 50+i*37%100, y-130+i*53%198, y+20-n*10, y-10, fill, p[1])
	}
	fmt.Fprintf(&art, `<g text-anchor="middle" fill="#fff6e3"><text x="160" y="40" font-size="11" letter-spacing="4">FIELD NOTES / %02d</text><text x="160" y="108" font-family="serif" font-weight="bold" font-size="%d">%s</text><text x="160" y="149" font-size="17" letter-spacing="4">%s</text></g></svg>`, i+1, size, b.Name, b.Author)
	return art.String()
}

func simPassage(i, n int) string {
	return simTitles[(i+7*n)%len(simTitles)].line
}

func simBookFiles(root string, b rawShelfEntry, i int, annotated bool) error {
	dir := "kindle-legado/data/books/" + b.ID + "/"
	chapters := make([]rawBookChapterMeta, len(simChapters))
	var text strings.Builder
	var notes []rawAnnotationEntry
	for n, name := range simChapters {
		line := simPassage(i, n)
		start := int64(text.Len())
		title := fmt.Sprintf("第 %d 章 · %s", n+1, name)
		fmt.Fprintf(&text, "%s\n\n%s\n\n", title, line)
		end := int64(text.Len())
		chapters[n] = rawBookChapterMeta{Title: title, Start: &start, End: &end}
		if annotated && n < 3 {
			item := rawAnnotationEntry{Kind: []string{"highlight", "note", "bookmark"}[n], Chapter: fmt.Sprintf("%s/%d", b.BookURL, n), Quote: line, Start: 0, End: int64(len(line))}
			if n == 1 {
				item.Note = []string{"下次旅行时，试着记下这样的细节。", "这段让我想起小时候住过的老街。", "和开头的场景遥相呼应。", "读书会上可以从这一句聊起。"}[i%4]
			}
			notes = append(notes, item)
		}
	}
	if err := simWrite(root, dir+"index.json", map[string]any{"chapters": chapters, "intro": simTitles[i%len(simTitles)].line}); err != nil {
		return err
	}
	if err := simWrite(root, dir+"original.txt", text.String()); err != nil {
		return err
	}
	if len(notes) > 0 {
		return simWrite(root, "kindle-legado/data/progress/"+b.ID+".annotations.json", notes)
	}
	return nil
}

func simSeed(root string, count int) error {
	now := time.Now()
	shelf := make([]rawShelfEntry, 0, count)
	rt := RawReadingV2{Version: 1, Books: map[string]*RawReadingV2Book{}, Daily: map[string]int64{}}
	groups := []ShelfGroup{{ID: "field", Name: "自然观察"}, {ID: "road", Name: "在路上"}, {ID: "story", Name: "小说"}, {ID: "city", Name: "城市随笔"}}
	members := map[string][]string{}
	for i := 0; i < max(count, len(simTitles)); i++ {
		b := simEntry(i)
		if err := simWrite(coverDir(root), b.CoverFile, simCover(i)); err != nil {
			return err
		}
		if i >= count {
			continue
		}
		read := i < count-count/6
		if err := simBookFiles(root, b, i, read && i%5 != 4); err != nil {
			return err
		}
		if read {
			book := &RawReadingV2Book{ID: b.ID, Name: b.Name, Daily: map[string]int64{}}
			rt.Books[b.ID] = book
			for j := i; j < 420; j += count - count/6 {
				if j >= count && (j%17 == 2 || j%23 == 6) {
					continue
				}
				day := now.AddDate(0, 0, -j)
				if b.LastOpened == 0 {
					b.LastOpened = day.Unix()
				}
				key := day.Format("20060102")
				sec := int64((18 + (j*19+35)%94) * 60)
				book.Daily[key] = sec
				rt.Daily[key] = sec
				book.TotalSec += sec
				rt.TotalSec += sec
			}
			n := (i*7 + 4) % 15
			if i%5 == 3 {
				n = 15
			}
			prog := rawProgressEntry{Chapter: fmt.Sprintf("%s/%d", b.BookURL, n), Context: simPassage(i, n)}
			if n == 15 {
				prog.FinishedChapter = prog.Chapter
			}
			if err := simWrite(root, "kindle-legado/data/progress/"+b.ID+".json", prog); err != nil {
				return err
			}
		}
		if count == 24 && i < 16 {
			gid := groups[i%4].ID
			members[gid] = append(members[gid], b.ID)
			if i == 0 {
				members["road"] = append(members["road"], b.ID)
			}
		}
		shelf = append(shelf, b)
	}
	if count == 24 {
		if err := writeJSONAtomic(shelfGroupsPath(root), map[string]any{"groups": groups, "members": members, "pins": []string{shelf[0].ID}}); err != nil {
			return err
		}
		if err := simWrite(root, "legado-box/shelf-colors.json", map[string]string{"field": "mint", "road": "honey", "story": "iris", "city": "clay"}); err != nil {
			return err
		}
	}
	if err := writeJSONAtomic(shelfStatePath(root), shelf); err != nil {
		return err
	}
	if err := simWrite(root, "kindle-legado/data/source-state/reading-time-v2", FormatReadingTimeV2(rt)); err != nil {
		return err
	}
	return simDeviceFiles(root)
}
