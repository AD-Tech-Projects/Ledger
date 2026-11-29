package main

import (
	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	api "github.com/AD-Tech-Projects/Ledger/packages/api"
	container "github.com/AD-Tech-Projects/Ledger/packages/container"
	infra "github.com/AD-Tech-Projects/Ledger/packages/infra"
	database "github.com/AD-Tech-Projects/Ledger/packages/infra/database"
)

func main() {
	infra.LoadEnvs()
	envs := infra.GetEnvs()

	db := database.Connect()
	appContainer := container.New(db)

	// TODO - add consumer initialization

	apiLogger := logger.WithContext("ApiRouter")
	router := api.NewRouter(appContainer.API(), apiLogger, envs.IsSwaggerEnabled)
	api.Listen(envs.AppPort, router, apiLogger)
}
