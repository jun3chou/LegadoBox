package main

import "strings"

func validIndent(s string) bool { return len(s) <= 48 && strings.Trim(s, " 　") == "" }
func nativeConversion(s string) bool {
	return s == "off" || s == "traditional_to_simplified" || s == "simplified_to_traditional"
}
func configWarning(m map[string]any) string {
	const msg = "现有 WebDAV 配置含原生阅读无法识别的字段或格式，已保留原值，请在开源阅读中检查"
	for k, v := range m {
		switch k {
		case "url", "username", "password":
			if _, ok := v.(string); !ok {
				return msg
			}
		case "autoSync", "allowHttp":
			if _, ok := v.(bool); !ok {
				return msg
			}
		case "androidProgress":
			if v == nil {
				continue
			}
			ap, ok := v.(map[string]any)
			if !ok {
				return msg
			}
			for key, x := range ap {
				s, isString := x.(string)
				switch key {
				case "directory":
					if !isString || strings.ContainsAny(s, "/\\\x00") || strings.Contains(s, "..") {
						return msg
					}
				case "paragraphIndent":
					if !isString || !validIndent(s) {
						return msg
					}
				case "chineseConversion":
					if !nativeConversion(s) {
						return msg
					}
				case "inlineImages", "showChapterTitle", "replacementRules", "autoSync":
					if _, ok := x.(bool); !ok {
						return msg
					}
				default:
					return msg
				}
			}
		default:
			return msg
		}
	}
	return ""
}
