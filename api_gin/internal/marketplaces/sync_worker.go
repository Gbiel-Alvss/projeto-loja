package marketplaces

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/tenant"
)

// SyncWorker reconcilia periodicamente pedidos recentes de conexões ativas (ML/Shopee)
// para recuperar qualquer webhook perdido durante quedas temporárias.
type SyncWorker struct {
	repo         *Repository
	ingestor     PedidoIngestor
	mlClient     *MLClient
	shopeeClient *ShopeeClient
	intervalo    time.Duration

	mu       sync.Mutex
	wg       sync.WaitGroup
	cancel   context.CancelFunc
	iniciado bool
}

func NovoSyncWorker(
	repo *Repository,
	ingestor PedidoIngestor,
	mlClient *MLClient,
	shopeeClient *ShopeeClient,
	intervalo time.Duration,
) *SyncWorker {
	return &SyncWorker{
		repo:         repo,
		ingestor:     ingestor,
		mlClient:     mlClient,
		shopeeClient: shopeeClient,
		intervalo:    intervalo,
	}
}

func (w *SyncWorker) obterTokenValido(ctx context.Context, cx MarketplaceConexao) (string, error) {
	chave, err := crypto.ChaveCriptografiaAtiva()
	if err != nil {
		return "", err
	}
	accessToken, err := crypto.DecryptToken(cx.AccessTokenEnc, chave)
	if err != nil {
		return "", err
	}
	if cx.ExpiresAt != nil && time.Now().UTC().After(cx.ExpiresAt.Add(-2*time.Minute)) && cx.RefreshTokenEnc != "" {
		refreshToken, decErr := crypto.DecryptToken(cx.RefreshTokenEnc, chave)
		if decErr == nil && refreshToken != "" {
			var novos OAuthTokens
			var refErr error
			if cx.Provedor == ProvedorMercadoLivre && w.mlClient != nil {
				novos, refErr = w.mlClient.RenovarToken(ctx, refreshToken)
			} else if cx.Provedor == ProvedorShopee && w.shopeeClient != nil {
				novos, refErr = w.shopeeClient.RenovarToken(ctx, refreshToken, cx.SellerID)
			}
			if refErr == nil && novos.AccessToken != "" {
				if encAcc, errAcc := crypto.EncryptToken(novos.AccessToken, chave); errAcc == nil {
					cx.AccessTokenEnc = encAcc
					if novos.RefreshToken != "" {
						if encRef, errRef := crypto.EncryptToken(novos.RefreshToken, chave); errRef == nil {
							cx.RefreshTokenEnc = encRef
						}
					}
					if novos.ExpiresInSec > 0 {
						exp := time.Now().UTC().Add(time.Duration(novos.ExpiresInSec) * time.Second)
						cx.ExpiresAt = &exp
					}
					_, _ = w.repo.SalvarConexao(ctx, cx)
					return novos.AccessToken, nil
				}
			}
		}
	}
	return accessToken, nil
}

func (w *SyncWorker) SincronizarTodasAtivas(ctx context.Context) error {
	if w == nil || w.repo == nil || w.ingestor == nil {
		return nil
	}
	conexoes, err := w.repo.ListarConexoesAtivas(ctx)
	if err != nil {
		return err
	}

	for _, cx := range conexoes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ctxTenant := tenant.ContextoComTenantID(ctx, cx.TenantID)
		token, err := w.obterTokenValido(ctxTenant, cx)
		if err != nil {
			slog.Warn("marketplace sync worker: falha ao obter token",
				"tenant_id", cx.TenantID,
				"provedor", cx.Provedor,
				"err", err,
			)
			continue
		}

		var pedidos []PedidoWebhookInput
		switch cx.Provedor {
		case ProvedorMercadoLivre:
			if w.mlClient != nil {
				pedidos, err = w.mlClient.ListarPedidosRecentes(ctxTenant, token, cx.SellerID)
			}
		case ProvedorShopee:
			if w.shopeeClient != nil {
				pedidos, err = w.shopeeClient.ListarPedidosRecentes(ctxTenant, token, cx.SellerID)
			}
		default:
			continue
		}
		if err != nil {
			slog.Warn("marketplace sync worker: falha ao listar pedidos recentes",
				"tenant_id", cx.TenantID,
				"provedor", cx.Provedor,
				"err", err,
			)
			continue
		}

		importados := 0
		for _, in := range pedidos {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			_, acao, errProc := w.ingestor.ProcessarPedidoMarketplace(ctxTenant, in)
			if errProc == nil && acao == "criado" {
				importados++
			}
		}
		if importados > 0 {
			slog.Info("marketplace sync worker: pedidos reconciliados",
				"tenant_id", cx.TenantID,
				"provedor", cx.Provedor,
				"importados", importados,
			)
		}
	}

	return nil
}

func (w *SyncWorker) Iniciar(ctx context.Context) {
	if w == nil || w.intervalo <= 0 {
		return
	}

	w.mu.Lock()
	if w.iniciado {
		w.mu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	workerCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.iniciado = true
	w.wg.Add(1)
	w.mu.Unlock()

	slog.Info("marketplace sync worker iniciado", "interval", w.intervalo.String())
	ticker := time.NewTicker(w.intervalo)
	go func() {
		defer w.wg.Done()
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				if err := w.SincronizarTodasAtivas(workerCtx); err != nil && workerCtx.Err() == nil {
					slog.Error("erro no ciclo do marketplace sync worker", "err", err)
				}
			}
		}
	}()
}

func (w *SyncWorker) Encerrar() {
	if w == nil {
		return
	}

	w.mu.Lock()
	if !w.iniciado {
		w.mu.Unlock()
		return
	}
	cancel := w.cancel
	w.cancel = nil
	w.iniciado = false
	w.mu.Unlock()

	slog.Info("encerrando marketplace sync worker")
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
	slog.Info("marketplace sync worker encerrado")
}
