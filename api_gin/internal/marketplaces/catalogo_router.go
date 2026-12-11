package marketplaces

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"api_gin/internal/ia"
	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/tenant"
)

const (
	catalogoCacheTTL     = 30 * time.Minute
	catalogoHTTPTimeout  = 5 * time.Second
)

var _ ia.BuscadorProdutoPort = (*CatalogoRouter)(nil)

type entradaCacheProduto struct {
	produto   *ia.ProdutoContexto
	expiraEm  time.Time
}

type BuscadorProdutoCanal interface {
	BuscarProdutoCanal(ctx context.Context, tenantID, itemID string) (*ia.ProdutoContexto, error)
}

// CatalogoRouter implementa ia.BuscadorProdutoPort roteando por canal com cache isolado por (tenant_id:canal:item_id) de 30 minutos.
type CatalogoRouter struct {
	buscadores map[string]BuscadorProdutoCanal

	mu               sync.Mutex
	cache            map[string]entradaCacheProduto
	ttl              time.Duration
	agora            func() time.Time
	ultimaLimpeza    time.Time
	intervaloLimpeza time.Duration
}

func NovoCatalogoRouter(mlBuscador, shopeeBuscador BuscadorProdutoCanal) *CatalogoRouter {
	buscadores := make(map[string]BuscadorProdutoCanal)
	if mlBuscador != nil {
		buscadores["mercadolivre"] = mlBuscador
	}
	if shopeeBuscador != nil {
		buscadores["shopee"] = shopeeBuscador
	}
	return &CatalogoRouter{
		buscadores:       buscadores,
		cache:            make(map[string]entradaCacheProduto),
		ttl:              catalogoCacheTTL,
		agora:            time.Now,
		intervaloLimpeza: catalogoCacheTTL,
	}
}

func (r *CatalogoRouter) SetClock(fn func() time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if fn != nil {
		r.agora = fn
	}
}

func (r *CatalogoRouter) SetTTL(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d > 0 {
		r.ttl = d
		r.intervaloLimpeza = d
	}
}

func (r *CatalogoRouter) TamanhoCache() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.cache)
}

func (r *CatalogoRouter) limparExpiradosLocked(now time.Time) {
	for k, ent := range r.cache {
		if now.After(ent.expiraEm) {
			delete(r.cache, k)
		}
	}
	r.ultimaLimpeza = now
}

func clonarProduto(p *ia.ProdutoContexto) *ia.ProdutoContexto {
	if p == nil {
		return nil
	}
	cp := *p
	if len(p.Atributos) > 0 {
		cp.Atributos = append([]ia.AtributoProduto(nil), p.Atributos...)
	}
	if len(p.Variacoes) > 0 {
		cp.Variacoes = append([]ia.VariacaoProduto(nil), p.Variacoes...)
	}
	return &cp
}

func (r *CatalogoRouter) BuscarProduto(ctx context.Context, tenantID, canal, itemID string) (*ia.ProdutoContexto, error) {
	tenantID = strings.TrimSpace(tenantID)
	canalNorm := ia.NormalizarCanalAtendimento(canal)
	itemID = strings.TrimSpace(itemID)
	if tenantID == "" || itemID == "" {
		return nil, errors.New("tenant_id e item_id são obrigatórios")
	}

	buscador, ok := r.buscadores[canalNorm]
	if !ok || buscador == nil {
		return nil, fmt.Errorf("%w: %s", ia.ErrCanalNaoSuportado, canalNorm)
	}

	chave := fmt.Sprintf("%s:%s:%s", tenantID, canalNorm, itemID)

	r.mu.Lock()
	now := r.agora()
	if r.ultimaLimpeza.IsZero() {
		r.ultimaLimpeza = now
	} else if now.Sub(r.ultimaLimpeza) >= r.intervaloLimpeza {
		r.limparExpiradosLocked(now)
	}
	if ent, hit := r.cache[chave]; hit {
		if !now.After(ent.expiraEm) {
			prod := clonarProduto(ent.produto)
			r.mu.Unlock()
			return prod, nil
		}
		delete(r.cache, chave)
	}
	r.mu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, catalogoHTTPTimeout)
	defer cancel()

	prod, err := buscador.BuscarProdutoCanal(callCtx, tenantID, itemID)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	nowSave := r.agora()
	r.cache[chave] = entradaCacheProduto{
		produto:  clonarProduto(prod),
		expiraEm: nowSave.Add(r.ttl),
	}
	r.mu.Unlock()

	return clonarProduto(prod), nil
}

// BuscadorProdutoML busca ficha técnica ao vivo no Mercado Livre (GET /items/{item_id} + /description).
type BuscadorProdutoML struct {
	repo   *Repository
	client *MLClient
}

func NovoBuscadorProdutoML(repo *Repository, client *MLClient) *BuscadorProdutoML {
	return &BuscadorProdutoML{repo: repo, client: client}
}

func (b *BuscadorProdutoML) BuscarProdutoCanal(ctx context.Context, tenantID, itemID string) (*ia.ProdutoContexto, error) {
	if b.repo == nil || b.client == nil {
		return nil, errors.New("buscador Mercado Livre não configurado")
	}
	ctxTenant := tenant.ContextoComTenantID(ctx, tenantID)
	cx, err := b.repo.BuscarConexao(ctxTenant, ProvedorMercadoLivre)
	if err != nil {
		return nil, fmt.Errorf("conexão Mercado Livre não encontrada para o tenant: %w", err)
	}
	chave, err := crypto.ChaveCriptografiaAtiva()
	if err != nil {
		return nil, err
	}
	accessToken, err := crypto.DecryptToken(cx.AccessTokenEnc, chave)
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(b.client.BaseURL, "/")
	httpClient := b.client.client()

	// 1. GET /items/{item_id}
	reqItem, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/items/"+url.PathEscape(itemID), nil)
	if err != nil {
		return nil, err
	}
	reqItem.Header.Set("Authorization", "Bearer "+accessToken)
	respItem, err := httpClient.Do(reqItem)
	if err != nil {
		return nil, err
	}
	defer respItem.Body.Close()
	bodyItem, err := io.ReadAll(io.LimitReader(respItem.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if respItem.StatusCode < 200 || respItem.StatusCode >= 300 {
		return nil, fmt.Errorf("erro ao buscar item ML (status %d)", respItem.StatusCode)
	}

	var parsed struct {
		ID                string      `json:"id"`
		Title             string      `json:"title"`
		Price             json.Number `json:"price"`
		AvailableQuantity int         `json:"available_quantity"`
		Status            string      `json:"status"`
		Condition         string      `json:"condition"`
		Warranty          string      `json:"warranty"`
		Attributes        []struct {
			Name      string `json:"name"`
			ValueName string `json:"value_name"`
		} `json:"attributes"`
		Variations []struct {
			AvailableQuantity    int    `json:"available_quantity"`
			SellerCustomField    string `json:"seller_custom_field"`
			AttributeCombinations []struct {
				Name      string `json:"name"`
				ValueName string `json:"value_name"`
			} `json:"attribute_combinations"`
		} `json:"variations"`
	}
	dec := json.NewDecoder(bytes.NewReader(bodyItem))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}

	precoCentavos, _ := parseValorParaCentavos(parsed.Price.String())

	atributos := make([]ia.AtributoProduto, 0, len(parsed.Attributes))
	for _, a := range parsed.Attributes {
		if strings.TrimSpace(a.Name) != "" && strings.TrimSpace(a.ValueName) != "" {
			atributos = append(atributos, ia.AtributoProduto{
				Nome:  strings.TrimSpace(a.Name),
				Valor: strings.TrimSpace(a.ValueName),
			})
		}
	}

	variacoes := make([]ia.VariacaoProduto, 0, len(parsed.Variations))
	for _, v := range parsed.Variations {
		var partes []string
		for _, ac := range v.AttributeCombinations {
			if strings.TrimSpace(ac.ValueName) != "" {
				partes = append(partes, strings.TrimSpace(ac.Name)+": "+strings.TrimSpace(ac.ValueName))
			}
		}
		nome := strings.Join(partes, " / ")
		if nome == "" {
			nome = "Variação"
		}
		variacoes = append(variacoes, ia.VariacaoProduto{
			Nome:    nome,
			Estoque: v.AvailableQuantity,
			SKU:     strings.TrimSpace(v.SellerCustomField),
		})
	}

	// 2. GET /items/{item_id}/description (melhor esforço)
	descricao := ""
	reqDesc, errDesc := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/items/"+url.PathEscape(itemID)+"/description", nil)
	if errDesc == nil {
		reqDesc.Header.Set("Authorization", "Bearer "+accessToken)
		if respDesc, errDo := httpClient.Do(reqDesc); errDo == nil {
			defer respDesc.Body.Close()
			if respDesc.StatusCode >= 200 && respDesc.StatusCode < 300 {
				if bDesc, errRead := io.ReadAll(io.LimitReader(respDesc.Body, 1<<20)); errRead == nil {
					var descObj struct {
						PlainText string `json:"plain_text"`
					}
					if json.Unmarshal(bDesc, &descObj) == nil {
						descricao = strings.TrimSpace(descObj.PlainText)
					}
				}
			}
		}
	}

	return &ia.ProdutoContexto{
		Canal:         "mercadolivre",
		ItemID:        strings.TrimSpace(parsed.ID),
		Titulo:        strings.TrimSpace(parsed.Title),
		PrecoCentavos: precoCentavos,
		Estoque:       parsed.AvailableQuantity,
		Status:        strings.TrimSpace(parsed.Status),
		Condicao:      strings.TrimSpace(parsed.Condition),
		Garantia:      strings.TrimSpace(parsed.Warranty),
		Descricao:     descricao,
		Atributos:     atributos,
		Variacoes:     variacoes,
	}, nil
}

// BuscadorProdutoShopee busca ficha técnica ao vivo na Shopee (v2.product.get_item_base_info + get_model_list quando has_model == true).
type BuscadorProdutoShopee struct {
	repo   *Repository
	client *ShopeeClient
}

func NovoBuscadorProdutoShopee(repo *Repository, client *ShopeeClient) *BuscadorProdutoShopee {
	return &BuscadorProdutoShopee{repo: repo, client: client}
}

func (b *BuscadorProdutoShopee) assinarShopeeShopAPI(path string, ts int64, accessToken, shopID string) string {
	base := fmt.Sprintf("%s%s%d%s%s", b.client.PartnerID, path, ts, accessToken, shopID)
	mac := hmac.New(sha256.New, []byte(b.client.PartnerKey))
	mac.Write([]byte(base))
	return hex.EncodeToString(mac.Sum(nil))
}

func (b *BuscadorProdutoShopee) BuscarProdutoCanal(ctx context.Context, tenantID, itemID string) (*ia.ProdutoContexto, error) {
	if b.repo == nil || b.client == nil {
		return nil, errors.New("buscador Shopee não configurado")
	}
	ctxTenant := tenant.ContextoComTenantID(ctx, tenantID)
	cx, err := b.repo.BuscarConexao(ctxTenant, ProvedorShopee)
	if err != nil {
		return nil, fmt.Errorf("conexão Shopee não encontrada para o tenant: %w", err)
	}
	chave, err := crypto.ChaveCriptografiaAtiva()
	if err != nil {
		return nil, err
	}
	accessToken, err := crypto.DecryptToken(cx.AccessTokenEnc, chave)
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(b.client.BaseURL, "/")
	httpClient := b.client.client()
	ts := time.Now().UTC().Unix()

	// 1. /api/v2/product/get_item_base_info
	pathInfo := "/api/v2/product/get_item_base_info"
	signInfo := b.assinarShopeeShopAPI(pathInfo, ts, accessToken, cx.SellerID)
	params := url.Values{}
	params.Set("partner_id", b.client.PartnerID)
	params.Set("timestamp", strconv.FormatInt(ts, 10))
	params.Set("access_token", accessToken)
	params.Set("shop_id", cx.SellerID)
	params.Set("sign", signInfo)
	params.Set("item_id_list", itemID)

	reqInfo, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+pathInfo+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	respInfo, err := httpClient.Do(reqInfo)
	if err != nil {
		return nil, err
	}
	defer respInfo.Body.Close()
	bodyInfo, err := io.ReadAll(io.LimitReader(respInfo.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if respInfo.StatusCode < 200 || respInfo.StatusCode >= 300 {
		return nil, fmt.Errorf("erro ao buscar item Shopee (status %d)", respInfo.StatusCode)
	}

	var parsed struct {
		Response struct {
			ItemList []struct {
				ItemID      json.Number `json:"item_id"`
				ItemName    string      `json:"item_name"`
				Description string      `json:"description"`
				ItemStatus  string      `json:"item_status"`
				Condition   string      `json:"condition"`
				HasModel    bool        `json:"has_model"`
				PriceInfo   []struct {
					CurrentPrice json.Number `json:"current_price"`
				} `json:"price_info"`
				StockInfoV2 struct {
					SummaryInfo struct {
						TotalAvailableStock int `json:"total_available_stock"`
					} `json:"summary_info"`
				} `json:"stock_info_v2"`
				AttributeList []struct {
					OriginalAttributeName string `json:"original_attribute_name"`
					AttributeValueList    []struct {
						OriginalValueName string `json:"original_value_name"`
					} `json:"attribute_value_list"`
				} `json:"attribute_list"`
			} `json:"item_list"`
		} `json:"response"`
	}
	dec := json.NewDecoder(bytes.NewReader(bodyInfo))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Response.ItemList) == 0 {
		return nil, errors.New("item Shopee não encontrado")
	}

	it := parsed.Response.ItemList[0]
	var precoCentavos int64
	if len(it.PriceInfo) > 0 {
		precoCentavos, _ = parseValorParaCentavos(it.PriceInfo[0].CurrentPrice.String())
	}

	atributos := make([]ia.AtributoProduto, 0, len(it.AttributeList))
	for _, a := range it.AttributeList {
		var vals []string
		for _, v := range a.AttributeValueList {
			if strings.TrimSpace(v.OriginalValueName) != "" {
				vals = append(vals, strings.TrimSpace(v.OriginalValueName))
			}
		}
		if strings.TrimSpace(a.OriginalAttributeName) != "" && len(vals) > 0 {
			atributos = append(atributos, ia.AtributoProduto{
				Nome:  strings.TrimSpace(a.OriginalAttributeName),
				Valor: strings.Join(vals, ", "),
			})
		}
	}

	var variacoes []ia.VariacaoProduto
	estoqueTotal := it.StockInfoV2.SummaryInfo.TotalAvailableStock

	// 2. Quando has_model == true, busca /api/v2/product/get_model_list
	if it.HasModel {
		pathModel := "/api/v2/product/get_model_list"
		signModel := b.assinarShopeeShopAPI(pathModel, ts, accessToken, cx.SellerID)
		pMod := url.Values{}
		pMod.Set("partner_id", b.client.PartnerID)
		pMod.Set("timestamp", strconv.FormatInt(ts, 10))
		pMod.Set("access_token", accessToken)
		pMod.Set("shop_id", cx.SellerID)
		pMod.Set("sign", signModel)
		pMod.Set("item_id", itemID)

		if reqMod, errMod := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+pathModel+"?"+pMod.Encode(), nil); errMod == nil {
			if respMod, errDo := httpClient.Do(reqMod); errDo == nil {
				defer respMod.Body.Close()
				if respMod.StatusCode >= 200 && respMod.StatusCode < 300 {
					if bMod, errRead := io.ReadAll(io.LimitReader(respMod.Body, 2<<20)); errRead == nil {
						var modParsed struct {
							Response struct {
								Model []struct {
									ModelName   string `json:"model_name"`
									ModelSKU    string `json:"model_sku"`
									StockInfoV2 struct {
										SummaryInfo struct {
											TotalAvailableStock int `json:"total_available_stock"`
										} `json:"summary_info"`
									} `json:"stock_info_v2"`
								} `json:"model"`
							} `json:"response"`
						}
						if json.Unmarshal(bMod, &modParsed) == nil {
							somaEstoque := 0
							for _, m := range modParsed.Response.Model {
								est := m.StockInfoV2.SummaryInfo.TotalAvailableStock
								somaEstoque += est
								variacoes = append(variacoes, ia.VariacaoProduto{
									Nome:    strings.TrimSpace(m.ModelName),
									Estoque: est,
									SKU:     strings.TrimSpace(m.ModelSKU),
								})
							}
							if estoqueTotal == 0 && somaEstoque > 0 {
								estoqueTotal = somaEstoque
							}
						}
					}
				}
			}
		}
	}

	return &ia.ProdutoContexto{
		Canal:         "shopee",
		ItemID:        strings.TrimSpace(it.ItemID.String()),
		Titulo:        strings.TrimSpace(it.ItemName),
		PrecoCentavos: precoCentavos,
		Estoque:       estoqueTotal,
		Status:        strings.TrimSpace(it.ItemStatus),
		Condicao:      strings.TrimSpace(it.Condition),
		Descricao:     strings.TrimSpace(it.Description),
		Atributos:     atributos,
		Variacoes:     variacoes,
	}, nil
}
