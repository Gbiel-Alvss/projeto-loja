package ia

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizarComplianceMarketplaceBloqueios(t *testing.T) {
	casos := []struct {
		nome         string
		canal        string
		entrada      string
		deveAjustar  bool
		motivoContem string
	}{
		{
			nome:         "bloqueia link https",
			canal:        "mercadolivre",
			entrada:      "Veja mais fotos em https://minhaloja.com.br/produto/123 agora.",
			deveAjustar:  true,
			motivoContem: "link",
		},
		{
			nome:         "bloqueia dominio sem protocolo",
			canal:        "shopee",
			entrada:      "Acesse www.minhaloja.com.br para ver o catalogo completo.",
			deveAjustar:  true,
			motivoContem: "link",
		},
		{
			nome:         "bloqueia telefone BR com mascara",
			canal:        "mercadolivre",
			entrada:      "Me chama no (11) 98765-4321 que fechamos desconto.",
			deveAjustar:  true,
			motivoContem: "telefone",
		},
		{
			nome:         "bloqueia telefone BR sem mascara",
			canal:        "shopee",
			entrada:      "Contato direto 11987654321 para negociar.",
			deveAjustar:  true,
			motivoContem: "telefone",
		},
		{
			nome:         "bloqueia telefone com DDI +55",
			canal:        "mercadolivre",
			entrada:      "Ligue em +55 21 99988-7766 para retirar.",
			deveAjustar:  true,
			motivoContem: "telefone",
		},
		{
			nome:         "bloqueia email",
			canal:        "mercadolivre",
			entrada:      "Envie o comprovante para vendas@minhaloja.com.br.",
			deveAjustar:  true,
			motivoContem: "e-mail",
		},
		{
			nome:         "bloqueia convite whatsapp e por fora",
			canal:        "shopee",
			entrada:      "Podemos combinar no WhatsApp e fazer por fora com desconto.",
			deveAjustar:  true,
			motivoContem: "contato externo",
		},
		{
			nome:         "bloqueia zap e instagram com arroba",
			canal:        "mercadolivre",
			entrada:      "Manda mensagem no zap ou no instagram @lojademo.",
			deveAjustar:  true,
			motivoContem: "rede social",
		},
		{
			nome:        "loja propria permite canais proprios sem bloqueio",
			canal:       "loja_propria",
			entrada:     "Fale conosco no WhatsApp (11) 98765-4321 ou em https://minhaloja.com.br.",
			deveAjustar: false,
		},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			res := SanitizarComplianceMarketplace(tc.canal, tc.entrada)
			if res.ComplianceAjustado != tc.deveAjustar {
				t.Fatalf("ComplianceAjustado = %v, esperado %v (motivos=%v, texto=%q)", res.ComplianceAjustado, tc.deveAjustar, res.Motivos, res.TextoFinal)
			}
			if tc.deveAjustar {
				if len(res.Motivos) == 0 {
					t.Fatalf("esperava motivos preenchidos quando ComplianceAjustado=true")
				}
				encontrou := false
				for _, m := range res.Motivos {
					if strings.Contains(strings.ToLower(m), tc.motivoContem) {
						encontrou = true
						break
					}
				}
				if !encontrou {
					t.Fatalf("motivos %v nao contem %q", res.Motivos, tc.motivoContem)
				}
				if strings.Contains(res.TextoFinal, "98765-4321") || strings.Contains(res.TextoFinal, "11987654321") ||
					strings.Contains(res.TextoFinal, "vendas@minhaloja.com.br") || strings.Contains(res.TextoFinal, "minhaloja.com.br") {
					t.Fatalf("dado proibido permaneceu no texto sanitizado: %q", res.TextoFinal)
				}
			} else if res.TextoFinal != tc.entrada {
				t.Fatalf("loja_propria nao deveria alterar texto: obtido %q", res.TextoFinal)
			}
		})
	}
}

func TestSanitizarComplianceMarketplaceZeroFalsosPositivosTecnicos(t *testing.T) {
	textosTecnicos := []string{
		"Este equipamento e bivolt 110v/220v e acompanha nota fiscal.",
		"As dimensoes da caixa sao 30x40cm com peso aproximado de 1.250g.",
		"Sim, e o modelo KB-9000-PRO (SKU 4589201) com switches mecanicos e garantia de 12 meses.",
		"Serve em pneus aro 15, medida 195/65 R15, envio em ate 24 horas uteis pela plataforma.",
		"A potencia nominal e 1500W, frequencia 60Hz, codigo interno 12345678.",
	}

	for _, canal := range []string{"mercadolivre", "shopee"} {
		for _, texto := range textosTecnicos {
			res := SanitizarComplianceMarketplace(canal, texto)
			if res.ComplianceAjustado {
				t.Fatalf("falso positivo em canal=%s para texto tecnico %q: motivos=%v, saida=%q", canal, texto, res.Motivos, res.TextoFinal)
			}
			if res.TextoFinal != texto {
				t.Fatalf("texto tecnico alterado indevidamente: obtido %q, esperado %q", res.TextoFinal, texto)
			}
		}
	}
}

func TestInternalIANaoImportaGormNemMarketplaces(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("erro ao ler diretorio internal/ia: %v", err)
	}

	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		fileAst, err := parser.ParseFile(fset, filepath.Clean(entry.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("erro ao parsear %s: %v", entry.Name(), err)
		}
		for _, imp := range fileAst.Imports {
			caminho := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(caminho, "gorm.io/gorm") {
				t.Fatalf("violacao arquitetural: %s importa %s", entry.Name(), caminho)
			}
			if strings.Contains(caminho, "internal/marketplaces") {
				t.Fatalf("violacao arquitetural: %s importa %s", entry.Name(), caminho)
			}
		}
	}
}
