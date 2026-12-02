package provider_test

import (
	"testing"

	"github.com/darkkaiser/rss-feed-server/internal/service/crawl/provider"
	"github.com/stretchr/testify/assert"
)

func TestSanitizeImageURL(t *testing.T) {
	t.Parallel()

	base := "https://www.yeosu.go.kr/www/govt/news/notice?idx=100"

	tests := []struct {
		name     string
		rawSrc   string
		baseLink string
		wantURL  string
		wantOK   bool
	}{
		{
			name:     "절대 HTTPS URL 허용",
			rawSrc:   "https://cdn.example.com/img.jpg?w=800",
			baseLink: base,
			wantURL:  "https://cdn.example.com/img.jpg?w=800",
			wantOK:   true,
		},
		{
			name:     "절대 HTTP URL 허용",
			rawSrc:   "http://example.com/photo.png",
			baseLink: "",
			wantURL:  "http://example.com/photo.png",
			wantOK:   true,
		},
		{
			name:     "상대 경로를 baseLink 기준 절대 URL로 변환",
			rawSrc:   "/data/upload/img.jpg",
			baseLink: base,
			wantURL:  "https://www.yeosu.go.kr/data/upload/img.jpg",
			wantOK:   true,
		},
		{
			name:     "프로토콜 상대 경로를 baseLink 스킴 기준으로 변환",
			rawSrc:   "//cdn.example.com/banner.webp",
			baseLink: base,
			wantURL:  "https://cdn.example.com/banner.webp",
			wantOK:   true,
		},
		{
			name:     "javascript 스킴 XSS 차단",
			rawSrc:   "javascript:alert(1)",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "대소문자 혼용 JAVASCRIPT 스킴 차단",
			rawSrc:   "  JaVaScRiPt:alert('xss') ",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "data:image Base64 인라인 이미지 차단",
			rawSrc:   "data:image/png;base64,iVBORw0KGgo=",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "vbscript 스킴 차단",
			rawSrc:   "vbscript:msgbox(1)",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "file 스킴 차단",
			rawSrc:   "file:///etc/passwd",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "빈 문자열 차단",
			rawSrc:   "   ",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "baseLink 없는 상대 경로 차단",
			rawSrc:   "/data/upload/img.jpg",
			baseLink: "",
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "호스트 없는 HTTP 스킴 차단",
			rawSrc:   "https:///only-path.jpg",
			baseLink: "",
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "잘못된 URL 제어 문자 차단",
			rawSrc:   "https://example.com/\x7fbad.jpg",
			baseLink: base,
			wantURL:  "",
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotURL, gotOK := provider.SanitizeImageURL(tt.rawSrc, tt.baseLink)
			assert.Equal(t, tt.wantOK, gotOK)
			assert.Equal(t, tt.wantURL, gotURL)
		})
	}
}

func TestSanitizeImageStyle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		rawStyle string
		want     string
	}{
		{
			name:     "빈 스타일",
			rawStyle: "",
			want:     "",
		},
		{
			name:     "안전한 단일 속성 유지",
			rawStyle: "width:100%",
			want:     "width:100%",
		},
		{
			name:     "안전한 다중 레이아웃 속성 유지",
			rawStyle: "width: 100%; max-width: 640px; height: auto; margin: 10px 0;",
			want:     "width:100%; max-width:640px; height:auto; margin:10px 0",
		},
		{
			name:     "위험 속성(background-image url) 제거 후 안전 속성만 보존",
			rawStyle: "background-image: url(javascript:alert(1)); width: 100%; behavior: url(xss.htc)",
			want:     "width:100%",
		},
		{
			name:     "expression 기반 CSS XSS 차단",
			rawStyle: "width: expression(alert(1)); height: 200px",
			want:     "height:200px",
		},
		{
			name:     "주석 및 이스케이프 우회 시도 차단",
			rawStyle: "width: 100px /* comment */; height: 10\\0px; margin: 4px",
			want:     "margin:4px",
		},
		{
			name:     "콜론 없는 잘못된 선언 무시",
			rawStyle: "invalid-declaration; border-radius: 8px",
			want:     "border-radius:8px",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, provider.SanitizeImageStyle(tt.rawStyle))
		})
	}
}
