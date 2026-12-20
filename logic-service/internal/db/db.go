package db

import (
	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"jobportal/internal/config"
	"time"
)

func Open() (*gorm.DB, error) {
	c := driver.NewConfig()
	c.Net = "tcp"
	c.Addr = config.Env("DB_ADDR", "127.0.0.1:13306")
	c.DBName = config.Env("DB_NAME", "jobportal")
	c.User = "portal"
	c.Passwd = config.Secret("mysql-app")
	c.ParseTime = true
	c.Timeout = 4 * time.Second
	c.ReadTimeout = 5 * time.Second
	c.WriteTimeout = 5 * time.Second
	sql, err := gorm.Open(mysql.Open(c.FormatDSN()), &gorm.Config{Logger: logger.Discard, TranslateError: true})
	if err != nil {
		return nil, err
	}
	pool, err := sql.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(20)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(5 * time.Minute)
	return sql, nil
}
