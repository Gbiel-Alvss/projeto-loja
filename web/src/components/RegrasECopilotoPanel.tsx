import { useCallback, useEffect, useState } from 'react'
import {
  AlertTriangle,
  Check,
  Copy,
  Package,
  Save,
  SlidersHorizontal,
  Sparkles,
} from 'lucide-react'
import {
  ApiError,
  RegrasLoja,
  ResultadoAtendimento,
  aprovarCopilotoResposta,
  formatarCentavos,
  gerarCopilotoResposta,
  obterRegrasLoja,
  salvarRegrasLoja,
} from '../api'

interface Props {
  apiKey: string
}

const REGRAS_INICIAIS: RegrasLoja = {
  prazo_postagem: '',
  emite_nota_fiscal: '',
  horario_atendimento: '',
  garantia_loja: '',
  retirada_local: '',
  tom_de_voz: 'direto, educado e objetivo',
  observacoes_extras: '',
}

export function RegrasECopilotoPanel({ apiKey }: Props) {
  // Regras da Loja
  const [regras, setRegras] = useState<RegrasLoja>(REGRAS_INICIAIS)
  const [carregandoRegras, setCarregandoRegras] = useState(false)
  const [salvandoRegras, setSalvandoRegras] = useState(false)
  const [avisoRegras, setAvisoRegras] = useState('')
  const [erroRegras, setErroRegras] = useState('')

  // Copiloto Multi-Canal
  const [canal, setCanal] = useState<'shopee' | 'mercadolivre' | 'loja_propria'>('shopee')
  const [itemID, setItemID] = useState('')
  const [pergunta, setPergunta] = useState('')
  const [gerando, setGerando] = useState(false)
  const [erroCopiloto, setErroCopiloto] = useState('')
  const [avisoCopiloto, setAvisoCopiloto] = useState('')
  const [resultado, setResultado] = useState<ResultadoAtendimento | null>(null)
  const [respostaEditavel, setRespostaEditavel] = useState('')
  const [aprovando, setAprovando] = useState(false)
  const [copiado, setCopiado] = useState(false)

  const carregarRegras = useCallback(async () => {
    if (!apiKey) return
    setCarregandoRegras(true)
    setErroRegras('')
    try {
      const data = await obterRegrasLoja(apiKey)
      setRegras({
        ...REGRAS_INICIAIS,
        ...data,
        tom_de_voz: data.tom_de_voz || REGRAS_INICIAIS.tom_de_voz,
      })
    } catch (e) {
      setErroRegras(e instanceof ApiError ? e.message : 'Não foi possível carregar as regras da loja.')
    } finally {
      setCarregandoRegras(false)
    }
  }, [apiKey])

  useEffect(() => {
    void carregarRegras()
  }, [carregarRegras])

  const handleSalvarRegras = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!apiKey) return
    setSalvandoRegras(true)
    setErroRegras('')
    setAvisoRegras('')
    try {
      const salva = await salvarRegrasLoja(apiKey, regras)
      setRegras(salva)
      setAvisoRegras('Regras salvas com sucesso. A IA já passa a usá-las nas próximas respostas.')
    } catch (err) {
      setErroRegras(err instanceof ApiError ? err.message : 'Falha ao salvar regras da loja.')
    } finally {
      setSalvandoRegras(false)
    }
  }

  const handleGerarResposta = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!apiKey || !pergunta.trim()) return
    setGerando(true)
    setErroCopiloto('')
    setAvisoCopiloto('')
    setCopiado(false)
    try {
      const res = await gerarCopilotoResposta(apiKey, {
        canal,
        item_id: itemID.trim() || undefined,
        pergunta: pergunta.trim(),
      })
      setResultado(res)
      setRespostaEditavel(res.resposta_sugerida)
    } catch (err) {
      setErroCopiloto(err instanceof ApiError ? err.message : 'Não foi possível gerar a sugestão no momento.')
    } finally {
      setGerando(false)
    }
  }

  const handleCopiarEEnsinar = async () => {
    const textoFinal = respostaEditavel.trim()
    if (!apiKey || !textoFinal || !pergunta.trim()) return
    setAprovando(true)
    setErroCopiloto('')
    setAvisoCopiloto('')
    try {
      try {
        await navigator.clipboard.writeText(textoFinal)
        setCopiado(true)
        setTimeout(() => setCopiado(false), 2500)
      } catch {
        // clipboard opcional
      }
      await aprovarCopilotoResposta(apiKey, {
        canal,
        item_id: itemID.trim() || undefined,
        pergunta: pergunta.trim(),
        resposta: textoFinal,
      })
      setAvisoCopiloto('Resposta copiada e enviada para o autoaprendizado da IA.')
    } catch (err) {
      setErroCopiloto(err instanceof ApiError ? err.message : 'Falha ao registrar resposta no autoaprendizado.')
    } finally {
      setAprovando(false)
    }
  }

  const classeBadgeConfianca = (c?: string) => {
    if (c === 'alta') return 'dp-badge-ok'
    if (c === 'baixa') return 'dp-badge-warn'
    return 'dp-badge-accent'
  }

  return (
    <div className="space-y-6">
      {/* Card 1: Regras da IA */}
      <form onSubmit={handleSalvarRegras} className="dp-card space-y-5 p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <SlidersHorizontal className="h-4 w-4 text-[#9896FF]" strokeWidth={1.6} />
              <h2 className="text-base font-semibold text-[#FAFAFA]">Regras da IA</h2>
            </div>
            <p className="mt-1 text-xs leading-relaxed text-[#A1A1AA]">
              A ficha técnica dos produtos é puxada automaticamente pelo anúncio. Preencha aqui apenas as regras gerais
              da sua operação uma única vez.
            </p>
          </div>
          <button
            type="submit"
            disabled={salvandoRegras || carregandoRegras}
            className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
          >
            <Save className="h-3.5 w-3.5" strokeWidth={1.6} />
            {salvandoRegras ? 'Salvando...' : 'Salvar Regras'}
          </button>
        </div>

        {erroRegras && <div className="dp-badge-err rounded-xl px-4 py-2.5 text-xs">{erroRegras}</div>}
        {avisoRegras && <div className="dp-badge-ok rounded-xl px-4 py-2.5 text-xs">{avisoRegras}</div>}

        <div className="grid gap-4 md:grid-cols-2">
          <label className="block text-xs font-medium text-[#A1A1AA]">
            Prazo de postagem
            <input
              value={regras.prazo_postagem}
              onChange={(e) => setRegras((p) => ({ ...p, prazo_postagem: e.target.value }))}
              maxLength={300}
              placeholder="Ex: Postamos em até 24h úteis após confirmação do pagamento"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <label className="block text-xs font-medium text-[#A1A1AA]">
            Nota Fiscal
            <input
              value={regras.emite_nota_fiscal}
              onChange={(e) => setRegras((p) => ({ ...p, emite_nota_fiscal: e.target.value }))}
              maxLength={300}
              placeholder="Ex: Sim, emitimos NF-e para CPF e CNPJ"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <label className="block text-xs font-medium text-[#A1A1AA]">
            Horário de atendimento
            <input
              value={regras.horario_atendimento}
              onChange={(e) => setRegras((p) => ({ ...p, horario_atendimento: e.target.value }))}
              maxLength={300}
              placeholder="Ex: Segunda a sexta, das 9h às 18h"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <label className="block text-xs font-medium text-[#A1A1AA]">
            Garantia da loja
            <input
              value={regras.garantia_loja}
              onChange={(e) => setRegras((p) => ({ ...p, garantia_loja: e.target.value }))}
              maxLength={300}
              placeholder="Ex: 90 dias contra defeitos de fabricação"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <label className="block text-xs font-medium text-[#A1A1AA]">
            Retirada local
            <input
              value={regras.retirada_local}
              onChange={(e) => setRegras((p) => ({ ...p, retirada_local: e.target.value }))}
              maxLength={300}
              placeholder="Ex: Apenas envio pelos correios/transportadora"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <label className="block text-xs font-medium text-[#A1A1AA]">
            Tom de voz
            <input
              value={regras.tom_de_voz}
              onChange={(e) => setRegras((p) => ({ ...p, tom_de_voz: e.target.value }))}
              maxLength={300}
              placeholder="Ex: direto, educado e objetivo"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <label className="block text-xs font-medium text-[#A1A1AA] md:col-span-2">
            Observações extras
            <textarea
              rows={2}
              value={regras.observacoes_extras}
              onChange={(e) => setRegras((p) => ({ ...p, observacoes_extras: e.target.value }))}
              maxLength={2000}
              placeholder="Regras adicionais sobre brindes, embalagem, atacado ou restrições da loja..."
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>
        </div>
      </form>

      {/* Card 2: Copiloto de Respostas (Shopee, ML, Loja Própria) */}
      <section className="dp-card space-y-5 p-6">
        <div>
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-[#9896FF]" strokeWidth={1.6} />
            <h2 className="text-base font-semibold text-[#FAFAFA]">Copiloto de Respostas</h2>
          </div>
          <p className="mt-1 text-xs leading-relaxed text-[#A1A1AA]">
            Cole a dúvida recebida na Shopee, Mercado Livre ou Loja Própria. A IA consulta a ficha técnica do anúncio,
            aplica suas regras e verifica compliance antes de sugerir a resposta.
          </p>
        </div>

        <form onSubmit={handleGerarResposta} className="space-y-4">
          <div className="grid gap-3 md:grid-cols-3">
            <label className="block text-xs font-medium text-[#A1A1AA]">
              Canal
              <select
                value={canal}
                onChange={(e) => setCanal(e.target.value as 'shopee' | 'mercadolivre' | 'loja_propria')}
                className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
              >
                <option value="shopee">Shopee</option>
                <option value="mercadolivre">Mercado Livre</option>
                <option value="loja_propria">Loja Própria</option>
              </select>
            </label>

            <label className="block text-xs font-medium text-[#A1A1AA] md:col-span-2">
              Código do Anúncio (item_id){' '}
              <span className="font-normal text-[#71717A]">
                {canal === 'loja_propria' ? '(opcional)' : '(para buscar ficha técnica ao vivo)'}
              </span>
              <input
                value={itemID}
                onChange={(e) => setItemID(e.target.value)}
                maxLength={128}
                placeholder={canal === 'shopee' ? 'Ex: 22984512345' : 'Ex: MLB1234567890'}
                className="dp-input mt-1.5 w-full px-3.5 py-2 font-mono text-sm"
              />
            </label>
          </div>

          <label className="block text-xs font-medium text-[#A1A1AA]">
            Dúvida do cliente
            <textarea
              rows={2}
              value={pergunta}
              onChange={(e) => setPergunta(e.target.value)}
              maxLength={1500}
              placeholder="Cole aqui a pergunta do comprador..."
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={gerando || !pergunta.trim()}
              className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
            >
              <Sparkles className="h-3.5 w-3.5" strokeWidth={1.6} />
              {gerando ? 'Gerando sugestão...' : 'Gerar resposta'}
            </button>
          </div>
        </form>

        {erroCopiloto && <div className="dp-badge-err rounded-xl px-4 py-2.5 text-xs">{erroCopiloto}</div>}
        {avisoCopiloto && <div className="dp-badge-ok rounded-xl px-4 py-2.5 text-xs">{avisoCopiloto}</div>}

        {resultado && (
          <div className="dp-panel space-y-3.5 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                {resultado.produto && (
                  <span className="inline-flex items-center gap-1.5 rounded-full border border-[#27272C] bg-[#131316] px-3 py-1 text-xs text-[#FAFAFA]">
                    <Package className="h-3.5 w-3.5 text-[#9896FF]" strokeWidth={1.6} />
                    <span className="max-w-[260px] truncate font-medium">{resultado.produto.titulo}</span>
                    {resultado.produto.preco_centavos > 0 && (
                      <span className="font-mono text-[#34D399] tabular-nums">
                        {formatarCentavos(resultado.produto.preco_centavos)}
                      </span>
                    )}
                    <span className="text-[#71717A] tabular-nums">Est.: {resultado.produto.estoque}</span>
                  </span>
                )}
              </div>

              <div className="flex items-center gap-2">
                <span className={`${classeBadgeConfianca(resultado.confianca)} px-2.5 py-0.5 text-[11px] font-medium`}>
                  Confiança: {resultado.confianca}
                </span>
                {resultado.exemplos_usados > 0 && (
                  <span className="dp-badge-neutral px-2.5 py-0.5 text-[11px]">
                    {resultado.exemplos_usados} exemplo(s) aprendido(s)
                  </span>
                )}
              </div>
            </div>

            {resultado.aviso && (
              <p className="text-xs text-[#A1A1AA]">{resultado.aviso}</p>
            )}

            {resultado.compliance_ajustado && (
              <div className="dp-badge-warn flex items-start gap-2 rounded-xl px-3.5 py-2.5 text-xs">
                <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" strokeWidth={1.7} />
                <div>
                  <span className="font-semibold">Guardrail de compliance atuou:</span>{' '}
                  {(resultado.compliance_motivos ?? []).join(', ')}. Revise antes de enviar ao comprador.
                </div>
              </div>
            )}

            <textarea
              rows={3}
              value={respostaEditavel}
              onChange={(e) => setRespostaEditavel(e.target.value)}
              maxLength={2000}
              className="dp-input w-full p-3 text-sm"
            />

            <div className="flex justify-end">
              <button
                type="button"
                disabled={aprovando || !respostaEditavel.trim()}
                onClick={() => void handleCopiarEEnsinar()}
                className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
              >
                {copiado ? (
                  <Check className="h-3.5 w-3.5" strokeWidth={1.8} />
                ) : (
                  <Copy className="h-3.5 w-3.5" strokeWidth={1.6} />
                )}
                {aprovando ? 'Salvando...' : copiado ? 'Copiado e aprendido!' : 'Copiar e ensinar IA'}
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
