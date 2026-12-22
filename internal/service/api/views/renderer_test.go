package views

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/darkkaiser/rss-feed-server/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderer_Render(t *testing.T) {
	renderer := NewRenderer()
	require.NotNil(t, renderer)

	t.Run("공급자 목록이 포함된 대시보드가 모든 UI 요소와 함께 정상 렌더링된다", func(t *testing.T) {
		var buf bytes.Buffer
		latestTime := time.Date(2026, 12, 13, 8, 30, 0, 0, time.FixedZone("KST", 9*3600))
		data := map[string]any{
			"baseURL": "https://rss.darkkaiser.com",
			"latestDates": map[string]time.Time{
				"ludypang": latestTime,
			},
			"feedConfig": &config.RSSFeedConfig{
				MaxItemCount: 150,
				Providers: []*config.ProviderConfig{
					{
						ID:   "ludypang",
						Site: string(config.ProviderSiteNaverCafe),
						Config: &config.ProviderDetailConfig{
							ID:          "ludypang",
							Name:        "여순광 부동산",
							Description: "부동산 정보 커뮤니티",
							URL:         "https://cafe.naver.com/ludypang",
							ArchiveDays: 90,
							Boards: []*config.BoardConfig{
								{ID: "1", Name: "게시판1", Category: "분류A"},
								{ID: "2", Name: "게시판2", Category: "분류A"},
								{ID: "3", Name: "게시판3", Category: "분류A"},
								{ID: "4", Name: "게시판4", Category: "분류B"},
								{ID: "5", Name: "게시판5", Category: "분류B"},
								{ID: "6", Name: "게시판6", Category: "분류B"},
								{ID: "7", Name: "게시판7", Category: "분류C"},
							},
						},
						Scheduler: config.SchedulerConfig{TimeSpec: "0 */10 * * * *"},
					},
					{
						ID:   "yeosu-cityhall-news",
						Site: string(config.ProviderSiteYeosuCityHall),
						Config: &config.ProviderDetailConfig{
							ID:          "yeosu-cityhall-news",
							Name:        "여수시청",
							Description: "여수시 소식",
							URL:         "https://www.yeosu.go.kr",
							ArchiveDays: 0,
							Boards:      []*config.BoardConfig{},
						},
						Scheduler: config.SchedulerConfig{TimeSpec: "0 18,38,58 * * * *"},
					},
				},
			},
		}

		err := renderer.Render(&buf, "rss_summary.tmpl", data, nil)
		require.NoError(t, err)

		html := buf.String()
		assert.Contains(t, html, "RSS 피드 대시보드")
		assert.Contains(t, html, `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,`)
		assert.Contains(t, html, "총 <strong>2</strong>개 채널")
		assert.Contains(t, html, "피드당 최대 <strong>150</strong>건 제공")
		assert.Contains(t, html, "매 10분마다")
		assert.Contains(t, html, "매시 18·38·58분")
		assert.Contains(t, html, "90일")
		assert.Contains(t, html, "무제한")
		assert.Contains(t, html, "+1개 더보기")
		assert.Contains(t, html, "등록된 게시판이 없습니다.")
		assert.Contains(t, html, `data-copy-url="https://rss.darkkaiser.com/ludypang.xml"`)
		assert.Contains(t, html, "OPML 내보내기")
		assert.Contains(t, html, `id="opml-count"`)
		assert.Contains(t, html, `id="selection-bar"`)
		assert.Contains(t, html, `id="selection-only-btn"`)
		assert.Contains(t, html, `id="preview-prev-btn"`)
		assert.Contains(t, html, `id="preview-next-btn"`)
		assert.Contains(t, html, `id="preview-refresh-btn"`)
		assert.Contains(t, html, `id="preview-search"`)
		assert.Contains(t, html, `id="feed-sort"`)
		assert.Contains(t, html, `id="toolbar-select-all-btn"`)
		assert.Contains(t, html, `id="guide-modal"`)
		assert.Contains(t, html, `id="preview-feedly-link"`)
		assert.Contains(t, html, `data-latest-date="2026-12-13T08:30:00&#43;09:00"`)
		assert.Contains(t, html, "수집 대기")
		assert.Contains(t, html, "API 문서 (Swagger UI)")
		assert.Contains(t, html, `rel="noopener noreferrer"`)
		assert.NotContains(t, html, "ZgotmplZ", "html/template 보안 치환(ZgotmplZ)이 발생하지 않아야 한다")
		assert.NotContains(t, html, "unpkg.com/lucide", "외부 아이콘 CDN에 의존하지 않아야 한다")
	})

	t.Run("공급자가 비어 있으면 Empty State가 렌더링된다", func(t *testing.T) {
		var buf bytes.Buffer
		data := map[string]any{
			"baseURL":    "http://localhost:8080",
			"feedConfig": &config.RSSFeedConfig{MaxItemCount: 10},
		}

		err := renderer.Render(&buf, "rss_summary.tmpl", data, nil)
		require.NoError(t, err)
		assert.Contains(t, buf.String(), "등록된 RSS 피드 채널이 없습니다")
	})

	t.Run("feedConfig가 누락된 맵 입력에서도 에러 없이 안전하게 렌더링된다", func(t *testing.T) {
		var buf bytes.Buffer
		err := renderer.Render(&buf, "rss_summary.tmpl", map[string]any{}, nil)
		require.NoError(t, err)
		assert.True(t, strings.Contains(buf.String(), "RSS 피드 대시보드"))
	})

	t.Run("존재하지 않는 템플릿 이름으로 렌더링 시 에러가 반환된다", func(t *testing.T) {
		var buf bytes.Buffer
		err := renderer.Render(&buf, "non_existent_template.tmpl", nil, nil)
		assert.Error(t, err, "존재하지 않는 템플릿은 에러를 반환해야 한다")
	})
}

func TestFormatCronSchedule(t *testing.T) {
	tests := []struct {
		name     string
		spec     string
		expected string
	}{
		{name: "빈 문자열", spec: "", expected: "-"},
		{name: "공백만 존재", spec: "   ", expected: "-"},
		{name: "6필드가 아닌 경우 원문 유지", spec: "*/5 * * * *", expected: "*/5 * * * *"},
		{name: "초 단위 간격", spec: "*/30 * * * * *", expected: "매 30초마다"},
		{name: "매분 실행 (0 *)", spec: "0 * * * * *", expected: "매 1분마다"},
		{name: "1분 간격 (0 */1)", spec: "0 */1 * * * *", expected: "매 1분마다"},
		{name: "10분 간격", spec: "0 */10 * * * *", expected: "매 10분마다"},
		{name: "매시 정각", spec: "0 0 * * * *", expected: "매시 정각"},
		{name: "매시 특정 분", spec: "0 1 * * * *", expected: "매시 1분"},
		{name: "매시 복수 분", spec: "0 18,38,58 * * * *", expected: "매시 18·38·58분"},
		{name: "매 N시간 정각", spec: "0 0 */2 * * *", expected: "매 2시간마다"},
		{name: "매 N시간 특정 분", spec: "0 15 */3 * * *", expected: "매 3시간마다 15분"},
		{name: "매일 특정 시각 정각", spec: "0 0 9 * * *", expected: "매일 9시"},
		{name: "매일 특정 시각 및 분", spec: "0 30 9 * * *", expected: "매일 9시 30분"},
		{name: "매일 복수 시각", spec: "0 0 9,18 * * *", expected: "매일 9·18시"},
		{name: "매일 복수 시각 및 분", spec: "0 30 9,18 * * *", expected: "매일 9·18시 30분"},
		{name: "요일 지정 등 복합 표현식은 원문 유지", spec: "0 0 9 * * 1-5", expected: "0 0 9 * * 1-5"},
		{name: "0초가 아닌 초 고정은 원문 유지", spec: "15 */10 * * * *", expected: "15 */10 * * * *"},
		{name: "잘못된 간격 값은 원문 유지", spec: "0 */0 * * * *", expected: "0 */0 * * * *"},
		{name: "범위 초과 분은 원문 유지", spec: "0 99 * * * *", expected: "0 99 * * * *"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, formatCronSchedule(tt.spec))
		})
	}
}

func TestFormatArchiveDays(t *testing.T) {
	assert.Equal(t, "무제한", formatArchiveDays(0))
	assert.Equal(t, "1일", formatArchiveDays(1))
	assert.Equal(t, "90일", formatArchiveDays(90))
}

func TestSiteLabelAndTheme(t *testing.T) {
	tests := []struct {
		site          string
		expectedLabel string
		expectedTheme string
	}{
		{string(config.ProviderSiteNaverCafe), "네이버 카페", "naver"},
		{string(config.ProviderSiteYeosuCityHall), "여수시청", "yeosu"},
		{string(config.ProviderSiteSsangbongElementarySchool), "쌍봉초등학교", "school"},
		{"CustomSite", "CustomSite", "default"},
		{"", "기타", "default"},
	}

	for _, tt := range tests {
		t.Run(tt.site, func(t *testing.T) {
			assert.Equal(t, tt.expectedLabel, siteLabel(tt.site))
			assert.Equal(t, tt.expectedTheme, siteTheme(tt.site))
		})
	}
}

func TestUniqueSiteTypes(t *testing.T) {
	providers := []*config.ProviderConfig{
		nil,
		{ID: "a", Site: ""},
		{ID: "b", Site: string(config.ProviderSiteNaverCafe)},
		{ID: "c", Site: string(config.ProviderSiteNaverCafe)},
		{ID: "d", Site: string(config.ProviderSiteYeosuCityHall)},
		{ID: "e", Site: string(config.ProviderSiteSsangbongElementarySchool)},
		{ID: "f", Site: string(config.ProviderSiteYeosuCityHall)},
	}

	got := uniqueSiteTypes(providers)
	assert.Equal(t, []string{
		string(config.ProviderSiteNaverCafe),
		string(config.ProviderSiteYeosuCityHall),
		string(config.ProviderSiteSsangbongElementarySchool),
	}, got)
}

func TestProviderSearchText(t *testing.T) {
	assert.Equal(t, "", providerSearchText(nil))

	p := &config.ProviderConfig{
		ID:   "YeosuNews",
		Site: string(config.ProviderSiteYeosuCityHall),
		Config: &config.ProviderDetailConfig{
			Name:        "여수시청",
			Description: "여수시 공식 소식",
			Boards: []*config.BoardConfig{
				nil,
				{ID: "notice", Name: "공지사항", Category: "열린시정"},
				{ID: "recruit", Name: "시험/채용공고", Category: "열린시정"},
			},
		},
	}

	searchText := providerSearchText(p)
	assert.Contains(t, searchText, "yeosunews")
	assert.Contains(t, searchText, "yeosucityhall")
	assert.Contains(t, searchText, "여수시청")
	assert.Contains(t, searchText, "공지사항")
	assert.Contains(t, searchText, "시험/채용공고")
	assert.Contains(t, searchText, "열린시정")
}

func TestSiteCount(t *testing.T) {
	providers := []*config.ProviderConfig{
		nil,
		{ID: "a", Site: string(config.ProviderSiteNaverCafe)},
		{ID: "b", Site: string(config.ProviderSiteNaverCafe)},
		{ID: "c", Site: string(config.ProviderSiteYeosuCityHall)},
	}

	assert.Equal(t, 2, siteCount(providers, string(config.ProviderSiteNaverCafe)))
	assert.Equal(t, 1, siteCount(providers, string(config.ProviderSiteYeosuCityHall)))
	assert.Equal(t, 0, siteCount(providers, string(config.ProviderSiteSsangbongElementarySchool)))
}

func TestLatestDateHelpers(t *testing.T) {
	assert.Equal(t, "", latestDateISO(nil, "ludypang"))
	assert.Equal(t, "수집 대기", latestDateDisplay(nil, "ludypang"))

	ts := time.Date(2026, 12, 13, 8, 30, 0, 0, time.FixedZone("KST", 9*3600))
	dates := map[string]time.Time{
		"ludypang": ts,
		"empty":    {},
	}

	assert.Equal(t, "2026-12-13T08:30:00+09:00", latestDateISO(dates, "ludypang"))
	assert.Equal(t, ts.Local().Format("2006.01.02 15:04"), latestDateDisplay(dates, "ludypang"))
	assert.Equal(t, "", latestDateISO(dates, "empty"))
	assert.Equal(t, "수집 대기", latestDateDisplay(dates, "empty"))
	assert.Equal(t, "수집 대기", latestDateDisplay(dates, "unknown"))
}

func TestDisplayChannelName(t *testing.T) {
	assert.Equal(t, "여순광 부동산", displayChannelName("네이버카페 > 여순광 부동산", string(config.ProviderSiteNaverCafe)))
	assert.Equal(t, "여수맘들 모여라", displayChannelName("네이버 카페 > 여수맘들 모여라", string(config.ProviderSiteNaverCafe)))
	assert.Equal(t, "네이버카페 >", displayChannelName("네이버카페 >", string(config.ProviderSiteNaverCafe)))
	assert.Equal(t, "여수시청", displayChannelName("여수시청", string(config.ProviderSiteYeosuCityHall)))
	assert.Equal(t, "", displayChannelName("   ", string(config.ProviderSiteNaverCafe)))
}
