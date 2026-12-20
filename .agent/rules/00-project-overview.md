---
trigger: always_on
---

# 프로젝트 개요 (rss-feed-server)

네이버 카페(`NaverCafe`), 여수시청(`YeosuCityHall`), 여수 쌍봉초등학교(`SsangbongElementarySchool`) 게시판의 새 게시글을 백그라운드에서 자동 크롤링하여 **표준 RSS 2.0 피드**와 **웹 대시보드(`GET /`)**를 제공하는 Go 기반 서버입니다.

## 기술 스택
- **언어/런타임**: Go `1.25.0` (`golang.org/x/net`, `x/sync`, `x/text`, `x/time`)
- **웹·대시보드·RSS**: Echo v4 (`labstack/echo/v4`), `html/template` + `//go:embed`, `gorilla/feeds`
- **크롤링·스케줄링**: `PuerkitoBio/goquery`, `robfig/cron/v3` (초 단위 6필드 Cron)
- **저장소**: SQLite3 (`mattn/go-sqlite3`, CGO 필수, WAL 모드)
- **설정·검증**: `knadh/koanf/v2` (`코드 기본값 → rss-feed-server.json → RSSFEED_ 환경 변수`), `go-playground/validator/v10`
- **문서·로깅·알림**: Swaggo (`swaggo/swag`, `echo-swagger`), `github.com/darkkaiser/notify-server` (`pkg/log`, `pkg/notify`)
- **배포/CI**: Docker (3단계 Multi-Stage, `Dockerfile`), GitHub Actions + GHCR + SSH (`.github/workflows/deploy.yml`)

## 핵심 디렉토리
- `cmd/rss-feed-server/`: 엔트리포인트(`main.go`), Swagger 전역 어노테이션, Graceful Shutdown(30초)
- `internal/config/`: Koanf 설정 로드, 타입 정의, Validator 검증
- `internal/errors/`: 도메인 에러(`AppError`, `ErrorType`) 및 `stringer` 자동 생성 코드
- `internal/feed/`: 게시글 도메인 모델 및 `Repository` 인터페이스
- `internal/service/api/`: Echo HTTP 서버, 8단계 미들웨어, RSS 핸들러(`handler/rss`), 에러/응답 유틸(`httputil`, `model/response`), 임베드 대시보드 템플릿(`views/templates/rss_summary.tmpl`)
- `internal/service/crawl/`: Cron 스케줄러, 7단계 HTTP `fetcher`, `scraper`, 플러그인형 `provider` (`navercafe`, `yeosucityhall`, `ssangbonges`)
- `internal/store/sqlite/`: SQLite 연결(`db.go`), 마이그레이션 및 저장소 구현(`store.go`)
- `docs/`: 아키텍처·설정·Provider·배포 문서 및 Swaggo 자동 생성 파일(`docs.go`, `swagger.json`, `swagger.yaml`)

## 주요 실행·빌드·테스트·생성 명령어
- **로컬 실행 (Windows PowerShell)**:
  `$env:RSSFEED_WS__LISTEN_PORT="8080"; go run ./cmd/rss-feed-server`
- **로컬 실행 (Linux/macOS)**:
  `RSSFEED_WS__LISTEN_PORT=8080 go run ./cmd/rss-feed-server`
  *(로컬에서 `notify-server` 없이 실행 시 `rss-feed-server.json`의 `debug: true` 유지)*
- **전체 테스트 및 커버리지**:
  `go test ./cmd/... ./internal/... -v -coverprofile=coverage.out`
- **코드 생성 (`stringer`)**:
  `go generate ./...`
- **Swagger 명세 재생성**:
  `swag init -g cmd/rss-feed-server/main.go`
- **Docker 빌드**:
  `docker build -t darkkaiser/rss-feed-server:latest .` *(컨테이너 실행 시 호스트 볼륨에 운영 `rss-feed-server.json` 배치 필요)*

## 민감 설정 디렉토리
- `secrets/`: 운영 설정 파일(`secrets/rss-feed-server.운영.json`)이 배치된 별도 Git 서브모듈입니다. (공개 중간 CA 인증서는 메인 저장소 `certs/`에 포함됨)
