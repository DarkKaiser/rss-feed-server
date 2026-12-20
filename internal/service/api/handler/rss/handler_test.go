package rss

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/darkkaiser/rss-feed-server/internal/config"
	"github.com/darkkaiser/rss-feed-server/internal/feed"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// --- Mocks ---
type MockFeedRepo struct {
	mock.Mock
}

func (m *MockFeedRepo) SaveArticles(ctx context.Context, providerID string, articles []*feed.Article) (int, error) {
	args := m.Called(ctx, providerID, articles)
	return args.Int(0), args.Error(1)
}

func (m *MockFeedRepo) GetArticles(ctx context.Context, providerID string, boardIDs []string, limit uint) ([]*feed.Article, error) {
	args := m.Called(ctx, providerID, boardIDs, limit)
	var res []*feed.Article
	if v := args.Get(0); v != nil {
		res = v.([]*feed.Article)
	}
	return res, args.Error(1)
}

func (m *MockFeedRepo) GetLatestArticleDates(ctx context.Context) (map[string]time.Time, error) {
	args := m.Called(ctx)
	var res map[string]time.Time
	if v := args.Get(0); v != nil {
		res = v.(map[string]time.Time)
	}
	return res, args.Error(1)
}

func (m *MockFeedRepo) GetCrawlingCursor(ctx context.Context, providerID, boardID string) (string, time.Time, error) {
	args := m.Called(ctx, providerID, boardID)
	return args.String(0), args.Get(1).(time.Time), args.Error(2)
}

func (m *MockFeedRepo) UpsertLatestCrawledArticleID(ctx context.Context, providerID, boardID, articleID string) error {
	args := m.Called(ctx, providerID, boardID, articleID)
	return args.Error(0)
}

type dummyTemplateRenderer struct {
	lastData map[string]any
}

func (t *dummyTemplateRenderer) Render(w io.Writer, name string, data interface{}, c echo.Context) error {
	if m, ok := data.(map[string]any); ok {
		t.lastData = m
	}
	_, err := w.Write([]byte("rendered"))
	return err
}

// --- Handler Logic Tests ---

func TestHasHTMLTags(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected bool
	}{
		{
			name:     "순수 텍스트",
			content:  "안녕하세요.\n반갑습니다.",
			expected: false,
		},
		{
			name:     "br 태그 포함",
			content:  "안녕하세요.<br>반갑습니다.",
			expected: true,
		},
		{
			name:     "대소문자 혼용 태그",
			content:  "<P>테스트</P>",
			expected: true,
		},
		{
			name:     "블록 태그와 img 태그 함께 포함",
			content:  `<div><img src="test.jpg" alt="test"></div>`,
			expected: true,
		},
		{
			name:     "단독 img 태그만 포함 (줄바꿈 치환 대상 유지)",
			content:  "안녕하세요.\r\n반갑습니다.\r\n<img src=\"test.jpg\" alt=\"test\">",
			expected: false,
		},
		{
			name:     "의미없는 단순 부등호",
			content:  "a < b 이고 c > d 이다.",
			expected: false,
		},
		{
			name:     "지원하지 않는 html 태그는 스킵",
			content:  "<span>그냥 텍스트</span>",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := htmlTagRegex.MatchString(tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestContentReplacerLogic(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "순수 텍스트 줄바꿈 변환",
			content:  "1번줄\n2번줄\r\n3번줄",
			expected: "1번줄<br/>2번줄<br/>3번줄",
		},
		{
			name:     "텍스트 + 하단 img 태그 조합 시 줄바꿈 변환 유지",
			content:  "1번줄\r\n2번줄\r\n<img src=\"test.jpg\" alt=\"test\">",
			expected: "1번줄<br/>2번줄<br/><img src=\"test.jpg\" alt=\"test\">",
		},
		{
			name:     "HTML 태그 포함 시 변환 안함",
			content:  "<div>\n1번줄\n</div>",
			expected: "<div>\n1번줄\n</div>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.content
			if !htmlTagRegex.MatchString(result) {
				result = nl2brReplacer.Replace(result)
			}
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestStripImageInlineStyles(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "태그 없는 순수 텍스트는 변경 없음",
			content:  `안녕하세요 style="color:red" 본문입니다.`,
			expected: `안녕하세요 style="color:red" 본문입니다.`,
		},
		{
			name:     "img 인라인 style 속성(큰따옴표) 제거",
			content:  "본문\r\n" + `<img src="https://example.com/a.png" alt="" style="border:0;vertical-align:top">`,
			expected: "본문\r\n" + `<img src="https://example.com/a.png" alt="">`,
		},
		{
			name:     "빈 style 속성 제거",
			content:  `<img src="https://example.com/a.jpg" alt="설명" style="">`,
			expected: `<img src="https://example.com/a.jpg" alt="설명">`,
		},
		{
			name:     "작은따옴표 및 대문자 STYLE 속성 제거",
			content:  `<IMG src="https://example.com/a.jpg" STYLE='width:100%;display:block' alt="설명">`,
			expected: `<IMG src="https://example.com/a.jpg" alt="설명">`,
		},
		{
			name:     "다중 img 태그의 style 일괄 제거 및 비-img 태그 유지",
			content:  `<p style="color:blue">안내</p><img src="https://example.com/1.png" alt="" style="border:0"><img src="https://example.com/2.png" alt="" style="width:100%">`,
			expected: `<p style="color:blue">안내</p><img src="https://example.com/1.png" alt=""><img src="https://example.com/2.png" alt="">`,
		},
		{
			name:     "alt 속성 값 내부의 style= 문자열은 오탐하지 않고 보존",
			content:  `<img src="https://example.com/a.jpg" alt="my style=1" />`,
			expected: `<img src="https://example.com/a.jpg" alt="my style=1" />`,
		},
		{
			name:     "alt 내부 style= 문자열은 보존하고 실제 style 속성만 제거",
			content:  `<img src="https://example.com/a.jpg" alt="new style=bold 안내" style="width:100%">`,
			expected: `<img src="https://example.com/a.jpg" alt="new style=bold 안내">`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, stripImageInlineStyles(tt.content))
		})
	}
}

func TestNew(t *testing.T) {
	cfg := &config.RSSFeedConfig{
		Providers: []*config.ProviderConfig{
			{
				ID: "TEST-PROVIDER",
				Config: &config.ProviderDetailConfig{
					Boards: []*config.BoardConfig{
						&config.BoardConfig{ID: "board1", Name: "Board One"},
					},
				},
			},
		},
	}

	t.Run("panic if config is nil", func(t *testing.T) {
		assert.PanicsWithValue(t, "config.RSSFeedConfig는 필수입니다", func() {
			New(nil, new(MockFeedRepo), nil)
		})
	})

	t.Run("panic if repo is nil", func(t *testing.T) {
		assert.PanicsWithValue(t, "feed.Repository는 필수입니다", func() {
			New(cfg, nil, nil)
		})
	})

	t.Run("success", func(t *testing.T) {
		h := New(cfg, new(MockFeedRepo), nil)
		assert.NotNil(t, h)
		// Check case-insensitive map key initialization
		pc, ok := h.providers["test-provider"]
		assert.True(t, ok)
		assert.Equal(t, []string{"board1"}, pc.boardIDs)
		assert.Equal(t, "Board One", pc.boardNameByID["board1"])
		assert.False(t, h.startedAt.IsZero())
	})
}

func TestHandler_ViewSummary(t *testing.T) {
	t.Run("빈 공급자 목록 렌더링", func(t *testing.T) {
		e := echo.New()
		e.Renderer = &dummyTemplateRenderer{}

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		mockRepo := new(MockFeedRepo)
		mockRepo.On("GetLatestArticleDates", mock.Anything).Return(map[string]time.Time{}, nil)

		h := New(&config.RSSFeedConfig{}, mockRepo, nil)
		err := h.ViewSummary(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "rendered")
		mockRepo.AssertExpectations(t)
	})

	t.Run("공급자별 최신 글 시각을 일괄 조회하고 조회 실패 시에도 렌더링을 유지한다", func(t *testing.T) {
		e := echo.New()
		renderer := &dummyTemplateRenderer{}
		e.Renderer = renderer

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		cfg := &config.RSSFeedConfig{
			Providers: []*config.ProviderConfig{
				{ID: "p1", Config: &config.ProviderDetailConfig{Name: "P1"}},
				{ID: "p2", Config: &config.ProviderDetailConfig{Name: "P2"}},
			},
		}

		latestTime := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
		mockRepo := new(MockFeedRepo)
		mockRepo.On("GetLatestArticleDates", mock.Anything).Return(map[string]time.Time{"p1": latestTime}, nil).Once()

		h := New(cfg, mockRepo, nil)
		err := h.ViewSummary(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		latestDates, ok := renderer.lastData["latestDates"].(map[string]time.Time)
		assert.True(t, ok)
		assert.Equal(t, latestTime, latestDates["p1"])
		_, hasP2 := latestDates["p2"]
		assert.False(t, hasP2)

		// 일괄 조회 에러 시에도 빈 맵으로 렌더링이 유지되어야 한다.
		mockRepoErr := new(MockFeedRepo)
		mockRepoErr.On("GetLatestArticleDates", mock.Anything).Return((map[string]time.Time)(nil), errors.New("db error")).Once()
		hErr := New(cfg, mockRepoErr, nil)
		recErr := httptest.NewRecorder()
		cErr := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), recErr)
		assert.NoError(t, hErr.ViewSummary(cErr))
		assert.Equal(t, http.StatusOK, recErr.Code)

		mockRepo.AssertExpectations(t)
		mockRepoErr.AssertExpectations(t)
	})
}

func TestHandler_HealthCheck(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	h := New(&config.RSSFeedConfig{}, new(MockFeedRepo), nil)
	err := h.HealthCheck(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

func TestHandler_GetFeed(t *testing.T) {
	cfg := &config.RSSFeedConfig{
		MaxItemCount: 10,
		Providers: []*config.ProviderConfig{
			{
				ID: "provider1",
				Config: &config.ProviderDetailConfig{
					Name:        "Test Provider",
					URL:         "http://test.com",
					Description: "Test Desc",
					Boards: []*config.BoardConfig{
						&config.BoardConfig{ID: "b1", Name: "Board 1"},
					},
				},
			},
		},
	}

	t.Run("Feed Not Found", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("unknown")

		h := New(cfg, new(MockFeedRepo), nil)
		err := h.GetFeed(c)

		var he *echo.HTTPError
		assert.True(t, errors.As(err, &he))
		assert.Equal(t, http.StatusNotFound, he.Code)
	})

	t.Run("Success with DB results", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("provider1.xml") // Should trim .xml properly

		mockRepo := new(MockFeedRepo)
		now := time.Now()
		mockRepo.On("GetArticles", mock.Anything, "provider1", []string{"b1"}, uint(10)).Return([]*feed.Article{
			{
				ArticleID: "1",
				BoardID:   "b1",
				Title:     "Title 1",
				Content:   "Content 1<br/>",
				Link:      "http://test.com/1",
				CreatedAt: now,
			},
		}, nil)

		h := New(cfg, mockRepo, nil)
		err := h.GetFeed(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Header().Get("Cache-Control"), "max-age=60")
		assert.Contains(t, rec.Body.String(), "Title 1")
		assert.Contains(t, rec.Body.String(), "Board 1") // Name mapped from b1
		mockRepo.AssertExpectations(t)
	})

	t.Run("DB Context Cancelled (Client Timeout)", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("provider1")

		mockRepo := new(MockFeedRepo)
		mockRepo.On("GetArticles", mock.Anything, "provider1", []string{"b1"}, uint(10)).Return(nil, context.Canceled)

		h := New(cfg, mockRepo, nil)
		err := h.GetFeed(c)

		// Context errors are bubbled up directly
		assert.Equal(t, context.Canceled, err)
	})

	t.Run("DB Unknown Error (Server Error, 500)", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("provider1")

		mockRepo := new(MockFeedRepo)
		mockRepo.On("GetArticles", mock.Anything, "provider1", []string{"b1"}, uint(10)).Return(nil, errors.New("db connection lost"))

		h := New(cfg, mockRepo, nil)
		err := h.GetFeed(c)

		var he *echo.HTTPError
		assert.True(t, errors.As(err, &he))
		assert.Equal(t, http.StatusInternalServerError, he.Code)
	})

	t.Run("Strips Inline Style From Stored Img Tags", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("provider1")

		mockRepo := new(MockFeedRepo)
		now := time.Now()
		mockRepo.On("GetArticles", mock.Anything, "provider1", []string{"b1"}, uint(10)).Return([]*feed.Article{
			{
				ArticleID: "2",
				BoardID:   "b1",
				Title:     "이미지 스타일 포함 글",
				Content:   "본문\r\n" + `<img src="https://dthumb-phinf.pstatic.net/test.png" alt="" style="border:0;vertical-align:top">`,
				Link:      "http://test.com/2",
				CreatedAt: now,
			},
		}, nil)

		h := New(cfg, mockRepo, nil)
		err := h.GetFeed(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `<img src="https://dthumb-phinf.pstatic.net/test.png" alt="">`)
		assert.NotContains(t, rec.Body.String(), "border:0")
		assert.NotContains(t, rec.Body.String(), "style=")
		mockRepo.AssertExpectations(t)
	})

	t.Run("No Articles Fallback to Server Start Time", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("provider1")

		mockRepo := new(MockFeedRepo)
		mockRepo.On("GetArticles", mock.Anything, "provider1", []string{"b1"}, uint(10)).Return([]*feed.Article{}, nil)

		h := New(cfg, mockRepo, nil)
		err := h.GetFeed(c)

		assert.NoError(t, err)
		assert.Contains(t, rec.Body.String(), h.startedAt.Format(time.RFC1123Z))
	})
}
