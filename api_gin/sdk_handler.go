package main

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

//go:embed sdk/loja-tracker.js
var lojaTrackerJS []byte

// sdkTrackerHandler godoc
// @Summary      Servir SDK JS único da loja (Buscas + Pedidos)
// @Description  Retorna o snippet JavaScript loja-tracker.js embutido via go:embed para captura de buscas e pedidos com X-Tenant-Key.
// @Tags         sdk
// @Produce      application/javascript
// @Success      200  {string}  string
// @Router       /sdk/loja-tracker.js [get]
func (h *LojaHandler) sdkTrackerHandler(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(http.StatusOK, "application/javascript; charset=utf-8", lojaTrackerJS)
}
