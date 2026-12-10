import argparse
import hashlib
import json
import math
import os
import re
import unicodedata

from buscador import (
    DEFAULT_SIMILARITY_THRESHOLD,
    similaridade_cosseno,
)
from chunker import (
    CHUNK_OVERLAP,
    CHUNK_SIZE,
    gerar_chunks_de_arquivo,
)

DEFAULT_GOLDEN_DATASET_PATH = os.path.join(
    os.path.dirname(os.path.abspath(__file__)),
    "golden_dataset.json",
)


def carregar_golden_dataset(caminho=DEFAULT_GOLDEN_DATASET_PATH):
    with open(caminho, "r", encoding="utf-8") as f:
        dados = json.load(f)
    if not isinstance(dados, list) or len(dados) == 0:
        raise ValueError("golden_dataset.json deve conter uma lista não vazia de casos")
    return dados


GOLDEN_DATASET = carregar_golden_dataset()


def _remover_acentos(texto):
    normalizado = unicodedata.normalize("NFKD", texto or "")
    return "".join(ch for ch in normalizado if not unicodedata.combining(ch))


def _normalizar_tokens(texto):
    limpo = _remover_acentos(texto).lower()
    tokens = re.findall(r"[a-z0-9]+", limpo)
    return [t for t in tokens if len(t) >= 3 or any(c.isdigit() for c in t)]


def embedding_local_deterministico(texto, dimensao=2048):
    """Vetorizador local deterministico (tokens sem acento + n-gramas) para benchmark offline sem custo de API."""
    vetor = [0.0] * dimensao
    tokens = _normalizar_tokens(texto)
    for token in tokens:
        h = int(hashlib.sha256(token.encode("utf-8")).hexdigest(), 16)
        vetor[h % dimensao] += 2.0
        if len(token) >= 5:
            for i in range(len(token) - 3):
                ng = "ng:" + token[i : i + 4]
                h_ng = int(hashlib.sha256(ng.encode("utf-8")).hexdigest(), 16)
                vetor[h_ng % dimensao] += 0.5
    norma = math.sqrt(sum(v * v for v in vetor))
    if norma > 0:
        vetor = [v / norma for v in vetor]
    return vetor


def _score_lexico(pergunta, texto_chunk):
    tokens_p = _normalizar_tokens(pergunta)
    if not tokens_p:
        return 0.0
    alvo = set(_normalizar_tokens(texto_chunk))
    hits = sum(1 for tk in tokens_p if tk in alvo)
    return hits / len(tokens_p)


def avaliar_dataset(
    caminho_fonte="politicas.txt",
    dataset=None,
    chunk_size=CHUNK_SIZE,
    chunk_overlap=CHUNK_OVERLAP,
    top_k=3,
    limiar=DEFAULT_SIMILARITY_THRESHOLD,
    embed_fn=None,
):
    """Executa o Golden Dataset sobre o chunker e retorna metricas objetivas de qualidade."""
    casos = dataset or carregar_golden_dataset()
    fn_embed = embed_fn or embedding_local_deterministico

    chunks = gerar_chunks_de_arquivo(
        caminho_fonte,
        chunk_size=chunk_size,
        chunk_overlap=chunk_overlap,
    )
    for chunk in chunks:
        chunk["embedding"] = fn_embed(chunk["texto"])

    positivos = [c for c in casos if c["esperado_encontrar"]]
    negativos = [c for c in casos if not c["esperado_encontrar"]]

    acertos = 0
    soma_rr = 0.0
    rejeicoes_corretas = 0
    detalhes = []

    for caso in casos:
        vetor_q = fn_embed(caso["pergunta"])
        ranqueados = []
        for chunk in chunks:
            sim_vetorial = similaridade_cosseno(vetor_q, chunk["embedding"])
            sim_lexica = _score_lexico(caso["pergunta"], chunk["texto"])
            nota = (0.6 * sim_vetorial + 0.4 * sim_lexica) if sim_lexica > 0 else sim_vetorial
            if nota >= limiar:
                ranqueados.append((nota, chunk))

        ranqueados.sort(key=lambda par: par[0], reverse=True)
        top_resultados = ranqueados[:top_k]

        if caso["esperado_encontrar"]:
            esperado = _remover_acentos(caso["trecho_esperado"]).lower()
            rank_encontrado = None
            for pos, (_, ch) in enumerate(top_resultados, start=1):
                if esperado in _remover_acentos(ch["texto"]).lower():
                    rank_encontrado = pos
                    break
            if rank_encontrado is not None:
                acertos += 1
                soma_rr += 1.0 / rank_encontrado
            detalhes.append(
                {
                    "id": caso["id"],
                    "categoria": caso.get("categoria", ""),
                    "ok": rank_encontrado is not None,
                    "rank": rank_encontrado,
                }
            )
        else:
            rejeitado = len(top_resultados) == 0
            if rejeitado:
                rejeicoes_corretas += 1
            detalhes.append(
                {
                    "id": caso["id"],
                    "categoria": caso.get("categoria", "fora_escopo"),
                    "ok": rejeitado,
                    "rank": None,
                }
            )

    total_pos = len(positivos) or 1
    total_neg = len(negativos) or 1

    return {
        "chunk_size": chunk_size,
        "chunk_overlap": chunk_overlap,
        "total_chunks": len(chunks),
        "total_perguntas": len(casos),
        "total_positivos": len(positivos),
        "total_fora_escopo": len(negativos),
        "hit_rate": acertos / total_pos,
        "mrr": soma_rr / total_pos,
        "taxa_rejeicao_fora_escopo": rejeicoes_corretas / total_neg,
        "detalhes": detalhes,
    }


def imprimir_relatorio(relatorio):
    print("=== Avaliacao RAG (Golden Dataset) ===")
    print(
        f"Config: chunk_size={relatorio['chunk_size']} | "
        f"chunk_overlap={relatorio['chunk_overlap']} | "
        f"chunks_gerados={relatorio['total_chunks']} | "
        f"perguntas={relatorio['total_perguntas']}"
    )
    print(f"Hit Rate@K:                {relatorio['hit_rate'] * 100:.1f}%")
    print(f"MRR (Mean Reciprocal Rank): {relatorio['mrr']:.3f}")
    print(f"Rejeicao fora de escopo:   {relatorio['taxa_rejeicao_fora_escopo'] * 100:.1f}%")
    for d in relatorio["detalhes"]:
        status = "OK" if d["ok"] else "FALHA"
        rank_str = f" (rank={d['rank']})" if d["rank"] else ""
        print(f"  - {d['id']} [{d.get('categoria', '')}]: {status}{rank_str}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Avaliacao objetiva do RAG com Golden Dataset")
    parser.add_argument("--fonte", default="politicas.txt", help="Arquivo ou caminho fonte")
    parser.add_argument("--dataset", default=DEFAULT_GOLDEN_DATASET_PATH, help="Caminho para golden_dataset.json")
    parser.add_argument("--chunk-size", type=int, default=CHUNK_SIZE)
    parser.add_argument("--chunk-overlap", type=int, default=CHUNK_OVERLAP)
    parser.add_argument("--top-k", type=int, default=3)
    parser.add_argument("--limiar", type=float, default=DEFAULT_SIMILARITY_THRESHOLD)
    parser.add_argument(
        "--live",
        action="store_true",
        help="Usa embeddings reais do Gemini (por padrao roda em modo offline sem custo)",
    )
    args = parser.parse_args()

    embed_fn = None
    if args.live:
        from buscador import gerar_embedding

        embed_fn = gerar_embedding

    casos = carregar_golden_dataset(args.dataset)
    resultado = avaliar_dataset(
        caminho_fonte=args.fonte,
        dataset=casos,
        chunk_size=args.chunk_size,
        chunk_overlap=args.chunk_overlap,
        top_k=args.top_k,
        limiar=args.limiar,
        embed_fn=embed_fn,
    )
    imprimir_relatorio(resultado)
