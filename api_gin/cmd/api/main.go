package main

import "api_gin/internal/app"

// @title           API da Loja & Agente IA
// @version         1.0
// @description     API REST em Go (Gin + GORM + Postgres) para gestão de pedidos, faturamento, RAG de políticas e agente de IA.
// @BasePath        /
// @securityDefinitions.apikey ApiKeyAuth
// @in              header
// @name            X-API-Key
func main() {
	app.Run()
}
