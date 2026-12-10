import json
import os
import tempfile
import unittest

import avaliar_rag
import buscador
import chunker


class TestChunker(unittest.TestCase):
    def test_fatiar_texto_nao_corta_palavras_no_meio(self):
        texto = (
            "A Loja garante o direito de troca ou devolucao em ate 30 dias corridos. "
            "Para que a devolucao seja aceita, o item deve estar na embalagem original."
        )
        chunks = chunker.fatiar_texto(texto, chunk_size=60, chunk_overlap=15)
        self.assertGreater(len(chunks), 1)
        for pedaco in chunks:
            self.assertFalse(pedaco.startswith(" "))
            self.assertFalse(pedaco.endswith(" "))
            # Cada palavra completa do chunk deve existir no texto original
            for palavra in pedaco.split():
                self.assertIn(palavra, texto.split())

    def test_fatiar_texto_prioriza_paragrafos_e_frases(self):
        texto = (
            "Primeiro paragrafo curto.\n\n"
            "Segundo paragrafo com primeira frase completa. Segunda frase completa."
        )
        chunks = chunker.fatiar_texto(texto, chunk_size=65, chunk_overlap=0)
        self.assertEqual(chunks[0], "Primeiro paragrafo curto.")
        self.assertEqual(chunks[1], "Segundo paragrafo com primeira frase completa.")
        self.assertEqual(chunks[2], "Segunda frase completa.")

    def test_gerar_chunks_com_metadados_obrigatorios(self):
        texto = "Garantia legal de 90 dias para defeitos de fabricacao."
        itens = chunker.gerar_chunks_com_metadados(
            texto, source="politicas.txt", categoria="politicas_loja"
        )
        self.assertEqual(len(itens), 1)
        item = itens[0]
        for campo in ("id", "texto", "source", "secao", "categoria", "chunk_index", "updated_at"):
            self.assertIn(campo, item)
        self.assertEqual(item["source"], "politicas.txt")
        self.assertEqual(item["secao"], "Geral")
        self.assertEqual(item["categoria"], "politicas_loja")
        self.assertEqual(item["chunk_index"], 0)

    def test_gerar_chunks_de_arquivo_markdown_preserva_secoes(self):
        with tempfile.TemporaryDirectory() as tmp:
            md_path = os.path.join(tmp, "guia.md")
            with open(md_path, "w", encoding="utf-8") as f:
                f.write(
                    "# Trocas\n"
                    "Troca em ate 30 dias.\n\n"
                    "## Garantia\n"
                    "Garantia legal de 90 dias.\n"
                )

            chunks = chunker.gerar_chunks_de_arquivo(md_path)
            self.assertEqual(len(chunks), 2)
            self.assertEqual(chunks[0]["source"], "guia.md")
            self.assertEqual(chunks[0]["secao"], "Trocas")
            self.assertEqual(chunks[1]["source"], "guia.md")
            self.assertEqual(chunks[1]["secao"], "Garantia")


class TestBuscadorPersistencia(unittest.TestCase):
    def test_indexar_politicas_idempotente_e_persistido(self):
        with tempfile.TemporaryDirectory() as tmp:
            fonte = os.path.join(tmp, "politicas.txt")
            indice = os.path.join(tmp, "embeddings.json")
            with open(fonte, "w", encoding="utf-8") as f:
                f.write("Troca em ate 30 dias corridos. Frete gratis em caso de defeito.")

            chamadas = {"n": 0}

            def fake_embed(texto):
                chamadas["n"] += 1
                return [1.0, 0.0] if "defeito" in texto else [0.0, 1.0]

            buscador.indexar_politicas(fonte, indice, embed_fn=fake_embed)
            primeira_contagem = chamadas["n"]
            self.assertGreater(primeira_contagem, 0)

            # Segunda execucao com mesmo conteudo nao deve duplicar chunks nem chamar API
            buscador.indexar_politicas(fonte, indice, embed_fn=fake_embed)
            with open(indice, "r", encoding="utf-8") as f:
                dados = json.load(f)

            self.assertEqual(len(dados["chunks"]), primeira_contagem)
            self.assertEqual(chamadas["n"], primeira_contagem)

    def test_indexar_politicas_reaproveita_embedding_por_content_hash(self):
        with tempfile.TemporaryDirectory() as tmp:
            fonte = os.path.join(tmp, "politicas.md")
            indice = os.path.join(tmp, "embeddings.json")
            with open(fonte, "w", encoding="utf-8") as f:
                f.write("# Trocas\nTroca em ate 30 dias corridos.\n")

            chamadas = {"n": 0}

            def fake_embed(_):
                chamadas["n"] += 1
                return [1.0, 0.0]

            buscador.indexar_politicas(fonte, indice, embed_fn=fake_embed)
            self.assertEqual(chamadas["n"], 1)

            # Adiciona nova secao antes da existente, mudando chunk_index mas mantendo o mesmo texto
            with open(fonte, "w", encoding="utf-8") as f:
                f.write("# Novo\nSecao nova.\n\n# Trocas\nTroca em ate 30 dias corridos.\n")

            buscador.indexar_politicas(fonte, indice, embed_fn=fake_embed)
            # Apenas 1 nova chamada de embedding (para a secao nova); a existente foi reaproveitada pelo hash
            self.assertEqual(chamadas["n"], 2)

    def test_buscar_chunks_similares_respeita_limiar(self):
        with tempfile.TemporaryDirectory() as tmp:
            fonte = os.path.join(tmp, "politicas.txt")
            indice = os.path.join(tmp, "embeddings.json")
            with open(fonte, "w", encoding="utf-8") as f:
                f.write("Troca em ate 30 dias corridos.")

            buscador.indexar_politicas(fonte, indice, embed_fn=lambda _: [1.0, 0.0])

            # Pergunta com vetor ortogonal -> similaridade 0.0 < limiar 0.55
            sem_match = buscador.buscar_chunks_similares(
                "Qual a cor da loja?",
                caminho_indice=indice,
                limiar=0.55,
                embed_fn=lambda _: [0.0, 1.0],
            )
            self.assertEqual(sem_match, [])

            com_match = buscador.buscar_chunks_similares(
                "Prazo de troca",
                caminho_indice=indice,
                limiar=0.55,
                embed_fn=lambda _: [1.0, 0.0],
            )
            self.assertEqual(len(com_match), 1)
            self.assertGreaterEqual(com_match[0]["similaridade"], 0.99)

    def test_carregar_api_key_do_ambiente(self):
        orig = os.environ.get("GEMINI_API_KEY")
        os.environ["GEMINI_API_KEY"] = "chave-teste-env"
        try:
            self.assertEqual(buscador._carregar_api_key(), "chave-teste-env")
        finally:
            if orig is None:
                os.environ.pop("GEMINI_API_KEY", None)
            else:
                os.environ["GEMINI_API_KEY"] = orig

    def test_multi_tenant_isolamento_e_idempotencia_por_tenant(self):
        with tempfile.TemporaryDirectory() as tmp:
            fonte_a = os.path.join(tmp, "politica_a.txt")
            fonte_b = os.path.join(tmp, "politica_b.txt")
            indice = os.path.join(tmp, "embeddings.json")
            with open(fonte_a, "w", encoding="utf-8") as f:
                f.write("Troca em ate 30 dias corridos na Loja A.")
            with open(fonte_b, "w", encoding="utf-8") as f:
                f.write("Troca em ate 7 dias corridos na Loja B.")

            with self.assertRaises(ValueError):
                buscador.indexar_politicas(fonte_a, indice, embed_fn=lambda _: [1.0, 0.0], tenant_id="")

            buscador.indexar_politicas(fonte_a, indice, embed_fn=lambda _: [1.0, 0.0], tenant_id="tenant_a")
            buscador.indexar_politicas(fonte_b, indice, embed_fn=lambda _: [1.0, 0.0], tenant_id="tenant_b")

            res_a = buscador.buscar_chunks_similares(
                "prazo de troca", caminho_indice=indice, limiar=0.5, embed_fn=lambda _: [1.0, 0.0], tenant_id="tenant_a"
            )
            res_b = buscador.buscar_chunks_similares(
                "prazo de troca", caminho_indice=indice, limiar=0.5, embed_fn=lambda _: [1.0, 0.0], tenant_id="tenant_b"
            )
            self.assertEqual(len(res_a), 1)
            self.assertIn("Loja A", res_a[0]["texto"])
            self.assertEqual(len(res_b), 1)
            self.assertIn("Loja B", res_b[0]["texto"])

            # Mesmo texto em tenants diferentes gera content_hash distinto
            h_a = chunker.calcular_content_hash("tenant_a", "Texto identico")
            h_b = chunker.calcular_content_hash("tenant_b", "Texto identico")
            self.assertNotEqual(h_a, h_b)


class TestAvaliarRAG(unittest.TestCase):
    def test_golden_dataset_retorna_metricas_validas(self):
        with tempfile.TemporaryDirectory() as tmp:
            fonte = os.path.join(tmp, "politicas.txt")
            with open(fonte, "w", encoding="utf-8") as f:
                f.write(
                    "A Loja garante o direito de troca ou devolucao em ate 30 dias corridos apos o recebimento do produto. "
                    "Para que a devolucao seja aceita, o item deve estar na embalagem original, sem sinais de uso e com todos os acessorios inclusos. "
                    "Produtos com defeito de fabricacao possuem garantia legal de 90 dias. "
                    "O frete de retorno em caso de defeito e coberto integralmente pela loja. "
                    "Para produtos devolvidos por arrependimento, o reembolso e processado em ate 5 dias uteis apos a chegada do item ao centro de distribuicao."
                )

            relatorio = avaliar_rag.avaliar_dataset(
                caminho_fonte=fonte,
                chunk_size=200,
                chunk_overlap=40,
                limiar=0.25,
            )
            self.assertEqual(relatorio["total_perguntas"], len(avaliar_rag.GOLDEN_DATASET))
            self.assertGreaterEqual(relatorio["hit_rate"], 0.7)
            self.assertGreaterEqual(relatorio["mrr"], 0.5)
            self.assertEqual(relatorio["taxa_rejeicao_fora_escopo"], 1.0)

    def test_golden_dataset_json_18_casos_e_rejeicao_anti_alucinacao(self):
        casos = avaliar_rag.carregar_golden_dataset()
        self.assertEqual(len(casos), 18)

        fora_escopo = [c for c in casos if not c["esperado_encontrar"]]
        self.assertGreaterEqual(len(fora_escopo), 4)
        for caso in fora_escopo:
            self.assertIn("não há informação cadastrada", caso.get("resposta_esperada", "").lower())

        caminho_politicas = os.path.join(os.path.dirname(os.path.abspath(__file__)), "politicas.txt")
        relatorio = avaliar_rag.avaliar_dataset(
            caminho_fonte=caminho_politicas,
            dataset=casos,
            chunk_size=200,
            chunk_overlap=40,
            limiar=0.25,
        )
        self.assertEqual(relatorio["total_perguntas"], 18)
        self.assertGreaterEqual(relatorio["hit_rate"], 0.8)
        self.assertGreaterEqual(relatorio["mrr"], 0.65)
        self.assertEqual(relatorio["taxa_rejeicao_fora_escopo"], 1.0)


if __name__ == "__main__":
    unittest.main()
