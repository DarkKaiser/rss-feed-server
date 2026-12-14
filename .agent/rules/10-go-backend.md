---
trigger: glob
globs: **/*.go
---

# Go 백엔드 실전 구현 규칙

## 도메인 에러 처리 (`internal/errors`)
- 프로젝트 내부 에러는 표준 `errors.New` 대신 `apperrors "github.com/darkkaiser/rss-feed-server/internal/errors"`의 `New`/`Newf`/`Wrap`/`Wrapf`와 `ErrorType`(`Internal`, `System`, `InvalidInput`, `Conflict`, `NotFound`, `ExecutionFailed`, `ParsingFailed`, `Timeout`, `Unavailable` 등)을 사용합니다.
- `ErrorType` 상수를 추가·변경하면 반드시 `go generate ./...`로 `errortype_string.go`를 갱신합니다.

## 구조화 로깅 (`applog`)
- 표준 `log` 패키지나 `fmt.Print*` 대신 `applog "github.com/darkkaiser/notify-server/pkg/log"`를 사용합니다.
- 패키지별 `const component = "..."` 상수를 정의하고 `applog.WithComponent(component)` 또는 `applog.WithComponentAndFields(component, applog.Fields{...})`로 컨텍스트를 남깁니다.

## HTTP API, 에러 응답 및 Swagger
- HTTP 에러는 `internal/service/api/httputil.ErrorHandler`가 `{"result_code": <status>, "message": "<msg>"}`(`response.ErrorResponse`) JSON으로 통일 응답합니다. 임의의 비표준 에러 JSON 구조를 반환하지 않습니다.
- 엔드포인트·파라미터·응답을 변경하면 `cmd/rss-feed-server/main.go` 및 `internal/service/api/handler/rss/handler.go`의 Swagger 어노테이션을 함께 수정하고 `swag init -g cmd/rss-feed-server/main.go`를 실행합니다.
- 대시보드(`GET /`)는 `internal/service/api/views/templates/rss_summary.tmpl`을 `//go:embed`로 바이너리에 내장하므로 별도 프론트엔드 빌드나 필수 외부 아이콘·JS CDN 의존성을 도입하지 않습니다(웹폰트는 시스템 폰트 폴백을 전제로 선택 로드).

## 크롤러 Provider 확장 규칙 (`internal/service/crawl/provider`)
- 신규 Provider는 `*provider.Base`를 임베딩하고 `SetCrawlArticles(...)`로 수집 함수를 주입하며, 패키지 `init()`에서 `provider.MustRegister(config.ProviderSite..., ...)`로 등록합니다.
- 삭제·비공개·권한 제한 등 재시도해도 복구 불가능한 본문은 `provider.ErrContentUnavailable`을 반환해 재시도 루프를 즉시 단락(short-circuit)시킵니다.
- 본문 이미지 URL은 `SanitizeImageURL`로 스킴을 검증하고, RSS XML 출력 시 `stripImageInlineStyles`를 통한 `<img>` 인라인 `style` 제거 동작을 유지합니다.

## SQLite 저장소 규칙 (`internal/store/sqlite`)
- `db.go`의 단일 커넥션 직렬화(`SetMaxOpenConns(1)`, `SetMaxIdleConns(1)`)와 WAL/FK 설정은 다중 크롤러 고루틴의 `SQLITE_BUSY` 방지용이므로 임의로 풀 크기를 늘리지 않습니다.
- 크롤링 커서(`rss_provider_site_crawled_data`)는 게시글 저장이 성공한 경우에만 전진시켜 데이터 유실을 방지합니다.
