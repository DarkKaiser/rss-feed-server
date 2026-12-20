# RSS 피드 대시보드 및 API 가이드

이 문서는 `rss-feed-server`가 제공하는 **웹 대시보드(`GET /`)**, **표준 RSS 2.0 피드 API(`GET /{id}`)**, **Swagger UI(`GET /swagger/index.html`)**의 구성과 사용 방법을 안내합니다.

## 1. 엔드포인트 한눈에 보기

| 메서드 | 경로 | 응답 형식 | 설명 |
| :---: | :--- | :--- | :--- |
| `GET` | `/` | `text/html; charset=UTF-8` | 등록된 전체 RSS 피드 현황과 구독 링크를 제공하는 웹 대시보드 |
| `GET` | `/{id}` 또는 `/{id}.xml` | `application/rss+xml; charset=UTF-8` | 개별 공급자의 최신 게시글을 담은 RSS 2.0 XML 피드 |
| `GET` | `/healthz` | `text/plain; charset=UTF-8` | 컨테이너·로드밸런서 생존 여부(Liveness) 확인용 경량 헬스체크 (`ok` 반환) |
| `GET` | `/swagger/index.html` | `text/html` | Swaggo 기반 인터랙티브 OpenAPI(Swagger 2.0) 문서 |
| `GET` | `/swagger/doc.json` | `application/json` | Swagger UI가 참조하는 OpenAPI 명세 JSON |

> 운영 환경에서는 리버스 프록시(Nginx Proxy Manager)를 통해 표준 HTTPS(`443`) 도메인 **`https://rss.darkkaiser.com`**으로 서비스되므로, 별도 포트 번호 없이 접속할 수 있습니다.

---

## 2. RSS 피드 대시보드 (`GET /`)

브라우저에서 서버 루트 경로(`https://rss.darkkaiser.com/` 또는 로컬 실행 시 `http://localhost:8080/`)에 접속하면, 현재 운영 중인 모든 RSS 피드를 한눈에 확인하고 바로 구독할 수 있는 **RSS 피드 대시보드**가 표시됩니다.

### 2.1 화면 구성 및 제공 정보

1. **상단 헤더**
   - 페이지 제목(`RSS 피드 대시보드`)과 **전체 등록 채널 수** 및 **피드당 최대 제공 게시글 수**(`rss_feed.max_item_count`)를 표시합니다.
   - 우측 유틸리티 영역에서 **구독 방법 가이드 모달(`구독 방법`)**, 현재 표시된 피드 수를 반영한 **OPML 내보내기(`OPML 내보내기 (N)`)**, **라이트/다크 테마 전환** 버튼을 제공합니다.
2. **검색·필터·정렬 툴바**
   - **실시간 통합 검색**: 채널명, 피드 ID, 설명, 하위 게시판명·카테고리까지 즉시 검색할 수 있으며, `/` 단축키로 검색창에 바로 포커스할 수 있습니다. 검색어가 접혀 있는 게시판에 매칭되면 해당 카드의 게시판 목록이 자동으로 펼쳐지고 하이라이트됩니다.
   - **사이트 유형 필터 칩**: 설정에 등록된 사이트 유형(`전체`, `네이버 카페`, `여수시청`, `쌍봉초등학교` 등)별로 카드를 필터링하며, 각 칩의 매칭 채널 수(`.chip-count`)가 검색어에 연동해 실시간 갱신됩니다. 모바일(`768px` 이하)에서는 1줄 가로 스크롤로 표시됩니다.
   - **정렬·전체 선택·초기화 및 URL 동기화**: `기본순`·`최근 글 순`·`이름순`·`게시판 많은순` 정렬 드롭다운, 현재 표시된 채널 일괄 선택/해제(`전체 선택`), 인라인 `초기화` 버튼을 제공하며 검색어·필터·정렬 및 미리보기 상태는 URL 쿼리(`?site=&q=&sort=&preview=&board=`)와 `history.replaceState`로 자동 동기화됩니다. `preview`/`board` 파라미터가 포함된 딥링크로 직접 진입하면 해당 채널과 게시판 필터가 적용된 드로어가 자동으로 열립니다.
3. **프로바이더 카드 그리드**
   - 설정 파일(`rss_feed.providers`)의 기본 순서 또는 선택한 정렬 기준에 따라 각 채널이 사이트 유형별 테마 컬러(네이버 카페 에메랄드, 여수시청 스카이, 쌍봉초등학교 앰버)가 적용된 카드로 렌더링됩니다.
   - **사이트 이름·원본 링크 및 다중 선택**: 공급자 표시 이름(`config.name`, 네이버 카페의 경우 `"네이버카페 > "` 중복 접두사 자동 정리)을 클릭하면 대상 웹사이트(`config.url`)가 새 탭으로 열리며(`rel="noopener noreferrer"`), 하단에 사이트 유형 배지와 구독 경로(`/{id}.xml`), 우측 상단에 **다중 선택 체크 버튼**이 제공됩니다.
   - **채널 설명**: 공급자 설명(`config.description`)을 최대 2줄까지 표시하며, 2줄을 초과해 말줄임 처리된 경우 클릭/터치 또는 키보드(`Enter`/`Space`)로 전체 내용을 펼치고 접을 수 있습니다.
   - **수집 대상 게시판 목록**: 총 게시판 개수를 함께 표시하며, 카드 높이 균형을 위해 기본 상위 6개 배지만 노출하고 초과분은 `+N개 더보기` / `접기` 버튼으로 토글합니다. 각 배지는 클릭 가능한 버튼으로 제공되어 클릭 시 **해당 게시판 필터가 자동 적용된 미리보기 드로어**를 바로 엽니다.
   - **사람 친화적 메타 정보 (3컬럼 스트립)**: 6필드 Cron **수집 주기**를 한국어 요약(예: `매 10분마다`, `매시 18·38·58분`, 원문 Cron은 툴팁 제공)으로, DB **보관 기간**은 `0`일 때 `무제한`으로, **최근 글**은 DB에서 조회한 채널별 최신 게시글 시각(`상대 시각` / 24시간 이내 활성 강조 / 미수집 시 `수집 대기`, 툴팁으로 절대 시각 제공, 드로어 새로고침 시 카드 시각 실시간 동기화)으로 표시합니다.
   - **하단 액션 바**:
     - **RSS 주소 복사**: 클릭 한 번으로 `{baseURL}/{id}.xml` 주소를 클립보드에 복사하며, 버튼 상태 전환(`복사됨!`)과 하단 토스트 알림으로 즉각 피드백합니다.
     - **미리보기**: 우측 슬라이드 드로어에서 해당 피드(`/{id}.xml`)의 최근 수집 게시글을 바로 확인할 수 있습니다. 드로어는 초기 **15건 + 증분 더 보기**, **게시글 아코디언 인라인 본문·이미지·표(`table`)·코드(`pre`/`code`) 리더 뷰(화이트리스트 HTML 정제 및 `원문 보기` 링크)**, **헤더 이전/다음 채널 전환(`N / M`)**, **드로어 내 키워드 검색(제목·본문·작성자·게시판, 게시판 칩 건수 실시간 갱신 및 전체 게시판 복구 안내)**, **게시판별 필터 칩(자동 스크롤)**, **본문 2줄 요약**, **새로고침(캐시 우회)**, **Feedly·Inoreader 바로 구독 링크**를 제공합니다.
     - **XML 새 탭 열기**: RSS 2.0 XML 원본을 새 탭으로 엽니다.
4. **다중 선택 플로팅 액션 바, 가이드 모달, 빈 상태 및 푸터**
   - 카드를 1개 이상 선택하면 하단 플로팅 바가 나타나 선택된 채널 수(필터로 숨겨진 선택 수 포함)를 표시하고, **`선택만 보기` / `전체 보기` 토글**, **선택 OPML(`rss-feeds-selected.opml`)** 다운로드, **주소 일괄 복사**(줄바꿈 구분), **선택 해제**를 수행할 수 있습니다.
   - 등록된 채널·게시판이 없거나 검색 결과가 0건일 때 안내 UI와 `필터 초기화` 버튼을 제공하며, 푸터에서 **API 문서 (Swagger UI)**(`/swagger/index.html`)로 이동할 수 있습니다.

### 2.2 구현 및 UI 특징

- **단일 바이너리 임베드 & 아이콘 무의존성**: [internal/service/api/views](../internal/service/api/views) 패키지가 `//go:embed templates`로 템플릿([rss_summary.tmpl](../internal/service/api/views/templates/rss_summary.tmpl))을 바이너리에 정적 포함하며, 모든 UI 아이콘을 인라인 SVG 스프라이트로 내장해 외부 아이콘 CDN 장애나 폐쇄망 환경에서도 깨짐 없이 동작합니다.
- **환경 자동 대응 URL 생성 및 활성도 조회**: 핸들러(`ViewSummary`)가 매 요청의 `c.Scheme()`과 `c.Request().Host`를 조합해 `baseURL`을 동적으로 생성하고, `feedRepo.GetLatestArticleDates(ctx)` 단일 쿼리로 각 채널의 최신 게시글 시각(`latestDates`)을 일괄 조회해 바인딩합니다(조회 실패 시 경고 로그 후 빈 맵 폴백).
- **다크/라이트 테마 및 접근성**: 첫 방문 시 `prefers-color-scheme`을 반영하고 `localStorage`에 테마를 유지하며, 키보드 포커스 링(`:focus-visible`), `prefers-reduced-motion` 모션 축소 대응, 드로어·모달의 `inert` 배경 비활성화, `Tab`/`Shift+Tab` 포커스 트랩(`Esc` 닫기), `history.pushState`/`popstate` 기반 **브라우저 뒤로가기 시 오버레이 닫기**, 모바일 반응형 레이아웃을 모두 지원합니다.

### 2.3 설정 파일과 대시보드 매핑

| `rss-feed-server.json` 필드 | 대시보드 표시 위치 |
| :--- | :--- |
| `rss_feed.max_item_count` | 상단 헤더 "피드당 최대 N건 제공" 배지 |
| `rss_feed.providers[].id` | 카드 헤더 구독 경로(`/{id}.xml`), 최신 글 시각(`latestDates`) 매핑, 복사·미리보기·OPML 내보내기 |
| `rss_feed.providers[].site` | 사이트 유형 필터 칩, 카드 유형 배지 및 테마 컬러 구분 |
| `rss_feed.providers[].config.name` | 카드 제목(원본 사이트 링크 텍스트, 네이버 카페 중복 접두사 정리) 및 OPML 제목 |
| `rss_feed.providers[].config.url` | 카드 제목 클릭 시 이동하는 외부 링크(`target="_blank" rel="noopener noreferrer"`) |
| `rss_feed.providers[].config.description` | 카드 본문의 채널 설명(최대 2줄 + 초과 시 클릭/키보드 펼치기) |
| `rss_feed.providers[].config.boards[]` | "게시판 목록" 총 개수 및 클릭 가능한 배지(상위 6개 노출 + 더보기, `category` 툴팁, 클릭 시 해당 게시판 미리보기) |
| `rss_feed.providers[].scheduler.time_spec` | 하단 메타 정보 "수집 주기"(한국어 요약 + 원문 Cron 툴팁) |
| `rss_feed.providers[].config.archive_days` | 하단 메타 정보 "보관 기간"(`0` → `무제한`) |

---

## 3. 개별 RSS 2.0 피드 API (`GET /{id}`, `GET /{id}.xml`)

지정된 피드 식별자(`id`)에 해당하는 최신 게시글을 SQLite 저장소에서 즉시 조회해 **RSS 2.0 표준 XML**로 반환합니다.

### 3.1 URL 규칙 및 구독 예시

- `/{id}`와 `/{id}.xml` 모두 동일하게 처리됩니다.
- 피드 식별자는 **대소문자를 구분하지 않습니다** (예: `/LudyPang.XML` → `ludypang`).

기본 설정 기준 운영 구독 주소는 다음과 같습니다.

| 채널명 | 사이트 유형 | 구독 주소 |
| :--- | :--- | :--- |
| 여순광 돈되는 부동산 정보 (네이버 카페) | `NaverCafe` | `https://rss.darkkaiser.com/ludypang.xml` |
| 여수맘들 모여라 (네이버 카페) | `NaverCafe` | `https://rss.darkkaiser.com/yeosumam.xml` |
| 행복한 여수시민들 (네이버 카페) | `NaverCafe` | `https://rss.darkkaiser.com/dlsghkwlghks.xml` |
| 여수시청 소식 | `YeosuCityHall` | `https://rss.darkkaiser.com/yeosu-cityhall-news.xml` |
| 여수 쌍봉초등학교 소식 | `SsangbongElementarySchool` | `https://rss.darkkaiser.com/ssangbong-elementary-school-news.xml` |

> Feedly, Inoreader, Reeder, NetNewsWire, Plenary 등 표준 RSS 2.0을 지원하는 모든 RSS 리더 앱에 위 주소를 그대로 등록하여 구독할 수 있습니다.

### 3.2 응답 헤더 및 XML 생성 규칙

- **응답 헤더**:
  - `Content-Type: application/rss+xml; charset=UTF-8`
  - `Cache-Control: public, max-age=60` (RSS 리더의 과도한 반복 폴링 완화)
- **조회 및 정렬**:
  - DB에서 `created_date DESC, CAST(id AS INTEGER) DESC, id DESC` 순으로 최대 `rss_feed.max_item_count`건을 조회하므로, 동일 날짜(`00:00:00`) 게시글도 항상 최신 번호 순으로 결정적 정렬됩니다.
- **아이템 포맷**:
  - `<title>`: `[게시판명] 게시글 제목` 형식으로 게시판 출처를 명확히 표시합니다.
  - `<guid>` / `<link>`: 원문 게시글 URL을 사용합니다.
  - `<lastBuildDate>` / `<pubDate>`: 수집된 게시글 중 가장 최신 작성 시각을 사용합니다. 만약 게시글이 0건이면 매 요청마다 현재 시각을 반환해 리더 앱이 피드 갱신으로 오인하는 현상을 막기 위해 **핸들러 초기화(서버 구동) 시각(`startedAt`)으로 고정**합니다.
- **본문 렌더링 호환성 처리**:
  1. **`<img>` 인라인 `style` 속성 일괄 제거 (`stripImageInlineStyles`)**: `golang.org/x/net/html` 토크나이저로 본문 HTML을 순회해 `<img>` 태그의 `style` 속성만 안전하게 제거합니다(`alt` 등 타 속성 값 내부 문자열 오탐 방지). 과거에 DB에 저장된 게시글까지 일괄 정제하여 Plenary 등 일부 RSS 리더 앱의 인라인 스타일 파싱 무한로딩 문제를 방지합니다.
  2. **줄바꿈 `<br/>` 자동 보정**: 본문에 블록·줄바꿈 HTML 태그(`<br>`, `<p>`, `<div>`, `<table>`, `<ul>`, `<ol>`, `<li>`, `<h1>~<h6>`)가 없는 경우(순수 텍스트 또는 텍스트 하단에 `<img>`만 첨부된 경우) `\r\n`과 `\n`을 `<br/>`로 치환해 RSS 리더에서 단락이 한 줄로 뭉개지지 않도록 보장합니다.

### 3.3 응답 예시 (`curl`)

```bash
curl -i https://rss.darkkaiser.com/yeosu-cityhall-news.xml
```

```xml
HTTP/2 200
content-type: application/rss+xml; charset=UTF-8
cache-control: public, max-age=60

<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
  <channel>
    <title>여수시청</title>
    <link>https://www.yeosu.go.kr</link>
    <description>여수시 관련 소식</description>
    <managingEditor>rss-feed-server</managingEditor>
    <pubDate>...</pubDate>
    <item>
      <title>[공지사항] 게시글 제목 예시</title>
      <link>https://www.yeosu.go.kr/www/govt/news/notice?idx=12345</link>
      <description><![CDATA[본문 내용<br/><img src="https://www.yeosu.go.kr/..." alt="">]]></description>
      <content:encoded><![CDATA[본문 내용<br/><img src="https://www.yeosu.go.kr/..." alt="">]]></content:encoded>
      <author>담당부서</author>
      <guid>https://www.yeosu.go.kr/www/govt/news/notice?idx=12345</guid>
      <pubDate>...</pubDate>
    </item>
  </channel>
</rss>
```

---

## 4. Swagger UI (`GET /swagger/index.html`)

[swaggo/echo-swagger](https://github.com/swaggo/echo-swagger)를 통해 OpenAPI 2.0 기반의 인터랙티브 API 문서를 내장 제공합니다.

- **접속 주소**: `https://rss.darkkaiser.com/swagger/index.html` (로컬: `http://localhost:8080/swagger/index.html`)
- **동작 옵션**: `DeepLinking(true)`(특정 엔드포인트 직접 링크 지원), `DocExpansion("list")`(초기 로드 시 태그 목록 펼침)
- **문서 갱신**: 코드 내 Swaggo 주석(`cmd/rss-feed-server/main.go`, `internal/service/api/handler/rss/handler.go`) 수정 후 `swag init -g cmd/rss-feed-server/main.go`를 실행하면 `docs/docs.go`, `docs/swagger.json`, `docs/swagger.yaml`이 자동 갱신됩니다.

---

## 5. 표준 에러 응답 및 트래픽 제어 정책

전역 에러 핸들러([internal/service/api/httputil/error.go](../internal/service/api/httputil/error.go))가 모든 HTTP 오류를 일관된 JSON 구조로 반환합니다(`HEAD` 요청은 HTTP 명세에 따라 본문 없이 상태 코드만 반환).

```json
{
  "result_code": 404,
  "message": "요청하신 식별자(unknown-feed)에 해당하는 RSS 피드 제공자 정보를 찾을 수 없습니다. 올바른 주소인지 확인해 주시기 바랍니다."
}
```

### 주요 HTTP 상태 코드

| 상태 코드 | 의미 | 발생 조건 및 비고 |
| :---: | :--- | :--- |
| `200 OK` | 정상 응답 | 대시보드 HTML, RSS 2.0 XML, `/healthz` (`ok`), Swagger UI 조회 성공 |
| `404 Not Found` | 리소스 없음 | 등록되지 않은 피드 식별자(`/{id}`) 또는 잘못된 경로 요청 |
| `413 Payload Too Large` | 요청 본문 초과 | 요청 본문이 `128KB` 제한을 초과한 경우 |
| `429 Too Many Requests` | 요청 속도 제한 초과 | IP별 Token Bucket 한도(**초당 20회, 버스트 40**) 초과 시 `Retry-After: 1` 헤더와 함께 반환 |
| `500 Internal Server Error` | 서버 내부 오류 | 템플릿 렌더링 실패, DB 조회 실패, XML 직렬화 실패 등(비동기 오류 알림 발송) |
| `504 Gateway Timeout` | 요청 시간 초과 | 요청 처리 중 `context.DeadlineExceeded`가 발생한 경우 (`context.Canceled`는 5xx 로그 없이 종료) |

### 보안 및 트래픽 정책 요약

- **Rate Limiting**: IP당 초당 20 요청·버스트 40 허용(최대 10,000개 IP 추적).
- **CORS**: 모든 출처(`*`)에 대해 읽기 전용 HTTP 메서드(`GET`, `HEAD`, `OPTIONS`)만 허용.
- **보안 헤더**: `X-XSS-Protection`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN` 기본 적용, TLS 활성 시 1년 HSTS(`max-age=31536000; includeSubDomains`) 추가 및 `Server` 헤더 제거.
