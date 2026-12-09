import hashlib
import json
import math
import os
import requests

from chunker import (
    CHUNK_OVERLAP,
    CHUNK_SIZE,
    DEFAULT_CATEGORY,
    DEFAULT_SOURCE,
    EXTENSOES_SUPORTADAS,
    gerar_chunks_de_arquivo,
)

DEFAULT_INDEX_FILE = "embeddings_politicas.json"
DEFAULT_EMBEDDING_MODEL = "models/gemini-embedding-001"
DEFAULT_TIMEOUT_SECONDS = 30
DEFAULT_SIMILARITY_THRESHOLD = 0.55


def similaridade_cosseno(v1, v2):
    if not v1 or not v2 or len(v1) != len(v2):
        return 0.0
    produto = sum(a * b for a, b in zip(v1, v2))
    tamanho_v1 = math.sqrt(sum(a * a for a in v1))
    tamanho_v2 = math.sqrt(sum(b * b for b in v2))
    if tamanho_v1 == 0.0 or tamanho_v2 == 0.0:
        return 0.0
    return produto / (tamanho_v1 * tamanho_v2)


def _carregar_env_var(nome):
    valor_env = os.getenv(nome)
    if valor_env:
        return valor_env

    base_dir = os.path.dirname(os.path.abspath(__file__))
    candidatos = [
        os.path.join(base_dir, ".env"),
        os.path.abspath(os.path.join(base_dir, "..", "api_gin", ".env")),
    ]
    for caminho in candidatos:
        if not os.path.exists(caminho):
            continue
        with open(caminho, "r", encoding="utf-8") as f:
            for linha in f:
                linha = linha.strip()
                if not linha or linha.startswith("#") or "=" not in linha:
                    continue
                chave, valor = linha.split("=", 1)
                if chave.strip() == nome:
                    valor = valor.strip().strip('"').strip("'")
                    if valor:
                        return valor
    return None


def _carregar_api_key():
    return _carregar_env_var("GEMINI_API_KEY")


def _conectar_postgres(database_url):
    try:
        import psycopg  # type: ignore

        return psycopg.connect(database_url)
    except ImportError:
        try:
            import psycopg2  # type: ignore

            return psycopg2.connect(database_url)
        except ImportError as exc:
            raise RuntimeError(
                "Driver Postgres ausente. Instale com: pip install -r requirements.txt"
            ) from exc


def _garantir_tabela_postgres(conn):
    with conn.cursor() as cur:
        cur.execute(
            """
            CREATE TABLE IF NOT EXISTS chunk_politicas (
                id VARCHAR(64) PRIMARY KEY,
                content_hash VARCHAR(64),
                texto TEXT,
                source VARCHAR(255),
                secao VARCHAR(255),
                categoria VARCHAR(100),
                chunk_index BIGINT,
                updated_at VARCHAR(64),
                embedding TEXT
            )
            """
        )
        cur.execute(
            "ALTER TABLE chunk_politicas ADD COLUMN IF NOT EXISTS secao VARCHAR(255)"
        )
        cur.execute(
            "ALTER TABLE chunk_politicas ADD COLUMN IF NOT EXISTS content_hash VARCHAR(64)"
        )
    conn.commit()


def gerar_embedding(texto):
    api_key = _carregar_api_key()
    if not api_key:
        raise RuntimeError(
            "GEMINI_API_KEY nao configurada no ambiente nem em .env / ../api_gin/.env"
        )

    url = f"https://generativelanguage.googleapis.com/v1beta/{DEFAULT_EMBEDDING_MODEL}:embedContent"
    headers = {"x-goog-api-key": api_key}
    pacote = {
        "model": DEFAULT_EMBEDDING_MODEL,
        "content": {"parts": [{"text": texto}]},
    }

    resposta = requests.post(
        url,
        json=pacote,
        headers=headers,
        timeout=DEFAULT_TIMEOUT_SECONDS,
    )
    resposta.raise_for_status()
    dados = resposta.json()
    return dados["embedding"]["values"]


def _carregar_indice_arquivo(caminho_indice):
    if not os.path.exists(caminho_indice):
        return {}
    with open(caminho_indice, "r", encoding="utf-8") as f:
        dados = json.load(f)
    return {item["id"]: item for item in dados.get("chunks", []) if "id" in item}


def _carregar_indice_postgres(database_url):
    with _conectar_postgres(database_url) as conn:
        _garantir_tabela_postgres(conn)
        with conn.cursor() as cur:
            cur.execute(
                "SELECT id, COALESCE(content_hash, ''), texto, source, COALESCE(secao, 'Geral'), categoria, chunk_index, updated_at, embedding "
                "FROM chunk_politicas ORDER BY chunk_index ASC"
            )
            linhas = cur.fetchall()

    chunks = {}
    for row in linhas:
        emb = json.loads(row[8]) if row[8] else []
        chunks[row[0]] = {
            "id": row[0],
            "content_hash": row[1],
            "texto": row[2],
            "source": row[3],
            "secao": row[4],
            "categoria": row[5],
            "chunk_index": row[6],
            "updated_at": row[7],
            "embedding": emb,
        }
    return chunks


def _salvar_indice_postgres(database_url, chunks):
    with _conectar_postgres(database_url) as conn:
        _garantir_tabela_postgres(conn)
        with conn.cursor() as cur:
            for chunk in chunks:
                cur.execute(
                    """
                    INSERT INTO chunk_politicas (
                        id, content_hash, texto, source, secao, categoria, chunk_index, updated_at, embedding
                    ) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)
                    ON CONFLICT (id) DO UPDATE SET
                        content_hash = EXCLUDED.content_hash,
                        texto = EXCLUDED.texto,
                        source = EXCLUDED.source,
                        secao = EXCLUDED.secao,
                        categoria = EXCLUDED.categoria,
                        chunk_index = EXCLUDED.chunk_index,
                        updated_at = EXCLUDED.updated_at,
                        embedding = EXCLUDED.embedding
                    """,
                    (
                        chunk["id"],
                        chunk.get("content_hash", ""),
                        chunk["texto"],
                        chunk["source"],
                        chunk.get("secao", "Geral"),
                        chunk["categoria"],
                        chunk["chunk_index"],
                        chunk["updated_at"],
                        json.dumps(chunk["embedding"]),
                    ),
                )
        conn.commit()


def _listar_arquivos_fonte(caminho_fonte):
    if os.path.isdir(caminho_fonte):
        arquivos = [
            os.path.join(caminho_fonte, nome)
            for nome in sorted(os.listdir(caminho_fonte))
            if nome.lower().endswith(EXTENSOES_SUPORTADAS)
            and os.path.isfile(os.path.join(caminho_fonte, nome))
        ]
        return arquivos
    return [caminho_fonte]


def indexar_politicas(
    caminho_fonte=DEFAULT_SOURCE,
    caminho_indice=None,
    categoria=DEFAULT_CATEGORY,
    chunk_size=CHUNK_SIZE,
    chunk_overlap=CHUNK_OVERLAP,
    embed_fn=None,
):
    """Processa arquivo ou diretorio (.txt, .md, .pdf), gera embeddings e persiste de forma idempotente."""
    fn_embed = embed_fn or gerar_embedding

    novos_chunks = []
    for arquivo in _listar_arquivos_fonte(caminho_fonte):
        novos_chunks.extend(
            gerar_chunks_de_arquivo(
                arquivo,
                categoria=categoria,
                chunk_size=chunk_size,
                chunk_overlap=chunk_overlap,
            )
        )

    database_url = None if caminho_indice else _carregar_env_var("DATABASE_URL")
    if database_url:
        existentes = _carregar_indice_postgres(database_url)
    else:
        caminho_json = caminho_indice or DEFAULT_INDEX_FILE
        existentes = _carregar_indice_arquivo(caminho_json)

    embeddings_por_hash = {}
    for item in existentes.values():
        if item.get("embedding"):
            h = item.get("content_hash") or hashlib.sha256(item.get("texto", "").encode("utf-8")).hexdigest()
            embeddings_por_hash[h] = item["embedding"]

    indice_atualizado = {}
    for chunk in novos_chunks:
        chunk_id = chunk["id"]
        content_hash = chunk.get("content_hash") or hashlib.sha256(chunk["texto"].encode("utf-8")).hexdigest()
        chunk["content_hash"] = content_hash

        existente = existentes.get(chunk_id)
        if existente and existente.get("embedding"):
            chunk["embedding"] = existente["embedding"]
        elif content_hash in embeddings_por_hash:
            chunk["embedding"] = embeddings_por_hash[content_hash]
        else:
            chunk["embedding"] = fn_embed(chunk["texto"])
            embeddings_por_hash[content_hash] = chunk["embedding"]
        indice_atualizado[chunk_id] = chunk

    chunks_lista = list(indice_atualizado.values())
    if database_url:
        _salvar_indice_postgres(database_url, chunks_lista)
    else:
        caminho_json = caminho_indice or DEFAULT_INDEX_FILE
        payload = {
            "version": 1,
            "model": DEFAULT_EMBEDDING_MODEL,
            "chunks": chunks_lista,
        }
        with open(caminho_json, "w", encoding="utf-8") as f:
            json.dump(payload, f, ensure_ascii=False, indent=2)
        return payload

    return {
        "version": 1,
        "model": DEFAULT_EMBEDDING_MODEL,
        "chunks": chunks_lista,
    }


def _buscar_fts_postgres(database_url, pergunta):
    try:
        with _conectar_postgres(database_url) as conn:
            with conn.cursor() as cur:
                cur.execute(
                    """
                    SELECT id, ts_rank(texto_tsv, plainto_tsquery('portuguese', %s)) AS rank
                    FROM chunk_politicas
                    WHERE texto_tsv @@ plainto_tsquery('portuguese', %s)
                    ORDER BY rank DESC
                    LIMIT 20
                    """,
                    (pergunta, pergunta),
                )
                linhas = cur.fetchall()
        if not linhas:
            return {}
        max_rank = linhas[0][1] or 1.0
        return {row[0]: float(row[1]) / float(max_rank) for row in linhas}
    except Exception:
        return {}


def buscar_chunks_similares(
    pergunta,
    caminho_indice=None,
    top_k=3,
    limiar=DEFAULT_SIMILARITY_THRESHOLD,
    embed_fn=None,
):
    """Busca os chunks mais similares (hibrida: vetorial + FTS tsvector) no Postgres ou JSON."""
    database_url = None if caminho_indice else _carregar_env_var("DATABASE_URL")
    scores_fts = {}
    if database_url:
        chunks = list(_carregar_indice_postgres(database_url).values())
        scores_fts = _buscar_fts_postgres(database_url, pergunta)
    else:
        caminho_json = caminho_indice or DEFAULT_INDEX_FILE
        if not os.path.exists(caminho_json):
            return []
        with open(caminho_json, "r", encoding="utf-8") as f:
            dados = json.load(f)
        chunks = dados.get("chunks", [])

    if not chunks:
        return []

    fn_embed = embed_fn or gerar_embedding
    vetor_pergunta = fn_embed(pergunta)

    resultados = []
    for chunk in chunks:
        score_vetorial = similaridade_cosseno(vetor_pergunta, chunk.get("embedding", []))
        score_fts = scores_fts.get(chunk.get("id", ""), 0.0)
        nota = (0.6 * score_vetorial + 0.4 * score_fts) if score_fts > 0 else score_vetorial
        if score_fts >= 0.5 and nota < limiar:
            nota = limiar
        if nota >= limiar:
            resultados.append(
                {
                    "id": chunk.get("id", ""),
                    "texto": chunk.get("texto", ""),
                    "source": chunk.get("source", ""),
                    "secao": chunk.get("secao", "Geral"),
                    "categoria": chunk.get("categoria", ""),
                    "similaridade": nota,
                }
            )

    resultados.sort(key=lambda item: item["similaridade"], reverse=True)
    return resultados[:top_k]


if __name__ == "__main__":
    indexar_politicas()
    pergunta = "Se a peça veio estragada de fabrica, quem paga o envio dos correios?"
    encontrados = buscar_chunks_similares(pergunta)
    if not encontrados:
        print("Nenhuma politica relevante encontrada acima do limiar.")
    for idx, item in enumerate(encontrados, start=1):
        print(
            f"Chunk {idx} | Nota: {item['similaridade']:.4f} | "
            f"Origem: {item['source']} ({item['secao']}) | Texto: {item['texto']}\n"
        )
