package views

import (
	"embed"
	"html/template"
	"io"

	"github.com/labstack/echo/v4"
)

//go:embed templates
var templateFS embed.FS

// Renderer 임베디드 HTML 템플릿을 렌더링하는 echo.Renderer 구현체입니다.
type Renderer struct {
	templates *template.Template
}

// 컴파일 타임에 인터페이스 구현 여부를 검증합니다.
var _ echo.Renderer = (*Renderer)(nil)

// NewRenderer 바이너리에 임베드된 대시보드 HTML 템플릿과 헬퍼 함수를 초기화해 Renderer를 반환합니다.
func NewRenderer() *Renderer {
	return &Renderer{
		templates: template.Must(
			template.New("").Funcs(templateFuncs()).ParseFS(templateFS, "templates/rss_summary.tmpl"),
		),
	}
}

// Render 지정된 템플릿에 데이터를 바인딩하여 응답 스트림(w)에 씁니다. echo.Renderer 인터페이스를 구현합니다.
func (r *Renderer) Render(w io.Writer, name string, data any, _ echo.Context) error {
	return r.templates.ExecuteTemplate(w, name, data)
}
