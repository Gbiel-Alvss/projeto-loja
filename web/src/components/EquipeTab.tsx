import { useCallback, useEffect, useState } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import {
  ApiError,
  UsuarioEquipe,
  atualizarUsuarioEquipe,
  criarUsuarioEquipe,
  listarUsuariosEquipe,
} from '../api'

interface Props {
  apiKey: string
  usuarioAtualId?: number
  buscaRapida?: string
}

const LABELS_CARGO: Record<string, string> = {
  admin: 'Administrador',
  financeiro: 'Financeiro',
  marketing: 'Marketing',
}

export function EquipeTab({ apiKey, usuarioAtualId, buscaRapida = '' }: Props) {
  const [usuarios, setUsuarios] = useState<UsuarioEquipe[]>([])
  const [carregando, setCarregando] = useState(false)
  const [erro, setErro] = useState('')
  const [sucesso, setSucesso] = useState('')

  const [modalNovo, setModalNovo] = useState(false)
  const [nome, setNome] = useState('')
  const [email, setEmail] = useState('')
  const [senha, setSenha] = useState('')
  const [role, setRole] = useState('marketing')
  const [criando, setCriando] = useState(false)

  const carregar = useCallback(async () => {
    if (!apiKey) return
    setCarregando(true)
    setErro('')
    try {
      const lista = await listarUsuariosEquipe(apiKey)
      setUsuarios(lista)
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Não foi possível carregar a equipe.')
    } finally {
      setCarregando(false)
    }
  }, [apiKey])

  useEffect(() => {
    void carregar()
  }, [carregar])

  const criar = async (e: React.FormEvent) => {
    e.preventDefault()
    setErro('')
    setSucesso('')
    if (!nome.trim() || !email.trim() || senha.length < 8) {
      setErro('Preencha nome, e-mail válido e uma senha com no mínimo 8 caracteres.')
      return
    }
    setCriando(true)
    try {
      await criarUsuarioEquipe(apiKey, { nome: nome.trim(), email: email.trim(), senha, role })
      setNome('')
      setEmail('')
      setSenha('')
      setRole('marketing')
      setModalNovo(false)
      setSucesso('Usuário adicionado à equipe com sucesso.')
      await carregar()
    } catch (err) {
      setErro(err instanceof ApiError ? err.message : 'Não foi possível criar o usuário.')
    } finally {
      setCriando(false)
    }
  }

  const alternarAtivo = async (u: UsuarioEquipe) => {
    setErro('')
    setSucesso('')
    try {
      const atualizado = await atualizarUsuarioEquipe(apiKey, u.id, { ativo: !u.ativo })
      setUsuarios((prev) => prev.map((item) => (item.id === u.id ? atualizado : item)))
      setSucesso(`Usuário ${u.nome} ${atualizado.ativo ? 'ativado' : 'desativado'}.`)
    } catch (err) {
      setErro(err instanceof ApiError ? err.message : 'Não foi possível atualizar o usuário.')
    }
  }

  const filtro = buscaRapida.trim().toLowerCase()
  const filtrados = usuarios.filter(
    (u) => !filtro || u.nome.toLowerCase().includes(filtro) || u.email.toLowerCase().includes(filtro),
  )
  const ativos = usuarios.filter((u) => u.ativo).length

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="text-[28px] font-semibold leading-tight tracking-[-0.02em] text-[#FAFAFA]">Equipe</h1>
          <p className="mt-1 text-sm text-[#A1A1AA]">Gerencie os usuários da sua loja e o acesso por cargo.</p>
        </div>

        <div className="flex items-center gap-6">
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Membros</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">{usuarios.length}</p>
          </div>
          <div className="h-9 w-px bg-[#222228]" />
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Ativos</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#34D399] tabular-nums">{ativos}</p>
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <button
          type="button"
          onClick={() => void carregar()}
          className="dp-btn-ghost inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${carregando ? 'animate-spin' : ''}`} strokeWidth={1.6} />
          Atualizar
        </button>
        <button
          type="button"
          onClick={() => setModalNovo(true)}
          className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
        >
          <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
          Novo Usuário
        </button>
      </div>

      {erro && <div className="dp-badge-err rounded-2xl px-4 py-3 text-sm">{erro}</div>}
      {sucesso && <div className="dp-badge-ok rounded-2xl px-4 py-3 text-sm">{sucesso}</div>}

      <div className="dp-card overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-[#1F1F24]">
            <tr>
              <th className="dp-th px-5 py-3.5">Usuário</th>
              <th className="dp-th px-5 py-3.5">Cargo</th>
              <th className="dp-th px-5 py-3.5">Status</th>
              <th className="dp-th px-5 py-3.5 text-right">Ações</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#1F1F24]">
            {carregando ? (
              <tr>
                <td colSpan={4} className="px-5 py-10 text-center text-[#71717A]">
                  Carregando equipe...
                </td>
              </tr>
            ) : filtrados.length === 0 ? (
              <tr>
                <td colSpan={4} className="px-5 py-10 text-center text-[#71717A]">
                  Nenhum usuário encontrado.
                </td>
              </tr>
            ) : (
              filtrados.map((u) => {
                const ehProprio = usuarioAtualId !== undefined && usuarioAtualId === u.id
                const iniciais = u.nome.slice(0, 2).toUpperCase()
                return (
                  <tr key={u.id} className="transition hover:bg-[#1A1A1F]/40">
                    <td className="px-5 py-3.5">
                      <div className="flex items-center gap-3">
                        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-[#26262C] bg-[#1A1A1F] text-xs font-semibold text-[#FAFAFA]">
                          {iniciais}
                        </span>
                        <div>
                          <p className="font-medium text-[#FAFAFA]">
                            {u.nome}
                            {ehProprio && <span className="ml-2 text-xs text-[#9896FF]">(você)</span>}
                          </p>
                          <p className="text-xs text-[#71717A]">{u.email}</p>
                        </div>
                      </div>
                    </td>
                    <td className="px-5 py-3.5">
                      <span className="dp-badge-neutral px-2.5 py-0.5 text-xs">
                        {LABELS_CARGO[u.role] ?? u.role}
                      </span>
                    </td>
                    <td className="px-5 py-3.5">
                      <span className={`px-2.5 py-0.5 text-xs font-medium ${u.ativo ? 'dp-badge-ok' : 'dp-badge-err'}`}>
                        {u.ativo ? 'Ativo' : 'Inativo'}
                      </span>
                    </td>
                    <td className="px-5 py-3.5 text-right">
                      <button
                        type="button"
                        disabled={ehProprio && u.ativo}
                        onClick={() => void alternarAtivo(u)}
                        className={u.ativo ? 'dp-btn-danger px-3.5 py-1 text-xs' : 'dp-btn-ghost px-3.5 py-1 text-xs'}
                      >
                        {u.ativo ? 'Desativar' : 'Ativar'}
                      </button>
                    </td>
                  </tr>
                )
              })
            )}
          </tbody>
        </table>
      </div>

      {modalNovo && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
          onClick={() => setModalNovo(false)}
        >
          <form
            onSubmit={criar}
            onClick={(e) => e.stopPropagation()}
            className="dp-card w-full max-w-md space-y-5 p-6"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-[11px] font-medium uppercase tracking-wider text-[#9896FF]">Novo Acesso</p>
                <h2 className="mt-0.5 text-xl font-semibold text-[#FAFAFA]">Adicionar Usuário</h2>
              </div>
              <button type="button" onClick={() => setModalNovo(false)} className="dp-btn-ghost px-3 py-1 text-xs">
                Fechar
              </button>
            </div>

            <div className="space-y-3.5">
              <label className="block text-xs text-[#A1A1AA]">
                Nome completo
                <input
                  value={nome}
                  onChange={(e) => setNome(e.target.value)}
                  placeholder="Ex: Ana Paula"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                E-mail corporativo
                <input
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="ana@sualoja.com.br"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                Senha inicial (mínimo 8 caracteres)
                <input
                  type="password"
                  value={senha}
                  onChange={(e) => setSenha(e.target.value)}
                  placeholder="Mínimo 8 caracteres"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                Cargo
                <select
                  value={role}
                  onChange={(e) => setRole(e.target.value)}
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                >
                  <option value="marketing">Marketing (Buscas, Oportunidades e Perguntas)</option>
                  <option value="financeiro">Financeiro (Faturamento, Pedidos e CSV)</option>
                  <option value="admin">Administrador (Acesso completo)</option>
                </select>
              </label>
            </div>

            <div className="flex justify-end gap-2.5 border-t border-[#1F1F24] pt-4">
              <button type="button" onClick={() => setModalNovo(false)} className="dp-btn-ghost px-4 py-2 text-xs">
                Cancelar
              </button>
              <button type="submit" disabled={criando} className="dp-btn-primary px-5 py-2 text-xs">
                {criando ? 'Salvando...' : 'Criar Usuário'}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}
