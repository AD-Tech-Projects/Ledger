package infra

import (
	"os"

	"github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/joho/godotenv"
)

func LoadEnvs() {
	err := godotenv.Load()
	if err != nil {
		logger.Error("Failed to load .env file, using system environment variables instead")
	}
}

type Environment string

const (
	DEVELOPMENT Environment = "dev"
	TESTING     Environment = "test"
	PRODUCTION  Environment = "prod"
)

type EnvironmentVariables struct {
	AppEnv Environment
	// NOTE - requires an explicit APP_ENV=dev, so a missing or misspelled APP_ENV (resolved as DEVELOPMENT) never exposes the Swagger UI
	AppPort          string
	DbHost           string
	DbUsername       string
	DbPassword       string
	DbName           string
	DbPort           string
	IsSwaggerEnabled bool
}

func GetEnvs() EnvironmentVariables {
	return EnvironmentVariables{
		AppEnv:           resolveAppEnv(os.Getenv("APP_ENV")),
		AppPort:          os.Getenv("APP_PORT"),
		DbHost:           os.Getenv("DB_HOST"),
		DbUsername:       os.Getenv("DB_USERNAME"),
		DbPassword:       os.Getenv("DB_PASSWORD"),
		DbName:           os.Getenv("DB_NAME"),
		DbPort:           os.Getenv("DB_PORT"),
		IsSwaggerEnabled: os.Getenv("APP_ENV") == string(DEVELOPMENT),
	}
}

func resolveAppEnv(env string) Environment {
	switch env {
	case "dev":
		return DEVELOPMENT
	case "test":
		return TESTING
	case "prod":
		return PRODUCTION
	default:
		logger.Warn("Unknown APP_ENV value: " + env + ". Defaulting to DEVELOPMENT")
		return DEVELOPMENT
	}
}
