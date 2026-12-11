package ia

import (
	"regexp"
	"strings"
)

var (
	// 1. Links e domínios (http/https/www/encurtadores/domínios soltos)
	reURLCompleta = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s,;)]+`)
	reEncurtador  = regexp.MustCompile(`(?i)\b(?:wa\.me|bit\.ly|t\.me|tinyurl\.com|linktr\.ee)/[^\s,;)]*`)
	reDominio     = regexp.MustCompile(`(?i)\b[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.(?:com\.br|com|net|org|shop|store|io|app|br)\b(?:/[^\s,;)]*)?`)

	// 2. Telefones brasileiros (com ou sem máscara/DDD). Evita falsos positivos em códigos técnicos curtos, dimensões (30x40cm) ou voltagem (110v/220v).
	// Padrões cobertos:
	//   - +55 (11) 99999-9999 / (11) 99999-9999 / (11) 3333-4444
	//   - 11 98888 7777 / 11-98888-7777 / 11.98888.7777
	//   - 11999998888 (11 dígitos começando com DDD 11-99 e 9)
	//   - 99999-8888 / 99999 8888 (celular 9 dígitos com separador)
	reTelefoneComDDD   = regexp.MustCompile(`(?:\+?55[\s.-]?)?\(?[1-9][0-9]\)?[\s.-]?9?[0-9]{4}[\s.-][0-9]{4}\b`)
	reCelular11Digitos = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])([1-9][0-9]9[0-9]{8})(?:$|[^0-9A-Za-z_-])`)
	reCelular9ComSep   = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])(9[0-9]{4}[\s.-][0-9]{4})(?:$|[^0-9A-Za-z_-])`)

	// 3. E-mails e handles acompanhados de menção a redes sociais
	reEmail       = regexp.MustCompile(`(?i)\b[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}\b`)
	reSocialAt    = regexp.MustCompile(`(?i)\b(?:instagram|insta|whatsapp|whats|zap|tiktok|tik\s*tok|telegram|face|facebook)\b[^.!?\n]{0,40}@[a-z0-9._]{2,30}|@[a-z0-9._]{2,30}[^.!?\n]{0,40}\b(?:instagram|insta|whatsapp|whats|zap|tiktok|tik\s*tok|telegram)\b`)

	// 4. Convites explícitos para contato ou venda fora da plataforma
	reConviteExterno = regexp.MustCompile(`(?i)\b(?:chama(?:r)?\s+no\s+zap|no\s+whatsapp|pelo\s+whatsapp|meu\s+whatsapp|nosso\s+whatsapp|whatsapp|zap\s*zap|no\s+zap|por\s+fora|fora\s+da\s+plataforma|site\s+pr[oó]prio|nosso\s+site|no\s+instagram|meu\s+instagram|nosso\s+instagram|instagram|tiktok)\b`)

	reEspacosMultiplos = regexp.MustCompile(`[ \t]{2,}`)
)

func canalExigeComplianceMarketplace(canal string) bool {
	c := NormalizarCanalAtendimento(canal)
	return c == "mercadolivre" || c == "shopee"
}

// SanitizarComplianceMarketplace aplica guardrails determinísticos pós-LLM para Mercado Livre e Shopee.
func SanitizarComplianceMarketplace(canal, texto string) ResultadoCompliance {
	limpo := strings.TrimSpace(texto)
	if limpo == "" || !canalExigeComplianceMarketplace(canal) {
		return ResultadoCompliance{
			TextoFinal:         limpo,
			ComplianceAjustado: false,
		}
	}

	motivosMap := make(map[string]bool)
	var motivos []string
	addMotivo := func(m string) {
		if !motivosMap[m] {
			motivosMap[m] = true
			motivos = append(motivos, m)
		}
	}

	atual := limpo

	// 1. E-mails (antes de domínios soltos para classificar corretamente como e-mail)
	if reEmail.MatchString(atual) {
		atual = reEmail.ReplaceAllString(atual, "[contato removido]")
		addMotivo("e-mail removido")
	}

	// 2. Links e domínios
	if reURLCompleta.MatchString(atual) || reEncurtador.MatchString(atual) || reDominio.MatchString(atual) {
		atual = reURLCompleta.ReplaceAllString(atual, "[link removido]")
		atual = reEncurtador.ReplaceAllString(atual, "[link removido]")
		atual = reDominio.ReplaceAllString(atual, "[link removido]")
		addMotivo("link ou domínio externo removido")
	}

	// 3. Telefones brasileiros (com/sem DDD e máscara)
	telEncontrado := false
	if reTelefoneComDDD.MatchString(atual) {
		atual = reTelefoneComDDD.ReplaceAllString(atual, "[telefone removido]")
		telEncontrado = true
	}
	if reCelular11Digitos.MatchString(atual) {
		atual = reCelular11Digitos.ReplaceAllStringFunc(atual, func(m string) string {
			sub := reCelular11Digitos.FindStringSubmatch(m)
			if len(sub) < 2 {
				return m
			}
			return strings.Replace(m, sub[1], "[telefone removido]", 1)
		})
		telEncontrado = true
	}
	if reCelular9ComSep.MatchString(atual) {
		atual = reCelular9ComSep.ReplaceAllStringFunc(atual, func(m string) string {
			sub := reCelular9ComSep.FindStringSubmatch(m)
			if len(sub) < 2 {
				return m
			}
			return strings.Replace(m, sub[1], "[telefone removido]", 1)
		})
		telEncontrado = true
	}
	if telEncontrado {
		addMotivo("telefone removido")
	}

	// 4. Redes sociais com @handle
	if reSocialAt.MatchString(atual) {
		atual = reSocialAt.ReplaceAllString(atual, "[contato externo removido]")
		addMotivo("menção a rede social removida")
	}

	// 5. Convite para venda/contato externo
	if reConviteExterno.MatchString(atual) {
		atual = reConviteExterno.ReplaceAllString(atual, "[canal externo removido]")
		addMotivo("convite para contato externo removido")
	}

	atual = strings.TrimSpace(reEspacosMultiplos.ReplaceAllString(atual, " "))

	return ResultadoCompliance{
		TextoFinal:         atual,
		ComplianceAjustado: len(motivos) > 0,
		Motivos:            motivos,
	}
}
