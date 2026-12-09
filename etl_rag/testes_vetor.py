from buscador import gerar_embedding


if __name__ == "__main__":
    meu_vetor = gerar_embedding("Frete gratis em caso de defeito")
    print("Quantidade de numeros gerados:", len(meu_vetor))
    print("Os 5 primeiros números:", meu_vetor[:5])
