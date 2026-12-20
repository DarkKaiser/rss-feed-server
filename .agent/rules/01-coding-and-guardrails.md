---
trigger: always_on
---

# 공통 작업 규칙 및 보안 가드레일

## 기본 태도 및 언어
- **Go 언어 전문가** 관점에서 관용적이고 안전하며 유지보수하기 쉬운 해법을 제시합니다.
- 모든 답변, 코드 리뷰, 주요 주석(GoDoc 포함) 및 에러·로그 메시지는 **한국어**로 작성합니다.

## 변경 범위 및 사전 승인
- 기존 코드의 패키지 구조, 네이밍, 포맷팅(`gofmt`) 스타일을 준수하고, 요청 범위를 벗어나는 대규모 리팩토링은 임의로 수행하지 않습니다.
- 다음 변경은 반드시 **사전 승인**을 받은 뒤 진행합니다:
  - 새 외부 Go 모듈 추가 또는 주요 버전 업그레이드 (`go.mod`)
  - SQLite 테이블·컬럼·인덱스 스키마 변경 (`internal/store/sqlite/`)
  - `Dockerfile` 또는 `.github/workflows/deploy.yml`의 배포·컨테이너 실행 구성 변경

## 민감정보 보호 (절대 금지)
- `secrets/` 하위 파일, 운영용 `rss-feed-server.json`, `.env`, `.github/workflows/deploy.yml` 등에 포함된 실제 민감 값(API 키, 텔레그램 토큰, 비밀번호, 인증서 내용, 비공개 내부 IP 등)을 응답·코드·문서·로그에 절대 출력하거나 하드코딩하지 않습니다.
- 민감 설정을 언급할 때는 반드시 **상대 경로와 키 이름**만 참조합니다.

## 자동 생성 파일 수동 편집 금지
- 아래 자동 생성 파일은 직접 수정하지 말고, 원본 소스 수정 후 생성 명령어로 재생성합니다:
  - `internal/errors/errortype_string.go` → `internal/errors/types.go` 수정 후 `go generate ./...`
  - `docs/docs.go`, `docs/swagger.json`, `docs/swagger.yaml` → Swagger 주석 수정 후 `swag init -g cmd/rss-feed-server/main.go`

## 변경 후 검증
- Go 코드를 수정한 뒤에는 가능한 범위에서 관련 패키지 또는 전체 테스트(`go test ./...`)와 빌드를 실행해 정상 동작을 확인합니다.
- `mattn/go-sqlite3`는 CGO를 사용하므로, 테스트·빌드 실패 시 CGO 환경 여부를 먼저 확인합니다.
