package database

import (
	"context"
	"errors"
	"fmt"
	pgxdecimal "github.com/jackc/pgx-shopspring-decimal"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/markniel/logger"
	"time"
)

type DB struct {
	pool      *pgxpool.Pool
	DbLogger  *logger.Logger
	AppLogger *logger.Logger
	logStats  bool
	lastStats *pgxpool.Stat
}

func New(user, password, dbname, host string, port int, appName, searchPath, sslMode string, poolSize int, logStats bool, dbLogger *logger.Logger, appLogger *logger.Logger) (*DB, error) {
	fStart := time.Now()
	connStr := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?application_name=%s&search_path=%s&sslmode=%s&pool_max_conns=%d",
		user, password, host, port, dbname, appName, searchPath, sslMode, poolSize)
	config, err := pgxpool.ParseConfig(connStr)
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		pgxdecimal.Register(conn.TypeMap())
		return nil
	}
	if err != nil {
		return nil, fmt.Errorf("pgxpool.ParseConfig returned error %w", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.NewWithConfig returned error %w", err)
	}
	err = pool.Ping(context.Background())
	if err != nil {
		return nil, fmt.Errorf("pgxpool.Ping returned error %w", err)
	}
	if dbLogger == nil || appLogger == nil {
		return nil, errors.New("dbLogger and/or appLogger are missing")
	}

	dbLogger.Stats("db.New()", "elapsed", time.Since(fStart).Microseconds())
	return &DB{pool: pool,
		DbLogger:  dbLogger,
		AppLogger: appLogger,
		logStats:  logStats,
		lastStats: pool.Stat()}, nil
}

func (db *DB) Close(t *time.Ticker) {
	if t != nil {
		t.Stop()
	}
	db.LogHourlyStats()
	db.LogStats()
	db.pool.Close()
}

func (db *DB) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	fStart := time.Now()
	db.DbLogger.Trace("db.Query()", "query", query, "args", args)
	rows, err := db.pool.Query(ctx, query, args...)
	if err != nil {
		db.DbLogger.Warn("db.Query()", "error", err, "query", query, "args", args)
	}
	db.DbLogger.Stats("db.Query()", "runtime", time.Since(fStart).Microseconds())
	return rows, err
}

func (db *DB) Execute(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	fStart := time.Now()
	db.DbLogger.Trace("db.Execute()", "query", query, "args", args)
	tag, err := db.pool.Exec(ctx, query, args...)
	if err != nil {
		db.DbLogger.Warn("db.Execute()", "error", err, "command", query, "args", args)
	}
	db.DbLogger.Stats("db.Execute()", "rows affected", tag.RowsAffected(), "runtime", time.Since(fStart).Microseconds())
	return tag, err
}

func (db *DB) StatsLogger() *time.Ticker {
	if !db.logStats {
		return nil
	}
	ticker := time.NewTicker(60 * 60 * time.Second)
	go func() {
		for range ticker.C {
			db.LogHourlyStats()
		}
	}()
	return ticker
}

func (db *DB) LogHourlyStats() {
	db.DbLogger.Debug("db.LogHourlyStats()",
		"AcquireCount", db.pool.Stat().AcquireCount()-db.lastStats.AcquireCount(),
		"AcquireDuration", fmt.Sprintf("%.3f ms", float64((db.pool.Stat().AcquireDuration()-db.lastStats.AcquireDuration()).Microseconds())/1000),
		"CanceledAcquireCount", db.pool.Stat().CanceledAcquireCount()-db.lastStats.CanceledAcquireCount(),
		"EmptyAcquireCount", db.pool.Stat().EmptyAcquireCount()-db.lastStats.EmptyAcquireCount(),
		"NewConnsCount", db.pool.Stat().NewConnsCount()-db.lastStats.NewConnsCount())

	db.lastStats = db.pool.Stat()
}

func (db *DB) LogStats() {
	db.DbLogger.Debug("db.LogStats()",
		"AcquireCount", db.pool.Stat().AcquireCount(),
		"AcquireDuration", fmt.Sprintf("%.3f ms", float64(db.pool.Stat().AcquireDuration().Microseconds())/1000),
		"CanceledAcquireCount", db.pool.Stat().CanceledAcquireCount(),
		"EmptyAcquireCount", db.pool.Stat().EmptyAcquireCount(),
		"MaxConns", db.pool.Stat().MaxConns(),
		"MaxIdleDestroyCount", db.pool.Stat().MaxIdleDestroyCount(),
		"MaxLifetimeDestroyCount", db.pool.Stat().MaxLifetimeDestroyCount(),
		"NewConnsCount", db.pool.Stat().NewConnsCount())
}

type DatabaseError struct {
	IsPgxError          bool
	IsDuplicateKey      bool
	IsForeignKeyMissing bool
	IsNoRowsFound       bool
	Message             string
	Severity            string
	Code                string
	Detail              string
	SchemaName          string
	TableName           string
	ColumnName          string
	DataTypeName        string
	ConstraintName      string
}

func AnalyseError(e error) *DatabaseError {
	if e == nil {
		return nil
	}
	var dbError DatabaseError
	var pgxErr *pgconn.PgError
	if errors.As(e, &pgxErr) {
		dbError.IsPgxError = true
		dbError.Message = pgxErr.Message
		dbError.Severity = pgxErr.Severity
		dbError.Code = pgxErr.Code
		dbError.Detail = pgxErr.Detail
		dbError.SchemaName = pgxErr.SchemaName
		dbError.TableName = pgxErr.TableName
		dbError.ColumnName = pgxErr.ColumnName
		dbError.DataTypeName = pgxErr.DataTypeName
		dbError.ConstraintName = pgxErr.ConstraintName
		switch pgxErr.Code {
		case "23505":
			dbError.IsDuplicateKey = true
		case "23503":
			dbError.IsForeignKeyMissing = true
		}
	} else {
		dbError.IsPgxError = false
		dbError.Message = e.Error()
		if e.Error() == "no rows in result set" {
			dbError.IsNoRowsFound = true
		}
	}
	return &dbError
}
