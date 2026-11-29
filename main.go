package main

import (
	"os"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	api "github.com/AD-Tech-Projects/Ledger/packages/api"
	container "github.com/AD-Tech-Projects/Ledger/packages/container"
	database "github.com/AD-Tech-Projects/Ledger/packages/infra/database"
	"github.com/joho/godotenv"
)

func main() {
	loadEnvs()

	db := database.Connect()
	appContainer := container.New(db)

	// TODO - add consumer initialization

	apiLogger := logger.WithContext("ApiRouter")
	router := api.NewRouter(appContainer.API(), apiLogger)
	api.Listen(os.Getenv("APP_PORT"), router, apiLogger)
}

func loadEnvs() {
	err := godotenv.Load()
	if err != nil {
		logger.Error("Failed to load .env file, using system environment variables instead")
	}
}
