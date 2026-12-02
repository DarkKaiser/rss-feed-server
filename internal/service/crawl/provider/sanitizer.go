package provider

import (
	"net/url"
	"regexp"
	"strings"
)

// allowedImageStyleProps 이미지 인라인 style 속성에서 허용하는 안전한 레이아웃 관련 CSS 속성 화이트리스트입니다.
var allowedImageStyleProps = map[string]struct{}{
	"width":          {},
	"max-width":      {},
	"min-width":      {},
	"height":         {},
	"max-height":     {},
	"min-height":     {},
	"margin":         {},
	"margin-top":     {},
	"margin-right":   {},
	"margin-bottom":  {},
	"margin-left":    {},
	"padding":        {},
	"border":         {},
	"border-radius":  {},
	"display":        {},
	"float":          {},
	"vertical-align": {},
	"object-fit":     {},
}

// safeCSSValueRegex CSS 속성 값에 허용되는 안전한 문자 집합입니다.
// url(...), expression(...), 주석(/* */), 이스케이프(\), 태그(< >) 등 XSS 벡터를 원천 차단합니다.
var safeCSSValueRegex = regexp.MustCompile(`^[a-zA-Z0-9\s.%#,-]+$`)

// SanitizeImageURL 이미지의 src 속성을 검증하고 baseLink 기준으로 절대 URL을 정규화하여 반환합니다.
//
// 보안 정책:
//   - 상대 경로("/path/img.jpg") 및 프로토콜 상대 경로("//cdn.example.com/img.jpg")는 baseLink를 기준으로 절대 URL로 변환합니다.
//   - 최종 URL의 스킴이 "http" 또는 "https"이고 유효한 호스트를 가진 경우에만 허용합니다.
//   - "javascript:", "data:", "vbscript:", "file:" 등 비 HTTP(S) 스킴은 XSS 및 메모리 과다 사용 방지를 위해 차단합니다.
func SanitizeImageURL(rawSrc, baseLink string) (string, bool) {
	src := strings.TrimSpace(rawSrc)
	if src == "" {
		return "", false
	}

	parsedSrc, err := url.Parse(src)
	if err != nil {
		return "", false
	}

	resolved := parsedSrc
	if baseLink != "" {
		parsedBase, err := url.Parse(strings.TrimSpace(baseLink))
		if err == nil {
			resolved = parsedBase.ResolveReference(parsedSrc)
		}
	}

	scheme := strings.ToLower(resolved.Scheme)
	if (scheme != "http" && scheme != "https") || resolved.Host == "" {
		return "", false
	}

	return resolved.String(), true
}

// SanitizeImageStyle 이미지 태그의 인라인 style 속성에서 안전한 레이아웃 CSS 선언만 선별하여 반환합니다.
//
// 허용 목록(allowedImageStyleProps)에 없는 속성이나,
// "url(", "expression(", "javascript:" 등 XSS에 악용될 수 있는 값은 모두 제거합니다.
func SanitizeImageStyle(rawStyle string) string {
	rawStyle = strings.TrimSpace(rawStyle)
	if rawStyle == "" {
		return ""
	}

	declarations := strings.Split(rawStyle, ";")
	sanitized := make([]string, 0, len(declarations))

	for _, decl := range declarations {
		decl = strings.TrimSpace(decl)
		if decl == "" {
			continue
		}

		prop, val, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}

		prop = strings.ToLower(strings.TrimSpace(prop))
		if _, allowed := allowedImageStyleProps[prop]; !allowed {
			continue
		}

		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}

		lowerVal := strings.ToLower(val)
		if strings.Contains(lowerVal, "expression") ||
			strings.Contains(lowerVal, "javascript") ||
			strings.Contains(lowerVal, "vbscript") ||
			strings.Contains(lowerVal, "url") {
			continue
		}

		if !safeCSSValueRegex.MatchString(val) {
			continue
		}

		sanitized = append(sanitized, prop+":"+val)
	}

	return strings.Join(sanitized, "; ")
}
