package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/mattn/go-sqlite3"
)

// Open 주어진 DSN(Data Source Name)을 사용하여 SQLite 데이터베이스에 연결하고,
// 네트워크 또는 파일 접근의 유효성을 검증한 후 초기화된 DB 핸들을 반환한다.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("SQLite 연결 초기화 실패: %w", err)
	}

	// SQLite는 WAL 모드에서도 동시에 하나의 쓰기 트랜잭션만 허용합니다.
	// 커넥션 풀을 단일 연결로 직렬화하여 다중 크롤러 고루틴의 동시 쓰기 시 발생하는
	// SQLITE_BUSY(database is locked) 오류와 인메모리 DB 연결 분리를 방지합니다.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	// sql.Open은 드라이버 설정만 초기화할 뿐 실제 연결을 맺지 않습니다.
	// PingContext로 DB 파일 접근과 실제 연결 상태를 명시적으로 검증합니다.
	if err = db.PingContext(ctx); err != nil {
		_ = db.Close() // 핸들 누수 방지
		return nil, fmt.Errorf("SQLite 연결 상태 검증 실패: %w", err)
	}

	return db, nil
}
