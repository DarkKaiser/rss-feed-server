package views

import (
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/darkkaiser/rss-feed-server/internal/config"
)

// dashboardBoardPreviewLimit 대시보드 카드에서 접기 전 기본으로 표시할 최대 게시판 배지 수입니다.
const dashboardBoardPreviewLimit = 6

// templateFuncs 대시보드 HTML 템플릿(rss_summary.tmpl)에서 사용하는 사용자 정의 함수 맵을 반환합니다.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"formatCronSchedule": formatCronSchedule,
		"formatArchiveDays":  formatArchiveDays,
		"siteLabel":          siteLabel,
		"siteTheme":          siteTheme,
		"displayChannelName": displayChannelName,
		"uniqueSiteTypes":    uniqueSiteTypes,
		"siteCount":          siteCount,
		"providerSearchText": providerSearchText,
		"latestDateISO":      latestDateISO,
		"latestDateDisplay":  latestDateDisplay,
		"boardPreviewLimit":  func() int { return dashboardBoardPreviewLimit },
		"sub":                func(a, b int) int { return a - b },
	}
}

// formatCronSchedule 6필드 Cron 표현식(초 분 시 일 월 요일)을 사람이 읽기 쉬운 한국어 요약으로 변환합니다.
// 해석하기 복잡한 표현식은 정보 손실 방지를 위해 원문을 그대로 반환합니다.
func formatCronSchedule(spec string) string {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return "-"
	}

	fields := strings.Fields(trimmed)
	if len(fields) != 6 {
		return trimmed
	}

	sec, min, hour, dom, mon, dow := fields[0], fields[1], fields[2], fields[3], fields[4], fields[5]

	// 매일 반복되는 기본 패턴(일/월/요일이 모두 '*')만 자연어로 요약합니다.
	if dom != "*" || mon != "*" || dow != "*" {
		return trimmed
	}

	// 1. 초 단위 간격 (예: */30 * * * * *)
	if strings.HasPrefix(sec, "*/") && min == "*" && hour == "*" {
		if n, ok := parsePositiveInt(strings.TrimPrefix(sec, "*/")); ok {
			return fmt.Sprintf("매 %d초마다", n)
		}
	}

	// 이하 패턴은 정각 초("0") 기준만 요약해 의미를 정확히 유지합니다.
	if sec != "0" {
		return trimmed
	}

	// 2. 매분 또는 N분 간격 (예: 0 * * * * *, 0 */10 * * * *)
	if hour == "*" {
		if min == "*" {
			return "매 1분마다"
		}
		if strings.HasPrefix(min, "*/") {
			if n, ok := parsePositiveInt(strings.TrimPrefix(min, "*/")); ok {
				return fmt.Sprintf("매 %d분마다", n)
			}
		}
		if mins, ok := parseIntList(min, 0, 59); ok {
			if len(mins) == 1 {
				if mins[0] == 0 {
					return "매시 정각"
				}
				return fmt.Sprintf("매시 %d분", mins[0])
			}
			return fmt.Sprintf("매시 %s분", joinInts(mins, "·"))
		}
	}

	// 3. N시간 간격 (예: 0 0 */2 * * *, 0 15 */3 * * *)
	if strings.HasPrefix(hour, "*/") {
		if hStep, ok := parsePositiveInt(strings.TrimPrefix(hour, "*/")); ok {
			if m, ok := parseIntInRange(min, 0, 59); ok {
				if m == 0 {
					return fmt.Sprintf("매 %d시간마다", hStep)
				}
				return fmt.Sprintf("매 %d시간마다 %d분", hStep, m)
			}
		}
	}

	// 4. 매일 특정 시각 (예: 0 0 9 * * *, 0 30 9,18 * * *)
	if hours, ok := parseIntList(hour, 0, 23); ok {
		if m, ok := parseIntInRange(min, 0, 59); ok {
			if m == 0 {
				return fmt.Sprintf("매일 %s시", joinInts(hours, "·"))
			}
			return fmt.Sprintf("매일 %s시 %d분", joinInts(hours, "·"), m)
		}
	}

	return trimmed
}

func parsePositiveInt(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseIntInRange(s string, minVal, maxVal int) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n < minVal || n > maxVal {
		return 0, false
	}
	return n, true
}

func parseIntList(s string, minVal, maxVal int) ([]int, bool) {
	parts := strings.Split(s, ",")
	if len(parts) == 0 {
		return nil, false
	}
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, ok := parseIntInRange(p, minVal, maxVal)
		if !ok {
			return nil, false
		}
		nums = append(nums, n)
	}
	return nums, true
}

func joinInts(nums []int, sep string) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, sep)
}

// formatArchiveDays 보관 기간(일)을 대시보드 표시용 문자열로 변환합니다.
// 0일은 저장소 정책상 만료 삭제를 수행하지 않는 무제한 보관을 의미합니다.
func formatArchiveDays(days uint) string {
	if days == 0 {
		return "무제한"
	}
	return fmt.Sprintf("%d일", days)
}

// siteLabel ProviderSite 식별자를 대시보드 UI용 한글 표시 이름으로 변환합니다.
func siteLabel(site string) string {
	switch config.ProviderSite(site) {
	case config.ProviderSiteNaverCafe:
		return "네이버 카페"
	case config.ProviderSiteYeosuCityHall:
		return "여수시청"
	case config.ProviderSiteSsangbongElementarySchool:
		return "쌍봉초등학교"
	default:
		if strings.TrimSpace(site) == "" {
			return "기타"
		}
		return site
	}
}

// siteTheme ProviderSite별 카드 시각 구분을 위한 CSS 테마 키를 반환합니다.
func siteTheme(site string) string {
	switch config.ProviderSite(site) {
	case config.ProviderSiteNaverCafe:
		return "naver"
	case config.ProviderSiteYeosuCityHall:
		return "yeosu"
	case config.ProviderSiteSsangbongElementarySchool:
		return "school"
	default:
		return "default"
	}
}

// displayChannelName 카드 제목에 표시할 채널명에서 사이트 유형과 중복되는 접두사(예: "네이버카페 > ")를 정리해 반환합니다.
func displayChannelName(name, site string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	if config.ProviderSite(site) == config.ProviderSiteNaverCafe {
		for _, prefix := range []string{"네이버카페 >", "네이버 카페 >", "네이버카페>", "네이버 카페>"} {
			if strings.HasPrefix(trimmed, prefix) {
				cleaned := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
				if cleaned != "" {
					return cleaned
				}
			}
		}
	}
	return trimmed
}

// uniqueSiteTypes 설정에 등록된 공급자들의 사이트 유형 목록을 등장 순서대로 중복 제거해 반환합니다.
func uniqueSiteTypes(providers []*config.ProviderConfig) []string {
	seen := make(map[string]struct{}, len(providers))
	result := make([]string, 0, len(providers))
	for _, p := range providers {
		if p == nil || p.Site == "" {
			continue
		}
		if _, exists := seen[p.Site]; exists {
			continue
		}
		seen[p.Site] = struct{}{}
		result = append(result, p.Site)
	}
	return result
}

// siteCount 설정된 공급자 목록 중 지정한 사이트 유형에 속한 채널 수를 반환합니다.
func siteCount(providers []*config.ProviderConfig, site string) int {
	count := 0
	for _, p := range providers {
		if p != nil && p.Site == site {
			count++
		}
	}
	return count
}

// latestDateISO 공급자별 최신 글 시각 맵에서 해당 ID의 시각을 RFC3339 문자열로 반환합니다.
// 맵이 nil이거나 유효한 시각이 없으면 빈 문자열을 반환합니다.
func latestDateISO(latestDates map[string]time.Time, providerID string) string {
	t, ok := latestDates[providerID]
	if !ok || t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// latestDateDisplay 공급자별 최신 글 시각 맵에서 해당 ID의 시각을 대시보드 기본 표시 문자열로 반환합니다.
// 유효한 시각이 없으면 "수집 대기"를 반환합니다.
func latestDateDisplay(latestDates map[string]time.Time, providerID string) string {
	t, ok := latestDates[providerID]
	if !ok || t.IsZero() {
		return "수집 대기"
	}
	return t.Local().Format("2006.01.02 15:04")
}

// providerSearchText 클라이언트 실시간 검색 필터링을 위해 공급자 메타데이터와 하위 게시판·카테고리를 결합한 소문자 문자열을 생성합니다.
func providerSearchText(p *config.ProviderConfig) string {
	if p == nil {
		return ""
	}
	var sb strings.Builder
	appendField := func(val string) {
		val = strings.TrimSpace(val)
		if val == "" {
			return
		}
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(strings.ToLower(val))
	}

	appendField(p.ID)
	appendField(p.Site)
	appendField(siteLabel(p.Site))
	if p.Config != nil {
		appendField(p.Config.Name)
		appendField(p.Config.Description)
		for _, b := range p.Config.Boards {
			if b == nil {
				continue
			}
			appendField(b.Name)
			appendField(b.Category)
		}
	}
	return sb.String()
}
