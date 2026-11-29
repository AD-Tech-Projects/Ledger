package database

import (
	"log"
	"os"
	"time"

	"github.com/AD-Tech-Projects/Ledger/packages/infra"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func Connect() *gorm.DB {
	envs := infra.GetEnvs()

	dbLogger := newQueryLogger()
	if envs.AppEnv != infra.DEVELOPMENT {
		// NOTE - never nil: GORM would fall back to its default logger, which writes the values of the queries
		dbLogger = gormlogger.Discard
	}

	db, err := gorm.Open(postgres.Open(buildDatabaseDsn(envs)), &gorm.Config{
		Logger: dbLogger,
	})
	if err != nil {
		panic("failed to connect database: " + err.Error())
	}

	configureDatabase(db)

	return db
}

func buildDatabaseDsn(envs infra.EnvironmentVariables) string {
	return "host=" + envs.DbHost +
		" user=" + envs.DbUsername +
		" password=" + envs.DbPassword +
		" dbname=" + envs.DbName +
		" port=" + envs.DbPort +
		" sslmode=disable"
}

func configureDatabase(db *gorm.DB) {
	sqlDB, _ := db.DB()
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(10)
}

// newQueryLogger logs only slow and failed queries, with the SQL parameterized ($1, $2...) so personal and banking data never
// reaches the logs, and without the noise of the records that are not found
func newQueryLogger() gormlogger.Interface {
	return gormlogger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), gormlogger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  gormlogger.Warn,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
		Colorful:                  false,
	})
}
