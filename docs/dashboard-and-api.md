# RSS 피드 대시보드 및 API 가이드

이 문서는 `rss-feed-server`가 제공하는 **웹 대시보드(`GET /`)**, **표준 RSS 2.0 피드 API(`GET /{id}`)**, **Swagger UI(`GET /swagger/index.html`)**의 구성과 사용 방법을 안내합니다.

## 1. 엔드포인트 한눈에 보기

| 메서드 | 경로 | 응답 형식 | 설명 |
| :---: | :--- | :--- | :--- |
| `GET` | `/` | `text/html; charset=UTF-8` | 등록된 전체 RSS 피드 현황과 구독 링크를 제공하는 웹 대시보드 |
| `GET` | `/{id}` 또는 `/{id}.xml` | `application/rss+xml; charset=UTF-8` | 개별 공급자의 최신 게시글을 담은 RSS 2.0 XML 피드 |
| `GET` | `/swagger/index.html` | `text/html` | Swaggo 기반 인터랙티브 OpenAPI(Swagger 2.0) 문서 |
| `GET` | `/swagger/doc.json` | `application/json` | Swagger UI가 참조하는 OpenAPI 명세 JSON |

> 운영 환경에서는 리버스 프록시(Nginx Proxy Manager)를 통해 표준 HTTPS(`443`) 도메인 **`https://rss.darkkaiser.com`**으로 서비스되므로, 별도 포트 번호 없이 접속할 수 있습니다.

---

## 2. RSS 피드 대시보드 (`GET /`)

브라우저에서 서버 루트 경로(`https://rss.darkkaiser.com/` 또는 로컬 실행 시 `http://localhost:8080/`)에 접속하면, 현재 운영 중인 모든 RSS 피드를 한눈에 확인하고 바로 구독할 수 있는 **RSS 피드 대시보드**가 표시됩니다.

### 2.1 화면 구성 및 제공 정보

1. **상단 헤더**
   - 페이지 제목(`RSS 피드 대시보드`)과 전역 설정인 **최대 수집 게시글 수**(`rss_feed.max_item_count`)를 배지로 표시합니다.
2. **프로바이더 카드 그리드**
   - 설정 파일(`rss_feed.providers`)에 등록된 순서대로 각 채널이 독립 카드로 렌더링됩니다.
   - **사이트 이름 및 원본 링크**: 공급자 표시 이름(`config.name`)을 클릭하면 대상 웹사이트(`config.url`)가 새 탭으로 열립니다.
   - **피드 식별자(`id`)**: 구독 URL 경로에 사용되는 고유 ID(예: `ludypang`, `yeosu-cityhall-news`)를 모노스페이스 배지로 표시합니다.
   - **채널 설명**: 공급자 설명(`config.description`)을 최대 3줄까지 표시합니다(초과 시 말줄임 처리).
   - **수집 대상 게시판 목록**: 해당 채널에 등록된 모든 게시판 이름(`config.boards[].name`)을 배지 형태로 나열합니다.
   - **메타 정보**: 백그라운드 크롤링 **수집 주기**(`scheduler.time_spec`, 6필드 Cron 표현식)와 DB **보관 기간**(`config.archive_days`일)을 표시합니다.
   - **RSS 피드 구독하기 버튼**: `{baseURL}/{id}.xml` 주소로 연결되는 바로가기 버튼입니다. 클릭해 XML 피드를 직접 확인하거나, 우클릭하여 링크 주소를 복사한 뒤 RSS 리더 앱에 바로 등록할 수 있습니다.

### 2.2 구현 및 UI 특징

- **단일 바이너리 임베드**: 템플릿([rss_summary.tmpl](../internal/service/api/views/templates/rss_summary.tmpl))은 `//go:embed views`를 통해 바이너리 내부에 정적으로 포함되므로, 별도의 HTML/정적 파일 배포 없이 실행 파일만으로 동작합니다.
- **환경 자동 대응 URL 생성**: 핸들러(`ViewSummary`)가 매 요청의 `c.Scheme()`과 `c.Request().Host`를 조합해 `baseURL`을 동적으로 생성하므로, 로컬(`http://localhost:8080`)이나 운영 리버스 프록시(`https://rss.darkkaiser.com`) 환경 어디서나 올바른 구독 주소가 자동으로 채워집니다.
- **반응형 다크 글래스모피즘 UI**: `Inter` 웹폰트, `Lucide Icons`, 반투명 카드(`backdrop-filter: blur(16px)`), 순차 페이드인 애니메이션을 적용했으며, 모바일 화면(`768px` 이하)에서는 1열 그리드로 자동 전환됩니다.

### 2.3 설정 파일과 대시보드 매핑

| `rss-feed-server.json` 필드 | 대시보드 표시 위치 |
| :--- | :--- |
| `rss_feed.max_item_count` | 상단 헤더 "최대 수집 게시글 수" 배지 |
| `rss_feed.providers[].id` | 카드 헤더의 피드 식별자 배지 및 구독 링크(`/{id}.xml`) |
| `rss_feed.providers[].config.name` | 카드 제목(원본 사이트 링크 텍스트) |
| `rss_feed.providers[].config.url` | 카드 제목 클릭 시 이동하는 외부 링크(`target="_blank"`) |
| `rss_feed.providers[].config.description` | 카드 본문의 채널 설명(최대 3줄) |
| `rss_feed.providers[].config.boards[].name` | "게시판 목록" 영역의 배지 리스트 |
| `rss_feed.providers[].scheduler.time_spec` | 하단 메타 정보 "수집 주기" |
| `rss_feed.providers[].config.archive_days` | 하단 메타 정보 "보관 기간" |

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
| `200 OK` | 정상 응답 | 대시보드 HTML, RSS 2.0 XML, Swagger UI 조회 성공 |
| `404 Not Found` | 리소스 없음 | 등록되지 않은 피드 식별자(`/{id}`) 또는 잘못된 경로 요청 |
| `413 Payload Too Large` | 요청 본문 초과 | 요청 본문이 `128KB` 제한을 초과한 경우 |
| `429 Too Many Requests` | 요청 속도 제한 초과 | IP별 Token Bucket 한도(**초당 20회, 버스트 40**) 초과 시 `Retry-After: 1` 헤더와 함께 반환 |
| `500 Internal Server Error` | 서버 내부 오류 | 템플릿 렌더링 실패, DB 조회 실패, XML 직렬화 실패 등(비동기 오류 알림 발송) |

### 보안 및 트래픽 정책 요약

- **Rate Limiting**: IP당 초당 20 요청·버스트 40 허용(최대 10,000개 IP 추적).
- **CORS**: 모든 출처(`*`)에 대해 읽기 전용 HTTP 메서드(`GET`, `HEAD`, `OPTIONS`)만 허용.
- **보안 헤더**: `X-XSS-Protection`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN` 기본 적용, TLS 활성 시 1년 HSTS(`max-age=31536000; includeSubDomains`) 추가 및 `Server` 헤더 제거.
