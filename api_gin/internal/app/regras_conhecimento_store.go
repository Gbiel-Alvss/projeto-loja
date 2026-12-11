package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"api_gin/internal/ia"
	"api_gin/internal/marketplaces"
	"api_gin/internal/platform/tenant"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const limiarSimilaridadeAprendida = 0.78

var (
	_ ia.RegrasLojaPort            = (*RegrasLojaStore)(nil)
	_ ia.ConhecimentoAprendidoPort = (*ConhecimentoAprendidoStore)(nil)
	_ marketplaces.SugestorPerguntaIA = (*SugestorMLAdapter)(nil)
)

type RegrasLojaModel struct {
	TenantID           string    `gorm:"primaryKey;type:text"`
	PrazoPostagem      string    `gorm:"type:text;not null;default:''"`
	EmiteNotaFiscal    string    `gorm:"type:text;not null;default:''"`
	HorarioAtendimento string    `gorm:"type:text;not null;default:''"`
	GarantiaLoja       string    `gorm:"type:text;not null;default:''"`
	RetiradaLocal      string    `gorm:"type:text;not null;default:''"`
	TomDeVoz           string    `gorm:"type:text;not null;default:'direto, educado e objetivo'"`
	ObservacoesExtras  string    `gorm:"type:text;not null;default:''"`
	AtualizadoEm       time.Time `gorm:"not null"`
}

func (RegrasLojaModel) TableName() string {
	return "regras_loja"
}

type RespostaAprendidaModel struct {
	ID           int64     `gorm:"primaryKey"`
	TenantID     string    `gorm:"size:64;not null;default:default;index:idx_respostas_aprendidas_tenant_canal_item"`
	Canal        string    `gorm:"size:32;not null;default:mercadolivre;index:idx_respostas_aprendidas_tenant_canal_item"`
	ItemID       string    `gorm:"size:128;not null;default:'';index:idx_respostas_aprendidas_tenant_canal_item"`
	Pergunta     string    `gorm:"type:text;not null"`
	Resposta     string    `gorm:"type:text;not null"`
	HashConteudo string    `gorm:"size:64;not null;uniqueIndex"`
	Embedding    []float64 `gorm:"serializer:json;type:text"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (RespostaAprendidaModel) TableName() string {
	return "respostas_aprendidas"
}

type RegrasLojaStore struct {
	db *gorm.DB
}

func NovoRegrasLojaStore(db *gorm.DB) *RegrasLojaStore {
	return &RegrasLojaStore{db: db}
}

func (s *RegrasLojaStore) ObterRegras(ctx context.Context, tenantID string) (*ia.RegrasLoja, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, tenant.ErrTenantObrigatorio
	}
	var m RegrasLojaModel
	err := s.db.WithContext(ctx).Where("tenant_id = ?", tenantID).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &ia.RegrasLoja{
				TenantID: tenantID,
				TomDeVoz: ia.TomDeVozPadrao,
			}, nil
		}
		return nil, err
	}
	tom := m.TomDeVoz
	if strings.TrimSpace(tom) == "" {
		tom = ia.TomDeVozPadrao
	}
	return &ia.RegrasLoja{
		TenantID:           m.TenantID,
		PrazoPostagem:      m.PrazoPostagem,
		EmiteNotaFiscal:    m.EmiteNotaFiscal,
		HorarioAtendimento: m.HorarioAtendimento,
		GarantiaLoja:       m.GarantiaLoja,
		RetiradaLocal:      m.RetiradaLocal,
		TomDeVoz:           tom,
		ObservacoesExtras:  m.ObservacoesExtras,
		AtualizadoEm:       m.AtualizadoEm,
	}, nil
}

func (s *RegrasLojaStore) SalvarRegras(ctx context.Context, tenantID string, regras ia.RegrasLoja) (*ia.RegrasLoja, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, tenant.ErrTenantObrigatorio
	}
	agora := time.Now().UTC()
	tom := strings.TrimSpace(regras.TomDeVoz)
	if tom == "" {
		tom = ia.TomDeVozPadrao
	}
	m := RegrasLojaModel{
		TenantID:           tenantID,
		PrazoPostagem:      regras.PrazoPostagem,
		EmiteNotaFiscal:    regras.EmiteNotaFiscal,
		HorarioAtendimento: regras.HorarioAtendimento,
		GarantiaLoja:       regras.GarantiaLoja,
		RetiradaLocal:      regras.RetiradaLocal,
		TomDeVoz:           tom,
		ObservacoesExtras:  regras.ObservacoesExtras,
		AtualizadoEm:       agora,
	}
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&m).Error; err != nil {
		return nil, err
	}
	return s.ObterRegras(ctx, tenantID)
}

type ConhecimentoAprendidoStore struct {
	db             *gorm.DB
	gerarEmbedding func(context.Context, string) ([]float64, error)
}

func NovoConhecimentoAprendidoStore(db *gorm.DB, gerarEmbedding func(context.Context, string) ([]float64, error)) *ConhecimentoAprendidoStore {
	return &ConhecimentoAprendidoStore{
		db:             db,
		gerarEmbedding: gerarEmbedding,
	}
}

func (s *ConhecimentoAprendidoStore) SetGerarEmbedding(fn func(context.Context, string) ([]float64, error)) {
	s.gerarEmbedding = fn
}

func normalizarPerguntaHash(p string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(p))), " ")
}

func calcularHashRespostaAprendida(tenantID, canal, itemID, pergunta string) string {
	base := fmt.Sprintf("%s:%s:%s:%s",
		strings.TrimSpace(tenantID),
		ia.NormalizarCanalAtendimento(canal),
		strings.TrimSpace(itemID),
		normalizarPerguntaHash(pergunta),
	)
	sum := sha256.Sum256([]byte(base))
	return hex.EncodeToString(sum[:])
}

func formatarVetorPgvector(vec []float64) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(fmt.Sprintf("%.6f", v))
	}
	sb.WriteByte(']')
	return sb.String()
}

func (s *ConhecimentoAprendidoStore) SalvarRespostaAprovada(ctx context.Context, tenantID, canal, itemID, pergunta, resposta string) error {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return tenant.ErrTenantObrigatorio
	}
	canal = ia.NormalizarCanalAtendimento(canal)
	itemID = strings.TrimSpace(itemID)
	pergunta = strings.TrimSpace(pergunta)
	resposta = strings.TrimSpace(resposta)
	if pergunta == "" || resposta == "" {
		return nil
	}

	var emb []float64
	if s.gerarEmbedding != nil {
		v, err := s.gerarEmbedding(ctx, pergunta)
		if err != nil {
			return err
		}
		emb = v
	}

	hash := calcularHashRespostaAprendida(tenantID, canal, itemID, pergunta)
	agora := time.Now().UTC()
	m := RespostaAprendidaModel{
		TenantID:     tenantID,
		Canal:        canal,
		ItemID:       itemID,
		Pergunta:     pergunta,
		Resposta:     resposta,
		HashConteudo: hash,
		Embedding:    emb,
		CreatedAt:    agora,
		UpdatedAt:    agora,
	}

	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "hash_conteudo"}},
		DoUpdates: clause.AssignmentColumns([]string{"resposta", "embedding", "updated_at"}),
	}).Create(&m).Error; err != nil {
		return err
	}

	// Em PostgreSQL com pgvector, popula também a coluna embedding_vec quando a dimensão for 3072.
	if s.db.Dialector.Name() == "postgres" && len(emb) == 3072 {
		_ = s.db.WithContext(ctx).Exec(
			"UPDATE respostas_aprendidas SET embedding_vec = ?::halfvec WHERE hash_conteudo = ?",
			formatarVetorPgvector(emb), hash,
		).Error
	}

	return nil
}

func (s *ConhecimentoAprendidoStore) BuscarSimilares(ctx context.Context, tenantID, canal, itemID, pergunta string, limite int) ([]ia.RespostaAprendida, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return nil, tenant.ErrTenantObrigatorio
	}
	if limite <= 0 {
		limite = 3
	}
	canal = ia.NormalizarCanalAtendimento(canal)
	itemID = strings.TrimSpace(itemID)

	var todos []RespostaAprendidaModel
	if err := s.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Order("updated_at DESC").
		Limit(200).
		Find(&todos).Error; err != nil {
		return nil, err
	}
	if len(todos) == 0 {
		return nil, nil
	}

	var vetorPergunta []float64
	if s.gerarEmbedding != nil {
		if v, err := s.gerarEmbedding(ctx, pergunta); err == nil && len(v) > 0 {
			vetorPergunta = v
		}
	}

	avaliar := func(m RespostaAprendidaModel) float64 {
		scoreVec := 0.0
		if len(vetorPergunta) > 0 && len(m.Embedding) == len(vetorPergunta) {
			scoreVec = ia.SimilaridadeCosseno(vetorPergunta, m.Embedding)
		}
		scoreLex := ia.CalcularScoreLexico(pergunta, m.Pergunta, "")
		if scoreVec > 0 && scoreLex > 0 {
			return 0.7*scoreVec + 0.3*scoreLex
		}
		if scoreVec > 0 {
			return scoreVec
		}
		return scoreLex
	}

	var doMesmoItem []ia.RespostaAprendida
	var geraisLoja []ia.RespostaAprendida

	for _, m := range todos {
		score := avaliar(m)
		if score < limiarSimilaridadeAprendida {
			continue
		}
		item := ia.RespostaAprendida{
			Canal:    m.Canal,
			ItemID:   m.ItemID,
			Pergunta: m.Pergunta,
			Resposta: m.Resposta,
			Score:    score,
		}
		if itemID != "" && m.Canal == canal && m.ItemID == itemID {
			doMesmoItem = append(doMesmoItem, item)
		} else {
			geraisLoja = append(geraisLoja, item)
		}
	}

	sort.Slice(doMesmoItem, func(i, j int) bool { return doMesmoItem[i].Score > doMesmoItem[j].Score })
	sort.Slice(geraisLoja, func(i, j int) bool { return geraisLoja[i].Score > geraisLoja[j].Score })

	resultado := make([]ia.RespostaAprendida, 0, limite)
	for _, it := range doMesmoItem {
		if len(resultado) >= limite {
			break
		}
		resultado = append(resultado, it)
	}
	if len(resultado) == 0 {
		maxGerais := 2
		if limite < maxGerais {
			maxGerais = limite
		}
		for _, g := range geraisLoja {
			if len(resultado) >= maxGerais {
				break
			}
			resultado = append(resultado, g)
		}
	}

	return resultado, nil
}

// SugestorMLAdapter conecta marketplaces.Handler ao serviço unificado GerarSugestaoAtendimento da IA.
type SugestorMLAdapter struct {
	agente *ia.AgenteIA
}

func (a *SugestorMLAdapter) SugerirAtendimentoML(ctx context.Context, itemID, pergunta string) marketplaces.SugestaoAtendimentoML {
	if a == nil || a.agente == nil {
		return marketplaces.SugestaoAtendimentoML{}
	}
	tenantID := tenant.TenantIDDoContexto(ctx)
	res, err := a.agente.GerarSugestaoAtendimento(ctx, tenantID, "mercadolivre", itemID, pergunta)
	if err != nil {
		return marketplaces.SugestaoAtendimentoML{}
	}
	var prodResumo string
	if res.Produto != nil {
		if b, err := json.Marshal(map[string]any{
			"titulo":         res.Produto.Titulo,
			"preco_centavos": res.Produto.PrecoCentavos,
			"estoque":        res.Produto.Estoque,
		}); err == nil {
			prodResumo = string(b)
		}
	}
	return marketplaces.SugestaoAtendimentoML{
		Texto:              res.RespostaSugerida,
		Confianca:          res.Confianca,
		ComplianceAjustado: res.ComplianceAjustado,
		ComplianceMotivos:  strings.Join(res.ComplianceMotivos, "; "),
		ProdutoResumo:      prodResumo,
	}
}

func (a *SugestorMLAdapter) RegistrarRespostaAprovadaML(tenantID, itemID, pergunta, resposta string) {
	if a == nil || a.agente == nil {
		return
	}
	a.agente.RegistrarRespostaAprovadaAsync(tenantID, "mercadolivre", itemID, pergunta, resposta)
}
