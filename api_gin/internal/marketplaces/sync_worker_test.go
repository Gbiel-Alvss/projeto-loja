package marketplaces

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/tenant"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type fakeIngestor struct {
	mu       sync.Mutex
	tenants  []string
	extIDs   []string
	notifica chan struct{}
}

func (f *fakeIngestor) ProcessarPedidoMarketplace(ctx context.Context, input PedidoWebhookInput) (any, string, error) {
	f.mu.Lock()
	f.tenants = append(f.tenants, tenant.TenantIDDoContexto(ctx))
	f.extIDs = append(f.extIDs, input.ExternalID)
	f.mu.Unlock()
	select {
	case f.notifica <- struct{}{}:
	default:
	}
	return nil, "criado", nil
}

func TestMarketplaceSyncWorker_DisparoPeriodicoEEncerramentoSemRace(t *testing.T) {
	chaveHex := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	t.Setenv("APP_ENCRYPTION_KEY", chaveHex)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("erro ao abrir sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	if err := db.AutoMigrate(&MarketplaceConexao{}); err != nil {
		t.Fatalf("erro ao migrar marketplace_conexoes: %v", err)
	}

	chaveBytes, _ := crypto.DecodificarChaveAES(chaveHex)
	tokEnc, err := crypto.EncryptToken("ml-token-sync", chaveBytes)
	if err != nil {
		t.Fatalf("EncryptToken falhou: %v", err)
	}

	repo := NovoRepository(db)
	ctxA := tenant.ContextoComTenantID(context.Background(), "tenant_sync")
	if _, err := repo.SalvarConexao(ctxA, MarketplaceConexao{
		TenantID:       "tenant_sync",
		Provedor:       ProvedorMercadoLivre,
		SellerID:       "777001",
		AccessTokenEnc: tokEnc,
		Ativo:          true,
	}); err != nil {
		t.Fatalf("erro ao salvar conexão: %v", err)
	}

	mlServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"id":991122,"status":"paid","total_amount":149.90,"buyer":{"nickname":"joao"},"order_items":[{"quantity":1,"item":{"title":"Teclado"}}] }]}`))
	}))
	defer mlServer.Close()

	mlClient := &MLClient{BaseURL: mlServer.URL, HTTPClient: mlServer.Client()}
	ingestor := &fakeIngestor{notifica: make(chan struct{}, 10)}

	worker := NovoSyncWorker(repo, ingestor, mlClient, nil, 25*time.Millisecond)
	worker.Iniciar(context.Background())

	select {
	case <-ingestor.notifica:
	case <-time.After(2 * time.Second):
		worker.Encerrar()
		t.Fatal("timeout aguardando sincronização periódica do MarketplaceSyncWorker")
	}

	// Encerramento idempotente e sem data race
	worker.Encerrar()
	worker.Encerrar()

	ingestor.mu.Lock()
	defer ingestor.mu.Unlock()
	if len(ingestor.extIDs) == 0 || ingestor.extIDs[0] != "ml-991122" || ingestor.tenants[0] != "tenant_sync" {
		t.Fatalf("ingestão inesperada: tenants=%v extIDs=%v", ingestor.tenants, ingestor.extIDs)
	}
}
