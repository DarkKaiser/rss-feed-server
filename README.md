# RSS Feed Server

<p>
  <img src="https://img.shields.io/badge/Go-1.25-00ADD8?style=flat&logo=Go&logoColor=white" alt="Go 1.25" />
  <img src="https://img.shields.io/badge/Echo-v4-02303A?style=flat&logo=Echo&logoColor=white" alt="Echo v4" />
  <img src="https://img.shields.io/badge/SQLite-WAL-003B57?style=flat&logo=SQLite&logoColor=white" alt="SQLite3" />
  <img src="https://img.shields.io/badge/Docker-Multi--Stage-2496ED?style=flat&logo=Docker&logoColor=white" alt="Docker" />
  <img src="https://img.shields.io/badge/GitHub_Actions-CI%2FCD-2088FF?style=flat&logo=github-actions&logoColor=white" alt="GitHub Actions" />
  <a href="https://github.com/DarkKaiser/rss-feed-server/blob/main/LICENSE">
    <img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-yellow.svg" />
  </a>
</p>

네이버 카페, 여수시청, 여수 쌍봉초등학교 등 다양한 형태의 웹 게시판을 백그라운드에서 자동으로 모니터링·수집하여 표준 **RSS 2.0 피드**와 **RSS 피드 대시보드**를 제공하는 Go 기반 서버 애플리케이션입니다. 외부 DB 의존성 없는 내장 SQLite3(WAL) 저장소와 스케줄 기반 사전 수집 구조를 통해 RSS 리더 요청에 즉각 응답합니다.

## 📌 주요 기능

- **다종 웹 채널 자동 크롤링 (플러그인형 Provider 구조)**
  - **네이버 카페 (`NaverCafe`)**: 공식 JSON API 기반 목록 수집, 검색 색인 지연 필터(`crawling_delay_minutes`), 3단계 본문 수집 폴백(공식 API → 상세 페이지 → 네이버 검색) 지원.
  - **여수시청 (`YeosuCityHall`)**: 4종 게시판 유형(`L_1`, `L_2`, `P`, `C`) 파싱 및 빈 게시판·마지막 페이지·웹사이트 DOM 구조 변경 자동 판별(`inspectPageStatus`).
  - **여수 쌍봉초등학교 (`SsangbongElementarySchool`)**: 사이트 보안 정책에 맞춘 `POST` 폼 요청 수집(조회 요청 재시도 허용 `WithRetryableRequest`), 2종 게시판 유형(`L_1`, `P_1`), 비공개 학교앨범 썸네일 우회 처리.
- **고효율 백그라운드 수집 및 저장소 관리**
  - 초 단위 6필드 Cron 스케줄러(`robfig/cron/v3`)와 중복 실행 방지(`SkipIfStillRunning`) 적용.
  - 커서(Cursor) 기반 증분 수집으로 중복 트래픽 최소화, 게시글 저장 성공 시에만 커서를 전진시켜 데이터 유실 방지.
  - 서버 기동 시 `Initialize`(마이그레이션) → `SyncProviders`(마스터 동기화) → `PurgeOldArticles`(만료 삭제) → `Vacuum`(공간 회수·단편화 최적화) 순차 실행 및 동일 날짜 게시글의 결정적 정렬 보장.
- **복원력, 동시성 제어 및 콘텐츠 보안**
  - 책임 연쇄 HTTP `Fetcher`(로깅, 지수 백오프+Jitter 재시도, 상태코드 검증, 10MB 본문 제한, Transport 캐시 + 옵션 User-Agent/MIME 검증) 및 자동 인코딩 변환(EUC-KR/UTF-8) `Scraper` 내장.
  - `errgroup` Worker Pool 기반 병렬 본문 수집(사이트별 동시성 제한) 및 영구 접근 불가(`ErrContentUnavailable`) 시 즉시 재시도 단락(Short-circuit).
  - 본문 이미지 `src` URL 스킴 새니타이징(`SanitizeImageURL`) 및 `golang.org/x/net/html` 토크나이저 기반 `<img>` 인라인 `style` 속성 제거로 잠재적 XSS와 일부 RSS 리더 앱(Plenary 등)의 파싱 무한로딩 차단.
  - 개별 크롤러 패닉 격리(단일 로깅 및 안전한 메시지 추출), 사이클별 10분 타임아웃, `SIGINT`/`SIGTERM` 수신 시 최대 30초 Graceful Shutdown 지원.
- **RSS 피드 대시보드 및 표준 RSS 2.0 서빙**
  - `GET /`에서 전체 구독 채널 현황·최신 글 시각·원클릭 복사·실시간 미리보기·OPML 내보내기·다크/라이트 테마 전환을 지원하는 **반응형 웹 대시보드**(`//go:embed` 내장) 제공.
  - `GET /{id}` 및 `GET /{id}.xml`(대소문자 무관)로 `application/rss+xml; charset=UTF-8` 응답과 `Cache-Control: public, max-age=60` 헤더 제공(`[게시판명] 제목` 포맷, 순수 텍스트 `<br/>` 자동 보정, `<img>` 인라인 `style` 일괄 제거).
  - 8단계 Echo 미들웨어(Request ID, 패닉 복구, 보안 헤더/HSTS, 읽기 전용 CORS `GET`/`HEAD`/`OPTIONS`, Server 헤더 제거, IP당 20 req/s·버스트 40 Rate Limit, 민감정보 마스킹 로깅, 128KB Body Limit) 적용.
- **오류 관측 및 외부 알림 연동 (`notify-server`)**
  - 크롤링 장애, DOM 구조 변경, DB·서버 내부 오류 발생 시 사이트·채널 컨텍스트가 포함된 에러 알림을 비동기로 전송.

## 🖥 RSS 피드 대시보드

브라우저에서 서버 루트 경로([https://rss.darkkaiser.com/](https://rss.darkkaiser.com/))에 접속하면 별도의 프론트엔드 빌드나 외부 아이콘 CDN 없이 바이너리에 임베드된([rss_summary.tmpl](internal/service/api/views/templates/rss_summary.tmpl)) **RSS 피드 대시보드**를 바로 확인할 수 있습니다.

- **통합 검색·필터·정렬 및 URL 동기화**: 채널명·게시판명·카테고리 실시간 검색(단축키 `/`), 검색어 연동 사이트 유형 필터 칩, 정렬(`기본순`·`최근 글 순`·`이름순`·`게시판 많은순`)을 제공하며 필터·미리보기 상태가 URL 쿼리(`?site=&q=&sort=&preview=&board=`)에 자동 동기화됩니다(딥링크 직접 진입 지원).
- **원클릭 구독 & 다중 선택 일괄 내보내기**: 카드마다 **RSS 주소 복사**(토스트 피드백)와 **XML 원본 열기**를 제공하며, 원하는 채널만 다중 선택해 **`선택만 보기` 토글**, **OPML 2.0 일괄 내보내기**(`rss-feeds.opml` / `rss-feeds-selected.opml`) 또는 **주소 일괄 복사**를 수행할 수 있습니다.
- **고도화된 최신 글 미리보기 드로어**: 구독 전 피드의 최신 게시글을 초기 15건(+ 증분 더 보기) 단위로 바로 확인하며, 드로어 내 **게시글 아코디언 인라인 본문·이미지·표 리더 뷰(HTML 화이트리스트 정제)·이전/다음 채널 전환·키워드 검색·게시판 필터 칩(건수 실시간 갱신)·새로고침·Feedly/Inoreader 바로 구독 링크**를 제공합니다.
- **읽기 쉬운 채널 정보 카드 & 테마/접근성**: 사이트 유형별 테마 컬러, 네이버 카페 중복 접두사 자동 정리, 게시판 목록(`+N개 더보기` 및 배지 클릭 시 해당 게시판 미리보기 바로 열기), 한국어 요약 수집 주기·보관 기간·**최근 글 수집 시각**, `구독 방법` 가이드 모달, 시스템 연동 **다크/라이트 테마 전환** 및 키보드 포커스 트랩(`inert`)을 지원합니다.

대시보드 화면 구성, 설정 필드 매핑 및 RSS API 출력 규칙 상세는 [docs/dashboard-and-api.md](docs/dashboard-and-api.md)를 참고하세요.

## 🏗 아키텍처 한눈에 보기

```mermaid
flowchart LR
    WEB["외부 게시판 (네이버 카페 / 여수시청 / 쌍봉초)"]
    CRON["crawl.Service (Cron + Provider + Scraper + Fetcher)"]
    DB[("SQLite3 (WAL / FK Cascade)")]
    API["api.Service (Echo v4 + 대시보드 + 8단계 미들웨어)"]
    CLIENT["RSS 리더 / 브라우저"]
    NOTI["notify-server"]

    WEB --> CRON
    CRON --> DB
    DB --> API
    API --> CLIENT
    CRON -. 오류 알림 .-> NOTI
    API -. 오류 알림 .-> NOTI
```

## 📚 상세 문서

| 문서 | 설명 |
| :--- | :--- |
| [docs/dashboard-and-api.md](docs/dashboard-and-api.md) | **RSS 피드 대시보드(`GET /`)**, RSS 2.0 XML 서빙 규칙, Swagger UI, 표준 에러 응답 및 Rate Limit 가이드 |
| [docs/architecture.md](docs/architecture.md) | 전체 아키텍처, 디렉토리 구조, 생명주기, 7단계 Fetcher / 8단계 API 미들웨어, 도메인 에러·DB 설계 |
| [docs/configuration.md](docs/configuration.md) | `rss-feed-server.json` 전체 스키마, `RSSFEED_` 환경 변수 오버라이드, 검증 규칙, 6필드 Cron 가이드 |
| [docs/providers.md](docs/providers.md) | `NaverCafe`·`YeosuCityHall`·`SsangbongElementarySchool` 동작 상세, 공통 유틸리티 및 신규 Provider 개발 가이드 |
| [docs/deployment.md](docs/deployment.md) | 로컬 실행/테스트, Docker 멀티스테이지 빌드, SSL/TLS·리버스 프록시 연동, GitHub Actions CI/CD 파이프라인 |
| [docs/swagger.yaml](docs/swagger.yaml) | Swaggo 자동 생성 OpenAPI(Swagger 2.0) 명세 ([swagger.json](docs/swagger.json)) |

## 🗄 데이터베이스 스키마

단일 파일 기반 `SQLite3`(`?_fk=1&_journal_mode=WAL&_busy_timeout=5000&_txlock=immediate`, 단일 커넥션 풀 `MaxOpenConns=1`)를 사용하여 동시 쓰기 잠금(`database is locked`)을 원천 방지하며, 서버 기동 시 테이블과 인덱스를 자동으로 마이그레이션합니다.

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

## 🛠 기술 스택

| 영역 | 기술 / 라이브러리 |
| :--- | :--- |
| **Language & Runtime** | Go 1.25 (`golang.org/x/net`, `golang.org/x/sync`, `golang.org/x/text`, `golang.org/x/time`) |
| **Web, Dashboard & RSS** | Echo v4 (`labstack/echo/v4`), `html/template` + `embed.FS`, Gorilla Feeds (`gorilla/feeds`) |
| **Config & Validation** | Koanf v2 (`knadh/koanf/v2`), Validator v10 (`go-playground/validator/v10`) |
| **Crawling & Parsing** | GoQuery (`PuerkitoBio/goquery`), Cron v3 (`robfig/cron/v3`) |
| **Database** | SQLite3 (`mattn/go-sqlite3`, CGO) |
| **API Docs & Logging** | Swaggo (`swaggo/swag`, `echo-swagger`), `notify-server/pkg/log` & `pkg/notify` |
| **Infra & CI/CD** | Docker (Multi-Stage), Nginx Proxy Manager (Let's Encrypt), GitHub Actions (GHCR + SSH) |

## 🚀 빠른 시작

### 로컬 실행

```bash
# 1. 저장소 클론
git clone https://github.com/DarkKaiser/rss-feed-server.git
cd rss-feed-server

# 2. 설정 파일(rss-feed-server.json) 확인 후 실행
# - 로컬에서 notify-server 없이 실행하려면 debug: true 유지
# - 기본 설정 포트가 80이므로 권한 없이 실행하려면 8080 등으로 오버라이드 권장
RSSFEED_WS__LISTEN_PORT=8080 go run ./cmd/rss-feed-server
```

> Windows PowerShell에서는 `$env:RSSFEED_WS__LISTEN_PORT="8080"; go run ./cmd/rss-feed-server`로 실행한 뒤 `http://localhost:8080/`에서 대시보드를 확인할 수 있습니다.

설정은 `코드 기본값 → rss-feed-server.json → RSSFEED_ 환경 변수` 순으로 병합됩니다. 자세한 내용은 [docs/configuration.md](docs/configuration.md)를 참고하세요.

### Docker 빌드 및 실행

> 컨테이너 실행 시 호스트 볼륨(`/usr/local/docker/rss-feed-server/rss-feed-server.json`)에 운영 설정 파일이 미리 배치되어 있어야 합니다(공개 중간 CA 인증서는 저장소 `certs/`에 포함되어 있어 이미지 빌드 시 `secrets` 서브모듈이 필요하지 않습니다).

```bash
# 이미지 빌드
docker build -t darkkaiser/rss-feed-server:latest .

# 기존 컨테이너 제거
docker ps -aq --filter name=rss-feed-server | grep -q . && \
  docker container stop rss-feed-server && \
  docker container rm rss-feed-server

# 컨테이너 실행 (경로 및 호스트 매핑은 운영 환경에 맞게 조정)
docker run -d --name rss-feed-server \
  -e TZ=Asia/Seoul \
  -v /usr/local/docker/rss-feed-server:/usr/local/app \
  -v /usr/local/docker/nginx-proxy-manager/letsencrypt:/etc/letsencrypt:ro \
  -p 3443:3443 \
  --add-host=api.darkkaiser.com:<INTERNAL_API_IP> \
  --restart="always" \
  darkkaiser/rss-feed-server:latest
```

SSL/TLS 인증서 연동, 리버스 프록시 구성 및 GitHub Actions 파이프라인 상세는 [docs/deployment.md](docs/deployment.md)를 참고하세요.

## 📖 API 엔드포인트

서버 실행 후 내장된 웹 대시보드와 Swagger UI에서 전체 피드 및 API 명세를 바로 확인할 수 있습니다.

| 메서드 | 경로 | 응답 형식 | 설명 |
| :---: | :--- | :--- | :--- |
| `GET` | `/` | `text/html; charset=UTF-8` | 등록된 전체 RSS 피드 현황 대시보드 (`https://rss.darkkaiser.com/`) |
| `GET` | `/{id}` 또는 `/{id}.xml` | `application/rss+xml; charset=UTF-8` | 개별 채널의 RSS 2.0 XML 피드 (`Cache-Control: public, max-age=60`) |
| `GET` | `/healthz` | `text/plain; charset=UTF-8` | 컨테이너·로드밸런서 생존 확인용 경량 헬스체크 (`ok` 반환) |
| `GET` | `/swagger/index.html` | `text/html` | Swagger UI 인터랙티브 API 문서 (`https://rss.darkkaiser.com/swagger/index.html`) |

### RSS 피드 구독 예시 (기본 설정 기준)
- **RSS 피드 대시보드**: `https://rss.darkkaiser.com/`
- **여순광 돈되는 부동산 정보 (네이버 카페)**: `https://rss.darkkaiser.com/ludypang.xml`
- **여수맘들 모여라 (네이버 카페)**: `https://rss.darkkaiser.com/yeosumam.xml`
- **행복한 여수시민들 (네이버 카페)**: `https://rss.darkkaiser.com/dlsghkwlghks.xml`
- **여수시청 소식**: `https://rss.darkkaiser.com/yeosu-cityhall-news.xml`
- **여수 쌍봉초등학교 소식**: `https://rss.darkkaiser.com/ssangbong-elementary-school-news.xml`

## 🧪 개발 및 테스트

테스트 대상 패키지 기준 전체 커버리지 **91.0%**(`errors`·`feed`·`httputil`·`crawl` 100.0%, `views` 98.5%, `fetcher` 96.6%, `config`·`middleware` 95.8%, `version` 94.8%, `scraper` 90.9%, `api` 90.6%, `provider` 90.3%, `handler/rss` 88.8%)를 유지하고 있습니다.

```bash
# 전체 테스트 및 커버리지 리포트
go test ./cmd/... ./internal/... -v -coverprofile=coverage.out
go tool cover -func=coverage.out | tail -n 1

# 코드 생성 (stringer) 및 Swagger 문서 갱신
go generate ./...
swag init -g cmd/rss-feed-server/main.go
```

## 🤝 Contributing

Contributions, issues and feature requests are welcome.<br />
Feel free to check [issues page](https://github.com/DarkKaiser/rss-feed-server/issues) if you want to contribute.

## 👤 Author

**DarkKaiser**
- Blog: [@DarkKaiser](https://www.darkkaiser.com)
- Github: [@DarkKaiser](https://github.com/DarkKaiser)

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
