# 시스템 아키텍처

`rss-feed-server`는 외부 웹 게시판의 게시글을 백그라운드에서 주기적으로 수집해 로컬 SQLite 데이터베이스에 적재하고, 클라이언트의 대시보드·RSS 구독 요청 시 DB에서 즉시 응답하는 **수집/서빙 분리형 단일 바이너리 서버**입니다.

## 1. 전체 구성도

```mermaid
flowchart LR
    subgraph External["외부 대상 사이트"]
        NC["네이버 카페 (JSON API / 웹)"]
        YC["여수시청 홈페이지 (HTML GET)"]
        SB["쌍봉초등학교 홈페이지 (HTML POST)"]
    end

    subgraph Server["RSS Feed Server (Go 1.25)"]
        MAIN["main.go (부트스트랩 / Graceful Shutdown)"]
        CFG["config (koanf v2 + validator v10)"]
        CRON["crawl.Service (robfig/cron v3)"]
        REG["provider.Registry & Base"]
        SCR["scraper (HTML / JSON / 인코딩 변환)"]
        FET["fetcher (7단계 책임 연쇄 체인)"]
        REPO["feed.Repository (sqlite.Store)"]
        API["api.Service (Echo v4 + 8단계 미들웨어)"]
        TMPL["embed.FS (rss_summary.tmpl 대시보드)"]
        SWAG["Swagger UI (/swagger/*)"]
    end

    subgraph Storage["로컬 저장소"]
        DB[("SQLite3 (WAL / FK Cascade)")]
    end

    subgraph Edge["엣지 및 클라이언트"]
        NPM["리버스 프록시 (Nginx Proxy Manager)"]
        RSS["RSS 리더 / 웹 브라우저"]
        NOTI["notify-server (오류 알림)"]
    end

    MAIN --> CFG
    MAIN --> REPO
    MAIN --> CRON
    MAIN --> API

    CRON --> REG
    REG --> SCR
    SCR --> FET
    FET --> NC
    FET --> YC
    FET --> SB

    REG --> REPO
    API --> REPO
    API --> TMPL
    API --> SWAG
    REPO --> DB

    RSS --> NPM --> API
    CRON -. 오류 알림 .-> NOTI
    API -. 오류 알림 .-> NOTI
```

## 2. 디렉토리 구조

```text
rss-feed-server/
├── .github/workflows/           # GitHub Actions CI/CD (ARM64 빌드·GHCR 푸시·SSH 배포)
├── certs/                       # 공개 중간 CA 인증서 및 안내 문서
├── cmd/rss-feed-server/         # 애플리케이션 진입점, Swagger 메타데이터, 부트스트랩/종료 제어
├── docs/                        # 기술 문서 및 Swaggo 자동 생성 파일 (docs.go, swagger.json/yaml)
├── internal/
│   ├── config/                  # koanf v2 기반 설정 로더(기본값 + JSON + RSSFEED_ 환경변수), 검증 및 린트
│   ├── errors/                  # 12종 ErrorType 기반 도메인 에러(AppError), 스택 트레이스, stringer 코드 생성
│   ├── feed/                    # 도메인 모델(Article) 및 저장소 인터페이스(Repository)
│   ├── service/
│   │   ├── service.go           # 공통 서비스 생명주기 인터페이스(Start)
│   │   ├── api/                 # Echo v4 HTTP/HTTPS 서버 (http_server.go, routes.go, service.go)
│   │   │   ├── handler/rss/     # 웹 대시보드(/), 헬스체크(/healthz) 및 RSS 2.0 XML(/:id) 핸들러
│   │   │   ├── httputil/        # 전역 에러 핸들러(ErrorHandler) 및 HTTP 에러·응답 유틸리티
│   │   │   ├── middleware/      # 로깅(민감정보 마스킹), Echo 로거 어댑터, 패닉 복구, IP Rate Limit
│   │   │   ├── model/response/  # 표준 JSON 응답 모델(ErrorResponse, SuccessResponse)
│   │   │   └── views/           # //go:embed 템플릿 렌더러(renderer.go), 헬퍼(funcs.go) 및 대시보드(templates/rss_summary.tmpl)
│   │   └── crawl/               # 백그라운드 크롤링 서비스 (service.go)
│   │       ├── fetcher/         # HTTP 클라이언트, Transport 캐시 및 7단계 책임 연쇄 미들웨어
│   │       ├── scraper/         # HTML(goquery) / JSON 파싱, EUC-KR/UTF-8 인코딩 자동 변환
│   │       └── provider/        # 공통 Base, Registry, 날짜 파서, 이미지 새니타이저 및 사이트별 크롤러
│   │           ├── navercafe/
│   │           ├── yeosucityhall/
│   │           └── ssangbonges/
│   ├── store/sqlite/            # SQLite 연결(Open), 스키마 마이그레이션, CRUD, 만료 정리, VACUUM
│   └── version/                 # -ldflags 빌드 메타데이터 및 runtime/debug VCS 정보 자동 보강
├── secrets/                     # 운영 설정 Git 서브모듈
├── Dockerfile                   # 3단계 멀티스테이지 빌드 (tester -> builder -> debian:bookworm-slim)
└── docker-entrypoint.sh         # 컨테이너 기동 시 바이너리 배치 및 호스트 운영 설정 jq JSON 검증
```

## 3. 애플리케이션 생명주기

[cmd/rss-feed-server/main.go](../cmd/rss-feed-server/main.go)는 다음 순서로 서버를 초기화하고 안전하게 종료합니다.

### 기동 절차 (Startup)
1. **설정 로드 및 검증**: `코드 기본값 → rss-feed-server.json → RSSFEED_ 환경 변수` 순으로 병합 후 `validator/v10` 유효성 검증 및 운영 적합성 린트 경고(`warnings`) 수집.
2. **로거 초기화**: `debug` 플래그에 따라 개발/운영 로깅 옵션 적용(`notify-server/pkg/log`), 수집된 린트 경고 출력, ASCII 배너 및 빌드 메타데이터(`version.Get()`) 로깅.
3. **알림 클라이언트(`notify.Client`) 초기화**: 운영 모드(`debug: false`)에서는 초기화 실패 시 즉시 기동 중단, 디버그 모드(`debug: true`)에서는 경고 로그 출력 후 알림 없이 우회 기동.
4. **SQLite 초기화 및 유지보수**: `./rss-feed-server.db?_fk=1&_journal_mode=WAL&_busy_timeout=5000&_txlock=immediate`(단일 커넥션 풀 `MaxOpenConns=1`, `MaxIdleConns=1`)로 연결 후 아래 4단계를 순차 실행.
   - `Initialize()`: 테이블·인덱스 DDL 자동 마이그레이션(멱등 트랜잭션)
   - `SyncProviders()`: 설정과 DB 마스터 동기화 및 설정에서 제거된 공급자/게시판·메타데이터 정리
   - `PurgeOldArticles()`: 공급자별 독립 트랜잭션으로 `archive_days` 초과 만료 게시글 삭제
   - `Vacuum()`: 대량 삭제 직후 빈 공간 회수 및 B-Tree 단편화 최적화
5. **서비스 병렬 기동**: `api.Service`와 `crawl.Service`를 각각 시작. `api.Service`는 `Start()` 시점에 TCP 리스너 바인딩과 TLS 키페어 로드를 동기 검증해 포트·인증서 오류를 즉시 감지하며, 하나라도 초기화에 실패하면 즉시 컨텍스트를 취소(`serviceStopCancel`)하고 이미 시작된 서비스의 종료를 대기한 뒤 롤백 종료.

### 정상 종료 절차 (Graceful Shutdown)
- `SIGINT` 또는 `SIGTERM` 수신 시, 또는 `api.Service`가 런타임에 예기치 않게 종료되어 `fatalErrC`로 치명적 오류가 전파된 경우 `serviceStopCancel()`로 모든 하위 서비스에 종료 신호를 전파합니다.
- **API 서비스**: Echo 서버 `Shutdown`에 최대 **5초** 타임아웃 부여.
- **크롤링 서비스**: `cron.Stop()`으로 실행 중인 크롤링 작업이 마무리될 때까지 대기한 뒤 공유 `Fetcher.Close()`로 유휴 커넥션 풀 해제.
- **전체 상한**: 메인 프로세스는 최대 **30초**(`shutdownTimeout`)까지 대기하며, 초과 시 강제 종료 에러를 반환합니다.

## 4. 크롤링 엔진 파이프라인

크롤링 서비스([internal/service/crawl/service.go](../internal/service/crawl/service.go))는 6필드 Cron 스케줄러(`robfig/cron/v3` + `cronx.StandardParser`, `Recover`, `SkipIfStillRunning`)를 통해 등록된 Provider를 스케줄에 따라 실행합니다.

### 4.1 Provider 공통 기반 (`provider.Base`)
- **레지스트리 패턴**: 각 사이트 패키지의 `init()`에서 `provider.MustRegister()`로 팩토리를 등록하고, `crawl.Service`의 blank import를 통해 자동 등록된 구현체를 `provider.Lookup()`으로 조회합니다.
- **3단계 실행 파이프라인 (`Base.Run`)**:
  1. `prepareExecution`: `crawlArticles` 콜백 주입 사전 검증 후 단일 사이클에 **10분** 실행 타임아웃 부여(사전 검증을 타임아웃 생성보다 먼저 수행해 패닉 시 타이머 누수 방지).
  2. `execute`: 개별 크롤러의 `crawlArticles(ctx)` 실행 및 오류 시 `ReportError` 위임.
  3. `finalizeExecution`: 독립 **1분** 컨텍스트로 `SaveArticles` 수행. **DB 저장이 성공한 경우에만** 커서(`UpsertLatestCrawledArticleID`)를 전진시켜 데이터 유실을 방지합니다. 신규 글이 없어도 커서 맵에 값이 있으면 전진시킵니다.
- **패닉 격리 및 알림**: `Base.Run()`과 병렬 본문 워커 모두 `recover()`로 런타임 패닉을 격리합니다. 패닉 복구 시 `ReportError`로 로깅·비동기 알림(60초 타임아웃, 2차 패닉 방어)을 일원화하며, `*applog.Entry` 패닉 값의 원시 구조체 덤프 대신 메시지만 안전하게 추출(`formatPanicDetail`)합니다.
- **병렬 본문 수집 (`CrawlArticleContentsConcurrently`)**: `errgroup.WithContext`와 `SetLimit(limit)`으로 상세 본문을 병렬 수집합니다. 개별 게시글당 최대 3회 선형 백오프(`500ms`, `1000ms`) 재시도를 수행하되, `ErrContentUnavailable`(권한 부족·비공개·삭제 등 영구 오류) 발생 시 즉시 단락(Short-circuit)하여 불필요한 재시도를 중단합니다. 개별 게시글 실패는 부분 실패로 격리하며, `context.Canceled`/`DeadlineExceeded`만 전체 전파합니다.
- **콘텐츠 이미지 새니타이징 및 텍스트 이스케이프 (`sanitizer.go`)**: `SanitizeImageURL`로 `<img>`의 `src`를 절대 URL로 정규화하고 `http`/`https` 스킴만 허용(`javascript:`, `data:`, `vbscript:`, `file:` 차단)하며, 각 크롤러는 본문 순수 텍스트에 `html.EscapeString`을 적용해 잠재적 XSS·태그 오파싱을 차단합니다. 또한 일부 RSS 리더 앱(예: Plenary)의 인라인 스타일 파싱 무한로딩을 방지하기 위해 크롤러는 `style` 속성을 제외하고 `<img src="..." alt="...">` 형태로만 저장합니다(`SanitizeImageStyle`은 범용 CSS 화이트리스트 검증 유틸리티로 유지).

### 4.2 Scraper 계층 (`internal/service/crawl/scraper`)
- **HTML / JSON 통합 인터페이스**: `FetchHTML`, `FetchHTMLDocument`, `ParseHTML`, `FetchJSON` 제공.
- **자동 인코딩 변환**: `Content-Type` 헤더 및 HTML 메타 태그를 분석해 EUC-KR/CP949 등 비 UTF-8 응답을 자동으로 UTF-8로 변환.
- **메모리 보호**: 요청·응답 본문 기본 최대 크기를 **10MB**(`defaultMaxBodySize`)로 제한.
- **요청 본문 재사용성 보장**: `*bytes.Buffer` 등 Seek 불가능한 입력을 `*bytes.Reader`로 변환해 재시도 시 본문 복구가 가능하도록 준비.

### 4.3 Fetcher 7단계 책임 연쇄 체인 (`internal/service/crawl/fetcher`)
`crawl.Service`는 모든 크롤러가 공유하는 단일 `Fetcher`(`fetcher.New(3, 5*time.Second, 10*1024*1024)`)를 생성합니다. `fetcher.NewFromConfig`는 바깥쪽에서 안쪽으로 최대 7단계 미들웨어 체인을 조립하며, 기본 구성에서는 필수 5단계가 활성화되고 2단계(`UserAgent`, `MimeType`)는 옵션으로 활성화할 수 있습니다.

```mermaid
flowchart LR
    A["1. LoggingFetcher"] --> B["2. UserAgentFetcher (옵션)"]
    B --> C["3. RetryFetcher (최대 3회 / 지수 백오프)"]
    C --> D["4. MimeTypeFetcher (옵션)"]
    D --> E["5. StatusCodeFetcher (기본 200 OK)"]
    E --> F["6. MaxBytesFetcher (기본 10MB)"]
    F --> G["7. HTTPFetcher (Transport 캐시 / 타임아웃)"]
```

- **HTTPFetcher 기본값**: 전체 요청 타임아웃 `30s`, TLS 핸드셰이크 `10s`, 유휴 연결 유지 `90s`, 최대 유휴 연결 `100`, 최대 리다이렉트 `10`회(리다이렉트 시 `Referer` 자동 설정 및 HTTPS→HTTP 다운그레이드 차단).
- **RetryFetcher 정책**: 지수 백오프(기본 최소 `5s` ~ 최대 `30s`) + Full Jitter + `Retry-After` 헤더 우선 준수. RFC 7231 기준 멱등 메서드(`GET`, `HEAD`, `PUT`, `DELETE`, `OPTIONS`, `TRACE`)가 기본 재시도 대상이며, 상태 변경 없는 조회 목적의 `POST` 요청은 `fetcher.WithRetryableRequest(ctx)`로 명시적 재시도를 허용합니다.

## 5. API 서버, 웹 대시보드 및 보안 미들웨어

API 서버([internal/service/api/http_server.go](../internal/service/api/http_server.go), [service.go](../internal/service/api/service.go))는 Echo v4 기반이며, 모든 요청에 아래 8단계 미들웨어 체인이 순서대로 적용됩니다.

| 순서 | 미들웨어 | 역할 및 설정값 |
| :---: | :--- | :--- |
| 1 | `RequestID` | 요청별 고유 `X-Request-ID` 부여 (모든 미들웨어·로거에서 참조할 수 있도록 최상단 배치) |
| 2 | `PanicRecovery` | 핸들러 패닉 복구 및 스택 로깅 |
| 3 | `Secure` | `X-XSS-Protection`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN` (TLS 활성 시 1년 HSTS `includeSubDomains` 추가). `429` 등 에러 응답에도 적용되도록 RateLimit 상위에 배치 |
| 4 | `CORS` | 모든 출처(`*`)에 대해 읽기 전용 메서드(`GET`, `HEAD`, `OPTIONS`)만 허용 |
| 5 | `ServerHeader 제거` | 응답 `Server` 헤더를 비워 기술 스택 노출 최소화 |
| 6 | `RateLimit` | IP별 Token Bucket 제한(**초당 20회, 버스트 40**, Double-Checked Locking, 최대 10,000 IP 추적). 초과 시 `429` + `Retry-After: 1` (`HTTPLogger` 이전에 배치해 429 폭주 시 중복 로그 방지). `ws.trusted_proxies`가 설정된 경우에만 해당 프록시의 `X-Forwarded-For`를 신뢰하고, 미설정 시 `RemoteAddr`을 직접 사용 |
| 7 | `HTTPLogger` | 모든 요청/응답을 구조화 로깅. 민감 쿼리 파라미터(`app_key`, `api_key`, `password`, `token`, `secret`) 자동 마스킹 |
| 8 | `BodyLimit` | 요청 본문 최대 **128KB** 제한 (초과 시 `413`) |

- **HTTP 서버 타임아웃**: `ReadTimeout` 30s, `ReadHeaderTimeout` 10s(Slowloris 방어), `WriteTimeout` 65s, `IdleTimeout` 120s.
- **표준 에러 처리 (`httputil.ErrorHandler`)**: 모든 HTTP 오류를 `{"result_code": <status>, "message": "<내용>"}` JSON 형식으로 통일하며(`HEAD` 요청은 본문 생략), 4xx는 `Warn`, 5xx는 `Error` 레벨로 분리 로깅합니다. 클라이언트 연결 취소(`context.Canceled`)는 5xx 로그 없이 `Debug` 로깅 후 조용히 종료하며, 요청 타임아웃(`context.DeadlineExceeded`)은 `504 Gateway Timeout`으로 응답합니다.
- **웹 대시보드 (`GET /`)**: [internal/service/api/views](../internal/service/api/views) 패키지가 `//go:embed templates`로 [rss_summary.tmpl](../internal/service/api/views/templates/rss_summary.tmpl)을 임베드하고 `views.NewRenderer()`로 `echo.Renderer`와 템플릿 헬퍼(`funcs.go`)를 일원화해 제공합니다. `ViewSummary` 핸들러가 요청의 `Scheme`/`Host` 기반 `baseURL`, `feedConfig`, 그리고 `feedRepo.GetLatestArticleDates(ctx)` 단일 쿼리로 일괄 조회한 채널별 최신 게시글 시각(`latestDates`)을 바인딩해 전체 피드 현황, 검색·필터·정렬(URL 쿼리 동기화), 다중 선택 OPML 내보내기/일괄 복사, 고도화된 미리보기 드로어, 구독 가이드 모달 및 다크/라이트 테마를 제공합니다. 상세 UI 구성은 [docs/dashboard-and-api.md](dashboard-and-api.md)를 참고하세요.
- **헬스체크 (`GET /healthz`)**: 컨테이너 `HEALTHCHECK` 및 배포 검증을 위해 DB 조회 없이 `200 OK`(`text/plain`, `"ok"`)를 즉시 반환하는 경량 엔드포인트를 제공합니다.
- **RSS 2.0 XML 서빙 (`GET /:id`)**:
  - 대소문자 구분 없이 `.xml` 접미사를 제거한 ID로 `O(1)` 캐시 맵 조회 → DB 최신 게시글 조회 → `gorilla/feeds`로 RSS 2.0 XML 생성(`Content-Type: application/rss+xml; charset=UTF-8`, `Cache-Control: public, max-age=60`).
  - 게시글 제목을 `[게시판명] 게시글 제목`으로 포맷하고, 게시글이 없을 때는 `LastBuildDate`를 핸들러 초기화 시각(`startedAt`)으로 고정해 RSS 리더의 거짓 갱신 감지를 방지합니다.
  - 출력 시점에 `golang.org/x/net/html` 토크나이저 기반 `stripImageInlineStyles`로 모든 `<img>` 태그의 인라인 `style` 속성을 일괄 제거(기존 DB 저장분 포함)하고, 블록·줄바꿈 HTML 태그(`<br>`, `<p>`, `<div>`, `<table>`, `<ul>`, `<ol>`, `<li>`, `<h1>~<h6>`)가 없는 본문의 줄바꿈을 `<br/>`로 자동 치환합니다.
  - 클라이언트 요청 취소(`context.Canceled`, `context.DeadlineExceeded`)는 경고 로그만 남기고 관리자 알림에서 제외합니다.

## 6. 공통 인프라 패키지

- **도메인 에러 (`internal/errors`)**: 12종 `ErrorType`(`Unknown`, `Internal`, `System`, `Unauthorized`, `Forbidden`, `InvalidInput`, `Conflict`, `NotFound`, `ExecutionFailed`, `ParsingFailed`, `Timeout`, `Unavailable`)과 스택 트레이스 래핑을 제공하며, `go:generate stringer -type=ErrorType`로 문자열 변환 코드를 자동 생성합니다.
- **빌드 버전 메타데이터 (`internal/version`)**: Docker/CI 빌드 시 `-ldflags`로 주입되는 버전·커밋·트리 상태·빌드 일시/번호와 `runtime/debug.ReadBuildInfo()`의 VCS 메타데이터를 결합해 `go run` 로컬 환경에서도 커밋과 Dirty 상태를 자동 보강합니다(`atomic.Value` 기반 Thread-Safe 조회).

## 7. 데이터베이스 설계 (SQLite3)

외부 DB 의존성 없이 단일 SQLite 파일(`./rss-feed-server.db`)을 `WAL` 모드, 외래 키 제약(`_fk=1`), 잠금 대기(`_busy_timeout=5000`), 즉시 쓰기 잠금(`_txlock=immediate`) 및 단일 커넥션 풀(`MaxOpenConns=1`, `MaxIdleConns=1`)로 운영하여 동시 쓰기 경합(`database is locked`)을 원천 차단합니다.

```mermaid
erDiagram
    rss_provider {
        VARCHAR(50) id PK "공급자 고유 ID"
        VARCHAR(50) site "사이트 유형 (NaverCafe 등)"
        VARCHAR(50) s_id "사이트 내부 ID"
        VARCHAR(130) s_name "공급자 표시 이름"
        VARCHAR(200) s_description "공급자 설명"
        VARCHAR(100) s_url "대상 루트 URL"
    }
    rss_provider_board {
        VARCHAR(50) p_id PK, FK "공급자 ID (CASCADE)"
        VARCHAR(50) id PK "게시판 고유 ID"
        VARCHAR(130) name "게시판 이름"
    }
    rss_provider_article {
        VARCHAR(50) p_id PK, FK "공급자 ID (CASCADE)"
        VARCHAR(50) b_id PK, FK "게시판 ID (CASCADE)"
        VARCHAR(50) id PK "게시글 고유 ID"
        VARCHAR(400) title "게시글 제목"
        TEXT content "본문 (HTML 또는 텍스트)"
        VARCHAR(1000) link "원문 링크"
        VARCHAR(50) author "작성자"
        DATETIME created_date "작성일시 (RFC3339 UTC)"
    }
    rss_provider_site_crawled_data {
        VARCHAR(50) p_id PK, FK "공급자 ID (CASCADE)"
        VARCHAR(50) b_id PK "게시판 ID (전역 커서는 빈 문자열)"
        VARCHAR(50) latest_crawled_article_id "최신 수집 게시글 ID 커서"
    }

    rss_provider ||--o{ rss_provider_board : "1:N"
    rss_provider ||--o{ rss_provider_site_crawled_data : "1:N"
    rss_provider_board ||--o{ rss_provider_article : "1:N"
```

### 주요 인덱스 및 동작
- `rss_provider_index01 (s_id)`: 사이트 내부 ID 조회 최적화.
- `rss_provider_article_index01 (p_id, created_date DESC)`: 공급자 전체 최신 게시글 조회 최적화.
- `rss_provider_article_index02 (p_id, b_id, created_date DESC)`: 특정 게시판별 최신 게시글 조회 및 커서 날짜 조회 최적화.
- **설정-DB 동기화 (`SyncProviders`)**: 단일 트랜잭션으로 공급자·게시판을 Upsert하고, 설정 파일에서 제거된 공급자/게시판과 고립된 게시판별 커서를 삭제합니다(`ON DELETE CASCADE`로 하위 게시글 일괄 정리, 전역 커서 `b_id=''`는 보존).
- **보관 기한 만료 정리 (`PurgeOldArticles`) 및 공간 회수 (`Vacuum`)**: 공급자별 독립 트랜잭션으로 `archive_days` 이전 게시글을 삭제한 뒤(`archive_days: 0`이면 무제한 보존), 이어서 `Vacuum()`을 실행해 삭제된 빈 공간을 즉시 OS로 반환하고 B-Tree 단편화를 해소합니다.
- **결정적 게시글 정렬 및 날짜 파싱 (`GetArticles`)**: `ORDER BY created_date DESC, CAST(id AS INTEGER) DESC, id DESC`로 동일 날짜(`YYYY-MM-DD 00:00:00`) 게시글도 항상 최신 게시글 번호 순으로 정렬합니다. `created_date`는 표준 `RFC3339` 외에 `RFC3339Nano` 및 레거시 SQLite DATETIME 포맷 폴백 파싱을 지원하며, 손상된 날짜 값은 경고(`Warn`) 로그를 남깁니다.
