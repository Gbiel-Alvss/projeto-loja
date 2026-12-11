package marketplaces

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"api_gin/internal/ia"
	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/tenant"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type buscadorStub struct {
	chamadas atomic.Int32
	fn       func(ctx context.Context, tenantID, itemID string) (*ia.ProdutoContexto, error)
}

func (s *buscadorStub) BuscarProdutoCanal(ctx context.Context, tenantID, itemID string) (*ia.ProdutoContexto, error) {
	s.chamadas.Add(1)
	return s.fn(ctx, tenantID, itemID)
}

func TestCatalogoRouterCacheIsolamentoMultiTenantEEviction(t *testing.T) {
	stubML := &buscadorStub{
		fn: func(_ context.Context, tenantID, itemID string) (*ia.ProdutoContexto, error) {
			return &ia.ProdutoContexto{
				Canal:   "mercadolivre",
				ItemID:  itemID,
				Titulo:  "Produto " + tenantID + " " + itemID,
				Estoque: 10,
			}, nil
		},
	}

	router := NovoCatalogoRouter(stubML, nil)
	agora := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	router.SetClock(func() time.Time { return agora })
	router.SetTTL(30 * time.Minute)

	// 1. Tenant A busca MLB999 -> miss (1 chamada)
	pA1, err := router.BuscarProduto(context.Background(), "tenant_a", "mercado_livre", "MLB999")
	if err != nil {
		t.Fatalf("erro inesperado tenant_a: %v", err)
	}
	if pA1.Titulo != "Produto tenant_a MLB999" {
		t.Fatalf("titulo inesperado: %q", pA1.Titulo)
	}

	// 2. Tenant A busca novamente em 10 min -> hit no cache (continua 1 chamada)
	agora = agora.Add(10 * time.Minute)
	pA2, err := router.BuscarProduto(context.Background(), "tenant_a", "mercadolivre", "MLB999")
	if err != nil {
		t.Fatalf("erro inesperado hit tenant_a: %v", err)
	}
	if pA2.Titulo != "Produto tenant_a MLB999" {
		t.Fatalf("titulo inesperado no hit: %q", pA2.Titulo)
	}
	if got := stubML.chamadas.Load(); got != 1 {
		t.Fatalf("esperava 1 chamada (cache hit), obteve %d", got)
	}

	// 3. Tenant B busca o MESMO MLB999 -> NAO pode receber dado do Tenant A!
	pB1, err := router.BuscarProduto(context.Background(), "tenant_b", "mercadolivre", "MLB999")
	if err != nil {
		t.Fatalf("erro inesperado tenant_b: %v", err)
	}
	if pB1.Titulo != "Produto tenant_b MLB999" {
		t.Fatalf("vazamento cross-tenant no cache! obteve %q", pB1.Titulo)
	}
	if got := stubML.chamadas.Load(); got != 2 {
		t.Fatalf("esperava 2 chamadas (tenant_a + tenant_b), obteve %d", got)
	}
	if router.TamanhoCache() != 2 {
		t.Fatalf("esperava 2 entradas no cache, obteve %d", router.TamanhoCache())
	}

	// 4. Avanca 35 minutos -> entradas anteriores expiram e sofrem eviction na proxima escrita
	agora = agora.Add(35 * time.Minute)
	_, err = router.BuscarProduto(context.Background(), "tenant_c", "mercadolivre", "MLB777")
	if err != nil {
		t.Fatalf("erro inesperado tenant_c: %v", err)
	}
	if got := router.TamanhoCache(); got != 1 {
		t.Fatalf("eviction nao removeu entradas expiradas: tamanho=%d, esperado=1", got)
	}
}

func TestCatalogoRouterCanalNaoSuportado(t *testing.T) {
	router := NovoCatalogoRouter(nil, nil)
	_, err := router.BuscarProduto(context.Background(), "default", "amazon", "ASIN123")
	if !errors.Is(err, ia.ErrCanalNaoSuportado) {
		t.Fatalf("esperava ErrCanalNaoSuportado, obteve %v", err)
	}
}

func configurarRepoConexaoTeste(t *testing.T, tenantID, provedor, sellerID, tokenPlano string) *Repository {
	t.Helper()
	chave := make([]byte, 32)
	if _, err := rand.Read(chave); err != nil {
		t.Fatalf("erro ao gerar chave AES: %v", err)
	}
	t.Setenv("APP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(chave))

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("erro sqlite: %v", err)
	}
	if err := db.AutoMigrate(&MarketplaceConexao{}); err != nil {
		t.Fatalf("erro automigrate: %v", err)
	}
	enc, err := crypto.EncryptToken(tokenPlano, chave)
	if err != nil {
		t.Fatalf("erro encrypt: %v", err)
	}
	repo := NovoRepository(db)
	ctx := tenant.ContextoComTenantID(context.Background(), tenantID)
	_, err = repo.SalvarConexao(ctx, MarketplaceConexao{
		TenantID:       tenantID,
		Provedor:       provedor,
		SellerID:       sellerID,
		AccessTokenEnc: enc,
		Ativo:          true,
	})
	if err != nil {
		t.Fatalf("erro salvar conexao: %v", err)
	}
	return repo
}

func TestBuscadorProdutoMLRoteamentoEDescricao(t *testing.T) {
	var hitsItem, hitsDesc atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ml-token-xyz" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/items/MLB555":
			hitsItem.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                 "MLB555",
				"title":              "Teclado Mecanico ABNT2",
				"price":              299.90,
				"available_quantity": 14,
				"status":             "active",
				"condition":          "new",
				"warranty":           "12 meses de garantia de fabrica",
				"attributes": []map[string]string{
					{"name": "Voltagem", "value_name": "Bivolt 110v/220v"},
					{"name": "Switch", "value_name": "Brown"},
				},
				"variations": []map[string]any{
					{
						"available_quantity":  7,
						"seller_custom_field": "KB-BRW-01",
						"attribute_combinations": []map[string]string{
							{"name": "Cor", "value_name": "Preto"},
						},
					},
				},
			})
		case "/items/MLB555/description":
			hitsDesc.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"plain_text": "Teclado compacto 75% com cabo removivel USB-C.",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	repo := configurarRepoConexaoTeste(t, "tenant_ml", ProvedorMercadoLivre, "seller-1", "ml-token-xyz")
	mlClient := &MLClient{BaseURL: srv.URL, HTTPClient: srv.Client()}
	router := NovoCatalogoRouter(NovoBuscadorProdutoML(repo, mlClient), nil)

	prod, err := router.BuscarProduto(context.Background(), "tenant_ml", "mercadolivre", "MLB555")
	if err != nil {
		t.Fatalf("erro ao buscar produto ML: %v", err)
	}
	if prod.Titulo != "Teclado Mecanico ABNT2" || prod.PrecoCentavos != 29990 || prod.Estoque != 14 {
		t.Fatalf("dados basicos ML incorretos: %+v", prod)
	}
	if prod.Descricao != "Teclado compacto 75% com cabo removivel USB-C." {
		t.Fatalf("descricao ML incorreta: %q", prod.Descricao)
	}
	if len(prod.Atributos) != 2 || len(prod.Variacoes) != 1 || prod.Variacoes[0].SKU != "KB-BRW-01" {
		t.Fatalf("atributos/variacoes ML incorretos: %+v", prod)
	}
	if hitsItem.Load() != 1 || hitsDesc.Load() != 1 {
		t.Fatalf("esperava 1 chamada item e 1 description, obteve %d e %d", hitsItem.Load(), hitsDesc.Load())
	}
}

func TestBuscadorProdutoShopeeComHasModelTrue(t *testing.T) {
	var hitsBase, hitsModel atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("sign") == "" || r.URL.Query().Get("access_token") != "shopee-tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v2/product/get_item_base_info":
			hitsBase.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"response": map[string]any{
					"item_list": []map[string]any{
						{
							"item_id":     987654,
							"item_name":   "Cafeteira Expresso Inox",
							"description": "Pressao 15 bar, reservatorio 1.2L.",
							"item_status": "NORMAL",
							"condition":   "NEW",
							"has_model":   true,
							"price_info": []map[string]any{
								{"current_price": 459.50},
							},
							"stock_info_v2": map[string]any{
								"summary_info": map[string]any{
									"total_available_stock": 8,
								},
							},
							"attribute_list": []map[string]any{
								{
									"original_attribute_name": "Voltagem",
									"attribute_value_list": []map[string]any{
										{"original_value_name": "220V"},
									},
								},
							},
						},
					},
				},
			})
		case "/api/v2/product/get_model_list":
			hitsModel.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"response": map[string]any{
					"model": []map[string]any{
						{
							"model_name": "220V Inox",
							"model_sku":  "CAF-220-INX",
							"stock_info_v2": map[string]any{
								"summary_info": map[string]any{
									"total_available_stock": 5,
								},
							},
						},
						{
							"model_name": "110V Inox",
							"model_sku":  "CAF-110-INX",
							"stock_info_v2": map[string]any{
								"summary_info": map[string]any{
									"total_available_stock": 3,
								},
							},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	repo := configurarRepoConexaoTeste(t, "tenant_sh", ProvedorShopee, "shop-42", "shopee-tok-1")
	shopeeClient := &ShopeeClient{
		BaseURL:    srv.URL,
		PartnerID:  "10001",
		PartnerKey: "partner-secret",
		HTTPClient: srv.Client(),
	}
	router := NovoCatalogoRouter(nil, NovoBuscadorProdutoShopee(repo, shopeeClient))

	prod, err := router.BuscarProduto(context.Background(), "tenant_sh", "shopee", "987654")
	if err != nil {
		t.Fatalf("erro ao buscar produto Shopee: %v", err)
	}
	if prod.Titulo != "Cafeteira Expresso Inox" || prod.PrecoCentavos != 45950 || prod.Estoque != 8 {
		t.Fatalf("dados basicos Shopee incorretos: %+v", prod)
	}
	if len(prod.Variacoes) != 2 || prod.Variacoes[0].SKU != "CAF-220-INX" {
		t.Fatalf("variacoes Shopee incorretas: %+v", prod.Variacoes)
	}
	if hitsBase.Load() != 1 || hitsModel.Load() != 1 {
		t.Fatalf("esperava 1 base_info e 1 model_list, obteve %d e %d", hitsBase.Load(), hitsModel.Load())
	}
}
