// Package testutil 提供集成测试使用的真实 MySQL 连接。
//
// 测试使用 docker-compose 中的 MySQL（默认 127.0.0.1:3307），数据写在独立的
// wordflow_test 库中，不影响开发库。MySQL 不可用时相关测试会被跳过。
package testutil

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"wordflow/internal/model"
)

// 本地测试仅连接回环地址。可单独指定测试密码，或沿用本机 Compose 的密码。
func localTestDSN(database string) string {
	password := os.Getenv("WF_TEST_MYSQL_PASSWORD")
	if password == "" {
		// 各测试包均位于 internal/<package> 下。
		env, _ := godotenv.Read("../../.env")
		if (env["DB_HOST"] == "127.0.0.1" || env["DB_HOST"] == "localhost") &&
			env["DB_PORT"] == "3307" && env["DB_USER"] == "root" {
			password = env["DB_PASSWORD"]
		}
	}
	return "root:" + password + "@tcp(127.0.0.1:3307)/" + database + "?charset=utf8mb4&parseTime=True&loc=Local"
}

func adminDSN() string {
	if v := os.Getenv("WF_TEST_MYSQL_ADMIN_DSN"); v != "" {
		return v
	}
	return localTestDSN("")
}

func open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger:          gormlogger.Default.LogMode(gormlogger.Silent),
		TranslateError:  true,
		CreateBatchSize: 500,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	return db, sqlDB.Ping()
}

// NewDB 返回已建好表、并在测试结束后清空数据的测试数据库。
//
// go test 会并行运行不同的包，而所有包共用同一个测试库，所以每个包的测试进程
// 在使用测试库前必须先拿到 MySQL 命名锁，避免一个包清表时删掉另一个包正在使用的数据。
// 锁的连接由 testLockConn 持有，进程退出时自动释放。
func NewDB(t *testing.T) *gorm.DB {
	t.Helper()

	testLockOnce.Do(func() { testLockErr = acquireTestLock() })
	if testLockErr != nil {
		t.Skipf("MySQL 测试库不可用，跳过测试: %v", testLockErr)
	}

	if err := createTestDatabase(); err != nil {
		t.Fatalf("创建测试库失败: %v", err)
	}

	dsn := os.Getenv("WF_TEST_MYSQL_DSN")
	if dsn == "" {
		dsn = localTestDSN(testDatabase)
	}
	db, err := open(dsn)
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	if err := db.AutoMigrate(model.All()...); err != nil {
		t.Fatalf("测试库建表失败: %v", err)
	}
	ResetTables(t, db)
	return db
}

const testDatabase = "wordflow_test"

var (
	testLockOnce sync.Once
	testLockConn *sql.Conn
	testLockErr  error
)

// acquireTestLock 拿到测试库的命名锁，拿不到连接时返回错误以便跳过测试。
func acquireTestLock() error {
	db, err := gorm.Open(mysql.Open(adminDSN()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	conn, err := sqlDB.Conn(context.Background())
	if err != nil {
		return err
	}
	var got sql.NullInt64
	if err := conn.QueryRowContext(context.Background(), "SELECT GET_LOCK(?, 600)", testDatabase+"_lock").Scan(&got); err != nil {
		return err
	}
	if !got.Valid || got.Int64 != 1 {
		return errors.New("获取测试库命名锁超时")
	}
	testLockConn = conn
	return nil
}

func createTestDatabase() error {
	admin, err := gorm.Open(mysql.Open(adminDSN()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		return err
	}
	return admin.Exec("CREATE DATABASE IF NOT EXISTS " + testDatabase).Error
}

// ResetTables 清空全部数据表。model.All() 按父表在前的顺序排列，所以倒序删除不会触发外键约束。
// 必须用 Unscoped 物理删除，否则带软删除的表只是打标记，唯一索引仍会被占用。
func ResetTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	tables := model.All()
	for i := len(tables) - 1; i >= 0; i-- {
		if err := db.Unscoped().Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(tables[i]).Error; err != nil {
			t.Fatalf("清空测试表失败: %v", err)
		}
	}
}
