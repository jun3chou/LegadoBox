package main

import (
	"strconv"
	"strings"
)

type KindleModelInfo struct {
	Name   string
	Family string
	Code   string
}

type modelEntry struct {
	name   string
	family string
	code   string
}

var modernKindleCodes = func() map[string]modelEntry {
	m := make(map[string]modelEntry)
	add := func(code, name, family string, prefixes ...string) {
		e := modelEntry{name: name, family: family, code: code}
		for _, p := range prefixes {
			m[p] = e
		}
	}
	add("PW3", "Kindle Paperwhite 3 (7代)", "paperwhite", "0G1", "0G2", "0G4", "0G5", "0G6", "0G7", "0KB", "0KC", "0KD", "0KE", "0KF", "0KG", "0LK", "0LL")
	add("KT3", "Kindle 青春版 (8代)", "basic", "0K9", "0KA")
	add("KOA1", "Kindle Oasis 1", "oasis", "0GC", "0GD", "0GR", "0GS", "0GT", "0GU")
	add("KOA2", "Kindle Oasis 2", "oasis", "0P8", "0S1", "0S2", "0SA", "0P1", "0P2", "0P6", "0P7", "0S3", "0S4", "0S7")
	add("PW4", "Kindle Paperwhite 4 (10代)", "paperwhite", "0PP", "0T1", "0T2", "0T3", "0T4", "0T5", "0T6", "0T7", "102", "103", "16Q", "16R", "16S", "16T", "16U", "16V")
	add("KT4", "Kindle 青春版 (10代)", "basic", "10L", "0WF", "0WG", "0WH", "0WJ", "0VB")
	add("KOA3", "Kindle Oasis 3", "oasis", "0WL", "0WM", "0WN", "0WP", "0WQ", "11L")
	add("PW5", "Kindle Paperwhite 5 (11代)", "paperwhite", "1Q0", "1PX", "1VD", "21A", "2BJ", "2DK")
	add("PW5SE", "Kindle Paperwhite 5 签名版", "paperwhite", "1LG", "219", "2BH")
	add("KT5", "Kindle 青春版 (11代)", "basic", "2AQ", "2AP", "293", "294", "2EX", "2EY")
	add("KS", "Kindle Scribe", "scribe", "227", "23L", "23M", "263", "270", "27J", "2BL", "2BM", "22L")
	add("KS2", "Kindle Scribe (2024)", "scribe", "3H0", "3H1", "3J7", "3J8", "3V0", "3V1", "3X3", "3X4", "3X5", "3UV", "41D", "41E", "41F", "41G", "41H")
	add("KS3", "Kindle Scribe (2025)", "scribe", "454", "4FA", "4F8", "4PE", "4PG")
	add("KSCS", "Kindle Scribe Colorsoft", "scribe", "4VX", "4PF", "4PH", "4F9", "4FB", "46P")
	add("KT6", "Kindle 青春版 (2024)", "basic", "A89", "3L2", "3L3", "3L4", "3L5", "3L6", "3KM", "34A", "34B")
	add("KT7", "Kindle 青春版 (2026)", "basic", "56S", "56T", "56U", "56V", "5W5", "5W6", "6HN", "6HP", "6HQ", "6HR")
	add("PW6", "Kindle Paperwhite 6 (12代)", "paperwhite", "33W", "33X", "346", "349", "3H3", "3H5", "3H8", "3HA", "3J5", "3JS")
	add("PW7", "Kindle Paperwhite 7", "paperwhite", "5R0", "5R1", "5R2", "5R3", "5R4", "5R5", "65N", "65P", "65Q")
	add("KCS", "Kindle Colorsoft", "colorsoft", "3H2", "3H4", "3H6", "3H7", "3H9", "3JT", "3J6", "455", "456", "4EP", "34X", "3HB", "5R6", "5R7", "5R8", "5R9", "5RA", "5RB", "65R", "65S", "65T")
	return m
}()

var legacyKindleCodes = func() map[string]modelEntry {
	m := make(map[string]modelEntry)
	add := func(code, name, family string, prefixes ...string) {
		e := modelEntry{name: name, family: family, code: code}
		for _, p := range prefixes {
			m[p] = e
		}
	}
	add("PW1", "Kindle Paperwhite 1", "paperwhite", "24", "1B", "1C", "1D", "1F", "20")
	add("PW2", "Kindle Paperwhite 2", "paperwhite", "D4", "5A", "D5", "D6", "D7", "D8", "F2", "17", "60", "F4", "F9", "62", "61", "5F")
	add("KT2", "Kindle 青春版 (7代)", "basic", "C6", "DD")
	add("KV", "Kindle Voyage", "voyage", "13", "54", "2A", "4F", "52", "53")
	add("KT", "Kindle Touch", "basic", "0F", "11", "10", "12")
	return m
}()

// ResolveKindleModel maps a Kindle serial number, board/model string, and screen size
// to a user-facing model name and device family without exposing raw SoC chip names.
func ResolveKindleModel(serial, rawModel, screen string) KindleModelInfo {
	sn := strings.ToUpper(strings.TrimSpace(serial))
	if len(sn) >= 6 && sn[0] == 'G' {
		if entry, ok := modernKindleCodes[sn[3:6]]; ok {
			return KindleModelInfo{Name: entry.name, Family: entry.family, Code: entry.code}
		}
	}
	if len(sn) >= 4 && (strings.HasPrefix(sn, "B0") || strings.HasPrefix(sn, "90")) {
		if entry, ok := legacyKindleCodes[sn[2:4]]; ok {
			return KindleModelInfo{Name: entry.name, Family: entry.family, Code: entry.code}
		}
	}

	low := strings.ToLower(strings.TrimSpace(rawModel))
	w := parseScreenWidth(screen)

	switch {
	case strings.Contains(low, "scribe") && strings.Contains(low, "colorsoft"):
		return KindleModelInfo{Name: "Kindle Scribe Colorsoft", Family: "scribe", Code: "KSCS"}
	case strings.Contains(low, "scribe2025") || strings.Contains(low, "scribe 2025"):
		return KindleModelInfo{Name: "Kindle Scribe (2025)", Family: "scribe", Code: "KS3"}
	case strings.Contains(low, "basic2026") || strings.Contains(low, "basic 2026"):
		return KindleModelInfo{Name: "Kindle 青春版 (2026)", Family: "basic", Code: "KT7"}
	case strings.Contains(low, "colorsoft"):
		return KindleModelInfo{Name: "Kindle Colorsoft", Family: "colorsoft", Code: "KCS"}
	case strings.Contains(low, "scribe") || strings.Contains(low, "rossini"):
		return KindleModelInfo{Name: "Kindle Scribe", Family: "scribe", Code: "KS"}
	case strings.Contains(low, "oasis") || strings.Contains(low, "staccato") || strings.Contains(low, "zelda") || strings.Contains(low, "cognac") || strings.Contains(low, "whisky"):
		return KindleModelInfo{Name: "Kindle Oasis", Family: "oasis"}
	case strings.Contains(low, "voyage") || strings.Contains(low, "icewine"):
		return KindleModelInfo{Name: "Kindle Voyage", Family: "voyage", Code: "KV"}
	case strings.Contains(low, "malbec"):
		return KindleModelInfo{Name: "Kindle Paperwhite 5 (11代)", Family: "paperwhite", Code: "PW5"}
	case strings.Contains(low, "moonshine"):
		return KindleModelInfo{Name: "Kindle Paperwhite 4 (10代)", Family: "paperwhite", Code: "PW4"}
	case strings.Contains(low, "muscat"):
		return KindleModelInfo{Name: "Kindle Paperwhite 3 (7代)", Family: "paperwhite", Code: "PW3"}
	case strings.Contains(low, "pinot"):
		return KindleModelInfo{Name: "Kindle Paperwhite 2", Family: "paperwhite", Code: "PW2"}
	case strings.Contains(low, "paperwhite"):
		return KindleModelInfo{Name: "Kindle Paperwhite", Family: "paperwhite"}
	case strings.Contains(low, "barolo"):
		return KindleModelInfo{Name: "Kindle 青春版 (11代)", Family: "basic", Code: "KT5"}
	case strings.Contains(low, "jaeger"):
		return KindleModelInfo{Name: "Kindle 青春版 (10代)", Family: "basic", Code: "KT4"}
	case strings.Contains(low, "duet"):
		return KindleModelInfo{Name: "Kindle 青春版 (8代)", Family: "basic", Code: "KT3"}
	case strings.Contains(low, "bellatrix"):
		if w >= 1800 {
			return KindleModelInfo{Name: "Kindle Scribe", Family: "scribe", Code: "KS"}
		}
		if w >= 1200 {
			return KindleModelInfo{Name: "Kindle Paperwhite 5 (11代)", Family: "paperwhite", Code: "PW5"}
		}
		return KindleModelInfo{Name: "Kindle 青春版 (11代)", Family: "basic", Code: "KT5"}
	case strings.Contains(low, "rex"):
		if w >= 1000 {
			return KindleModelInfo{Name: "Kindle Paperwhite 4 (10代)", Family: "paperwhite", Code: "PW4"}
		}
		return KindleModelInfo{Name: "Kindle 青春版 (10代)", Family: "basic", Code: "KT4"}
	}

	if strings.Contains(low, "kindle") {
		cleaned := strings.TrimSpace(rawModel)
		return KindleModelInfo{Name: cleaned, Family: inferKindleFamily(low)}
	}
	return KindleModelInfo{Name: "Kindle", Family: "generic"}
}

func inferKindleFamily(low string) string {
	switch {
	case strings.Contains(low, "colorsoft"):
		return "colorsoft"
	case strings.Contains(low, "scribe"):
		return "scribe"
	case strings.Contains(low, "oasis"):
		return "oasis"
	case strings.Contains(low, "voyage"):
		return "voyage"
	case strings.Contains(low, "paperwhite"):
		return "paperwhite"
	case strings.Contains(low, "basic") || strings.Contains(low, "touch"):
		return "basic"
	default:
		return "generic"
	}
}

func parseScreenWidth(screen string) int {
	parts := strings.SplitN(strings.TrimSpace(screen), "x", 2)
	if len(parts) < 1 {
		return 0
	}
	w, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0
	}
	return w
}
