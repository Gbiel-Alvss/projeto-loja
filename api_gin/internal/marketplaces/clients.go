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
	"os"
	"strconv"
	"strings"
	"time"

	"api_gin/internal/platform/config"
)

type MLClient struct {
	BaseURL      string
	AuthURL      string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	HTTPClient   *http.Client
}

func NovoMLClientDoAmbiente() *MLClient {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("ML_API_BASE_URL")), "/")
	if baseURL == "" {
		baseURL = config.DefaultMLAPIBaseURL
	}
	return &MLClient{
		BaseURL:      baseURL,
		AuthURL:      "https://auth.mercadolivre.com.br/authorization",
		ClientID:     strings.TrimSpace(os.Getenv("ML_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("ML_CLIENT_SECRET")),
		RedirectURI:  strings.TrimSpace(os.Getenv("ML_REDIRECT_URI")),
		HTTPClient:   &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *MLClient) client() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *MLClient) OAuthURL(state string) string {
	authURL := c.AuthURL
	if authURL == "" {
		authURL = "https://auth.mercadolivre.com.br/authorization"
	}
	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", c.ClientID)
	params.Set("redirect_uri", c.RedirectURI)
	params.Set("state", state)
	return authURL + "?" + params.Encode()
}

func (c *MLClient) TrocarCodigo(ctx context.Context, code string) (OAuthTokens, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", c.RedirectURI)
	return c.postOAuthToken(ctx, form)
}

func (c *MLClient) RenovarToken(ctx context.Context, refreshToken string) (OAuthTokens, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	form.Set("refresh_token", refreshToken)
	return c.postOAuthToken(ctx, form)
}

func (c *MLClient) postOAuthToken(ctx context.Context, form url.Values) (OAuthTokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthTokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.client().Do(req)
	if err != nil {
		return OAuthTokens{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return OAuthTokens{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return OAuthTokens{}, fmt.Errorf("erro OAuth Mercado Livre (status %d)", resp.StatusCode)
	}

	var parsed struct {
		AccessToken  string      `json:"access_token"`
		RefreshToken string      `json:"refresh_token"`
		UserID       json.Number `json:"user_id"`
		ExpiresIn    int64       `json:"expires_in"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return OAuthTokens{}, err
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return OAuthTokens{}, errors.New("access_token ausente na resposta do Mercado Livre")
	}
	return OAuthTokens{
		AccessToken:  parsed.AccessToken,
		RefreshToken: parsed.RefreshToken,
		SellerID:     strings.TrimSpace(parsed.UserID.String()),
		ExpiresInSec: parsed.ExpiresIn,
	}, nil
}

type mlOrderJSON struct {
	ID          json.Number `json:"id"`
	Status      string      `json:"status"`
	TotalAmount json.Number `json:"total_amount"`
	Buyer       struct {
		Nickname  string `json:"nickname"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"buyer"`
	OrderItems []struct {
		Quantity int `json:"quantity"`
		Item     struct {
			Title string `json:"title"`
		} `json:"item"`
	} `json:"order_items"`
}

func converterMLOrderParaInput(ord mlOrderJSON) (PedidoWebhookInput, error) {
	idStr := strings.TrimSpace(ord.ID.String())
	if idStr == "" {
		return PedidoWebhookInput{}, errors.New("pedido do Mercado Livre sem id")
	}
	centavos, err := parseValorParaCentavos(ord.TotalAmount.String())
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	cliente := strings.TrimSpace(ord.Buyer.FirstName + " " + ord.Buyer.LastName)
	if cliente == "" {
		cliente = strings.TrimSpace(ord.Buyer.Nickname)
	}
	if cliente == "" {
		cliente = "Cliente Mercado Livre"
	}
	produto := "Pedido ML #" + idStr
	qtd := 1
	if len(ord.OrderItems) > 0 {
		if t := strings.TrimSpace(ord.OrderItems[0].Item.Title); t != "" {
			produto = t
		}
		if ord.OrderItems[0].Quantity > 0 {
			qtd = ord.OrderItems[0].Quantity
		}
	}
	return PedidoWebhookInput{
		ExternalID:    "ml-" + idStr,
		Cliente:       cliente,
		Produto:       produto,
		Quantidade:    qtd,
		ValorCentavos: centavos,
		Status:        normalizarStatus(ord.Status),
		Provedor:      ProvedorMercadoLivre,
	}, nil
}

func (c *MLClient) BuscarPedido(ctx context.Context, accessToken, resource string) (PedidoWebhookInput, error) {
	path := strings.TrimSpace(resource)
	if !strings.HasPrefix(path, "/") {
		path = "/orders/" + path
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.client().Do(req)
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PedidoWebhookInput{}, fmt.Errorf("erro ao buscar pedido ML (status %d)", resp.StatusCode)
	}
	var ord mlOrderJSON
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&ord); err != nil {
		return PedidoWebhookInput{}, err
	}
	return converterMLOrderParaInput(ord)
}

func (c *MLClient) ListarPedidosRecentes(ctx context.Context, accessToken, sellerID string) ([]PedidoWebhookInput, error) {
	endpoint := fmt.Sprintf("%s/orders/search?seller=%s&sort=date_desc", strings.TrimRight(c.BaseURL, "/"), url.QueryEscape(sellerID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("erro ao listar pedidos ML (status %d)", resp.StatusCode)
	}
	var parsed struct {
		Results []mlOrderJSON `json:"results"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	inputs := make([]PedidoWebhookInput, 0, len(parsed.Results))
	for _, ord := range parsed.Results {
		if in, err := converterMLOrderParaInput(ord); err == nil {
			inputs = append(inputs, in)
		}
	}
	return inputs, nil
}

func (c *MLClient) BuscarPergunta(ctx context.Context, accessToken, resource string) (MLPerguntaAPI, error) {
	path := strings.TrimSpace(resource)
	if !strings.HasPrefix(path, "/") {
		path = "/questions/" + path
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
	if err != nil {
		return MLPerguntaAPI{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.client().Do(req)
	if err != nil {
		return MLPerguntaAPI{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return MLPerguntaAPI{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return MLPerguntaAPI{}, fmt.Errorf("erro ao buscar pergunta ML (status %d)", resp.StatusCode)
	}
	var parsed struct {
		ID     json.Number `json:"id"`
		ItemID string      `json:"item_id"`
		Text   string      `json:"text"`
		Status string      `json:"status"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return MLPerguntaAPI{}, err
	}
	return MLPerguntaAPI{
		ID:     strings.TrimSpace(parsed.ID.String()),
		ItemID: strings.TrimSpace(parsed.ItemID),
		Texto:  strings.TrimSpace(parsed.Text),
		Status: strings.TrimSpace(parsed.Status),
	}, nil
}

func (c *MLClient) ResponderPergunta(ctx context.Context, accessToken, questionID, texto string) error {
	qIDNum, err := strconv.ParseInt(strings.TrimSpace(questionID), 10, 64)
	var payload any
	if err == nil {
		payload = map[string]any{"question_id": qIDNum, "text": texto}
	} else {
		payload = map[string]any{"question_id": strings.TrimSpace(questionID), "text": texto}
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/answers", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("erro ao enviar resposta ao Mercado Livre (status %d)", resp.StatusCode)
	}
	return nil
}

type ShopeeClient struct {
	BaseURL     string
	PartnerID   string
	PartnerKey  string
	RedirectURI string
	HTTPClient  *http.Client
}

func NovoShopeeClientDoAmbiente() *ShopeeClient {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SHOPEE_API_BASE_URL")), "/")
	if baseURL == "" {
		baseURL = config.DefaultShopeeBaseURL
	}
	return &ShopeeClient{
		BaseURL:     baseURL,
		PartnerID:   strings.TrimSpace(os.Getenv("SHOPEE_PARTNER_ID")),
		PartnerKey:  strings.TrimSpace(os.Getenv("SHOPEE_PARTNER_KEY")),
		RedirectURI: strings.TrimSpace(os.Getenv("SHOPEE_REDIRECT_URI")),
		HTTPClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *ShopeeClient) client() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *ShopeeClient) assinarPath(path string, ts int64) string {
	base := fmt.Sprintf("%s%s%d", c.PartnerID, path, ts)
	mac := hmac.New(sha256.New, []byte(c.PartnerKey))
	mac.Write([]byte(base))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *ShopeeClient) OAuthURL(state string) string {
	path := "/api/v2/shop/auth_partner"
	ts := time.Now().UTC().Unix()
	sign := c.assinarPath(path, ts)
	params := url.Values{}
	params.Set("partner_id", c.PartnerID)
	params.Set("timestamp", strconv.FormatInt(ts, 10))
	params.Set("sign", sign)
	redirect := c.RedirectURI
	if redirect != "" {
		sep := "?"
		if strings.Contains(redirect, "?") {
			sep = "&"
		}
		redirect = redirect + sep + "state=" + url.QueryEscape(state)
	}
	params.Set("redirect", redirect)
	params.Set("state", state)
	return strings.TrimRight(c.BaseURL, "/") + path + "?" + params.Encode()
}

func (c *ShopeeClient) ValidarAssinaturaWebhook(rawBody []byte, assinaturaHeader, urlCompleta string) bool {
	if strings.TrimSpace(c.PartnerKey) == "" {
		return false
	}
	sigHex := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(assinaturaHeader)), "sha256=")
	sigRecebida, err := hex.DecodeString(sigHex)
	if err != nil || len(sigRecebida) == 0 {
		return false
	}

	macRaw := hmac.New(sha256.New, []byte(c.PartnerKey))
	macRaw.Write(rawBody)
	if hmac.Equal(sigRecebida, macRaw.Sum(nil)) {
		return true
	}

	if strings.TrimSpace(urlCompleta) != "" {
		macURL := hmac.New(sha256.New, []byte(c.PartnerKey))
		macURL.Write([]byte(urlCompleta))
		macURL.Write([]byte("|"))
		macURL.Write(rawBody)
		if hmac.Equal(sigRecebida, macURL.Sum(nil)) {
			return true
		}
	}
	return false
}

func (c *ShopeeClient) TrocarCodigo(ctx context.Context, code, shopID string) (OAuthTokens, error) {
	payload := map[string]any{
		"code":       code,
		"shop_id":    shopID,
		"partner_id": c.PartnerID,
	}
	return c.postToken(ctx, "/api/v2/auth/token/get", payload, shopID)
}

func (c *ShopeeClient) RenovarToken(ctx context.Context, refreshToken, shopID string) (OAuthTokens, error) {
	payload := map[string]any{
		"refresh_token": refreshToken,
		"shop_id":       shopID,
		"partner_id":    c.PartnerID,
	}
	return c.postToken(ctx, "/api/v2/auth/access_token/get", payload, shopID)
}

func (c *ShopeeClient) postToken(ctx context.Context, path string, payload map[string]any, fallbackShopID string) (OAuthTokens, error) {
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+path, bytes.NewReader(b))
	if err != nil {
		return OAuthTokens{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := c.client().Do(req)
	if err != nil {
		return OAuthTokens{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return OAuthTokens{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return OAuthTokens{}, fmt.Errorf("erro OAuth Shopee (status %d)", resp.StatusCode)
	}
	var parsed struct {
		AccessToken  string      `json:"access_token"`
		RefreshToken string      `json:"refresh_token"`
		ShopID       json.Number `json:"shop_id"`
		ExpireIn     int64       `json:"expire_in"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return OAuthTokens{}, err
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return OAuthTokens{}, errors.New("access_token ausente na resposta da Shopee")
	}
	sellerID := strings.TrimSpace(parsed.ShopID.String())
	if sellerID == "" {
		sellerID = strings.TrimSpace(fallbackShopID)
	}
	return OAuthTokens{
		AccessToken:  parsed.AccessToken,
		RefreshToken: parsed.RefreshToken,
		SellerID:     sellerID,
		ExpiresInSec: parsed.ExpireIn,
	}, nil
}

type shopeeOrderJSON struct {
	OrderSN       string      `json:"order_sn"`
	OrderStatus   string      `json:"order_status"`
	TotalAmount   json.Number `json:"total_amount"`
	BuyerUsername string      `json:"buyer_username"`
	ItemList      []struct {
		ItemName          string `json:"item_name"`
		ModelQuantityPurc int    `json:"model_quantity_purchased"`
	} `json:"item_list"`
}

func converterShopeeOrderParaInput(ord shopeeOrderJSON) (PedidoWebhookInput, error) {
	sn := strings.TrimSpace(ord.OrderSN)
	if sn == "" {
		return PedidoWebhookInput{}, errors.New("pedido da Shopee sem order_sn")
	}
	centavos, err := parseValorParaCentavos(ord.TotalAmount.String())
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	cliente := strings.TrimSpace(ord.BuyerUsername)
	if cliente == "" {
		cliente = "Cliente Shopee"
	}
	produto := "Pedido Shopee #" + sn
	qtd := 1
	if len(ord.ItemList) > 0 {
		if n := strings.TrimSpace(ord.ItemList[0].ItemName); n != "" {
			produto = n
		}
		if ord.ItemList[0].ModelQuantityPurc > 0 {
			qtd = ord.ItemList[0].ModelQuantityPurc
		}
	}
	statusNorm := normalizarStatus(ord.OrderStatus)
	switch strings.ToUpper(strings.TrimSpace(ord.OrderStatus)) {
	case "READY_TO_SHIP", "PROCESSED", "PAID":
		statusNorm = "CONFIRMADO"
	case "SHIPPED":
		statusNorm = "ENVIADO"
	case "COMPLETED":
		statusNorm = "ENTREGUE"
	case "CANCELLED", "IN_CANCEL":
		statusNorm = "CANCELADO"
	}
	return PedidoWebhookInput{
		ExternalID:    "shopee-" + sn,
		Cliente:       cliente,
		Produto:       produto,
		Quantidade:    qtd,
		ValorCentavos: centavos,
		Status:        statusNorm,
		Provedor:      ProvedorShopee,
	}, nil
}

func (c *ShopeeClient) BuscarPedido(ctx context.Context, accessToken, shopID, orderSN string) (PedidoWebhookInput, error) {
	endpoint := fmt.Sprintf("%s/api/v2/order/get_order_detail?order_sn_list=%s&shop_id=%s&access_token=%s",
		strings.TrimRight(c.BaseURL, "/"), url.QueryEscape(orderSN), url.QueryEscape(shopID), url.QueryEscape(accessToken))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return PedidoWebhookInput{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PedidoWebhookInput{}, fmt.Errorf("erro ao buscar pedido Shopee (status %d)", resp.StatusCode)
	}
	var parsed struct {
		Response struct {
			OrderList []shopeeOrderJSON `json:"order_list"`
		} `json:"response"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return PedidoWebhookInput{}, err
	}
	if len(parsed.Response.OrderList) == 0 {
		return PedidoWebhookInput{}, errors.New("pedido Shopee não encontrado no retorno da API")
	}
	return converterShopeeOrderParaInput(parsed.Response.OrderList[0])
}

func (c *ShopeeClient) ListarPedidosRecentes(ctx context.Context, accessToken, shopID string) ([]PedidoWebhookInput, error) {
	endpoint := fmt.Sprintf("%s/api/v2/order/get_order_list?shop_id=%s&access_token=%s",
		strings.TrimRight(c.BaseURL, "/"), url.QueryEscape(shopID), url.QueryEscape(accessToken))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("erro ao listar pedidos Shopee (status %d)", resp.StatusCode)
	}
	var parsed struct {
		Response struct {
			OrderList []struct {
				OrderSN string `json:"order_sn"`
			} `json:"order_list"`
		} `json:"response"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	var inputs []PedidoWebhookInput
	for _, item := range parsed.Response.OrderList {
		if strings.TrimSpace(item.OrderSN) == "" {
			continue
		}
		if ord, err := c.BuscarPedido(ctx, accessToken, shopID, item.OrderSN); err == nil {
			inputs = append(inputs, ord)
		}
	}
	return inputs, nil
}
