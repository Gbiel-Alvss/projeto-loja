import argparse
from datetime import datetime, timezone
import hashlib
import os
import re

CHUNK_SIZE = 500
CHUNK_OVERLAP = 60
DEFAULT_SOURCE = "politicas.txt"
DEFAULT_CATEGORY = "politicas_loja"
DEFAULT_SECTION = "Geral"
DEFAULT_TENANT_ID = "default"
EXTENSOES_SUPORTADAS = (".txt", ".md", ".pdf")


def _extrair_unidades_semanticas(texto, chunk_size):
    """Quebra o texto priorizando paragrafos (\\n\\n), depois fim de frase (. ) e por fim palavras."""
    paragrafos = [p.strip() for p in re.split(r"\n\s*\n+", texto.strip()) if p.strip()]
    unidades = []

    for p_idx, paragrafo in enumerate(paragrafos):
        paragrafo_norm = re.sub(r"\s+", " ", paragrafo).strip()
        if len(paragrafo_norm) <= chunk_size:
            unidades.append((paragrafo_norm, "\n\n" if p_idx > 0 else ""))
            continue

        frases = [
            f.strip()
            for f in re.split(r"(?<=[.!?])\s+", paragrafo_norm)
            if f.strip()
        ]
        for f_idx, frase in enumerate(frases):
            sep_frase = "\n\n" if (p_idx > 0 and f_idx == 0) else " "
            if len(frase) <= chunk_size:
                unidades.append((frase, sep_frase if unidades else ""))
                continue

            palavras = frase.split(" ")
            for w_idx, palavra in enumerate(palavras):
                sep_palavra = sep_frase if w_idx == 0 else " "
                unidades.append((palavra, sep_palavra if unidades else ""))

    return unidades


def _sobreposicao_por_palavras(texto, chunk_overlap):
    if chunk_overlap <= 0 or not texto:
        return ""
    palavras = texto.split(" ")
    escolhidas = []
    tamanho = 0
    for palavra in reversed(palavras):
        acrescimo = len(palavra) if not escolhidas else len(palavra) + 1
        if tamanho + acrescimo > chunk_overlap:
            break
        escolhidas.append(palavra)
        tamanho += acrescimo
    escolhidas.reverse()
    return " ".join(escolhidas)


def fatiar_texto(texto, chunk_size=CHUNK_SIZE, chunk_overlap=CHUNK_OVERLAP):
    """Fatia o texto priorizando quebras em paragrafos (\\n\\n), fim de frase (. ) e palavras."""
    if chunk_size <= 0:
        raise ValueError("chunk_size deve ser maior que zero")
    if chunk_overlap < 0 or chunk_overlap >= chunk_size:
        raise ValueError("chunk_overlap deve ser >= 0 e menor que chunk_size")

    unidades = _extrair_unidades_semanticas(texto, chunk_size)
    if not unidades:
        return []

    chunks = []
    atual = ""

    for unidade, separador in unidades:
        if not atual:
            atual = unidade
            continue

        candidato = f"{atual}{separador}{unidade}"
        if len(candidato) <= chunk_size:
            atual = candidato
            continue

        chunks.append(atual.strip())
        overlap = _sobreposicao_por_palavras(atual, chunk_overlap)
        if overlap and len(overlap) + 1 + len(unidade) <= chunk_size:
            atual = f"{overlap} {unidade}"
        else:
            atual = unidade

    if atual.strip():
        chunks.append(atual.strip())

    return chunks


def extrair_secoes_markdown(conteudo):
    """Separa um documento Markdown em pares (secao, texto) pelos cabecalhos (#)."""
    secoes = []
    secao_atual = DEFAULT_SECTION
    linhas_atuais = []

    for linha in conteudo.splitlines():
        match = re.match(r"^\s{0,3}#{1,6}\s+(.+?)\s*#*$", linha)
        if match:
            corpo = "\n".join(linhas_atuais).strip()
            if corpo:
                secoes.append((secao_atual, corpo))
            secao_atual = match.group(1).strip() or DEFAULT_SECTION
            linhas_atuais = []
        else:
            linhas_atuais.append(linha)

    corpo_final = "\n".join(linhas_atuais).strip()
    if corpo_final:
        secoes.append((secao_atual, corpo_final))

    return secoes


def extrair_secoes_pdf(caminho_arquivo):
    """Extrai texto por pagina de um PDF retornando pares (secao, texto)."""
    try:
        from pypdf import PdfReader  # type: ignore
    except ImportError:
        try:
            from PyPDF2 import PdfReader  # type: ignore
        except ImportError as exc:
            raise RuntimeError(
                "Leitor de PDF ausente. Instale com: pip install -r requirements.txt"
            ) from exc

    leitor = PdfReader(caminho_arquivo)
    secoes = []
    for num_pagina, pagina in enumerate(leitor.pages, start=1):
        texto_pagina = (pagina.extract_text() or "").strip()
        if texto_pagina:
            secoes.append((f"Pagina {num_pagina}", texto_pagina))
    return secoes


def extrair_secoes_arquivo(caminho_arquivo):
    """Le arquivos .txt, .md ou .pdf e retorna lista de (secao, texto)."""
    ext = os.path.splitext(caminho_arquivo)[1].lower()
    if ext not in EXTENSOES_SUPORTADAS:
        raise ValueError(f"Formato nao suportado: {ext}. Use .txt, .md ou .pdf")

    if ext == ".pdf":
        return extrair_secoes_pdf(caminho_arquivo)

    with open(caminho_arquivo, "r", encoding="utf-8") as f:
        conteudo = f.read()

    if ext == ".md":
        return extrair_secoes_markdown(conteudo)

    conteudo_limpo = conteudo.strip()
    return [(DEFAULT_SECTION, conteudo_limpo)] if conteudo_limpo else []


def normalizar_tenant_id(tenant_id):
    valor = (tenant_id or "").strip() if isinstance(tenant_id, str) else ""
    if not valor:
        raise ValueError("tenant_id e obrigatorio")
    return valor


def calcular_content_hash(tenant_id, texto):
    tenant = normalizar_tenant_id(tenant_id)
    return hashlib.sha256(f"{tenant}:{texto}".encode("utf-8")).hexdigest()


def gerar_chunks_com_metadados(
    texto,
    source=DEFAULT_SOURCE,
    categoria=DEFAULT_CATEGORY,
    secao=DEFAULT_SECTION,
    chunk_size=CHUNK_SIZE,
    chunk_overlap=CHUNK_OVERLAP,
    indice_inicial=0,
    tenant_id=DEFAULT_TENANT_ID,
):
    """Gera chunks com ID deterministico, tenant_id e metadados obrigatorios para RAG."""
    tenant = normalizar_tenant_id(tenant_id)
    pedacos = fatiar_texto(texto, chunk_size=chunk_size, chunk_overlap=chunk_overlap)
    agora = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    resultado = []

    for offset, pedaco in enumerate(pedacos):
        idx = indice_inicial + offset
        content_hash = calcular_content_hash(tenant, pedaco)
        chave = f"{tenant}:{source}:{secao}:{idx}:{pedaco}".encode("utf-8")
        chunk_id = hashlib.sha256(chave).hexdigest()
        resultado.append(
            {
                "id": chunk_id,
                "tenant_id": tenant,
                "content_hash": content_hash,
                "texto": pedaco,
                "source": source,
                "secao": secao,
                "categoria": categoria,
                "chunk_index": idx,
                "updated_at": agora,
            }
        )

    return resultado


def gerar_chunks_de_arquivo(
    caminho_arquivo,
    categoria=DEFAULT_CATEGORY,
    chunk_size=CHUNK_SIZE,
    chunk_overlap=CHUNK_OVERLAP,
    tenant_id=DEFAULT_TENANT_ID,
):
    """Processa um arquivo (.txt, .md, .pdf) preservando nome do arquivo, secao e tenant_id."""
    tenant = normalizar_tenant_id(tenant_id)
    source = os.path.basename(caminho_arquivo)
    secoes = extrair_secoes_arquivo(caminho_arquivo)
    todos = []
    idx_global = 0

    for secao, texto_secao in secoes:
        lote = gerar_chunks_com_metadados(
            texto_secao,
            source=source,
            categoria=categoria,
            secao=secao,
            chunk_size=chunk_size,
            chunk_overlap=chunk_overlap,
            indice_inicial=idx_global,
            tenant_id=tenant,
        )
        todos.extend(lote)
        idx_global += len(lote)

    return todos


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Chunker semantico multi-tenant para RAG.")
    parser.add_argument("--tenant-id", required=True, help="Identificador obrigatorio do tenant")
    parser.add_argument("--fonte", default=DEFAULT_SOURCE, help="Caminho do arquivo fonte (.txt, .md, .pdf)")
    args = parser.parse_args()

    resultado = gerar_chunks_de_arquivo(args.fonte, tenant_id=args.tenant_id)
    for item in resultado:
        print(f"--- Chunk {item['chunk_index'] + 1} [{item['tenant_id']} | {item['source']} | {item['secao']}] ({item['id'][:8]}) ---")
        print(item["texto"])
